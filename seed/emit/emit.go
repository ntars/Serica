// Package emit 把 `.sir`（L2 层）翻译成 LLVM IR 文本（手册 §4.4 T-M4-01）。
//
// 范围：整数/小数/真假/文本标量和记录、列表；控制流 if/loop/break/continue/try/parallel。
// 例外：catch/finally 分支暂不生成（M4 只保证正常路径），匹配段只支持整数与文本等值。
package emit

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"serica/seed/lex"
	"serica/seed/sir"
)

// 模块 保存一个 `.sir` 模块里发射需要的符号。
type 模块 struct {
	任务名  map[*sir.Node][]string // `并行` 节点 → 每条任务语句对应的 pthread 入口函数名
	任务定义 map[string]string      // 任务函数名 → 函数体，最后统一追加到模块末尾
	锁名   map[string]string      // `加锁`/`解锁` 的锁名 → 全局槽名 @g_mu_N
	锁序   []string               // 排序后的锁名，保证 IR 每次一致
	记录   map[string][]字段
	全局   map[string]字段
	函数   map[string]*函数
	通用   map[string]*函数
	实例   map[string]bool
	待实例  []实例请求
	系统前置 []*sir.Node // `系统：` 段的段体（§1.15），篇级前置语句
	输出名  []string    // `输出：` 段的名字，例段断言用来区分期望值与输入（§1.6.6）
	常数   map[string]string
	枚举   map[string][]string
	例子   [][]*sir.Node
	串    map[string]string
	串内容  map[string]string
	串序   []string
	已用块名 map[string]bool
	通道   []通道字段 // `通道：` 声明（§1.11.5）
	b    strings.Builder
	n    int
}

type 字段 struct {
	名  string
	类型 string
}

type 函数 struct {
	名    string
	参数   []字段
	结果   string
	体    *sir.Node
	类型参数 map[string]bool
}

type 变量 struct {
	槽  string // alloca 寄存器名
	类型 string // LLVM 类型
	言  string // Serica 类型名
}

// 言元素 取数组变量的元素类型（Serica 类型名）；非数组返回 Int64。
func (v *变量) 言元素() string {
	if 元, 长, ok := 数组形状(v.言); ok && 长 != "" {
		return 元
	}
	return "Int64"
}

type 上下文 struct {
	环境  map[string]string // 单态化环境：类型参数 → 实际类型串
	模   *模块
	函   *函数
	// 返回型 是**当前正在发出的函数**的 LLVM 返回类型。
	// 不能拿 c.llr(c.函.结果) 顶替：`发主函数` 为了拿到 rule 的参数表，
	// 把 c.函 设成了 rule，但此刻发的是 @main（返回 i32），
	// 于是 throw/调用错误检查生成 `ret i64 0`，clang 报
	// `value doesn't match function result type 'i32'`（R-SER-349）。
	返回型 string
	// Serica类型 名字 → SIR 类型文本（如 `(ptr Int64)`）。
	// `变量[名].言` 存的是 LLVM 类型（`i8*`），取不出指针元素（R-SER-360）。
	Serica类型 map[string]string
	出   strings.Builder
	入口  []string
	变量  map[string]*变量
	寄存器 map[string]string // 已发出的 SSA 名 → LLVM 类型
	块序  int
	当前  string
	已终  bool
	// try栈：当前所处的 `尝试` 段（§1.13.2）。抛出处需要知道跳到哪个
	// 出错段；栈空说明这一层没接住，按「逐层返回」往上抛。
	try栈 []try信息
	循环   []循环帧
	// 任务体 并行任务入口函数体内置位：那个函数的返回类型是 i8*，
	// 而 `函.结果` 为空（void），插 `异常检查` 会生成 `ret void` 与签名不符
	任务体 bool
	// 在捕获 进入 `出错：` 段后置位：段内读到的标志仍是「刚才那次抛出」，
	// 若在这里插异常检查会立刻又跳回本段，形成死循环（R-SER-214）
	在捕获 int
}

type 循环帧 struct {
	条件 string
	结束 string
}

// Emit 是入口：返回 LLVM IR 文本。
func Emit(root *sir.Node) (string, error) {
	m := &模块{
		任务名:  map[*sir.Node][]string{},
		任务定义: map[string]string{},
		锁名:   map[string]string{},
		记录:   map[string][]字段{}, 全局: map[string]字段{}, 函数: map[string]*函数{}, 通用: map[string]*函数{},
		实例: map[string]bool{},
		常数: map[string]string{}, 枚举: map[string][]string{},
		串: map[string]string{}, 串内容: map[string]string{}, 已用块名: map[string]bool{},
	}
	if err := m.收集(root); err != nil {
		return "", err
	}
	// 先扫出所有 `并行` 节点要给哪个 pthread 入口函数（LLVM 的调用必须先 declare）
	m.扫任务()
	m.扫锁()
	m.头()
	m.发整数检查runtime()
	if len(m.锁序) > 0 {
		// 锁槽：i64 的 0/1，配合 serica_lock 的 atomicrmw xchg 自旋
		for _, 槽 := range m.锁序 {
			m.b.WriteString(fmt.Sprintf("%s = global i64 0\n", m.锁名[槽]))
		}
		m.b.WriteString(`
define void @serica_lock(i64* %m) {
entry:
  br label %spin
spin:
  %old = atomicrmw xchg i64* %m, i64 1 seq_cst
  %free = icmp eq i64 %old, 0
  br i1 %free, label %done, label %spin
done:
  ret void
}

define void @serica_unlock(i64* %m) {
entry:
  store atomic i64 0, i64* %m seq_cst, align 8
  ret void
}
`)
	}
	// 记录类型必须在用到它的全局变量之前定义（LLVM IR 要求先声明后使用）
	for _, 名 := range m.记录序() {
		m.发类型(名)
	}
	for _, 名 := range m.全局序() {
		g := m.全局[名]
		初值 := "zeroinitializer"
		if g.类型 == "Unit" || g.类型 == "空" {
			m.b.WriteString(fmt.Sprintf("@g_%s = global i64 0\n", 名))
			continue
		}
		switch m.ll(g.类型) {
		case "double":
			初值 = "0.0"
		case "i8*":
			初值 = "null"
		case "i1":
			初值 = "0"
		}
		// 记录变量在 LLVM 里是 `%结构*`：null 会让第一次字段写穿到地址 0。
		// 给每条记录全局配一块静态存储，指针初值指向它（§1.8.3 值语义）。
		if 槽 := strings.TrimSuffix(m.槽类型(g.类型), "*"); strings.HasPrefix(槽, "%") && m.是记录名(槽) {
			m.b.WriteString(fmt.Sprintf("@g_%s_storage = global %s zeroinitializer\n", 名, 槽))
			m.b.WriteString(fmt.Sprintf("@g_%s = global %s @g_%s_storage\n", 名, 槽+"*", 名))
			continue
		}
		m.b.WriteString(fmt.Sprintf("@g_%s = global %s %s\n", 名, m.槽类型(g.类型), 初值))
	}
	// 通道（§1.11.5）：@g_ch_名 是不透明的 SericaChan*，在 main 里 new 出来
	for _, ch := range m.通道 {
		m.b.WriteString(fmt.Sprintf("@g_ch_%s = global i8* null\n", ch.名))
	}
	for _, 名 := range m.函数序() {
		文本, err := m.发函数(m.函数[名], nil, "")
		if err != nil {
			return "", fmt.Errorf("函数 %s：%w", 名, err)
		}
		m.b.WriteString(文本)
	}
	// 泛型不预发默认体：每份实例由调用点实参类型决定（真单态化，§1.13.3）
	for len(m.待实例) > 0 {
		求 := m.待实例[0]
		m.待实例 = m.待实例[1:]
		文本, err := m.发函数(求.函, 求.环境, 求.名)
		if err != nil {
			return "", fmt.Errorf("通用实例 %s：%w", 求.名, err)
		}
		m.b.WriteString(文本)
	}
	// main 先渲染到临时缓冲：pthread 入口函数既要调用用户函数（已定义），
	// 又要被 main 调用（要先可见）。本机 clang 不接受 declare+define 同名，
	// 唯一出路是靠定义顺序：函数 → 任务定义 → main（R-SER-186）
	var 主缓冲 strings.Builder
	原b := m.b
	m.b = 主缓冲
	if err := m.发主函数(); err != nil {
		return "", err
	}
	主文本 := m.b.String()
	m.b = 原b
	// 规则函数会被发两遍（一遍进函数表、一遍进 main 的调用点），
	// 所以任务体按函数名去重，否则 clang 报 invalid redefinition
	名序 := make([]string, 0, len(m.任务定义))
	for 名 := range m.任务定义 {
		名序 = append(名序, 名)
	}
	sort.Strings(名序)
	for _, 名 := range 名序 {
		m.b.WriteString(m.任务定义[名])
	}
	m.b.WriteString(主文本)
	m.尾()
	return m.b.String(), nil
}

func (m *模块) 收集(root *sir.Node) error {
	for _, 子 := range root.List {
		if len(子.List) == 0 {
			continue
		}
		switch 子.List[0].Atom {
		case "type":
			if len(子.List) < 3 {
				continue
			}
			名 := 子.List[1].Atom
			体 := 子.List[2]
			if 体.Atom != "" || len(体.List) == 0 {
				continue
			}
			if 体.List[0].Atom == "union" {
				// 联合按整数标签表示：成员序号即标签值（R-SER-136）
				var 成员 []string
				for _, m := range 体.List[1:] {
					if len(m.List) >= 2 {
						成员 = append(成员, m.List[1].Atom)
					}
				}
				m.枚举[名] = 成员
			}
			if 体.List[0].Atom == "enum" {
				var 成员 []string
				for _, m := range 体.List[1:] {
					成员 = append(成员, m.Atom)
				}
				m.枚举[名] = 成员
			}
			if 体.List[0].Atom == "record" {
				var 字段们 []字段
				for _, f := range 体.List[1:] {
					if len(f.List) >= 3 && f.List[0].Atom == "field" {
						字段们 = append(字段们, 字段{名: f.List[1].Atom, 类型: 类型串(f.List[2])})
					}
				}
				m.记录[名] = 字段们
			}
		case "func", "generic":
			函, err := 读函数(子)
			if err != nil {
				return err
			}
			// 通道元素类型由首次发送推断（§1.11.5），所以要先扫函数体
			if err := m.扫通道收发(子); err != nil {
				return err
			}
			if 子.List[0].Atom == "func" {
				m.函数[函.名] = 函
			} else {
				// 泛型按实参单态化：整数实例走 i64；非整数实例在 check 层被拒绝（E4020），
				// 不会在这里静默擦除成 i64（§1.13.3 / R-SER-113）
				m.通用[函.名] = 函
			}
		case "output":
			// `输出：` 段的名字：例段断言要拿它们区分期望值与输入（§1.6.6）
			for _, x := range 子.List[1:] {
				if x.Atom != "" {
					m.输出名 = append(m.输出名, x.Atom)
				}
			}
		case "asm":
			// `系统：` 段（§1.15）：段体是篇级前置语句，汇编块走 inline-asm
			if len(子.List) >= 2 {
				if b := 子.List[1]; b.Atom == "" {
					for _, st := range b.List {
						if st.Atom == "body" || (st.Atom == "" && len(st.List) > 0 && st.List[0].Atom == "body") {
							continue
						}
						m.系统前置 = append(m.系统前置, st)
					}
				}
			}
		case "chan-decl":
			// (chan-decl 名 容量 类型)：有界队列（§1.11.5）
			if len(子.List) < 3 {
				continue
			}
			容量 := 子.List[2].Atom
			if 容量 == "" {
				容量 = "0"
			}
			// 元素类型留空，等首次发送推断（§1.11.5）；显式写了的直接用
			类型 := ""
			已定 := false
			if len(子.List) >= 4 && 子.List[3] != nil && 子.List[3].Atom != "" {
				类型 = 类型串(子.List[3])
				已定 = 类型 != "Int64" || true
			}
			m.通道 = append(m.通道, 通道字段{名: 子.List[1].Atom, 容量: 容量, 类型: 类型, 已定: 已定})
		case "const":
			// (const 名 类型 值)：四目标都内联成字面量，不发射单独声明（R-SER-133）
			if len(子.List) >= 4 {
				m.常数[子.List[1].Atom] = 子.List[3].Atom
			}
		case "global":
			if len(子.List) >= 3 {
				m.全局[子.List[1].Atom] = 字段{名: 子.List[1].Atom, 类型: 类型串(子.List[2])}
			}
		case "example":
			体 := 找子句(子, "body")
			if 体 != nil {
				m.例子 = append(m.例子, 体.List[1:])
			}
		}
	}
	return nil
}

func 读函数(n *sir.Node) (*函数, error) {
	if len(n.List) < 2 {
		return nil, fmt.Errorf("函数节点缺名字")
	}
	f := &函数{名: n.List[1].Atom, 结果: "Unit", 类型参数: map[string]bool{}}
	for _, 子 := range n.List[2:] {
		if len(子.List) == 0 {
			continue
		}
		switch 子.List[0].Atom {
		case "params":
			for _, p := range 子.List[1:] {
				if len(p.List) >= 2 {
					f.参数 = append(f.参数, 字段{名: p.List[0].Atom, 类型: 类型串(p.List[1])})
				}
			}
		case "result":
			if len(子.List) >= 2 {
				f.结果 = 类型串(子.List[1])
			}
		case "type-params":
			for _, p := range 子.List[1:] {
				if len(p.List) >= 1 {
					f.类型参数[p.List[0].Atom] = true
				}
			}
		case "body":
			f.体 = 子
		}
	}
	return f, nil
}

func 找子句(n *sir.Node, 名 string) *sir.Node {
	for _, 子 := range n.List {
		if len(子.List) > 0 && 子.List[0].Atom == 名 {
			return 子
		}
	}
	return nil
}

// 扫通道收发 递归找 chan-send，把元素类型定在通道声明上（§1.11.5：
// 「通道元素类型在首次使用时推断，全篇必须一致」）。
func (m *模块) 扫通道收发(n *sir.Node) error {
	if n == nil {
		return nil
	}
	if len(n.List) > 0 && n.List[0].Atom == "chan-send" && len(n.List) >= 3 {
		名 := n.List[1].Atom
		新 := 推断通道元素(n.List[2])
		for i := range m.通道 {
			if m.通道[i].名 != 名 {
				continue
			}
			if !m.通道[i].已定 {
				if 新 != "" {
					m.通道[i].类型 = 新
					m.通道[i].已定 = true
				}
			} else if 新 != "" && m.通道[i].类型 != 新 && !同类元素(m.通道[i].类型, 新) {
				return fmt.Errorf("通道「%s」的元素类型首次推断为「%s」，又收到「%s」（§1.11.5 全篇必须一致）",
					名, m.通道[i].类型, 新)
			}
		}
	}
	for _, 子 := range n.List {
		if err := m.扫通道收发(子); err != nil {
			return err
		}
	}
	return nil
}

// 同类元素 判断两种推断结果能否共用一个通道：整数族的各种宽度都按 Int64 走。
func 同类元素(a, b string) bool {
	return a == b
}

// 推断通道元素 按发送值的形态给出元素类型；给不出时返回空串（不改变首次推断）。
func 推断通道元素(值 *sir.Node) string {
	if 值 == nil {
		return ""
	}
	if 值.Str {
		return "Text"
	}
	if 值.Atom != "" {
		if 值.Atom == "true" || 值.Atom == "false" {
			return "Bool"
		}
		// 字面量数字能直接定下元素类型；标识符/调用交给后端默认 Int64
		if _, err := strconv.ParseFloat(值.Atom, 64); err == nil {
			if strings.Contains(值.Atom, ".") {
				return "Float"
			}
			return "Int64"
		}
		return ""
	}
	if len(值.List) > 0 {
		switch 值.List[0].Atom {
		case "textlit":
			return "Text"
		}
	}
	return ""
}

func 类型串(n *sir.Node) string {
	if n == nil {
		return "Unit"
	}
	if n.Atom != "" {
		if n.Str {
			return strconv.Quote(n.Atom)
		}
		return n.Atom
	}
	部 := make([]string, 0, len(n.List))
	for _, 子 := range n.List {
		部 = append(部, 类型串(子))
	}
	return "(" + strings.Join(部, " ") + ")"
}

func (m *模块) 记录序() []string {
	出 := make([]string, 0, len(m.记录))
	for k := range m.记录 {
		出 = append(出, k)
	}
	sortStrings(出)
	return 出
}

func (m *模块) 全局序() []string {
	出 := make([]string, 0, len(m.全局))
	for k := range m.全局 {
		出 = append(出, k)
	}
	sortStrings(出)
	return 出
}

func (m *模块) 函数序() []string {
	出 := make([]string, 0, len(m.函数))
	for k := range m.函数 {
		出 = append(出, k)
	}
	sortStrings(出)
	return 出
}

