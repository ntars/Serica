package lower

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"serica/seed/check"
	"serica/seed/lex"
	"serica/seed/parse"
	"serica/seed/sir"
)

// 降级把一篇文章翻成 `.sir` 模块树（手册 T-M3-02）。
type 降级 struct {
	名表 map[string]string
	已用 map[string]bool
	类型 map[string]string
	变量 map[string]string // 局部/参数名 → 类型引用（let 推断用）
	// 签名表：函数/通用 的结果类型与参数类型（推断调用结果用）
	函数结果 map[string]string
	函数参数 map[string][]string
	通用结果 map[string]string
	通用参数 map[string][]string
	通用类型 map[string][]string // 通用的类型参数名
	纯函数    map[string]纯函数 // 体只有一条 `返回` 的函数，例段折叠用
	记录字段 map[string]map[string]string
	// 记录字段序：字段声明顺序。map 无序，而「递归零值」这类按字段生成的
	// 构造必须有序（§1.10.2 零值填充分，R-SER-356）。
	记录字段序 map[string][]string
	联合成员 map[string]map[string]string
	联合序  map[string][]string // 联合名 → 成员声明顺序（tag 编号依据，§1.8.2.2）
	当前分支 map[string]string   // 变量名 → 当前匹配分支激活的成员（分支内读免运行时检查）
	别名表  map[string]string
	输入表  map[string]string // 规则输入名 → 类型
	输出名  map[string]bool   // `输出：` 段的名字：例段里对它们的赋值是期望值（§1.6.6）
	输入序  []string
	全局变  map[string]bool
	// 并行全局：`并行：` 段内就地标注 `名〈类型〉记为…` 的名字。
	// 这些名字必须提升成模块级全局——每个任务会被拆成独立函数
	// （C 的 par_t1_1、LLVM 的 @par_xxx），函数内声明的局部名外面读不到
	// （C 报 use of undeclared identifier，LLVM 输出未初始化垃圾值）（R-SER-346）。
	并行全局 []并行全局项
}

// Lower 是入口：Article → module 节点。

// 补数组长度 手册 §1.8.2.1 允许设定段写不带长度的 `数组〈T〉`（长度由赋值决定）。
// 但各后端的变量声明与函数返回类型必须知道长度，所以在这里从规则体的赋值回填：
//
//	`格记为数组〈整数〉〈3〉` 或 `格记为数组〈整数〉【a、b、c】` → `数组〈整数〉〈3〉`
//
// 找不到赋值就原样返回，让后续层按既有规则报错。
func 补数组长度(art *parse.Article, 已知 map[string]string) {
	for _, sec := range art.Sections {
		体, ok := sec.(*parse.RuleSection)
		if !ok {
			continue
		}
		for _, st := range 体.Body {
			a, ok := st.(*parse.AssignStmt)
			if !ok {
				continue
			}
			型, ok := 已知[a.Target]
			if !ok || !strings.Contains(型, "数组〈") || strings.Contains(型, "〉〈") {
				continue
			}
			switch v := a.Value.(type) {
			case *parse.ArrayLit:
				长 := ""
				if len(v.Items) > 0 {
					长 = fmt.Sprintf("%d", len(v.Items))
				} else if v.Len != nil {
					if n, ok := v.Len.(*parse.NumberLit); ok {
						长 = n.Value
					}
				}
				if 长 != "" {
					// TypeRef 形如 `〈数组〈整数〉〉`（外层尖括号是类型位本身）：
					// 长度要插在「数组〈T」之后、最外层 〉 之前 → `〈数组〈整数〉〈3〉〉`
					已知[a.Target] = strings.TrimSuffix(型, "〉") + "〈" + 长 + "〉〉"
				}
			}
		}
	}
}

func Lower(art *parse.Article) *sir.Node {
	d := &降级{名表: map[string]string{}, 已用: map[string]bool{}, 类型: map[string]string{}, 变量: map[string]string{},
		函数结果: map[string]string{}, 函数参数: map[string][]string{},
		通用结果: map[string]string{}, 通用参数: map[string][]string{}, 通用类型: map[string][]string{},
		记录字段: map[string]map[string]string{}, 记录字段序: map[string][]string{}, 联合成员: map[string]map[string]string{},
		联合序: map[string][]string{}, 当前分支: map[string]string{},
		别名表: map[string]string{}, 输入表: map[string]string{}, 输出名: map[string]bool{}}
	d.全局变 = map[string]bool{}
	d.收集签名(art)
	// `输出：` 段的名字集合：例段据此区分期望值与输入（§1.6.6）
	for _, sec := range art.Sections {
		if o, ok := sec.(*parse.OutputSection); ok {
			for _, e := range o.Values {
				if id, ok := e.(*parse.IdentRef); ok {
					d.输出名[id.Name] = true
				}
			}
		}
	}
	// 设定段声明的名字是全局变量：函数体里的首次赋值必须降成 set（写全局），
	// 不能降成 let（新建局部）——否则被提升成独立函数的分支读不到。
	设定型 := map[string]string{}
	for _, sec := range art.Sections {
		if ss, ok := sec.(*parse.SetSection); ok {
			for _, e := range ss.Entries {
				if e.TypeRef != "" {
					设定型[e.Name] = e.TypeRef
				}
			}
		}
	}
	补数组长度(art, 设定型)
	// `并行：` 段内就地标注的名字也要提升成全局（理由见 并行全局 字段注释）
	收集并行全局(art.Sections, &d.并行全局)
	d.纯函数 = 收集纯函数(art)
	for _, sec := range art.Sections {
		if ss, ok := sec.(*parse.SetSection); ok {
			for _, e := range ss.Entries {
				d.全局变[e.Name] = true
				型 := e.TypeRef
				if 型 == "" {
					型 = "整数"
				} else if 补, ok := 设定型[e.Name]; ok {
					型 = 补
				}
				d.变量[e.Name] = 型
			}
		}
	}
	// 必须在任何 `d.规则`/`d.函数` 之前登记：语句降级靠 d.全局变 区分
	// 「写全局」和「建局部」，晚一步就降成 let，任务函数写的是自己的副本。
	for _, 项 := range d.并行全局 {
		d.全局变[项.名] = true
		if _, ok := d.变量[项.名]; !ok {
			d.变量[项.名] = 项.型
		}
	}
	模块 := []*sir.Node{
		sir.A("module"), sir.A("serica-v1"),
		sir.L(sir.A("version"), sir.A("0.1.0")),
		sir.L(sir.A("profile"), sir.A("std")),
		sir.L(sir.A("name"), sir.A(d.名(art.Name))),
	}
	// 并行段就地标注的名字：模块级声明放最前，四个后端的任务函数都能看见。
	// 段序上它们不必落在 `并行：` 附近——global 是模块级声明，位置不影响语义。
	for _, 项 := range d.并行全局 {
		模块 = append(模块, sir.L(sir.A("global"), sir.A(d.名(项.名)), d.类型名(项.型)))
	}

	// 第一遍：登记类型名，让字段与参数能引用
	for _, s := range art.Sections {
		switch v := s.(type) {
		case *parse.RecordSection:
			if len(v.Entries) > 0 {
				d.类型[v.Entries[0].Name] = d.名(v.Entries[0].Name)
			}
		case *parse.EnumSection:
			if len(v.Entries) > 0 {
				d.类型[v.Entries[0].Name] = d.名(v.Entries[0].Name)
			}
		case *parse.UnionSection:
			if len(v.Entries) > 0 {
				d.类型[v.Entries[0].Name] = d.名(v.Entries[0].Name)
			}
		case *parse.TypeSection:
			// 类型别名（§1.5 `类型：年龄记为整数。`）解析成基类型，
			// 不能让别名再指向自己的编码名 —— 否则 sir 里出现四后端都不认的 alias 子句（R-SER-134）
			for _, e := range v.Entries {
				if e.BaseType != "" {
					d.类型[e.Name] = 类型原子(d.类型名(e.BaseType))
				}
			}
		}
	}

	for _, s := range art.Sections {
		switch v := s.(type) {
		case *parse.RecordSection:
			模块 = append(模块, d.记录(v)...)
		case *parse.EnumSection:
			模块 = append(模块, d.枚举(v)...)
		case *parse.UnionSection:
			模块 = append(模块, d.联合(v)...)
		case *parse.TypeSection:
			模块 = append(模块, d.类型别名(v)...)
		case *parse.ConstSection:
			for _, e := range v.Entries {
				模块 = append(模块, sir.L(sir.A("const"), sir.A(d.名(e.Name)),
					d.类型名(d.推断类型(e.Value)), d.表达式(e.Value)))
			}
		case *parse.GenericSection:
			模块 = append(模块, d.通用(v))
		case *parse.FunctionSection:
			模块 = append(模块, d.函数(v))
		case *parse.SetSection:
			模块 = append(模块, d.全局(v)...)
		case *parse.RuleSection:
			模块 = append(模块, d.规则(v, art))
		case *parse.ExampleSection:
			模块 = append(模块, sir.L(sir.A("example"),
				sir.L(append([]*sir.Node{sir.A("body")}, d.例体(v.Body)...)...)))
		case *parse.ThreadSection:
			// 线程与通道在本版是串行执行：段名登记成全局整数占位，
			// 创建/等待/发送/接收不产生实际指令（§1.6.5 明确串行 / R-SER-138）
			if v.Name != "" {
				模块 = append(模块, sir.L(sir.A("global"), sir.A(d.名(v.Name)), sir.A("Int64")))
			}
		case *parse.ChannelSection:
			// 通道是有界队列（§1.11.5）：容量 0 是同步通道，满/空都阻塞。
			// 元素类型由首次发送推断，这里先按 Int64 起底，后端按 chan-decl 生成真队列。
			if v.Name != "" {
				容量 := v.Capacity
				if 容量 == "" {
					容量 = "0"
				}
				// 元素类型留空，交给后端按首次发送推断（§1.11.5）
				if v.TypeRef != "" {
					模块 = append(模块, sir.L(sir.A("chan-decl"), sir.A(d.名(v.Name)), sir.A(容量), sir.A(v.TypeRef)))
				} else {
					模块 = append(模块, sir.L(sir.A("chan-decl"), sir.A(d.名(v.Name)), sir.A(容量)))
				}
			}
		case *parse.OutputSection:
			// `输出：` 段的名字要在 emit 层做例段断言（§1.6.6 的判定期序第 3 步），
			// 所以单独留一个模块级标记；只有变量名才有比对意义
			项 := []*sir.Node{sir.A("output")}
			for _, e := range v.Values {
				if id, ok := e.(*parse.IdentRef); ok {
					项 = append(项, sir.A(d.名(id.Name)))
				}
			}
			if len(项) > 1 {
				模块 = append(模块, sir.L(项...))
			}
		case *parse.SystemSection:
			// 系统段与规则段共享篇级作用域：段里对篇级变量的赋值是 `set`，
			// 不是 `let`——否则后端会在函数里声明一个同名局部，遮蔽掉全局（§1.15）
			篇级 := 作用域{}
			for _, s2 := range art.Sections {
				switch t2 := s2.(type) {
				case *parse.SetSection:
					for _, e := range t2.Entries {
						篇级[e.Name] = true
					}
				case *parse.InputSection:
					for _, p := range t2.Params {
						篇级[p.Name] = true
					}
				}
			}
			模块 = append(模块, sir.L(sir.A("asm"),
				sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Body, 篇级)...)...)))
		}
	}

	return sir.L(模块...)
}

