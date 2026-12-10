// 三地址程序：`.sir` 走一遍，产出与语言无关的指令序列，
// 再由 Go/C/Rust 三个渲染器输出源码（T-M5-01..03）。
package emit

import (
	"fmt"
	"strconv"
	"strings"

	"serica/seed/lex"
	"serica/seed/sir"
)

// 指令 是一条三地址语句。P 是附加操作数（参数、二元右值等）。
type 指令 struct {
	K string // decl|assign|textlit|bin|cmp|call|calldecl|if|else|endif|loop|loopcheck|loopend|
	// break|continue|ret|retunit|printtext|printi64|printf64|printlit|throw|strlit
	A string
	B string
	C string
	P []string
	T string
}

// 程序 是整模块的三地址形态。
type 程序 struct {
	记录   map[string][]字段
	全局   []字段
	函数   []*函数程序
	例子   [][]*sir.Node
	规则   *函数程序
	签名   map[string]string
	泛型名  map[string]bool
	常数   map[string]string
	枚举   map[string][]string
	泛型函数 map[string]*函数  // 泛型名 → 原始函数（单态化用）
	实例   map[string]bool // 已登记/已发过的实例名
	待实例  []实例请求
	通道   []通道字段      // `通道：名〈容量〉。` 声明（§1.11.5）
	系统前置 []*sir.Node // `系统：` 段的段体（§1.15），在规则段之前执行
	输出名  []string    // `输出：` 段的名字，例段断言用来区分期望值与输入（§1.6.6）
}

// 通道字段 是一条通道声明：有界队列，容量 0 表示同步通道。
type 通道字段 struct {
	名  string
	容量 string
	类型 string // 元素类型；空表示还没被首次发送推断出来（§1.11.5）
	已定 bool   // 类型是否已定下（声明里写明，或由首次发送推断）
}

// 实例请求 是一次单态化的待办：把泛型函按环境（类型参数 → 实际类型）发一份。
type 实例请求 struct {
	函  *函数
	名  string
	环境 map[string]string
}

type 函数程序 struct {
	名   string
	参数  []字段
	结果  string
	指令  []指令
	局部  []字段
	含循环 bool
	文本文 []string
}

// 编译到三地址 把模块翻成 程序。
func 编译到三地址(root *sir.Node) (*程序, error) {
	m := &模块{
		记录: map[string][]字段{}, 全局: map[string]字段{}, 函数: map[string]*函数{},
		通用: map[string]*函数{}, 常数: map[string]string{}, 枚举: map[string][]string{},
		串: map[string]string{}, 串内容: map[string]string{},
		已用块名: map[string]bool{},
	}
	if err := m.收集(root); err != nil {
		return nil, err
	}
	p := &程序{记录: m.记录, 例子: m.例子, 签名: map[string]string{}, 泛型名: map[string]bool{},
		系统前置: m.系统前置, 输出名: m.输出名,
		常数: m.常数, 枚举: m.枚举, 泛型函数: map[string]*函数{}, 实例: map[string]bool{}}
	for _, 名 := range m.全局序() {
		p.全局 = append(p.全局, m.全局[名])
	}
	p.通道 = m.通道
	for 名, f := range m.函数 {
		p.签名[名] = f.结果
	}
	for 名, f := range m.通用 {
		p.泛型名[名] = true
		p.泛型函数[名] = f
		结 := f.结果
		if 是类型参数(f, 结) {
			结 = "Int64"
		}
		p.签名[名] = 结
	}
	for _, 名 := range m.函数序() {
		if err := p.发函数(m.函数[名], nil, ""); err != nil {
			return nil, fmt.Errorf("函数 %s：%w", 名, err)
		}
	}
	// 泛型不预先发默认体：每份实例由调用点的实参类型决定（真单态化，§1.13.3）。
	// 没有调用点的泛型不产生代码，和未被引用的普通函数同一处理。
	for len(p.待实例) > 0 {
		求 := p.待实例[0]
		p.待实例 = p.待实例[1:]
		if err := p.发函数(求.函, 求.环境, 求.名); err != nil {
			return nil, fmt.Errorf("通用实例 %s：%w", 求.名, err)
		}
	}
	for _, f := range p.函数 {
		if f.名 == "rule" {
			p.规则 = f
		}
	}
	if p.规则 == nil {
		return nil, fmt.Errorf("模块里没有规则函数 rule")
	}
	return p, nil
}

// 替换类型 把类型串里命中环境键的 token 换成实际类型串（单态化，§1.13.3）。
// token 边界是括号与空格 —— 类型串由 类型串() 生成，格式固定。
func 替换类型(s string, 环境 map[string]string) string {
	if len(环境) == 0 {
		return s
	}
	// 按「类型串记号」切分：ASCII 括号/空格，以及 Serica 自己的
	// 〈 〉 、（全角顿号）都是分隔符。类型参数常嵌在容器里
	// （`列表〈甲型〉`、`字典〈文本、甲型〉`），只按 ASCII 括号切会让整串
	// 变成一个 token，查环境必然落空（R-SER-266）。
	var b strings.Builder
	for _, r := range s {
		if r == '(' || r == ')' || r == ' ' || r == '〈' || r == '〉' || r == '、' {
			b.WriteRune(r)
			continue
		}
		b.WriteRune(r)
	}
	// 上面只是复制；真正替换靠下面按 token 扫
	out := b.String()
	var res strings.Builder
	r := []rune(out)
	i := 0
	for i < len(r) {
		c := r[i]
		if c == '(' || c == ')' || c == ' ' || c == '〈' || c == '〉' || c == '、' {
			res.WriteRune(c)
			i++
			continue
		}
		j := i
		for j < len(r) && r[j] != '(' && r[j] != ')' && r[j] != ' ' && r[j] != '〈' && r[j] != '〉' && r[j] != '、' {
			j++
		}
		托 := string(r[i:j])
		if v, ok := 环境[托]; ok {
			res.WriteString(v)
		} else {
			res.WriteString(托)
		}
		i = j
	}
	return res.String()
}

// 类型文 是带单态化环境的 类型串。
func (c *三地址) 类型文(n *sir.Node) string { return 替换类型(类型串(n), c.环境) }

// 是类型参数 判断类型名是否为该泛型的类型参数（类型参数一律擦成 Int64）。
func 是类型参数(f *函数, t string) bool {
	if f.类型参数 != nil {
		if _, ok := f.类型参数[t]; ok {
			return true
		}
	}
	return false
}

// 发函数 发射一个函数。实例名非空表示这是泛型的一份单态化实例（§1.13.3）：
// 环境把类型参数换成实际类型，实例名带类型后缀，与泛型原名区分。
func (p *程序) 发函数(f *函数, 环境 map[string]string, 实例名 string) error {
	名 := f.名
	if 实例名 != "" {
		名 = 实例名
	}
	fp := &函数程序{名: 名, 结果: 替换类型(f.结果, 环境)}
	for _, 参 := range f.参数 {
		fp.参数 = append(fp.参数, 字段{名: 参.名, 类型: 替换类型(参.类型, 环境)})
	}
	p.签名[名] = fp.结果
	c := &三地址{程: p, 函: fp, 环境: 环境, 变量: map[string]string{}, 常数: p.常数}
	// 先登记篇级全局，再登记形参：形参在函数作用域内，必须压过同名篇级名。
	// 反过来的话，`函数：算，参数为乙〈整数〉` 遇到篇里的 `设定：乙〈文本〉`
	// 会被全局覆盖成 Text，函数体里 `乙加上1` 就生成 `var t string = yi + 1`——
	// 五层全绿、四个后端全炸（R-SER-341）。
	// 单篇里这种同名由 E3003（禁止遮蔽）拦住，跨篇合并后不报 E3003，就漏到这里了。
	for _, g := range p.全局 {
		c.变量[g.名] = g.类型
	}
	for _, 参 := range fp.参数 {
		c.变量[参.名] = 参.类型
	}
	// 调用栈帧（§1.12.1）：未捕获的抛出要打印文本 + 调用栈。
	// 入口压帧、每个 return 前弹帧；提升声明与块重排都不会打乱相对顺序。
	fp.指令 = append(fp.指令, 指令{K: "push-frame", A: 名})
	// `系统：` 段是篇级的前置语句（§1.15）：先于该函数原本的段体执行
	if 名 == "rule" {
		for _, 子 := range p.系统前置 {
			if err := c.发语句(子); err != nil {
				return err
			}
		}
	}
	for _, 子 := range f.体.List[1:] {
		if err := c.发语句(子); err != nil {
			return err
		}
	}
	if fp.结果 != "Unit" && (len(fp.指令) == 0 || fp.指令[len(fp.指令)-1].K != "ret") {
		fp.指令 = append(fp.指令, 指令{K: "retunit", T: fp.结果})
	}
	// 每个返回点前弹帧，否则未捕获抛出时栈里会残留已经返回的函数。
	{
		var 出 []指令
		for _, x := range fp.指令 {
			if x.K == "ret" || x.K == "retunit" {
				出 = append(出, 指令{K: "pop-frame"})
			}
			出 = append(出, x)
		}
		fp.指令 = 出
	}
	// 段是唯一块结构（§1.9.1 / §1.19 #21）：条件句与循环体里首次「记为」的名字属于
	// 所在函数段，因此声明必须提升到函数入口，C/Go/Rust 才不会把它关在块作用域里。
	fp.指令 = 提升声明(fp.指令)
	p.函数 = append(p.函数, fp)
	return nil
}