func (m *模块) 通用序() []string {
	出 := make([]string, 0, len(m.通用))
	for k := range m.通用 {
		出 = append(出, k)
	}
	sortStrings(出)
	return 出
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func (m *模块) 头() {
	m.b.WriteString("; Serica 编译器生成的 LLVM IR\n")
	m.b.WriteString("source_filename = \"serica\"\n\n")
	m.b.WriteString("%SOpt = type { i64, i64, double, i8* }\n\n")
	m.b.WriteString("declare i32 @printf(i8*, ...)\n")
	m.b.WriteString("declare i32 @pthread_create(i8*, i8*, i8*, i8*)\n")
	// 通道（§1.11.5）：运行时里是 SericaChan*，IR 里一律当不透明指针
	m.b.WriteString("declare i8* @serica_chan_new(i64)\n")
	m.b.WriteString("declare void @serica_chan_send(i8*, i64)\n")
	m.b.WriteString("declare i64 @serica_chan_recv(i8*)\n")
	m.b.WriteString("declare void @serica_chan_sendp(i8*, i8*)\n")
	m.b.WriteString("declare i8* @serica_chan_recvp(i8*)\n")
	m.b.WriteString("declare i32 @pthread_join(i8*, i8**)\n")
	// 任务函数不发 declare：本机 clang 对「declare + define 同名」直接报
	// invalid redefinition（见 docs/parallel.md「llvm-ir 为什么仍是串行」）
	m.b.WriteString("declare i32 @putchar(i32)\n")
	m.b.WriteString("declare void @serica_raise(i8*)\n")
	m.b.WriteString("declare i32 @serica_err_peek()\n")
	m.b.WriteString("declare void @serica_err_clear()\n")
	m.b.WriteString("declare void @serica_push_frame(i8*)\n")
	m.b.WriteString("declare i64 @serica_arr_chk(i64, i64)\n")
	m.b.WriteString("declare void @serica_pop_clean()\n")
	m.b.WriteString("declare void @serica_err_restore(i32)\n")
	m.b.WriteString("declare i8* @serica_err_text()\n")
	// serica_err_fatal 不再 declare：在 发整数检查runtime 里发完整定义（R-SER-434）
	m.b.WriteString("declare i64 @serica_text_len(i8*)\n")
	m.b.WriteString("declare i8* @serica_text_from(i8*)\n")
	m.b.WriteString("declare i8* @serica_text_concat(i8*, i8*)\n")
	m.b.WriteString("declare i8* @serica_text_from_int(i64)\n")
	m.b.WriteString("declare i8* @serica_text_from_bool(i64)\n")
	m.b.WriteString("declare i8* @serica_text_from_char(i64)\n")
	m.b.WriteString("declare i8* @serica_text_slice(i8*, i64, i64)\n")
	m.b.WriteString("declare i64 @serica_text_eq(i8*, i8*)\n")
	m.b.WriteString("declare void @serica_text_print(i8*)\n")
	if LeakCheckOn() {
		m.b.WriteString("declare void @serica_leak_report()\n")
	}
	m.b.WriteString("declare i8* @serica_list_new(i64)\n")
	m.b.WriteString("declare i8* @serica_flist_new(i64)\n")
	m.b.WriteString("declare void @serica_fappend(i8*, double)\n")
	m.b.WriteString("declare double @serica_fget(i8*, i64)\n")
	m.b.WriteString("declare i8* @serica_tlist_new(i64)\n")
	m.b.WriteString("declare void @serica_tappend(i8*, i8*)\n")
	m.b.WriteString("declare i8* @serica_tget(i8*, i64)\n")
	m.b.WriteString("declare i8* @serica_blist_new(i64)\n")
	m.b.WriteString("declare void @serica_bappend(i8*, i64)\n")
	m.b.WriteString("declare i64 @serica_bget(i8*, i64)\n")
	m.b.WriteString("declare i8* @serica_rlist_new(i64)\n")
	m.b.WriteString("declare void @serica_rappend(i8*, i8*)\n")
	m.b.WriteString("declare i8* @serica_rget(i8*, i64)\n")
	m.b.WriteString("declare void @serica_list_append(i8*, i64)\n")
	m.b.WriteString("declare void @serica_list_insert(i8*, i64, i64)\n")
	m.b.WriteString("declare void @serica_list_remove(i8*, i64)\n")
	m.b.WriteString("declare i64 @serica_list_len(i8*)\n")
	m.b.WriteString("declare i64 @serica_list_get(i8*, i64)\n")
	m.b.WriteString("declare i64 @serica_abs_i(i64)\n")
	m.b.WriteString("declare i64 @serica_max_i(i64, i64)\n")
	m.b.WriteString("declare i64 @serica_min_i(i64, i64)\n")
	m.b.WriteString("declare i64 @serica_pow_i(i64, i64)\n")
	m.b.WriteString("declare double @serica_sqrt_d(double)\n")
	m.b.WriteString("declare i64 @serica_trunc_i(double)\n")
	m.b.WriteString("declare i64 @serica_text_find(i8*, i8*)\n")
	m.b.WriteString("declare i8* @serica_text_replace(i8*, i8*, i8*)\n")
	m.b.WriteString("declare i64 @serica_text_cmp(i8*, i8*)\n")
	m.b.WriteString("declare i64 @serica_text_to_hexnum(i8*)\n")
	m.b.WriteString("declare i8* @serica_i64_to_hex(i64)\n")
	m.b.WriteString("declare i8* @serica_i64_to_bin(i64)\n")
	m.b.WriteString("declare void @serica_init_args(i32, i8**)\n")
	m.b.WriteString("declare i8* @serica_read_text(i8*)\n")
	m.b.WriteString("declare void @serica_write_text(i8*, i8*)\n")
	m.b.WriteString("declare i8* @serica_read_arg(i64)\n")
	m.b.WriteString("declare void @serica_write_err(i8*)\n")
	m.b.WriteString("declare i8* @serica_read_env(i8*)\n")
	m.b.WriteString("declare i64 @serica_spawn(i8*)\n")
	m.b.WriteString("declare i64 @serica_wait(i64)\n")
	m.b.WriteString("declare i64 @serica_connect(i8*)\n")
	m.b.WriteString("declare i64 @serica_send_text(i64, i8*)\n")
	m.b.WriteString("declare i8* @serica_recv_text(i64)\n")
	m.b.WriteString("declare void @serica_close_conn(i64)\n")
	m.b.WriteString("declare i64 @serica_now()\n")
	m.b.WriteString("declare void @serica_sleep_ms(i64)\n")
	m.b.WriteString("declare i64 @serica_rand_range(i64, i64)\n")
	m.b.WriteString("declare void @serica_assert(i64)\n")
	m.b.WriteString("declare void @serica_exit(i64)\n")
	m.b.WriteString("declare i8* @serica_list_sort(i8*)\n")
	m.b.WriteString("declare i64 @serica_list_find(i8*, i64)\n")
	m.b.WriteString("declare void @serica_list_set(i8*, i64, i64)\n")
	m.b.WriteString("declare void @serica_panic(i8*)\n")
	m.b.WriteString("declare i8* @serica_gc_alloc(i64)\n")
	m.b.WriteString("declare i8* @serica_record_clone(i8*, i64)\n")
	m.b.WriteString("declare i32 @serica_print_lit(i8*)\n")
	m.b.WriteString("declare i8* @serica_text_from_i64(i64)\n")
	m.b.WriteString("declare i8* @serica_text_from_f64(double)\n")
	m.b.WriteString("declare i64 @serica_text_to_i64(i8*)\n")
	m.b.WriteString("declare double @serica_text_to_f64(i8*)\n\n")
}

func (m *模块) 尾() {
	if len(m.串序) == 0 {
		return
	}
	m.b.WriteString("\n")
	for _, 名 := range m.串序 {
		s := m.串内容[名]
		m.b.WriteString(fmt.Sprintf("%s = private unnamed_addr constant [%d x i8] c\"%s\\00\"\n",
			名, len(s)+1, 转义(s)))
	}
}

func 转义(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x20 && c < 0x7f && c != '"' && c != '\\' {
			b.WriteByte(c)
			continue
		}
		b.WriteString(fmt.Sprintf("\\%02X", c))
	}
	return b.String()
}

// ll 把类型串映射成 LLVM 类型。
func (m *模块) ll(t string) string {
	t = strings.TrimSpace(t)
	if t == "" {
		return "void"
	}
	if strings.HasPrefix(t, "(") {
		内 := strings.TrimPrefix(t, "(")
		if k := strings.IndexByte(内, ' '); k > 0 {
			头 := 内[:k]
			switch 头 {
			case "array":
				// 定长数组是值类型：LLVM 里就是第一类聚合 [N x T]（§1.10.1、§1.8.2.1）
				if 元, 长, ok := 数组形状(t); ok && 长 != "" {
					return "[" + 长 + " x " + m.ll(元) + "]"
				}
				return "i8*"
			case "opt", "result":
				// 带标签类型用 struct { tag, val } 表示（§1.8.2.2 / R-SER-198）
				return "%SOpt"
			case "list", "ptr", "weak", "chan":
				return "i8*"
			case "mut":
				// §1.15 易变〈T〉：值表示不变（volatile 体现在 load/store 的 flag 上），
				// 不能当 `i8*`——那是把整数易变量打成指针（R-SER-365）。
				if 内, ok := 单参型(t, "mut"); ok {
					return m.ll(内)
				}
				return "i8*"
			}
		}
		return "i8*"
	}
	switch t {
	case "Int64", "Nat64", "Char", "整数", "正整数", "字符":
		return "i64"
	case "Float64", "小数":
		return "double"
	case "Bool", "真假":
		return "i1"
	case "Text", "文本":
		return "i8*"
	case "Unit", "空":
		return "void"
	}
	if _, ok := m.记录[t]; ok {
		return "%" + t + "*"
	}
	if _, ok := m.通用[t]; ok {
		return "i64"
	}
	return "i64"
}

// 槽类型 给出变量槽位的 LLVM 类型：Unit 变量按 i64 占位（不能用 void 分配）。
// llr 是上下文里的类型解析：先按环境替换类型参数，再转 LLVM 类型。
func (c *上下文) llr(t string) string { return c.模.ll(替换类型(t, c.环境)) }

// 槽类型r 同 槽类型，但按环境替换类型参数。
func (c *上下文) 槽类型r(t string) string {
	l := c.llr(t)
	if l == "void" {
		return "i64"
	}
	return l
}

// llr 是按单态化环境解析的 m.ll（§1.13.3）：类型参数先换成实际类型再降成 LLVM 类型。
func (m *模块) llr(t string, 环境 map[string]string) string { return m.ll(替换类型(t, 环境)) }

func (m *模块) 槽类型(t string) string {
	l := m.ll(t)
	if l == "void" {
		return "i64"
	}
	return l
}

func (m *模块) 发类型(名 string) {
	var 部 []string
	for _, f := range m.记录[名] {
		部 = append(部, m.ll(f.类型))
	}
	if len(部) == 0 {
		部 = []string{"i8"}
	}
	m.b.WriteString(fmt.Sprintf("%%%s = type { %s }\n", 名, strings.Join(部, ", ")))
}

func (m *模块) 新块() string {
	m.n++
	return fmt.Sprintf("b%d", m.n)
}

func (m *模块) 新串(s string) string {
	if 名, ok := m.串[s]; ok {
		return 名
	}
	名 := fmt.Sprintf("@.s%d", len(m.串序))
	m.串[s] = 名
	m.串内容[名] = s
	m.串序 = append(m.串序, 名)
	return 名
}

// 找返回值 在语句树里找第一条 `(return X)` 的 X。
func 找返回值(n *sir.Node) *sir.Node {
	if n == nil {
		return nil
	}
	for _, 句 := range n.List {
		if 句.Atom != "" || len(句.List) == 0 {
			continue
		}
		if 句.List[0].Atom == "return" && len(句.List) >= 2 {
			return 句.List[1]
		}
		if 子 := 找返回值(句); 子 != nil {
			return 子
		}
	}
	return nil
}

// 发函数 生成一个 LLVM 函数定义。
func (m *模块) 发函数(f *函数, 环境 map[string]string, 实例名 string) (string, error) {
	名 := f.名
	if 实例名 != "" {
		名 = 实例名
	}
	// 规则段的结果类型由「输出」段推断，推断不出时是 Int64；但输出表达式可能
	// 本身就是文本（`输出：文本化【甲】连接「尾巴」。`）。签名一旦写错，body 里
	// 无论怎么转都会得到 `ret i8* %t` 配 `define i64` 的错误，所以先按实际返回
	// 表达式把类型定下来（R-SER-160）。
	// 返回类型本身是类型参数时不能靠探测改写：探测走的是未实例化的环境，
	// 会把「甲型」误判成 Text，进而让 llr 得到 i8* 而实值是 i64（R-SER-265）。
	if f.结果 != "Text" && !f.类型参数[f.结果] {
		if 返 := 找返回值(f.体); 返 != nil {
			探 := &上下文{模: m, 函: f, 环境: 环境, 变量: map[string]*变量{}, 寄存器: map[string]string{}}
			// 探测上下文必须先把形参登记进去，否则 `返回 乙加上1` 里的 `乙`
			// 会落到 m.全局 上取到同名篇级全局的类型（跨篇合并后常见），
			// 于是把整数函数的签名改成 i8*，body 却算 i64，
			// 报 `'%t18' defined with type 'i64' but expected 'ptr'`（R-SER-341）。
			for _, p := range f.参数 {
				探.变量[p.名] = &变量{言: p.类型}
			}
			if 探.言类型(返) == "Text" {
				f.结果 = "Text"
			}
		}
	}
	结果 := m.llr(f.结果, 环境)
	参 := []string{}
	参名 := []string{}
	for i, p := range f.参数 {
		参名式 := fmt.Sprintf("%%p%d", i)
		参 = append(参, m.llr(p.类型, 环境)+" "+参名式)
		参名 = append(参名, 参名式)
	}
	c := &上下文{模: m, 函: f, 环境: 环境, 变量: map[string]*变量{}, 寄存器: map[string]string{}, 当前: "entry", 返回型: 结果}
	c.写(fmt.Sprintf("define %s @%s(%s) {\n", 结果, 名, strings.Join(参, ", ")))
	c.写("entry:\n")
	// 调用栈帧（§1.12.1）：未捕获的抛出要打印文本 + 调用栈。
	// 帧字符串走 .sN 常量池，和已有的消息常量同一套机制。
	if 名 != "main" && !strings.HasPrefix(名, "serica_") {
		标签 := m.新串(名)
		长 := len(名) + 1
		c.写(fmt.Sprintf("  call void @serica_push_frame(i8* getelementptr inbounds ([%d x i8], [%d x i8]* %s, i64 0, i64 0))\n", 长, 长, 标签))
	}
	// 参数落到 alloca，后续 load/store 统一
	for i, p := range f.参数 {
		槽 := fmt.Sprintf("%%v%d", i)
		c.入口 = append(c.入口, fmt.Sprintf("  %s = alloca %s\n", 槽, m.llr(p.类型, 环境)))
		c.入口 = append(c.入口, fmt.Sprintf("  store %s %s, %s* %s\n", m.llr(p.类型, 环境), 参名[i], m.llr(p.类型, 环境), 槽))
		c.变量[p.名] = &变量{槽: 槽, 类型: m.llr(p.类型, 环境), 言: p.类型}
	}
	// 先扫描全部 let，把槽位一次性在入口分配（循环体里的 let 每轮复用同一槽位）。
	// `系统：` 段的段体是篇级前置语句（§1.15），它的 let 也要在入口预分配，
	// 所以两遍扫描都在写入口之前做完。
	// 以前是「扫函数体 → 写入口 → 扫前置 → 再写一遍入口」，
	// 而第一遍写完后没有清空 c.入口，于是参数 prologue 被生成两遍，
	// LLVM 报 `multiple definition of local value named 'v0'`（R-SER-339）。
	c.扫槽(f.体)
	var 前置 *sir.Node
	if 名 == "rule" && len(m.系统前置) > 0 {
		前置 = &sir.Node{List: append([]*sir.Node{{Atom: "body"}}, m.系统前置...)}
		c.扫槽(前置)
	}
	for _, 行 := range c.入口 {
		c.写(行)
	}
	c.入口 = nil
	if 前置 != nil {
		if err := c.发体(前置); err != nil {
			return "", err
		}
	}
	if err := c.发体(f.体); err != nil {
		return "", err
	}
	if !c.已终 {
		if 结果 == "void" {
			c.发返回("  ret void\n")
		} else if 结果 == "i1" {
			c.发返回("  ret i1 0\n")
		} else if 结果 == "i8*" {
			c.发返回("  ret i8* null\n")
		} else if 结果 == "double" {
			c.发返回("  ret double 0.0\n")
		} else {
			// 收尾兜底也要按类型给零值：`ret %SOpt 0` 是非法 IR
			c.发返回(fmt.Sprintf("  ret %s %s\n", 结果, 零值LLVM(结果)))
		}
	}
	c.写("}\n\n")
	var b strings.Builder
	b.WriteString(c.出.String())
	return b.String(), nil
}

func (c *上下文) 写(s string) { c.出.WriteString(s) }

