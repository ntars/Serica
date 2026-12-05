package sir

import (
	"fmt"
	"sort"

	"serica/seed/lex"
)

// 内置名集：`.sir` 里落成 ASCII 拼音的内置函数（追加→zhui_jia 等）不是用户名字。
var 内置集 = map[string]bool{}

func init() {
	for _, w := range lex.BuiltinNames() {
		// 内置名在 .sir 里保留中文原名（lower 不拼音化），两种形态都登记，
		// 兼容 C/Python/JS/Go 前端转换出来的拼音名。
		内置集[w] = true
		内置集[Name(w)] = true
	}
	for _, w := range lex.WordList() {
		内置集[Name(w)] = true
	}
	// 带标签类型的运行时构造（§1.8.2.2）：lower 把 可选/联合/成败 的构造降成
	// 这些 rt_ 调用，函数体里的校验会把它当成用户写的名字，必须登记成内置
	for _, w := range []string{
		"rt_opt_make", "rt_opt_make_f", "rt_opt_make_s", "rt_opt_tag", "rt_opt_val",
		"rt_opt_val_f", "rt_opt_val_s", "rt_opt_checked_val", "rt_opt_checked_val_f",
		"rt_opt_checked_val_s",
	} {
		内置集[w] = true
	}
}

// Validate 校验 `.sir` 的结构与类型引用（手册 T-M3-03：坏 `.sir` 必须被拒）。
func Validate(n *Node) []Error {
	if n == nil || n.IsAtom() {
		return []Error{{Line: 位置行(n), Message: "顶层必须是 (module serica-v1 …) 列表"}}
	}
	if n.Head() != "module" {
		return []Error{{Line: 位置行(n), Message: fmt.Sprintf("顶层头必须是「module」，实得「%s」", n.Head())}}
	}
	if n.At(1) == nil || n.At(1).Atom != "serica-v1" {
		return []Error{{Line: 位置行(n), Message: "模块版本必须是「serica-v1」（§2.3）"}}
	}

	var 错误 []Error
	var 版本, 档案 bool
	类型名 := map[string]bool{}
	全局名 := map[string]bool{}
	// `常数：` 声明的名字在整个模块内可见（手册 §1.9：篇级名），
	// 必须在遍历函数体之前就进作用域——否则规则段里的 `循环：只要结果大于上限。`
	// 会报「名字未定义：上限」，而 SIR 里 const 子句确实排在 func 之后（R-SER-206）
	for _, 子 := range n.List[2:] {
		if 子.Head() == "const" && 子.At(1) != nil {
			全局名[子.At(1).Atom] = true
		}
	}
	for _, 子 := range n.List[2:] {
		switch 子.Head() {
		case "version":
			版本 = true
		case "profile":
			档案 = true
		case "type":
			if 子.At(1) == nil || 子.At(1).IsAtom() == false {
				错误 = append(错误, Error{Line: 位置行(子), Message: "type 子句缺少类型名"})
				continue
			}
			类型名[子.At(1).Atom] = true
		}
	}
	if !版本 {
		错误 = append(错误, Error{Line: 2, Message: "缺少 (version \"…\") 子句"})
	}
	if !档案 {
		错误 = append(错误, Error{Line: 2, Message: "缺少 (profile …) 子句"})
	}

	// 先登记全部函数名，递归与互递归都能解析
	函数名 := map[string]bool{}
	for _, 子 := range n.List[2:] {
		if 子.Head() == "func" || 子.Head() == "generic" {
			if f := 子.At(1); f != nil {
				函数名[f.Atom] = true
			}
		}
	}
	// 例段（`example`）与顶层 `expect` 的表达式里可以出现函数调用与记录构造，
	// 所以作用域必须是「全局 + 函数名 + 类型名」三合一。以前只给 全局名，
	// 于是 `例：结果记为加倍【5】。` 报「名字未定义：jia_u500d」，
	// 而同一句写在规则段里却没事（校验函数体时这三张表都合了）（R-SER-349）。
	例段作用域 := func() map[string]bool {
		m := map[string]bool{}
		for k := range 全局名 {
			m[k] = true
		}
		for k := range 函数名 {
			m[k] = true
		}
		for k := range 类型名 {
			m[k] = true
		}
		return m
	}
	// 顶层重名（函数与类型共享同一命名空间）
	已见 := map[string]bool{}
	for _, 子 := range n.List[2:] {
		switch 子.Head() {
		case "type", "func", "generic", "const", "global":
			if nm := 子.At(1); nm != nil {
				if 已见[nm.Atom] {
					错误 = append(错误, Error{Line: 位置行(nm), Message: fmt.Sprintf("顶层名字重复：「%s」", nm.Atom)})
				}
				已见[nm.Atom] = true
			}
		}
	}
	for _, 子 := range n.List[2:] {
		switch 子.Head() {
		case "type":
			错误 = append(错误, 校验类型(子, 类型名)...)
		case "func", "generic":
			错误 = append(错误, 校验函数(子, 类型名, 函数名, 全局名)...)
		case "expect":
			// 例段的期望值（§1.6.6）：emit 层拿来比对，SIR 层只校验表达式
			if len(子.List) >= 3 {
				错误 = append(错误, 校验表达式(子.List[2], 例段作用域())...)
			}
		case "output":
			// `输出：` 段的名字清单，只为 emit 层的例段断言服务（§1.6.6）
		case "const":
			错误 = append(错误, 校验常量(子)...)
		case "global":
			if len(子.List) < 3 {
				错误 = append(错误, Error{Line: 位置行(子), Message: "global 子句缺名字或类型"})
				continue
			}
			if !类型已知(子.At(2), 类型名) {
				错误 = append(错误, Error{Line: 位置行(子), Message: fmt.Sprintf("类型引用缺失：「%s」未定义", 类型文本(子.At(2)))})
			}
			全局名[子.At(1).Atom] = true
		case "chan-decl":
			// `通道：名〈容量〉。`（§1.11.5）：名字进全局名表，容量必须是整数常量
			if len(子.List) < 3 {
				错误 = append(错误, Error{Line: 位置行(子), Message: "chan-decl 子句缺名字或容量"})
				continue
			}
			if 名 := 子.At(1); 名 != nil {
				全局名[名.Atom] = true
				已见[名.Atom] = true
			}
		case "asm":
			// `系统：` 段在篇级时这里会出现 asm 子句。汇编内容按原文照搬（S-017），
			// 校验只保证结构合法，不对内容做语法检查。
		case "version", "profile", "name":
		case "example":
			if 体 := 子.At(1); 体 != nil && 体.Head() == "body" {
				错误 = append(错误, 校验体(体, 例段作用域(), 类型名)...)
			}
		default:
			错误 = append(错误, Error{Line: 位置行(子), Message: fmt.Sprintf("未知顶层子句「%s」（§2.3 只允许 type/const/func/generic）", 子.Head())})
		}
	}
	return 错误
}