// 三地址 是把语句翻成指令的上下文。
type 三地址 struct {
	环境 map[string]string // 单态化环境：类型参数 → 实际类型串
	程  *程序
	函  *函数程序
	变量 map[string]string
	常数 map[string]string
	n  int
	// try栈：当前所处的 `尝试` 段标签栈。抛出处若在栈内就跳到该段的
	// 出错段（goto / break），否则按逐层返回往上抛（§1.13）
	try栈 []string
}

func (c *三地址) 新名() string {
	c.n++
	return fmt.Sprintf("t%d", c.n)
}

func (c *三地址) 加(条 指令) { c.函.指令 = append(c.函.指令, 条) }

func (c *三地址) 类型(名 string) string {
	if t, ok := c.变量[名]; ok {
		return t
	}
	return "Int64"
}

func (c *三地址) 发语句(n *sir.Node) error {
	if n == nil || len(n.List) == 0 {
		return nil
	}
	switch n.List[0].Atom {
	case "let":
		if len(n.List) < 4 {
			return nil
		}
		名 := n.List[1].Atom
		t := c.类型文(n.List[2])
		值, err := c.表达式(n.List[3])
		if err != nil {
			return err
		}
		c.变量[名] = t
		c.加(指令{K: "decl", A: 名, B: 值, T: t})
		// 取下标/取字段这类非 call 指令也会抛，光靠 call 后的检查接不住
		if len(c.try栈) > 0 {
			c.加(指令{K: "errcheck", T: c.函.结果})
		}
	case "set":
		if len(n.List) < 3 {
			return nil
		}
		名 := n.List[1].Atom
		值节点 := n.List[2]
		// 可选/成败：本版用内部值表示，`甲记为可选【值：1】` 取 labeled 里的 1（R-SER-137）
		if 类 := c.变量[名]; strings.HasPrefix(类, "(opt ") || strings.HasPrefix(类, "(result ") {
			if 值节点 != nil && len(值节点.List) >= 2 && 值节点.List[0].Atom == "call" {
				if 装 := 值节点.List[len(值节点.List)-1]; len(装.List) >= 3 && 装.List[0].Atom == "labeled" {
					值节点 = 装.List[2]
				}
			}
		}
		值, err := c.表达式(值节点)
		if err != nil {
			return err
		}
		// 真假 1/0 换 true/false：全局（字段）赋值不走 发赋值 的类型分支（R-SER-131）
		if c.类型(名) == "Bool" {
			switch 值 {
			case "1":
				值 = "true"
			case "0":
				值 = "false"
			}
		}
		// 字符码点赋给文本变量：`换行符 记为 字符【10】`（转换器产出的 `(set x 10)` 同理）
		// 槽是文本而值是 i64 码点，要包 rt_text_from_char，否则 Go 报 cannot use 10 as string（R-SER-129）
		if c.类型(名) == "Text" || c.类型(名) == "文本" {
			if _, 转错 := strconv.Atoi(值); 转错 == nil {
				新 := c.新名()
				c.加(指令{K: "call", A: 新, B: "rt_text_from_char", P: []string{值}, T: "Text"})
				值 = 新
			}
		}
		c.加(指令{K: "assign", A: 名, B: 值, T: c.类型(名)})
		if len(c.try栈) > 0 {
			c.加(指令{K: "errcheck", T: c.函.结果})
		}
	case "set-field":
		if len(n.List) < 4 {
			return nil
		}
		名 := n.List[1].Atom
		值, err := c.表达式(n.List[3])
		if err != nil {
			return err
		}
		c.加(指令{K: "assign", A: 名 + "." + n.List[2].Atom, B: 值, T: "字段"})
	case "setptr":
		if len(n.List) >= 3 {
			址, err := c.表达式(n.List[1])
			if err != nil {
				return err
			}
			值, err := c.表达式(n.List[2])
			if err != nil {
				return err
			}
			c.加(指令{K: "addrstore", B: 址, C: 值, T: 元素类型(c.言类型(n.List[1]))})
		}
		return nil
	case "set-index":
		if len(n.List) < 4 {
			return nil
		}
		表, err := c.表达式(n.List[1])
		if err != nil {
			return err
		}
		idx, err := c.表达式(n.List[2])
		if err != nil {
			return err
		}
		值, err := c.表达式(n.List[3])
		if err != nil {
			return err
		}
		if _, 长, ok := 数组形状(c.类型(表)); ok && 长 != "" {
			c.加(指令{K: "arr-set", A: 表, P: []string{idx, 值}, T: "Unit"})
			// 下标越界会抛：没有活跃 `尝试` 段时立刻返回，别再往下执行（R-SER-220）
			if c.函 != nil && len(c.try栈) == 0 {
				c.加(指令{K: "errcheck", T: c.函.结果})
			}
			return nil
		}
		c.加(指令{K: "call", A: "", B: "rt_set", P: []string{表, idx, 值}, T: "Unit"})
	case "if":
		if len(n.List) < 2 {
			return nil
		}
		条件, err := c.表达式(n.List[1])
		if err != nil {
			return err
		}
		c.加(指令{K: "if", A: 条件})
		if t := 找子句(n, "then"); t != nil {
			if err := c.发组(t.List[1:]); err != nil {
				return err
			}
		}
		if e := 找子句(n, "else"); e != nil {
			c.加(指令{K: "else"})
			if err := c.发组(e.List[1:]); err != nil {
				return err
			}
		}
		c.加(指令{K: "endif"})
	case "loop":
		c.加(指令{K: "loop"})
		if len(n.List) >= 2 {
			条件, err := c.表达式(n.List[1])
			if err != nil {
				return err
			}
			c.加(指令{K: "loopcheck", A: 条件})
		}
		if b := 找子句(n, "body"); b != nil {
			if err := c.发组(b.List[1:]); err != nil {
				return err
			}
		}
		c.加(指令{K: "loopend"})
	case "break":
		c.加(指令{K: "break"})
	case "continue":
		c.加(指令{K: "continue"})
	case "return":
		if len(n.List) < 2 {
			c.加(指令{K: "retunit"})
			return nil
		}
		v, err := c.表达式(n.List[1])
		if err != nil {
			return err
		}
		// 字符码点作文本返回值：`返回 换行符`（码点 10）要转成单字符文本（R-SER-129）
		if c.函.结果 == "Text" || c.函.结果 == "文本" {
			v = c.文本化实参(v)
		}
		c.加(指令{K: "ret", A: v, T: c.函.结果})
	case "return-unit":
		c.加(指令{K: "retunit"})
	case "abort":
		// `--无异常` 降级：直接 rt_panic（三语言都已有）
		if len(n.List) >= 2 {
			v, err := c.表达式(n.List[1])
			if err != nil {
				return err
			}
			c.加(指令{K: "throw", A: v})
			c.加(指令{K: "retzero", T: c.函.结果})
		}
	case "throw":
		// §1.13.1：置异常标志后立刻从当前函数返回零值；
		// 调用点的 errcheck 会把控制流继续往上抛
		if len(n.List) >= 2 {
			v, err := c.表达式(n.List[1])
			if err != nil {
				return err
			}
			c.加(指令{K: "raise", A: v})
			if k := len(c.try栈); k > 0 {
				// 本层的 `尝试` 段接住了：直接跳到它的出错段，
				// 跳过抛出点之后的语句（这才是「短路」）
				c.加(指令{K: "errjump", A: c.try栈[k-1]})
			} else {
				// 零值要按目标语言写（Go 的空串、C 的 NULL、Rust 的 String::new()），
				// 所以这里只发一条 retzero，交给渲染器决定
				c.加(指令{K: "retzero", T: c.函.结果})
			}
		}
	case "call":
		_, err := c.调用(n, false)
		return err
	case "print":
		for _, 参 := range n.List[1:] {
			v, err := c.表达式(参)
			if err != nil {
				return err
			}
			switch c.言类型(参) {
			case "Text":
				c.加(指令{K: "printtext", A: v})
			case "Float64":
				c.加(指令{K: "printf64", A: v})
			case "Bool":
				// 真假要按「真/假」打印，不能当整数（R-SER-131）
				c.加(指令{K: "printbool", A: v})
			default:
				c.加(指令{K: "printi64", A: v})
			}
		}
	case "asm":
		// `系统：` 容器：段体照常走语句（§1.15.1）
		if b := 找子句(n, "body"); b != nil {
			for _, st := range b.List[1:] {
				if err := c.发语句(st); err != nil {
					return err
				}
			}
		}
	case "interrupt":
		return fmt.Errorf("「中断」是系统层硬件内置（手册 §1.15.1），只对裸机/特定平台有意义，当前目标不生成代码")
	case "fence":
		c.加(指令{K: "fence"})
		return nil
	case "inline":
		return nil
	case "inline-asm":
		// §1.4.6：汇编段内全部字节原样保留，交给后端按目标平台处理
		if len(n.List) >= 2 {
			c.加(指令{K: "asm", A: n.List[1].Atom})
		}
	case "try":
		return c.发try(n)
	case "parallel":
		// §1.6.5：段内每条赋值句一个任务，段尾隐式 join。
		// 这里只标出任务边界，真并发还是串行由渲染层按目标语言决定
		// （Go 用 goroutine + WaitGroup，C/Rust/LLVM 暂按序执行，见 docs/parallel.md）。
		if b := 找子句(n, "body"); b != nil {
			任务 := b.List[1:]
			c.加(指令{K: "par_begin", A: fmt.Sprint(len(任务))})
			for _, st := range 任务 {
				c.加(指令{K: "par_task_begin"})
				if err := c.发语句(st); err != nil {
					return err
				}
				c.加(指令{K: "par_task_end"})
			}
			c.加(指令{K: "par_end", A: fmt.Sprint(len(任务))})
		}
	case "lock":
		// 锁名要传到渲染层才能发真加锁（§1.11.4）；串行目标里是空实现
		if len(n.List) > 1 {
			c.加(指令{K: "lock", A: n.List[1].Atom})
		}
	case "unlock":
		if len(n.List) > 1 {
			c.加(指令{K: "unlock", A: n.List[1].Atom})
		}
	case "chan-send":
		// 有界队列阻塞发送（§1.11.5）：Go 是 `ch <- v`，容量满时天然阻塞
		if len(n.List) < 2 {
			return nil
		}
		值 := "0"
		if len(n.List) >= 3 {
			v, err := c.表达式(n.List[2])
			if err != nil {
				return err
			}
			值 = v
		}
		c.加(指令{K: "chansend", A: n.List[1].Atom, B: 值})
	case "chan-receive":
		// 阻塞接收：队列空时等发送方（§1.11.5）
		if len(n.List) < 3 {
			return nil
		}
		c.加(指令{K: "chanrecv", A: n.List[2].Atom, B: n.List[1].Atom})
	case "atomic-加":
		if len(n.List) < 3 {
			return nil
		}
		名 := n.List[1].Atom
		v, err := c.表达式(n.List[2])
		if err != nil {
			return err
		}
		// §1.11.7：`原子加` 必须是真原子。早先展开成「读-加-写」三条普通指令，
		// 串行时看不出问题，Go 目标改成真并发后立刻丢更新（200000 变 104254，R-SER-170）
		c.加(指令{K: "atomicadd", A: 名, B: v, T: c.类型(名)})
	case "match":
		// 匹配编译成 if / else-if 链（R-SER-135）：
		// 原来的 loop + loopcheck "0" 生成 `if !(false) { break }` → 恒真跳出，整个 match 体被跳过。
		if len(n.List) < 2 {
			return nil
		}
		主, err := c.表达式(n.List[1])
		if err != nil {
			return err
		}
		主类型 := c.言类型(n.List[1])
		// 带标签类型判别（§1.8.2.2）：比较的是 tag，不是载荷值。
		// 生成 `rt_opt_tag(甲)` 与情形 tag 比较（有值=1 / 无值=0）。
		if strings.HasPrefix(主类型, "(opt ") || strings.HasPrefix(主类型, "可选") ||
			strings.HasPrefix(主类型, "(result ") || strings.HasPrefix(主类型, "成败") {
			原 := 主
			主 = c.新名()
			c.加(指令{K: "call", A: 主, B: "rt_opt_tag", P: []string{原}, T: "Int64"})
		}
		文本 := c.言类型(n.List[1]) == "Text"
		// 布尔情形（`情形真`/`情形假`）的比较要出 true/false，不能出 1/0：
		// go 会报 `true != 0`、llvm 会报 i1 对 i64（R-SER-201）
		布尔 := c.言类型(n.List[1]) == "Bool"
		层 := 0
		var 其他 *sir.Node
		for _, 子 := range n.List[2:] {
			if len(子.List) == 0 {
				continue
			}
			switch 子.List[0].Atom {
			case "case":
				if len(子.List) < 2 {
					continue
				}
				模, err := c.表达式(子.List[1])
				if err != nil {
					return err
				}
				// 可选/成败的情形标签：本版值就是内部值，`情形值/情形成功` 恒成立、
				// `情形无/情形失败` 恒不成立（§1.8.2.2 / R-SER-137）
				// Str 表示文本字面量（`情形「甲」`）。它的 Atom 也是非空的（内容是「甲」），
				// 若不排除，会被下面「成员名」的逻辑当成标签，把 `"甲"` 换成 `1`（R-SER-200）
				// true/false 是布尔字面量（SIR 里就是 `(case true ...)`），不是成员名；
				// 落到成员名逻辑会被改成 `模 = 1`，条件变成 `开关 == 1`（bool 对 int，R-SER-201）
				是布尔 := 子.List[1].Atom == "true" || 子.List[1].Atom == "false" ||
					子.List[1].Atom == "真" || 子.List[1].Atom == "假"
				if 标 := 子.List[1].Atom; 标 != "" && !是整数(标) && !子.List[1].Str && !是布尔 {
					// 带标签类型的情形名已在 lower 层换成 tag 数字（阶段 E）：
					// 到这里仍是标识符的说明它是枚举成员/常数/普通文本，不走 tag 逻辑。
				}
				if 布尔 {
					switch 模 {
					case "1":
						模 = "true"
					case "0":
						模 = "false"
					}
				}
				条件 := c.新名()
				op := "eq"
				if 文本 {
					op = "teq"
				}
				c.加(指令{K: "cmp", A: 条件, B: op, P: []string{主, 模}, T: "Bool"})
				c.加(指令{K: "if", A: 条件})
				层++
				if b := 找子句(子, "body"); b != nil {
					if err := c.发组(b.List[1:]); err != nil {
						return err
					}
				}
				c.加(指令{K: "else"})
			case "else", "其他":
				其他 = 子
			}
		}
		if 其他 != nil {
			if b := 找子句(其他, "body"); b != nil {
				if err := c.发组(b.List[1:]); err != nil {
					return err
				}
			}
		}
		for ; 层 > 0; 层-- {
			c.加(指令{K: "endif"})
		}
	}
	return nil
}