func (c *上下文) 变量名(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '.' || ch == '$' || ch == '-' {
			b.WriteByte(ch)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// 扫槽 深度优先收集 let 声明的名字，入口统一 alloca。
func (c *上下文) 扫槽(n *sir.Node) {
	if n == nil {
		return
	}
	if len(n.List) > 0 && n.List[0].Atom == "let" && len(n.List) >= 4 {
		名 := n.List[1].Atom
		if _, ok := c.变量[名]; !ok {
			t := 类型串(n.List[2])
			槽 := fmt.Sprintf("%%l%d", len(c.入口))
			c.入口 = append(c.入口, fmt.Sprintf("  %s = alloca %s\n", 槽, c.槽类型r(t)))
			c.变量[名] = &变量{槽: 槽, 类型: c.槽类型r(t), 言: t}
		}
	}
	for _, 子 := range n.List {
		if len(子.List) > 0 {
			c.扫槽(子)
		}
	}
}

func (c *上下文) 发体(n *sir.Node) error {
	if n == nil {
		return nil
	}
	for _, 句 := range n.List {
		if 句.Atom != "" || len(句.List) == 0 {
			continue
		}
		// 前一句已经终止控制流（ret / br / 抛出）时不能再发指令，
		// 否则同一基本块里会出现「ret 之后还有指令」或者裸 label（R-SER-165）
		if c.已终 {
			break
		}
		if err := c.发语句(句); err != nil {
			return err
		}
	}
	return nil
}

func (c *上下文) 发语句(n *sir.Node) error {
	if n.Atom != "" || len(n.List) == 0 {
		return nil
	}
	switch 头 := n.List[0].Atom; 头 {
	case "let":
		return c.发let(n)
	case "set":
		return c.发set(n)
	case "set-field":
		return c.发setField(n)
	case "setptr":
		// §1.15 解引用写（R-SER-359）
		if len(n.List) >= 3 {
			址, e1 := c.发表达式(n.List[1])
			if e1 != nil {
				return e1
			}
			值, e2 := c.发表达式(n.List[2])
			if e2 != nil {
				return e2
			}
			素 := c.llr(c.言类型(n.List[1]))
			if 素 == "" {
				素 = "i64"
			}
			c.写(fmt.Sprintf("  store %s %s, %s* %s\n", 素, 值, 素, 址))
		}
		return nil
	case "set-index":
		return c.发setIndex(n)
	case "index":
		// 输出段中的索引表达式：求值后打印（如「甲的第1项」）
		if len(n.List) >= 3 {
			val, err := c.发下标(n)
			if err != nil {
				return err
			}
			// 直接打印整数结果（列表元素类型为 Int64）
			格式 := c.模.新串("%lld\n")
			指针 := fmt.Sprintf("%%f%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = getelementptr inbounds [4 x i8], [4 x i8]* %s, i64 0, i64 0\n", 指针, 格式))
			c.写(fmt.Sprintf("  call i32 (i8*, ...) @printf(i8* %s, i64 %s)\n", 指针, c.转(val, "i64")))
		}
		return nil
	case "if":
		return c.发if(n)
	case "loop":
		return c.发loop(n)
	case "break":
		if len(c.循环) == 0 {
			return fmt.Errorf("循环外出现 break")
		}
		c.写(fmt.Sprintf("  br label %%%s\n", c.循环[len(c.循环)-1].结束))
		c.已终 = true
		return nil
	case "continue":
		if len(c.循环) == 0 {
			return fmt.Errorf("循环外出现 continue")
		}
		c.写(fmt.Sprintf("  br label %%%s\n", c.循环[len(c.循环)-1].条件))
		c.已终 = true
		return nil
	case "return":
		v, err := c.发表达式(n.List[1])
		if err != nil {
			return err
		}
		目标 := c.返回型
		if 目标 == "" {
			目标 = c.llr(c.函.结果)
		}
		// 规则段的结果类型是按「输出」段推断的，推断不出时会是 Int64；
		// 但表达式本身可能已经是文本（ptr）。这时以实际值为准，否则会生成
		// `ret i64 %t` 而 %t 是 ptr（clang: defined with type 'ptr' but expected 'i64'）。
		if 目标 != "i8*" && c.言类型(n.List[1]) == "Text" {
			目标 = "i8*"
			c.函.结果 = "Text"
		}
		vv := c.转(v, 目标)
		if 目标 == "void" {
			c.发返回("  ret void\n")
		} else {
			c.发返回(fmt.Sprintf("  ret %s %s\n", 目标, vv))
		}
		c.已终 = true
		return nil
	case "return-unit":
		c.发返回("  ret void\n")
		c.已终 = true
		return nil
	case "abort":
		// `--无异常` 降级出来的「不可恢复终止」：打印错误文本后退出
		if len(n.List) >= 2 {
			v, err := c.发表达式(n.List[1])
			if err != nil {
				return err
			}
			c.写(fmt.Sprintf("  call void @serica_panic(i8* %s)\n", c.转(v, "i8*")))
			c.写("  unreachable\n")
		}
		c.已终 = true
		return nil
	case "throw":
		// §1.13.1：抛出 = 置错误标志 + 立即从当前函数返回零值。
		// 上层调用点的 `发调用` 会检查标志并继续向上返回，
		// 于是控制流跳过所有中间层——这就是「栈展开」在本后端的实现。
		if len(n.List) >= 2 {
			v, err := c.发表达式(n.List[1])
			if err != nil {
				return err
			}
			c.写(fmt.Sprintf("  call void @serica_raise(i8* %s)\n", c.转(v, "i8*")))
			if n := len(c.try栈); n > 0 {
				// 本层有 `尝试` 段接住：直接跳到它的出错段
				c.写(fmt.Sprintf("  br label %%%s\n", c.try栈[n-1].捕获))
			} else {
				目标 := c.返回型
				if 目标 == "" {
					目标 = c.llr(c.函.结果)
				}
				if 目标 == "void" {
					c.发返回("  ret void\n")
				} else {
					c.发返回(fmt.Sprintf("  ret %s %s\n", 目标, 零值LLVM(目标)))
				}
			}
		}
		c.已终 = true
		return nil
	case "call":
		_, err := c.发调用(n, false)
		return err
	case "print":
		return c.发打印(n)
	case "try":
		return c.发try(n)
	case "parallel":
		return c.发并行(n)
	case "lock", "unlock":
		// §1.11.4：链到 runtime 的原子自旋锁（IR 里的自旋需要基本块，没法内联成一条）
		if len(n.List) < 2 {
			return nil
		}
		槽, ok := c.模.锁名[n.List[1].Atom]
		if !ok {
			return nil
		}
		if n.List[0].Atom == "lock" {
			c.写("  call void @serica_lock(i64* " + 槽 + ")\n")
		} else {
			c.写("  call void @serica_unlock(i64* " + 槽 + ")\n")
		}
		return nil
	case "atomic-加", "atomic-换":
		_, err := c.发原子(n) // 语句形态丢弃旧值（§1.11.6「可忽略」）
		return err
	case "chan-send":
		if len(n.List) < 2 {
			return nil
		}
		元素 := c.模.通道元素类型(n.List[1].Atom)
		柄 := c.通道柄(n.List[1].Atom)
		if 元素 == "Text" || 元素 == "List" {
			值 := "null"
			if len(n.List) >= 3 {
				v, err := c.发表达式(n.List[2])
				if err != nil {
					return err
				}
				值 = c.转(v, "i8*")
			}
			c.写(fmt.Sprintf("  call void @serica_chan_sendp(i8* %s, i8* %s)\n", 柄, 值))
			return nil
		}
		值 := "0"
		if len(n.List) >= 3 {
			v, err := c.发表达式(n.List[2])
			if err != nil {
				return err
			}
			值 = c.转(v, "i64")
		}
		c.写(fmt.Sprintf("  call void @serica_chan_send(i8* %s, i64 %s)\n", 柄, 值))
		return nil
	case "chan-receive":
		if len(n.List) < 3 {
			return nil
		}
		元素 := c.模.通道元素类型(n.List[1].Atom)
		柄 := c.通道柄(n.List[1].Atom)
		临 := fmt.Sprintf("%%r%d", c.模.n)
		c.模.n++
		类型 := "i64"
		if 元素 == "Text" || 元素 == "List" {
			类型 = "i8*"
			c.写(fmt.Sprintf("  %s = call i8* @serica_chan_recvp(i8* %s)\n", 临, 柄))
		} else {
			c.写(fmt.Sprintf("  %s = call i64 @serica_chan_recv(i8* %s)\n", 临, 柄))
		}
		c.寄存器[临] = 类型
		目标 := n.List[2].Atom
		if 变, ok := c.变量[目标]; ok {
			c.写(fmt.Sprintf("  store %s %s, %s* %s\n", 变.类型, 临, 变.类型, 变.槽))
		} else if g, 是全局 := c.模.全局[目标]; 是全局 {
			c.写(fmt.Sprintf("  store %s %s, %s* @g_%s\n", 类型, 临, c.槽类型r(g.类型), 目标))
		} else {
			return fmt.Errorf("接收目标未声明：%s", 目标)
		}
		return nil
	case "match":
		return c.发匹配(n)
	case "asm":
		// `系统：` 容器：段体照常发（§1.15）
		if len(n.List) >= 2 && n.List[1].Atom == "" {
			for _, st := range n.List[1].List {
				if st.Atom == "body" {
					continue
				}
				if err := c.发语句(st); err != nil {
					return err
				}
			}
		}
		return nil
	case "interrupt":
		// §1.15.1 中断属于裸机硬件能力（R-SER-366）
		return 未实现系统内置("中断")
	case "fence":
		// §1.15 全屏障（R-SER-364）
		c.写("  fence seq_cst\n")
		return nil
	case "inline":
		// §1.15 强制内联：目标语言各自的内联器负责，这里不加约束
		return nil
	case "inline-asm":
		// §1.4.6：汇编段原样进产物，用 LLVM 的 asm sideeffect 调用承载
		if len(n.List) >= 2 && n.List[1].Atom != "" {
			c.写(fmt.Sprintf("  call void asm sideeffect %s, \"\"()\n", ir字符串(n.List[1].Atom)))
		}
		return nil
	}
	return nil
}

// ir字符串 把任意文本写成 LLVM IR 的字符串字面量。
// IR 只允许可打印 ASCII 直接出现，其余按 `\XX` 两位十六进制转义（换行是 `\0A`）。
func ir字符串(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x20 && c < 0x7f && c != '"' && c != '\\' {
			b.WriteByte(c)
			continue
		}
		b.WriteString(fmt.Sprintf("\\%02X", c))
	}
	b.WriteByte('"')
	return b.String()
}

func (c *上下文) 发let(n *sir.Node) error {
	if len(n.List) < 4 {
		return nil
	}
	名 := n.List[1].Atom
	if c.Serica类型 == nil {
		c.Serica类型 = map[string]string{}
	}
	if 源 := 类型串(n.List[2]); 源 != "" {
		c.Serica类型[名] = 源
	}
	v, err := c.发表达式(n.List[3])
	if err != nil {
		return err
	}
	变, ok := c.变量[名]
	if !ok {
		return fmt.Errorf("let 未预分配槽位：%s", 名)
	}
	// 列表字面量等可能与声明类型不完全一致，按声明类型转换
	vv := c.转(v, 变.类型)
	if 变.类型 == "void" {
		return nil
	}
	c.写(fmt.Sprintf("  store %s %s, %s* %s\n", 变.类型, vv, 变.类型, 变.槽))
	if err := c.异常检查(); err != nil {
		return err
	}
	return nil
}

func (c *上下文) 发set(n *sir.Node) error {
	if len(n.List) < 3 {
		return nil
	}
	名 := n.List[1].Atom
	变, ok := c.变量[名]
	if !ok {
		if g, 是全局 := c.模.全局[名]; 是全局 {
			变 = &变量{槽: "@g_" + 名, 类型: c.槽类型r(g.类型), 言: g.类型}
			c.变量[名] = 变
		}
	}
	if !ok {
		if 变 == nil {
			return fmt.Errorf("赋值目标未声明：%s", 名)
		}
	}
	v, err := c.发表达式(n.List[2])
	if err != nil {
		return err
	}
	// 字符码点赋给文本槽：`换行符 记为 字符【10】`（或转换器产出的 `(set x 10)`）里
	// 槽是 i8* 而值是 i64 码点，必须包一层 serica_text_from_char，否则生成
	// `store i8* 10` 这种非法 IR（R-SER-129）
	是整数常量 := false
	if _, 转错 := strconv.Atoi(v); 转错 == nil {
		是整数常量 = true
	}
	// 整数字面量赋给带标签类型槽：`store %SOpt 0` 是非法 IR，要写成全零 struct
	// （`结果记为0` 落在匹配的「其他」分支里就是这种形状）
	if 变.类型 == "%SOpt" && 是整数常量 {
		v = "{ i64 0, i64 0, double 0.0 }"
	}
	if 变.类型 == "i8*" && (c.寄存器[v] == "i64" || 是整数常量) {
		新 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_char(i64 %s)\n", 新, v))
		c.寄存器[新] = "i8*"
		v = 新
	}
	c.写(fmt.Sprintf("  store %s %s, %s* %s\n", 变.类型, c.转(v, 变.类型), 变.类型, 变.槽))
	if err := c.异常检查(); err != nil {
		return err
	}
	return nil
}

func (c *上下文) 发setIndex(n *sir.Node) error {
	if len(n.List) < 4 {
		return nil
	}
	if n.List[1].Atom == "" {
		// 目标不是简单名字：`(set-index (field 册 状态) …)`
		表, err := c.发表达式(n.List[1])
		if err != nil {
			return err
		}
		idx, err := c.发表达式(n.List[2])
		if err != nil {
			return err
		}
		val, err := c.发表达式(n.List[3])
		if err != nil {
			return err
		}
		c.写(fmt.Sprintf("  call void @serica_list_set(i8* %s, i64 %s, i64 %s)\n",
			表, c.转(idx, "i64"), c.转(val, "i64")))
		return nil
	}
	名 := n.List[1].Atom
	变, ok := c.变量[名]
	if !ok {
		if g, 是全局 := c.模.全局[名]; 是全局 {
			变 = &变量{槽: "@g_" + 名, 类型: c.槽类型r(g.类型), 言: g.类型}
			c.变量[名] = 变
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("下标赋值目标未声明：%s", 名)
	}
	// 定长数组：GEP 到元素后 store（值类型，直接写槽内）（§1.8.2.1）
	if 聚合, _, _, 是 := c.数组载入(&sir.Node{Atom: 名}); 是 {
		idx, err := c.发表达式(n.List[2])
		if err != nil {
			return err
		}
		val, err := c.发表达式(n.List[3])
		if err != nil {
			return err
		}
		址 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = getelementptr inbounds %s, %s* %s, i64 0, i64 %s\n", 址, 聚合, 聚合, 变.槽, c.转子(idx)))
		c.写(fmt.Sprintf("  store %s %s, %s* %s\n", c.llr(变.言元素()), c.转(val, 变.言元素()), c.llr(变.言元素()), 址))
		return nil
	}
	// 只有列表（i8*）有运行时；其它先按整数数组处理
	idx, err := c.发表达式(n.List[2])
	if err != nil {
		return err
	}
	val, err := c.发表达式(n.List[3])
	if err != nil {
		return err
	}
	// 列表槽存的是 i8* 指针值，调用运行时前必须先 load 出来（局部槽与全局同理）。
	表 := 变.槽
	if strings.HasPrefix(表, "@g_") || 变.类型 == "i8*" {
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = load i8*, i8** %s\n", 值, 表))
		表 = 值
	}
	c.写(fmt.Sprintf("  call void @serica_list_set(i8* %s, i64 %s, i64 %s)\n",
		表, c.转(idx, "i64"), c.转(val, "i64")))
	return nil
}

// 异常检查 在用户函数调用之后插入「标志非零就短路」的分支。
func (c *上下文) 异常检查() error {
	if c.函 == nil || c.在捕获 > 0 || c.任务体 {
		return nil
	}
	检查 := c.新名()
	c.写(fmt.Sprintf("  %s = call i32 @serica_err_peek()\n", 检查))
	条件 := c.新名()
	c.写(fmt.Sprintf("  %s = icmp ne i32 %s, 0\n", 条件, 检查))
	异常 := c.模.新块()
	继续 := c.模.新块()
	c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", 条件, 异常, 继续))
	c.写(异常 + ":\n")
	if n := len(c.try栈); n > 0 {
		c.写(fmt.Sprintf("  br label %%%s\n", c.try栈[n-1].捕获))
	} else {
		目标 := c.返回型
		if 目标 == "" {
			目标 = c.llr(c.函.结果)
		}
		if 目标 == "void" {
			c.发返回("  ret void\n")
		} else {
			c.发返回(fmt.Sprintf("  ret %s %s\n", 目标, 零值LLVM(目标)))
		}
	}
	c.写(继续 + ":\n")
	c.当前 = 继续
	c.已终 = false
	return nil
}

// try信息 记录一个 `尝试` 段的两个标签：出错段入口、整段汇合点。
type try信息 struct {
	捕获 string
	汇合 string
}

// 零值LLVM 给出某 LLVM 类型的零值字面量（抛出后要 ret 一个值回去）。
// 是记录名 判断 LLVM 类型名 `%X` 是不是程序里声明的记录。
func (m *模块) 是记录名(槽 string) bool {
	_, ok := m.记录[strings.TrimPrefix(槽, "%")]
	return ok
}

func 零值LLVM(t string) string {
	switch t {
	case "void":
		return ""
	case "i1":
		return "0"
	case "i8*":
		return "null"
	case "double":
		return "0.0"
	}
	// 记录在 LLVM 里是指针（%结构*），零值是 null 而不是 0
	if strings.Contains(t, "*") {
		return "null"
	}
	// 带标签类型（§1.8.2.2）是值型结构体 `%SOpt`：`ret %SOpt 0` 是非法 IR，
	// 必须给全零聚合
	if strings.HasPrefix(t, "%") {
		return "{ i64 0, i64 0, double 0.0, i8* null }"
	}
	// 数组类型 `[3 x i64]`：`ret [3 x i64] 0` 不是合法 IR，聚合要用 zeroinitializer
	if strings.HasPrefix(t, "[") {
		return "zeroinitializer"
	}
	return "0"
}

// 发try 发射 `尝试：…出错：…收尾：…段结束。`（§1.13.2）。
//
// 异常用「错误标志 + 逐层返回」实现：进入尝试段先保存并清空标志，
// 体执行完再看标志决定是否走出错段；`抛出` 在抛出处就把当前函数返掉，
// 调用点（发调用）看到标志非零同样立刻返回，于是控制流一路跳过中间层。
func (c *上下文) 发try(n *sir.Node) error {
	体 := 找子句(n, "body")
	捕获 := 找子句(n, "catch")
	收尾 := 找子句(n, "finally")
	if 捕获 == nil && 收尾 == nil {
		if 体 != nil {
			return c.发体(体)
		}
		return nil
	}
	保存 := c.新名()
	捕获块 := c.模.新块()
	汇合块 := c.模.新块()
	c.try栈 = append(c.try栈, try信息{捕获: 捕获块, 汇合: 汇合块})
	defer func() { c.try栈 = c.try栈[:len(c.try栈)-1] }()
	c.写(fmt.Sprintf("  %s = call i32 @serica_err_peek()\n", 保存))
	c.写("  call void @serica_err_clear()\n")
	c.已终 = false
	if 体 != nil {
		if err := c.发体(体); err != nil {
			return err
		}
	}
	体终 := c.已终
	捕终 := true
	if 捕获 != nil {
		入口 := 捕获块
		汇 := 汇合块
		if !体终 {
			当前 := c.新名()
			c.写(fmt.Sprintf("  %s = call i32 @serica_err_peek()\n", 当前))
			条件 := c.新名()
			c.写(fmt.Sprintf("  %s = icmp ne i32 %s, 0\n", 条件, 当前))
			c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", 条件, 入口, 汇))
		}
		c.写(入口 + ":\n")
		c.已终 = false
		c.在捕获++
		if 内 := 找子句(捕获, "body"); 内 != nil {
			if err := c.发体(内); err != nil {
				c.在捕获--
				return err
			}
		}
		c.在捕获--
		// 出错段执行完要清标志，否则收尾之后的代码会一直以为还在异常里
		if !c.已终 {
			c.写("  call void @serica_err_clear()\n")
			c.写(fmt.Sprintf("  br label %%%s\n", 汇))
		}
		捕终 = c.已终
		c.写(汇 + ":\n")
	}
	if 收尾 != nil {
		// 收尾段无论正常/异常都要执行，从汇合点进来时已终必须复位
		c.已终 = false
		if 内 := 找子句(收尾, "body"); 内 != nil {
			if err := c.发体(内); err != nil {
				return err
			}
		}
	}
	if !c.已终 {
		c.写(fmt.Sprintf("  call void @serica_err_restore(i32 %s)\n", 保存))
	}
	// 只有「没有出错段」时，体终止才意味着整段终止：有 catch 的话
	// 抛出会被接住，控制流继续（body 里的 ret/抛出不代表 try 之后不可达）
	c.已终 = 捕获 == nil && 体终 && !(收尾 != nil && !捕终)
	return nil
}

// 新名 分配一个 SSA 临时名。注意必须与别处 `值 := %t%d; n++` 的写法一致：
// 先取当前计数再自增，否则同一个 %tN 会被两边各用一次（multiple definition）。
func (c *上下文) 新名() string {
	名 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	return 名
}

func (c *上下文) 发if(n *sir.Node) error {
	if len(n.List) < 2 {
		return nil
	}
	cond, err := c.发表达式(n.List[1])
	if err != nil {
		return err
	}
	真 := c.模.新块()
	假 := c.模.新块()
	汇 := c.模.新块()
	c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", c.布尔(cond), 真, 假))
	c.写(真 + ":\n")
	c.已终 = false
	if t := 找子句(n, "then"); t != nil {
		if err := c.发体(t); err != nil {
			return err
		}
	}
	then终 := c.已终
	if !then终 {
		c.写(fmt.Sprintf("  br label %%%s\n", 汇))
	}
	c.写(假 + ":\n")
	c.已终 = false
	if e := 找子句(n, "else"); e != nil {
		if err := c.发体(e); err != nil {
			return err
		}
	}
	else终 := c.已终
	if !else终 {
		c.写(fmt.Sprintf("  br label %%%s\n", 汇))
	}
	c.写(汇 + ":\n")
	if then终 && else终 {
		c.写("  unreachable\n")
	}
	c.已终 = then终 && else终
	return nil
}

func (c *上下文) 发loop(n *sir.Node) error {
	条件块 := c.模.新块()
	体块 := c.模.新块()
	结束块 := c.模.新块()
	c.写(fmt.Sprintf("  br label %%%s\n", 条件块))
	c.写(条件块 + ":\n")
	var condV string
	if len(n.List) >= 2 {
		v, err := c.发表达式(n.List[1])
		if err != nil {
			return err
		}
		condV = c.布尔(v)
	} else {
		condV = "1"
	}
	c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", condV, 体块, 结束块))
	c.写(体块 + ":\n")
	c.循环 = append(c.循环, 循环帧{条件: 条件块, 结束: 结束块})
	defer func() { c.循环 = c.循环[:len(c.循环)-1] }()
	c.已终 = false
	if b := 找子句(n, "body"); b != nil {
		if err := c.发体(b); err != nil {
			return err
		}
	}
	if !c.已终 {
		c.写(fmt.Sprintf("  br label %%%s\n", 条件块))
	}
	c.写(结束块 + ":\n")
	c.已终 = false
	return nil
}

// 发原子 生成真原子读改写（§1.11.1 要求 atomicrmw，不能展开成 load/add/store），
// 返回读到的旧值寄存器：`原子加`/`原子换` 都返回旧值（§1.11.6），语句形态丢弃即可。
func (c *上下文) 发原子(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	名 := n.List[1].Atom
	变, ok := c.变量[名]
	if !ok {
		if g, 是全局 := c.模.全局[名]; 是全局 {
			变 = &变量{槽: "@g_" + 名, 类型: c.槽类型r(g.类型), 言: g.类型}
			c.变量[名] = 变
		} else {
			return "", fmt.Errorf("原子操作目标未声明：%s", 名)
		}
	}
	v, err := c.发表达式(n.List[2])
	if err != nil {
		return "", err
	}
	// 手册 §1.11.1 把原子加/原子换归到「需硬件指令」那一档：必须发 atomicrmw，
	// 否则 load/add/store 三条指令在真并发下会丢更新（R-SER-188）
	操作 := "add"
	if len(n.List) > 0 && n.List[0].Atom == "atomic-换" {
		操作 = "xchg"
	}
	旧 := fmt.Sprintf("%%a%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = atomicrmw %s %s* %s, %s %s seq_cst\n",
		旧, 操作, 变.类型, 变.槽, 变.类型, c.转(v, 变.类型)))
	c.寄存器[旧] = 变.类型
	return 旧, nil
}

