// 三个目标语言的渲染器：把三地址程序写成 Go / C / Rust 源码（T-M5-01..03）。
package emit

import (
	"fmt"
	"strings"

	"serica/seed/sir"
)

// ---------- 公共 ----------

type 渲染 struct {
	程   *程序
	b   strings.Builder
	缩   int
	语言  string
	全局集 map[string]bool // 全局名查表（全() 里做 env. 前缀替换，线性扫描对大局太慢）
}

func (r *渲染) 行(s string) {
	r.b.WriteString(strings.Repeat("    ", r.缩))
	r.b.WriteString(s)
	r.b.WriteString("\n")
}

func (r *渲染) 空行() { r.b.WriteString("\n") }

// 分号 C 需要语句分号，Go/Rust 不需要。
func (r *渲染) 分号() string {
	if r.语言 == "c" {
		return ";"
	}
	return ""
}

func (r *渲染) 类型(t string) string {
	switch r.语言 {
	case "go":
		return goType(t)
	case "c":
		return cType(t)
	default:
		return rustType(t)
	}
}

func goType(t string) string {
	switch t {
	case "Int64", "Nat64", "Char", "整数", "正整数", "字符":
		return "int64"
	case "Float64", "小数":
		return "float64"
	case "Bool", "真假":
		return "bool"
	case "Text", "文本":
		return "string"
	case "Unit", "空":
		return ""
	}
	if strings.HasPrefix(t, "(list") || t == "list" {
		return "*LList"
	}
	return t
}

func cType(t string) string {
	switch t {
	case "Int64", "Nat64", "Char", "整数", "正整数", "字符":
		return "long long"
	case "Float64", "小数":
		return "double"
	case "Bool", "真假":
		return "int"
	case "Text", "文本":
		return "SText*"
	case "Unit", "空":
		return "void"
	}
	if strings.HasPrefix(t, "(list") || t == "list" {
		return "SList*"
	}
	return "struct " + t
}

func rustType(t string) string {
	switch t {
	case "Int64", "Nat64", "Char", "整数", "正整数", "字符":
		return "i64"
	case "Float64", "小数":
		return "f64"
	case "Bool", "真假":
		return "bool"
	case "Text", "文本":
		return "String"
	case "Unit", "空":
		return ""
	}
	if strings.HasPrefix(t, "(list") || t == "list" {
		return "LList"
	}
	return t
}