func (c *三地址) 发组(ns []*sir.Node) error {
	for _, n := range ns {
		if err := c.发语句(n); err != nil {
			return err
		}
	}
	return nil
}

// 表达式 发出一条或多条指令，返回结果寄存器/名字。
func (c *三地址) 表达式(n *sir.Node) (string, error) {
	if n == nil {
		return "0", nil
	}
	if n.Str {
		名 := c.新名()
		c.加(指令{K: "textlit", A: 名, B: n.Atom})
		return 名, nil
	}
	if n.Atom != "" {
		// 常数段（§1.5）：四目标统一内联成字面量（R-SER-133）
		if 值, ok := c.常数[n.Atom]; ok {
			return 值, nil
		}
		if 是整数(n.Atom) {
			return n.Atom, nil
		}
		if _, err := strconv.ParseFloat(n.Atom, 64); err == nil {
			return n.Atom, nil
		}
		switch n.Atom {
		// 注意：这里必须返回 "1"/"0" 而不是 "true"/"false"。
		// `断言【真】` 在四个后端都生成 `x != 0` 形式的检查，改成 true/false 会让它变成
		// `true != 0`（go: mismatched types）。布尔情形（R-SER-201）的修复要在渲染层
		// 按类型做，不能在字面量这一层改——那会波及所有用布尔的上下文。
		case "true":
			return "1", nil
		case "false":
			return "0", nil
		}
		return n.Atom, nil
	}
	if len(n.List) == 0 {
		return "0", nil
	}
	switch n.List[0].Atom {
	case "atomic-加", "atomic-换":
		// 表达式形态返回旧值（§1.11.6）。语句形态走发语句，旧值丢弃。
		if len(n.List) < 3 {
			return "0", nil
		}
		名 := n.List[1].Atom
		v, err := c.表达式(n.List[2])
		if err != nil {
			return "", err
		}
		临 := c.新名()
		操作 := "atomicaddv"
		if n.List[0].Atom == "atomic-换" {
			操作 = "atomicswapv"
		}
		c.加(指令{K: 操作, A: 临, B: 名, C: v, T: c.类型(名)})
		c.变量[临] = c.类型(名)
		return 临, nil
	case "err-text":
		// `出错：` 段里自动绑定的 `错误`（§1.12.2）
		名 := c.新名()
		c.加(指令{K: "call", A: 名, B: "rt_err_text", P: nil, T: "Text"})
		c.变量[名] = "Text"
		return 名, nil
	case "binary":
		return c.二元(n)

	case "unary":
		if len(n.List) < 3 {
			return "0", nil
		}
		v, err := c.表达式(n.List[2])
		if err != nil {
			return "", err
		}
		名 := c.新名()
		switch n.List[1].Atom {
		case "不是":
			// 逻辑非：结果是真假（手册 §1.4.1 词表，不是 → 取反真假）
			c.加(指令{K: "cmp", A: 名, B: "not", P: []string{v}, T: "Bool"})
		case "not", "取反":
			// 按位取反：结果是整数，Go 用 ^、C 用 ~、Rust 用 !（R-SER-130）
			c.加(指令{K: "bin", A: 名, B: "bnot", P: []string{v}, T: "Int64"})
		case "neg", "负":
			c.加(指令{K: "bin", A: 名, B: "neg", P: []string{v}, T: c.类型(v)})
		default:
			return v, nil
		}
		return 名, nil
	case "call":
		return c.调用(n, true)
	case "array-literal":
		// 定长数组构造：类型串带长度，元素值逐个给出（§1.8.2.1）
		if len(n.List) < 3 {
			return "0", nil
		}
		类 := c.类型文(n.List[1])
		元, 长, ok := 数组形状(类)
		if !ok || 长 == "" {
			return c.零(类), nil
		}
		数 := 0
		if v := n.List[2]; v != nil && v.Atom != "" {
			if k, err := strconv.Atoi(v.Atom); err == nil {
				数 = k
			}
		}
		名 := c.新名()
		项 := make([]string, 0, 数)
		for i := 0; i < 数; i++ {
			子 := n.At(3 + i)
			if 子 == nil {
				项 = append(项, c.零(元))
				continue
			}
			v, err := c.表达式(子)
			if err != nil {
				return "", err
			}
			项 = append(项, v)
		}
		c.加(指令{K: "arr-lit", A: 名, P: 项, T: "(array " + 元 + " " + 长 + ")"})
		return 名, nil
	case "collection":
		return c.集合(n)
	case "index":
		if len(n.List) < 3 {
			return "0", nil
		}
		表, err := c.表达式(n.List[1])
		if err != nil {
			return "", err
		}
		idx, err := c.表达式(n.List[2])
		if err != nil {
			return "", err
		}
		名 := c.新名()
		if 元, 长, ok := 数组形状(c.类型(表)); ok && 长 != "" {
			c.加(指令{K: "arr-get", A: 名, B: 表, P: []string{idx}, T: 元})
			if c.函 != nil && len(c.try栈) == 0 {
				c.加(指令{K: "errcheck", T: c.函.结果})
			}
			return 名, nil
		}
		元型, 取 := "Int64", "rt_get"
		表型 := c.类型(表)
		if 元, ok := 单参型(表型, "list"); ok {
			switch 元 {
			case "Float64", "小数":
				元型, 取 = "Float64", "rt_fget"
			case "Text", "文本":
				元型, 取 = "Text", "rt_tget"
			case "Bool", "真假":
				元型, 取 = "Bool", "rt_bget" // 布尔列表元素存为 int64 (0/1)
			case "Int64", "Nat64", "整数", "正整数", "Char", "字符", "Record":
				元型, 取 = "Int64", "rt_get"
			default:
				// 元素是记录：槽里放记录指针，取出来就是记录本身（元型留记录名，
				// 下游字段访问要靠它算出正确类型）
				元型, 取 = 元, "rt_rget"
			}
		}
		c.加(指令{K: "call", A: 名, B: 取, P: []string{表, idx}, T: 元型})
		c.变量[名] = 元型 // 文本化等调用点靠它区分 float/int（R-SER-428）
		return 名, nil
	case "field":
		if len(n.List) < 3 {
			return "0", nil
		}
		基, err := c.表达式(n.List[1])
		if err != nil {
			return "", err
		}
		名 := c.新名()
		字段类型 := "Int64"
		基类型 := ""
		if len(n.List[1].List) == 0 {
			基类型 = c.变量[n.List[1].Atom]
		}
		for _, f := range c.程.记录[基类型] {
			if f.名 == n.List[2].Atom {
				字段类型 = f.类型
			}
		}
		c.加(指令{K: "decl", A: 名, B: "field", T: 字段类型, C: 基 + "." + n.List[2].Atom})
		c.函.指令[len(c.函.指令)-1].C = 基 + "." + n.List[2].Atom
		return 名, nil
	case "list-literal":
		名 := c.新名()
		元型 := "Int64"
		for _, 元 := range n.List[1:] {
			if 元.Str {
				元型 = "Text"
				break
			}
			if strings.Contains(元.Atom, ".") {
				元型 = "Float64"
				break
			}
			if 元.Atom == "true" || 元.Atom == "false" {
				元型 = "Bool" // 布尔列表元素存为 int64 (0/1)，switch 匹配 case "Bool" 分派到 rt_new_blist
				break
			}
			// 记录列表：降级层把记录构造发成 `(call <记录名> (labeled 字段 值)…)`
			if 元.Head() == "call" && 元.At(1) != nil {
				if _, ok := c.程.记录[元.At(1).Atom]; ok {
					元型 = "Record"
					break
				}
			}
			// 元素是记录变量时按变量类型判定
			if 元.Atom != "" {
				if _, ok := c.程.记录[c.变量[元.Atom]]; ok {
					元型 = "Record"
					break
				}
			}
		}
		构造, 推入 := "rt_new_list", "rt_push"
		switch 元型 {
		case "Float64":
			构造, 推入 = "rt_new_flist", "rt_fpush"
		case "Text":
			构造, 推入 = "rt_new_tlist", "rt_tpush"
		case "Bool":
			构造, 推入 = "rt_new_blist", "rt_bpush"
		case "Record":
			构造, 推入 = "rt_new_rlist", "rt_rpush" // 记录列表走专用槽
		}
		c.加(指令{K: "call", A: 名, B: 构造, T: "(list " + 元型 + ")"})
		for _, 元 := range n.List[1:] {
			v, err := c.表达式(元)
			if err != nil {
				return "", err
			}
			c.加(指令{K: "call", B: 推入, P: []string{名, v}, T: "Unit"})
		}
		return 名, nil
	case "zero":
		t := "Int64"
		if len(n.List) >= 2 {
			t = c.类型文(n.List[1])
		}
		名 := c.新名()
		c.加(指令{K: "decl", A: 名, B: c.零(t), T: t})
		return 名, nil
	case "address":
		// §1.15 取数组元素地址：`甲的第1项的地址` → `&jia[i]`（R-SER-362）
		if len(n.List) >= 2 {
			if 内 := n.List[1]; len(内.List) >= 3 && 内.List[0].Atom == "index" {
				基, err := c.表达式(内.List[1])
				if err != nil {
					return "", err
				}
				索, err := c.表达式(内.List[2])
				if err != nil {
					return "", err
				}
				名 := c.新名()
				c.加(指令{K: "arraddr", A: 名, B: 基, C: 索, T: 数组元素型(c.言类型(内.List[1]))})
				return 名, nil
			}
		}
		// §1.15 取地址：`甲的地址` → `&jia` / `&mut env.jia`
		if len(n.List) >= 2 {
			v, err := c.表达式(n.List[1])
			if err != nil {
				return "", err
			}
			名 := c.新名()
			c.加(指令{K: "addr", A: 名, B: v, T: c.言类型(n.List[1])})
			return 名, nil
		}
	case "deref":
		// §1.15 解引用读：`指针的取值` → `*p`（Rust 要 unsafe 块）
		if len(n.List) >= 2 {
			v, err := c.表达式(n.List[1])
			if err != nil {
				return "", err
			}
			名 := c.新名()
			c.加(指令{K: "addrload", A: 名, B: v, T: 元素类型(c.言类型(n.List[1]))})
			return 名, nil
		}
	case "cast":
		// (cast 值 目标类型)：先算值，再按目标类型发一条 cast 指令
		if len(n.List) >= 3 {
			v, err := c.表达式(n.List[1])
			if err != nil {
				return "", err
			}
			目 := c.类型文(n.List[2])
			// 源类型按**实参节点**推断：c.类型 只认变量名，SSA 临时名一律
			// 回 Int64，于是 `转换〈整数〉【小数式】` 会被判成同类型直接省掉，
			// Go 侧就生成 `var t7 int64 = t6 / 2`（t6 是 float64，R-SER-164）
			源 := c.言类型(n.List[1])
			if 目 == 源 {
				return v, nil
			}
			名 := c.新名()
			c.加(指令{K: "cast", A: 名, B: v, C: 目, T: 源})
			// 结果名必须登记类型：后续二元指令靠它决定结果类型
			c.变量[名] = 目
			return 名, nil
		}
	case "paren", "labeled":
		if len(n.List) >= 2 {
			return c.表达式(n.List[len(n.List)-1])
		}
	case "enum-member":
		return "0", nil
	}
	return "0", nil
}