// 通道元素类型 返回通道推定的元素类型（§1.11.5），没推断出来按 Int64。
func (m *模块) 通道元素类型(名 string) string {
	for _, ch := range m.通道 {
		if ch.名 != 名 {
			continue
		}
		if ch.类型 == "" {
			return "Int64"
		}
		return ch.类型
	}
	return "Int64"
}

// 通道柄 取通道的运行时指针：@g_ch_名 里存的是 SericaChan*（i8*），
// 传入前要 load 一次，不能直接把全局地址当结构体指针用。
func (c *上下文) 通道柄(名 string) string {
	临 := fmt.Sprintf("%%c%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = load i8*, i8** @g_ch_%s\n", 临, 名))
	c.寄存器[临] = "i8*"
	return 临
}

func (c *上下文) 发匹配(n *sir.Node) error {
	if len(n.List) < 2 {
		return nil
	}
	主, err := c.发表达式(n.List[1])
	if err != nil {
		return err
	}
	// 带标签类型判别（§1.8.2.2 / R-SER-198）：比较的是 tag，不是载荷值。
	// 从 struct 里 extractvalue 出 tag 字段，与情形 tag 常量比较。
	主类型 := c.言类型(n.List[1])
	是标签 := strings.HasPrefix(主类型, "(opt ") || strings.HasPrefix(主类型, "(result ") ||
		主类型 == "可选" || 主类型 == "成败"
	if 是标签 {
		标签值 := fmt.Sprintf("%%tg%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = extractvalue %%SOpt %s, 0\n", 标签值, 主))
		主 = 标签值
	}
	结束 := c.模.新块()
	文本 := c.言类型(n.List[1]) == "Text"
	// 布尔情形（`情形真`/`情形假`）的比较值是 i1，不能走 i64 的 icmp（R-SER-201）
	布尔 := c.言类型(n.List[1]) == "Bool"
	for _, 子 := range n.List[2:] {
		if 子.Atom != "" || len(子.List) == 0 {
			continue
		}
		switch 子.List[0].Atom {
		case "case":
			if len(子.List) < 2 {
				continue
			}
			目标块 := c.模.新块()
			下一 := c.模.新块()
			// 带标签类型的情形名在 lower 层已统一换成 tag 数字（阶段 E），
			// 这里直接发表达式即可，不再靠拼音前缀猜 tag。
			模值, err := c.发表达式(子.List[1])
			if err != nil {
				return err
			}
			var 比 string
			if 文本 {
				比 = fmt.Sprintf("%%m%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = call i64 @serica_text_eq(i8* %s, i8* %s)\n", 比, 主, 模值))
				c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", c.trunc(比), 目标块, 下一))
			} else if 布尔 {
				比 = fmt.Sprintf("%%m%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = icmp eq i1 %s, %s\n", 比, 主, 模值))
				c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", 比, 目标块, 下一))
			} else {
				比 = fmt.Sprintf("%%m%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = icmp eq i64 %s, %s\n", 比, 主, 模值))
				c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", 比, 目标块, 下一))
			}
			c.写(目标块 + ":\n")
			c.已终 = false
			if b := 找子句(子, "body"); b != nil {
				if err := c.发体(b); err != nil {
					return err
				}
			}
			if !c.已终 {
				c.写(fmt.Sprintf("  br label %%%s\n", 结束))
			}
			c.写(下一 + ":\n")
			c.已终 = false
		}
	}
	if e := 找子句(n, "else"); e != nil {
		// 匹配的 else 是 `(else (body …))`，比 if 的 else 多一层 body 包装：
		// 直接把整个 else 交给 发体，`body` 原子会被当成子句跳过，分支体一句都不发
		// （「其他：结果记为0」这类兜底分支必须真的执行）
		if b := 找子句(e, "body"); b != nil {
			if err := c.发体(b); err != nil {
				return err
			}
		} else if err := c.发体(e); err != nil {
			return err
		}
	}
	if !c.已终 {
		c.写(fmt.Sprintf("  br label %%%s\n", 结束))
	}
	c.写(结束 + ":\n")
	c.已终 = false
	return nil
}

func (c *上下文) 发打印(n *sir.Node) error {
	for _, 参 := range n.List[1:] {
		v, err := c.发表达式(参)
		if err != nil {
			return err
		}
		if c.言类型(参) == "Text" {
			c.写(fmt.Sprintf("  call void @serica_text_print(i8* %s)\n", c.转(v, "i8*")))
			c.写("  call i32 @putchar(i32 10)\n")
		} else if c.言类型(参) == "Float64" {
			// 小数必须按 double 打（`%g`），不能落到下面按整数 `%lld` 的兜底：
			// printf 的 `%lld` 收 i64，而小数是 double，clang 直接报
			// 「defined with type 'double' but expected 'i64'」。
			// 格式与 C 运行时 `rt_print_f64`（`printf("%g\n")`）和 Rust（`{}`）对齐，
			// 三个源码后端本来就是 `%g` 语义（R-SER-332）。
			格式 := c.模.新串("%g\n")
			指针 := fmt.Sprintf("%%f%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = getelementptr inbounds [4 x i8], [4 x i8]* %s, i64 0, i64 0\n", 指针, 格式))
			c.写(fmt.Sprintf("  call i32 (i8*, ...) @printf(i8* %s, double %s)\n", 指针, c.转(v, "double")))
		} else if c.言类型(参) == "Bool" {
			// 真假按「真/假」打印，与 Go/C/Rust 的 rt_print_bool 一致（R-SER-131）
			指针 := func(内容 string) string {
				串 := c.模.新串(内容)
				p := fmt.Sprintf("%%s%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = getelementptr inbounds [%d x i8], [%d x i8]* %s, i64 0, i64 0\n",
					p, len(内容)+1, len(内容)+1, 串))
				return p
			}
			真, 假 := 指针("真"), 指针("假")
			条 := fmt.Sprintf("%%c%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = icmp ne i64 %s, 0\n", 条, c.转(v, "i64")))
			选 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = select i1 %s, i8* %s, i8* %s\n", 选, 条, 真, 假))
			// 用 printf("%s\n") 而不是 serica_text_print：后者只有 C 运行时定义，
			// LLVM 目标里是空的 declare，会链接失败（R-SER-131）
			格式S := c.模.新串("%s\n")
			指针S := fmt.Sprintf("%%f%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = getelementptr inbounds [4 x i8], [4 x i8]* %s, i64 0, i64 0\n", 指针S, 格式S))
			c.写(fmt.Sprintf("  call i32 (i8*, ...) @printf(i8* %s, i8* %s)\n", 指针S, 选))
		} else {
			格式 := c.模.新串("%lld\n")
			指针 := fmt.Sprintf("%%f%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = getelementptr inbounds [4 x i8], [4 x i8]* %s, i64 0, i64 0\n", 指针, 格式))
			c.写(fmt.Sprintf("  call i32 (i8*, ...) @printf(i8* %s, i64 %s)\n", 指针, c.转(v, "i64")))
		}
	}
	return nil
}

// —— 表达式 ——

// 发表达式 返回寄存器/常量文本，类型由 言类型 推断。
func (c *上下文) 发表达式(n *sir.Node) (string, error) {
	if n == nil {
		return "0", nil
	}
	if n.Str {
		串 := c.模.新串(n.Atom)
		if true {
			指针 := fmt.Sprintf("%%s%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = getelementptr inbounds [%d x i8], [%d x i8]* %s, i64 0, i64 0\n",
				指针, len(n.Atom)+1, len(n.Atom)+1, 串))
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from(i8* %s)\n", 值, 指针))
			c.寄存器[值] = "i8*"
			return 值, nil
		}
	}
	if n.Atom != "" {
		// 常数段（§1.5 常数：上限〈整数〉记为100）：直接内联成字面量（R-SER-133）
		if 值, ok := c.模.常数[n.Atom]; ok {
			return 值, nil
		}
		if 是整数(n.Atom) {
			return n.Atom, nil
		}
		if _, err := strconv.ParseFloat(n.Atom, 64); err == nil {
			return n.Atom, nil
		}
		if n.Atom == "true" {
			return "1", nil
		}
		if n.Atom == "false" {
			return "0", nil
		}
		if 变, ok := c.变量[n.Atom]; ok {
			if 变.类型 == "void" {
				return "0", nil
			}
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = load %s, %s* %s\n", 值, 变.类型, 变.类型, 变.槽))
			c.寄存器[值] = 变.类型
			return 值, nil
		}
		if g, ok := c.模.全局[n.Atom]; ok {
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = load %s, %s* @g_%s\n", 值, c.槽类型r(g.类型), c.槽类型r(g.类型), n.Atom))
			c.寄存器[值] = c.槽类型r(g.类型)
			return 值, nil
		}
		if _, ok := c.模.记录[n.Atom]; ok {
			return "null", nil
		}
		return "0", nil
	}
	if len(n.List) == 0 {
		return "0", nil
	}
	switch 头 := n.List[0].Atom; 头 {
	case "err-text":
		// `出错：` 段里的自动绑定名 `错误`（§1.12.2）
		值 := c.新名()
		c.写(fmt.Sprintf("  %s = call i8* @serica_err_text()\n", 值))
		c.寄存器[值] = "i8*"
		return 值, nil
	case "binary":
		return c.发二元(n)
	case "unary":
		return c.发一元(n)
	case "call":
		return c.发调用(n, true)
	case "atomic-加", "atomic-换":
		// 表达式形态返回旧值（§1.11.6）——`旧值记为原子加：计数、1。`
		return c.发原子(n)
	case "index":
		return c.发下标(n)
	case "field":
		return c.发字段(n)
	case "list-literal":
		表 := c.模.新块() // 只借计数器生成唯一名
		_ = 表
		槽型 := ""
		for _, 元 := range n.List[1:] {
			if 元.Atom == "true" || 元.Atom == "false" {
				槽型 = "Bool"
				break
			}
			if 元.Str {
				槽型 = "Text"
				break
			}
			if strings.Contains(元.Atom, ".") {
				槽型 = "Float64"
				break
			}
			// 记录列表：元素是记录构造（如 `点【横：3，纵：4】`）。
			// 降级层把它发成 `(call <记录名> (labeled 字段 值)…)`——头是 "call"，
			// 记录类型名在第二位；用 Is 判定，别名未 mangle 也不会漏。
			if 元.Head() == "call" && 元.At(1) != nil {
				if _, ok := c.模.记录[元.At(1).Atom]; ok {
					槽型 = "Record"
					break
				}
			}
			// 元素是记录变量时按变量类型判定
			if 元.Atom != "" {
				if 变, ok := c.变量[元.Atom]; ok {
					if _, ok := c.模.记录[变.言]; ok {
						槽型 = "Record"
						break
					}
				}
			}
		}
		建, 追, 槽 := "serica_list_new", "serica_list_append", "i64"
		switch 槽型 {
		case "Float64":
			建, 追, 槽 = "serica_flist_new", "serica_fappend", "double"
		case "Text":
			建, 追, 槽 = "serica_tlist_new", "serica_tappend", "i8*"
		case "Bool":
			建, 追, 槽 = "serica_blist_new", "serica_bappend", "i64"
		case "Record":
			建, 追, 槽 = "serica_rlist_new", "serica_rappend", "i8*"
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i8* @%s(i64 %d)\n", 值, 建, maxInt(4, len(n.List)-1)))
		for _, 元 := range n.List[1:] {
			v, err := c.发表达式(元)
			if err != nil {
				return "", err
			}
			c.写(fmt.Sprintf("  call void @%s(i8* %s, %s %s)\n", 追, 值, 槽, c.转(v, 槽)))
		}
		return 值, nil
	case "array-literal":
		// 定长数组是值类型，在 LLVM 里是 [N x T] 聚合：先零初始化，再逐项写，最后 load 出值
		if len(n.List) < 3 {
			return "0", nil
		}
		类 := 类型串(n.List[1])
		元, 长, ok := 数组形状(类)
		if !ok || 长 == "" {
			return "0", nil
		}
		聚合 := "[" + 长 + " x " + c.llr(元) + "]"
		数, err := strconv.Atoi(长)
		if err != nil || 数 <= 0 {
			return "0", nil
		}
		槽 := fmt.Sprintf("%%arr%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = alloca %s\n", 槽, 聚合))
		// 元素不足时剩下的槽必须显式清零：数组是值类型，整份 load 出去就是返回值，
		// 不初始化就把栈上的垃圾读进结果（`数组〈整数〉〈4〉` 只写 2 项就中招）。
		c.写(fmt.Sprintf("  store %s zeroinitializer, %s* %s\n", 聚合, 聚合, 槽))
		for i := 0; i < 数; i++ {
			子 := n.At(3 + i)
			if 子 == nil {
				continue
			}
			v, err := c.发表达式(子)
			if err != nil {
				return "", err
			}
			址 := fmt.Sprintf("%%ai%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = getelementptr inbounds %s, %s* %s, i64 0, i64 %d\n", 址, 聚合, 聚合, 槽, i))
			c.写(fmt.Sprintf("  store %s %s, %s* %s\n", c.llr(元), c.转(v, 元), c.llr(元), 址))
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = load %s, %s* %s\n", 值, 聚合, 聚合, 槽))
		return 值, nil
	case "collection":
		return c.发集合(n)
	case "zero":
		t := ""
		if len(n.List) >= 2 {
			t = 类型串(n.List[1])
		}
		return c.零值(t), nil
	case "cast":
		return c.发转换(n)
	case "paren":
		if len(n.List) >= 2 {
			return c.发表达式(n.List[1])
		}
	case "enum-member":
		if len(n.List) >= 2 {
			return "0", nil
		}
	case "labeled":
		if len(n.List) >= 2 {
			return c.发表达式(n.List[len(n.List)-1])
		}
	case "address":
		// §1.15 取数组元素的地址：`甲的第1项的地址` → GEP 到元素，再 bitcast 成 i8*
		// （R-SER-362）。以前没有这个形态，一路落到末尾 `return "0"`。
		if len(n.List) >= 2 && len(n.List[1].List) >= 3 && n.List[1].List[0].Atom == "index" {
			项 := n.List[1]
			聚, 元, _, ok := c.数组载入(项.List[1])
			if ok {
				基 := c.数组址(项.List[1])
				索, err := c.发表达式(项.List[2])
				if err != nil {
					return "", err
				}
				索 = c.转子(索)
				址 := fmt.Sprintf("%%t%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = getelementptr %s, %s* %s, i64 0, i64 %s\n", 址, 聚, 聚, 基, 索))
				值 := fmt.Sprintf("%%t%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = bitcast %s* %s to i8*\n", 值, c.llr(元), 址))
				return 值, nil
			}
		}
		// §1.15 取地址：局部变量的槽本身就是指针；全局符号 `@g_名` 本身就是地址。
		// 指针在 SSA 里统一用 i8*，所以这里要 bitcast，否则 `store i8* @g_jia`
		// 会被 clang 拒（@g_jia 是 i64*，见 R-SER-360）。
		if len(n.List) >= 2 {
			if id := n.List[1]; id.Atom != "" {
				基, 素 := "", ""
				if 变, ok := c.变量[id.Atom]; ok {
					基, 素 = 变.槽, 变.类型
				} else if _, 存在 := c.模.全局[id.Atom]; 存在 {
					基, 素 = "@g_"+id.Atom, c.模.槽类型(c.模.全局[id.Atom].类型)
				}
				if 基 != "" {
					if 素 == "i8*" || 素 == "void" {
						return 基, nil
					}
					值 := fmt.Sprintf("%%t%d", c.模.n)
					c.模.n++
					c.写(fmt.Sprintf("  %s = bitcast %s* %s to i8*\n", 值, 素, 基))
					return 值, nil
				}
			}
		}
	case "deref":
		// §1.15 解引用读：必须真 load，否则拿到的还是地址本身。
		if len(n.List) >= 2 {
			指, err := c.发表达式(n.List[1])
			if err != nil {
				return "", err
			}
			素 := c.指针元素型(n.List[1])
			if 素 == "" {
				return 指, nil // 类型不明：保持旧行为，别生成非法 load
			}
			if 指类型 := c.寄存器[指]; 指类型 == "i8*" || 指 == "" {
				转 := fmt.Sprintf("%%t%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = bitcast i8* %s to %s*\n", 转, 指, 素))
				指 = 转
			} else if strings.HasPrefix(指, "@g_") {
				转 := fmt.Sprintf("%%t%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = bitcast %s* %s to %s*\n", 转, 素, 指, 素))
				指 = 转
			}
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = load %s, %s* %s\n", 值, 素, 素, 指))
			c.寄存器[值] = 素
			return 值, nil
		}
	case "alloc":
		if len(n.List) >= 2 {
			t := c.llr(类型串(n.List[1]))
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_gc_alloc(i64 8)\n", 值))
			_ = t
			return 值, nil
		}
	}
	return "0", nil
}

// 指针元素型 给出「指针表达式」指向的 LLVM 类型。
// `(address x)` 的元素类型就是 x 的类型；标识符取它的声明类型里的元素。
func (c *上下文) 指针元素型(x *sir.Node) string {
	if x == nil {
		return ""
	}
	if len(x.List) >= 2 && x.List[0].Atom == "address" {
		if t := c.言类型(x.List[1]); t != "" {
			return c.llr(t)
		}
		return "i64"
	}
	if x.Atom != "" {
		if 源, ok := c.Serica类型[x.Atom]; ok {
			if 素 := 指针元素言(源); 素 != "" {
				return c.llr(素)
			}
		}
		if 变, ok := c.变量[x.Atom]; ok {
			if 素 := 指针元素言(变.言); 素 != "" {
				return c.llr(素)
			}
		}
		if g, ok := c.模.全局[x.Atom]; ok {
			if 素 := 指针元素言(g.类型); 素 != "" {
				return c.llr(素)
			}
		}
	}
	return ""
}

// 是整型名 判断节点是否为整数类型（用于 address 的元素类型兜底）。
func (c *上下文) 是整型名(x *sir.Node) bool {
	if x == nil || x.Atom == "" {
		return false
	}
	if 变, ok := c.变量[x.Atom]; ok {
		return 变.言 == "Int64"
	}
	if g, ok := c.模.全局[x.Atom]; ok {
		return g.类型 == "Int64"
	}
	return false
}

