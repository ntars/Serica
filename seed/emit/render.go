// 三个目标语言的渲染器：把三地址程序写成 Go / C / Rust 源码（T-M5-01..03）。
package emit

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"serica/seed/sir"
)

// ---------- 公共 ----------

type 渲染 struct {
	程       *程序
	b       strings.Builder
	缩       int
	语言      string
	全局集     map[string]bool   // 全局名查表（全() 里做 env. 前缀替换，线性扫描对大局太慢）
	当前形参    map[string]bool   // 正在渲染的函数的形参名：形参是裸名，不能加 env.（R-SER-341）
	数组元素    map[string]string // C 目标：数组变量 → 元素类型串（文本字面量要包一层）
	数组长     map[string]string // 数组变量 → 长度串（C 的定长数组结构体不带 n，越界检查要用）
	变量类型    map[string]string // 变量 → 类型串，供数组取值/赋值判断元素类型
	枚举集     map[string]bool   // 枚举类型名：一律当整数表示（§1.8.2）
	标签      []string          // 已打开的 `尝试` 段跳转标签（C/Go 的 goto 目标、Rust 的 break 标签）
	预声明     map[string]bool   // 已在 `尝试` 段外声明过的局部名（块内只赋值）
	并发组     []string          // 已打开的并行段 WaitGroup 名（Go 目标）
	chanSeq int               // Rust 通道收发的临时名序号
	并发深度    int
	重定向     *strings.Builder  // 非空时 r.行 写这里（并行任务体临时缓冲）
	任务体     []string          // 本轮并行段收集到的任务体源码
	任务中     bool              // 正在渲染并行任务体（C 的 return 要写 return NULL）
	保存缩     int               // 任务体渲染前的缩进，渲染完要还回去
	尾       strings.Builder   // 并行任务函数定义，追加到文件末尾（C/Rust）
	锁名      map[string]string // 锁名 → 目标语言里的 ASCII 标识符（C 不接受中文标识符）
	env名    string            // Rust 并行任务体里的环境名（默认 env，任务里换成 e）
	并行有效    []bool            // Rust：本轮并行段是否真开了 thread::scope（无全局量时不开）
	保存env名  string            // 任务体渲染前的 env名，渲染完还回去
}

// Warnings 收集发射阶段的降级提示，由 CLI 打到 stderr（不静默丢弃任何段）。
// 中文标识符在 Go 里不导出（不是 Unicode 大写首字母），跨包必须用拉丁名。
var Warnings []string

func (r *渲染) 行(s string) {
	w := &r.b
	if r.重定向 != nil {
		// 并行任务体先渲染到临时缓冲，等 par_end 再拼成独立函数（C/Rust 要真线程）
		w = r.重定向
	}
	w.WriteString(strings.Repeat("    ", r.缩))
	w.WriteString(s)
	w.WriteString("\n")
}

func (r *渲染) 空行() { r.b.WriteString("\n") }

// 分号 C 与 Rust 的语句必须带分号，Go 由换行自动收束（R-SER-119）。
// Rust 的 `return x` 与函数调用语句少了分号会变成「表达式位置」而编译失败。
func (r *渲染) 分号() string {
	switch r.语言 {
	case "c", "rust":
		return ";"
	}
	return ""
}

func (r *渲染) 类型(t string) string {
	// 枚举一律用整数表示（§1.8.2）：成员是整数常量，不做标签联合
	if r.枚举集[t] {
		switch r.语言 {
		case "go":
			return "int64"
		case "c":
			return "long long"
		}
		return "i64"
	}
	switch r.语言 {
	case "go":
		return goType(t)
	case "c":
		return cType(t)
	default:
		return rustType(t)
	}
}

// 是带标签类型 判断类型是不是「可选/联合/成败」——三者在后端都是同一个 SOpt 结构体。
func 是带标签类型(t string) bool {
	t = strings.TrimSpace(t)
	if strings.HasPrefix(t, "(opt ") || strings.HasPrefix(t, "(result ") {
		return true
	}
	return strings.HasPrefix(t, "可选") || strings.HasPrefix(t, "成败") || strings.HasPrefix(t, "联合")
}

// 包装内部 从 `(opt T)` / `(result T)` 取出内部类型 T（§1.8.2.2 / R-SER-137）。
func 包装内部(t string) (string, bool) {
	for _, 头 := range []string{"(opt ", "(result "} {
		if strings.HasPrefix(t, 头) && strings.HasSuffix(t, ")") {
			return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(t, 头), ")")), true
		}
	}
	return "", false
}

// 数组形状 从类型串 `(array Int64 3)` 拆出元素类型与长度（§1.8.2.1）。
func 数组形状(t string) (元素 string, 长 string, ok bool) {
	t = strings.TrimSpace(t)
	if !strings.HasPrefix(t, "(array") {
		return "", "", false
	}
	内 := strings.TrimSuffix(strings.TrimPrefix(t, "(array"), ")")
	部 := strings.Fields(内)
	if len(部) == 1 {
		return 部[0], "", true
	}
	if len(部) >= 2 {
		return 部[0], 部[len(部)-1], true
	}
	return "", "", false
}

func goType(t string) string {
	// §1.15 易变〈T〉：值表示不变（R-SER-365）
	if 内, ok := 单参型(t, "mut"); ok {
		return goType(内)
	}
	// §1.15 系统层指针 `(ptr T)`：Go 里就是 *T（R-SER-360）
	if strings.HasPrefix(t, "(ptr ") && strings.HasSuffix(t, ")") {
		return "*" + goType(strings.TrimSuffix(strings.TrimPrefix(t, "(ptr "), ")"))
	}
	// 带标签类型用 struct 表示（§1.8.2.2 / R-SER-198），不再拆成内部类型
	if strings.HasPrefix(t, "(opt ") || strings.HasPrefix(t, "(result ") {
		return "SOpt"
	}
	// 弱引用（§1.10.3「不增计数」）：当可空指针，四个后端都不插 retain。
	// 不能落到末尾兜底原样返回 `(weak T)`——那不是任何目标语言的合法类型（R-SER-333）。
	if strings.HasPrefix(strings.TrimSpace(t), "(weak ") && strings.HasSuffix(strings.TrimSpace(t), ")") {
		// 弱引用（§1.10.3「不增计数」）：值表示与内部类型同一份，
		// 只是 ARC 侧不插 retain/release。故直接映射到内部类型——
		// 映射成指针会要求赋值处插取址，而降级层没有 addr 节点（R-SER-333）。
		内 := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(t), "(weak "), ")"))
		return goType(内)
	}
	if 内, ok := 包装内部(t); ok {
		return goType(内)
	}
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
	if 槽 := 列表槽型(t); 槽 != "" {
		switch 槽 {
		case "Float64":
			return "*LFList"
		case "Text":
			return "*LTList"
		case "Bool":
			return "*LBList"
		case "Record":
			return "*LRList"
		}
		return "*LList"
	}
	if 元, 长, ok := 数组形状(t); ok && 长 != "" {
		return "[" + 长 + "]" + goType(元)
	}
	return t
}

func cType(t string) string {
	// §1.15 易变〈T〉：值表示不变（R-SER-365）
	if 内, ok := 单参型(t, "mut"); ok {
		return cType(内)
	}
	// §1.15 系统层指针 `(ptr T)`：C 里就是 T*（R-SER-360）
	if strings.HasPrefix(strings.TrimSpace(t), "(ptr ") && strings.HasSuffix(strings.TrimSpace(t), ")") {
		return cType(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(t), "(ptr "), ")")) + " *"
	}
	if strings.HasPrefix(strings.TrimSpace(t), "(opt ") || strings.HasPrefix(strings.TrimSpace(t), "(result ") {
		return "SOpt"
	}
	// 弱引用（§1.10.3）：可空指针，不增计数（R-SER-333）。
	if strings.HasPrefix(strings.TrimSpace(t), "(weak ") && strings.HasSuffix(strings.TrimSpace(t), ")") {
		// 同上：弱引用与内部类型同一份值表示（R-SER-333）。
		内 := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(t), "(weak "), ")"))
		return cType(内)
	}
	if 内, ok := 包装内部(t); ok {
		return cType(内)
	}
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
	if 槽 := 列表槽型(t); 槽 != "" {
		switch 槽 {
		case "Float64":
			return "SFList*"
		case "Text":
			return "STList*"
		case "Bool":
			return "SBList*"
		case "Record":
			return "SRList*"
		}
		return "SList*"
	}
	if 元, 长, ok := 数组形状(t); ok && 长 != "" {
		return c数组名(元, 长)
	}
	return "struct " + t
}

// c数组名 C 里数组不是可赋值的值类型，必须包一层 struct 才有值语义（§1.10.1）。
func c数组名(元素, 长 string) string {
	前缀 := strings.NewReplacer(" ", "_", "(", "", ")", "", "*", "p").Replace(cType(元素))
	return "SArr_" + 前缀 + "_" + 长
}