// 零数组 给出定长数组的全零字面量（§1.8.2.1 零值填充）。
func (c *三地址) 零数组(元素, 长 string) string {
	n, err := strconv.Atoi(长)
	if err != nil || n <= 0 {
		return "0"
	}
	零 := c.零(元素)
	部 := make([]string, n)
	for i := range 部 {
		部[i] = 零
	}
	return "[" + strings.Join(部, ",") + "]"
}

// 发try 发射 `尝试：…出错：…收尾：…段结束。`（§1.13.2），
// 语义与 LLVM 后端一致：保存并清空标志 → 体 → 看标志决定是否走出错段 → 收尾 → 恢复。
func (c *三地址) 发try(n *sir.Node) error {
	体 := 找子句(n, "body")
	捕获 := 找子句(n, "catch")
	收尾 := 找子句(n, "finally")
	if 捕获 == nil && 收尾 == nil {
		if 体 != nil {
			return c.发组(体.List[1:])
		}
		return nil
	}
	保存 := c.新名()
	标签 := c.新名()
	序 := len(c.函.指令)
	c.加(指令{K: "errtry", A: 保存, B: 标签})
	c.try栈 = append(c.try栈, 标签)
	defer func() { c.try栈 = c.try栈[:len(c.try栈)-1] }()
	if 体 != nil {
		if err := c.发组(体.List[1:]); err != nil {
			return err
		}
	}
	c.加(指令{K: "errtryend", A: 标签})
	// 尝试体里的局部声明要提到循环块外面预声明：Go 的 `:=` 和 Rust 的 `let`
	// 作用域都在块内，而抛出会 break 出块，块外的语句还得看见这些变量
	for _, 条 := range c.函.指令[序+1:] {
		if 条.K == "decl" && 条.A != "" {
			c.函.指令[序].P = append(c.函.指令[序].P, 条.A+"\x00"+条.T)
		}
	}
	if 捕获 != nil {
		c.加(指令{K: "if", A: "rt_err_peek() != 0"})
		c.加(指令{K: "errcatchclear"})
		if 内 := 找子句(捕获, "body"); 内 != nil {
			if err := c.发组(内.List[1:]); err != nil {
				return err
			}
		}
		c.加(指令{K: "errcatch"})
	}
	if 收尾 != nil {
		if 内 := 找子句(收尾, "body"); 内 != nil {
			if err := c.发组(内.List[1:]); err != nil {
				return err
			}
		}
	}
	c.加(指令{K: "errrestore", A: 保存})
	return nil
}