func (r *渲染) 转字面(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range []byte(s) {
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				b.WriteString(fmt.Sprintf(`\x%02x`, c))
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// 表达式块 把一条指令的值写成当前语言的表达式。
func (r *渲染) 值(条 指令) (string, bool) {
	switch 条.K {
	case "bin":
		a, b := 条.P[0], 条.P[1]
		switch 条.B {
		case "mod":
			return fmt.Sprintf("%s %% %s", a, b), true
		}
		return fmt.Sprintf("%s %s %s", a, 算符[条.B], b), true
	case "cmp":
		a, b := 条.P[0], 条.P[1]
		if len(条.P) == 1 {
			switch 条.B {
			case "not":
				return "!" + a, true
			}
			return a, true
		}
		switch 条.B {
		case "teq":
			if r.语言 == "c" {
				return fmt.Sprintf("rt_text_eq(%s, %s)", a, b), true
			}
			return fmt.Sprintf("%s == %s", a, b), true
		case "tne":
			if r.语言 == "c" {
				return fmt.Sprintf("!rt_text_eq(%s, %s)", a, b), true
			}
			return fmt.Sprintf("%s != %s", a, b), true
		case "and":
			return fmt.Sprintf("%s && %s", a, b), true
		case "or":
			return fmt.Sprintf("%s || %s", a, b), true
		}
		return fmt.Sprintf("%s %s %s", a, 算符[条.B], b), true
	}
	return "", false
}

var 算符 = map[string]string{
	"add": "+", "sub": "-", "mul": "*", "div": "/", "neg": "-",
	"eq": "==", "ne": "!=", "gt": ">", "lt": "<", "ge": ">=", "le": "<=",
	"shl": "<<", "shr": ">>", "band": "&", "bor": "|", "bxor": "^",
}

// ---------- 函数体 ----------

func (r *渲染) 函数签名(f *函数程序) string {
	参数 := make([]string, 0, len(f.参数))
	for _, p := range f.参数 {
		参数 = append(参数, p.名+" "+r.类型(p.类型))
	}
	结 := r.类型(f.结果)
	switch r.语言 {
	case "go":
		if 结 == "" {
			return fmt.Sprintf("func %s(%s) {", f.名, strings.Join(参数, ", "))
		}
		return fmt.Sprintf("func %s(%s) %s {", f.名, strings.Join(参数, ", "), 结)
	case "c":
		结 = cType(f.结果)
		return fmt.Sprintf("%s %s(%s) {", 结, f.名, 参数字符串C(f.参数))
	default:
		参 := 参数字符串Rust(f)
		if len(r.程.全局) > 0 {
			if 参 == "" {
				参 = "env: &mut Env"
			} else {
				参 = "env: &mut Env, " + 参
			}
		}
		if 结 == "" {
			return fmt.Sprintf("fn %s(%s) {", f.名, 参)
		}
		return fmt.Sprintf("fn %s(%s) -> %s {", f.名, 参, 结)
	}
}

func 参数字符串C(ps []字段) string {
	if len(ps) == 0 {
		return "void"
	}
	var 段 []string
	for _, p := range ps {
		段 = append(段, cType(p.类型)+" "+p.名)
	}
	return strings.Join(段, ", ")
}

func 参数字符串Rust(f *函数程序) string {
	var 段 []string
	for _, p := range f.参数 {
		段 = append(段, p.名+": "+rustType(p.类型))
	}
	return strings.Join(段, ", ")
}

// 全 把全局名替换成 env.名（Rust 目标把模块级变量收进 Env 结构体）。
func (r *渲染) 全(s string) string {
	if s == "" || len(r.程.全局) == 0 {
		return s
	}
	var b strings.Builder
	i := 0
	for i < len(s) {
		c := s[i]
		if 是标识符字符(c) || (c >= '0' && c <= '9') {
			j := i
			for j < len(s) && (是标识符字符(s[j]) || (s[j] >= '0' && s[j] <= '9')) && s[j] != ')' && s[j] != ']' {
				j++
			}
			if j == i {
				// 「)」「]」这类字符不算标识符首，原样输出并前进，否则会死循环
				b.WriteByte(c)
				i++
				continue
			}
			词 := s[i:j]
			if r.全局集 == nil {
				r.全局集 = make(map[string]bool, len(r.程.全局))
				for _, g := range r.程.全局 {
					r.全局集[g.名] = true
				}
			}
			if r.全局集[词] {
				词 = "env." + 词
			}
			b.WriteString(词)
			i = j
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func (r *渲染) 发指令(条 指令) {
	if r.语言 == "rust" && len(r.程.全局) > 0 {
		条.B = r.全(条.B)
		条.C = r.全(条.C)
		for i := range 条.P {
			条.P[i] = r.全(条.P[i])
		}
		switch 条.K {
		case "assign", "ret", "printtext", "printi64", "printf64", "printlit", "throw":
			条.A = r.全(条.A)
		}
	}
	switch 条.K {
	case "bin", "cmp":
		if 表达, ok := r.值(条); ok {
			if r.语言 == "rust" && rustType(条.T) == "f64" {
				表达 = 浮化(表达)
			}
			r.发声明(指令{K: "decl", A: 条.A, B: 表达, T: 条.T})
		}
	case "textlit":
		r.发声明(指令{K: "decl", A: 条.A, B: r.转字面(条.B), T: "Text"})
	case "cast":
		r.发声明(指令{K: "decl", A: 条.A, B: r.转换达(条.T, 条.C, 条.B), T: 条.C})
	case "decl":
		r.发声明(条)
	case "assign":
		r.发赋值(条)
	case "if":
		if r.语言 == "c" {
			r.行("if (" + 条.A + ") {")
		} else {
			r.行("if " + 条.A + " {")
		}
		r.缩++
	case "else":
		r.缩--
		r.行("} else {")
		r.缩++
	case "endif":
		r.缩--
		r.行("}")
	case "loop":
		switch r.语言 {
		case "c":
			r.行("for (;;) {")
		case "go":
			r.行("for {")
		default:
			r.行("loop {")
		}
		r.缩++
	case "loopcheck":
		if r.语言 == "c" {
			r.行("if (!(" + 条.A + ")) { break; }")
		} else {
			r.行("if !(" + 条.A + ") { break" + r.分号() + " }")
		}
	case "loopend":
		r.缩--
		r.行("}")
	case "break":
		r.行("break" + r.分号())
	case "continue":
		r.行("continue" + r.分号())
	case "ret":
		值 := 条.A
		// 布尔返回值不能直接写 0/1（Go/Rust 的 bool 不是整数）
		if strings.Contains(条.T, "Bool") || strings.Contains(条.T, "真假") {
			if 值 == "0" && r.语言 != "c" {
				值 = "false"
			} else if 值 == "1" && r.语言 != "c" {
				值 = "true"
			}
		}
		if r.语言 == "rust" {
			if rustType(条.T) == "String" {
				if len(值) >= 2 && 值[0] == '"' {
					值 += ".to_string()"
				} else {
					值 += ".clone()"
				}
			}
			r.行("return " + 值 + ";")
			return
		}
		r.行("return " + 值 + r.分号())
	case "retunit":
		if r.类型(条.T) == "" {
			r.行("return" + r.分号())
			return
		}
		r.行("return " + 零字面(r.语言, 条.T) + r.分号())
	case "throw":
		if r.语言 == "rust" {
			r.行("rt_panic(&" + 条.A + ");")
			return
		}
		r.行("rt_panic(" + 条.A + ")" + r.分号())
	case "printtext":
		r.行("rt_print_text(" + 条.A + ")" + r.分号())
	case "printi64":
		r.行("rt_print_i64(" + 条.A + ")" + r.分号())
	case "printf64":
		r.行("rt_print_f64(" + 条.A + ")" + r.分号())
	case "printlit":
		r.行("rt_print_lit(" + 条.A + ")" + r.分号())
	case "call":
		r.发调用(条)
	}
}

func 零字面(语言, t string) string {
	switch 语言 {
	case "go":
		switch goType(t) {
		case "":
			return "0"
		case "int64":
			return "0"
		case "float64":
			return "0.0"
		case "bool":
			return "false"
		case "string":
			return `""`
		case "*LList":
			return "rt_new_list()"
		}
	case "c":
		switch cType(t) {
		case "long long":
			return "0"
		case "double":
			return "0.0"
		case "int":
			return "0"
		case "SText*":
			return "rt_empty_text()"
		case "SList*":
			return "rt_new_list()"
		}
	case "rust":
		switch rustType(t) {
		case "i64":
			return "0"
		case "f64":
			return "0.0"
		case "bool":
			return "false"
		case "String":
			return "String::new()"
		case "LList":
			return "LList::new()"
		}
	}
	return ""
}

func (r *渲染) 发声明(条 指令) {
	local := 条.T
	if local == "字段" {
		r.行(条.A + " = " + 条.B + ";")
		return
	}
	if 条.B == "record" {
		switch r.语言 {
		case "go":
			r.行(fmt.Sprintf("var %s %s", 条.A, 条.T))
		case "c":
			r.行(fmt.Sprintf("struct %s %s;", 条.T, 条.A))
		default:
			r.行(fmt.Sprintf("let mut %s: %s = %s::default();", 条.A, 条.T, 条.T))
		}
		return
	}
	if 条.B == "field" {
		switch r.语言 {
		case "c":
			r.行(fmt.Sprintf("%s %s = %s;", cType(条.T), 条.A, 条.C))
		case "go":
			r.行(fmt.Sprintf("%s := %s", 条.A, 条.C))
		default:
			r.行(fmt.Sprintf("let mut %s: %s = %s;", 条.A, rustType(条.T), rustClone(条.T, 条.C)))
		}
		return
	}
	值 := 条.B
	if 值 == `"` {
		值 = 零字面(r.语言, 条.T)
	} else if 值 == "nil" {
		值 = 零字面(r.语言, 条.T)
	}
	if len(条.P) == 0 && 值 == "" {
		值 = 零字面(r.语言, 条.T)
	}
	switch r.语言 {
	case "go":
		vt := goType(条.T)
		if vt == "" {
			r.行(fmt.Sprintf("%s := %s", 条.A, 值))
			return
		}
		r.行(fmt.Sprintf("var %s %s = %s", 条.A, vt, 值))
		r.行("_ = " + 条.A) // 生成的变量可能只用于写入，避免 Go 的「声明未使用」
	case "c":
		r.行(fmt.Sprintf("%s %s = %s;", cType(条.T), 条.A, c值(条.T, 值)))
	default:
		if rustType(条.T) == "" {
			r.行(fmt.Sprintf("let mut %s = %s;", 条.A, 值))
			return
		}
		r.行(fmt.Sprintf("let mut %s: %s = %s;", 条.A, rustType(条.T), rustClone(条.T, rust值(条.T, 值))))
	}
}

// rustClone 非 Copy 类型取值后补 clone，避免移动出借用。
func rustClone(t, v string) string {
	switch rustType(t) {
	case "String", "LList":
		return v + ".clone()"
	case "i64", "f64", "bool", "":
		return v
	}
	return v + ".clone()"
}

// 浮化 把表达式里的整数字面量改成浮点字面量（Rust 不做隐式数值转换）。
func 浮化(s string) string {
	var b strings.Builder
	i := 0
	for i < len(s) {
		c := s[i]
		if c >= '0' && c <= '9' && (i == 0 || !(是标识符字符(s[i-1]))) {
			// 注意：数字串的第一位若跟在标识符字符后面，整段数字要原样抄过去，
			// 否则下一轮会把「96」的「6」当成新的整数字面量（u96f6 → u96.0f6）。
			j := i
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			if j < len(s) && s[j] == '.' {
				// 已有小数点：整数与小数部分一起吞掉，否则 0.5 会被二次浮化成 0.5.0
				j++
				for j < len(s) && s[j] >= '0' && s[j] <= '9' {
					j++
				}
				b.WriteString(s[i:j])
				i = j
				continue
			}
			b.WriteString(s[i:j] + ".0")
			i = j
			continue
		}
		if c >= '0' && c <= '9' {
			// 这个数字串跟在标识符字符后面，整段原样保留
			j := i
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			b.WriteString(s[i:j])
			i = j
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

// 是标识符字符 判断字符是否属于标识符（数字紧跟其后时不做浮点化）。
func 是标识符字符(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') || c == ')' || c == ']'
}

// rust值 给 Rust 的文本值自动加 to_string()。
func rust值(t, v string) string {
	if rustType(t) != "String" {
		return v
	}
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		return v + ".to_string()"
	}
	return v
}

// c值 给 C 的文本值自动加 rt_text_lit 包装。
func c值(t, v string) string {
	if cType(t) != "SText*" {
		return v
	}
	if len(v) >= 2 && v[0] == '"' {
		return "rt_text_lit(" + v + ")"
	}
	return v
}

func (r *渲染) 发赋值(条 指令) {
	if 条.T == "字段" {
		r.行(条.A + " = " + 条.B + ";")
		return
	}
	switch r.语言 {
	case "c":
		值 := 条.B
		if 条.T != "" {
			值 = c值(条.T, 值)
		}
		r.行(fmt.Sprintf("%s = %s;", 条.A, 值))
	default:
		值 := 条.B
		if r.语言 == "rust" {
			if 条.T != "" {
				值 = rustClone(条.T, rust值(条.T, 值))
			} else {
				值 = rustClone("", 值)
			}
		} else if 条.T != "" {
			值 = rust值(条.T, 值)
		}
		r.行(fmt.Sprintf("%s = %s;", 条.A, 值))
	}
}

// rust克隆参 给裸标识符实参加 clone，避免移动语义把调用方的值搬走。
func rust克隆参(v string) string {
	if v == "" {
		return v
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !(c == '_' || c == '.' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return v
		}
	}
	return v + ".clone()"
}

// 分隔 把参数列表拼成 ", a, b" 形式（用于前置 env）。
func 分隔(参 []string) string {
	if len(参) == 0 {
		return ""
	}
	return ", " + strings.Join(参, ", ")
}

// rust实参 给 Rust 运行时函数补上引用/可变引用参数。
func rust实参(名 string, 参 []string) []string {
	出 := make([]string, len(参))
	copy(出, 参)
	switch 名 {
	case "rt_push", "rt_remove", "rt_insert", "rt_set":
		if len(出) > 0 {
			出[0] = "&mut " + 出[0]
		}
	case "rt_len", "rt_get", "rt_text_len", "rt_slice":
		if len(出) > 0 {
			出[0] = "&" + 出[0]
		}
	case "rt_concat", "rt_text_eq":
		for i := range 出 {
			出[i] = "&" + 出[i]
		}
	case "rt_print_text", "rt_print_textln":
		if len(出) > 0 {
			出[0] = "&" + 出[0]
		}
	}
	return 出
}

func (r *渲染) 发调用(条 指令) {
	if r.语言 == "rust" && !strings.HasPrefix(条.B, "rt_") {
		for i := range 条.P {
			条.P[i] = rust克隆参(条.P[i])
		}
	}
	实参 := strings.Join(条.P, ", ")
	if r.语言 == "rust" && len(r.程.全局) > 0 && !strings.HasPrefix(条.B, "rt_") {
		实参 = "env" + 分隔(条.P)
	} else if r.语言 == "rust" && strings.HasPrefix(条.B, "rt_") {
		实参 = strings.Join(rust实参(条.B, 条.P), ", ")
	}
	if 条.B == "rt_push" && len(条.P) >= 2 {
		if r.语言 == "rust" {
			r.行(fmt.Sprintf("rt_push(&mut %s, %s);", 条.P[0], 条.P[1]))
			return
		}
		r.行(fmt.Sprintf("rt_push(%s, %s)%s", 条.P[0], 条.P[1], r.分号()))
		return
	}
	结 := r.类型(条.T)
	if 条.A == "" || 结 == "" {
		if r.语言 == "c" {
			r.行(fmt.Sprintf("%s(%s);", 条.B, 实参))
			return
		}
		if r.语言 == "rust" {
			r.行(fmt.Sprintf("%s(%s);", 条.B, 实参))
			return
		}
		r.行(fmt.Sprintf("%s(%s)", 条.B, 实参))
		return
	}
	switch r.语言 {
	case "go":
		r.行(fmt.Sprintf("%s := %s(%s)", 条.A, 条.B, 实参))
	case "c":
		r.行(fmt.Sprintf("%s %s = %s(%s);", cType(条.T), 条.A, 条.B, 实参))
	default:
		r.行(fmt.Sprintf("let mut %s: %s = %s(%s);", 条.A, rustType(条.T), 条.B, 实参))
	}
}

// ---------- 模块 ----------

func 渲染Go(p *程序) string {
	r := &渲染{程: p, 语言: "go"}
	r.行("// 由 Serica 编译器生成（目标：Go）")
	r.行("package main")
	r.空行()
	r.b.WriteString(go运行时代码)
	r.空行()
	for _, t := range 记录序(p) {
		r.行(fmt.Sprintf("type %s struct {", t))
		r.缩++
		for _, f := range p.记录[t] {
			r.行(f.名 + " " + goType(f.类型))
		}
		r.缩--
		r.行("}")
		r.空行()
	}
	var 列表全局 []string
	for _, g := range p.全局 {
		t := goType(g.类型)
		if t == "" {
			t = "int64"
		}
		if strings.Contains(g.类型, "list") {
			列表全局 = append(列表全局, g.名)
		}
		r.行(fmt.Sprintf("var %s %s", g.名, t))
	}
	r.空行()
	for _, f := range p.函数 {
		r.发函数Go(f)
	}
	r.发主程序Go(列表全局)
	return r.b.String()
}

func (r *渲染) 发函数Go(f *函数程序) {
	r.b.WriteString("\n")
	r.行(r.函数签名(f))
	r.缩++
	for _, p := range f.参数 {
		r.行("_ = " + p.名)
	}
	r.发函数体(f)
	r.缩--
	r.行("}")
}

func (r *渲染) 发函数体(f *函数程序) {
	for _, 条 := range f.指令 {
		r.发指令(条)
	}
}

func (r *渲染) 发主程序Go(列表全局 []string) {
	r.b.WriteString("\nfunc main() {\n")
	r.缩++
	p := r.程
	for _, 名 := range 列表全局 {
		r.行(fmt.Sprintf("%s = rt_new_list()", 名))
	}
	for _, 例 := range 例子集(p) {
		r.行("{")
		r.缩++
		值 := map[string]string{}
		var 声明 []string
		for _, st := range 例 {
			if len(st.List) < 4 || st.List[0].Atom != "let" {
				continue
			}
			名 := st.List[1].Atom
			t := 类型串(st.List[2])
			表, _ := 例值(r.程, st.List[3])
			值[名] = 表
			声明 = append(声明, fmt.Sprintf("var %s %s = %s", 名, goType(t), 表))
		}
		for _, 行 := range 声明 {
			r.行(行)
		}
		实参 := make([]string, 0, len(p.规则.参数))
		for _, 参 := range p.规则.参数 {
			if _, ok := 值[参.名]; ok {
				实参 = append(实参, 参.名)
			} else {
				实参 = append(实参, 零字面("go", 参.类型))
			}
		}
		结果 := p.规则.结果
		if goType(结果) == "" {
			r.行(fmt.Sprintf("rule(%s)", strings.Join(实参, ", ")))
		} else {
			r.行(fmt.Sprintf("r := rule(%s)", strings.Join(实参, ", ")))
			switch goType(结果) {
			case "int64":
				r.行("rt_print_i64(r)")
			case "float64":
				r.行("rt_print_f64(r)")
			case "bool":
				r.行("rt_print_bool(r)")
			case "string":
				r.行("rt_print_textln(r)")
			}
		}
		r.缩--
		r.行("}")
	}
	r.缩--
	r.行("}")
}

// 字面值 把 .sir 字面量转成目标语言的源码（仅示例实参用，按 Go 语法；C/Rust 复用时做替换）。
// 例值 把例段右值写成目标语言表达式（记录构造按字段名展开）。
func 例值(p *程序, n *sir.Node) (string, bool) {
	if n != nil && len(n.List) >= 2 && n.List[0].Atom == "call" {
		if _, ok := p.记录[n.List[1].Atom]; ok {
			var 段 []string
			for _, 参 := range n.List[2:] {
				if len(参.List) >= 3 && 参.List[0].Atom == "labeled" {
					v, _ := 例值(p, 参.List[len(参.List)-1])
					段 = append(段, 参.List[1].Atom+": "+v)
				}
			}
			return n.List[1].Atom + "{" + strings.Join(段, ", ") + "}", true
		}
	}
	return 字面值(n)
}

func 字面值(n *sir.Node) (string, bool) {
	if n == nil {
		return "0", false
	}
	if n.Str {
		var b strings.Builder
		b.WriteByte('"')
		for _, c := range []byte(n.Atom) {
			switch c {
			case '"':
				b.WriteString(`\"`)
			case '\\':
				b.WriteString(`\\`)
			case '\n':
				b.WriteString(`\n`)
			default:
				if c < 0x20 {
					b.WriteString(fmt.Sprintf(`\x%02x`, c))
				} else {
					b.WriteByte(c)
				}
			}
		}
		b.WriteByte('"')
		return b.String(), true
	}
	if n.Atom != "" {
		if 是整数(n.Atom) {
			return n.Atom, false
		}
		return n.Atom, false
	}
	if len(n.List) >= 2 && n.List[0].Atom == "list-literal" {
		var 段 []string
		for _, e := range n.List[1:] {
			v, _ := 字面值(e)
			段 = append(段, v)
		}
		return "rt_list_of([]int64{" + strings.Join(段, ", ") + "})", true
	}
	if len(n.List) >= 2 && n.List[0].Atom == "nil" {
		return "rt_new_list()", true
	}
	return "0", false
}

func 记录序(p *程序) []string {
	出 := make([]string, 0, len(p.记录))
	for k := range p.记录 {
		出 = append(出, k)
	}
	sortStrings(出)
	return 出
}

// 转换达 生成「源类型 → 目标类型」的表达式文本。
func (r *渲染) 转换达(源, 目, 值 string) string {
	if 源 == 目 {
		return 值
	}
	switch r.语言 {
	case "go":
		switch {
		case 目 == "Text" && 源 == "Int64":
			return "rt_text_from_i64(" + 值 + ")"
		case 目 == "Text" && 源 == "Float64":
			return "rt_text_from_f64(" + 值 + ")"
		case 目 == "Text" && 源 == "Bool":
			return "rt_text_from_bool(" + 值 + ")"
		case 目 == "Int64" && 源 == "Text":
			return "rt_text_to_i64(" + 值 + ")"
		case 目 == "Float64" && 源 == "Text":
			return "rt_text_to_f64(" + 值 + ")"
		case 目 == "Float64" && 源 == "Int64":
			return "float64(" + 值 + ")"
		case 目 == "Int64" && 源 == "Float64":
			return "int64(" + 值 + ")"
		case 目 == "Bool" && 源 == "Int64":
			return "(" + 值 + " != 0)"
		case 目 == "Int64" && 源 == "Bool":
			return "rt_bool_i64(" + 值 + ")"
		}
	case "c":
		switch {
		case 目 == "Text" && 源 == "Int64":
			return "rt_text_from_i64(" + 值 + ")"
		case 目 == "Text" && 源 == "Float64":
			return "rt_text_from_f64(" + 值 + ")"
		case 目 == "Text" && 源 == "Bool":
			return "rt_text_from_bool((long long)(" + 值 + "))"
		case 目 == "Int64" && 源 == "Text":
			return "rt_text_to_i64(" + 值 + ")"
		case 目 == "Float64" && 源 == "Text":
			return "rt_text_to_f64(" + 值 + ")"
		case 目 == "Float64" && 源 == "Int64":
			return "((double)(" + 值 + "))"
		case 目 == "Int64" && 源 == "Float64":
			return "((long long)(" + 值 + "))"
		case 目 == "Bool" && 源 == "Int64":
			return "(" + 值 + " != 0)"
		case 目 == "Int64" && 源 == "Bool":
			return "((long long)(" + 值 + "))"
		}
	default:
		switch {
		case 目 == "Text" && 源 == "Int64":
			return "rt_text_from_i64(" + 值 + ")"
		case 目 == "Text" && 源 == "Float64":
			return "rt_text_from_f64(" + 值 + ")"
		case 目 == "Text" && 源 == "Bool":
			return "rt_text_from_bool(" + 值 + ")"
		case 目 == "Int64" && 源 == "Text":
			return "rt_text_to_i64(&" + 值 + ")"
		case 目 == "Float64" && 源 == "Text":
			return "rt_text_to_f64(&" + 值 + ")"
		case 目 == "Float64" && 源 == "Int64":
			return "(" + 值 + " as f64)"
		case 目 == "Int64" && 源 == "Float64":
			return "(" + 值 + " as i64)"
		case 目 == "Bool" && 源 == "Int64":
			return "(" + 值 + " != 0)"
		case 目 == "Int64" && 源 == "Bool":
			return "(" + 值 + " as i64)"
		}
	}
	return 值
}
