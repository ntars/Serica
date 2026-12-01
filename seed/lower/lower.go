package lower

import (
	"fmt"
	"sort"
	"strings"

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
	记录字段 map[string]map[string]string
	联合成员 map[string]map[string]string
	别名表   map[string]string
	输入表   map[string]string // 规则输入名 → 类型
	输入序   []string
	全局变   map[string]bool
}

// Lower 是入口：Article → module 节点。
func Lower(art *parse.Article) *sir.Node {
	d := &降级{名表: map[string]string{}, 已用: map[string]bool{}, 类型: map[string]string{}, 变量: map[string]string{},
		函数结果: map[string]string{}, 函数参数: map[string][]string{},
		通用结果: map[string]string{}, 通用参数: map[string][]string{}, 通用类型: map[string][]string{},
		记录字段: map[string]map[string]string{}, 联合成员: map[string]map[string]string{},
		别名表: map[string]string{}, 输入表: map[string]string{}}
	d.全局变 = map[string]bool{}
	d.收集签名(art)
	// 设定段声明的名字是全局变量：函数体里的首次赋值必须降成 set（写全局），
	// 不能降成 let（新建局部）——否则被提升成独立函数的分支读不到。
	for _, sec := range art.Sections {
		if ss, ok := sec.(*parse.SetSection); ok {
			for _, e := range ss.Entries {
				d.全局变[e.Name] = true
				型 := e.TypeRef
				if 型 == "" {
					型 = "整数"
				}
				d.变量[e.Name] = 型
			}
		}
	}
	模块 := []*sir.Node{
		sir.A("module"), sir.A("serica-v1"),
		sir.L(sir.A("version"), sir.A("0.1.0")),
		sir.L(sir.A("profile"), sir.A("std")),
		sir.L(sir.A("name"), sir.A(d.名(art.Name))),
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
			if len(v.Entries) > 0 {
				d.类型[v.Entries[0].Name] = d.名(v.Entries[0].Name)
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
		case *parse.SystemSection:
			模块 = append(模块, sir.L(sir.A("asm"),
				sir.L(append([]*sir.Node{sir.A("body")}, d.语句组(v.Body)...)...)))
		}
	}

	return sir.L(模块...)
}

// 名 把中文名翻成稳定的 ASCII 名（同名复用）。
func (d *降级) 名(中文 string) string {
	if 中文 == "" {
		return "x"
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
	for _, 前缀 := range []string{"列表", "数组", "指针", "可选", "成败", "弱引用", "易变"} {
		if strings.HasPrefix(t, 前缀+"〈") {
			内 := strings.TrimSuffix(strings.TrimPrefix(t, 前缀+"〈"), "〉")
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

func (d *降级) 类型别名(v *parse.TypeSection) []*sir.Node {
	var 出 []*sir.Node
	for _, e := range v.Entries {
		if e.BaseType == "" {
			continue
		}
		出 = append(出, sir.L(sir.A("type"), sir.A(d.名(e.Name)), sir.L(sir.A("alias"), d.类型名(e.BaseType))))
	}
	return 出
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
	return sir.L(
		sir.A("generic"), sir.A(d.名(v.Name)),
		sir.L(tp...),
		d.参数(v.Params),
		sir.L(sir.A("result"), d.类型名(v.ResultType)),
		sir.L(append([]*sir.Node{sir.A("body")}, d.语句组(v.Body)...)...),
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
	if 输出名 != "" && 结果 != "空" {
		体 = append(体, sir.L(sir.A("return"), sir.A(d.名(输出名))))
	} else if len(art.Sections) > 0 {
		// 输出段包含索引表达式（如「甲的第1项」），降级为求值后返回
		for _, s := range art.Sections {
			if os, ok := s.(*parse.OutputSection); ok && len(os.Values) > 0 {
				if idx, ok := os.Values[0].(*parse.IndexExpr); ok {
					列表名 := d.名(idx.Target.(*parse.IdentRef).Name)
					下标 := d.表达式(idx.Index)
					体 = append(体, sir.L(sir.A("index"), sir.A(列表名), 下标))
				}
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
			类型 := d.推断类型(v.Value)
			d.变量[v.Target] = 类型
			return []*sir.Node{sir.L(sir.A("let"), sir.A(名),
				d.类型名(类型), d.表达式(v.Value))}
		}
		return []*sir.Node{sir.L(sir.A("set"), sir.A(名), d.表达式(v.Value))}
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
		return []*sir.Node{sir.L(sir.A("throw"), d.表达式(v.Value))}
	case *parse.CallStmt:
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
		if v.Value == nil {
			return []*sir.Node{sir.L(sir.A("chan-"+v.Op), sir.A(d.名(v.Ch)))}
		}
		return []*sir.Node{sir.L(sir.A("chan-"+v.Op), sir.A(d.名(v.Ch)), d.表达式(v.Value))}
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
		for _, c := range v.Cases {
			项 = append(项, sir.L(sir.A("case"), d.表达式(c.Pattern),
				sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(c.Body, 已定义)...)...)))
		}
		if v.Fallback != nil {
			项 = append(项, sir.L(sir.A("else"),
				sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Fallback.Body, 已定义)...)...)))
		}
		return []*sir.Node{sir.L(项...)}
	case *parse.TrySection:
		项 := []*sir.Node{sir.A("try"),
			sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Body, 已定义)...)...)}
		if v.Catch != nil {
			项 = append(项, sir.L(sir.A("catch"),
				sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Catch.Body, 已定义)...)...)))
		}
		if v.Finally != nil {
			项 = append(项, sir.L(sir.A("finally"),
				sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Finally.Body, 已定义)...)...)))
		}
		return []*sir.Node{sir.L(项...)}
	case *parse.ParallelSection:
		return []*sir.Node{sir.L(sir.A("parallel"),
			sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Body, 已定义)...)...))}
	case *parse.SystemSection:
		return []*sir.Node{sir.L(sir.A("asm"),
			sir.L(append([]*sir.Node{sir.A("body")}, d.语句组在(v.Body, 已定义)...)...))}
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
		return sir.A(v.Value)
	case *parse.TextLit:
		return sir.S(v.Value)
	case *parse.CharLit:
		return sir.A(fmt.Sprintf("'%c'", v.Value))
	case *parse.BoolLit:
		if v.Value {
			return sir.A("true")
		}
		return sir.A("false")
	case *parse.NullLit:
		return sir.A("unit")
	case *parse.IdentRef:
		return sir.A(d.名(v.Name))
	case *parse.ParenExpr:
		return d.表达式(v.Inner)
	case *parse.IndexExpr:
		return sir.L(sir.A("index"), d.表达式(v.Target), d.表达式(v.Index))
	case *parse.FieldExpr:
		return sir.L(sir.A("field"), d.表达式(v.Target), sir.A(d.名(v.Field)))
	case *parse.EnumMemberExpr:
		return sir.L(sir.A("enum-member"), sir.A(d.名(v.EnumName)), sir.A(d.名(v.Member)))
	case *parse.LabeledArg:
		return sir.L(sir.A("labeled"), sir.A(d.名(v.Label)), d.表达式(v.Value))
	case *parse.CallExpr:
		基 := 基名(v.Name)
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
		return sir.L(sir.A("array-literal"), d.类型名(v.TypeName), d.表达式(v.Len))
	case *parse.AllocExpr:
		if v.Size == nil {
			return sir.L(sir.A("alloc"), d.类型名(v.TypeName))
		}
		return sir.L(sir.A("alloc"), d.类型名(v.TypeName), d.表达式(v.Size))
	}
	return sir.L(sir.A("unsupported"), sir.A("表达式"))
}