func (c *三地址) 零(t string) string {
	switch t {
	case "Text", "文本":
		return `"`
	case "Float64", "小数":
		return "0.0"
	case "Bool", "真假":
		return "0"
	}
	if 元, 长, ok := 数组形状(t); ok && 长 != "" {
		return c.零数组(元, 长)
	}
	if strings.HasPrefix(t, "(list") || strings.HasPrefix(t, "list") {
		return "nil"
	}
	return "0"
}

func (c *三地址) 二元(n *sir.Node) (string, error) {
	if len(n.List) < 4 {
		return "0", nil
	}
	op := n.List[1].Atom
	// 并且/或者 必须短路（§1.7.4）：右侧只在需要时求值。
	if op == "and" || op == "并且" || op == "or" || op == "或者" {
		return c.短路(n, op)
	}
	左, err := c.表达式(n.List[2])
	if err != nil {
		return "", err
	}
	右, err := c.表达式(n.List[3])
	if err != nil {
		return "", err
	}
	左言 := c.言类型(n.List[2])
	右言 := c.言类型(n.List[3])
	名 := c.新名()
	// §1.15 指针偏移：按字节、不改类型（R-SER-361）
	if (op == "add" || op == "加上") && strings.HasPrefix(左言, "(ptr ") {
		c.加(指令{K: "ptradd", A: 名, B: 左, C: 右, T: 元素类型(左言)})
		return 名, nil
	}
	switch op {
	case "concat", "连接":
		左, 右 = c.文本化实参(左), c.文本化实参(右)
		c.加(指令{K: "call", A: 名, B: "rt_concat", P: []string{左, 右}, T: "Text"})
		return 名, nil
	case "eq", "ne", "等于", "不等于":
		if 左言 == "Text" || 右言 == "Text" {
			b := "teq"
			if op == "ne" || op == "不等于" {
				b = "tne"
			}
			c.加(指令{K: "cmp", A: 名, B: b, P: []string{左, 右}, T: "Bool"})
			return 名, nil
		}
		指令操作 := "eq"
		if op == "ne" || op == "不等于" {
			指令操作 = "ne"
		}
		c.加(指令{K: "cmp", A: 名, B: 指令操作, P: []string{左, 右}, T: "Bool"})
		return 名, nil
	case "gt", "lt", "ge", "le", "大于", "小于", "不小于", "不大于":
		换 := map[string]string{"gt": "gt", "lt": "lt", "ge": "ge", "le": "le",
			"大于": "gt", "小于": "lt", "不小于": "ge", "不大于": "le"}[op]
		// 文本的大小比较必须走字典序：C 里 `a > b` 比的是指针地址（R-SER-145）
		if 左言 == "Text" || 右言 == "Text" {
			c.加(指令{K: "cmp", A: 名, B: "t" + 换, P: []string{左, 右}, T: "Bool"})
			return 名, nil
		}
		c.加(指令{K: "cmp", A: 名, B: 换, P: []string{左, 右}, T: "Bool"})
		return 名, nil
	case "and", "并且":
		c.加(指令{K: "cmp", A: 名, B: "and", P: []string{左, 右}, T: "Bool"})
		return 名, nil
	case "or", "或者":
		c.加(指令{K: "cmp", A: 名, B: "or", P: []string{左, 右}, T: "Bool"})
		return 名, nil
	}
	结果 := "Int64"
	if 左言 == "Float64" || 右言 == "Float64" {
		结果 = "Float64"
	} else if 左言 == "Text" || 右言 == "Text" {
		结果 = "Text"
	}
	换 := map[string]string{
		"add": "add", "加上": "add", "sub": "sub", "减去": "sub", "mul": "mul", "乘以": "mul",
		"div": "div", "除以": "div", "mod": "mod", "取余": "mod",
		"shl": "shl", "左移": "shl", "shr": "shr", "右移": "shr",
		"band": "band", "按位与": "band", "bor": "bor", "按位或": "bor",
		"bxor": "bxor", "按位异或": "bxor",
	}[op]
	if 换 == "" {
		换 = "add"
	}
	c.加(指令{K: "bin", A: 名, B: 换, P: []string{左, 右}, T: 结果})
	return 名, nil
}