// 指针元素言 从 Serica 类型串 `指针〈T〉` 里取出 T。
func 指针元素言(t string) string {
	// SIR 形态：(ptr T)
	if strings.HasPrefix(t, "(ptr ") && strings.HasSuffix(t, ")") {
		return strings.TrimSuffix(strings.TrimPrefix(t, "(ptr "), ")")
	}
	for _, 前 := range []string{"指针〈", "指针<"} {
		if i := strings.Index(t, 前); i >= 0 {
			余 := t[i+len(前):]
			if j := strings.LastIndexAny(余, "〉>"); j > 0 {
				return 余[:j]
			}
		}
	}
	return ""
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func 是整数(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[0] == '-' {
		i = 1
	}
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (c *上下文) 零值(t string) string {
	if t == "Text" || t == "文本" {
		return c.空文本()
	}
	if 元, 长, ok := 数组形状(t); ok && 长 != "" {
		// 全零聚合：{ i64 0, i64 0, … }
		n, err := strconv.Atoi(长)
		if err != nil || n <= 0 {
			return "zeroinitializer"
		}
		零 := c.零值(元)
		部 := make([]string, n)
		for i := range 部 {
			部[i] = c.llr(元) + " " + 零
		}
		return "{ " + strings.Join(部, ", ") + " }"
	}
	if strings.HasPrefix(t, "(list") || strings.HasPrefix(t, "(array") {
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i8* @serica_list_new(i64 4)\n", 值))
		return 值
	}
	// 带标签类型的零值是全零 struct（§1.8.2.2）
	if c.llr(t) == "%SOpt" {
		return "{ i64 0, i64 0, double 0.0 }"
	}
	switch c.llr(t) {
	case "i64":
		return "0"
	case "double":
		return "0.0"
	case "i1":
		return "0"
	case "i8*":
		return c.空文本()
	}
	if _, ok := c.模.记录[t]; ok {
		return "null"
	}
	return "0"
}

// 空文本 生成一个空的 Text 常量（"" 的运行时表示）。
func (c *上下文) 空文本() string {
	串 := c.模.新串("")
	指针 := fmt.Sprintf("%%s%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = getelementptr inbounds [1 x i8], [1 x i8]* %s, i64 0, i64 0\n", 指针, 串))
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = call i8* @serica_text_from(i8* %s)\n", 值, 指针))
	c.寄存器[值] = "i8*"
	return 值
}

// 言类型 给出表达式的 Serica 类型（Text/Float64/Bool/Int64/记录名）。
func (c *上下文) 言类型(n *sir.Node) string {
	if n == nil {
		return "Int64"
	}
	if n.Atom != "" {
		if n.Str {
			return "Text"
		}
		if 是整数(n.Atom) {
			return "Int64"
		}
		if _, err := strconv.ParseFloat(n.Atom, 64); err == nil {
			return "Float64"
		}
		if n.Atom == "true" || n.Atom == "false" {
			return "Bool"
		}
		if 变, ok := c.变量[n.Atom]; ok {
			return 变.言
		}
		if g, ok := c.模.全局[n.Atom]; ok {
			return g.类型
		}
		if _, ok := c.模.记录[n.Atom]; ok {
			return n.Atom
		}
		return "Int64"
	}
	if len(n.List) == 0 {
		return "Int64"
	}
	switch 头 := n.List[0].Atom; 头 {
	case "binary":
		if len(n.List) >= 4 {
			op := n.List[1].Atom
			switch op {
			case "eq", "ne", "gt", "lt", "le", "ge", "and", "or":
				return "Bool"
			case "concat":
				return "Text"
			}
			左 := c.言类型(n.List[2])
			右 := c.言类型(n.List[3])
			if 左 == "Text" || 右 == "Text" {
				return "Text"
			}
			if 左 == "Float64" || 右 == "Float64" {
				return "Float64"
			}
			if 左 == "Bool" || 右 == "Bool" {
				return "Bool"
			}
			return "Int64"
		}
	case "unary":
		if len(n.List) >= 3 {
			if n.List[1].Atom == "not" {
				return "Bool"
			}
			return c.言类型(n.List[2])
		}
	case "collection":
		switch n.List[1].Atom {
		case "len-text", "len-list":
			return "Int64"
		case "concat":
			return "Text"
		case "slice":
			return "Text"
		}
	case "list-literal":
		// 元素类型决定列表运行时族；这里必须回真实元素名，
		// 不然索引/长度/字段访问都会按整数槽算（R-SER-06）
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
				if _, ok := c.模.记录[元.At(1).Atom]; ok {
					元型 = 元.At(1).Atom
					break
				}
			}
			if 元.Atom != "" {
				if 变, ok := c.变量[元.Atom]; ok {
					if _, ok := c.模.记录[变.言]; ok {
						元型 = 变.言
						break
					}
				}
			}
		}
		return "(list " + 元型 + ")"
	case "call":
		return c.调用类型(n)
	case "index":
		// 下标结果就是列表/数组的元素类型
		if 元, ok := 单参型(c.言类型(n.List[1]), "list"); ok {
			return 元
		}
		if 元, 长, ok := 数组形状(c.言类型(n.List[1])); ok && 长 != "" {
			return 元
		}
		return "Int64"
	case "field":
		if len(n.List) >= 3 {
			基 := c.言类型(n.List[1])
			if f, ok := c.模.记录[基]; ok {
				for _, 字 := range f {
					if 字.名 == n.List[2].Atom {
						return 字.类型
					}
				}
			}
		}
	case "zero":
		if len(n.List) >= 2 {
			return 类型串(n.List[1])
		}
	case "cast":
		// (cast 值 目标类型)：类型看第三个元素，不是被转换的值
		if len(n.List) >= 3 {
			return 类型串(n.List[2])
		}
	case "paren":
		if len(n.List) >= 2 {
			return c.言类型(n.List[1])
		}
	case "labeled":
		if len(n.List) >= 2 {
			return c.言类型(n.List[len(n.List)-1])
		}
	}
	return "Int64"
}

// 调用类型 按函数/通用/记录/内置签名给出结果类型。
func (c *上下文) 调用类型(n *sir.Node) string {
	if len(n.List) < 2 {
		return "Int64"
	}
	名 := n.List[1].Atom
	if _, ok := c.模.记录[名]; ok {
		return 名
	}
	if f, ok := c.模.函数[名]; ok {
		return f.结果
	}
	if f, ok := c.模.函数[名]; ok {
		return f.结果
	}
	if f, ok := c.模.通用[名]; ok {
		if f.类型参数[f.结果] {
			// 单态化：按第一个类型参数位置的实参定型
			for i, p := range f.参数 {
				if f.类型参数[p.类型] && i+2 < len(n.List) {
					return c.言类型(n.List[i+2])
				}
			}
			return "Int64"
		}
		return f.结果
	}
	switch 名 {
	case "截取", "jie_qu":
		return "Text"
	case "字数", "len_text", "wo_zi_shu":
		return "Int64"
	case "连接", "lian_jie":
		return "Text"
	case "文本化", "wen_ben_u5316", "转换文本":
		return "Text"
	case "字符", "zi_fu":
		return "Text"
	case "项数", "xiang_shu":
		return "Int64"
	}
	return "Int64"
}

func (c *上下文) trunc(reg string) string {
	if !strings.HasPrefix(reg, "%") {
		return reg
	}
	if c.寄存器[reg] == "i1" {
		return reg
	}
	值 := fmt.Sprintf("%%c%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = trunc i64 %s to i1\n", 值, reg))
	c.寄存器[值] = "i1" // 登记后避免同一寄存器被再 trunc 一次（i1 不能再转 i1）
	return 值
}

func (c *上下文) 布尔(v string) string {
	if v == "1" || v == "0" || v == "true" || v == "false" {
		if v == "true" {
			return "1"
		}
		if v == "false" {
			return "0"
		}
		return v
	}
	return v
}

// 转 在需要时做整数/浮点/文本指针之间的位转换。
func (c *上下文) 转(v, 目标 string) string {
	if 目标 == "" || 目标 == "void" {
		return v
	}
	// 文本位置的整数码点：`连接【「甲行」、换行符【】】` 里换行符是字符码点 10，
	// 直接塞进 i8* 会生成 `i8* 10` 这种非法 IR（R-SER-129）
	if 目标 == "i8*" && (c.寄存器[v] == "i64" || c.寄存器[v] == "") && 是整数(v) {
		值 := fmt.Sprintf("%%c%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_char(i64 %s)\n", 值, v))
		c.寄存器[值] = "i8*"
		return 值
	}
	if 目标 == "double" {
		if c.寄存器[v] == "double" || (strings.HasPrefix(v, "-") || !strings.HasPrefix(v, "%")) && strings.Contains(v, ".") {
			return v
		}
	}
	if 目标 == "double" && !strings.Contains(v, ".") {
		if 是整数(v) {
			return v + ".0"
		}
		值 := fmt.Sprintf("%%d%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = sitofp i64 %s to double\n", 值, v))
		return 值
	}
	if 目标 == "i1" {
		if v == "0" || v == "1" {
			return v
		}
		if c.寄存器[v] == "i1" {
			return v
		}
		return c.trunc(v)
	}
	if 目标 == "i64" && c.寄存器[v] == "i1" {
		值 := fmt.Sprintf("%%z%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = zext i1 %s to i64\n", 值, v))
		return 值
	}
	return v
}

func (c *上下文) 发二元(n *sir.Node) (string, error) {
	if len(n.List) < 4 {
		return "0", nil
	}
	op := n.List[1].Atom
	// §1.7.4：`并且` 左假即返回假、`或者` 左真即返回真。短路不是优化而是语义：
	// 右侧可能越界（`位不小于1并且表的第位项大于x` 里位为 0 时右侧是「第 0 项」），
	// 两侧都求值就会读出界外的 0，正是 R-SER-211 那批 idx=0 的来源。
	if op == "and" || op == "or" {
		return c.发短路(n, op)
	}
	左, err := c.发表达式(n.List[2])
	if err != nil {
		return "", err
	}
	右, err := c.发表达式(n.List[3])
	if err != nil {
		return "", err
	}
	左言 := 替换类型(c.言类型(n.List[2]), c.环境)
	右言 := 替换类型(c.言类型(n.List[3]), c.环境)
	// §1.15 指针偏移：`指针加上<字节数>`，按字节、不改类型（R-SER-361）。
	// 走 getelementptr i8 而不是 add：add 会把指针当整数算。
	if (op == "add" || op == "加上") && strings.HasPrefix(左言, "(ptr ") {
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = getelementptr i8, i8* %s, i64 %s\n", 值, 左, 右))
		c.寄存器[值] = "i8*"
		return 值, nil
	}
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++

	浮点 := 左言 == "Float64" || 右言 == "Float64"
	转浮 := func(s string, 已浮 bool) string {
		if 已浮 {
			return s
		}
		if 是整数(s) {
			return s + ".0"
		}
		值 := fmt.Sprintf("%%d%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = sitofp i64 %s to double\n", 值, s))
		return 值
	}
	if 左言 == "Text" || 右言 == "Text" || op == "concat" {
		switch op {
		case "concat":
			左 = c.转(左, "i8*")
			右 = c.转(右, "i8*")
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_concat(i8* %s, i8* %s)\n", 值, 左, 右))
			c.寄存器[值] = "i8*"
			return 值, nil
		case "eq", "ne":
			c.写(fmt.Sprintf("  %s = call i64 @serica_text_eq(i8* %s, i8* %s)\n", 值, 左, 右))
			if op == "eq" {
				return c.trunc(值), nil
			}
			反 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = icmp eq i64 %s, 0\n", 反, 值))
			return 反, nil
		}
	}

	switch op {
	case "add", "sub", "mul", "div", "mod", "shl", "shr", "and_bits", "or_bits", "xor_bits",
		"band", "bor", "bxor", "按位与", "按位或", "按位异或":
		if 浮点 && (op == "add" || op == "sub" || op == "mul" || op == "div") {
			a, b := 转浮(左, 左言 == "Float64"), 转浮(右, 右言 == "Float64")
			指令 := map[string]string{"add": "fadd", "sub": "fsub", "mul": "fmul", "div": "fdiv"}[op]
			c.写(fmt.Sprintf("  %s = %s double %s, %s\n", 值, 指令, a, b))
			c.寄存器[值] = "double"
			return 值, nil
		}
		指令 := map[string]string{
			"add": "add", "sub": "sub", "mul": "mul", "div": "sdiv", "mod": "srem",
			"shl": "shl", "shr": "ashr", "and_bits": "and", "按位与": "and",
			"or_bits": "or", "按位或": "or", "xor_bits": "xor", "按位异或": "xor",
			"band": "and", "bor": "or", "bxor": "xor",
		}[op]
		if 指令 == "" {
			指令 = op
		}
		if 替换, ok := map[string]string{"band": "and", "bor": "or", "bxor": "xor"}[指令]; ok {
			指令 = 替换
		}
		if 指令 == "" {
			指令 = "add"
		}
		// add/sub/mul 走溢出检查（手册 §1.7）；div/mod 保留原样（除零另有检查）
		if 指令 == "add" || 指令 == "sub" || 指令 == "mul" || 指令 == "sdiv" || 指令 == "srem" {
			名 := 指令
			if 名 == "sdiv" {
				名 = "div"
			} else if 名 == "srem" {
				名 = "mod"
			}
			c.写(fmt.Sprintf("  %s = call i64 @serica_i%s(i64 %s, i64 %s)\n", 值, 名, 左, 右))
			c.寄存器[值] = "i64"
			return 值, nil
		}
		c.写(fmt.Sprintf("  %s = %s i64 %s, %s\n", 值, 指令, 左, 右))
		c.寄存器[值] = "i64"
		return 值, nil
	case "eq", "ne", "gt", "lt", "ge", "le", "大于", "小于":
		指令 := map[string]string{"eq": "eq", "ne": "ne", "gt": "sgt", "lt": "slt",
			"ge": "sge", "le": "sle", "大于": "sgt", "小于": "slt"}[op]
		if 指令 == "" {
			// 语言层的比较词可能以中文出现在 .sir 里
			switch op {
			case "等于":
				指令 = "eq"
			case "不等于":
				指令 = "ne"
			case "大于":
				指令 = "sgt"
			case "小于":
				指令 = "slt"
			case "不小于":
				指令 = "sge"
			case "不大于":
				指令 = "sle"
			default:
				指令 = "eq"
			}
		}
		if 浮点 {
			f := map[string]string{"eq": "oeq", "ne": "one", "sgt": "ogt", "slt": "olt", "sge": "oge", "sle": "ole"}[指令]
			c.写(fmt.Sprintf("  %s = fcmp %s double %s, %s\n", 值, f, 转浮(左, 左言 == "Float64"), 转浮(右, 右言 == "Float64")))
			return 值, nil
		}
		if 左言 == "Text" || 右言 == "Text" {
			// 文本大小比较按字典序：先取 rt 的 -1/0/1，再和 0 比（R-SER-145）
			差 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i64 @serica_text_cmp(i8* %s, i8* %s)\n", 差, c.转(左, "i8*"), c.转(右, "i8*")))
			指 := map[string]string{"eq": "eq", "ne": "ne", "sgt": "sgt", "slt": "slt", "sge": "sge", "sle": "sle"}[指令]
			c.写(fmt.Sprintf("  %s = icmp %s i64 %s, 0\n", 值, 指, 差))
			c.寄存器[值] = "i1"
			return 值, nil
		}
		// 比较width按操作数走：bool 是 i1，用 i64 比较会生成
		// `icmp eq i64 %x, 0` 而 %x 是 i1，clang 报 value doesn't match（R-SER-357）。
		比较型 := "i64"
		if 左言 == "Bool" || 右言 == "Bool" {
			比较型 = "i1"
		}
		c.写(fmt.Sprintf("  %s = icmp %s %s %s, %s\n", 值, 指令, 比较型, 左, 右))
		c.寄存器[值] = "i1"
		return 值, nil
	case "and":
		c.写(fmt.Sprintf("  %s = and i1 %s, %s\n", 值, c.布尔(左), c.布尔(右)))
		return 值, nil
	case "or":
		c.写(fmt.Sprintf("  %s = or i1 %s, %s\n", 值, c.布尔(左), c.布尔(右)))
		return 值, nil
	}
	c.写(fmt.Sprintf("  %s = add i64 %s, %s\n", 值, 左, 右))
	c.寄存器[值] = "i64"
	return 值, nil
}

// 发返回 写一条 ret，先弹调用栈帧（§1.12.1）。异常返回也走这里：
// 正常返回时标志为 0 才真的弹，抛出后返回的函数要把帧留在栈上供 fatal 打印。
func (c *上下文) 发返回(s string) {
	c.写("  call void @serica_pop_clean()\n")
	c.写(s)
}

// 发短路 生成 `并且`/`或者` 的短路求值：左侧定胜负时右侧不求值（§1.7.4）。
//
//	%l = <左>
//	br i1 %l, label %算右, label %短路        ; or 时两个目标对调
//	算右:   %r = <右>   br label %汇合
//	短路:   br label %汇合
//	汇合:   %v = phi i1 [ %r, %算右 ], [ 0/1, %短路 ]
func (c *上下文) 发短路(n *sir.Node, op string) (string, error) {
	左, err := c.发表达式(n.List[2])
	if err != nil {
		return "", err
	}
	算右 := c.模.新块()
	短块 := c.模.新块()
	汇合 := c.模.新块()
	// and：左真才求右；or：左假才求右
	真目标, 假目标 := 算右, 短块
	if op == "or" {
		真目标, 假目标 = 短块, 算右
	}
	c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", c.布尔(左), 真目标, 假目标))
	c.写(算右 + ":\n")
	c.当前 = 算右
	右, err := c.发表达式(n.List[3])
	if err != nil {
		return "", err
	}
	// 右子树自己可能开新块，phi 的前驱必须写「br 实际所在的块」
	当前 := c.当前
	if 当前 == "" {
		当前 = 算右
	}
	c.写(fmt.Sprintf("  br label %%%s\n", 汇合))
	c.写(短块 + ":\n")
	c.写(fmt.Sprintf("  br label %%%s\n", 汇合))
	c.写(汇合 + ":\n")
	// 短路分支的常量：and 短路即假、or 短路即真
	短值 := "0"
	if op == "or" {
		短值 = "1"
	}
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = phi i1 [ %s, %%%s ], [ %s, %%%s ]\n", 值, c.布尔(右), 当前, 短值, 短块))
	c.寄存器[值] = "i1"
	c.当前 = 汇合
	c.已终 = false
	return 值, nil
}

// 单态实例 按实参类型为 LLVM 侧的泛型登记一份实例（§1.13.3）。
// 拆类型参数串 把 SIR 的类型串拆成 (基名, [参数…])。
// SIR 里类型是 S 表达式：`(list jia_xing)`、`(dict Text jia_xing)`、裸名 `jia_xing`。
// 早前版本按 `列表〈甲型〉` 这种显示名拆，永远拆不开（R-SER-268）。
func 拆类型参数串(s string) (string, []string) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "(") {
		return s, nil
	}
	if !strings.HasSuffix(s, ")") {
		return s, nil
	}
	内 := strings.TrimSpace(s[1 : len(s)-1])
	// 按空白切分，但括号内不切
	部 := []string{}
	深 := 0
	起 := 0
	r := []rune(内)
	for k := 0; k < len(r); k++ {
		switch r[k] {
		case '(':
			深++
		case ')':
			深--
		case ' ', '\t':
			if 深 == 0 {
				部 = append(部, string(r[起:k]))
				起 = k + 1
			}
		}
	}
	部 = append(部, string(r[起:]))
	净 := []string{}
	for _, x := range 部 {
		if x = strings.TrimSpace(x); x != "" {
			净 = append(净, x)
		}
	}
	if len(净) == 0 {
		return s, nil
	}
	return 净[0], 净[1:]
}

// 配型 按结构把形参类型串 `形` 与实参类型串 `实` 对齐，收集类型参数绑定。
// 类型参数可能嵌在容器里（`(list jia_xing)`、`(dict Text jia_xing)`），
// 必须递归配对，只查顶层会让环境全空（R-SER-266 / 268）。
func 配型(形, 实 string, 类型参数 map[string]bool, 环境 map[string]string) {
	形 = strings.TrimSpace(形)
	实 = strings.TrimSpace(实)
	if 类型参数[形] {
		if _, ok := 环境[形]; !ok {
			环境[形] = 实
		}
		return
	}
	形基, 形参 := 拆类型参数串(形)
	实基, 实参 := 拆类型参数串(实)
	if 形基 != 实基 || len(形参) == 0 || len(形参) != len(实参) {
		return
	}
	for i := range 形参 {
		配型(形参[i], 实参[i], 类型参数, 环境)
	}
}