func rustType(t string) string {
	// §1.15 易变〈T〉：值表示不变（R-SER-365）
	if 内, ok := 单参型(t, "mut"); ok {
		return rustType(内)
	}
	// §1.15 系统层指针 `(ptr T)`：Rust 里是 *mut T（R-SER-360）
	if strings.HasPrefix(strings.TrimSpace(t), "(ptr ") && strings.HasSuffix(strings.TrimSpace(t), ")") {
		return "*mut " + rustType(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(t), "(ptr "), ")"))
	}
	if strings.HasPrefix(strings.TrimSpace(t), "(opt ") || strings.HasPrefix(strings.TrimSpace(t), "(result ") {
		return "SOpt"
	}
	// 弱引用（§1.10.3）：裸指针，不增计数，不参与 Rc 循环（R-SER-333）。
	if strings.HasPrefix(strings.TrimSpace(t), "(weak ") && strings.HasSuffix(strings.TrimSpace(t), ")") {
		// 同上：弱引用与内部类型同一份值表示（R-SER-333）。
		内 := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(t), "(weak "), ")"))
		return rustType(内)
	}
	if 内, ok := 包装内部(t); ok {
		return rustType(内)
	}
	switch t {
	case "Int64", "Nat64", "Char", "整数", "正整数", "字符":
		return "i64"
	case "Float64", "小数":
		return "f64"
	case "Bool", "真假":
		return "i64" // 布尔列表元素存为 int64 (0/1)，与整数列表复用槽位
	case "Text", "文本":
		return "String"
	case "Unit", "空":
		return ""
	}
	if 槽 := 列表槽型(t); 槽 != "" {
		switch 槽 {
		case "Float64":
			return "LFList"
		case "Text":
			return "LTList"
		case "Bool":
			return "LBList"
		case "Record":
			return "LRList"
		}
		return "LList"
	}
	if 元, 长, ok := 数组形状(t); ok && 长 != "" {
		return "[" + rustType(元) + "; " + 长 + "]"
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
		// 一元运算符（取反 / 负）也走 bin，只有 P[0]：必须先判长度再取 P[1]（R-SER-124）
		if len(条.P) < 2 {
			switch 条.B {
			case "not", "bnot", "取反":
				// 按位取反：Go 用 ^、Rust 用 !、C 用 ~（R-SER-130）
				switch r.语言 {
				case "go":
					return "^" + 条.P[0], true
				case "rust":
					return "!" + 条.P[0], true
				}
				return "~" + 条.P[0], true
			case "neg":
				return "-" + 条.P[0], true
			}
			if len(条.P) == 1 {
				return 条.P[0], true
			}
			return "0", true
		}
		a, b := 条.P[0], 条.P[1]
		switch 条.B {
		case "mod":
			if (r.语言 == "go" || r.语言 == "rust" || r.语言 == "c") && goType(条.T) == "int64" {
				return fmt.Sprintf("rt_imod(%s, %s)", a, b), true
			}
			return fmt.Sprintf("%s %% %s", a, b), true
		}
		if 条.B == "bnot" {
			// 按位取反的符号三语言不同：Go 用 ^、Rust 用 !、C 用 ~（R-SER-130）
			switch r.语言 {
			case "go":
				return "^" + a, true
			case "rust":
				return "!" + a, true
			}
			return "~" + a, true
		}
		// 手册 §1.7：结果超出「整数」范围要抛「整数溢出」。四后端都要走 runtime 包装：
		// 既是检查，也把常量表达式变成函数调用——否则 Go/Rust 会在编译期
		// 就把「最大值加上1」判成常量溢出，直接编译失败（R-SER-191）
		if (r.语言 == "go" || r.语言 == "rust" || r.语言 == "c") && (条.B == "add" || 条.B == "sub" || 条.B == "mul" || 条.B == "div") && goType(条.T) == "int64" {
			return fmt.Sprintf("rt_i%s(%s, %s)", 条.B, a, b), true
		}
		return fmt.Sprintf("%s %s %s", a, 算符[条.B], b), true
	case "cmp":
		// 单操作数的 cmp（not）只有 P[0]：必须先判长度再取 P[1]，否则编译器自己 panic（R-SER-124）
		a := 条.P[0]
		if len(条.P) == 1 {
			switch 条.B {
			case "not":
				return "!" + a, true
			}
			return a, true
		}
		b := 条.P[1]
		// `false` 在公共表达式层被降成裸 `0`（LLVM 的 i1 表示），可 Go/Rust 的
		// 强类型不接受 `bool == 0`。按对侧的声明类型把 0/1 换成 false/true
		// （R-SER-357）。C 用 0 合法，不动。
		// 0/1 字面量 ↔ 布尔字面量：Rust 的强类型在两个方向都可能崩——
		//  1) `bool == 0`：Go/Rust 把 0/1 换成 false/true（R-SER-357）
		//  2) `i64 = (t1 == 0)`：比较结果声明成 i64 而表达式得是 bool，Rust 把右侧
		//     字面量换掉，让 `t1 == false` 仍是 bool 又能按 `== 0` 的语义对拍（R-SER-426）
		换 := func(名, 字 string) string {
			// rust 的 条.P 已被 全() 加了 `env.` 前缀，查类型要还原
			裸 := strings.TrimPrefix(名, "env.")
			声明 := r.类型of(裸)
			if 声明 == "Bool" {
				switch 字 {
				case "0":
					return "false"
				case "1":
					return "true"
				}
				return 字
			}
			if 声明 == "Int64" && r.语言 == "rust" && 是纯整数(字) {
				switch 字 {
				case "0":
					return "false"
				case "1":
					return "true"
				}
			}
			return 字
		}
		条.P[0] = 换(b, 条.P[0])
		条.P[1] = 换(a, 条.P[1])
		a, b = 条.P[0], 条.P[1]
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
		case "tgt", "tlt", "tge", "tle":
			// 文本大小比较：C 走字典序运行时，Go/Rust 的字符串比较本身就是字典序（R-SER-145）
			if r.语言 == "c" {
				符 := map[string]string{"tgt": ">", "tlt": "<", "tge": ">=", "tle": "<="}[条.B]
				return fmt.Sprintf("rt_text_cmp(%s, %s) %s 0", a, b, 符), true
			}
			return fmt.Sprintf("%s %s %s", a, map[string]string{"tgt": ">", "tlt": "<", "tge": ">=", "tle": "<="}[条.B], b), true
		case "and":
			return fmt.Sprintf("%s && %s", a, b), true
		case "or":
			return fmt.Sprintf("%s || %s", a, b), true
		}
		return fmt.Sprintf("%s %s %s", a, 算符[条.B], b), true
	}
	return "", false
}

// 条件 把常量真值映射成目标语言的布尔字面量。
// 三目标里 `只要真` 会退化成裸常量 1，Go/Rust 不接受整数当条件。
// 零值 给出某类型在某语言里的零值字面量（异常短路返回时用）。
// 是无返回值 判断函数结果类型是不是 Unit / void。
func (r *渲染) 是无返回值(t string) bool {
	return t == "" || strings.Contains(t, "Unit") || strings.Contains(t, "Void") || strings.Contains(t, "void")
}

func (r *渲染) 零值(t string) string {
	// 记录：C 用复合字面量，Go 用空结构体，Rust 靠 derive(Default)
	if r.是记录类型(t) {
		名 := r.类型(t)
		switch r.语言 {
		case "c":
			return "(" + 名 + "){0}"
		case "go":
			return 名 + "{}"
		default:
			return 名 + "::default()"
		}
	}
	// 定长数组：Go/C 都要求显式的复合字面量，Rust 的数组没有 Default
	if 元, 长, ok := 数组形状(t); ok && 长 != "" {
		switch r.语言 {
		case "c":
			return fmt.Sprintf("(%s){0}", r.类型(t))
		case "go":
			return fmt.Sprintf("%s{}", r.类型(t))
		default:
			return fmt.Sprintf("[%s; %s]", r.零值(元), 长)
		}
	}
	if strings.Contains(t, "list") || strings.Contains(t, "表") {
		switch r.语言 {
		case "c":
			return "NULL"
		case "go":
			return "nil"
		default:
			return "Vec::new()"
		}
	}
	// 带标签类型（§1.8.2.2）：可选/联合/成败在三个后端都是 SOpt 结构体，
	// 返回零值必须给结构体零值，不能退化成 0（Go 的 `return 0` 直接编译失败）
	if 是带标签类型(t) || r.类型(t) == "SOpt" || strings.Contains(t, "opt Int64") || strings.Contains(t, "opt Float64") {
		switch r.语言 {
		case "c":
			return "(SOpt){0, 0, 0.0}"
		case "go":
			return "SOpt{}"
		default:
			return "SOpt::default()"
		}
	}
	if strings.Contains(t, "Bool") || strings.Contains(t, "真假") {
		if r.语言 == "c" {
			return "0"
		}
		// Rust 的 Bool 存储类型是 i64（见 rustType），零值是 0 不是 false，
		// 否则 `if rt_err_peek() != 0 { return false; }` 会 E0308（R-SER-426）。
		if r.语言 == "rust" {
			return "0"
		}
		return "false"
	}
	if strings.Contains(t, "Float") || strings.Contains(t, "小数") {
		return "0.0"
	}
	if strings.Contains(t, "Text") || strings.Contains(t, "文本") {
		switch r.语言 {
		case "c":
			return "NULL"
		case "go":
			return "\"\""
		default:
			return "String::new()"
		}
	}
	return "0"
}

func (r *渲染) 条件(s string) string {
	switch s {
	case "1", "true":
		if r.语言 == "c" {
			return "1"
		}
		return "true"
	case "0", "false":
		if r.语言 == "c" {
			return "0"
		}
		return "false"
	}
	// Rust 里 Bool 的存储类型是 i64（见 rustType），条件位必须显式折回 bool：
	// `if t2` / `if !t2` 直接写会 E0308（expected bool, found i64）。
	// 条件位必须无条件折回所有标识符（不只是登记的 Bool 类型），因为
	// 函数返回类型是类型参数（泛型）时 变量类型 登记的是 "Int64" 但实际值是 i64。
	if r.语言 == "rust" {
		名 := strings.TrimSpace(s)
		取反 := false
		if strings.HasPrefix(名, "!") {
			取反 = true
			名 = strings.TrimSpace(strings.TrimPrefix(名, "!"))
		}
		if 是标识符(名) {
			全名 := 名
			if !strings.HasPrefix(名, "env.") {
				if _, 是临时 := 是临时名(名); !是临时 {
					全名 = r.全(名)
				}
			}
			if 取反 {
				return 全名 + " == 0"
			}
			return 全名 + " != 0"
		}
	}
	return s
}