// 短路 把「并且」「或者」发成条件分支：右侧只在左侧不够用时才求值（§1.7.4）。
// 结果落在 Bool 临时变量里，两个分支各自只写一次。
func (c *三地址) 短路(n *sir.Node, op string) (string, error) {
	左, err := c.表达式(n.List[2])
	if err != nil {
		return "", err
	}
	名 := c.新名()
	c.变量[名] = "Bool"
	c.加(指令{K: "decl", A: 名, B: 布尔字面(左), T: "Bool"})
	是或 := op == "or" || op == "或者"
	条件 := 名
	if 是或 {
		条件 = "!" + 名
	}
	c.加(指令{K: "if", A: 条件})
	右, err := c.表达式(n.List[3])
	if err != nil {
		return "", err
	}
	c.加(指令{K: "assign", A: 名, B: 右, T: "Bool"})
	c.加(指令{K: "endif"})
	return 名, nil
}

func (c *三地址) 集合(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	op := n.List[1].Atom
	名 := c.新名()
	switch op {
	case "len-text", "字数":
		v, err := c.表达式(n.List[2])
		if err != nil {
			return "", err
		}
		c.加(指令{K: "call", A: 名, B: "rt_text_len", P: []string{v}, T: "Int64"})
		return 名, nil
	case "len-list", "项数":
		e := n.List[2]
		// 定长数组的长度是编译期常量，不需要运行时调用（§1.8.2.1）
		if _, 长, ok := 数组形状(c.言类型(e)); ok && 长 != "" {
			return 长, nil
		}
		v, err := c.表达式(e)
		if err != nil {
			return "", err
		}
		函数 := "rt_len"
		if c.言类型(e) == "Text" {
			// 文本取字符数，列表取元素个数：两者运行时函数不同
			函数 = "rt_text_len"
		} else if 列表槽型(c.言类型(e)) == "Record" {
			// 记录列表的槽是记录指针，长度要读自己的结构体
			函数 = "rt_rlen"
		}
		c.加(指令{K: "call", A: 名, B: 函数, P: []string{v}, T: "Int64"})
		return 名, nil
	case "slice", "截取":
		if len(n.List) < 5 {
			return "0", nil
		}
		a, err := c.表达式(n.List[2])
		if err != nil {
			return "", err
		}
		起, err := c.表达式(n.List[3])
		if err != nil {
			return "", err
		}
		止, err := c.表达式(n.List[4])
		if err != nil {
			return "", err
		}
		c.加(指令{K: "call", A: 名, B: "rt_slice", P: []string{a, 起, 止}, T: "Text"})
		return 名, nil
	}
	return "0", nil
}