func 位置行(n *Node) int {
	if n == nil {
		return 0
	}
	return n.Line
}

func 校验类型(n *Node, 类型名 map[string]bool) []Error {
	var 错误 []Error
	if n.At(1) == nil {
		return []Error{{Line: 位置行(n), Message: "type 子句缺少类型名"}}
	}
	体 := n.At(2)
	if 体 == nil {
		return []Error{{Line: 位置行(n), Message: fmt.Sprintf("类型「%s」缺少定义体", n.At(1).Atom)}}
	}
	switch 体.Head() {
	case "record":
		for _, f := range 体.List[1:] {
			if f.Head() != "field" {
				错误 = append(错误, Error{Line: 位置行(f), Message: fmt.Sprintf("record 里只允许 field 子句，实得「%s」", f.Head())})
				continue
			}
			if f.At(1) == nil || f.At(2) == nil {
				错误 = append(错误, Error{Line: 位置行(f), Message: "field 子句需要「字段名 类型」"})
				continue
			}
			if !类型已知(f.At(2), 类型名) {
				错误 = append(错误, Error{Line: 位置行(f), Message: fmt.Sprintf("类型引用缺失：「%s」未定义", 类型文本(f.At(2)))})
			}
		}
	case "enum", "union":
		// enum 成员是原子名；union 成员是 (member 名 类型)，类型在第三位（R-SER-136）
		if 体.Head() == "union" {
			for _, m := range 体.List[1:] {
				if m.IsAtom() {
					continue
				}
				类 := m.At(2)
				if 类 != nil && !类型已知(类, 类型名) {
					错误 = append(错误, Error{Line: 位置行(m), Message: fmt.Sprintf("类型引用缺失：「%s」未定义", 类型文本(类))})
				}
			}
			break
		}
		for _, m := range 体.List[1:] {
			if m.IsAtom() {
				continue
			}
			if m.At(1) != nil && !类型已知(m.At(1), 类型名) {
				错误 = append(错误, Error{Line: 位置行(m), Message: fmt.Sprintf("类型引用缺失：「%s」未定义", 类型文本(m.At(1)))})
			}
		}
	default:
		错误 = append(错误, Error{Line: 位置行(体), Message: fmt.Sprintf("类型定义体只允许 record/enum/union，实得「%s」", 体.Head())})
	}
	return 错误
}