// 推断类型 在没写类型标注时给出 `.sir` 里需要的类型名（查得到变量就用它的声明类型）。
func (d *降级) 推断类型(x parse.Expr) string {
	switch v := x.(type) {
	case *parse.IdentRef:
		if t, ok := d.变量[v.Name]; ok && t != "" {
			return t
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
	case *parse.IndexExpr:
		t := d.推断类型(v.Target)
		if strings.HasPrefix(t, "列表〈") && strings.HasSuffix(t, "〉") {
			return strings.TrimSuffix(strings.TrimPrefix(t, "列表〈"), "〉")
		}
		if strings.HasPrefix(t, "数组〈") {
			if k := strings.LastIndex(t, "〉"); k > 0 {
				return strings.TrimSuffix(strings.TrimPrefix(t[:k], "数组〈"), "〉")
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
				d.记录字段[e.Name] = 字段
			}
		case *parse.UnionSection:
			if len(v.Entries) == 0 {
				continue
			}
			成员 := map[string]string{}
			for _, m := range v.Entries {
				成员[m.Name] = m.TypeRef
			}
			d.联合成员[v.Entries[0].Name] = 成员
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
func (d *降级) 例体(body []parse.Statement) []*sir.Node {
	var 出 []*sir.Node
	for _, st := range body {
		as, ok := st.(*parse.AssignStmt)
		if !ok || as.Index != nil {
			continue
		}
		if _, 是输入 := d.输入表[as.Target]; !是输入 {
			continue
		}
		出 = append(出, sir.L(sir.A("let"), sir.A(d.名(as.Target)),
			d.类型名(d.输入表[as.Target]), d.表达式(as.Value)))
	}
	return 出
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
		// 类型参数按实参位置替换（简单单态化：取第一个能对上的实参类型）
		映射 := map[string]string{}
		声明 := d.通用参数[基]
		for i, tp := range d.通用类型[基] {
			for k := i; k < len(声明) && k < len(v.Args); k++ {
				if 基名(声明[k]) == tp {
					映射[tp] = d.推断类型(解标签(v.Args[k]))
					break
				}
			}
			if _, ok := 映射[tp]; !ok {
				for k := 0; k < len(v.Args); k++ {
					if t := d.推断类型(解标签(v.Args[k])); t != "" {
						映射[tp] = t
						break
					}
				}
			}
		}
		if t, ok := 映射[基名(r)]; ok {
			return t
		}
		return r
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