// 布尔折回 把 Bool 表达式折回 Rust 的 bool（i64 → `!= 0`）。
// Go/C 的 0/1 可以直接当 bool，只有 Rust 需要转换（R-SER-427）。
func (r *渲染) 布尔折回(s string) string {
	if r.语言 != "rust" {
		return s
	}
	名 := strings.TrimSpace(s)
	取反 := false
	if strings.HasPrefix(名, "!") {
		取反 = true
		名 = strings.TrimSpace(strings.TrimPrefix(名, "!"))
	}
	if 是标识符(名) {
		键 := 名
		if strings.HasPrefix(名, "env.") {
			键 = strings.TrimPrefix(名, "env.")
		}
		if t, ok := r.变量类型[键]; ok && 是布尔类型(t) {
			全名 := 名
			if !strings.HasPrefix(名, "env.") {
				if _, 是临时 := 是临时名(名); !是临时 {
					全名 = r.全(名)
				}
			}
			if 取反 {
				return 全名 + " == 0"
			}
			return 全名 + " != 0"
		}
		return s
	}
	// 纯整数字面量 0/1：可能是 Bool 存储（i64），折回 bool
	if 名 == "1" {
		return "true"
	}
	if 名 == "0" {
		return "false"
	}
	return s
}

// 断言折回 把 rt_assert 的实参折回 Rust bool。比 布尔折回 更激进：
// 标识符即使类型登记不是 Bool 也折回（断言的实参在 Serica 语义上必须是 Bool，
// 登记缺失是 emit 层 bug，用激进折回兜底不改变语义）。
func (r *渲染) 断言折回(s string) string {
	if r.语言 != "rust" {
		return s
	}
	名 := strings.TrimSpace(s)
	取反 := false
	if strings.HasPrefix(名, "!") {
		取反 = true
		名 = strings.TrimSpace(strings.TrimPrefix(名, "!"))
	}
	if 是标识符(名) {
		全名 := 名
		if !strings.HasPrefix(名, "env.") {
			if _, 是临时 := 是临时名(名); !是临时 {
				全名 = r.全(名)
			}
		}
		if 取反 {
			return 全名 + " == 0"
		}
		return 全名 + " != 0"
	}
	if 名 == "1" {
		return "true"
	}
	if 名 == "0" {
		return "false"
	}
	return s
}

var 算符 = map[string]string{
	"add": "+", "sub": "-", "mul": "*", "div": "/", "neg": "-",
	"eq": "==", "ne": "!=", "gt": ">", "lt": "<", "ge": ">=", "le": "<=",
	"shl": "<<", "shr": ">>", "band": "&", "bor": "|", "bxor": "^",
	// bnot 是按位取反：三语言符号各不相同（R-SER-130）
	"bnot": "~",
}

// ---------- 函数体 ----------