func (c *三地址) 调用(n *sir.Node, 要值 bool) (string, error) {
	if len(n.List) < 2 {
		return "0", nil
	}
	名 := n.List[1].Atom
	实参 := n.List[2:]
	// 内存内置按手册 L1504「实现随 bare 推迟」排在裸机目标之后：
	// 语法与语义合法，但当前不生成代码——明确报错，不许静默返回 0
	if 中文, ok := emit内存内置[名]; ok {
		return "", fmt.Errorf("「%s」是系统层内存内置（手册 §1.10 L1504，实现随 bare 推迟），当前目标不生成代码", 中文)
	}
	if 中文, ok := emit系统内置[名]; ok {
		return "", fmt.Errorf("「%s」是系统层硬件内置（手册 §1.15），只对裸机/特定平台有意义，当前目标不生成代码", 中文)
	}
	// 枚举/联合构造：`数值【大值：1】` → (call shu_zhi (labeled da_zhi 1))，
	// 结果就是成员标签常量（R-SER-136）
	if _, ok := c.程.枚举[名]; ok {
		for _, 参 := range 实参 {
			if len(参.List) >= 2 && 参.List[0].Atom == "labeled" {
				return 参.List[1].Atom, nil
			}
		}
		if len(实参) == 1 {
			return c.表达式(实参[0])
		}
		return "0", nil
	}
	if c.程.泛型名[名] {
		实例名, err := c.单态实例(名, 实参)
		if err != nil {
			return "", err
		}
		名 = 实例名
	}
	var 已发 []string
	for _, 参 := range 实参 {
		v, err := c.表达式(参)
		if err != nil {
			return "", err
		}
		已发 = append(已发, v)
	}
	switch 名 {
	// 数学内置（§1.4.1）
	case "绝对值":
		return c.内置调用(已发, "rt_abs_i", "Int64"), nil
	case "最大值":
		return c.内置调用(已发, "rt_max_i", "Int64"), nil
	case "最小值":
		return c.内置调用(已发, "rt_min_i", "Int64"), nil
	case "幂":
		return c.内置调用(已发, "rt_pow_i", "Int64"), nil
	case "平方根":
		return c.内置调用(已发, "rt_sqrt_d", "Float64"), nil
	case "取整":
		// 实参已经是整数时取整就是它自己：rt_trunc_i 只接受 f64，
		// 传整数会生成 `cannot use t (int64) as float64` 的 Go 代码。
		// 判据看实参**节点**的类型（字面量带小数点的不算整数）——
		// 只看已发名字的话，`取整【3.7】` 里的 "3.7" 会被当成 Int64 直接返回。
		if len(实参) == 1 && c.言类型(实参[0]) == "Int64" && !strings.Contains(实参[0].Atom, ".") {
			return 已发[0], nil
		}
		return c.内置调用(已发, "rt_trunc_i", "Int64"), nil
	case "寻找子串":
		return c.内置调用(已发, "rt_text_find", "Int64"), nil
	case "替换子串":
		return c.内置调用(已发, "rt_text_replace", "Text"), nil
	case "比较文本":
		return c.内置调用(已发, "rt_text_cmp", "Int64"), nil
	case "位模式":
		return c.内置调用(已发, "rt_text_to_hexnum", "Int64"), nil
	case "十六进制":
		return c.内置调用(已发, "rt_i64_to_hex", "Text"), nil
	case "二进制":
		return c.内置调用(已发, "rt_i64_to_bin", "Text"), nil
	case "读取文本":
		return c.内置调用(已发, "rt_read_text", "Text"), nil
	case "写入文本":
		return c.内置调用(已发, "rt_write_text", "Unit"), nil
	case "读取参数":
		return c.内置调用(已发, "rt_read_arg", "Text"), nil
	case "写入错误":
		return c.内置调用(已发, "rt_write_err", "Unit"), nil
	case "读取环境":
		return c.内置调用(已发, "rt_read_env", "Text"), nil
	case "启动程序":
		return c.内置调用(已发, "rt_spawn", "Int64"), nil
	case "等待程序":
		return c.内置调用(已发, "rt_wait", "Int64"), nil
	case "打开连接":
		return c.内置调用(已发, "rt_connect", "Int64"), nil
	case "发送文本":
		return c.内置调用(已发, "rt_send_text", "Int64"), nil
	case "接收文本":
		return c.内置调用(已发, "rt_recv_text", "Text"), nil
	case "关闭连接":
		return c.内置调用(已发, "rt_close_conn", "Unit"), nil
	case "当前时间":
		return c.内置调用(nil, "rt_now", "Int64"), nil
	case "休眠":
		return c.内置调用(已发, "rt_sleep_ms", "Unit"), nil
	case "随机整数":
		return c.内置调用(已发, "rt_rand_range", "Int64"), nil
	case "断言":
		if len(已发) >= 1 {
			// rt_assert 收 bool；实参可能被降级成 i64（真假按 i64 槽走），先按类型转一次
			名 := c.新名()
			c.加(指令{K: "cast", A: 名, B: 已发[0], T: c.言类型(实参[0]), C: "Bool"})
			c.加(指令{K: "call", B: "rt_assert", P: []string{名}, T: "Unit"})
			return "0", nil
		}
		return "0", nil
	case "终止":
		return c.内置调用(已发, "rt_exit", "Unit"), nil
	case "排序列表":
		return c.内置调用(已发, "rt_list_sort", "(list Int64)"), nil
	case "寻找列表":
		return c.内置调用(已发, "rt_list_find", "Int64"), nil
	case "字符", "zi_fu":
		if len(已发) >= 1 {
			if c.言类型(实参[0]) == "Text" {
				return 已发[0], nil
			}
			名 := c.新名()
			c.加(指令{K: "call", A: 名, B: "rt_text_from_char", P: []string{已发[0]}, T: "Text"})
			return 名, nil
		}
		return "\"\"", nil
	case "追加", "zhui_jia", "append":
		c.加(指令{K: "call", B: "rt_push", P: 已发, T: "Unit"})
		return "0", nil
	case "删除", "shan_chu", "remove":
		c.加(指令{K: "call", B: "rt_remove", P: 已发, T: "Unit"})
		return "0", nil
	case "插入", "cha_ru", "insert":
		c.加(指令{K: "call", B: "rt_insert", P: 已发, T: "Unit"})
		return "0", nil
	case "转换整数", "zhuan_huan_zheng_shu":
		if len(已发) >= 1 {
			名 := c.新名()
			// 源类型要按实参表达式推断：已发[0] 是寄存器名，c.类型 只认变量名，会一律回 Int64
			c.加(指令{K: "cast", A: 名, B: 已发[0], T: c.言类型(实参[0]), C: "Int64"})
			return 名, nil
		}
		return "0", nil
	case "转换小数", "zhuan_huan_xiao_shu":
		if len(已发) >= 1 {
			名 := c.新名()
			c.加(指令{K: "cast", A: 名, B: 已发[0], T: c.言类型(实参[0]), C: "Float64"})
			return 名, nil
		}
		return "0.0", nil
	case "转换字符", "zhuan_huan_zi_fu":
		if len(已发) >= 1 {
			名 := c.新名()
			c.加(指令{K: "call", A: 名, B: "rt_text_from_char", P: 已发[:1], T: "Text"})
			return 名, nil
		}
		return "\"\"", nil
	case "文本化", "wen_ben_u5316", "转换文本":
		if len(已发) >= 1 {
			名 := c.新名()
			函 := "rt_text_from_i64"
			判 := ""
			if len(实参) >= 1 {
				判 = c.言类型(实参[0])
			}
			if len(已发) >= 1 {
				if t := c.类型(已发[0]); t != "Int64" && t != "" {
					判 = t // 寄存器类型优先：取项结果是 Float64/Text 时不能按原始实参当整数
				}
			}
			if 判 == "Text" || 判 == "文本" {
				return 已发[0], nil
			}
			switch 判 {
			case "Bool", "真假":
				函 = "rt_text_from_bool"
			case "Float64", "小数":
				函 = "rt_text_from_f64"
			}
			c.加(指令{K: "call", A: 名, B: 函, P: 已发[:1], T: "Text"})
			return 名, nil
		}
		return "\"\"", nil
	case "连接", "lian_jie":
		if len(已发) >= 2 {
			名 := c.新名()
			文本化 := []string{c.文本化实参(已发[0]), c.文本化实参(已发[1])}
			c.加(指令{K: "call", A: 名, B: "rt_concat", P: 文本化, T: "Text"})
			return 名, nil
		}
		return "\"\"", nil
	case "字数", "len_text":
		if len(已发) >= 1 {
			名 := c.新名()
			c.加(指令{K: "call", A: 名, B: "rt_text_len", P: 已发[:1], T: "Int64"})
			return 名, nil
		}
		return "0", nil
	case "jie_qu", "截取":
		if len(已发) >= 3 {
			名 := c.新名()
			c.加(指令{K: "call", A: 名, B: "rt_slice", P: 已发[:3], T: "Text"})
			return 名, nil
		}
	}
	// 记录构造
	if _, ok := c.程.记录[名]; ok {
		槽 := c.新名()
		c.加(指令{K: "decl", A: 槽, B: "record", T: 名})
		for i, 参 := range 实参 {
			if len(参.List) < 3 || 参.List[0].Atom != "labeled" || i >= len(已发) {
				continue
			}
			c.加(指令{K: "assign", A: 槽 + "." + 参.List[1].Atom, B: 已发[i], T: "字段"})
		}
		return 槽, nil
	}
	// §1.4.1 的内置操作若在本后端没实现，必须编译期报错（R-SER-94）
	if _, 有 := c.程.签名[名]; !有 && lex.IsBuiltin(名) {
		return "", fmt.Errorf("内置操作「%s」在本版三目标后端未实现（§1.4.1）", 名)
	}
	// 普通函数/通用
	结 := c.程.签名[名]
	if 结 == "" {
		结 = "Unit"
	}
	// 带标签类型 helper（§1.8.2.2）：显式给出结果类型，否则当 Unit 不发返回值
	switch 名 {
	case "rt_opt_make":
		结 = "(opt Int64)"
	case "rt_opt_make_f":
		结 = "(opt Float64)" // 小数载荷：值类型是小数，表示仍是同一个 SOpt
	case "rt_opt_make_s":
		结 = "(opt Text)" // 文本载荷：`成败〈整数、文本〉` 的错误信息槽（§1.8.2 L1225）
	case "rt_opt_tag", "rt_opt_val":
		结 = "Int64"
	case "rt_opt_val_f", "rt_opt_checked_val_f":
		结 = "Float64"
	case "rt_opt_val_s", "rt_opt_checked_val_s":
		结 = "Text"
	case "rt_opt_checked_val":
		结 = "Int64"
	}
	if 要值 && 结 != "Unit" {
		临时 := c.新名()
		c.加(指令{K: "call", A: 临时, B: 名, P: 已发, T: 结})
		// 被调方可能抛出：标志非零就短路返回零值（§1.13 栈展开）
		c.加(指令{K: "errcheck", T: c.函.结果})
		return 临时, nil
	}
	c.加(指令{K: "call", B: 名, P: 已发, T: "Unit"})
	c.加(指令{K: "errcheck", T: c.函.结果})
	return "0", nil
}

// 类型记号 把类型串切成记号（ASCII 括号/空格/全角尖括号/顿号都是边界）。
func 类型记号(s string) []string {
	部 := []string{}
	起 := -1
	是边 := func(c rune) bool {
		return c == '(' || c == ')' || c == ' ' || c == '\t' || c == '〈' || c == '〉' || c == '、'
	}
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		if 是边(r[i]) {
			if 起 >= 0 {
				部 = append(部, string(r[起:i]))
				起 = -1
			}
			continue
		}
		if 起 < 0 {
			起 = i
		}
	}
	if 起 >= 0 {
		部 = append(部, string(r[起:]))
	}
	return 部
}

// 单态实例 按实参类型为泛型登记一份单态化实例（§1.13.3），返回实例名。
// 同一组实参类型只发一份：实例表既做去重，也让递归/多次调用共享代码。
func (c *三地址) 单态实例(名 string, 实参 []*sir.Node) (string, error) {
	f := c.程.泛型函数[名]
	if f == nil {
		return "", fmt.Errorf("泛型「%s」没有函数体（§1.13.3）", 名)
	}
	环境 := map[string]string{}
	for i, 参 := range 实参 {
		if i >= len(f.参数) {
			break
		}
		形 := f.参数[i].类型
		实 := 替换类型(c.言类型(参), c.环境)
		// 类型参数常嵌在容器里（`(list jia_xing)`），只查顶层名字永远配不上（R-SER-273）
		配型(形, 实, f.类型参数, 环境)
	}
	for 参 := range f.类型参数 {
		if v, ok := 环境[参]; ok && f.类型参数[v] {
			return "", fmt.Errorf("E4020 泛型『%s』的类型参数「%s」在本处无法确定（实参类型仍是类型参数）", 名, 参)
		}
	}
	// 实例名 = 原名 + 按类型参数名排序的类型后缀，保证同一组类型稳定同一份代码
	键 := make([]string, 0, len(环境))
	for 参 := range 环境 {
		键 = append(键, 参)
	}
	sortStrings(键)
	名部 := make([]string, 0, len(键))
	for _, 参 := range 键 {
		名部 = append(名部, 实例编码(环境[参]))
	}
	实例名 := 名 + "__" + strings.Join(名部, "_")
	if !c.程.实例[实例名] {
		c.程.实例[实例名] = true
		c.程.待实例 = append(c.程.待实例, 实例请求{函: f, 名: 实例名, 环境: 环境})
		c.程.签名[实例名] = 替换类型(f.结果, 环境)
	}
	return 实例名, nil
}