func 校验常量(n *Node) []Error {
	if n.At(1) == nil || n.At(2) == nil || n.At(3) == nil {
		return []Error{{Line: 位置行(n), Message: "const 子句需要「名字 类型 值」"}}
	}
	return nil
}

func 拷贝布尔(m map[string]bool) map[string]bool {
	出 := make(map[string]bool, len(m))
	for k := range m {
		出[k] = true
	}
	return 出
}

func 校验函数(n *Node, 类型名 map[string]bool, 函数名 map[string]bool, 全局 map[string]bool) []Error {
	var 错误 []Error
	名 := ""
	if n.At(1) != nil {
		名 = n.At(1).Atom
	}
	if 名 == "" {
		return []Error{{Line: 位置行(n), Message: fmt.Sprintf("%s 子句缺少函数名", n.Head())}}
	}
	// 泛型的类型参数在本函数内是已知类型
	本类型 := map[string]bool{}
	for k := range 类型名 {
		本类型[k] = true
	}
	var 参数, 结果, 体 *Node
	for _, 子 := range n.List[2:] {
		switch 子.Head() {
		case "params":
			参数 = 子
		case "result":
			结果 = 子
		case "body":
			体 = 子
		case "type-params":
			for _, tp := range 子.List[1:] {
				if tp.IsAtom() {
					本类型[tp.Atom] = true
				} else if tp.At(0) != nil {
					本类型[tp.At(0).Atom] = true
				}
			}
		default:
			错误 = append(错误, Error{Line: 位置行(子), Message: fmt.Sprintf("函数「%s」里出现未知子句「%s」", 名, 子.Head())})
		}
	}
	if 参数 == nil {
		错误 = append(错误, Error{Line: 位置行(n), Message: fmt.Sprintf("函数「%s」缺少 (params …)", 名)})
	}
	if 结果 == nil {
		错误 = append(错误, Error{Line: 位置行(n), Message: fmt.Sprintf("函数「%s」缺少 (result T)", 名)})
	}
	if 体 == nil {
		return append(错误, Error{Line: 位置行(n), Message: fmt.Sprintf("函数「%s」缺少 (body …)", 名)})
	}

	// 变量在定义前使用 → 拒绝；函数名先入作用域（允许递归）
	已定义 := map[string]bool{}
	for k := range 函数名 {
		已定义[k] = true
	}
	for k := range 全局 {
		已定义[k] = true
	}
	// 记录/联合名在构造位置充当构造器（`(call 记录名 (labeled 字段 值)…)`），算已定义。
	for k := range 类型名 {
		已定义[k] = true
	}
	if 参数 != nil {
		for _, p := range 参数.List[1:] {
			if p.At(0) != nil {
				已定义[p.At(0).Atom] = true
			}
			if p.At(1) != nil && !类型已知(p.At(1), 本类型) {
				错误 = append(错误, Error{Line: 位置行(p), Message: fmt.Sprintf("类型引用缺失：「%s」未定义", 类型文本(p.At(1)))})
			}
		}
	}
	if 结果 != nil && 结果.At(1) != nil && !类型已知(结果.At(1), 本类型) {
		错误 = append(错误, Error{Line: 位置行(结果), Message: fmt.Sprintf("类型引用缺失：「%s」未定义", 类型文本(结果.At(1)))})
	}
	错误 = append(错误, 校验体(体, 已定义, 本类型)...)
	return 错误
}

