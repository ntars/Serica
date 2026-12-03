// Dart 前端（手册 §8.2 的 P3：「Dart 等小众，最后做」）。
//
// 分两半：这个文件做词法与语法（L1，得到 Dart AST），dartemit.go 做发射。
// 与 Rust 前端同样的定位：自写解析器，不调用 `dart` 做语法分析；`dart` 只用于
// 验收时取基准输出。
//
// Dart 与 C 家族的主要差异（都在这里处理）：
//   - 类型写在变量名前（`int x = 1;`），也可能完全没有（`var x = 1;`）
//   - 字符串插值 `'$x'` / `'${a + b}'`
//   - `~/` 是整除，`/` 一律出 double
//   - `print()` 是普通函数调用，不是宏
//   - 循环有两种：C 风格 `for (init; cond; step)` 与 `for (var x in 集合)`
package convert

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// d记号类 Dart 词法单元的分类。
type d记号类 int

const (
	d标识符 d记号类 = iota + 1
	d整数
	d小数
	d文本
	d符号
	d文末
)

type d记号 struct {
	类 d记号类
	文 string
	行 int
}

// d运算符 按长度从长到短排列，保证最长匹配。
var d运算符 = []string{
	"...?", "...", "??=", "~/=", "<<=", ">>=",
	"<<", ">>",
	"==", "!=", "<=", ">=", "&&", "||", "??", "++", "--",
	"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=",
	"~/", "=>", "..", "?.", "::",
	"+", "-", "*", "/", "%", "=", "<", ">", "!", "&", "|", "^", "~",
	"(", ")", "{", "}", "[", "]", ",", ";", ":", ".", "?", "@", "#",
}