// 名 把中文名翻成稳定的 ASCII 名（同名复用）。
// 联合标记 返回成员在联合里的 tag 编号（从 1 起，避开无值的 0）。
// 成员名可能是中文原名，也可能已经拼音化（d.名 的结果）。
func (d *降级) 联合标记(联合名, 成员名 string) string {
	序, ok := d.联合序[联合名]
	if !ok {
		序 = d.联合序[d.名(联合名)]
	}
	for i, m := range 序 {
		if m == 成员名 || d.名(m) == 成员名 {
			return fmt.Sprintf("%d", i+1)
		}
	}
	return "1"
}

// 联合成员是小数载荷吗（§1.8.2.2）。带标签类型的载荷槽分整数/小数两格，
// 单格 i64 装小数会截断（Go 编译期就报类型错），所以按成员声明类型选槽。
// 剥类型实参 从 `可选〈文本〉` / `成败〈整数、文本〉` 取出第一个类型实参。
func 剥类型实参(t string) (string, bool) {
	// SIR 形态 `(opt Text)` / `(result Int64)`：降级层拿到的多半已经是这个形态
	if strings.HasPrefix(t, "(opt ") || strings.HasPrefix(t, "(result ") {
		内 := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(t, "(opt "), "(result "), ")")
		if j := strings.Index(内, " "); j >= 0 {
			内 = 内[:j]
		}
		return strings.TrimSpace(内), 内 != ""
	}
	// 整体带一层尖括号的形态（`〈可选〈文本〉〉`）：先剥外壳再取实参
	if strings.HasPrefix(t, "〈") && strings.HasSuffix(t, "〉") {
		t = strings.TrimSuffix(strings.TrimPrefix(t, "〈"), "〉")
	}
	i := strings.Index(t, "〈")
	if i < 0 || !strings.HasSuffix(t, "〉") {
		return "", false
	}
	内 := strings.TrimSuffix(t[i+len("〈"):], "〉")
	if j := strings.Index(内, "、"); j >= 0 {
		内 = 内[:j]
	}
	return strings.TrimSpace(内), 内 != ""
}

// 联合成员是文本 载荷是文本吗（§1.8.2 L1225 的「成败〈整数、文本〉」）。
// 带标签类型的载荷槽分整数/小数/文本三格；文本槽是 R-SER-337 补的。
func (d *降级) 联合成员是文本(联合名, 成员名 string) bool {
	成员, ok := d.联合成员[联合名]
	if !ok {
		成员, ok = d.联合成员[d.名(联合名)]
	}
	if !ok {
		return false
	}
	for 名, 型 := range 成员 {
		if 名 == 成员名 || d.名(名) == 成员名 {
			return 基名(型) == "文本"
		}
	}
	return false
}

func (d *降级) 联合成员是小数(联合名, 成员名 string) bool {
	成员, ok := d.联合成员[联合名]
	if !ok {
		成员, ok = d.联合成员[d.名(联合名)]
	}
	if !ok {
		return false
	}
	for 名, 型 := range 成员 {
		if 名 == 成员名 || d.名(名) == 成员名 {
			return 基名(型) == "小数"
		}
	}
	return false
}

func (d *降级) 是联合(名 string) bool {
	_, ok := d.联合成员[名]
	if !ok {
		_, ok = d.联合成员[d.名(名)]
	}
	return ok
}

// 联合名 从类型引用（可能带〈〉）取出联合类型名；不是联合则返回空。
func (d *降级) 联合名(类型引用 string) string {
	t := strings.Trim(strings.TrimSpace(类型引用), "〈〉")
	if d.是联合(t) {
		return t
	}
	return ""
}

func (d *降级) 名(中文 string) string {
	if 中文 == "" {
		return "x"
	}
	// 内置名（§1.4.1）是编译器识别名，必须原样进 .sir：
	// 一旦被拼音化，发射器就认不出它是内置操作，会静默当普通函数（R-SER-94）。
	if lex.IsBuiltin(中文) {
		return 中文
	}
	if v, ok := d.名表[中文]; ok {
		return v
	}
	v := sir.Dedup(中文, d.已用)
	d.名表[中文] = v
	return v
}

func (d *降级) 类型名(引用 string) *sir.Node {
	t := strings.TrimSpace(引用)
	if t == "" {
		return sir.A("Unit")
	}
	if strings.HasPrefix(t, "〈") && strings.HasSuffix(t, "〉") {
		t = strings.TrimSuffix(strings.TrimPrefix(t, "〈"), "〉")
	}
	前缀表 := map[string]string{
		"列表": "list", "数组": "array", "指针": "ptr",
		"可选": "opt", "成败": "result", "弱引用": "weak", "易变": "mut",
	}
	// 定长数组要把长度带进类型串：`数组〈整数〉〈3〉` → (array Int64 3)，
	// 否则三目标没法生成 [3]int64 / [i64; 3]（§1.8.2.1、§1.16 #26）。
	if strings.HasPrefix(t, "数组〈") {
		// 按「数组〈」之后第一个「〉」切出元素类型，再看是否紧跟〈长度〉
		余 := t[len("数组〈"):]
		if i := strings.Index(余, "〉"); i > 0 {
			元 := 余[:i]
			尾 := 余[i+len("〉"):]
			if strings.HasPrefix(尾, "〈") && strings.HasSuffix(尾, "〉") {
				if 长 := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(尾, "〈"), "〉")); 长 != "" {
					return sir.L(sir.A("array"), d.类型名(元), sir.A(长))
				}
			}
			return sir.L(sir.A("array"), d.类型名(元))
		}
	}
	for _, 前缀 := range []string{"列表", "指针", "可选", "成败", "弱引用", "易变"} {
		if strings.HasPrefix(t, 前缀+"〈") {
			内 := strings.TrimSuffix(strings.TrimPrefix(t, 前缀+"〈"), "〉")
			if 前缀 == "成败" {
				// 成败〈T、E〉：本版用 T 表示，错误类型不参与值表示（§1.8.2.2 / R-SER-137）
				if i := strings.Index(内, "、"); i > 0 {
					内 = 内[:i]
				}
			}
			return sir.L(sir.A(前缀表[前缀]), d.类型名(内))
		}
	}
	switch t {
	case "整数":
		return sir.A("Int64")
	case "正整数":
		return sir.A("Nat64")
	case "小数":
		return sir.A("Float64")
	case "真假":
		return sir.A("Bool")
	case "字符":
		return sir.A("Char")
	case "文本":
		return sir.A("Text")
	case "空":
		return sir.A("Unit")
	}
	// 联合类型是值类型、带标签（§1.8.2.2）：复用 opt 的 struct 表示，
	// 让判别/载荷读走同一套 helper（R-SER-198 阶段 D）
	if d.是联合(t) {
		return sir.L(sir.A("opt"), sir.A("Int64"))
	}
	if v, ok := d.类型[t]; ok {
		return sir.A(v)
	}
	return sir.A(d.名(t))
}

func (d *降级) 记录(v *parse.RecordSection) []*sir.Node {
	var 出 []*sir.Node
	for _, e := range v.Entries {
		字段 := []*sir.Node{sir.A("record")}
		for _, f := range e.Fields {
			字段 = append(字段, sir.L(sir.A("field"), sir.A(d.名(f.Name)), d.类型名(f.TypeRef)))
		}
		出 = append(出, sir.L(sir.A("type"), sir.A(d.名(e.Name)), sir.L(字段...)))
	}
	return 出
}

func (d *降级) 枚举(v *parse.EnumSection) []*sir.Node {
	if len(v.Entries) == 0 {
		return nil
	}
	体 := []*sir.Node{sir.A("enum")}
	for _, m := range v.Entries[1:] {
		体 = append(体, sir.A(d.名(m.Name)))
	}
	return []*sir.Node{sir.L(sir.A("type"), sir.A(d.名(v.Entries[0].Name)), sir.L(体...))}
}

func (d *降级) 联合(v *parse.UnionSection) []*sir.Node {
	if len(v.Entries) == 0 {
		return nil
	}
	体 := []*sir.Node{sir.A("union")}
	for _, m := range v.Entries[1:] {
		成员 := []*sir.Node{sir.A("member"), sir.A(d.名(m.Name))}
		if m.TypeRef != "" {
			成员 = append(成员, d.类型名(m.TypeRef))
		}
		体 = append(体, sir.L(成员...))
	}
	return []*sir.Node{sir.L(sir.A("type"), sir.A(d.名(v.Entries[0].Name)), sir.L(体...))}
}

// 类型别名 别名已在 类型名() 里解析成基类型，sir 里不再单独特化（R-SER-134）。
func (d *降级) 类型别名(v *parse.TypeSection) []*sir.Node {
	return nil
}

// 类型原子 取类型节点的原子名（别名解析用）。
func 类型原子(n *sir.Node) string {
	if n == nil {
		return "Unit"
	}
	if n.Atom != "" {
		return n.Atom
	}
	return "" // 复合类型（列表/数组等）别名一律当 Unit 处理，由 check 层报缺类型
}

func (d *降级) 参数(ps []parse.FuncParam) *sir.Node {
	n := []*sir.Node{sir.A("params")}
	for _, p := range ps {
		d.变量[p.Name] = p.TypeRef
		n = append(n, sir.L(sir.A(d.名(p.Name)), d.类型名(p.TypeRef)))
	}
	return sir.L(n...)
}

func (d *降级) 函数(v *parse.FunctionSection) *sir.Node {
	已定义 := 作用域{}
	for k := range d.全局变 {
		已定义[k] = true
	}
	for _, p := range v.Params {
		已定义[p.Name] = true
		if p.TypeRef != "" {
			d.变量[p.Name] = p.TypeRef
		}
	}
	return sir.L(
		sir.A("func"), sir.A(d.名(v.Name)),
		d.参数(v.Params),
		sir.L(sir.A("result"), d.类型名(v.ResultType)),
		sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Body, 已定义)...)...),
	)
}