// 校验体 检查语句序列：let 必须先声明后使用，类型引用必须已知。
func 校验体(体 *Node, 已定义 map[string]bool, 类型名 map[string]bool) []Error {
	var 错误 []Error
	for _, st := range 体.List[1:] {
		switch st.Head() {
		case "let":
			if st.At(1) == nil {
				错误 = append(错误, Error{Line: 位置行(st), Message: "let 缺少变量名"})
				continue
			}
			if st.At(2) != nil && !类型已知(st.At(2), 类型名) {
				错误 = append(错误, Error{Line: 位置行(st), Message: fmt.Sprintf("类型引用缺失：「%s」未定义", 类型文本(st.At(2)))})
			}
			已定义[st.At(1).Atom] = true
		case "interrupt":
			// §1.15.1 中断安装：编号是表达式，处理函数是名字
			if st.At(1) != nil {
				错误 = append(错误, 校验表达式(st.At(1), 已定义)...)
			}
			continue
		case "fence":
			// §1.15 内存屏障：无操作数
			continue
		case "inline":
			// §1.15 强制内联：参数是函数名，不是值表达式
			continue
		case "inline-asm":
			// §1.15 汇编段：整段是原样输出的文本，没有子语句可校验。
			continue
		case "setptr":
			// §1.15 解引用写：目标是表达式（地址），不是名字
			if st.At(1) != nil {
				错误 = append(错误, 校验表达式(st.At(1), 已定义)...)
			}
			if st.At(2) != nil {
				错误 = append(错误, 校验表达式(st.At(2), 已定义)...)
			}
			continue
		case "set", "set-index":
			// set-index 的目标可以是表达式（记录字段里的列表），交给表达式校验
			if st.At(1) != nil && st.At(1).Atom == "" {
				错误 = append(错误, 校验表达式(st.At(1), 已定义)...)
				for i := 2; i < len(st.List); i++ {
					错误 = append(错误, 校验表达式(st.List[i], 已定义)...)
				}
				continue
			}
			if st.At(1) != nil && !已定义[st.At(1).Atom] {
				错误 = append(错误, Error{Line: 位置行(st), Message: fmt.Sprintf("名字未定义：「%s」在 let 之前被写", st.At(1).Atom)})
			}
		case "return", "throw":
			if st.At(1) != nil {
				错误 = append(错误, 校验表达式(st.At(1), 已定义)...)
			}
		case "if":
			if st.At(1) != nil {
				错误 = append(错误, 校验表达式(st.At(1), 已定义)...)
			}
			for _, b := range st.List[2:] {
				if b.Head() == "then" || b.Head() == "else" {
					错误 = append(错误, 校验体(b, 已定义, 类型名)...)
				}
			}
		case "loop":
			if st.At(1) != nil {
				错误 = append(错误, 校验表达式(st.At(1), 已定义)...)
			}
			for _, b := range st.List[2:] {
				if b.Head() == "body" {
					错误 = append(错误, 校验体(b, 已定义, 类型名)...)
				}
			}
		case "body":
			错误 = append(错误, 校验体(st, 已定义, 类型名)...)
		case "call":
			if st.At(1) != nil {
				错误 = append(错误, 校验表达式(st.At(1), 已定义)...)
			}
			for _, a := range st.List[2:] {
				错误 = append(错误, 校验表达式(a, 已定义)...)
			}
		case "try", "parallel", "asm":
			for _, b := range st.List[1:] {
				if b.Head() == "body" || b.Head() == "catch" || b.Head() == "finally" {
					错误 = append(错误, 校验体(b, 已定义, 类型名)...)
				}
			}
		case "match":
			if st.At(1) != nil {
				错误 = append(错误, 校验表达式(st.At(1), 已定义)...)
			}
			for _, b := range st.List[2:] {
				if b.Head() == "case" || b.Head() == "else" {
					for _, c := range b.List[1:] {
						if c.Head() == "body" {
							错误 = append(错误, 校验体(c, 已定义, 类型名)...)
						}
					}
				}
			}
		case "abort":
			if st.At(1) != nil {
				错误 = append(错误, 校验表达式(st.At(1), 已定义)...)
			}
		case "break", "continue", "return-unit", "print", "lock", "unlock",
			"chan-send", "chan-receive", "atomic-加", "atomic-换", "index":
		case "set-field":
			// (set-field 名 字段 值)：名字与值要查，字段名是记录字段标识符
			if len(st.List) >= 2 {
				错误 = append(错误, 校验表达式(st.List[1], 已定义)...)
			}
			if len(st.List) >= 4 {
				错误 = append(错误, 校验表达式(st.List[3], 已定义)...)
			}
		case "expect":
			// 例段的期望值（§1.6.6）：只校验右值表达式
			if len(st.List) >= 3 {
				错误 = append(错误, 校验表达式(st.List[2], 已定义)...)
			}
		case "unsupported":
		default:
			错误 = append(错误, Error{Line: 位置行(st), Message: fmt.Sprintf("未知语句「%s」", st.Head())})
		}
	}
	return 错误
}