func (c *上下文) 单态实例(名 string, f *函数, 实参 []*sir.Node) (string, map[string]string, error) {
	环境 := map[string]string{}
	for i, 参 := range 实参 {
		if i >= len(f.参数) {
			break
		}
		形 := f.参数[i].类型
		实 := 替换类型(c.言类型(参), c.环境)
		配型(形, 实, f.类型参数, 环境)
	}
	for 参 := range f.类型参数 {
		if v, ok := 环境[参]; ok && f.类型参数[v] {
			return "", nil, fmt.Errorf("E4020 泛型『%s』的类型参数「%s」在本处无法确定（实参类型仍是类型参数）", 名, 参)
		}
	}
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
	if !c.模.实例[实例名] {
		c.模.实例[实例名] = true
		c.模.待实例 = append(c.模.待实例, 实例请求{函: f, 名: 实例名, 环境: 环境})
	}
	return 实例名, 环境, nil
}

func (c *上下文) 发一元(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	op := n.List[1].Atom
	v, err := c.发表达式(n.List[2])
	if err != nil {
		return "", err
	}
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	switch op {
	case "不是":
		// 逻辑非：真假取反
		c.写(fmt.Sprintf("  %s = xor i1 %s, 1\n", 值, c.布尔(v)))
		c.寄存器[值] = "i1"
		return 值, nil
	case "not", "取反":
		// 按位取反：整数全部位翻转（R-SER-130）
		c.写(fmt.Sprintf("  %s = xor i64 %s, -1\n", 值, v))
		c.寄存器[值] = "i64"
		return 值, nil
	case "neg", "负":
		// 操作数是小数时必须用 fneg：`sub i64 0, 1.5` 会让 clang 报
		// "floating point constant invalid for type"（ERRORS R-SER-155）。
		if c.寄存器[v] == "double" || strings.Contains(v, ".") {
			c.写(fmt.Sprintf("  %s = fneg double %s\n", 值, v))
			c.寄存器[值] = "double"
			return 值, nil
		}
		c.写(fmt.Sprintf("  %s = sub i64 0, %s\n", 值, v))
		c.寄存器[值] = "i64"
		return 值, nil
	}
	return v, nil
}