func (d *降级) 通用(v *parse.GenericSection) *sir.Node {
	tp := []*sir.Node{sir.A("type-params")}
	for _, t := range v.TypeParams {
		约束 := v.TypeConstraints[t]
		项 := []*sir.Node{sir.A(d.名(t))}
		sort.Strings(约束)
		for _, c := range 约束 {
			项 = append(项, sir.A(":"+c))
		}
		tp = append(tp, sir.L(项...))
	}
	// 形参必须先落进 已定义，否则 `左记为右` 会被当成首次声明降成 let，
	// Go 后端报 `u5de6 redeclared in this block`（形参已占用该名字）。
	// `函数` 一直是这么做的，`通用` 漏了（R-SER-343）。
	已定义 := 作用域{}
	for k := range d.全局变 {
		已定义[k] = true
	}
	for _, p := range v.Params {
		已定义[p.Name] = true
		if p.TypeRef != "" {
			d.变量[p.Name] = p.TypeRef
		}
	}
	return sir.L(
		sir.A("generic"), sir.A(d.名(v.Name)),
		sir.L(tp...),
		d.参数(v.Params),
		sir.L(sir.A("result"), d.类型名(v.ResultType)),
		sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Body, 已定义)...)...),
	)
}

// 规则 把规则段 + 设定段 + 输入段 + 输出段合成一个函数。
// 只有「输入」是参数；「设定」是规则内部的局部变量（手册 §1.2 设定段）。
func (d *降级) 规则(v *parse.RuleSection, art *parse.Article) *sir.Node {
	var 参数 []parse.FuncParam
	结果 := "空"
	输出名 := ""
	var 设定 []parse.SetEntry
	for _, s := range art.Sections {
		switch t := s.(type) {
		case *parse.SetSection:
			设定 = append(设定, t.Entries...)
		case *parse.InputSection:
			for _, p := range t.Params {
				参数 = append(参数, parse.FuncParam{Name: p.Name, TypeRef: p.TypeRef})
			}
		case *parse.OutputSection:
			if len(t.Values) == 0 {
				continue
			}
			if id, ok := t.Values[0].(*parse.IdentRef); ok {
				输出名 = id.Name
				for _, e := range 设定 {
					if e.Name == id.Name && e.TypeRef != "" {
						结果 = e.TypeRef
						// 定长数组的长度由赋值回填过（补数组长度），优先用回填值，
						// 否则函数返回类型会缺长度、四个后端都编不过（R-SER-125）
						if 补 := d.变量[id.Name]; strings.Contains(补, "〉〈") {
							结果 = 补
						}
					}
				}
				for _, p := range 参数 {
					if p.Name == id.Name && p.TypeRef != "" {
						结果 = p.TypeRef
					}
				}
			} else {
				// 输出段包含索引表达式（如「甲的第1项」），降级为求值后返回
				输出名 = "" // 清空，走下面的找赋值类型分支
			}
		}
	}
	for _, p := range 参数 {
		d.变量[p.Name] = p.TypeRef
	}
	已定义 := 作用域{}
	// 篇级全局也算「已定义」：否则规则段里首次写全局名会降成 let，
	// 建出一个遮住全局的局部变量（C 的 `long long jia = 0;` 就是这样盖掉
	// 刚提升的模块级 `long long jia;`，并行任务写全局、主函数读局部，输出 0）。
	// `函数` 一直是这么做的，`规则` 漏了（R-SER-346）。
	for k := range d.全局变 {
		已定义[k] = true
	}
	for _, p := range 参数 {
		已定义[p.Name] = true
	}
	if 结果 == "空" && 输出名 != "" {
		if t := d.找赋值类型(v.Body, 输出名); t != "" {
			结果 = t
		}
	}
	体 := []*sir.Node{sir.A("body")}
	for _, e := range 设定 {
		类型 := e.TypeRef
		if 类型 == "" {
			类型 = "整数"
		}
		d.变量[e.Name] = 类型
		已定义[e.Name] = true
	}
	体 = append(体, d.语句组在(v.Body, 已定义)...)
	// 输出段的值可以是任意表达式：变量、列表下标、记录字段、算术式……
	// 统一做法是求值后返回（只认变量名会让「输出：甲的值。」静默不输出任何东西）。
	输出式 := (*parse.Expr)(nil)
	for _, s := range art.Sections {
		if os, ok := s.(*parse.OutputSection); ok && len(os.Values) > 0 {
			// 多项输出（§1.16 #8：按声明顺序全部输出）：前 n−1 项走 print 节点，
			// 最后一项作返回值——返回值本身会被 main 打印，这样不会多打一行、也不丢项。
			if len(os.Values) > 1 {
				项 := []*sir.Node{sir.A("print")}
				for _, e := range os.Values[:len(os.Values)-1] {
					项 = append(项, d.表达式(e))
				}
				体 = append(体, sir.L(项...))
				输出式 = &os.Values[len(os.Values)-1]
				// 返回值类型必须跟着末项走：前面按第一项算的「结果」在这里作废，
				// 否则「甲（整数）、乙（小数）」会生成 `func rule() int64 { return 乙 }`（R-SER-126）
				if 名, ok := (*输出式).(*parse.IdentRef); ok {
					if t := d.变量[名.Name]; t != "" {
						结果 = t
					}
				}
				if t := d.推断类型(*输出式); t != "" && t != "空" {
					结果 = t
				}
				break
			}
			输出式 = &os.Values[0]
			break
		}
	}
	if 输出式 != nil {
		if 名, ok := (*输出式).(*parse.IdentRef); ok && 结果 != "空" {
			体 = append(体, sir.L(sir.A("return"), sir.A(d.名(名.Name))))
		} else {
			if t := d.推断类型(*输出式); t != "" && t != "空" {
				结果 = t
			}
			节点 := d.表达式(*输出式)
			if 结果 == "空" {
				// 类型没推出来时至少把表达式求值一次（副作用），不丢语句
				体 = append(体, 节点)
			} else {
				体 = append(体, sir.L(sir.A("return"), 节点))
			}
		}
	}
	return sir.L(
		sir.A("func"), sir.A("rule"),
		d.参数(参数),
		sir.L(sir.A("result"), d.类型名(结果)),
		sir.L(体...),
	)
}

// 并行全局项 是 `并行：` 段内就地标注的一个名字及其声明类型。
type 并行全局项 struct {
	名 string
	型 string
}

// 收集并行全局 递归找所有 `并行：` 段里带类型标注的赋值目标。
func 收集并行全局(sections []parse.Section, 出 *[]并行全局项) {
	已见 := map[string]bool{}
	var 扫体 func([]parse.Statement)
	扫体 = func(体 []parse.Statement) {
		for _, st := range 体 {
			ss, ok := st.(*parse.SectionStmt)
			if !ok {
				continue
			}
			switch v := ss.Section.(type) {
			case *parse.ParallelSection:
				for _, x := range v.Body {
					a, ok := x.(*parse.AssignStmt)
					if !ok || a.Type == "" || a.Field != "" || a.Index != nil {
						continue
					}
					if 已见[a.Target] {
						continue
					}
					已见[a.Target] = true
					*出 = append(*出, 并行全局项{名: a.Target, 型: a.Type})
				}
				for _, x := range v.Body {
					if a, ok := x.(*parse.AssignStmt); ok {
						扫体([]parse.Statement{a})
					}
				}
			case *parse.LoopSection:
				扫体(v.Body)
			case *parse.MatchSection:
				for _, c := range v.Cases {
					扫体(c.Body)
				}
				if v.Fallback != nil {
					扫体(v.Fallback.Body)
				}
			case *parse.TrySection:
				扫体(v.Body)
				if v.Catch != nil {
					扫体(v.Catch.Body)
				}
				if v.Finally != nil {
					扫体(v.Finally.Body)
				}
			}
		}
	}
	for _, sec := range sections {
		switch v := sec.(type) {
		case *parse.RuleSection:
			扫体(v.Body)
		case *parse.FunctionSection:
			扫体(v.Body)
		case *parse.GenericSection:
			扫体(v.Body)
		}
	}
}

// 全局 把设定段的每个名字升成模块级全局变量（手册 §1.2：设定是篇级可变状态）。
func (d *降级) 全局(v *parse.SetSection) []*sir.Node {
	var 出 []*sir.Node
	for _, e := range v.Entries {
		if e.Name == "" {
			continue
		}
		类型 := e.TypeRef
		if 类型 == "" {
			类型 = "整数"
		}
		// 补数组长度：设定段 `数组〈T〉` 的长度由赋值决定（§1.8.2.1），
		// 已经算好的结果在 d.变量 里，优先用它（R-SER-125）
		if 已知 := d.变量[e.Name]; 已知 != "" && strings.Contains(已知, "〉〈") {
			类型 = 已知
		}
		d.变量[e.Name] = 类型
		出 = append(出, sir.L(sir.A("global"), sir.A(d.名(e.Name)), d.类型名(类型)))
	}
	return 出
}

// 找赋值类型 在任意深度找「名字记为 …」并给出值的类型。
func (d *降级) 找赋值类型(body []parse.Statement, 名 string) string {
	for _, st := range body {
		switch v := st.(type) {
		case *parse.AssignStmt:
			if v.Target == 名 && v.Index == nil {
				return d.推断类型(v.Value)
			}
		case *parse.IfStmt:
			if t := d.找赋值类型(v.ThenBody, 名); t != "" {
				return t
			}
			if t := d.找赋值类型(v.ElseBody, 名); t != "" {
				return t
			}
		case *parse.LoopStmt:
			if t := d.找赋值类型(v.Body, 名); t != "" {
				return t
			}
		case *parse.SectionStmt:
			switch 内 := v.Section.(type) {
			case *parse.LoopSection:
				if t := d.找赋值类型(内.Body, 名); t != "" {
					return t
				}
			case *parse.TrySection:
				if t := d.找赋值类型(内.Body, 名); t != "" {
					return t
				}
				if 内.Catch != nil {
					if t := d.找赋值类型(内.Catch.Body, 名); t != "" {
						return t
					}
				}
			case *parse.ParallelSection:
				if t := d.找赋值类型(内.Body, 名); t != "" {
					return t
				}
			}
		}
	}
	return ""
}

// 作用域 记录当前可见的局部变量，用来决定 let 还是 set。
type 作用域 map[string]bool

func (d *降级) 语句组(body []parse.Statement) []*sir.Node {
	return d.语句组在(body, 作用域{})
}

// 语句组在 在同一作用域里降级一串语句（循环/分支体继承外层变量）。
func (d *降级) 语句组在(body []parse.Statement, 已定义 作用域) []*sir.Node {
	var 出 []*sir.Node
	for _, st := range body {
		出 = append(出, d.语句(st, 已定义)...)
	}
	return 出
}