func 校验表达式(x *Node, 已定义 map[string]bool) []Error {
	if x == nil || x.IsAtom() {
		if x != nil && x.IsAtom() && !x.Str && 是名字(x.Atom) && !已定义[x.Atom] && !内置集[x.Atom] {
			return []Error{{Line: 位置行(x), Message: fmt.Sprintf("名字未定义：「%s」", x.Atom)}}
		}
		return nil
	}
	// 运算符、容器操作与转换目标都是原子，不是名字引用
	跳过 := map[int]bool{}
	switch x.Head() {
	case "binary":
		跳过[1] = true
	case "unary":
		跳过[1] = true
	case "collection":
		跳过[1] = true
	case "cast":
		跳过[2] = true
	case "labeled":
		// 记录/联合构造的字段名不是变量引用
		跳过[1] = true
	case "address", "deref", "field":
		// field 的第二个子是字段名
		if x.Head() == "field" {
			跳过[2] = true
		}
	}
	var 错误 []Error
	for i, 子 := range x.List[1:] {
		if 跳过[i+1] {
			continue
		}
		错误 = append(错误, 校验表达式(子, 已定义)...)
	}
	return 错误
}

// 是名字 判断原子是否是标识符（非数字、非 true/false/unit）。
func 是名字(s string) bool {
	if s == "" {
		return false
	}
	if s == "true" || s == "false" || s == "unit" {
		return false
	}
	if s[0] == '\'' {
		return false
	}
	if _, ok := Number(s); ok {
		return false
	}
	c := s[0]
	if c >= '0' && c <= '9' {
		return false
	}
	return true
}

// 类型已知 判断类型节点是否是基本类型、已定义类型或容器类型。
func 类型已知(t *Node, 类型名 map[string]bool) bool {
	if t == nil {
		return false
	}
	if t.IsAtom() {
		switch t.Atom {
		case "Int64", "Nat64", "Float64", "Bool", "Char", "Text", "Unit", "Never":
			return true
		}
		return 类型名[t.Atom]
	}
	switch t.Head() {
	case "list", "array", "ptr", "opt", "result", "weak", "mut":
		return t.At(1) != nil && 类型已知(t.At(1), 类型名)
	}
	return false
}

func 类型文本(t *Node) string {
	if t == nil {
		return "?"
	}
	if t.IsAtom() {
		return t.Atom
	}
	return "(" + t.Head() + " …)"
}

// 排序键 让输出稳定（用于测试对比）。
func 排序键(n *Node) string {
	if n == nil {
		return ""
	}
	if n.IsAtom() {
		return n.Atom
	}
	keys := make([]string, 0, len(n.List))
	for _, 子 := range n.List {
		keys = append(keys, 排序键(子))
	}
	sort.Strings(keys)
	return "(" + join(keys, " ") + ")"
}

func join(xs []string, sep string) string {
	出 := ""
	for i, x := range xs {
		if i > 0 {
			出 += sep
		}
		出 += x
	}
	return 出
}