// 实例编码 把类型串编成可用作标识符的后缀：非字母数字下划线一律换成下划线。
// 三目标都要求函数名是标识符；`(list Int64)` 这种结构类型也必须能编码（R-SER-109）。
func 实例编码(t string) string {
	var b strings.Builder
	for _, r := range t {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "T"
	}
	return b.String()
}

// 内置调用 生成一个运行时调用指令并返回结果名。
func (c *三地址) 内置调用(已发 []string, 函数, 结果 string) string {
	if 结果 == "Unit" {
		// Unit 结果不能赋给变量（C 里会是 void 变量、Rust 里类型不符）
		c.加(指令{K: "call", B: 函数, P: 已发, T: "Unit"})
		// 内置也会抛出（除零、越界、溢出），抛出后必须短路，否则带着
		// 已置位的错误标志继续算，后面的下标/除法全建立在错值上（R-SER-212）
		c.加(指令{K: "errcheck", T: c.函.结果})
		return "0"
	}
	名 := c.新名()
	c.加(指令{K: "call", A: 名, B: 函数, P: 已发, T: 结果})
	c.加(指令{K: "errcheck", T: c.函.结果})
	return 名
}

func (c *三地址) 言类型(n *sir.Node) string {
	if n == nil {
		return "Int64"
	}
	if n.Str {
		return "Text"
	}
	if n.Atom != "" {
		if _, err := strconv.ParseFloat(n.Atom, 64); err == nil && !是整数(n.Atom) {
			return "Float64"
		}
		if t, ok := c.变量[n.Atom]; ok {
			return t
		}
		return "Int64"
	}
	if len(n.List) == 0 {
		return "Int64"
	}
	switch n.List[0].Atom {
	case "binary":
		if len(n.List) >= 4 {
			switch n.List[1].Atom {
			case "eq", "ne", "gt", "lt", "ge", "le", "and", "or", "等于", "不等于", "大于", "小于", "不小于", "不大于", "并且", "或者":
				return "Bool"
			case "concat", "连接":
				return "Text"
			}
			左 := c.言类型(n.List[2])
			右 := c.言类型(n.List[3])
			if 左 == "Float64" || 右 == "Float64" {
				return "Float64"
			}
			if 左 == "Text" || 右 == "Text" {
				return "Text"
			}
		}
	case "collection":
		switch n.List[1].Atom {
		case "len-text", "len-list", "字数", "项数":
			return "Int64"
		case "slice", "截取", "concat", "连接":
			return "Text"
		}
	case "list-literal":
		// 元素类型决定列表的运行时槽位（R-SER-06）：
		// 索引与长度都靠这个类型串分派，返回 Int64 会把记录列表发成整数列表。
		元型 := "Int64"
		for _, 元 := range n.List[1:] {
			if 元.Str {
				元型 = "Text"
				break
			}
			if strings.Contains(元.Atom, ".") {
				元型 = "Float64"
				break
			}
			if 元.Atom == "true" || 元.Atom == "false" {
				元型 = "Bool"
				break
			}
			if 元.Head() == "call" && 元.At(1) != nil {
				if _, ok := c.程.记录[元.At(1).Atom]; ok {
					元型 = "Record"
					break
				}
			}
			if 元.Atom != "" {
				if _, ok := c.程.记录[c.变量[元.Atom]]; ok {
					元型 = "Record"
					break
				}
			}
		}
		return "(list " + 元型 + ")"
	case "call":
		if len(n.List) >= 2 {
			名 := n.List[1].Atom
			if _, ok := c.程.记录[名]; ok {
				return 名
			}
			if c.程.规则 != nil {
				for _, f := range c.程.函数 {
					if f.名 == 名 {
						return f.结果
					}
				}
			}
			switch 名 {
			case "jie_qu", "截取", "连接", "字符", "zi_fu",
				// 内置名也要能推返回类型，否则 `读取参数【1】的项数` 这种一行写法
				// 会按「列表」发 rt_len，把 SText* 当成 SList*（R-SER-195）
				"读取参数", "读取文本", "文本化", "转换文本", "读取环境", "接收文本",
				"替换子串", "十六进制", "二进制", "错误文本":
				return "Text"
			case "排序列表":
				return "(list Int64)"
			case "转换整数", "寻找子串", "当前时间", "字数", "项数", "位模式":
				return "Int64"
			}
		}
	case "cast":
		if len(n.List) >= 3 {
			return c.类型文(n.List[2])
		}
	case "zero":
		if len(n.List) >= 2 {
			return c.类型文(n.List[1])
		}
	}
	return "Int64"
}

// EmitGo 把 `.sir` 翻成 Go 源码（T-M5-03）。
func EmitGo(root *sir.Node) (string, error) {
	p, err := 编译到三地址(root)
	if err != nil {
		return "", err
	}
	return 渲染Go(p), nil
}

// 例子集 返回可执行入口要跑的例段；没有例段时给一个空例（按零参数调用规则）。
func 例子集(p *程序) [][]*sir.Node {
	if len(p.例子) > 0 {
		return p.例子
	}
	return [][]*sir.Node{nil}
}

// 布尔字面 把 0/1 换成渲染器认得的布尔字面，方便 Go/Rust 生成合法源码。
func 布尔字面(值 string) string {
	switch 值 {
	case "1":
		return "true"
	case "0":
		return "false"
	}
	return 值
}

// 提升声明 把嵌套块内的 decl 提到函数入口，原位置改成 assign。
func 提升声明(条 []指令) []指令 {
	var 前 []指令
	出 := make([]指令, 0, len(条))
	深 := 0
	for _, x := range 条 {
		switch x.K {
		case "if", "loop", "try":
			深++
		case "endif", "loopend":
			深--
		}
		// 字段访问的初值依赖循环内变量（`学生的三科`），提到函数头就成了空右值：
		// 提升后 `t2 := ` 是非法代码，故 field 声明留在原位（R-SER-207）
		if x.K == "decl" && 深 > 0 && x.B != "field" {
			声明 := 指令{K: "decl", A: x.A, T: x.T}
			if x.B == "record" {
				声明.B = x.B
			}
			前 = append(前, 声明)
			出 = append(出, 指令{K: "assign", A: x.A, B: x.B, C: x.C, P: x.P, T: x.T})
			continue
		}
		出 = append(出, x)
	}
	if len(前) == 0 {
		return 条
	}
	return append(前, 出...)
}

// 文本化实参 把纯整数常量包成 rt_text_from_char，供文本位置使用。
// `连接【「甲行」、换行符【】】` 里换行符是字符码点 10，直接塞给 rt_concat 会
// `cannot use 10 as string`（R-SER-129）。
func (c *三地址) 文本化实参(v string) string {
	if _, 转错 := strconv.Atoi(v); 转错 != nil {
		return v
	}
	名 := c.新名()
	c.加(指令{K: "call", A: 名, B: "rt_text_from_char", P: []string{v}, T: "Text"})
	return 名
}

// 是枚举成员 判断名字是否是任一枚举/联合的成员（成员在常量表里，不是类型名）。
func (c *三地址) 是枚举成员(名 string) bool {
	for _, 成员们 := range c.程.枚举 {
		for _, m := range 成员们 {
			if m == 名 {
				return true
			}
		}
	}
	return false
}

// 元素类型 从 `(ptr T)` 取出 T；非指针原样返回（§1.15 系统层指针）。
func 元素类型(t string) string {
	if strings.HasPrefix(t, "(ptr ") && strings.HasSuffix(t, ")") {
		return strings.TrimSuffix(strings.TrimPrefix(t, "(ptr "), ")")
	}
	return t
}

// 数组元素型 从 `(array T N)` 取出 T；非数组原样返回。
func 数组元素型(t string) string {
	if strings.HasPrefix(t, "(array ") {
		余 := strings.TrimSuffix(strings.TrimPrefix(t, "(array "), ")")
		if i := strings.LastIndexByte(余, ' '); i > 0 {
			return 余[:i]
		}
	}
	return t
}