func (d *降级) 语句(st parse.Statement, 已定义 作用域) []*sir.Node {
	switch v := st.(type) {
	case *parse.AssignStmt:
		名 := d.名(v.Target)
		// §1.15 系统层解引用写：`甲的地址的取值记为9。`
		if v.Ptr != nil {
			// 写目标是左值：`甲的地址的取值` 的地址部分是 `甲的地址`，
			// 不能整体降级（那会 generate 一次 load，拿到的是值不是地址）。
			址 := d.表达式(v.Ptr)
			if dr, ok := v.Ptr.(*parse.DerefExpr); ok {
				址 = d.表达式(dr.Value)
			}
			值 := d.表达式(v.Value)
			return []*sir.Node{sir.L(sir.A("setptr"), 址, 值)}
		}
		// `X 记为零值。` 要按 X 的声明类型给零值（§1.10.2「整数类 0、小数 0、真假 假、
		// 文本 空、指针 空指针」）。降级层只有这里有目标类型，故在此展开，
		// 不能让 `零值` 单靠表达式降级——那里拿不到类型，输出 `0` 会让小数的
		// LLVM 类型（double）与字面（i64）不符（R-SER-331）。
		if nl, ok := v.Value.(*parse.NullLit); ok && nl.TypeName == "零值" && v.Field == "" && v.Index == nil {
			if t := d.变量[v.Target]; t != "" && 已定义[v.Target] {
				return []*sir.Node{sir.L(sir.A("set"), sir.A(名), d.零值节点(t))}
			}
		}
		if v.Field != "" {
			// 字段写（§1.8.2）：`册子的位置记为 3。`
			if v.Index != nil {
				// 字段里的列表元素写：`册子的状态的第1项记为 9。`
				字段址 := sir.L(sir.A("field"), sir.A(名), sir.A(d.名(v.Field)))
				return []*sir.Node{sir.L(sir.A("set-index"), 字段址,
					d.表达式(v.Index), d.表达式(v.Value))}
			}
			return []*sir.Node{sir.L(sir.A("set-field"), sir.A(名),
				sir.A(d.名(v.Field)), d.表达式(v.Value))}
		}
		if v.Index != nil {
			if !已定义[v.Target] {
				已定义[v.Target] = true
				return []*sir.Node{sir.L(sir.A("let"), sir.A(名),
					d.类型名(d.推断类型(v.Value)), d.表达式(v.Value))}
			}
			return []*sir.Node{sir.L(sir.A("set-index"), sir.A(名), d.表达式(v.Index), d.表达式(v.Value))}
		}
		if !已定义[v.Target] {
			已定义[v.Target] = true
			// 就地标注的类型优先：`丙〈指针〈整数〉〉记为甲的地址。` 里
			// 推断类型拿不到指针（`甲的地址` 会被推成 Int64），
			// 于是 let 声明成 i64、store 进去的是 i8*（R-SER-360）。
			类型 := v.Type
			if 类型 == "" {
				类型 = d.推断类型(v.Value)
			} else {
				d.变量[v.Target] = 类型
				return []*sir.Node{sir.L(sir.A("let"), sir.A(名),
					d.类型名(类型), d.表达式(v.Value))}
			}
			d.变量[v.Target] = 类型
			return []*sir.Node{sir.L(sir.A("let"), sir.A(名),
				d.类型名(类型), d.表达式(v.Value))}
		}
		return []*sir.Node{sir.L(sir.A("set"), sir.A(名), d.表达式(v.Value))}
	case *parse.InterruptStmt:
		// §1.15.1 中断安装（R-SER-366）
		return []*sir.Node{sir.L(sir.A("interrupt"), d.表达式(v.Number), sir.A(d.名(v.Handler)))}
	case *parse.FenceStmt:
		// §1.15 内存屏障（R-SER-364）
		return []*sir.Node{sir.L(sir.A("fence"))}
	case *parse.InlineStmt:
		// §1.15 强制内联：只记名字，交给目标语言的内联器
		return []*sir.Node{sir.L(sir.A("inline"), sir.A(d.名(v.Name)))}
	case *parse.IfStmt:
		项 := []*sir.Node{sir.A("if"), d.表达式(v.Condition)}
		项 = append(项, sir.L(append([]*sir.Node{sir.A("then")}, d.语句组在(v.ThenBody, 已定义)...)...))
		if len(v.ElseBody) > 0 {
			项 = append(项, sir.L(append([]*sir.Node{sir.A("else")}, d.语句组在(v.ElseBody, 已定义)...)...))
		}
		return []*sir.Node{sir.L(项...)}
	case *parse.LoopStmt:
		return []*sir.Node{sir.L(sir.A("loop"), sir.A("true"),
			sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Body, 已定义)...)...))}
	case *parse.BreakStmt:
		if v.Kind == "跳过" {
			return []*sir.Node{sir.L(sir.A("continue"))}
		}
		return []*sir.Node{sir.L(sir.A("break"))}
	case *parse.ReturnStmt:
		if v.Value == nil {
			return []*sir.Node{sir.L(sir.A("return-unit"))}
		}
		return []*sir.Node{sir.L(sir.A("return"), d.表达式(v.Value))}
	case *parse.ThrowStmt:
		if NoExceptionOn() {
			// `--无异常`（§1.12.3）：裸机没有栈展开，抛出降级成「打印错误 + 异常退出」
			return []*sir.Node{sir.L(sir.A("abort"), d.表达式(v.Value))}
		}
		return []*sir.Node{sir.L(sir.A("throw"), d.表达式(v.Value))}
	case *parse.CallStmt:
		// 线程/通道语句在本版串行执行，不产生指令（R-SER-138）
		switch v.Name {
		case "创建线程", "等待线程", "发送":
			return nil
		case "接收":
			// `甲记为接收【管道一】` 走 Expr 路径的 CallExpr，不在这里
			return nil
		}
		项 := []*sir.Node{sir.A("call"), sir.A(d.名(v.Name))}
		for _, a := range v.Args {
			项 = append(项, d.表达式(a))
		}
		return []*sir.Node{sir.L(项...)}
	case *parse.LockStmt:
		return []*sir.Node{sir.L(sir.A("lock"), sir.A(d.名(v.Name)))}
	case *parse.UnlockStmt:
		return []*sir.Node{sir.L(sir.A("unlock"), sir.A(d.名(v.Name)))}
	case *parse.AtomicStmt:
		return []*sir.Node{sir.L(sir.A("atomic-"+v.Op), sir.A(d.名(v.Name)), d.表达式(v.Val))}
	case *parse.ChannelStmt:
		// sir 的通道子句名是 chan-send / chan-receive（check 白名单与后端都按英文认）
		op := map[string]string{"发送": "send", "接收": "receive"}[v.Op]
		if op == "" {
			op = v.Op
		}
		if v.Op == "接收" {
			// 接收是**阻塞**的：队列空时等发送方（§1.11.5）。
			目标 := ""
			if id, ok := v.Value.(*parse.IdentRef); ok {
				目标 = d.名(id.Name)
			}
			if 目标 == "" {
				return nil
			}
			return []*sir.Node{sir.L(sir.A("chan-receive"), sir.A(d.名(v.Ch)), sir.A(目标))}
		}
		if v.Value == nil {
			return []*sir.Node{sir.L(sir.A("chan-send"), sir.A(d.名(v.Ch)))}
		}
		// 发送是**阻塞**的：容量满时等接收方（§1.11.5）
		return []*sir.Node{sir.L(sir.A("chan-send"), sir.A(d.名(v.Ch)), d.表达式(v.Value))}
	case *parse.PrintStmt:
		if len(v.Values) == 0 {
			return []*sir.Node{sir.L(sir.A("print"))}
		}
		项 := []*sir.Node{sir.A("print")}
		for _, e := range v.Values {
			项 = append(项, d.表达式(e))
		}
		return []*sir.Node{sir.L(项...)}
	case *parse.SectionStmt:
		return d.内嵌段(v.Section, 已定义)
	}
	return []*sir.Node{sir.L(sir.A("unsupported"), sir.A(st.StmtKind()))}
}

func (d *降级) 内嵌段(s parse.Section, 已定义 作用域) []*sir.Node {
	switch v := s.(type) {
	case *parse.LoopSection:
		条件 := sir.A("true")
		if v.Condition != nil {
			条件 = d.表达式(v.Condition)
		}
		return []*sir.Node{sir.L(sir.A("loop"), 条件,
			sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Body, 已定义)...)...))}
	case *parse.MatchSection:
		项 := []*sir.Node{sir.A("match"), d.表达式(v.Subject)}
		类型引用 := d.推断类型(v.Subject)
		联合名 := d.联合名(类型引用)
		基 := 基名(类型引用)
		// 带标签类型的情形名统一换成 tag 常量：联合按声明序，可选/成败按内置成员。
		// 这样发射端不再靠拼音前缀猜 tag（阶段 E 清理硬编码）。
		是带标签 := 联合名 != "" || 基 == "可选" || 基 == "成败"
		被匹配名 := ""
		if id, ok := v.Subject.(*parse.IdentRef); ok {
			被匹配名 = id.Name
		}
		for _, c := range v.Cases {
			// 记下本分支激活的 tag，分支体内读该成员的载荷免运行时检查（规则 5）
			分支tag := ""
			if id, ok := c.Pattern.(*parse.IdentRef); ok {
				switch {
				case 联合名 != "":
					分支tag = d.联合标记(联合名, id.Name)
				case id.Name == "无值" || id.Name == "失败":
					分支tag = "0"
				default:
					分支tag = "1"
				}
			}
			模式 := d.表达式(c.Pattern)
			if 是带标签 && 分支tag != "" {
				模式 = sir.A(分支tag)
			}
			旧 := d.当前分支[被匹配名]
			d.当前分支[被匹配名] = 分支tag
			体 := sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(c.Body, 已定义)...)...)
			if 旧 == "" {
				delete(d.当前分支, 被匹配名)
			} else {
				d.当前分支[被匹配名] = 旧
			}
			项 = append(项, sir.L(sir.A("case"), 模式, 体))
		}
		if v.Fallback != nil {
			项 = append(项, sir.L(sir.A("else"),
				sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Fallback.Body, 已定义)...)...)))
		}
		return []*sir.Node{sir.L(项...)}
	case *parse.TrySection:
		if NoExceptionOn() {
			// `--无异常`（§1.12.3）：尝试段被优化掉，只留 body（出错/收尾不可达）
			return d.语句组在(v.Body, 已定义)
		}
		项 := []*sir.Node{sir.A("try"),
			sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Body, 已定义)...)...)}
		if v.Catch != nil {
			// §1.12.2：`错误` 是出错段里自动绑定的文本名，不需要（也不能）声明。
			// 落成一条 let，后续名字检查与类型检查就当它是普通局部变量。
			已定义["错误"] = true
			错误名 := d.名("错误")
			catch体 := append([]*sir.Node{sir.A("body"),
				sir.L(sir.A("let"), sir.A(错误名), sir.A("Text"), sir.L(sir.A("err-text")))},
				d.语句组在(v.Catch.Body, 已定义)...)
			项 = append(项, sir.L(sir.A("catch"), sir.L(catch体...)))
		}
		if v.Finally != nil {
			项 = append(项, sir.L(sir.A("finally"),
				sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Finally.Body, 已定义)...)...)))
		}
		return []*sir.Node{sir.L(项...)}
	case *parse.ParallelSection:
		// §1.6.5：`并行：` 段内每条必须是赋值句，左侧名要么已在 `设定：` 声明，
		// 要么就地标注 `名〈类型〉记为…`。就地标注的名字必须声明在**段外**——
		// 段内每条会被包装进各自的任务闭包，写在里面的 let 外面读不到
		// （Go 报 `undefined: yi`，LLVM 读到未初始化槽位输出垃圾值）（R-SER-346）。
		段前 := []*sir.Node{}
		for _, st := range v.Body {
			a, ok := st.(*parse.AssignStmt)
			if !ok || a.Field != "" || a.Index != nil || 已定义[a.Target] {
				continue
			}
			类型 := a.Type
			if 类型 == "" {
				类型 = d.推断类型(a.Value)
			}
			已定义[a.Target] = true
			d.变量[a.Target] = 类型
			段前 = append(段前, sir.L(sir.A("let"), sir.A(d.名(a.Target)),
				d.类型名(类型), d.零值节点(类型)))
		}
		return append(段前, sir.L(sir.A("parallel"),
			sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Body, 已定义)...)...)))
	case *parse.SystemSection:
		return []*sir.Node{sir.L(sir.A("asm"),
			sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Body, 已定义)...)...))}
	case *parse.AssemblySection:
		// §1.4.6：汇编段内全部字节原样保留，交给后端按目标平台处理
		return []*sir.Node{sir.L(sir.A("inline-asm"), sir.A(v.Code))}
	case *parse.FunctionSection:
		return []*sir.Node{d.函数(v)}
	case *parse.GenericSection:
		return []*sir.Node{d.通用(v)}
	}
	return []*sir.Node{sir.L(sir.A("unsupported"), sir.A(s.SectionKind()))}
}