// d词法分析 把 Dart 源码切成记号流。
func d词法分析(源 string) ([]d记号, error) {
	var 出 []d记号
	n := len(源)
	i := 0
	行 := 1
	for i < n {
		c := 源[i]
		if c == '\n' {
			行++
			i++
			continue
		}
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		// 注释
		if c == '/' && i+1 < n && 源[i+1] == '/' {
			for i < n && 源[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < n && 源[i+1] == '*' {
			i += 2
			for i+1 < n && !(源[i] == '*' && 源[i+1] == '/') {
				if 源[i] == '\n' {
					行++
				}
				i++
			}
			i += 2
			continue
		}
		// 字符串：单引号或双引号，支持 r'...' 原始串
		if c == '\'' || c == '"' {
			文, 宽, err := d读字符串(源[i:])
			if err != nil {
				return nil, fmt.Errorf("第 %d 行：%v", 行, err)
			}
			出 = append(出, d记号{d文本, 文, 行})
			i += 宽
			continue
		}
		if c == 'r' && i+1 < n && (源[i+1] == '\'' || 源[i+1] == '"') {
			q := 源[i+1]
			j := i + 2
			for j < n && 源[j] != q {
				j++
			}
			if j >= n {
				return nil, fmt.Errorf("第 %d 行：字符串未收束", 行)
			}
			出 = append(出, d记号{d文本, 源[i+2 : j], 行})
			i = j + 1
			continue
		}
		// 数字
		if c >= '0' && c <= '9' {
			起 := i
			是小 := false
			if c == '0' && i+1 < n && (源[i+1] == 'x' || 源[i+1] == 'X') {
				i += 2
				for i < n && (d是十六进制(源[i]) || 源[i] == '_') {
					i++
				}
				出 = append(出, d记号{d整数, 源[起:i], 行})
				continue
			}
			for i < n && (源[i] >= '0' && 源[i] <= '9' || 源[i] == '_') {
				i++
			}
			if i < n && 源[i] == '.' && i+1 < n && 源[i+1] >= '0' && 源[i+1] <= '9' {
				是小 = true
				i++
				for i < n && (源[i] >= '0' && 源[i] <= '9' || 源[i] == '_') {
					i++
				}
			}
			if i < n && (源[i] == 'e' || 源[i] == 'E') {
				是小 = true
				i++
				if i < n && (源[i] == '+' || 源[i] == '-') {
					i++
				}
				for i < n && 源[i] >= '0' && 源[i] <= '9' {
					i++
				}
			}
			文 := strings.ReplaceAll(源[起:i], "_", "")
			if 是小 {
				出 = append(出, d记号{d小数, 文, 行})
			} else {
				出 = append(出, d记号{d整数, 文, 行})
			}
			continue
		}
		// 标识符（含 Unicode，Dart 允许中文名）
		if c >= 0x80 {
			r, _ := utf8.DecodeRuneInString(源[i:])
			if unicode.IsLetter(r) || r == '_' {
				起 := i
				for i < n {
					rr, w := utf8.DecodeRuneInString(源[i:])
					if unicode.IsLetter(rr) || unicode.IsDigit(rr) || rr == '_' || rr == '$' {
						i += w
						continue
					}
					break
				}
				出 = append(出, d记号{d标识符, 源[起:i], 行})
				continue
			}
		}
		if c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			起 := i
			for i < n {
				cc := 源[i]
				if cc == '_' || cc == '$' || cc >= 'a' && cc <= 'z' || cc >= 'A' && cc <= 'Z' || cc >= '0' && cc <= '9' {
					i++
					continue
				}
				if cc >= 0x80 {
					r, w := utf8.DecodeRuneInString(源[i:])
					if unicode.IsLetter(r) || unicode.IsDigit(r) {
						i += w
						continue
					}
				}
				break
			}
			出 = append(出, d记号{d标识符, 源[起:i], 行})
			continue
		}
		// 符号（最长匹配）
		命中 := false
		for _, op := range d运算符 {
			if strings.HasPrefix(源[i:], op) {
				出 = append(出, d记号{d符号, op, 行})
				i += len(op)
				命中 = true
				break
			}
		}
		if 命中 {
			continue
		}
		r, _ := utf8.DecodeRuneInString(源[i:])
		return nil, fmt.Errorf("第 %d 行：无法识别的字符 %q", 行, string(r))
	}
	出 = append(出, d记号{d文末, "", 行})
	return 出, nil
}

func d是十六进制(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// d读字符串 读一个字面量字符串（处理转义与插值标记）。
// 返回的是原始内容：插值由发射器再解析（保持 `$名` 原样）。
func d读字符串(源 string) (string, int, error) {
	q := 源[0]
	if len(源) >= 6 && 源[1] == q && 源[2] == q {
		return "", 0, fmt.Errorf("UNSUPPORTED：三引号字符串不在 Dart 子集内")
	}
	var sb strings.Builder
	for i := 1; i < len(源); i++ {
		c := 源[i]
		if c == '\\' && i+1 < len(源) {
			i++
			switch 源[i] {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			case 'r':
				sb.WriteByte('\r')
			case '\\':
				sb.WriteByte('\\')
			case '\'':
				sb.WriteByte('\'')
			case '"':
				sb.WriteByte('"')
			case '0':
				sb.WriteByte(0)
			case '$':
				// \$ 是字面量美元符，不插值
				sb.WriteByte('$')
			default:
				sb.WriteByte('\\')
				sb.WriteByte(源[i])
			}
			continue
		}
		if c == q {
			return sb.String(), i + 1, nil
		}
		sb.WriteByte(c)
	}
	return "", 0, fmt.Errorf("字符串未收束")
}

// ── 语法树 ─────────────────────────────────────────────

type d式 struct {
	类 string // 数 / 字 / 文 / 名 / 括号 / 一元 / 二元 / 三元 / 调用 / 下标 / 字段 / 方法 / 列表 / 转换
	文 string
	运 string
	左 *d式
	右 *d式
	三 *d式 // 三元的中项
	参 []*d式
	行 int
}

type d句 struct {
	类  string // 声明 / 赋值 / 如果 / 只要 / 做只要 / 遍历C / 遍历in / 返回 / 停止 / 跳过 / 式 / 块
	名  string
	型  string
	式  *d式
	左  *d式 // 遍历C 的初值与步进、下标赋值目标
	右  *d式
	体  []*d句
	否则 []*d句
	行  int
}

type d参 struct {
	名 string
	型 string
}

type d项 struct {
	类 string // fn / const / 跳过
	名 string
	参 []d参
	果 string
	体 []*d句
	值 *d式
	行 int
}

type d程序 struct {
	项 []d项
}

// ── 语法分析 ───────────────────────────────────────────

type d分析 struct {
	记 []d记号
	i int
}

func (p *d分析) 当() d记号 { return p.记[p.i] }
func (p *d分析) 看(n int) d记号 {
	if p.i+n >= len(p.记) {
		return p.记[len(p.记)-1]
	}
	return p.记[p.i+n]
}
func (p *d分析) 进() d记号 {
	t := p.记[p.i]
	if p.i < len(p.记)-1 {
		p.i++
	}
	return t
}
func (p *d分析) 是(文 string) bool { return p.当().文 == 文 && 文 != "" }
func (p *d分析) 吃(文 string) bool {
	if p.是(文) {
		p.i++
		return true
	}
	return false
}
func (p *d分析) 期望(文 string) error {
	if p.是(文) {
		p.i++
		return nil
	}
	return fmt.Errorf("第 %d 行：期望 %q，实得 %q", p.当().行, 文, p.当().文)
}

// d类型词 Dart 的内置类型名。
var d类型词 = map[string]bool{
	"int": true, "double": true, "num": true, "bool": true,
	"String": true, "dynamic": true, "Object": true, "void": true,
	"var": true, "final": true, "const": true, "late": true,
}

// 读类型 尝试读一个类型名（可能是 `List<int>` 这样的泛型）；读不到返回 false。
// Dart 的类型名要么是内置类型词，要么首字母大写（Dart 的惯例，也是编译器强制）。
func (p *d分析) 读类型() (string, bool) {
	if p.当().类 != d标识符 {
		return "", false
	}
	名 := p.当().文
	首, _ := utf8.DecodeRuneInString(名)
	if !d类型词[名] && !unicode.IsUpper(首) {
		return "", false
	}
	p.i++
	if p.是("<") {
		深 := 0
		for p.当().类 != d文末 {
			if p.是("<") {
				深++
			}
			if p.是(">") {
				深--
				if 深 == 0 {
					p.i++
					break
				}
			}
			p.i++
		}
	}
	return 名, true
}

// 解析D 解析整个 Dart 程序。
func 解析D(记 []d记号) (*d程序, error) {
	p := &d分析{记: 记}
	程 := &d程序{}
	for p.当().类 != d文末 {
		if p.是("@") {
			// 注解：@override / @deprecated → 跳过到行内的标识符之后
			p.i++
			if p.当().类 == d标识符 {
				p.i++
			}
			continue
		}
		if p.当().类 == d标识符 && (p.当().文 == "import" || p.当().文 == "export" || p.当().文 == "part" || p.当().文 == "library") {
			for p.当().类 != d文末 && !p.是(";") {
				p.i++
			}
			p.吃(";")
			continue
		}
		if p.当().类 == d标识符 && p.当().文 == "library" {
			continue
		}
		if p.当().类 == d标识符 && (p.当().文 == "class" || p.当().文 == "mixin" || p.当().文 == "enum" || p.当().文 == "extension" || p.当().文 == "abstract") {
			return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：Dart 的 %s（记录/联合的自动映射尚未实现，见 docs/converter-dart.md）", p.当().行, p.当().文)
		}
		项, err := p.解析顶层()
		if err != nil {
			return nil, err
		}
		// main 里的顶层语句也可以直接写（Dart 不允许，但常量声明会走这里）
		if 项.类 != "跳过" {
			程.项 = append(程.项, 项)
		}
	}
	return 程, nil
}

// 解析顶层 解析一个 `类型 名(参数) { … }` 或 `类型 名 = 值;`。
func (p *d分析) 解析顶层() (d项, error) {
	行 := p.当().行
	项 := d项{行: 行}

	// 可选返回类型；若读不出类型（或读到的后面直接是 `(`），说明标识符本身就是函数名
	型 := ""
	if 存 := p.i; true {
		if 读, ok := p.读类型(); ok && p.当().类 == d标识符 {
			型 = 读
		} else {
			p.i = 存
		}
	}
	if p.当().类 != d标识符 {
		return 项, fmt.Errorf("第 %d 行：UNSUPPORTED：顶层项 %q 不在 Dart 子集内", 行, p.当().文)
	}
	名 := p.进().文

	if p.是("(") {
		p.i++
		var 参 []d参
		for !p.是(")") && p.当().类 != d文末 {
			参型 := ""
			if 存 := p.i; true {
				if 读, ok := p.读类型(); ok && p.当().类 == d标识符 {
					参型 = 读
				} else {
					p.i = 存
				}
			}
			参名 := ""
			if p.当().类 == d标识符 {
				参名 = p.进().文
			}
			if 参名 == "" {
				return 项, fmt.Errorf("第 %d 行：函数参数缺名字", p.当().行)
			}
			参 = append(参, d参{名: 参名, 型: 参型})
			if !p.吃(",") {
				break
			}
		}
		if err := p.期望(")"); err != nil {
			return 项, err
		}
		if p.是("{") {
			体, err := p.解析块()
			if err != nil {
				return 项, err
			}
			return d项{类: "fn", 名: 名, 参: 参, 果: 型, 体: 体, 行: 行}, nil
		}
		// `=> 表达式;` 形式
		if p.吃("=>") {
			值, err := p.解析式(0)
			if err != nil {
				return 项, err
			}
			p.吃(";")
			return d项{类: "fn", 名: 名, 参: 参, 果: 型, 体: []*d句{{类: "返回", 式: 值, 行: 行}}, 行: 行}, nil
		}
		return 项, fmt.Errorf("第 %d 行：函数 %s 缺函数体", 行, 名)
	}

	// 顶层常量：`const int X = 1;`
	p.吃("=")
	值, err := p.解析式(0)
	if err != nil {
		return 项, err
	}
	p.吃(";")
	return d项{类: "const", 名: 名, 果: 型, 值: 值, 行: 行}, nil
}

// 解析块 `{ … }` → 语句列表。
func (p *d分析) 解析块() ([]*d句, error) {
	if err := p.期望("{"); err != nil {
		return nil, err
	}
	var 体 []*d句
	for !p.是("}") && p.当().类 != d文末 {
		s, err := p.解析句()
		if err != nil {
			return nil, err
		}
		if s != nil {
			体 = append(体, s)
		}
	}
	if err := p.期望("}"); err != nil {
		return nil, err
	}
	return 体, nil
}

// 解析句 解析一条语句。
func (p *d分析) 解析句() (*d句, error) {
	行 := p.当().行
	if p.是("{") {
		体, err := p.解析块()
		if err != nil {
			return nil, err
		}
		return &d句{类: "块", 体: 体, 行: 行}, nil
	}
	if p.是(";") {
		p.i++
		return nil, nil
	}

	// 声明：可带 final/const/late/var 或类型名
	if p.当().类 == d标识符 {
		switch p.当().文 {
		case "final", "const", "late", "var":
			修饰 := p.进().文
			型 := ""
			if 存 := p.i; true {
				if 读, ok := p.读类型(); ok && p.当().类 == d标识符 {
					型 = 读
				} else {
					p.i = 存
				}
			}
			if p.当().类 != d标识符 {
				return nil, fmt.Errorf("第 %d 行：%s 之后缺变量名", 行, 修饰)
			}
			名 := p.进().文
			var 值 *d式
			if p.吃("=") {
				var err error
				值, err = p.解析式(0)
				if err != nil {
					return nil, err
				}
			}
			p.吃(";")
			return &d句{类: "声明", 名: 名, 型: 型, 式: 值, 行: 行}, nil
		case "if", "while", "do", "for", "return", "break", "continue":
			// 下面统一处理
		default:
			// `int x = 1;` / `List<int> a = [];`
			if 存 := p.i; true {
				型, ok := p.读类型()
				if !ok || p.当().类 != d标识符 {
					p.i = 存
				} else {
					名 := p.进().文
					var 值 *d式
					if p.吃("=") {
						var err error
						值, err = p.解析式(0)
						if err != nil {
							return nil, err
						}
					}
					p.吃(";")
					return &d句{类: "声明", 名: 名, 型: 型, 式: 值, 行: 行}, nil
				}
			}
		}
	}

	switch p.当().文 {
	case "if":
		return p.解析如果()
	case "while":
		p.i++
		p.吃("(")
		条, err := p.解析式(0)
		if err != nil {
			return nil, err
		}
		p.吃(")")
		体, err := p.解析句()
		if err != nil {
			return nil, err
		}
		return &d句{类: "只要", 式: 条, 体: []*d句{体}, 行: 行}, nil
	case "do":
		p.i++
		体, err := p.解析句()
		if err != nil {
			return nil, err
		}
		if err := p.期望("while"); err != nil {
			return nil, err
		}
		p.吃("(")
		条, err := p.解析式(0)
		if err != nil {
			return nil, err
		}
		p.吃(")")
		p.吃(";")
		return &d句{类: "做只要", 式: 条, 体: []*d句{体}, 行: 行}, nil
	case "for":
		return p.解析for()
	case "return":
		p.i++
		var 值 *d式
		if !p.是(";") {
			var err error
			值, err = p.解析式(0)
			if err != nil {
				return nil, err
			}
		}
		p.吃(";")
		return &d句{类: "返回", 式: 值, 行: 行}, nil
	case "break":
		p.i++
		p.吃(";")
		return &d句{类: "停止", 行: 行}, nil
	case "continue":
		p.i++
		p.吃(";")
		return &d句{类: "跳过", 行: 行}, nil
	}

	// 赋值 / 复合赋值 / 自增自减 / 表达式语句
	左, err := p.解析式(0)
	if err != nil {
		return nil, err
	}
	if p.是("=") {
		p.i++
		右, err := p.解析式(0)
		if err != nil {
			return nil, err
		}
		p.吃(";")
		return &d句{类: "赋值", 左: 左, 式: 右, 行: 行}, nil
	}
	if p.当().类 == d符号 {
		switch p.当().文 {
		case "+=", "-=", "*=", "/=", "%=", "~/=":
			运 := strings.TrimSuffix(p.进().文, "=")
			if 运 == "~" || 运 == "~/" {
				运 = "~/"
			}
			右, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			p.吃(";")
			return &d句{类: "赋值", 左: 左, 式: &d式{类: "二元", 运: 运, 左: 左, 右: 右, 行: 行}, 行: 行}, nil
		case "++", "--":
			加 := p.进().文 == "++"
			p.吃(";")
			运 := "+"
			if !加 {
				运 = "-"
			}
			if 左.类 == "名" {
				return &d句{类: "赋值", 左: 左, 式: &d式{类: "二元", 运: 运, 左: 左, 右: &d式{类: "数", 文: "1", 行: 行}, 行: 行}, 行: 行}, nil
			}
			if 左.类 == "字段" || 左.类 == "下标" {
				return &d句{类: "赋值", 左: 左, 式: &d式{类: "二元", 运: 运, 左: 左, 右: &d式{类: "数", 文: "1", 行: 行}, 行: 行}, 行: 行}, nil
			}
			return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：++/-- 的操作数不在子集内", 行)
		}
	}
	p.吃(";")
	return &d句{类: "式", 式: 左, 行: 行}, nil
}

// 解析如果 if (cond) stmt [else stmt]
func (p *d分析) 解析如果() (*d句, error) {
	行 := p.当().行
	p.i++
	if err := p.期望("("); err != nil {
		return nil, err
	}
	条, err := p.解析式(0)
	if err != nil {
		return nil, err
	}
	if err := p.期望(")"); err != nil {
		return nil, err
	}
	体, err := p.解析句()
	if err != nil {
		return nil, err
	}
	句 := &d句{类: "如果", 式: 条, 体: []*d句{体}, 行: 行}
	if p.吃("else") {
		if p.是("if") {
			内, err := p.解析如果()
			if err != nil {
				return nil, err
			}
			句.否则 = []*d句{内}
			return 句, nil
		}
		否, err := p.解析句()
		if err != nil {
			return nil, err
		}
		句.否则 = []*d句{否}
	}
	return 句, nil
}

// 解析for 两种形式：C 风格 `for (init; cond; step)` 与 `for (var x in 集合)`。
func (p *d分析) 解析for() (*d句, error) {
	行 := p.当().行
	p.i++
	if err := p.期望("("); err != nil {
		return nil, err
	}
	// 先看是不是 `for (var x in …)`
	if p.当().类 == d标识符 {
		存 := p.i
		if p.当().文 == "var" || p.当().文 == "final" || p.当().文 == "int" && p.看(1).类 == d标识符 {
			p.i++
		}
		if p.当().类 == d标识符 && p.看(1).文 == "in" {
			名 := p.进().文
			p.i++ // in
			集, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			if err := p.期望(")"); err != nil {
				return nil, err
			}
			体, err := p.解析句()
			if err != nil {
				return nil, err
			}
			return &d句{类: "遍历in", 名: 名, 式: 集, 体: []*d句{体}, 行: 行}, nil
		}
		p.i = 存
	}
	// C 风格：init; cond; step
	var 初 *d句
	if !p.是(";") {
		s, err := p.解析句()
		if err != nil {
			return nil, err
		}
		初 = s
	} else {
		p.i++
	}
	var 条 *d式
	if !p.是(";") {
		var err error
		条, err = p.解析式(0)
		if err != nil {
			return nil, err
		}
	}
	if err := p.期望(";"); err != nil {
		return nil, err
	}
	var 步 *d式
	if !p.是(")") {
		var err error
		步, err = p.解析式(0)
		if err != nil {
			return nil, err
		}
		// `i++` / `i--` 作为表达式
		if p.是("++") || p.是("--") {
			加 := p.进().文 == "++"
			运 := "+"
			if !加 {
				运 = "-"
			}
			步 = &d式{类: "二元", 运: 运, 左: 步, 右: &d式{类: "数", 文: "1", 行: 行}, 行: 行}
		}
	}
	if err := p.期望(")"); err != nil {
		return nil, err
	}
	体, err := p.解析句()
	if err != nil {
		return nil, err
	}
	return &d句{类: "遍历C", 左: 步, 式: 条, 体: []*d句{体}, 否则: []*d句{初}, 行: 行}, nil
}

// d优先级 Dart 二元运算符的绑定强度（数字越大越紧）。
func d优先级(op string) int {
	switch op {
	case "??":
		return 1
	case "||":
		return 2
	case "&&":
		return 3
	case "==", "!=":
		return 4
	case "<", ">", "<=", ">=":
		return 5
	case "|":
		return 6
	case "^":
		return 7
	case "&":
		return 8
	case "<<", ">>":
		return 9
	case "+", "-":
		return 10
	case "*", "/", "%", "~/":
		return 11
	}
	return 0
}

// 解析式 优先级爬升；三元 `? :` 单独在最低层处理。
func (p *d分析) 解析式(最小 int) (*d式, error) {
	左, err := p.解析一元()
	if err != nil {
		return nil, err
	}
	for {
		op := p.当()
		if op.类 != d符号 {
			break
		}
		// 三元
		if op.文 == "?" && 最小 <= 0 {
			p.i++
			中, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			if err := p.期望(":"); err != nil {
				return nil, err
			}
			右, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			左 = &d式{类: "三元", 左: 左, 三: 中, 右: 右, 行: op.行}
			continue
		}
		级 := d优先级(op.文)
		if 级 == 0 || 级 < 最小 {
			break
		}
		p.i++
		右, err := p.解析式(级 + 1)
		if err != nil {
			return nil, err
		}
		左 = &d式{类: "二元", 运: op.文, 左: 左, 右: 右, 行: op.行}
	}
	return 左, nil
}

// 解析一元 前缀运算符、字面量与前缀表达式。
func (p *d分析) 解析一元() (*d式, error) {
	t := p.当()
	if t.类 == d符号 {
		switch t.文 {
		case "-":
			p.i++
			子, err := p.解析一元()
			if err != nil {
				return nil, err
			}
			return &d式{类: "一元", 运: "-", 左: 子, 行: t.行}, nil
		case "!":
			p.i++
			子, err := p.解析一元()
			if err != nil {
				return nil, err
			}
			return &d式{类: "一元", 运: "!", 左: 子, 行: t.行}, nil
		case "~":
			p.i++
			子, err := p.解析一元()
			if err != nil {
				return nil, err
			}
			return &d式{类: "一元", 运: "~", 左: 子, 行: t.行}, nil
		case "++", "--":
			加 := t.文 == "++"
			p.i++
			子, err := p.解析一元()
			if err != nil {
				return nil, err
			}
			运 := "+"
			if !加 {
				运 = "-"
			}
			return &d式{类: "二元", 运: 运, 左: 子, 右: &d式{类: "数", 文: "1", 行: t.行}, 行: t.行}, nil
		}
	}
	return p.解析后缀()
}

// 解析后缀 初等表达式 + 后缀链（调用、下标、字段、方法）。
func (p *d分析) 解析后缀() (*d式, error) {
	t := p.当()
	var 基 *d式
	switch t.类 {
	case d整数:
		p.i++
		基 = &d式{类: "数", 文: d去后缀(t.文), 行: t.行}
	case d小数:
		p.i++
		基 = &d式{类: "字", 文: d去后缀(t.文), 行: t.行}
	case d文本:
		p.i++
		基 = &d式{类: "文", 文: t.文, 行: t.行}
	case d标识符:
		p.i++
		switch t.文 {
		case "true":
			基 = &d式{类: "真假", 文: "真", 行: t.行}
		case "false":
			基 = &d式{类: "真假", 文: "假", 行: t.行}
		case "null":
			基 = &d式{类: "数", 文: "0", 行: t.行}
		default:
			基 = &d式{类: "名", 文: t.文, 行: t.行}
		}
	case d符号:
		switch t.文 {
		case "(":
			// 函数字面量 / 闭包：`(int x) => x + 1`
			if p.看(1).类 == d标识符 && p.看(2).类 == d标识符 {
				return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：函数字面量与闭包不在 Dart 子集内（Serica 没有匿名函数）", t.行)
			}
			p.i++
			内, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			if err := p.期望(")"); err != nil {
				return nil, err
			}
			基 = &d式{类: "括号", 左: 内, 行: t.行}
		case "[":
			p.i++
			var 元 []*d式
			for !p.是("]") && p.当().类 != d文末 {
				一, err := p.解析式(0)
				if err != nil {
					return nil, err
				}
				元 = append(元, 一)
				if !p.吃(",") {
					break
				}
			}
			if err := p.期望("]"); err != nil {
				return nil, err
			}
			基 = &d式{类: "列表", 参: 元, 行: t.行}
		default:
			return nil, fmt.Errorf("第 %d 行：无法解析的表达式起点 %q", t.行, t.文)
		}
	default:
		return nil, fmt.Errorf("第 %d 行：表达式意外结束", t.行)
	}

	for {
		switch {
		case p.是("("):
			p.i++
			var 参 []*d式
			for !p.是(")") && p.当().类 != d文末 {
				一, err := p.解析式(0)
				if err != nil {
					return nil, err
				}
				参 = append(参, 一)
				if !p.吃(",") {
					break
				}
			}
			if err := p.期望(")"); err != nil {
				return nil, err
			}
			基 = &d式{类: "调用", 左: 基, 参: 参, 行: 基.行}
		case p.是("["):
			p.i++
			下, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			if err := p.期望("]"); err != nil {
				return nil, err
			}
			基 = &d式{类: "下标", 左: 基, 右: 下, 行: 基.行}
		case p.是("."):
			p.i++
			名 := ""
			if p.当().类 == d标识符 {
				名 = p.进().文
			} else {
				return nil, fmt.Errorf("第 %d 行：`.` 之后缺成员名", p.当().行)
			}
			if p.是("(") {
				p.i++
				var 参 []*d式
				for !p.是(")") && p.当().类 != d文末 {
					一, err := p.解析式(0)
					if err != nil {
						return nil, err
					}
					参 = append(参, 一)
					if !p.吃(",") {
						break
					}
				}
				if err := p.期望(")"); err != nil {
					return nil, err
				}
				基 = &d式{类: "方法", 文: 名, 左: 基, 参: 参, 行: 基.行}
				continue
			}
			基 = &d式{类: "字段", 文: 名, 左: 基, 行: 基.行}
		default:
			return 基, nil
		}
	}
}

// d去后缀 去掉 Dart 数字字面量的类型后缀（`1.5` 后面不会有后缀，`0x1f` 要转十进制）。
func d去后缀(s string) string {
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		if v, err := strconv.ParseInt(s[2:], 16, 64); err == nil {
			return strconv.FormatInt(v, 10)
		}
	}
	return s
}

// ConvertDart 把 Dart 文件转成 Serica 源码。
func ConvertDart(路径 string) (string, error) {
	源, err := os.ReadFile(路径)
	if err != nil {
		return "", fmt.Errorf("读文件失败：%v", err)
	}
	return 转换Dart源(string(源), 路径)
}

// 转换Dart源 把 Dart 源码转成 Serica 源码。
func 转换Dart源(源, 路径 string) (string, error) {
	记, err := d词法分析(源)
	if err != nil {
		return "", fmt.Errorf("转换失败：%s：%v", 路径, err)
	}
	程, err := 解析D(记)
	if err != nil {
		return "", fmt.Errorf("转换失败：%s：%v", 路径, err)
	}
	t := &d转换{
		程序:  程,
		已用名: map[string]bool{},
		变量:  map[string]*d变量{},
		函数:  map[string]*d函数项{},
		名缓存: map[string]string{},
		文件名: 路径,
	}
	出, err := t.转换()
	if err != nil {
		return "", fmt.Errorf("转换失败：%s：%v", 路径, err)
	}
	return 出, nil
}