func (r *渲染) 函数签名(f *函数程序) string {
	参数 := make([]string, 0, len(f.参数))
	for _, p := range f.参数 {
		参数 = append(参数, p.名+" "+r.类型(p.类型))
		// 形参类型也要登记：`if 某形参 {` 这类条件位在 Rust 里要按存储类型
		// 折回 bool（见 条件），查不到类型就会生成 `if x`（finding i64，E0308）。
		r.声明(p.名, p.类型)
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
		参 := r.参数字符串Rust(f)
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

func (r *渲染) 参数字符串Rust(f *函数程序) string {
	// 被赋值的形参必须声明成 mut：`数记为数加上1` 是对形参赋值，
	// 而 Rust 的形参默认不可变，报 E0384 `cannot assign to immutable argument`。
	// 只有真被写的才加 mut，避免整片 unused_mut 警告（R-SER-343）。
	被写 := map[string]bool{}
	for _, 条 := range f.指令 {
		if 条.K == "assign" && 条.T != "字段" && 条.A != "" {
			被写[条.A] = true
		}
	}
	var 段 []string
	for _, p := range f.参数 {
		if 被写[p.名] {
			段 = append(段, "mut "+p.名+": "+rustType(p.类型))
			continue
		}
		类 := rustType(p.类型)
		// 列表参数要按 &mut 传给运行时（元素写入是共享状态），绑定必须可变
		if 类 == "LList" {
			段 = append(段, "mut "+p.名+": "+类)
			continue
		}
		// 记录参数按值传进来，但函数体要能改字段（§1.10.1 记录是值类型，改的是副本）
		if r.是记录类型(p.类型) {
			段 = append(段, "mut "+p.名+": "+类)
			continue
		}
		// 定长数组同样是值类型：改的是副本，绑定必须可变（§1.8.2.1）
		if _, 长, ok := 数组形状(p.类型); ok && 长 != "" {
			段 = append(段, "mut "+p.名+": "+类)
			continue
		}
		段 = append(段, p.名+": "+类)
	}
	return strings.Join(段, ", ")
}

// 是记录类型 判断 Serica 类型名是不是本模块登记过的记录。
func (r *渲染) 是记录类型(类型 string) bool {
	if r.程 == nil {
		return false
	}
	_, ok := r.程.记录[类型]
	return ok
}

// 全 把全局名替换成 env.名（Rust 目标把模块级变量收进 Env 结构体）。
// 环境 返回当前代码里 env 这个名字——默认 "env"，Rust 并行任务体内换成 "e"。
func (r *渲染) 环境() string {
	if r.env名 != "" {
		return r.env名
	}
	return "env"
}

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
			if r.全局集[词] && !r.当前形参[词] {
				前缀 := "env."
				if r.env名 != "" {
					前缀 = r.env名 + "."
				}
				词 = 前缀 + 词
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

// 通道元素 取通道的元素类型；没推断出来时按 Int64 走（§1.11.5）。
func (r *渲染) 通道元素(名 string) string {
	for _, ch := range r.程.通道 {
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

func (r *渲染) 发指令(条 指令) {
	if r.语言 == "rust" && len(r.程.全局) > 0 {
		条.B = r.全(条.B)
		条.C = r.全(条.C)
		for i := range 条.P {
			条.P[i] = r.全(条.P[i])
		}
		switch 条.K {
		case "assign", "ret", "printtext", "printi64", "printf64", "printbool", "printlit", "throw":
			条.A = r.全(条.A)
		}
	}
	switch 条.K {
	// ── 异常（§1.13）：三目标共用同一条「标志 + 短路返回」路线 ──────────
	case "lock", "unlock":
		// Go 与 C 目标真并发，锁必须真生效（§1.11.4）。
		// Rust/llvm-ir 的并行段仍按序展开，锁留空实现。
		switch r.语言 {
		case "go":
			if 条.K == "lock" {
				r.行("mu_" + 条.A + ".Lock()")
			} else {
				r.行("mu_" + 条.A + ".Unlock()")
			}
		case "c":
			名 := r.锁名[条.A]
			if 名 == "" {
				名 = "mu_" + 条.A
			}
			if 条.K == "lock" {
				r.行("pthread_mutex_lock(&" + 名 + ");")
			} else {
				r.行("pthread_mutex_unlock(&" + 名 + ");")
			}
		case "rust":
			// 手册的加锁/解锁是显式配对的语句，Mutex 的 guard 活不到「解锁：」那一行，
			// 所以用 AtomicBool 自旋锁：lock 里 CAS 自旋，unlock 里 store(false)
			名 := r.锁名[条.A]
			if 名 == "" {
				名 = "MU_" + 条.A
			}
			if 条.K == "lock" {
				r.行("while " + 名 + ".compare_exchange(false, true, std::sync::atomic::Ordering::Acquire, std::sync::atomic::Ordering::Relaxed).is_err() { std::hint::spin_loop(); }")
			} else {
				r.行(名 + ".store(false, std::sync::atomic::Ordering::Release);")
			}
		}
	case "atomicadd":
		// Go 目标的全局量是包级变量，直接取址；C/Rust 的全局在 env 结构体里，要加前缀
		目标 := 条.A
		if r.语言 == "rust" {
			// 只有 Rust 把全局放进 env 结构体
			目标 = r.全(条.A)
		}
		switch r.语言 {
		case "go":
			r.行("atomic.AddInt64(&" + 目标 + ", " + 条.B + ")")
		case "c":
			r.行("__atomic_fetch_add(&" + 目标 + ", " + 条.B + ", __ATOMIC_SEQ_CST);")
		default:
			// Rust 目标目前段内串行执行，普通读改写没有竞态（见 docs/parallel.md）
			r.行(目标 + " = " + 目标 + " + " + 条.B + ";")
		}
	case "chansend":
		名 := "ch_" + 条.A
		元素 := r.通道元素(条.A)
		是指针 := 元素 == "Text" || 元素 == "List" || strings.Contains(元素, "list")
		switch r.语言 {
		case "go":
			r.行(fmt.Sprintf("%s <- %s", 名, 条.B))
		case "c":
			if 是指针 {
				r.行(fmt.Sprintf("rt_chan_sendp(&%s, %s);", 名, 条.B))
			} else {
				r.行(fmt.Sprintf("rt_chan_send(&%s, %s);", 名, 条.B))
			}
		default:
			if 是指针 {
				r.行(fmt.Sprintf("env.ch_%s.send(ChanVal::T(%s));", 条.A, 条.B))
			} else {
				r.行(fmt.Sprintf("env.ch_%s.send(ChanVal::I(%s));", 条.A, 条.B))
			}
		}
	case "chanrecv":
		元素 := r.通道元素(条.B)
		是指针 := 元素 == "Text" || 元素 == "List" || strings.Contains(元素, "list")
		switch r.语言 {
		case "go":
			r.行(fmt.Sprintf("%s = <-ch_%s", 条.A, 条.B))
		case "c":
			if 是指针 {
				r.行(fmt.Sprintf("%s = rt_chan_recvp(&ch_%s);", 条.A, 条.B))
			} else {
				r.行(fmt.Sprintf("%s = rt_chan_recv(&ch_%s);", 条.A, 条.B))
			}
		default:
			// 先取到临时变量再赋值：直接写 `env.x = env.ch_y.recv()` 会和借用检查打架
			临 := fmt.Sprintf("chv%d", r.chanSeq)
			r.chanSeq++
			取 := "recv_i64"
			if 是指针 {
				取 = "recv_text"
			}
			r.行(fmt.Sprintf("let %s = env.ch_%s.%s();", 临, 条.B, 取))
			r.行(fmt.Sprintf("%s = %s;", r.全(条.A), 临))
		}
	case "atomicaddv", "atomicswapv":
		// 表达式形态：返回旧值（§1.11.6）。Go 的 AddInt64 给新值，减回去得旧值；
		// 减法用的是本次调用返回的快照，并发下仍正确。
		// 目标名放在 条.B：发指令 的统一 pass 已经给 rust 的 B 加了 env 前缀，
		// 这里不能再调 r.全（会得到 env.env.x）
		目标 := 条.B
		switch r.语言 {
		case "go":
			if 条.K == "atomicswapv" {
				r.行(fmt.Sprintf("%s := atomic.SwapInt64(&%s, %s)", 条.A, 目标, 条.C))
			} else {
				r.行(fmt.Sprintf("%s := atomic.AddInt64(&%s, %s) - (%s)", 条.A, 目标, 条.C, 条.C))
			}
		case "c":
			// C 的临时名由三地址层保证唯一，首次出现就带类型声明，
			// 否则 `t1 = __atomic_fetch_add(...)` 会被当成未声明标识符
			if 条.K == "atomicswapv" {
				r.行(fmt.Sprintf("%s %s = __atomic_exchange_n(&%s, %s, __ATOMIC_SEQ_CST);", cType(条.T), 条.A, 目标, 条.C))
			} else {
				r.行(fmt.Sprintf("%s %s = __atomic_fetch_add(&%s, %s, __ATOMIC_SEQ_CST);", cType(条.T), 条.A, 目标, 条.C))
			}
		default:
			// Rust 目标段内串行（见 docs/parallel.md）：旧值就是当前值
			r.行(fmt.Sprintf("let mut %s: %s = %s;", 条.A, rustType(条.T), 目标))
			if 条.K == "atomicswapv" {
				r.行(fmt.Sprintf("%s = %s;", 目标, 条.C))
			} else {
				r.行(fmt.Sprintf("%s = %s + %s;", 目标, 目标, 条.C))
			}
		}
	case "par_begin":
		// §1.6.5：段内每条任务一个线程，段尾隐式 join。
		// Go 用 goroutine + 带缓冲 channel；C 用 pthread；Rust/LLVM 仍按序（见 docs/parallel.md）
		switch r.语言 {
		case "go":
			r.并发深度++
			名 := fmt.Sprintf("wg%d", r.并发深度)
			r.并发组 = append(r.并发组, 名)
			// 用带缓冲 channel 收束，不引 sync 包——生成的程序里可能根本没有别的
			// 并发用法，import "sync" 会变成「imported and not used」而编译失败
			r.行(名 + " := make(chan struct{}, " + 条.A + ")")
		case "rust":
			// thread::scope 允许借用非 'static 数据；每个任务拿到一份裸指针副本，
			// 用 SendPtr 包装后可以跨线程（§1.6.5 保证任务只写自己那个左侧名）。
			// 没有全局量就没有 Env、也没有 env 参数，这时按序展开即可。
			if len(r.程.全局) > 0 {
				r.并发深度++
				id := r.并发深度
				r.行(fmt.Sprintf("let p%d = SendPtr(env as *mut Env);", id))
				r.行(fmt.Sprintf("std::thread::scope(|sc%d| {", id))
				r.缩++
				r.并行有效 = append(r.并行有效, true)
			} else {
				r.并行有效 = append(r.并行有效, false)
			}
		case "c":
			r.并发深度++
			id := r.并发深度
			r.任务体 = nil
			r.行(fmt.Sprintf("pthread_t th%d[%s];", id, 条.A))
			for i := 0; i < 到整数(条.A); i++ {
				// 块内声明函数是合法 C，函数定义放文件末尾
				r.行(fmt.Sprintf("void *par_t%d_%d(void *);", id, i+1))
			}
		}
	case "par_task_begin":
		switch r.语言 {
		case "go":
			if len(r.并发组) > 0 {
				名 := r.并发组[len(r.并发组)-1]
				r.行("go func() {")
				r.缩++
				r.行("defer func() { " + 名 + " <- struct{}{} }()")
			}
		case "rust":
			if len(r.并行有效) == 0 || !r.并行有效[len(r.并行有效)-1] {
				break
			}
			id := r.并发深度
			r.行(fmt.Sprintf("sc%d.spawn(move || {", id))
			r.缩++
			r.行("let e = unsafe { &mut *p" + fmt.Sprint(id) + ".0 };")
			r.保存env名 = r.env名
			r.env名 = "e"
			r.任务中 = true
		case "c":
			r.重定向 = &strings.Builder{}
			r.保存缩 = r.缩
			r.缩 = 0
			r.任务中 = true
		}
	case "par_task_end":
		switch r.语言 {
		case "go":
			if len(r.并发组) > 0 {
				r.缩--
				r.行("}()")
			}
		case "rust":
			if len(r.并行有效) == 0 || !r.并行有效[len(r.并行有效)-1] {
				break
			}
			r.env名 = r.保存env名
			r.任务中 = false
			r.缩--
			r.行("});")
		case "c":
			r.任务体 = append(r.任务体, r.重定向.String())
			r.重定向 = nil
			r.任务中 = false
			r.缩 = r.保存缩
		}
	case "par_end":
		switch r.语言 {
		case "rust":
			if len(r.并行有效) == 0 || !r.并行有效[len(r.并行有效)-1] {
				if len(r.并行有效) > 0 {
					r.并行有效 = r.并行有效[:len(r.并行有效)-1]
				}
				break
			}
			r.并行有效 = r.并行有效[:len(r.并行有效)-1]
			r.缩--
			r.行("});")
			r.并发深度--
		case "go":
			if len(r.并发组) > 0 {
				名 := r.并发组[len(r.并发组)-1]
				r.并发组 = r.并发组[:len(r.并发组)-1]
				r.并发深度--
				r.行("for i := 0; i < " + 条.A + "; i++ { <-" + 名 + " }")
			}
		case "c":
			id := r.并发深度
			n := 到整数(条.A)
			for i := 0; i < n; i++ {
				r.行(fmt.Sprintf("pthread_create(&th%d[%d], NULL, par_t%d_%d, NULL);", id, i, id, i+1))
			}
			for i := 0; i < n; i++ {
				r.行(fmt.Sprintf("pthread_join(th%d[%d], NULL);", id, i))
			}
			r.并发深度--
			for i, 体 := range r.任务体 {
				r.尾.WriteString(fmt.Sprintf("void *par_t%d_%d(void *arg) {\n    (void)arg;\n", id, i+1))
				r.尾.WriteString(体)
				r.尾.WriteString("    return NULL;\n}\n\n")
			}
			r.任务体 = nil
		}
	case "raise":
		if r.语言 == "rust" {
			r.行("rt_raise(&" + 条.A + ");")
		} else if r.语言 == "c" {
			r.行("rt_raise(" + 条.A + ");")
		} else {
			r.行("rt_raise(" + 条.A + ")")
		}
	case "errtry":
		块 := "B" + 条.B
		switch r.语言 {
		case "c":
			// C 的 goto 不受声明位置限制，直接跳出错段
			r.行("long " + 条.A + " = rt_err_peek(); rt_err_clear();")
		case "go":
			r.行(条.A + " := rt_err_peek()")
			r.行("rt_err_clear()")
			for _, 项 := range 条.P {
				部 := strings.SplitN(项, "\x00", 2)
				if len(部) != 2 {
					continue
				}
				r.行("var " + 部[0] + " " + r.类型(部[1]))
				r.记预声明(部[0])
			}
			r.行(块 + ": for {")
			r.缩++
		default:
			r.行("let " + 条.A + " = rt_err_peek();")
			r.行("rt_err_clear();")
			for _, 项 := range 条.P {
				部 := strings.SplitN(项, "\x00", 2)
				if len(部) != 2 {
					continue
				}
				r.行("let mut " + 部[0] + ": " + rustType(部[1]) + " = " + r.零值(部[1]) + ";")
				r.记预声明(部[0])
			}
			r.行("'" + 块 + ": loop {")
			r.缩++
		}
		r.标签 = append(r.标签, 条.B)
	case "errjump":
		块 := "B" + 条.A
		捕 := "C" + 条.A
		switch r.语言 {
		case "c":
			r.行("goto " + 捕 + ";")
		case "go":
			r.行("break " + 块)
		default:
			r.行("break '" + 块 + ";")
		}
	case "errtryend":
		块 := "B" + 条.A
		捕 := "C" + 条.A
		switch r.语言 {
		case "c":
			r.行(捕 + ": ;")
		case "go":
			r.行("break " + 块)
			r.缩--
			r.行("}")
		default:
			r.行("break '" + 块 + ";")
			r.缩--
			r.行("}")
		}
		if n := len(r.标签); n > 0 {
			r.标签 = r.标签[:n-1]
		}
	case "errcatchclear":
		// 出错体一进来就清标志：不清的话，出错体里的第一个 errcheck 会看到
		// 标志还是非零，直接把整个出错体短路掉（R-SER-219）。
		if r.语言 == "c" {
			r.行("rt_err_clear();")
		} else {
			r.行("rt_err_clear()" + r.分号())
		}
	case "errcatch":
		r.缩--
		r.行("}")
	case "errrestore":
		switch r.语言 {
		case "c":
			r.行("rt_err_restore(" + 条.A + ");")
		case "go":
			r.行("rt_err_restore(" + 条.A + ")")
		default:
			r.行("rt_err_restore(" + 条.A + ");")
		}
	case "retzero":
		// 返回 Unit 的函数不能带值（Go: `return` 而不是 `return 0`）
		if r.是无返回值(条.T) {
			if r.语言 == "c" {
				r.行("return;")
			} else {
				r.行("return" + r.分号())
			}
			break
		}
		零 := r.零值(条.T)
		if r.语言 == "c" {
			r.行("return " + 零 + ";")
		} else {
			r.行("return " + 零 + r.分号())
		}
	case "errcheck":
		// 并行任务体被包成无返回值的闭包（goroutine）或无返回值的 pthread 函数，
		// 里面只能裸返回；错误标志留在全局，段尾 join 之后外层的检查会看到它
		if len(r.并发组) > 0 {
			r.行("if rt_err_peek() != 0 { return }")
			break
		}
		if r.语言 == "c" && r.任务中 {
			r.行("if (rt_err_peek() != 0) { return NULL; }")
			break
		}
		// 被调函数抛出过就必须短路：本层有 `尝试` 段就跳它的出错段，
		// 否则返回零值继续往上抛（这才是「跳过中间层」）
		if n := len(r.标签); n > 0 {
			标 := r.标签[n-1]
			switch r.语言 {
			case "c":
				r.行("if (rt_err_peek() != 0) { goto C" + 标 + "; }")
			case "go":
				r.行("if rt_err_peek() != 0 { break B" + 标 + " }")
			default:
				r.行("if rt_err_peek() != 0 { break 'B" + 标 + "; }")
			}
			break
		}
		if r.是无返回值(条.T) {
			if r.语言 == "c" {
				r.行("if (rt_err_peek() != 0) { return; }")
			} else if r.语言 == "go" {
				r.行("if rt_err_peek() != 0 { return }")
			} else {
				r.行("if rt_err_peek() != 0 { return; }")
			}
			break
		}
		零 := r.零值(条.T)
		switch r.语言 {
		case "c":
			r.行("if (rt_err_peek() != 0) { return " + 零 + "; }")
		case "go":
			r.行("if rt_err_peek() != 0 { return " + 零 + " }")
		case "rust":
			// 并行任务体是 thread::scope 的闭包，返回类型是 ()，不能 return 零值
			if r.任务中 {
				r.行("if rt_err_peek() != 0 { return; }")
			} else {
				r.行("if rt_err_peek() != 0 { return " + 零 + "; }")
			}
		default:
			r.行("if rt_err_peek() != 0 { return " + 零 + "; }")
		}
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
		达 := r.转换达(条.T, 条.C, 条.B)
		r.发声明(指令{K: "decl", A: 条.A, B: 达, T: 条.C})
	// §1.15 系统层指针：取地址与解引用（R-SER-358）
	case "addr":
		switch r.语言 {
		case "rust":
			r.行(fmt.Sprintf("let mut %s: *mut %s = &mut %s;", 条.A, rustType(条.T), 条.B))
		case "c":
			r.行(fmt.Sprintf("%s *%s = &%s;", cType(条.T), 条.A, 条.B))
		default:
			r.行(fmt.Sprintf("var %s *%s = &%s", 条.A, goType(条.T), 条.B))
		}
	case "fence":
		// §1.15 全屏障（R-SER-364）
		switch r.语言 {
		case "rust":
			r.行("std::sync::atomic::fence(std::sync::atomic::Ordering::SeqCst);")
		case "c":
			r.行("__sync_synchronize();")
		default:
			r.行("atomic.LoadUint64(&rt_fence_slot)")
		}
	case "arraddr":
		// §1.15 数组元素地址（R-SER-362）。下标由 数组下标() 统一折成 0 基。
		下标 := r.数组下标(条.B, 条.C)
		switch r.语言 {
		case "rust":
			r.行(fmt.Sprintf("let mut %s: *mut %s = &mut %s[%s];", 条.A, rustType(条.T), 条.B, 下标))
		case "c":
			// C 的定长数组是 struct { T d[N]; }，取元素地址要走 .d（同 R-SER-355 的 arr-get）
			r.行(fmt.Sprintf("%s *%s = &%s.d[%s];", cType(条.T), 条.A, 条.B, 下标))
		default:
			r.行(fmt.Sprintf("var %s *%s = &%s[%s]", 条.A, goType(条.T), 条.B, 下标))
		}
	case "ptradd":
		// §1.15 指针偏移按字节（R-SER-361）
		switch r.语言 {
		case "rust":
			r.行(fmt.Sprintf("let mut %s: *mut %s = unsafe { (%s as *mut u8).add(%s as usize) as *mut %s };", 条.A, rustType(条.T), 条.B, 条.C, rustType(条.T)))
		case "c":
			r.行(fmt.Sprintf("%s *%s = (%s *)((char *)%s + %s);", cType(条.T), 条.A, cType(条.T), 条.B, 条.C))
		default:
			r.行(fmt.Sprintf("var %s *%s = (*%s)(rt_ptradd(%s, %s))", 条.A, goType(条.T), goType(条.T), 条.B, 条.C))
		}
	case "addrstore":
		switch r.语言 {
		case "rust":
			r.行(fmt.Sprintf("unsafe { *(%s as *mut %s) = %s; }", 条.B, rustType(条.T), 条.C))
		case "c":
			r.行(fmt.Sprintf("*(%s *)%s = %s;", cType(条.T), 条.B, 条.C))
		default:
			r.行(fmt.Sprintf("*(*%s)(%s) = %s", goType(条.T), 条.B, 条.C))
		}
	case "addrload":
		switch r.语言 {
		case "rust":
			r.行(fmt.Sprintf("let mut %s: %s = unsafe { *(%s as *mut %s) };", 条.A, rustType(条.T), 条.B, rustType(条.T)))
		case "c":
			r.行(fmt.Sprintf("%s %s = *(%s *)%s;", cType(条.T), 条.A, cType(条.T), 条.B))
		default:
			r.行(fmt.Sprintf("var %s %s = *(*%s)(%s)", 条.A, goType(条.T), goType(条.T), 条.B))
		}
	case "arr-lit":
		r.发数组字面(条)
	case "arr-get":
		下标 := r.数组下标(条.B, 条.P[0])
		switch r.语言 {
		case "c":
			r.行(fmt.Sprintf("%s %s = %s.d[%s];", cType(条.T), 条.A, 条.B, 下标))
		case "go":
			r.行(fmt.Sprintf("%s := %s[%s]", 条.A, 条.B, 下标))
		default:
			r.行(fmt.Sprintf("let %s: %s = %s[%s].clone();", 条.A, rustType(条.T), 条.B, 下标))
		}
		r.声明(条.A, 条.T)
	case "arr-set":
		下标 := r.数组下标(条.A, 条.P[0])
		switch r.语言 {
		case "c":
			r.行(fmt.Sprintf("%s.d[%s] = %s;", 条.A, 下标, c值(c数组元素(r, 条.A), 条.P[1])))
		case "go":
			r.行(fmt.Sprintf("%s[%s] = %s", 条.A, 下标, 条.P[1]))
		default:
			// Rust 全局在 Env 里，数组赋值要带 env. 前缀（R-SER-140）
			表 := 条.A
			if r.语言 == "rust" {
				表 = r.全(表)
			}
			r.行(fmt.Sprintf("%s[%s] = %s;", 表, 下标, 条.P[1]))
		}
	case "decl":
		r.发声明(条)
	case "assign":
		// 数组字面量先落临时名再赋值，长度登记在临时名上；
		// 目标名查不到长度就只能退回无检查的 `(i)-1`（R-SER-219）。
		if 长, ok := r.数组长[条.B]; ok {
			if r.数组长 == nil {
				r.数组长 = map[string]string{}
			}
			if _, 有 := r.数组长[条.A]; !有 {
				r.数组长[条.A] = 长
			}
		}
		r.发赋值(条)
	case "if":
		if r.语言 == "c" {
			r.行("if (" + r.条件(条.A) + ") {")
		} else {
			r.行("if " + r.条件(条.A) + " {")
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
			r.行("if (!(" + r.条件(条.A) + ")) { break; }")
		} else {
			r.行("if !(" + r.条件(条.A) + ") { break" + r.分号() + " }")
		}
	case "loopend":
		r.缩--
		r.行("}")
	case "break":
		r.行("break" + r.分号())
	case "continue":
		r.行("continue" + r.分号())
	case "push-frame":
		r.行("rt_push_frame(" + strconv.Quote(条.A) + ")" + r.分号())
	case "pop-frame":
		r.行("rt_pop_clean()" + r.分号())
	case "ret":
		值 := 条.A
		// 布尔返回值不能直接写 0/1：Go 的返回类型是 bool；Rust 的 Bool 存储
		// 类型仍是 i64（见 rustType），返回时要折回 1/0 或把比较结果转 i64。
		if strings.Contains(条.T, "Bool") || strings.Contains(条.T, "真假") {
			if r.语言 == "rust" {
				值 = r.rust布尔存储(条.T, 值)
			} else if r.语言 != "c" {
				if 值 == "0" {
					值 = "false"
				} else if 值 == "1" {
					值 = "true"
				}
			}
		}
		if r.语言 == "rust" {
			// Rust 返回值要交出所有权：String / 列表 / 记录 / 数组都不是 Copy，
			// 从 &mut env 里直接 move 会报 E0507（R-SER-123）
			if rust非Copy(条.T) {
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
		// `输出：甲、乙。` 的多项按「每项一行」打印（§1.16 #8），
		// 用不带换行的 rt_print_text 会让两项粘成一行（R-SER-208）
		实参 := 条.A
		if r.语言 == "rust" {
			实参 = "&" + 实参
		}
		r.行("rt_print_textln(" + 实参 + ")" + r.分号())
	case "printi64":
		r.行("rt_print_i64(" + 条.A + ")" + r.分号())
	case "printf64":
		r.行("rt_print_f64(" + 条.A + ")" + r.分号())
	case "printbool":
		r.行("rt_print_bool(" + r.布尔折回(条.A) + ")" + r.分号())
	case "printlit":
		r.行("rt_print_lit(" + 条.A + ")" + r.分号())
	case "call":
		r.发调用(条)
	case "asm":
		r.发内联汇编(条.A)
	}
}

// 发内联汇编 把 `汇编：` 段的原始字节嵌进目标语言（§1.4.6）。
// 三个目标的可嵌入写法各不相同；Go 没有内联汇编，只能在生成阶段就报错。
func (r *渲染) 发内联汇编(代码 string) {
	switch r.语言 {
	case "c":
		r.行("__asm__ volatile (" + r.转字面(代码) + " ::: \"memory\");")
	case "rust":
		r.行("unsafe { core::arch::asm!(")
		for _, l := range strings.Split(strings.TrimRight(代码, "\n"), "\n") {
			r.行("    " + r.转字面(strings.TrimSpace(l)) + ",")
		}
		r.行("); }")
	default: // go
		// Go 没有内联汇编：产物里留注释占位，同时记一条警告——绝不能静默丢弃（§1.4.6）
		r.行("// Go 目标没有内联汇编：汇编段未嵌入（§1.14）")
		Warnings = append(Warnings, "Go 目标没有内联汇编：`汇编：` 段未嵌入产物，请改用 c / rust / llvm-ir 目标（§1.14）")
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
		case "*LRList":
			return "rt_new_rlist()"
		case "SOpt":
			return "SOpt{}"
		}
		if 元, 长, ok := 数组形状(t); ok && 长 != "" {
			return goType("(array "+元+" "+长+")") + "{}"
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
		case "SRList*":
			return "rt_new_rlist()"
		case "SOpt":
			return "rt_opt_make(0, 0)"
		}
		if _, 长, ok := 数组形状(t); ok && 长 != "" {
			return "{" + 长 + "}"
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
		case "LRList":
			return "LRList::new()"
		case "SOpt":
			return "SOpt::default()"
		}
		if 元, 长, ok := 数组形状(t); ok && 长 != "" {
			return "[" + rustType(元) + "::default(); " + 长 + "]"
		}
	}
	return ""
}

// 声明 登记变量类型（渲染阶段只用于数组元素类型推断）。
func (r *渲染) 声明(名, 类型 string) {
	if r.变量类型 == nil {
		r.变量类型 = map[string]string{}
	}
	r.变量类型[名] = 类型
}

// 数组下标 Serica 索引从 1 起，三目标都从 0 起（§1.7）。
// 数组下标 生成带边界检查的下标表达式（§S-002：变量下标越界要在运行期抛「数组越界」）。
// 三类类型共用一个检查函数：只算下标、越界就抛出，元素类型由调用方自己取。
func (r *渲染) 数组下标(表, 值 string) string {
	长 := r.数组长[表]
	switch r.语言 {
	case "c":
		if 长 == "" {
			// 长度未知（形参、记录字段里的数组）就退回原样：C 结构体不带 n，
			// 硬塞一个 0 会把每一次取下标都判成越界。
			return "(" + 值 + ")-1"
		}
		return fmt.Sprintf("serica_arr_chk(%s, %s)", 值, 长)
	case "go":
		return fmt.Sprintf("rt_arr_chk(%s, int64(len(%s)))", 值, 表)
	default:
		// Rust 的篇级名都挂在 env 结构上：`fen_shu.len()` 里裸名找不到（R-SER-339）。
		// 已经带 `env.` 前缀的（读取路径传进来的形态）不要重复加。
		// 用 r.全：篇里没有任何全局量时它原样返回，不会凭空造出 env（R-SER-339）。
		名 := 表
		if !strings.Contains(名, ".") {
			名 = r.全(表)
		}
		return fmt.Sprintf("rt_arr_chk(%s, %s.len())", 值, 名)
	}
}

// c数组元素 取数组变量对应 C 结构体成员的元素类型（用于文本字面量包装）。
func c数组元素(r *渲染, 变量 string) string {
	if t, ok := r.数组元素[变量]; ok {
		return t
	}
	return "Int64"
}

// 发数组字面 把 arr-lit 写成各语言的全量字面量。
func (r *渲染) 发数组字面(条 指令) {
	元, 长, _ := 数组形状(条.T)
	_ = 长
	部 := make([]string, 0, len(条.P))
	for _, v := range 条.P {
		部 = append(部, v)
	}
	switch r.语言 {
	case "go":
		r.行(fmt.Sprintf("var %s %s = %s{%s}", 条.A, goType(条.T), goType(条.T), strings.Join(部, ", ")))
		r.行("_ = " + 条.A)
	case "c":
		r.行(fmt.Sprintf("%s %s = {{%s}};", cType(条.T), 条.A, strings.Join(部, ", ")))
	default:
		r.行(fmt.Sprintf("let mut %s: %s = [%s];", 条.A, rustType(条.T), strings.Join(部, ", ")))
	}
	r.声明(条.A, 条.T)
	if r.数组元素 == nil {
		r.数组元素 = map[string]string{}
	}
	if r.数组长 == nil {
		r.数组长 = map[string]string{}
	}
	if _, ok := r.数组元素[条.A]; !ok {
		r.数组元素[条.A] = 元
	}
	if _, ok := r.数组长[条.A]; !ok {
		r.数组长[条.A] = 长
	}
}

// 记预声明 记下已在块外声明过的局部名。
func (r *渲染) 记预声明(名 string) {
	if r.预声明 == nil {
		r.预声明 = map[string]bool{}
	}
	r.预声明[名] = true
}

func (r *渲染) 发声明(条 指令) {
	local := 条.T
	// 登记变量类型：条件位要按存储类型把 Bool 折回 bool（见 条件），
	// 不登记就查不到 SSA 临时变量的类型。
	if 条.A != "" {
		r.声明(条.A, 条.T)
	}
	// 已经预声明过（`尝试` 段里的局部变量）：这里只赋值，不能再声明一次
	if r.预声明[条.A] && 条.T != "字段" && 条.B != "record" {
		值 := 条.B
		// 赋给已声明的小数变量时，整数常量要补 .0（Rust 不做隐式数值转换，E0308）
		if r.语言 == "rust" && r.变量类型[条.A] == "Float64" && 是纯整数(值) {
			值 += ".0"
		}
		switch r.语言 {
		case "c":
			r.行(fmt.Sprintf("%s = %s;", 条.A, 值))
		case "go":
			r.行(fmt.Sprintf("%s = %s", 条.A, 值))
		default:
			r.行(fmt.Sprintf("%s = %s;", 条.A, 值))
		}
		return
	}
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
		r.行(fmt.Sprintf("var %s %s = %s", 条.A, vt, 真假值(条.T, 值)))
		r.行("_ = " + 条.A) // 生成的变量可能只用于写入，避免 Go 的「声明未使用」
	case "c":
		r.行(fmt.Sprintf("%s %s = %s;", cType(条.T), 条.A, c值(条.T, c真假(值))))
	default:
		if rustType(条.T) == "" {
			r.行(fmt.Sprintf("let mut %s = %s;", 条.A, 值))
			return
		}
		// `结果记为0` 里的 0 是整数常量，赋给小数变量时 Rust 不做隐式转换（E0308）。
		// 目标是小数、值又是纯整数字面量时补 .0。
		if rustType(条.T) == "f64" && 是纯整数(值) {
			值 += ".0"
		}
		值 = r.rust布尔存储(条.T, 真假值(条.T, rust值(条.T, 值)))
		r.行(fmt.Sprintf("let mut %s: %s = %s;", 条.A, rustType(条.T), rustClone(条.T, 值)))
	}
}

// 是临时名 判断是不是 SSA 临时变量（`t` 加纯数字），这类名字在 Rust 里不加 env 前缀。
func 是临时名(v string) (string, bool) {
	if len(v) < 2 || v[0] != 't' {
		return "", false
	}
	for i := 1; i < len(v); i++ {
		if v[i] < '0' || v[i] > '9' {
			return "", false
		}
	}
	return v, true
}

// 是标识符 判断渲染出的表达式是不是单个标识符（可带 env. 前缀）。
func 是标识符(v string) bool {
	if v == "" {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c == '_' || c == '.' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}

// 是纯整数 判断字符串是不是纯十进制整数字面量（可带负号）。
//
// 是布尔表达式 判断渲染出的表达式顶层是不是比较/逻辑运算（结果是 bool）。
// Rust 里 Bool 的存储类型是 i64（见 rustType），比较结果要显式转回去。
func 是布尔表达式(v string) bool {
	深度 := 0
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '(', '[':
			深度++
		case ')', ']':
			深度--
		}
		if 深度 != 0 {
			continue
		}
		for _, 符 := range []string{"==", "!=", "<=", ">=", "&&", "||", "\u0021", "<", ">"} {
			if strings.HasPrefix(v[i:], 符) {
				return true
			}
		}
	}
	return false
}

// rust布尔存储 把 bool 字面量与比较表达式折算成 Rust 里 Bool 的存储类型（i64）。
// §1.15 真假在内存与列表里按 0/1 存（rustType 的 Bool → i64），但比较运算的结果
// 天生是 bool，直接赋给 i64 会 E0308（R-SER-426）。
func (r *渲染) rust布尔存储(t, v string) string {
	if r.语言 != "rust" || rustType(t) != "i64" || !是布尔类型(t) {
		return v
	}
	v = strings.ReplaceAll(v, "true", "1")
	v = strings.ReplaceAll(v, "false", "0")
	if 是布尔表达式(v) {
		return "(" + v + ") as i64"
	}
	return v
}

func 是布尔类型(t string) bool {
	return t == "Bool" || t == "真假"
}

func 是纯整数(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[0] == '-' || s[0] == '+' {
		i = 1
	}
	if i >= len(s) {
		return false
	}
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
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

// 真假值 把 `.sir` 里的 1/0 换成目标语言的 true/false。
// `.sir` 是语言无关的，真假没有专门字面量；Go 与 Rust 的 bool 不接受整数赋值（R-SER-128）。
func 真假值(t, v string) string {
	if t != "Bool" && t != "真假" {
		return v
	}
	switch v {
	case "1":
		return "true"
	case "0":
		return "false"
	}
	return v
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

// c真假 C 的真假就是 0/1（`long long`），不能写 true/false（R-SER-131）。
func c真假(v string) string {
	switch v {
	case "true":
		return "1"
	case "false":
		return "0"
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
		值 := 条.B
		if r.语言 == "c" {
			值 = c真假(值)
		}
		r.行(条.A + " = " + 值 + ";")
		return
	}
	switch r.语言 {
	case "c":
		值 := c真假(条.B)
		if 条.T != "" {
			值 = c值(条.T, 值)
		}
		r.行(fmt.Sprintf("%s = %s;", 条.A, 值))
	default:
		值 := 条.B
		if r.语言 == "rust" {
			// 赋给小数全局/局部的整数字面量要补 .0（Rust 不做隐式数值转换，E0308）
			if 是纯整数(值) {
				名 := strings.TrimPrefix(条.A, "env.")
				if r.变量类型[名] == "Float64" {
					值 += ".0"
				}
			}
			值 = r.rust布尔存储(条.T, 值)
			if 条.T != "" {
				值 = rustClone(条.T, rust值(条.T, 值))
			} else {
				值 = rustClone("", 值)
			}
		} else if 条.T != "" {
			值 = 真假值(条.T, rust值(条.T, 值))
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
	// 带标签类型的读接口按 &SOpt 收：SOpt 含 String 槽后不再是 Copy，
	// 同一个变量被 tag/val 连读两次会 move（R-SER-337）。
	case "rt_opt_tag", "rt_opt_val", "rt_opt_val_f", "rt_opt_checked_val", "rt_opt_val_s":
		if len(出) > 0 {
			出[0] = "&" + 出[0]
		}
	case "rt_push", "rt_fpush", "rt_tpush", "rt_bpush", "rt_remove", "rt_insert", "rt_set":
		if len(出) > 0 {
			出[0] = "&mut " + 出[0]
		}
	case "rt_len", "rt_get", "rt_fget", "rt_tget", "rt_bget", "rt_rget", "rt_text_len", "rt_slice":
		if len(出) > 0 {
			出[0] = "&" + 出[0]
		}
	case "rt_concat", "rt_text_eq":
		for i := range 出 {
			出[i] = "&" + 出[i]
		}
	case "rt_text_find", "rt_text_cmp":
		for i := range 出 {
			出[i] = "&" + 出[i]
		}
	case "rt_text_replace":
		for i := range 出 {
			出[i] = "&" + 出[i]
		}
	case "rt_text_to_hexnum":
		if len(出) > 0 {
			出[0] = "&" + 出[0]
		}
	case "rt_read_text", "rt_write_err", "rt_read_env", "rt_spawn", "rt_connect":
		if len(出) > 0 {
			出[0] = "&" + 出[0]
		}
	case "rt_write_text":
		for i := range 出 {
			出[i] = "&" + 出[i]
		}
	case "rt_list_sort":
		if len(出) > 0 {
			出[0] = "&" + 出[0]
		}
	case "rt_send_text":
		if len(出) > 1 {
			出[1] = "&" + 出[1]
		}
	case "rt_list_find":
		if len(出) > 0 {
			出[0] = "&" + 出[0]
		}
	case "rt_print_text", "rt_print_textln":
		if len(出) > 0 {
			出[0] = "&" + 出[0]
		}
	}
	return 出
}

func (r *渲染) 发调用(条 指令) {
	// rt_assert 收 bool：Rust 收 bool（Bool 存储是 i64 要折回），
	// Go 的 rt_assert 也收 bool（i64 0/1 要折回 true/false）
	if 条.B == "rt_assert" && len(条.P) > 0 {
		if r.语言 == "rust" {
			条.P[0] = r.断言折回(条.P[0])
		} else if r.语言 == "go" {
			if 条.P[0] == "1" {
				条.P[0] = "true"
			} else if 条.P[0] == "0" {
				条.P[0] = "false"
			}
		}
	}
	if r.语言 == "rust" && !strings.HasPrefix(条.B, "rt_") {
		for i := range 条.P {
			条.P[i] = rust克隆参(条.P[i])
		}
	}
	实参 := strings.Join(条.P, ", ")
	if r.语言 == "rust" && len(r.程.全局) > 0 && !strings.HasPrefix(条.B, "rt_") {
		实参 = r.环境() + 分隔(条.P)
	} else if r.语言 == "rust" && strings.HasPrefix(条.B, "rt_") {
		实参 = strings.Join(rust实参(条.B, 条.P), ", ")
	}
	// 记录列表的槽是「装箱后的记录」：推入要留堆上副本，取出要解回记录类型
	if 条.B == "rt_rpush" && len(条.P) >= 2 {
		v := 条.P[1]
		switch r.语言 {
		case "c":
			r.行(fmt.Sprintf("rt_rpush(%s, rt_rbox(&%s, sizeof(%s)));", 条.P[0], v, v))
			return
		case "rust":
			r.行(fmt.Sprintf("rt_rpush(&mut %s, Box::new(%s));", 条.P[0], v))
			return
		}
	}
	if 条.B == "rt_rget" && 条.A != "" && 条.T != "" && 条.T != "Int64" {
		switch r.语言 {
		case "c":
			rt := cType(条.T)
			r.行(fmt.Sprintf("%s %s = *( %s *)rt_rget(%s);", rt, 条.A, rt, 实参))
			return
		case "rust":
			rt := rustType(条.T)
			r.行(fmt.Sprintf("let mut %s: %s = *rt_rget(%s).downcast::<%s>().unwrap();", 条.A, rt, 实参, rt))
			return
		}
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
		// 记录列表的槽是 any：取出来要断回记录类型，后面才能直接点字段
		if 条.B == "rt_rget" && 条.T != "" && 条.T != "Int64" && 条.T != "Record" {
			r.行(fmt.Sprintf("var %s %s = %s(%s).(%s)", 条.A, goType(条.T), 条.B, 实参, goType(条.T)))
			return
		}
		r.行(fmt.Sprintf("%s := %s(%s)", 条.A, 条.B, 实参))
	case "c":
		r.行(fmt.Sprintf("%s %s = %s(%s);", cType(条.T), 条.A, 条.B, 实参))
	default:
		r.行(fmt.Sprintf("let mut %s: %s = %s(%s);", 条.A, rustType(条.T), 条.B, 实参))
	}
}

// ---------- 模块 ----------

func 渲染Go(p *程序) string {
	r := &渲染{程: p, 语言: "go", 枚举集: 枚举名集(p), 变量类型: 全局类型表(p)}
	r.行("// 由 Serica 编译器生成（目标：Go）")
	r.行("package main")
	r.空行()
	r.b.WriteString(go运行时代码)
	r.空行()
	if 常 := 枚举常量(p); len(常) > 0 {
		r.行("// 枚举成员（§1.8.2：枚举用整数表示）")
		r.行("const (")
		r.缩++
		for _, 一 := range 常 {
			片段 := strings.SplitN(一, "=", 2)
			r.行(fmt.Sprintf("%s int64 = %s", 片段[0], 片段[1]))
		}
		r.缩--
		r.行(")")
		r.空行()
	}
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
	// 互斥量：凡指令里出现过 lock/unlock 的锁名，都在包级声明一个 sync.Mutex
	// （Go 的锁必须在包级或结构体里，不能就地声明）
	if 锁 := 锁名集(p); len(锁) > 0 {
		r.行("var (")
		r.缩++
		for _, 名 := range 锁 {
			r.行("mu_" + 名 + " sync.Mutex")
		}
		r.缩--
		r.行(")")
		r.空行()
	}
	var 列表全局 []string
	for _, g := range p.全局 {
		t := r.类型(g.类型)
		if t == "" {
			t = "int64"
		}
		if strings.Contains(g.类型, "list") {
			列表全局 = append(列表全局, g.名)
		}
		r.行(fmt.Sprintf("var %s %s", g.名, t))
	}
	// 通道是有界队列（§1.11.5）：Go 直接用带缓冲 channel，容量满时发送阻塞
	for _, ch := range p.通道 {
		r.行(fmt.Sprintf("var ch_%s = make(chan %s, %s)", ch.名, goType(r.通道元素(ch.名)), ch.容量))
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
	// 函数体里形参是裸名（`fn(yi)` 而不是 `env.yi`）。跨篇合并后形参与篇级全局
	// 可以同名，全() 只按全局集判就会把形参也改成 env. 前缀，
	// 于是 `rt_iadd(env.yi, 1)` 配 `fn(yi: i64)` 报 E0308（R-SER-341）。
	旧 := r.当前形参
	r.当前形参 = make(map[string]bool, len(f.参数))
	for _, p := range f.参数 {
		r.当前形参[p.名] = true
	}
	for _, 条 := range f.指令 {
		r.发指令(条)
	}
	r.当前形参 = 旧
}

func (r *渲染) 发主程序Go(列表全局 []string) {
	r.b.WriteString("\nfunc main() {\n")
	r.缩++
	p := r.程
	for _, 名 := range 列表全局 {
		初始化 := "rt_new_list"
		for _, g := range r.程.全局 {
			if g.名 != 名 {
				continue
			}
			switch 列表槽型(g.类型) {
			case "Float64":
				初始化 = "rt_new_flist"
			case "Text":
				初始化 = "rt_new_tlist"
			case "Bool":
				初始化 = "rt_new_blist"
			case "Record":
				初始化 = "rt_new_rlist"
			}
		}
		r.行(fmt.Sprintf("%s = %s()", 名, 初始化))
	}
	for _, 例 := range 例子集(p) {
		r.行("{")
		r.缩++
		// §1.6.6 判定期序：`输出：` 段的名字在例中是**期望值**，其余是输入。
		值 := map[string]string{}
		期望类型 := map[string]string{}
		var 期望序 []string
		var 声明 []string
		var 全局输入 []string
		是参数 := map[string]bool{}
		for _, 参 := range p.规则.参数 {
			是参数[参.名] = true
		}
		for _, st := range 例 {
			// `(expect 名 值)` 是 §1.6.6 的期望值；其余是输入
			if len(st.List) >= 3 && st.List[0].Atom == "expect" {
				名 := st.List[1].Atom
				表, _ := 例值(r.程, st.List[2])
				if 表 == "" {
					// 无法静态写出的期望值：显式失败，不静默丢断言（R-SER-352）。
					// 三个后端在这一点上必须一致——静默会让例段看起来通过了。
					r.行("rt_raise(\"例段期望值的写法本目标暂不支持（§1.6.6）：期望值只支持字面量、构造、列表字面量\")")
					r.行("rt_err_fatal()")
					continue
				}
				值[名] = 表
				期望类型[名] = r.类型of(名)
				期望序 = append(期望序, 名)
				continue
			}
			if len(st.List) < 4 || st.List[0].Atom != "let" {
				continue
			}
			名 := st.List[1].Atom
			t := 类型串(st.List[2])
			表, _ := 例值(r.程, st.List[3])
			if 表 == "" {
				continue
			}
			if r.是输出名(名) {
				期望类型[名] = t
				值[名] = 表
				期望序 = append(期望序, 名)
				continue
			}
			值[名] = 表
			if 是参数[名] {
				// 参数走实参，必须有局部声明
				声明 = append(声明, fmt.Sprintf("var %s %s = %s", 名, goType(t), 表))
				continue
			}
			// 篇级全局：直接赋值，不能 `var` 声明（否则遮蔽全局，规则段读不到）
			全局输入 = append(全局输入, fmt.Sprintf("%s = %s", 名, 表))
		}
		for _, 行 := range 声明 {
			r.行(行)
		}
		for _, 行 := range 全局输入 {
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
			r.行("if rt_err_peek() != 0 { rt_err_fatal(); return }")
		} else {
			r.行(fmt.Sprintf("r := rule(%s)", strings.Join(实参, ", ")))
			// 规则段抛出就别打印了：不拦的话未捕获的抛出还会把零值输出出去（R-SER-220）
			r.行("if rt_err_peek() != 0 { rt_err_fatal(); return }")
			switch goType(结果) {
			case "int64":
				r.行("rt_print_i64(r)")
			case "float64":
				r.行("rt_print_f64(r)")
			case "bool":
				r.行("rt_print_bool(r)")
			case "string":
				r.行("rt_print_textln(r)")
			default:
				// 列表/数组/记录没有规定打印格式（§1.16 #8 只规定顺序，不规定呈现）：
				// 四目标统一「不打印」，但要消费掉变量，否则 Go 报 declared and not used（R-SER-122）
				r.行("_ = r")
			}
		}
		// §1.6.6 判定期序第 3、4 步：比对输出名，不符就打印期望与实际并失败。
		// 输出名可能是规则段里的局部变量（`和记为甲加上乙` 的「和」）——
		// 那种情况下它的值就是规则段的返回值，只能跟 `r` 比。
		for _, 名 := range 期望序 {
			实际 := 名
			if !是参数[名] && !r.是全局名(名) {
				if goType(结果) == "" {
					continue
				}
				实际 = "r"
			}
			r.行(fmt.Sprintf("if %s != %s {", 实际, 值[名]))
			r.缩++
			// 实际值不由断言块再打一遍：程序的正常输出已经在前面打过，
			// 四目标要保证失败时 stdout 完全一致（R-SER-209）
			r.行(fmt.Sprintf("rt_raise(%q)", "例段断言失败：期望不符（§1.6.6）"))
			r.行("rt_err_fatal()")
			r.缩--
			r.行("}")
		}
		r.缩--
		r.行("}")
	}
	if LeakCheckOn() {
		r.行("rt_leak_report()")
	}
	// 运行时异常标志必须在顶层收口（R-SER-191）：rt_raise 只置标志，
	// 逐层返回靠每个调用点检查，main 是最后一层，不检查就静默带错返回
	r.行("rt_err_fatal()")
	r.缩--
	r.行("}")
}

// 类型of 在全局与规则参数里查一个名字的目标类型（例段 expect 用）。
func (r *渲染) 类型of(名 string) string {
	for _, g := range r.程.全局 {
		if g.名 == 名 {
			return g.类型
		}
	}
	for _, 参 := range r.程.规则.参数 {
		if 参.名 == 名 {
			return 参.类型
		}
	}
	return ""
}

// 是全局名 判断名字是不是篇级全局变量（`设定：`/`输出：` 声明的那些）。
func (r *渲染) 是全局名(名 string) bool {
	for _, g := range r.程.全局 {
		if g.名 == 名 {
			return true
		}
	}
	return false
}

// 是输出名 判断名字是否出现在 `输出：` 段（§1.6.6：是则例中的赋值是期望值）。
func (r *渲染) 是输出名(名 string) bool {

	for _, x := range r.程.输出名 {
		if x == 名 {
			return true
		}
	}
	return false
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
	if len(n.List) >= 1 && n.List[0].Atom == "list-literal" {
		if len(n.List) == 1 {
			// `列表【】`：空列表不能写成 0——字段类型是 *LList
			return "rt_new_list()", true
		}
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
	// 「不认识」的哨兵必须是空串：调用点是按 `表 == ""` 判的。
	// 以前这里返回 "0"，于是凡解析不了的期望值都被当成字面量 0，
	// `例：结果记为三倍加一【2】`（期望 7）会比 `7 != 0` 而误报断言失败（R-SER-352）。
	return "", false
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

// rust非Copy 判断某 Serica 类型在 Rust 里是否没有 Copy：
// 文本 → String，列表 → LList，数组 → 定长数组结构，记录 → struct，都要显式 clone 才能交出所有权。
func rust非Copy(t string) bool {
	switch rustType(t) {
	case "String", "*LList":
		return true
	case "", "i64", "f64", "bool":
		return false
	}
	if 元, 长, ok := 数组形状(t); ok && 长 != "" {
		_ = 元
		return true
	}
	return true // 自定义记录等一律按非 Copy 处理
}

// 枚举名集 取程序里全部枚举类型名，供渲染器把枚举类型当整数。
// 全局类型表 把篇级变量的类型先填进「变量类型」，供赋值时判断要不要补 .0
// （Rust 不做隐式数值转换：`结果记为0` 的目标是小数的情形）。
func 全局类型表(p *程序) map[string]string {
	m := map[string]string{}
	for _, g := range p.全局 {
		m[g.名] = g.类型
	}
	return m
}

func 枚举名集(p *程序) map[string]bool {
	集 := map[string]bool{}
	for 名 := range p.枚举 {
		集[名] = true
	}
	return 集
}

// 枚举常量 生成枚举成员的整数常量声明（Go/C/Rust 都用 int64 常量表示）。
func 枚举常量(p *程序) []string {
	var 出 []string
	for _, 名 := range 排序键(p.枚举) {
		for i, m := range p.枚举[名] {
			出 = append(出, fmt.Sprintf("%s=%d", m, i))
		}
	}
	return 出
}

// 排序键 稳定的键序，保证生成结果可复现。
func 排序键(m map[string][]string) []string {
	键 := make([]string, 0, len(m))
	for k := range m {
		键 = append(键, k)
	}
	sort.Strings(键)
	return 键
}

// 锁名集 收集程序里出现过的锁名（按出现顺序去重），供 Go 目标在包级声明互斥量。
func 锁名集(p *程序) []string {
	见 := map[string]bool{}
	序 := []string{}
	扫 := func(列表 []指令) {
		for _, 条 := range 列表 {
			if 条.K == "lock" || 条.K == "unlock" {
				if !见[条.A] {
					见[条.A] = true
					序 = append(序, 条.A)
				}
			}
		}
	}
	for _, f := range p.函数 {
		扫(f.指令)
	}
	if p.规则 != nil {
		扫(p.规则.指令)
	}
	return 序
}

// 到整数 把指令里的十进制字符串转成整数（并行段条目数就存在 A 里）。
func 到整数(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int(c-'0')
	}
	return n
}