func (d *降级) 表达式(x parse.Expr) *sir.Node {
	switch v := x.(type) {
	case *parse.NumberLit:
		// 小数点全角 `．` 是词法层的写法，落进 .sir 前统一成 ASCII，后端不认识全角点（§1.4.2）
		return sir.A(strings.ReplaceAll(v.Value, "．", "."))
	case *parse.AtomicExpr:
		// 原子的表达式形态（§1.11.6）：`旧值记为原子加：计数、1。`
		// 节点与语句形态同名；后端按入口（发语句 / 发表达式）区分要不要旧值
		return sir.L(sir.A("atomic-"+v.Op), sir.A(d.名(v.Name)), d.表达式(v.Val))
	case *parse.TextLit:
		return sir.S(v.Value)
	case *parse.CharLit:
		// 字符在 IR 里就是十进制码点（§1.8.1.1）：各后端都把 `字符` 当 32 位整数，
		// 写成 `'中'` 会让 C 的 char 装不下、Rust 的 char 与 i64 不匹配、LLVM 得到 0。
		return sir.A(fmt.Sprintf("%d", v.Value))
	case *parse.BoolLit:
		if v.Value {
			return sir.A("true")
		}
		return sir.A("false")
	case *parse.NullLit:
		// 值词（§1.3.3）各有不同零值，不能一律降级成 unit：
		//   `空`     → void / null（unit，后端只在返回位置识别）
		//   `空文本` → 文本零值，即空字面量
		//   `空指针` → 指针零值，即 0（§1.3.3「空指针专用于指针〈T〉的零值」）
		//   `零值`   → 按上下文类型取零值（§1.10.2「整数类 0、小数 0、真假 假…」），
		//              降级层拿不到类型时退回 0（整数类最常见），记录/小数由类型层拦（R-SER-331）。
		// 一律 unit 会让 go/c/rust 输出未定义的 `unit` 标识符而编译失败。
		switch v.TypeName {
		case "空文本":
			return sir.S("")
		case "空指针", "零值":
			return sir.A("0")
		}
		return sir.A("unit")
	case *parse.IdentRef:
		// 零参函数（`函数：换行符，结果为文本。`）引用即调用：Serica 没有一等函数
		// （§1.19 #13 不提供闭包），所以「裸写函数名」只有「调用」一种可能（R-SER-293）。
		if 参, ok := d.函数参数[v.Name]; ok && len(参) == 0 {
			return sir.L(sir.A("call"), sir.A(d.名(v.Name)))
		}
		return sir.A(d.名(v.Name))
	case *parse.ParenExpr:
		return d.表达式(v.Inner)
	case *parse.IndexExpr:
		return sir.L(sir.A("index"), d.表达式(v.Target), d.表达式(v.Index))
	case *parse.FieldExpr:
		// 带标签类型的载荷读（§1.8.2.2）：`甲的值` / `甲的大值` 生成 `rt_opt_val(甲)`。
		// 以前走通用 field 生成裸 `field` 引用，Go 输出 `t := `（语法错，R-SER-198）
		类型引用 := d.推断类型(v.Target)
		基 := 基名(类型引用)
		联合 := d.联合名(类型引用)
		if 联合 != "" || ((基 == "可选" || 基 == "成败") &&
			(v.Field == "值" || v.Field == "有值" || v.Field == "成功" || v.Field == "失败")) {
			期望 := "1" // 可选/成败的载荷成员 tag=1
			if 基 == "成败" && v.Field == "失败" {
				期望 = "0" // 成败：成功=tag 1、失败=tag 0（§1.8.2.2）
			}
			if 联合 != "" {
				期望 = d.联合标记(联合, v.Field)
			}
			目标 := d.表达式(v.Target)
			// 分支内读该分支成员免检查（§1.8.2.2 规则 5）：当前分支的 tag 与期望一致即安全
			变量名 := ""
			if id, ok := v.Target.(*parse.IdentRef); ok {
				变量名 = id.Name
			}
			// 载荷槽按成员类型选：小数走 f、文本走 s，其余走 val（§1.8.2 L1225）。
			// 以前只判小数，文本载荷会走 rt_opt_val 拿到 int64 的 val（0），
			// 或直接类型不符编译失败（R-SER-337）。
			免检查 := "rt_opt_val"
			检查 := "rt_opt_checked_val"
			// 载荷类型：联合查成员表，可选/成败直接看类型实参 `可选〈文本〉`（R-SER-337）。
			载 := ""
			if 联合 != "" {
				if d.联合成员是小数(联合, v.Field) {
					载 = "小数"
				} else if d.联合成员是文本(联合, v.Field) {
					载 = "文本"
				}
			}
			// 联合名可能非空但成员表里查不到（可选/成败 也会被当成「联合名」），
			// 所以这里不能写成 else if，否则 `可选〈文本〉` 永远取不到载荷类型（R-SER-337）。
			if 载 == "" {
				if 内, ok := 剥类型实参(类型引用); ok {
					载 = 基名(内)
				}
			}
			// 类型串可能是中文声明形态（`可选〈文本〉`）也可能是 SIR 形态（`(opt Text)`），
			// 两种都要认，否则 `可选〈文本〉` 取值仍走整数槽（R-SER-337）。
			switch {
			case strings.Contains(载, "小数") || strings.Contains(载, "Float"):
				免检查, 检查 = "rt_opt_val_f", "rt_opt_checked_val_f"
			case strings.Contains(载, "文本") || strings.Contains(载, "Text"):
				免检查, 检查 = "rt_opt_val_s", "rt_opt_checked_val_s"
			}
			if d.当前分支[变量名] == 期望 {
				return sir.L(sir.A("call"), sir.A(免检查), 目标)
			}
			return sir.L(sir.A("call"), sir.A(检查), 目标, sir.A(期望))
		}
		return sir.L(sir.A("field"), d.表达式(v.Target), sir.A(d.名(v.Field)))
	case *parse.EnumMemberExpr:
		return sir.L(sir.A("enum-member"), sir.A(d.名(v.EnumName)), sir.A(d.名(v.Member)))
	case *parse.LabeledArg:
		return sir.L(sir.A("labeled"), sir.A(d.名(v.Label)), d.表达式(v.Value))
	case *parse.CallExpr:
		基 := 基名(v.Name)
		// `接收【管道一】`：本版通道串行，接收就是读同名槽（R-SER-138）
		if 基 == "接收" && len(v.Args) == 1 {
			return d.表达式(v.Args[0])
		}
		// `字符【「中」】` / `字符【20013】` 是字符字面量（§1.8.1.1），不是函数调用：
		// 降成整数码点，否则会走内置 `转换字符` 变成文本，与 `甲〈字符〉` 声明冲突（R-SER-127）
		if 基 == "字符" && len(v.Args) == 1 {
			switch a := v.Args[0].(type) {
			case *parse.NumberLit:
				return sir.A(a.Value)
			case *parse.TextLit:
				rs := []rune(a.Value)
				if len(rs) == 1 {
					return sir.A(fmt.Sprintf("%d", rs[0]))
				}
			case *parse.CharLit:
				return sir.A(fmt.Sprintf("%d", a.Value))
			}
		}
		// 集合词的前缀式（§1.6.2 L1064「甲的项数」等价于「项数【甲】」）：
		// 手册明说两者等价、降级统一成【】形式，但这里以前只有中缀
		// CollectionExpr 一条路，前缀式落到通用 call 生成不存在的 `xiang_shu`
		// 之类的函数名，四后端全编译失败（R-SER-335）。
		if 码, ok := 算符表[基]; ok && strings.HasPrefix(码, "len-") {
			if len(v.Args) == 1 {
				return sir.L(sir.A("collection"), sir.A(码), d.表达式(v.Args[0]))
			}
		}
		if 基 == "列表" || 基 == "数组" {
			项 := []*sir.Node{sir.A("list-literal")}
			for _, a := range v.Args {
				项 = append(项, d.表达式(a))
			}
			return sir.L(项...)
		}
		if 基 == "转换" && len(v.Args) == 2 {
			// 转换〈T〉【x】 在 AST 里是 CastExpr；这里是「转换【x、T】」两参形态
			return sir.L(sir.A("cast"), d.表达式(v.Args[0]), d.表达式(v.Args[1]))
		}
		// 带标签类型构造（§1.8.2.2）：可选/成败 → rt_opt_make(tag, 值)。
		// 表示是 struct { tag, val }，tag: 有值/成功=1，无值/失败=0。
		// 以前走通用 call 分支生成 `(call ke_xuan ...)`，四后端都当普通函数调用（R-SER-198）
		if 基 == "可选" || 基 == "成败" {
			if len(v.Args) == 1 {
				if la, ok := v.Args[0].(*parse.LabeledArg); ok {
					tag := "0"
					if la.Label == "有值" || la.Label == "成功" {
						tag = "1"
					}
					// 载荷槽按值的类型选：文本走 s 槽、小数走 f 槽，其余走 val（§1.8.2 L1225）。
					// 手册的「成败〈整数、文本〉」错误信息是文本，写死 rt_opt_make 会
					// 生成 `rt_opt_make(0, "除数为0")`，Go/C/Rust/LLVM 四后端全编译失败（R-SER-337）。
					造 := "rt_opt_make"
					switch d.推断类型(la.Value) {
					case "小数":
						造 = "rt_opt_make_f"
					case "文本":
						造 = "rt_opt_make_s"
					}
					项 := []*sir.Node{
						sir.A("call"), sir.A(造), sir.A(tag), d.表达式(la.Value),
					}
					return sir.L(项...)
				}
			}
			// 无载荷成员：`可选【无值】`（单参数但无标签）—— 用 unlabeled 的裸标识符
			if len(v.Args) == 1 {
				if id, ok := v.Args[0].(*parse.IdentRef); ok {
					tag := "0"
					if id.Name == "无值" || id.Name == "失败" {
						tag = "0"
					}
					return sir.L(sir.A("call"), sir.A("rt_opt_make"), sir.A(tag), sir.A("0"))
				}
			}
		}
		// 弱引用【甲】（§1.10.3「弱引用赋值 → 不 retain」）：值表示上就是内部那个引用本身，
		// 不增计数、不包装。以前没有这条分支，落到通用 call 生成 `(call ruo_yin_yong 甲)`，
		// 四后端都当成不存在的函数 `ruo_yin_yong`，编译失败（R-SER-333）。
		if 基 == "弱引用" && len(v.Args) == 1 {
			return d.表达式(v.Args[0])
		}
		// 联合构造（§1.8.2.2）：数值【大值：5】 → rt_opt_make(tag, 5)。
		// 以前走通用 call 生成 `(call shu_zhi (labeled da_zhi 5))`，判别/取值都失效（R-SER-198）
		if d.是联合(基) {
			if len(v.Args) == 1 {
				if la, ok := v.Args[0].(*parse.LabeledArg); ok {
					标记 := d.联合标记(基, la.Label)
					造 := "rt_opt_make"
					if d.联合成员是小数(基, la.Label) {
						造 = "rt_opt_make_f" // 小数载荷走浮点槽，避免 i64 截断
					} else if d.联合成员是文本(基, la.Label) {
						造 = "rt_opt_make_s" // 文本载荷走字符串槽（§1.8.2 L1225）
					}
					return sir.L(sir.A("call"), sir.A(造), sir.A(标记), d.表达式(la.Value))
				}
				if id, ok := v.Args[0].(*parse.IdentRef); ok {
					标记 := d.联合标记(基, id.Name)
					造 := "rt_opt_make"
					if d.联合成员是小数(基, id.Name) {
						造 = "rt_opt_make_f"
					} else if d.联合成员是文本(基, id.Name) {
						造 = "rt_opt_make_s"
					}
					return sir.L(sir.A("call"), sir.A(造), sir.A(标记), sir.A("0"))
				}
			}
		}
		// 记录构造（§1.7.3）：`字典【条目：列表【】】` 的实参带「字段：」标签。
		if _, 是记录 := d.记录字段[基]; 是记录 {
			项 := []*sir.Node{sir.A("call"), sir.A(d.名(基))}
			for _, a := range v.Args {
				if 标, ok := a.(*parse.LabeledArg); ok {
					项 = append(项, sir.L(sir.A("labeled"), sir.A(d.名(标.Label)), d.表达式(标.Value)))
					continue
				}
				项 = append(项, d.表达式(a))
			}
			return sir.L(项...)
		}
		项 := []*sir.Node{sir.A("call"), sir.A(d.名(基))}
		for _, a := range v.Args {
			项 = append(项, d.表达式(a))
		}
		return sir.L(项...)
	case *parse.BinaryExpr:
		return sir.L(sir.A("binary"), sir.A(算符名(v.Op)), d.表达式(v.Left), d.表达式(v.Right))
	case *parse.UnaryExpr:
		return sir.L(sir.A("unary"), sir.A(算符名(v.Op)), d.表达式(v.Operand))
	case *parse.CastExpr:
		return sir.L(sir.A("cast"), d.表达式(v.Value), d.类型名(v.TypeName))
	case *parse.AddressExpr:
		return sir.L(sir.A("address"), d.表达式(v.Value))
	case *parse.DerefExpr:
		return sir.L(sir.A("deref"), d.表达式(v.Value))
	case *parse.CollectionExpr:
		项 := []*sir.Node{sir.A("collection"), sir.A(算符名(v.Op)), d.表达式(v.Target)}
		for _, a := range v.Args {
			项 = append(项, d.表达式(a))
		}
		return sir.L(项...)
	case *parse.ArrayLit:
		// 字面量与定量声明统一成 (array-literal (array T N) 元素…)；
		// 长度为 0 时不带元素，交给 E4010/E4011 判
		var 类型 *sir.Node
		{
			元 := 规整类型(v.TypeName)
			元内 := strings.TrimSuffix(strings.TrimPrefix(元, "数组〈"), "〉")
			if 元内 == "" {
				元内 = "整数"
			}
			长 := len(v.Items)
			if 长 == 0 {
				长 = 常量长度(v.Len)
			}
			if 长 > 0 {
				类型 = sir.L(sir.A("array"), d.类型名(元内), sir.A(strconv.Itoa(长)))
			} else {
				类型 = d.类型名(v.TypeName)
			}
		}
		项 := []*sir.Node{sir.A("array-literal"), 类型}
		if len(v.Items) > 0 {
			项 = append(项, sir.A(strconv.Itoa(len(v.Items))))
			for _, it := range v.Items {
				项 = append(项, d.表达式(it))
			}
			return sir.L(项...)
		}
		if v.Len != nil {
			项 = append(项, d.表达式(v.Len))
		}
		return sir.L(项...)
	case *parse.AllocExpr:
		if v.Size == nil {
			return sir.L(sir.A("alloc"), d.类型名(v.TypeName))
		}
		return sir.L(sir.A("alloc"), d.类型名(v.TypeName), d.表达式(v.Size))
	}
	return sir.L(sir.A("unsupported"), sir.A("表达式"))
}