func (c *上下文) 发集合(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	op := n.List[1].Atom
	switch op {
	case "len-text", "len_text", "字数":
		v, err := c.发表达式(n.List[2])
		if err != nil {
			return "", err
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i64 @serica_text_len(i8* %s)\n", 值, v))
		return 值, nil
	case "len-list", "项数":
		// 定长数组长度是编译期常量（§1.8.2.1）
		if _, _, 长, ok := c.数组载入(n.List[2]); ok && 长 != "" {
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = add i64 0, %s\n", 值, 长))
			c.寄存器[值] = "i64"
			return 值, nil
		}
		v, err := c.发表达式(n.List[2])
		if err != nil {
			return "", err
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		列表型 := c.言类型(n.List[2])
		if c.函 != nil {
			for _, p := range c.函.参数 {
				if p.名 == n.List[2].Atom {
					列表型 = 替换类型(p.类型, c.环境)
					break
				}
			}
		}
		if 列表槽型(列表型) == "Record" {
			// 记录列表自有一套结构体，长度不能按整数列表读（SList 布局不同）
			c.写(fmt.Sprintf("  %s = call i64 @serica_rlen(i8* %s)\n", 值, v))
			return 值, nil
		}
		c.写(fmt.Sprintf("  %s = call i64 @serica_list_len(i8* %s)\n", 值, v))
		return 值, nil
	case "slice", "截取":
		if len(n.List) < 5 {
			return "0", nil
		}
		a, err := c.发表达式(n.List[2])
		if err != nil {
			return "", err
		}
		起, err := c.发表达式(n.List[3])
		if err != nil {
			return "", err
		}
		止, err := c.发表达式(n.List[4])
		if err != nil {
			return "", err
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i8* @serica_text_slice(i8* %s, i64 %s, i64 %s)\n", 值, a, 起, 止))
		return 值, nil
	}
	return "0", nil
}

func (c *上下文) 发下标(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	// 定长数组是值类型：取址后 GEP，再 load；列表走运行时（§1.8.2.1）
	if 聚合, 元, 数组长度, ok := c.数组载入(n.List[1]); ok {
		idx, err := c.发表达式(n.List[2])
		if err != nil {
			return "", err
		}
		// 变量下标越界要在运行期抛「数组越界」（S-002）；字面量下标由类型层挡。
		界 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		// 检查函数收的是 1-based 下标并自己减 1，所以这里不能用 转子（它也减 1）
		c.写(fmt.Sprintf("  %s = call i64 @serica_arr_chk(i64 %s, i64 %s)\n", 界, idx, 数组长度))
		址 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = getelementptr inbounds %s, %s* %s, i64 0, i64 %s\n", 址, 聚合, 聚合, c.数组址(n.List[1]), 界))
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = load %s, %s* %s\n", 值, c.llr(元), c.llr(元), 址))
		c.寄存器[值] = c.llr(元)
		return 值, nil
	}
	表, err := c.发表达式(n.List[1])
	if err != nil {
		return "", err
	}
	idx, err := c.发表达式(n.List[2])
	if err != nil {
		return "", err
	}
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	表型 := c.言类型(n.List[1])
	// 泛型实例化的参数类型（如 `列表〈甲型〉` 实例化为 Int64）：
	// 言类型 只查 c.变量 拿不到参数类型，需要从函数参数 + 单态化环境解析。
	if c.函 != nil {
		for _, p := range c.函.参数 {
			if p.名 == n.List[1].Atom {
				表型 = 替换类型(p.类型, c.环境)
				break
			}
		}
	}
	if 槽 := 列表槽型(表型); 槽 != "" {
		switch 槽 {
		case "Float64":
			c.写(fmt.Sprintf("  %s = call double @serica_fget(i8* %s, i64 %s)\n", 值, 表, idx))
			c.寄存器[值] = "double"
			return 值, nil
		case "Bool":
			c.写(fmt.Sprintf("  %s = call i64 @serica_bget(i8* %s, i64 %s)\n", 值, 表, idx))
			c.寄存器[值] = "i64"
			return 值, nil
		case "Text":
			c.写(fmt.Sprintf("  %s = call i8* @serica_tget(i8* %s, i64 %s)\n", 值, 表, idx))
			c.寄存器[值] = "i8*"
			return 值, nil
		case "Record":
			// 记录槽里放的是记录指针，取出来直接就是记录本身
			c.写(fmt.Sprintf("  %s = call i8* @serica_rget(i8* %s, i64 %s)\n", 值, 表, idx))
			c.寄存器[值] = "i8*"
			return 值, nil
		}
	}
	c.写(fmt.Sprintf("  %s = call i64 @serica_list_get(i8* %s, i64 %s)\n", 值, 表, idx))
	return 值, nil
}

// 转子 Serica 索引从 1 起，LLVM 从 0 起（§1.6 R-SER-06）。
func (c *上下文) 转子(idx string) string {
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = sub i64 %s, 1\n", 值, idx))
	return 值
}

// 数组址 取数组表达式的槽地址；字面量等临时值先落一个临时槽。
func (c *上下文) 数组址(x *sir.Node) string {
	if x != nil && x.Atom != "" {
		if 变, ok := c.变量[x.Atom]; ok {
			return 变.槽
		}
		// 全局数组：`@g_名` 本身就是 `[N x T]` 的地址，正是 GEP 要的基址。
		// 以前这里落到下面的 发表达式，生成 `%t = load [N x T], ...* @g_名`，
		// 再把**值**当基址喂给 getelementptr，clang 报
		// `'%t' defined with type '[3 x i64]' but expected 'ptr'`（R-SER-355）。
		if g, 存在 := c.模.全局[x.Atom]; 存在 {
			if strings.HasPrefix(c.模.槽类型(g.类型), "[") {
				return "@g_" + x.Atom
			}
		}
	}
	v, err := c.发表达式(x)
	if err != nil {
		return v
	}
	return v
}

// 数组载入 判断表达式是不是定长数组，返回 LLVM 聚合类型、元素类型与编译期长度。
func (c *上下文) 数组载入(x *sir.Node) (聚合, 元, 长 string, ok bool) {
	言 := ""
	if x != nil && x.Atom != "" {
		if 变, 存在 := c.变量[x.Atom]; 存在 {
			言 = 变.言
		}
	}
	if 言 == "" && x != nil && x.Atom != "" {
		if 条, 存在 := c.模.全局[x.Atom]; 存在 {
			言 = 条.类型
		}
	}
	if e, n, 是 := 数组形状(言); 是 && n != "" {
		return "[" + n + " x " + c.llr(e) + "]", e, n, true
	}
	return "", "", "", false
}

// 发setField 处理 `(set-field 名 字段 值)`：GEP 到字段槽后 store。
func (c *上下文) 发setField(n *sir.Node) error {
	if len(n.List) < 4 {
		return nil
	}
	基 := c.言类型(n.List[1])
	表, ok := c.模.记录[基]
	if !ok {
		return fmt.Errorf("字段写：%s 不是记录类型", 基)
	}
	序 := -1
	for i, f := range 表 {
		if f.名 == n.List[2].Atom {
			序 = i
			break
		}
	}
	if 序 < 0 {
		return fmt.Errorf("字段写：%s 没有字段 %s", 基, n.List[2].Atom)
	}
	指针, err := c.发表达式(n.List[1])
	if err != nil {
		return err
	}
	值, err := c.发表达式(n.List[3])
	if err != nil {
		return err
	}
	字段类型 := c.llr(表[序].类型)
	槽 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = getelementptr inbounds %%%s, %%%s* %s, i32 0, i32 %d\n",
		槽, 基, 基, 指针, 序))
	c.写(fmt.Sprintf("  store %s %s, %s* %s\n", 字段类型, c.转(值, 字段类型), 字段类型, 槽))
	return nil
}

func (c *上下文) 发字段(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	基 := c.言类型(n.List[1])
	表, ok := c.模.记录[基]
	if !ok {
		return "0", nil
	}
	序 := -1
	for i, f := range 表 {
		if f.名 == n.List[2].Atom {
			序 = i
			break
		}
	}
	if 序 < 0 {
		return "0", nil
	}
	指针, err := c.发表达式(n.List[1])
	if err != nil {
		return "", err
	}
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	字段类型 := c.llr(表[序].类型)
	c.写(fmt.Sprintf("  %s = getelementptr inbounds %%%s, %%%s* %s, i32 0, i32 %d\n",
		值, 基, 基, 指针, 序))
	载 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = load %s, %s* %s\n", 载, 字段类型, 字段类型, 值))
	c.寄存器[载] = 字段类型
	return 载, nil
}

// 发内置 生成内置操作调用。参类型逐位给出（空串表示不带类型标注），
// 结果类型为 void 时不产生名字（LLVM 不允许给 void 指令命名）。
func (c *上下文) 发内置(实参 []*sir.Node, 参类型 []string, 函数, 结果类型 string) (string, error) {
	已发 := make([]string, 0, len(实参))
	for i, a := range 实参 {
		v, err := c.发表达式(a)
		if err != nil {
			return "", err
		}
		if i < len(参类型) && 参类型[i] != "" {
			已发 = append(已发, 参类型[i]+" "+c.转(v, 参类型[i]))
		} else {
			已发 = append(已发, v)
		}
	}
	if 结果类型 == "void" {
		c.写(fmt.Sprintf("  call void %s(%s)\n", 函数, strings.Join(已发, ", ")))
		return "0", nil
	}
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = call %s %s(%s)\n", 值, 结果类型, 函数, strings.Join(已发, ", ")))
	c.寄存器[值] = 结果类型
	return 值, nil
}

// 发一元内置 生成单参内置调用。
func (c *上下文) 发一元内置(实参 []*sir.Node, 参类型, 函数, 结果类型 string) (string, error) {
	if len(实参) < 1 {
		return "0", nil
	}
	return c.发内置(实参[:1], []string{参类型}, 函数, 结果类型)
}

// 发二元内置 生成双参内置调用。
func (c *上下文) 发二元内置(实参 []*sir.Node, 参类型, 函数, 结果类型 string) (string, error) {
	if len(实参) < 2 {
		return "0", nil
	}
	return c.发内置(实参[:2], []string{参类型, 参类型}, 函数, 结果类型)
}

// 发三元内置 生成三参内置调用。
func (c *上下文) 发三元内置(实参 []*sir.Node, 参类型, 函数, 结果类型 string) (string, error) {
	if len(实参) < 3 {
		return "0", nil
	}
	return c.发内置(实参[:3], []string{参类型, 参类型, 参类型}, 函数, 结果类型)
}

// 发无参内置 生成不带实参的内置调用。
func (c *上下文) 发无参内置(函数, 结果类型 string) (string, error) {
	return c.发内置(nil, nil, 函数, 结果类型)
}

// 发调用 处理内置集合操作、记录构造与普通函数调用。
func (c *上下文) 发调用(n *sir.Node, 要值 bool) (string, error) {
	if len(n.List) < 2 {
		return "0", nil
	}
	名 := n.List[1].Atom
	实参 := n.List[2:]

	// 内存内置按手册 L1504「实现随 bare 推迟」排在裸机目标之后：语法与语义都合法，
	// 但当前四个目标都不生成代码。明确报错，不许静默返回 0（§1.4.6 同款要求）
	if 中文, ok := 内存内置[名]; ok {
		return "", 未实现内存内置(中文)
	}
	if 中文, ok := 系统内置[名]; ok {
		return "", 未实现系统内置(中文)
	}

	switch 名 {
	// 带标签类型 helper（§1.8.2.2 / R-SER-198）
	case "rt_opt_make":
		return c.发内置(实参, []string{"i64", "i64"}, "@rt_opt_make", "%SOpt")
	case "rt_opt_make_f":
		// 小数载荷走浮点槽（§1.8.2.2）
		return c.发内置(实参, []string{"i64", "double"}, "@rt_opt_make_f", "%SOpt")
	case "rt_opt_make_s":
		// 文本载荷走 i8* 槽（§1.8.2 L1225 的「成败〈整数、文本〉」）
		return c.发内置(实参, []string{"i64", "i8*"}, "@rt_opt_make_s", "%SOpt")
	case "rt_opt_val_s":
		return c.发一元内置(实参, "%SOpt", "@rt_opt_val_s", "i8*")
	case "rt_opt_checked_val_s":
		if len(实参) < 2 {
			return "null", nil
		}
		return c.发内置(实参[:2], []string{"%SOpt", "i64"}, "@rt_opt_checked_val_s", "i8*")
	case "rt_opt_val_f":
		return c.发一元内置(实参, "%SOpt", "@rt_opt_val_f", "double")
	case "rt_opt_checked_val_f":
		if len(实参) < 2 {
			return "0.0", nil
		}
		return c.发内置(实参[:2], []string{"%SOpt", "i64"}, "@rt_opt_checked_val_f", "double")
	case "rt_opt_tag":
		return c.发一元内置(实参, "%SOpt", "@rt_opt_tag", "i64")
	case "rt_opt_val":
		return c.发一元内置(实参, "%SOpt", "@rt_opt_val", "i64")
	case "rt_opt_checked_val":
		if len(实参) < 2 {
			return "0", nil
		}
		return c.发内置(实参[:2], []string{"%SOpt", "i64"}, "@rt_opt_checked_val", "i64")
	// 数学内置（§1.4.1）
	case "绝对值":
		return c.发一元内置(实参, "i64", "@serica_abs_i", "i64")
	case "最大值":
		return c.发二元内置(实参, "i64", "@serica_max_i", "i64")
	case "最小值":
		return c.发二元内置(实参, "i64", "@serica_min_i", "i64")
	case "幂":
		return c.发二元内置(实参, "i64", "@serica_pow_i", "i64")
	case "平方根":
		return c.发一元内置(实参, "double", "@serica_sqrt_d", "double")
	case "取整":
		return c.发一元内置(实参, "double", "@serica_trunc_i", "i64")
	// 文本与位模式内置（§1.4.1）
	case "寻找子串":
		return c.发二元内置(实参, "i8*", "@serica_text_find", "i64")
	case "替换子串":
		return c.发三元内置(实参, "i8*", "@serica_text_replace", "i8*")
	case "比较文本":
		return c.发二元内置(实参, "i8*", "@serica_text_cmp", "i64")
	case "位模式":
		return c.发一元内置(实参, "i8*", "@serica_text_to_hexnum", "i64")
	case "十六进制":
		return c.发一元内置(实参, "i64", "@serica_i64_to_hex", "i8*")
	case "二进制":
		return c.发一元内置(实参, "i64", "@serica_i64_to_bin", "i8*")
	// 系统内置（§1.4.1）
	case "读取文本":
		return c.发一元内置(实参, "i8*", "@serica_read_text", "i8*")
	case "写入文本":
		return c.发二元内置(实参, "i8*", "@serica_write_text", "void")
	case "读取参数":
		return c.发一元内置(实参, "i64", "@serica_read_arg", "i8*")
	case "写入错误":
		return c.发一元内置(实参, "i8*", "@serica_write_err", "void")
	case "读取环境":
		return c.发一元内置(实参, "i8*", "@serica_read_env", "i8*")
	case "启动程序":
		return c.发一元内置(实参, "i8*", "@serica_spawn", "i64")
	case "等待程序":
		return c.发一元内置(实参, "i64", "@serica_wait", "i64")
	case "打开连接":
		return c.发一元内置(实参, "i8*", "@serica_connect", "i64")
	case "发送文本":
		return c.发内置(实参, []string{"i64", "i8*"}, "@serica_send_text", "i64")
	case "接收文本":
		return c.发一元内置(实参, "i64", "@serica_recv_text", "i8*")
	case "关闭连接":
		return c.发一元内置(实参, "i64", "@serica_close_conn", "void")
	case "当前时间":
		return c.发无参内置("@serica_now", "i64")
	case "休眠":
		return c.发一元内置(实参, "i64", "@serica_sleep_ms", "void")
	case "随机整数":
		return c.发二元内置(实参, "i64", "@serica_rand_range", "i64")
	case "断言":
		return c.发一元内置(实参, "i64", "@serica_assert", "void")
	case "终止":
		return c.发一元内置(实参, "i64", "@serica_exit", "void")
	// 列表内置（§1.4.1）
	case "排序列表":
		return c.发一元内置(实参, "i8*", "@serica_list_sort", "i8*")
	case "寻找列表":
		return c.发内置(实参, []string{"i8*", "i64"}, "@serica_list_find", "i64")
	case "字符", "zi_fu":
		if len(实参) >= 1 {
			v, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			if c.言类型(实参[0]) == "Text" || c.寄存器[v] == "i8*" {
				return v, nil
			}
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_char(i64 %s)\n", 值, c.转(v, "i64")))
			c.寄存器[值] = "i8*"
			return 值, nil
		}
		return "0", nil
	case "转换整数", "zhuan_huan_zheng_shu":
		if len(实参) >= 1 {
			v, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			return c.软转(v, c.言类型(实参[0]), "i64"), nil
		}
		return "0", nil
	case "转换小数", "zhuan_huan_xiao_shu":
		if len(实参) >= 1 {
			v, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			return c.软转(v, c.言类型(实参[0]), "double"), nil
		}
		return "0", nil
	case "转换字符", "zhuan_huan_zi_fu":
		if len(实参) >= 1 {
			v, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_char(i64 %s)\n", 值, c.转(v, "i64")))
			c.寄存器[值] = "i8*"
			return 值, nil
		}
		return "null", nil
	case "文本化", "wen_ben_u5316", "zhuan_huan_wen_ben", "转换文本":
		if len(实参) >= 1 {
			v, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			if c.言类型(实参[0]) == "Text" || c.寄存器[v] == "i8*" {
				return v, nil
			}
			if c.寄存器[v] == "double" || c.言类型(实参[0]) == "Float64" {
				值 := fmt.Sprintf("%%t%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_f64(double %s)\n", 值, c.转(v, "double")))
				c.寄存器[值] = "i8*"
				return 值, nil
			}
			if c.寄存器[v] == "i1" || c.言类型(实参[0]) == "Bool" {
				值 := fmt.Sprintf("%%t%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_bool(i64 %s)\n", 值, c.转(v, "i64")))
				c.寄存器[值] = "i8*"
				return 值, nil
			}
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_int(i64 %s)\n", 值, c.转(v, "i64")))
			c.寄存器[值] = "i8*"
			return 值, nil
		}
		return "0", nil
	case "连接", "lian_jie":
		if len(实参) >= 2 {
			左, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			右, err := c.发表达式(实参[1])
			if err != nil {
				return "", err
			}
			左 = c.转(左, "i8*")
			右 = c.转(右, "i8*")
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_concat(i8* %s, i8* %s)\n", 值, 左, 右))
			c.寄存器[值] = "i8*"
			return 值, nil
		}
		return "0", nil
	case "字数", "len_text", "zi_shu":
		if len(实参) >= 1 {
			v, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i64 @serica_text_len(i8* %s)\n", 值, v))
			c.寄存器[值] = "i64"
			return 值, nil
		}
		return "0", nil
	case "追加", "zhui_jia", "append":
		if len(实参) >= 2 {
			表, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			值, err := c.发表达式(实参[1])
			if err != nil {
				return "", err
			}
			c.写(fmt.Sprintf("  call void @serica_list_append(i8* %s, i64 %s)\n", 表, c.转(值, "i64")))
		}
		return "0", nil
	case "删除", "shan_chu", "remove":
		if len(实参) >= 2 {
			表, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			值, err := c.发表达式(实参[1])
			if err != nil {
				return "", err
			}
			c.写(fmt.Sprintf("  call void @serica_list_remove(i8* %s, i64 %s)\n", 表, c.转(值, "i64")))
		}
		return "0", nil
	case "插入", "cha_ru", "insert":
		if len(实参) >= 3 {
			表, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			位, err := c.发表达式(实参[1])
			if err != nil {
				return "", err
			}
			值, err := c.发表达式(实参[2])
			if err != nil {
				return "", err
			}
			c.写(fmt.Sprintf("  call void @serica_list_insert(i8* %s, i64 %s, i64 %s)\n", 表, 位, 值))
		}
		return "0", nil
	}

	// 记录构造：名字是已登记的类型
	if 表, ok := c.模.记录[名]; ok {
		// 记录必须落在堆上：用 alloca 的话函数一返回指针就悬垂（记录可跨函数传递）。
		槽 := fmt.Sprintf("%%r%d", c.模.n)
		c.模.n++
		原始 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i8* @serica_gc_alloc(i64 %d)\n", 原始, len(表)*8))
		c.写(fmt.Sprintf("  %s = bitcast i8* %s to %%%s*\n", 槽, 原始, 名))
		for _, 参 := range 实参 {
			if 参.Atom != "" || len(参.List) < 3 || 参.List[0].Atom != "labeled" {
				continue
			}
			字段名 := 参.List[1].Atom
			序 := -1
			for i, f := range 表 {
				if f.名 == 字段名 {
					序 = i
					break
				}
			}
			if 序 < 0 {
				continue
			}
			值, err := c.发表达式(参.List[2])
			if err != nil {
				return "", err
			}
			字段类型 := c.llr(表[序].类型)
			指针 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = getelementptr inbounds %%%s, %%%s* %s, i32 0, i32 %d\n",
				指针, 名, 名, 槽, 序))
			c.写(fmt.Sprintf("  store %s %s, %s* %s\n", 字段类型, c.转(值, 字段类型), 字段类型, 指针))
		}
		return 槽, nil
	}

	// 取大 这类通用函数：类型参数已擦成 i64
	if f, ok := c.模.通用[名]; ok {
		// 真单态化（§1.13.3）：按实参类型登记实例，调用落到实例名
		实例名, 实例环境, err := c.单态实例(名, f, 实参)
		if err != nil {
			return "", err
		}
		var 已发 []string
		for i, 参 := range 实参 {
			v, err := c.发表达式(参)
			if err != nil {
				return "", err
			}
			声明 := "i64"
			if i < len(f.参数) {
				声明 = c.模.llr(f.参数[i].类型, 实例环境)
			}
			已发 = append(已发, fmt.Sprintf("%s %s", 声明, c.转(v, 声明)))
		}
		结果 := c.模.llr(f.结果, 实例环境)
		if 结果 == "void" || !要值 {
			c.写(fmt.Sprintf("  call void @%s(%s)\n", 实例名, strings.Join(已发, ", ")))
			return "0", nil
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call %s @%s(%s)\n", 值, 结果, 实例名, strings.Join(已发, ", ")))
		c.寄存器[值] = 结果
		return 值, nil
	}

	if f, ok := c.模.函数[名]; ok {
		var 已发 []string
		for i, 参 := range 实参 {
			v, err := c.发表达式(参)
			if err != nil {
				return "", err
			}
			声明 := "i64"
			形参类型 := ""
			if i < len(f.参数) {
				声明 = c.llr(f.参数[i].类型)
				形参类型 = f.参数[i].类型
			}
			// §1.10.1 记录是值类型：传参先浅拷贝，被调方改字段不影响调用方
			if 字节数, ok := c.模.记录字节(形参类型); ok {
				v = c.克隆记录(v, 字节数)
			}
			已发 = append(已发, fmt.Sprintf("%s %s", 声明, c.转(v, 声明)))
		}
		结果 := c.llr(f.结果)
		if 结果 == "void" || !要值 {
			c.写(fmt.Sprintf("  call void @%s(%s)\n", 名, strings.Join(已发, ", ")))
			return "0", nil
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call %s @%s(%s)\n", 值, 结果, 名, strings.Join(已发, ", ")))
		返回 := 值
		// §1.10.1：函数返回记录必须给出副本，不能把被调方的对象指针直接递出去
		if 字节数, ok := c.模.记录字节(f.结果); ok {
			返回 = c.克隆记录(值, 字节数)
		}
		c.寄存器[返回] = 结果
		// 被调方可能抛出：置了标志就立刻短路（跳到本层尝试段的出错段，
		// 或者直接返回零值继续向上抛）。没有这一步的话，抛出之后的语句
		// 会照常执行，异常就变成了「悄悄改坏状态」（§1.13）
		if err := c.异常检查(); err != nil {
			return "", err
		}
		return 返回, nil
	}

	// 内置函数名回退（名字层给的是拼音，这里两种都认）
	switch 名 {
	case "jie_qu":
		if len(实参) >= 3 {
			a, _ := c.发表达式(实参[0])
			起, _ := c.发表达式(实参[1])
			止, _ := c.发表达式(实参[2])
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_slice(i8* %s, i64 %s, i64 %s)\n", 值, a, 起, 止))
			return 值, nil
		}
	}
	// §1.4.1 的内置操作若在本后端没实现，必须编译期报错：
	// 静默返回 0 会让标准库在无提示的情况下算错（R-SER-94）。
	if lex.IsBuiltin(名) {
		return "", fmt.Errorf("内置操作「%s」在本版 llvm-ir 后端未实现（§1.4.1）", 名)
	}
	return "0", nil
}

// 记录字节 给出记录类型的字节数（全部字段按 8 字节槽），非记录返回 false。
func (m *模块) 记录字节(类型 string) (int, bool) {
	表, ok := m.记录[类型]
	if !ok {
		return 0, false
	}
	n := len(表) * 8
	if n == 0 {
		n = 8
	}
	return n, true
}

// 克隆记录 生成一次 serica_record_clone，返回指向副本的寄存器。
func (c *上下文) 克隆记录(源 string, 字节数 int) string {
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = call i8* @serica_record_clone(i8* %s, i64 %d)\n", 值, 源, 字节数))
	return 值
}

// 有例段断言 判断是否有任何例段带 `(expect …)`（决定要不要生成断言函数）。
func (m *模块) 有例段断言() bool {
	for _, 例 := range m.例子 {
		for _, 句 := range 例 {
			if 句.Atom == "" && len(句.List) >= 3 && 句.List[0].Atom == "expect" {
				return true
			}
		}
	}
	return false
}

// 发主函数 按例段生成可执行入口：逐例调用规则并打印结果。
func (m *模块) 发主函数() error {
	规则, ok := m.函数["rule"]
	if !ok {
		return fmt.Errorf("模块里没有规则函数 rule")
	}
	// 返回型 显式给 i32：c.函 指向 rule（要它的参数表），但此刻发的是 @main。
	// 拿 c.llr(c.函.结果) 会得到 i64，异常/断言分支生成 `ret i64 0` 过不了 clang（R-SER-349）。
	c := &上下文{模: m, 函: 规则, 变量: map[string]*变量{}, 寄存器: map[string]string{}, 当前: "entry", 返回型: "i32"}
	// §1.6.6 的例段断言：失败时往 fd 2 写一行并以 1 退出。
	// 这个 define 必须排在 @main 之前，errno 分支里直接 call 它。
	if m.有例段断言() {
		断言消息 := "运行时错误：例段断言失败：期望不符（§1.6.6）\n"
		m.b.WriteString(fmt.Sprintf("@.assert_msg = private unnamed_addr constant [%d x i8] c\"%s\\00\"\n",
			len([]byte(断言消息))+1, utf8转义(断言消息)))
		m.b.WriteString("define void @serica_err_assert() {\n")
		m.b.WriteString("entry:\n")
		m.b.WriteString(fmt.Sprintf("  %s = call i64 @write(i32 2, i8* getelementptr inbounds ([%d x i8], [%d x i8]* @.assert_msg, i64 0, i64 0), i64 %d)\n",
			"%ap", len([]byte(断言消息))+1, len([]byte(断言消息))+1, len([]byte(断言消息))))
		m.b.WriteString("  call void @exit(i32 1)\n")
		m.b.WriteString("  unreachable\n")
		m.b.WriteString("}\n")
	}
	m.b.WriteString("define i32 @main(i32 %argc, i8** %argv) {\n")
	m.b.WriteString("entry:\n")
	m.b.WriteString("  call void @serica_init_args(i32 %argc, i8** %argv)\n")
	// 全局列表在入口分配：@g_x 声明成 i8* null，不分配的话追加/下标全是空操作
	for _, 名 := range m.全局序() {
		g := m.全局[名]
		if m.槽类型(g.类型) != "i8*" || !strings.Contains(g.类型, "list") {
			continue
		}
		句 := fmt.Sprintf("%%g%d", m.n)
		m.n++
		switch 列表槽型(g.类型) {
		case "Float64":
			m.b.WriteString(fmt.Sprintf("  %s = call i8* @serica_flist_new(i64 0)\n", 句))
		case "Text":
			m.b.WriteString(fmt.Sprintf("  %s = call i8* @serica_tlist_new(i64 0)\n", 句))
		case "Bool":
			m.b.WriteString(fmt.Sprintf("  %s = call i8* @serica_blist_new(i64 0)\n", 句))
		case "Record":
			m.b.WriteString(fmt.Sprintf("  %s = call i8* @serica_rlist_new(i64 0)\n", 句))
		default:
			m.b.WriteString(fmt.Sprintf("  %s = call i8* @serica_list_new(i64 0)\n", 句))
		}
		m.b.WriteString(fmt.Sprintf("  store i8* %s, i8** @g_%s\n", 句, 名))
	}
	// 通道（§1.11.5）：按声明容量建队列
	for _, ch := range m.通道 {
		句 := fmt.Sprintf("%%cc%d", m.n)
		m.n++
		m.b.WriteString(fmt.Sprintf("  %s = call i8* @serica_chan_new(i64 %s)\n", 句, ch.容量))
		m.b.WriteString(fmt.Sprintf("  store i8* %s, i8** @g_ch_%s\n", 句, ch.名))
	}
	结果 := m.ll(规则.结果)
	例子集 := m.例子
	if len(例子集) == 0 {
		// 没有例段的程序是「主程序」：按零参数调用一次并打印结果
		例子集 = [][]*sir.Node{nil}
	}
	for _, 例 := range 例子集 {
		值 := map[string]*sir.Node{}
		期望 := map[string]*sir.Node{}
		var 期望序 []string
		参名 := map[string]bool{}
		for _, p := range 规则.参数 {
			参名[p.名] = true
		}
		for _, 句 := range 例 {
			// §1.6.6：`(expect 名 值)` 是期望值，规则段跑完要比对
			if 句.Atom == "" && len(句.List) >= 3 && 句.List[0].Atom == "expect" {
				期望[句.List[1].Atom] = 句.List[2]
				期望序 = append(期望序, 句.List[1].Atom)
				continue
			}
			if 句.Atom == "" && len(句.List) >= 4 && 句.List[0].Atom == "let" {
				名 := 句.List[1].Atom
				if !参名[名] {
					// 篇级全局：例里的赋值是输入，直接 store 进 @g_名
					if g, ok := m.全局[名]; ok {
						式, err := c.发表达式(句.List[3])
						if err != nil {
							return err
						}
						槽 := m.槽类型(g.类型)
						m.b.WriteString(c.出.String())
						c.出.Reset()
						m.b.WriteString(fmt.Sprintf("  store %s %s, %s* @g_%s\n", 槽, c.转(式, 槽), 槽, 名))
						continue
					}
				}
				值[名] = 句.List[3]
			}
		}
		var 参 []string
		for _, p := range 规则.参数 {
			var v string
			var err error
			if 式, ok := 值[p.名]; ok {
				v, err = c.发表达式(式)
				if err != nil {
					return err
				}
			} else {
				v = c.零值(p.类型)
			}
			m.b.WriteString(c.出.String())
			c.出.Reset()
			参 = append(参, fmt.Sprintf("%s %s", m.ll(p.类型), c.转(v, m.ll(p.类型))))
		}
		调用 := ""
		if 结果 == "void" {
			m.b.WriteString(fmt.Sprintf("  call void @rule(%s)\n", strings.Join(参, ", ")))
		} else {
			调用 = fmt.Sprintf("%%m%d", m.n)
			m.n++
			m.b.WriteString(fmt.Sprintf("  %s = call %s @rule(%s)\n", 调用, 结果, strings.Join(参, ", ")))
		}
		// §1.6.6 判定期序第 3、4 步：比对输出名（排在打印之后，四目标 stdout 才一致）。
		发断言 := func() error {
			// `br` 会终止当前基本块，所以失败分支单独一块，成功后跳回 aoN 继续。
			for _, 名 := range 期望序 {
				式子 := 期望[名]
				期, err := c.发表达式(式子)
				if err != nil {
					return err
				}
				m.b.WriteString(c.出.String())
				c.出.Reset()
				var 实, 槽 string
				var 参数类型 string
				for _, p := range 规则.参数 {
					if p.名 == 名 {
						参数类型 = p.类型
					}
				}
				switch {
				case m.全局[名].名 != "":
					g := m.全局[名]
					槽 = m.槽类型(g.类型)
					实 = c.新名()
					m.b.WriteString(fmt.Sprintf("  %s = load %s, %s* @g_%s\n", 实, 槽, 槽, 名))
				case 参数类型 != "":
					槽 = m.ll(参数类型)
					实 = "%" + 名
				case 结果 != "void":
					槽 = 结果
					实 = 调用
				default:
					continue
				}
				期 = c.转(期, 槽)
				var 通过寄存器 string
				if 槽 == "i8*" {
					// 文本要按内容比：eq 返回 i64，再取一次真假
					比 := c.新名()
					m.b.WriteString(fmt.Sprintf("  %s = call i64 @serica_text_eq(i8* %s, i8* %s)\n", 比, 实, 期))
					通过寄存器 = c.新名()
					m.b.WriteString(fmt.Sprintf("  %s = icmp eq i64 %s, 0\n", 通过寄存器, 比))
				} else if 槽 == "double" || 槽 == "float" {
					// 浮点不能 icmp；une 让 NaN 也算不符
					通过寄存器 = c.新名()
					m.b.WriteString(fmt.Sprintf("  %s = fcmp une %s %s, %s\n", 通过寄存器, 槽, 实, 期))
				} else {
					通过寄存器 = c.新名()
					m.b.WriteString(fmt.Sprintf("  %s = icmp ne %s %s, %s\n", 通过寄存器, 槽, 实, 期))
				}
				失败 := fmt.Sprintf("af%d", m.n)
				继续 := fmt.Sprintf("ao%d", m.n)
				m.n++
				m.b.WriteString(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", 通过寄存器, 失败, 继续))
				m.b.WriteString(失败 + ":\n")
				m.b.WriteString("  call void @serica_err_assert()\n")
				m.b.WriteString("  unreachable\n")
				m.b.WriteString(继续 + ":\n")
			}
			return nil
		}
		m.b.WriteString("  call void @serica_err_fatal()\n")
		m.发输出(结果, 调用, c)
		if err := 发断言(); err != nil {
			return err
		}
	}
	if LeakCheckOn() {
		m.b.WriteString("  call void @serica_leak_report()\n")
	}
	m.b.WriteString("  ret i32 0\n}\n")
	return nil
}

// 发输出 把一次规则调用结果写到 stdout（整数一行、文本一行、真假写「真/假」）。
func (m *模块) 发输出(结果, 值 string, c *上下文) {
	switch 结果 {
	case "void":
		return
	case "i64":
		格式 := m.新串("%lld\n")
		指针 := fmt.Sprintf("%%p%d", m.n)
		m.n++
		m.b.WriteString(fmt.Sprintf("  %s = getelementptr inbounds [6 x i8], [6 x i8]* %s, i64 0, i64 0\n", 指针, 格式))
		m.b.WriteString(fmt.Sprintf("  call i32 (i8*, ...) @printf(i8* %s, i64 %s)\n", 指针, 值))
	case "double":
		格式 := m.新串("%g\n")
		指针 := fmt.Sprintf("%%p%d", m.n)
		m.n++
		m.b.WriteString(fmt.Sprintf("  %s = getelementptr inbounds [3 x i8], [3 x i8]* %s, i64 0, i64 0\n", 指针, 格式))
		m.b.WriteString(fmt.Sprintf("  call i32 (i8*, ...) @printf(i8* %s, double %s)\n", 指针, 值))
	case "i8*":
		m.b.WriteString(fmt.Sprintf("  call void @serica_text_print(i8* %s)\n", 值))
		m.b.WriteString("  call i32 @putchar(i32 10)\n")
	case "i1":
		真块 := fmt.Sprintf("p%d", m.n)
		m.n++
		假块 := fmt.Sprintf("p%d", m.n)
		m.n++
		汇 := fmt.Sprintf("p%d", m.n)
		m.n++
		m.b.WriteString(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", 值, 真块, 假块))
		m.b.WriteString(真块 + ":\n")
		真文 := m.新串("真")
		m.b.WriteString(fmt.Sprintf("  call i32 @serica_print_lit(i8* %s)\n", 真文))
		m.b.WriteString(fmt.Sprintf("  br label %%%s\n", 汇))
		m.b.WriteString(假块 + ":\n")
		假文 := m.新串("假")
		m.b.WriteString(fmt.Sprintf("  call i32 @serica_print_lit(i8* %s)\n", 假文))
		m.b.WriteString(fmt.Sprintf("  br label %%%s\n", 汇))
		m.b.WriteString(汇 + ":\n")
	}
}

// 软转 按 Serica 类型把已求值的寄存器转到目标 LLVM 类型。
// 不能用 c.转：它的源类型取 c.寄存器[v]，而文本字面量这类寄存器没登记，会被当成 i64。
func (c *上下文) 软转(v, 源类, 目标 string) string {
	switch 目标 {
	case "i64":
		switch 源类 {
		case "Text":
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i64 @serica_text_to_i64(i8* %s)\n", 值, v))
			c.寄存器[值] = "i64"
			return 值
		case "Float64":
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = fptosi double %s to i64\n", 值, v))
			c.寄存器[值] = "i64"
			return 值
		case "Bool":
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = zext i1 %s to i64\n", 值, v))
			c.寄存器[值] = "i64"
			return 值
		}
	case "double":
		switch 源类 {
		case "Text":
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call double @serica_text_to_f64(i8* %s)\n", 值, v))
			c.寄存器[值] = "double"
			return 值
		case "Int64":
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = sitofp i64 %s to double\n", 值, v))
			c.寄存器[值] = "double"
			return 值
		}
	}
	return v
}

// 发转换 处理 (cast 值 目标类型)：目前支持整数/小数/真假与文本互转。
func (c *上下文) 发转换(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	v, err := c.发表达式(n.List[1])
	if err != nil {
		return "", err
	}
	目 := c.llr(n.List[2].Atom)
	源 := c.寄存器[v]
	if 源 == "" {
		// 字面量不走寄存器：按字形判断，别把 3.9 当成 i64
		源 = "i64"
		if !是整数(v) {
			if _, err := strconv.ParseFloat(v, 64); err == nil {
				源 = "double"
			}
		}
	}
	if 目 == 源 {
		return v, nil
	}
	值 := fmt.Sprintf("%%c%d", c.模.n)
	c.模.n++
	switch 目 {
	case "i8*":
		switch 源 {
		case "i64":
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_i64(i64 %s)\n", 值, v))
		case "double":
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_f64(double %s)\n", 值, v))
		case "i1":
			扩 := c.转(v, "i64")
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_i64(i64 %s)\n", 值, 扩))
		default:
			return "null", nil
		}
	case "i64":
		switch 源 {
		case "i8*":
			c.写(fmt.Sprintf("  %s = call i64 @serica_text_to_i64(i8* %s)\n", 值, v))
		case "double":
			c.写(fmt.Sprintf("  %s = fptosi double %s to i64\n", 值, v))
		case "i1":
			c.写(fmt.Sprintf("  %s = zext i1 %s to i64\n", 值, v))
		}
	case "double":
		switch 源 {
		case "i64":
			c.写(fmt.Sprintf("  %s = sitofp i64 %s to double\n", 值, v))
		case "i8*":
			c.写(fmt.Sprintf("  %s = call double @serica_text_to_f64(i8* %s)\n", 值, v))
		}
	case "i1":
		if 源 == "i64" {
			小 := c.trunc(v)
			c.寄存器[小] = "i1"
			return 小, nil
		}
	}
	c.寄存器[值] = 目
	return 值, nil
}

// 扫任务 给每个 `并行` 节点分配一个 pthread 入口函数名（§1.6.5）。
// 必须先扫：LLVM IR 里调用点之前必须有 declare，而函数体是流式生成的。
// utf8转义 把中文串转成 LLVM 的 c"\XX\XX" 字节转义形式（R-SER-192）。
// .ll 里的字符串常量必须是字节序列，直接写中文 clang 不认。
func utf8转义(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		fmt.Fprintf(&b, "\\%02X", c)
	}
	return b.String()
}

// 发整数检查runtime 注入整数溢出的检查函数（手册 §1.7：超出「整数」范围 → 抛「整数溢出」）。
// 语句点只发 call，不自旋也不分块，避免打断当前基本块（R-SER-192）。
func (m *模块) 发整数检查runtime() {
	消息 := "运行时错误：整数溢出\n"
	m.b.WriteString(fmt.Sprintf("@.ovf_msg = private unnamed_addr constant [%d x i8] c\"%s\\00\"\n",
		len([]byte(消息))+1, utf8转义(消息)))
	// 错误走 fd 2：`@stderr` 的 LLVM 类型是平台相关的（macOS 是 struct __sFILE*），
	// 直接 write(2, ...) 跨平台且不依赖 libc 的 FILE 布局（R-SER-193）
	m.b.WriteString("declare i64 @write(i32, i8*, i64)\n")
	// raise 用的纯文本（serica_raise 保存的是抛出值本身，不带「运行时错误：」前缀）
	m.b.WriteString(fmt.Sprintf("@.div_text = private unnamed_addr constant [%d x i8] c\"%s\\00\"\n",
		len([]byte("整数除零"))+1, utf8转义("整数除零")))
	m.b.WriteString(fmt.Sprintf("@.ovf_text = private unnamed_addr constant [%d x i8] c\"%s\\00\"\n",
		len([]byte("整数溢出"))+1, utf8转义("整数溢出")))
	除零消息 := "运行时错误：整数除零\n"
	m.b.WriteString(fmt.Sprintf("@.div_msg = private unnamed_addr constant [%d x i8] c\"%s\\00\"\n",
		len([]byte(除零消息))+1, utf8转义(除零消息)))
	联合消息 := "运行时错误：联合成员不匹配\n"
	m.b.WriteString(fmt.Sprintf("@.union_msg = private unnamed_addr constant [%d x i8] c\"%s\\00\"\n",
		len([]byte(联合消息))+1, utf8转义(联合消息)))
	m.b.WriteString("declare void @serica_err_fatal()\n")

	// 交给 serica_raise 的必须是**裸消息**：它的内容会进 serica_err_buf，
	// 也就是 `错误` 内置变量的值。「运行时错误：」前缀由 serica_err_fatal 在
	// 输出时补，不该进 buf（R-SER-238）。
	联合裸消息 := "联合成员不匹配"
	m.b.WriteString(fmt.Sprintf("@.union_msg_bare = private unnamed_addr constant [%d x i8] c\"%s\\00\"\n",
		len([]byte(联合裸消息))+1, utf8转义(联合裸消息)))
	m.b.WriteString("declare void @exit(i32)\n")
	m.b.WriteString("declare {i64, i1} @llvm.sadd.with.overflow.i64(i64, i64)\n")
	m.b.WriteString("declare {i64, i1} @llvm.ssub.with.overflow.i64(i64, i64)\n")
	m.b.WriteString("declare {i64, i1} @llvm.smul.with.overflow.i64(i64, i64)\n")
	m.b.WriteString(`
define void @serica_err_ovf() {
entry:
  %p = call i64 @write(i32 2, i8* getelementptr inbounds ([` + fmt.Sprint(len([]byte(消息))+1) + ` x i8], [` + fmt.Sprint(len([]byte(消息))+1) + ` x i8]* @.ovf_msg, i64 0, i64 0), i64 ` + fmt.Sprint(len([]byte(消息))) + `)
  call void @exit(i32 1)
  unreachable
}

define i64 @serica_iadd(i64 %a, i64 %b) {
entry:
  %p = call {i64, i1} @llvm.sadd.with.overflow.i64(i64 %a, i64 %b)
  %v = extractvalue {i64, i1} %p, 0
  %o = extractvalue {i64, i1} %p, 1
  br i1 %o, label %bad, label %ok
bad:
  call void @serica_err_ovf()
  ret i64 %v
ok:
  ret i64 %v
}

define i64 @serica_isub(i64 %a, i64 %b) {
entry:
  %p = call {i64, i1} @llvm.ssub.with.overflow.i64(i64 %a, i64 %b)
  %v = extractvalue {i64, i1} %p, 0
  %o = extractvalue {i64, i1} %p, 1
  br i1 %o, label %bad, label %ok
bad:
  call void @serica_err_ovf()
  ret i64 %v
ok:
  ret i64 %v
}

define i64 @serica_idiv(i64 %a, i64 %b) {
entry:
  %z = icmp eq i64 %b, 0
  br i1 %z, label %dz, label %chk
dz:
  %dt = call i8* @serica_text_from(i8* getelementptr inbounds ([` + fmt.Sprint(len([]byte(除零消息))+1) + ` x i8], [` + fmt.Sprint(len([]byte(除零消息))+1) + ` x i8]* @.div_text, i64 0, i64 0))
  call void @serica_raise(i8* %dt)
  ret i64 0
chk:
  %m = icmp eq i64 %a, -9223372036854775808
  %n = icmp eq i64 %b, -1
  %o = and i1 %m, %n
  br i1 %o, label %bad, label %ok
bad:
  %ot = call i8* @serica_text_from(i8* getelementptr inbounds ([5 x i8], [5 x i8]* @.ovf_text, i64 0, i64 0))
  call void @serica_raise(i8* %ot)
  ret i64 0
ok:
  %v = sdiv i64 %a, %b
  ret i64 %v
}

define i64 @serica_imod(i64 %a, i64 %b) {
entry:
  %z = icmp eq i64 %b, 0
  br i1 %z, label %dz, label %chk
dz:
  %p0 = call i64 @write(i32 2, i8* getelementptr inbounds ([` + fmt.Sprint(len([]byte(除零消息))+1) + ` x i8], [` + fmt.Sprint(len([]byte(除零消息))+1) + ` x i8]* @.div_msg, i64 0, i64 0), i64 ` + fmt.Sprint(len([]byte(除零消息))) + `)
  call void @exit(i32 1)
  unreachable
chk:
  %m = icmp eq i64 %a, -9223372036854775808
  %n = icmp eq i64 %b, -1
  %o = and i1 %m, %n
  br i1 %o, label %zero, label %ok
zero:
  ret i64 0
ok:
  %v = srem i64 %a, %b
  ret i64 %v
}

define i64 @serica_imul(i64 %a, i64 %b) {
entry:
  %p = call {i64, i1} @llvm.smul.with.overflow.i64(i64 %a, i64 %b)
  %v = extractvalue {i64, i1} %p, 0
  %o = extractvalue {i64, i1} %p, 1
  br i1 %o, label %bad, label %ok
bad:
  call void @serica_err_ovf()
  ret i64 %v
ok:
  ret i64 %v
}

define %SOpt @rt_opt_make(i64 %tag, i64 %val) {
entry:
  %r0 = insertvalue %SOpt { i64 0, i64 0, double 0.0, i8* null }, i64 %tag, 0
  %r1 = insertvalue %SOpt %r0, i64 %val, 1
  ret %SOpt %r1
}

define %SOpt @rt_opt_make_f(i64 %tag, double %val) {
entry:
  %r0 = insertvalue %SOpt { i64 0, i64 0, double 0.0, i8* null }, i64 %tag, 0
  %r1 = insertvalue %SOpt %r0, double %val, 2
  ret %SOpt %r1
}

define %SOpt @rt_opt_make_s(i64 %tag, i8* %val) {
entry:
  %r0 = insertvalue %SOpt { i64 0, i64 0, double 0.0, i8* null }, i64 %tag, 0
  %r1 = insertvalue %SOpt %r0, i8* %val, 3
  ret %SOpt %r1
}

define i8* @rt_opt_val_s(%SOpt %s) {
entry:
  %v = extractvalue %SOpt %s, 3
  ret i8* %v
}

define i8* @rt_opt_checked_val_s(%SOpt %s, i64 %expect) {
entry:
  %tg = extractvalue %SOpt %s, 0
  %ok = icmp eq i64 %tg, %expect
  br i1 %ok, label %hit, label %miss
miss:
  %u = call i8* @serica_text_from(i8* getelementptr inbounds ([` + fmt.Sprint(len([]byte("联合成员不匹配"))+1) + ` x i8], [` + fmt.Sprint(len([]byte("联合成员不匹配"))+1) + ` x i8]* @.union_msg_bare, i64 0, i64 0))
  call void @serica_raise(i8* %u)
  ret i8* null
hit:
  %v = extractvalue %SOpt %s, 3
  ret i8* %v
}

define double @rt_opt_val_f(%SOpt %s) {
entry:
  %v = extractvalue %SOpt %s, 2
  ret double %v
}

define double @rt_opt_checked_val_f(%SOpt %s, i64 %expect) {
entry:
  %tg = extractvalue %SOpt %s, 0
  %ok = icmp eq i64 %tg, %expect
  br i1 %ok, label %good_f, label %bad_f
bad_f:
  %uf = call i8* @serica_text_from(i8* getelementptr inbounds ([` + fmt.Sprint(len([]byte("联合成员不匹配"))+1) + ` x i8], [` + fmt.Sprint(len([]byte("联合成员不匹配"))+1) + ` x i8]* @.union_msg_bare, i64 0, i64 0))
  call void @serica_raise(i8* %uf)
  ret double 0.0
good_f:
  %v_f = extractvalue %SOpt %s, 2
  ret double %v_f
}

define i64 @rt_opt_tag(%SOpt %s) {
entry:
  %t = extractvalue %SOpt %s, 0
  ret i64 %t
}

define i64 @rt_opt_val(%SOpt %s) {
entry:
  %v = extractvalue %SOpt %s, 1
  ret i64 %v
}

define i64 @rt_opt_checked_val(%SOpt %s, i64 %expect) {
entry:
  %tg = extractvalue %SOpt %s, 0
  %ok = icmp eq i64 %tg, %expect
  br i1 %ok, label %good, label %bad
bad:
  %u = call i8* @serica_text_from(i8* getelementptr inbounds ([` + fmt.Sprint(len([]byte("联合成员不匹配"))+1) + ` x i8], [` + fmt.Sprint(len([]byte("联合成员不匹配"))+1) + ` x i8]* @.union_msg_bare, i64 0, i64 0))
  call void @serica_raise(i8* %u)
  ret i64 0
good:
  %v = extractvalue %SOpt %s, 1
  ret i64 %v
}
`)
}

// 扫锁 收集所有 加锁/解锁 用到的锁名，按名字排序后编号 @g_mu_N。
// 全局槽要先于任何函数体声明，所以必须是一个独立 pass（与 扫任务 同理）。
func (m *模块) 扫锁() {
	集 := map[string]bool{}
	var 走 func(n *sir.Node)
	走 = func(n *sir.Node) {
		if n == nil || len(n.List) == 0 {
			return
		}
		switch n.List[0].Atom {
		case "lock", "unlock":
			if len(n.List) >= 2 {
				集[n.List[1].Atom] = true
			}
		}
		for _, 子 := range n.List {
			走(子)
		}
	}
	for _, f := range m.函数 {
		走(f.体)
	}
	m.锁序 = m.锁序[:0]
	for 名 := range 集 {
		m.锁序 = append(m.锁序, 名)
	}
	sort.Strings(m.锁序)
	for i, 名 := range m.锁序 {
		m.锁名[名] = fmt.Sprintf("@g_mu_%d", i)
	}
}

func (m *模块) 扫任务() {
	计数 := map[string]int{}
	var 走 func(n *sir.Node, 前缀 string)
	走 = func(n *sir.Node, 前缀 string) {
		if n == nil || len(n.List) == 0 {
			return
		}
		if n.List[0].Atom == "parallel" {
			计数[前缀]++
			var 组 []string
			if b := 找子句(n, "body"); b != nil {
				for i := range b.List[1:] {
					组 = append(组, fmt.Sprintf("par_%s_%d_%d", 前缀, 计数[前缀], i+1))
				}
			}
			m.任务名[n] = 组
		}
		for _, 子 := range n.List {
			走(子, 前缀)
		}
	}
	for 名, f := range m.函数 {
		走(f.体, 名)
	}
}

// 任务序 按名字排序返回，保证 declare 顺序稳定（map 遍历无序会让 IR 每次都不一样）。
func (m *模块) 任务序() []string {
	var 名 []string
	for _, v := range m.任务名 {
		名 = append(名, v...)
	}
	sort.Strings(名)
	return 名
}

// 发并行 `并行：` 段（§1.6.5）：每条任务语句编译成一个 pthread 入口函数，
// 段尾隐式 join。入口函数排在 main 之前（见 模块 的拼接顺序），
// 所以既不用 declare，也不会撞上 clang 的 invalid redefinition（R-SER-186）。
func (c *上下文) 发并行(n *sir.Node) error {
	b := 找子句(n, "body")
	if b == nil {
		return nil
	}
	组 := c.模.任务名[n]
	句 := b.List
	if len(句) > 0 {
		句 = 句[1:]
	}
	if len(组) < len(句) {
		return c.发体(b)
	}
	// 一、任务入口函数：define void* @par_xxx(i8* %arg) { 语句; ret i8* null }
	for i, s := range 句 {
		名 := 组[i]
		if 名 == "" {
			continue
		}
		子 := &上下文{模: c.模, 函: &函数{名: 名}, 变量: map[string]*变量{}, 寄存器: map[string]string{}, 当前: "entry", 任务体: true}
		子.写("define i8* @" + 名 + "(i8* %arg) {\n")
		子.写("entry:\n")
		体 := &sir.Node{Atom: "block", List: []*sir.Node{s}}
		子.扫槽(体)
		for _, 行 := range 子.入口 {
			子.写(行)
		}
		if err := 子.发体(体); err != nil {
			return err
		}
		if !子.已终 {
			子.写("  ret i8* null\n")
		}
		子.写("}\n\n")
		c.模.任务定义[名] = 子.出.String()
	}
	// 二、发车：pthread_create × n
	var 句柄 []string
	for i := range 句 {
		槽 := fmt.Sprintf("%%pt%d", c.模.n)
		c.模.n++
		函 := fmt.Sprintf("%%pf%d", c.模.n)
		c.模.n++
		结 := fmt.Sprintf("%%pc%d", c.模.n)
		c.模.n++
		c.写("  " + 槽 + " = alloca i8*\n")
		c.写("  " + 函 + " = bitcast i8* (i8*)* @" + 组[i] + " to i8*\n")
		c.写("  " + 结 + " = call i32 @pthread_create(i8* " + 槽 + ", i8* null, i8* " + 函 + ", i8* null)\n")
		句柄 = append(句柄, 槽)
	}
	// 三、收束：pthread_join × n（隐式 join，段尾）
	for _, 槽 := range 句柄 {
		载 := fmt.Sprintf("%%pl%d", c.模.n)
		c.模.n++
		结 := fmt.Sprintf("%%pj%d", c.模.n)
		c.模.n++
		c.写("  " + 载 + " = load i8*, i8** " + 槽 + "\n")
		c.写("  " + 结 + " = call i32 @pthread_join(i8* " + 载 + ", i8** null)\n")
	}
	return nil
}

// 单参型 取出 `(头 T)` 里的 T。
// 列表槽型 按元素类型选列表运行时族（R-SER-06、§1.10.4）：
// 整数/正整数/字符 → 整数槽；小数 → 小数槽；文本 → 文本槽；真假 → 布尔槽；
// 其余元素类型名一律视为记录 → 记录槽（槽里放记录指针）。
// 返回空串表示这个类型不是列表。
func 列表槽型(t string) string {
	元, ok := 单参型(t, "list")
	if !ok {
		if strings.TrimSpace(t) == "list" {
			return "Int64"
		}
		return ""
	}
	switch 元 {
	case "Float64", "小数":
		return "Float64"
	case "Text", "文本":
		return "Text"
	case "Bool", "真假":
		return "Bool"
	case "Int64", "Nat64", "整数", "正整数", "Char", "字符":
		return "Int64"
	case "Record":
		return "Record"
	}
	return "Record"
}

func 单参型(t, 头 string) (string, bool) {
	t = strings.TrimSpace(t)
	前 := "(" + 头 + " "
	if strings.HasPrefix(t, 前) && strings.HasSuffix(t, ")") {
		return strings.TrimSuffix(strings.TrimPrefix(t, 前), ")"), true
	}
	return "", false
}