// 推断类型 在没写类型标注时给出 `.sir` 里需要的类型名（查得到变量就用它的声明类型）。
// 零值节点 按类型串给出零值对应的 SIR 字面（§1.10.2）。
// 记录/数组/集合交给后端按类型渲染（此处返回 0，类型层与后端对它们的零值已有处理）。
func (d *降级) 零值节点(t string) *sir.Node {
	基 := 基名(t)
	switch {
	case strings.Contains(基, "小数") || strings.Contains(基, "Float"):
		return sir.A("0.0")
	case strings.Contains(基, "真假") || strings.Contains(基, "Bool"):
		return sir.A("false")
	case strings.Contains(基, "文本") || strings.Contains(基, "Text"):
		return sir.S("")
	}
	// 记录递归零值（§1.10.2）：逐字段给零值，字段顺序按声明序。
	// 记录名与字段名都要发 mangled 名：后端按编码名查记录表与字段表。
	记录 := d.名(基)
	if 序, ok := d.记录字段序[记录]; ok {
		结 := sir.L(sir.A("call"), sir.A(记录))
		for _, 名 := range 序 {
			结.List = append(结.List, sir.L(sir.A("labeled"), sir.A(d.名(名)), d.零值节点(d.记录字段[记录][名])))
		}
		return 结
	}
	if 序, ok := d.记录字段序[基]; ok {
		结 := sir.L(sir.A("call"), sir.A(基))
		for _, 名 := range 序 {
			结.List = append(结.List, sir.L(sir.A("labeled"), sir.A(名), d.零值节点(d.记录字段[基][名])))
		}
		return 结
	}
	return sir.A("0")
}

func (d *降级) 推断类型(x parse.Expr) string {
	switch v := x.(type) {
	case *parse.IdentRef:
		if t, ok := d.变量[v.Name]; ok && t != "" {
			return t
		}
		// 零参函数引用即调用（R-SER-293），类型取函数结果（R-SER-297）。
		// 放在 变量 之后：局部变量遮蔽函数名仍然生效。
		if 参, ok := d.函数参数[v.Name]; ok && len(参) == 0 {
			if t, ok := d.函数结果[v.Name]; ok && t != "" {
				return t
			}
		}
	case *parse.CallExpr:
		if t := d.调用结果(v); t != "" {
			return t
		}
	case *parse.FieldExpr:
		基 := 基名(d.推断类型(v.Target))
		if 字段, ok := d.记录字段[基]; ok {
			if t, ok := 字段[v.Field]; ok {
				return t
			}
		}
		if 成员, ok := d.联合成员[基]; ok {
			if t, ok := 成员[v.Field]; ok {
				return t
			}
		}
	case *parse.ArrayLit:
		// 字面量长度 = 元素个数；定量声明长度 = 〈常量〉。两者都进类型串（§1.8.2.1）
		元 := strings.TrimSuffix(strings.TrimPrefix(规整类型(v.TypeName), "数组〈"), "〉")
		if 元 == "" {
			元 = "整数"
		}
		长 := len(v.Items)
		if 长 == 0 {
			长 = 常量长度(v.Len)
		}
		if 长 > 0 {
			return "数组〈" + 元 + "〉〈" + strconv.Itoa(长) + "〉"
		}
		return "数组〈" + 元 + "〉"
	case *parse.IndexExpr:
		t := d.推断类型(v.Target)
		if strings.HasPrefix(t, "列表〈") && strings.HasSuffix(t, "〉") {
			return strings.TrimSuffix(strings.TrimPrefix(t, "列表〈"), "〉")
		}
		if strings.HasPrefix(t, "数组〈") {
			// 定长数组类型串是「数组〈T〉〈N〉」，元素类型取到第一个「〉」为止（R-SER-108）
			余 := t[len("数组〈"):]
			if i := strings.Index(余, "〉"); i > 0 {
				return 余[:i]
			}
		}
	}
	返回 := 推断字面类型(x, d.变量)
	if 返回 == "整数" {
		if _, ok := x.(*parse.IdentRef); !ok {
			if t := 字面无类型(x); t != "" {
				return t
			}
		}
	}
	return 返回
}

// 常量长度 取定长数组声明里的编译期长度；不是正整数字面量时返回 0（交给 E4011）。
func 常量长度(x parse.Expr) int {
	if x == nil {
		return 0
	}
	if n, ok := x.(*parse.NumberLit); ok && !n.IsFloat {
		if v, err := strconv.Atoi(n.Value); err == nil && v > 0 {
			return v
		}
	}
	return 0
}

// 规整类型 去掉类型名外层的 〈〉。
func 规整类型(t string) string {
	t = strings.TrimSpace(t)
	if strings.HasPrefix(t, "〈") && strings.HasSuffix(t, "〉") {
		return strings.TrimSuffix(strings.TrimPrefix(t, "〈"), "〉")
	}
	return t
}

// 字面无类型 对无法按字面定型的表达式返回空串（避免一律当整数）。
func 字面无类型(x parse.Expr) string {
	switch x.(type) {
	case *parse.NumberLit, *parse.TextLit, *parse.CharLit, *parse.BoolLit,
		*parse.BinaryExpr, *parse.UnaryExpr, *parse.ParenExpr,
		*parse.ArrayLit, *parse.AllocExpr:
		return ""
	}
	return ""
}

// 收集签名 在正式降级前登记函数/通用/记录/联合/别名的类型信息。
func (d *降级) 收集签名(art *parse.Article) {
	for _, s := range art.Sections {
		switch v := s.(type) {
		case *parse.RecordSection:
			for _, e := range v.Entries {
				字段 := map[string]string{}
				for _, f := range e.Fields {
					字段[f.Name] = f.TypeRef
				}
				// 两种键都登记：调用方可能拿中文原名，也可能拿已编码名来查。
				序 := make([]string, 0, len(e.Fields))
				for _, f := range e.Fields {
					序 = append(序, f.Name)
				}
				d.记录字段[e.Name] = 字段
				d.记录字段[d.名(e.Name)] = 字段
				d.记录字段序[e.Name] = 序
				d.记录字段序[d.名(e.Name)] = 序
			}
		case *parse.UnionSection:
			if len(v.Entries) == 0 {
				continue
			}
			成员 := map[string]string{}
			顺序 := []string{}
			for i, m := range v.Entries {
				if i == 0 { // Entries[0] 是联合名本身，成员从 1 起（与 types.go 一致）
					continue
				}
				成员[m.Name] = m.TypeRef
				顺序 = append(顺序, m.Name)
			}
			联合名 := v.Entries[0].Name
			d.联合成员[联合名] = 成员
			d.联合成员[d.名(联合名)] = 成员
			d.联合序[联合名] = 顺序
			d.联合序[d.名(联合名)] = 顺序
		case *parse.TypeSection:
			for _, e := range v.Entries {
				d.别名表[e.Name] = e.BaseType
			}
		case *parse.FunctionSection:
			d.函数结果[v.Name] = v.ResultType
			var 参 []string
			for _, p := range v.Params {
				参 = append(参, p.TypeRef)
			}
			d.函数参数[v.Name] = 参
		case *parse.GenericSection:
			d.通用结果[v.Name] = v.ResultType
			var 参 []string
			for _, p := range v.Params {
				参 = append(参, p.TypeRef)
			}
			d.通用参数[v.Name] = 参
			d.通用类型[v.Name] = append([]string{}, v.TypeParams...)
		case *parse.InputSection:
			for _, p := range v.Params {
				d.输入表[p.Name] = p.TypeRef
				d.输入序 = append(d.输入序, p.Name)
			}
		}
	}
}

// 例体 只保留输入变量的实参赋值；例段里的期望结果由测试比较，不进 IR。
// 例体 降级 `例：` 段（§1.6.6）。
//
// 判定期望值的规则：**出现在 `输出：` 段的名字，其在例中的赋值就是期望值；其余名字是输入。**
// 所以这里不再只认 `输入：` 段的参数——`设定：` 声明的篇级名同样是输入，
// 漏掉它们会让 `例：甲记为5。` 整条被丢掉，SIR 里只剩 `(example (body))`（R-SER-206）。
func (d *降级) 例体(body []parse.Statement) []*sir.Node {
	var 出 []*sir.Node
	for _, st := range body {
		as, ok := st.(*parse.AssignStmt)
		if !ok || as.Index != nil {
			continue
		}
		名 := d.名(as.Target)
		// §1.6.6「例段中的项必须是编译期可求值的」：先把纯函数调用折成字面量，
		// 否则 C/Rust 的例段值解释器认不出调用，只能整条跳过（R-SER-350）。
		值 := as.Value
		if 折, ok := 折叠(as.Value, d.纯函数, 0); ok {
			值 = 折
		}
		if d.输出名[as.Target] {
			// 期望值：emit 层在规则段跑完后拿它比对
			出 = append(出, sir.L(sir.A("expect"), sir.A(名), d.表达式(值)))
			continue
		}
		类 := d.输入表[as.Target]
		if 类 == "" {
			类 = d.变量[as.Target]
		}
		if 类 == "" {
			类 = d.类型[as.Target]
		}
		if 类 == "" {
			continue
		}
		出 = append(出, sir.L(sir.A("let"), sir.A(名), d.类型名(类), d.表达式(值)))
	}
	return 出
}

// 类型记号 把 Serica 类型串切成记号。`〈`、`〉`、顿号、ASCII 括号与空格都是边界。
func 类型记号(s string) []string {
	部 := []string{}
	起 := -1
	r := []rune(s)
	是边 := func(c rune) bool {
		return c == '(' || c == ')' || c == ' ' || c == '\t' || c == '〈' || c == '〉' || c == '、'
	}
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

// 替换记号 按记号边界把类型串里的名字换成映射值（不碰子串）。
func 替换记号(s string, 映射 map[string]string) string {
	if len(映射) == 0 {
		return s
	}
	var b strings.Builder
	r := []rune(s)
	起 := -1
	是边 := func(c rune) bool {
		return c == '(' || c == ')' || c == ' ' || c == '\t' || c == '〈' || c == '〉' || c == '、'
	}
	冲 := func(x string) string {
		if v, ok := 映射[x]; ok {
			return v
		}
		return x
	}
	for i := 0; i < len(r); i++ {
		if 是边(r[i]) {
			if 起 >= 0 {
				b.WriteString(冲(string(r[起:i])))
				起 = -1
			}
			b.WriteRune(r[i])
			continue
		}
		if 起 < 0 {
			起 = i
		}
	}
	if 起 >= 0 {
		b.WriteString(冲(string(r[起:])))
	}
	return b.String()
}

// 配类型 按结构把形参类型串与实参类型串对齐，收集类型参数绑定。
func 配类型(形, 实 string, 环境 map[string]string) {
	形 = strings.TrimSpace(形)
	实 = strings.TrimSpace(实)
	if 形 == "" || 实 == "" {
		return
	}
	形记 := 类型记号(形)
	实记 := 类型记号(实)
	if len(形记) == 1 {
		// 形参是裸名：只有实参也是裸名时才当作类型参数绑定
		if len(实记) == 1 {
			if _, ok := 环境[形记[0]]; !ok {
				环境[形记[0]] = 实记[0]
			}
		}
		return
	}
	if len(形记) != len(实记) || 形记[0] != 实记[0] {
		return
	}
	for i := 1; i < len(形记); i++ {
		配类型(形记[i], 实记[i], 环境)
	}
}

// 调用结果 按签名表给出调用表达式的结果类型（空串表示查不到）。
func (d *降级) 调用结果(v *parse.CallExpr) string {
	基 := 基名(v.Name)
	if _, ok := d.记录字段[基]; ok {
		return 基
	}
	if r, ok := d.函数结果[基]; ok {
		return r
	}
	if r, ok := d.通用结果[基]; ok {
		// 类型参数按位置逐层配对：形参类型里类型参数常嵌在容器内
		// （`列表〈甲型〉`），只比顶层名字永远配不上（R-SER-270）。
		映射 := map[string]string{}
		声明 := d.通用参数[基]
		for k := 0; k < len(声明) && k < len(v.Args); k++ {
			配类型(声明[k], d.推断类型(解标签(v.Args[k])), 映射)
		}
		// 配不上的类型参数退回「同位置实参类型」，保持旧行为
		for _, tp := range d.通用类型[基] {
			if _, ok := 映射[tp]; ok {
				continue
			}
			for k := 0; k < len(v.Args); k++ {
				if t := d.推断类型(解标签(v.Args[k])); t != "" {
					映射[tp] = t
					break
				}
			}
		}
		return 替换记号(r, 映射)
	}
	// §1.4.1 内置操作的返回类型统一由 check 的签名表给，避免三处各写一套
	if t := check.BuiltinResultType(基); t != "" {
		return t
	}
	switch 基 {
	case "截取":
		return "文本"
	case "字数", "项数":
		return "整数"
	case "连接":
		return "文本"
	case "追加", "删除", "插入":
		return "空"
	case "列表":
		if len(v.Args) > 0 {
			return "列表〈" + d.推断类型(解标签(v.Args[0])) + "〉"
		}
		return "列表〈整数〉"
	case "数组":
		return "数组〈整数〉"
	case "可选":
		if len(v.Args) > 0 {
			if la, ok := v.Args[0].(*parse.LabeledArg); ok {
				return "可选〈" + d.推断类型(la.Value) + "〉"
			}
			return "可选〈" + d.推断类型(v.Args[0]) + "〉"
		}
		return "可选〈整数〉"
	case "成败":
		return "成败〈整数〉"
	}
	return ""
}

func 解标签(x parse.Expr) parse.Expr {
	if la, ok := x.(*parse.LabeledArg); ok {
		return la.Value
	}
	return x
}

// 推断字面类型 只按字面形态给类型。
func 推断字面类型(x parse.Expr, 变量 map[string]string) string {
	switch v := x.(type) {
	case *parse.BinaryExpr:
		左 := 推断字面类型(v.Left, 变量)
		右 := 推断字面类型(v.Right, 变量)
		if 左 == "小数" || 右 == "小数" {
			return "小数"
		}
		if 左 != "整数" && 左 != "文本" {
			return 左
		}
		if 右 != "整数" && 右 != "文本" {
			return 右
		}
		if 左 == "文本" {
			return "文本"
		}
		return "整数"

	case *parse.NumberLit:
		if v.IsFloat {
			return "小数"
		}
		return "整数"
	case *parse.CastExpr:
		// `转换〈小数〉【甲】` 的结果是小数，不是默认整数（R-SER-316）。
		return 基名(v.TypeName)
	case *parse.TextLit:
		return "文本"
	case *parse.CharLit:
		return "字符"
	case *parse.BoolLit:
		return "真假"
	case *parse.IdentRef:
		if t, ok := 变量[v.Name]; ok && t != "" {
			return t
		}
	case *parse.CallExpr:
		基 := 基名(v.Name)
		if (基 == "列表" || 基 == "数组") && len(v.Args) > 0 {
			return 基 + "〈" + 推断字面类型(v.Args[0], 变量) + "〉"
		}
	}
	return "整数"
}

func 基名(s string) string {
	s = strings.TrimSpace(s)
	// 类型引用常常整体带尖括号（`〈字典〉`、`〈列表〈键值对〉〉`），先剥一层。
	if strings.HasPrefix(s, "〈") && strings.HasSuffix(s, "〉") {
		s = strings.TrimSuffix(strings.TrimPrefix(s, "〈"), "〉")
	}
	if i := strings.Index(s, "〈"); i > 0 {
		return s[:i]
	}
	return s
}

var 算符表 = map[string]string{
	"加上": "add", "减去": "sub", "乘以": "mul", "除以": "div", "取余": "mod",
	"等于": "eq", "不等于": "ne", "大于": "gt", "小于": "lt", "不大于": "le", "不小于": "ge",
	"并且": "and", "或者": "or", "取反": "not", "负": "neg",
	"按位与": "band", "按位或": "bor", "按位异或": "bxor", "左移": "shl", "右移": "shr",
	"连接": "concat", "截取": "slice", "追加": "append", "删除": "remove", "插入": "insert",
	"字数": "len-text", "项数": "len-list",
}

func 算符名(中文 string) string {
	if v, ok := 算符表[中文]; ok {
		return v
	}
	return 中文
}

// ── 例段的编译期求值（§1.6.6「例段中的项必须是编译期可求值的」）──────────
//
// 手册把「纯函数调用」列进可求值集合，但各后端的例段渲染器只认字面量与
// 记录构造：C/Rust 直接跳过整条断言，LLVM/Go 靠自己的代码生成侥幸跑通。
// 与其让四个后端各写一份表达式解释器，不如在这里折叠成字面量——
// 这也是手册说的「编译期可求值」的字面意思（R-SER-350）。
//
// 只折叠能静态确定的形状：字面量、二元算术/比较、以及**函数体只有一条
// `返回 <expr>`** 的纯函数。其余原样保留，交给后端报「本目标暂不支持」。

// 纯函数 是函数体的静态摘要：一串「名 ← 表达式」局部赋值 + 一条返回。
// 只收形如 `x〈T〉记为 <expr>。… 返回 <expr>。` 的体——这就是纯函数在
// Serica 里能被静态判定的形态（R-SER-350）。
type 纯函数 struct {
	参数 []string
	局部 []步骤
	返回 parse.Expr
}

type 步骤 struct {
	名 string
	值 parse.Expr
}

// 收集纯函数 扫出所有「局部赋值 + 单条返回」形态的函数。
func 收集纯函数(art *parse.Article) map[string]纯函数 {
	出 := map[string]纯函数{}
	for _, sec := range art.Sections {
		f, ok := sec.(*parse.FunctionSection)
		if !ok || len(f.Body) == 0 {
			continue
		}
		r, ok := f.Body[len(f.Body)-1].(*parse.ReturnStmt)
		if !ok || r.Value == nil {
			continue // 没有尾返回：控制流不唯一，不算纯函数
		}
		名 := make([]string, 0, len(f.Params))
		for _, p := range f.Params {
			名 = append(名, p.Name)
		}
		var 局部 []步骤
		合格 := true
		for _, st := range f.Body[:len(f.Body)-1] {
			// 只收 `x 记为 <expr>`（Index 为空表示不是下标赋值）。其余语句
			// （输出、条件、循环、调用语句）一律判定为"不算纯函数"。
			a, ok := st.(*parse.AssignStmt)
			if !ok || a.Index != nil || a.Value == nil {
				合格 = false
				break
			}
			局部 = append(局部, 步骤{名: a.Target, 值: a.Value})
		}
		if !合格 {
			continue
		}
		出[f.Name] = 纯函数{参数: 名, 局部: 局部, 返回: r.Value}
	}
	return 出
}

// 折叠 尽力把表达式压成字面量；失败返回 (nil,false) 表示保持原样。
func 折叠(e parse.Expr, 表 map[string]纯函数, 深度 int) (parse.Expr, bool) {
	if e == nil || 深度 > 8 { // 防递归
		return nil, false
	}
	switch v := e.(type) {
	case *parse.NumberLit, *parse.TextLit, *parse.CharLit, *parse.BoolLit:
		return e, true
	case *parse.ParenExpr:
		return 折叠(v.Inner, 表, 深度+1)
	case *parse.BinaryExpr:
		左, ok1 := 折叠(v.Left, 表, 深度+1)
		右, ok2 := 折叠(v.Right, 表, 深度+1)
		if !ok1 || !ok2 {
			return nil, false
		}
		return 常量二元(v.Op, 左, 右)
	case *parse.CallExpr:
		f, ok := 表[v.Name]
		if !ok || len(f.参数) != len(v.Args) {
			return nil, false
		}
		实 := make([]parse.Expr, len(v.Args))
		for i, a := range v.Args {
			值, ok := 折叠(a, 表, 深度+1)
			if !ok {
				return nil, false
			}
			实[i] = 值
		}
		// 局部赋值按顺序求值，结果并进代入表
		名表 := f.参数
		值表 := 实
		for _, st := range f.局部 {
			体 := 代入(st.值, 名表, 值表)
			值, ok := 折叠(体, 表, 深度+1)
			if !ok {
				return nil, false
			}
			名表 = append(append([]string{}, 名表...), st.名)
			值表 = append(append([]parse.Expr{}, 值表...), 值)
		}
		return 折叠(代入(f.返回, 名表, 值表), 表, 深度+1)
	}
	return nil, false
}

// 代入 把标识符按参数表替换成实参表达式。
func 代入(e parse.Expr, 参数 []string, 实 []parse.Expr) parse.Expr {
	switch v := e.(type) {
	case *parse.IdentRef:
		for i, p := range 参数 {
			if p == v.Name && i < len(实) {
				return 实[i]
			}
		}
		return v
	case *parse.BinaryExpr:
		return &parse.BinaryExpr{Op: v.Op, Left: 代入(v.Left, 参数, 实), Right: 代入(v.Right, 参数, 实)}
	case *parse.ParenExpr:
		return &parse.ParenExpr{Inner: 代入(v.Inner, 参数, 实)}
	case *parse.CallExpr:
		新 := &parse.CallExpr{Name: v.Name}
		for _, a := range v.Args {
			新.Args = append(新.Args, 代入(a, 参数, 实))
		}
		return 新
	}
	return e
}

// 常量二元 对两个字面量做运算。整数溢出与除零一律不折叠——交给运行时。
func 常量二元(op string, 左, 右 parse.Expr) (parse.Expr, bool) {
	if 文本, ok := 左.(*parse.TextLit); ok {
		右文, ok := 右.(*parse.TextLit)
		if !ok {
			return nil, false
		}
		真假 := func(v bool) parse.Expr { return &parse.BoolLit{Value: v} }
		switch op {
		case "连接", "加上":
			return &parse.TextLit{Value: 文本.Value + 右文.Value}, true
		case "等于":
			return 真假(文本.Value == 右文.Value), true
		case "不等于":
			return 真假(文本.Value != 右文.Value), true
		case "大于":
			return 真假(文本.Value > 右文.Value), true
		case "小于":
			return 真假(文本.Value < 右文.Value), true
		case "不小于":
			return 真假(文本.Value >= 右文.Value), true
		case "不大于":
			return 真假(文本.Value <= 右文.Value), true
		}
	}
	if a, ok := 左.(*parse.NumberLit); ok {
		b, ok := 右.(*parse.NumberLit)
		if !ok {
			return nil, false
		}
		浮 := a.IsFloat || b.IsFloat
		if 浮 {
			x, e1 := strconv.ParseFloat(a.Value, 64)
			y, e2 := strconv.ParseFloat(b.Value, 64)
			if e1 != nil || e2 != nil {
				return nil, false
			}
			return 浮点运算(op, x, y)
		}
		x, e1 := strconv.ParseInt(a.Value, 10, 64)
		y, e2 := strconv.ParseInt(b.Value, 10, 64)
		if e1 != nil || e2 != nil {
			return nil, false
		}
		return 整数运算(op, x, y)
	}
	if a, ok := 左.(*parse.BoolLit); ok {
		b, ok := 右.(*parse.BoolLit)
		if !ok {
			return nil, false
		}
		switch op {
		case "并且":
			return &parse.BoolLit{Value: a.Value && b.Value}, true
		case "或者":
			return &parse.BoolLit{Value: a.Value || b.Value}, true
		case "等于":
			return &parse.BoolLit{Value: a.Value == b.Value}, true
		case "不等于":
			return &parse.BoolLit{Value: a.Value != b.Value}, true
		}
	}
	return nil, false
}

func 整数运算(op string, x, y int64) (parse.Expr, bool) {
	字面 := func(v int64) parse.Expr { return &parse.NumberLit{Value: strconv.FormatInt(v, 10)} }
	真假 := func(v bool) parse.Expr { return &parse.BoolLit{Value: v} }
	switch op {
	case "加上":
		return 字面(x + y), true
	case "减去":
		return 字面(x - y), true
	case "乘以":
		return 字面(x * y), true
	case "除以":
		if y == 0 {
			return nil, false
		}
		return 字面(x / y), true
	case "取余":
		if y == 0 {
			return nil, false
		}
		return 字面(x % y), true
	case "等于":
		return 真假(x == y), true
	case "不等于":
		return 真假(x != y), true
	case "大于":
		return 真假(x > y), true
	case "小于":
		return 真假(x < y), true
	case "不小于":
		return 真假(x >= y), true
	case "不大于":
		return 真假(x <= y), true
	}
	return nil, false
}

func 浮点运算(op string, x, y float64) (parse.Expr, bool) {
	字面 := func(v float64) parse.Expr {
		return &parse.NumberLit{Value: strconv.FormatFloat(v, 'g', -1, 64), IsFloat: true}
	}
	真假 := func(v bool) parse.Expr { return &parse.BoolLit{Value: v} }
	switch op {
	case "加上":
		return 字面(x + y), true
	case "减去":
		return 字面(x - y), true
	case "乘以":
		return 字面(x * y), true
	case "除以":
		if y == 0 {
			return nil, false
		}
		return 字面(x / y), true
	case "等于":
		return 真假(x == y), true
	case "不等于":
		return 真假(x != y), true
	case "大于":
		return 真假(x > y), true
	case "小于":
		return 真假(x < y), true
	case "不小于":
		return 真假(x >= y), true
	case "不大于":
		return 真假(x <= y), true
	}
	return nil, false
}
