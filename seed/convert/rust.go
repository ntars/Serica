// Rust 前端（手册 §8.2 的 P2：Rust 排在「M7 后」）。
//
// 与 C 前端（T-M7-02）共用同一套落地策略：
//   - 自写 Rust 词法/语法分析器，不调用 rustc；
//   - 变量一律提升成篇级全局（`设定：`），因为分支里出现容器段会被提升成独立函数；
//   - `println!` 全部汇总进「输出值」文本缓冲，程序只有一个「输出：」段；
//   - Serica 无括号（§1.7.3），低优先级子式一律先落临时变量。
//
// **覆盖范围（明确划界，写进 docs/converter-rust.md）**：
//
//	支持 fn / struct / enum / const / use（忽略）/ let / if / else / while / for..in /
//	loop / break / continue / return / 赋值 / 复合赋值 / 调用 / println! / print!；
//	表达式支持 + - * / % 比较 && || ! & | ^ << >> 一元负 / as 转换 / 索引 / 字段 / 括号。
//
// **不转**（§8.8 的四类 + Rust 专有）：
//
//	impl / trait / 生命周期 / 闭包 / 迭代器适配器 / 宏（除 println!/print!）/ 模式匹配解构。
//	命中一律返回 UNSUPPORTED 错误，不产出半成品。
package convert

import (
	"fmt"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ============================ Rust 词法 ============================

type r记号类 int

const (
	r文末 r记号类 = iota
	r标识符
	r整数
	r小数
	r文本
	r字符
	r符号
)

type r记号 struct {
	类 r记号类
	文 string
	行 int
}

// r运算符 长优先。
var r运算符 = []string{
	"<<=", ">>=",
	"..=", "==", "!=", "<=", ">=", "&&", "||", "->", "=>", "::", "..",
	"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=",
	"+", "-", "*", "/", "%", "<", ">", "=", "!", "&", "|", "^", "~",
	"(", ")", "[", "]", "{", "}", ",", ";", ":", ".", "#", "?",
}

func r词法分析(源 string) ([]r记号, error) {
	var 出 []r记号
	行 := 1
	i := 0
	n := len(源)
	for i < n {
		c := 源[i]
		// 空白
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
		// 字符串
		if c == '"' {
			i++
			var sb strings.Builder
			for i < n && 源[i] != '"' {
				if 源[i] == '\\' && i+1 < n {
					switch 源[i+1] {
					case 'n':
						sb.WriteByte('\n')
					case 't':
						sb.WriteByte('\t')
					case '\\':
						sb.WriteByte('\\')
					case '"':
						sb.WriteByte('"')
					case '0':
						sb.WriteByte(0)
					default:
						sb.WriteByte(源[i+1])
					}
					i += 2
					continue
				}
				sb.WriteByte(源[i])
				i++
			}
			if i >= n {
				return nil, fmt.Errorf("第 %d 行：字符串未闭合", 行)
			}
			i++
			出 = append(出, r记号{r文本, sb.String(), 行})
			continue
		}
		// 字符字面量
		if c == '\'' {
			i++
			var v byte
			if i < n && 源[i] == '\\' && i+1 < n {
				switch 源[i+1] {
				case 'n':
					v = '\n'
				case 't':
					v = '\t'
				case '0':
					v = 0
				default:
					v = 源[i+1]
				}
				i += 2
			} else if i < n {
				v = 源[i]
				i++
			}
			if i < n && 源[i] == '\'' {
				i++
			}
			出 = append(出, r记号{r字符, string([]byte{v}), 行})
			continue
		}
		// 数字
		if c >= '0' && c <= '9' {
			起 := i
			是小 := false
			for i < n {
				ch := 源[i]
				if ch >= '0' && ch <= '9' || ch == '_' || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F' || ch == 'x' || ch == 'b' || ch == 'o' {
					i++
					continue
				}
				if ch == '.' && !是小 && i+1 < n && 源[i+1] >= '0' && 源[i+1] <= '9' {
					是小 = true
					i++
					continue
				}
				break
			}
			文 := 源[起:i]
			if 是小 {
				出 = append(出, r记号{r小数, 文, 行})
			} else {
				出 = append(出, r记号{r整数, 文, 行})
			}
			continue
		}
		// 标识符（Rust 允许 Unicode 标识符，中文名直接放行）
		if c >= 0x80 {
			r, 宽 := utf8.DecodeRuneInString(源[i:])
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
				起 := i
				for i < n {
					rr, w := utf8.DecodeRuneInString(源[i:])
					if unicode.IsLetter(rr) || unicode.IsDigit(rr) || rr == '_' {
						i += w
						continue
					}
					break
				}
				出 = append(出, r记号{r标识符, 源[起:i], 行})
				continue
			}
			_ = 宽
		}
		if c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			起 := i
			for i < n {
				ch := 源[i]
				if ch == '_' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' {
					i++
					continue
				}
				break
			}
			出 = append(出, r记号{r标识符, 源[起:i], 行})
			continue
		}
		// 符号
		匹配 := ""
		for _, op := range r运算符 {
			if i+len(op) <= n && 源[i:i+len(op)] == op {
				匹配 = op
				break
			}
		}
		if 匹配 == "" {
			return nil, fmt.Errorf("第 %d 行：无法识别的字符 %q", 行, string(c))
		}
		i += len(匹配)
		出 = append(出, r记号{r符号, 匹配, 行})
	}
	出 = append(出, r记号{r文末, "", 行})
	return 出, nil
}

// ============================ Rust 语法树 ============================

// 结构字面量的一个字段：Point { x: 1, y: 2 } 里的 x: 1
type r字面段 struct {
	名 string
	值 *r式
}

type r式 struct {
	类 string // 数 字 文 字符 名 二元 一元 调用 索引 字段 括号 as 结构
	文 string
	运 string
	左 *r式
	右 *r式
	参 []*r式
	段 []r字面段 // 结构字面量的字段（类=="结构"）
	行 int
}

type r句 struct {
	类  string // let 赋值 如果 只要 遍历 无限 返回 停止 跳过 式 匹配赋值
	名  string
	型  string
	式  *r式
	体  []*r句
	否则 []*r句
	臂  []*r臂 // 类==匹配赋值 时的 match 分支
	行  int
}

// r臂 是 Rust `match` 的一个分支：模式 + 表达式（或块）。
// Serica 没有表达式位置的匹配（§1.6 句式 12 是容器段），所以 match 只能
// 出现在「赋给某个名字」的位置，分支体一律变成对该名字的赋值。
type r臂 struct {
	模式 string // 有值 / 无值 / 其他 / 字面量
	绑定 string // `Some(v)` 里的 v；空表示无绑定
	体  []*r句
	行  int
}

type r参 struct {
	名 string
	型 string
}

type r项 struct {
	类 string // fn struct enum const
	名 string
	参 []r参
	果 string
	体 []*r句
	值 *r式
	段 []r参 // struct 字段 / enum 变体（名 + 型；无载荷变体 型=""）
	行 int
}

type r程序 struct {
	项 []r项
}

// ============================ 语法分析 ============================

type r分析 struct {
	记  []r记号
	i  int
	结构 map[string]bool // 已声明的 struct 名（用于区分结构字面量与 match 花括号）
}

func (p *r分析) 当() r记号 { return p.记[p.i] }
func (p *r分析) 看(n int) r记号 {
	if p.i+n < len(p.记) {
		return p.记[p.i+n]
	}
	return p.记[len(p.记)-1]
}
func (p *r分析) 进() r记号 { t := p.记[p.i]; p.i++; return t }
func (p *r分析) 是(文 string) bool {
	// 同时匹配符号与标识符文本：`mut`、`as`、`in` 这类关键字不是符号。
	// 文末记号的 文 是空串，不会被误匹配（调用方传的都不是空串）。
	return p.当().文 == 文 && 文 != ""
}
func (p *r分析) 吃(文 string) bool {
	if p.是(文) {
		p.i++
		return true
	}
	return false
}
func (p *r分析) 期望(文 string) error {
	if !p.吃(文) {
		return fmt.Errorf("第 %d 行：期望 %q，实得 %q", p.当().行, 文, p.当().文)
	}
	return nil
}

// 解析R 解析整个 Rust 程序。
func 解析R(记 []r记号) (*r程序, error) {
	p := &r分析{记: 记, 结构: map[string]bool{}}
	// 预扫描：登记 struct 名，后续解析表达式时据此区分 `Point { ... }` 与 `match c { ... }`
	for i := 0; i+1 < len(记); i++ {
		if 记[i].类 == r标识符 && 记[i].文 == "struct" && 记[i+1].类 == r标识符 {
			p.结构[记[i+1].文] = true
		}
	}
	程 := &r程序{}
	for p.当().类 != r文末 {
		// 跳过属性 #[...] 与可见性 pub
		if p.是("#") {
			p.i++
			if p.是("[") {
				for p.当().类 != r文末 && !p.是("]") {
					p.i++
				}
				p.吃("]")
			}
			continue
		}
		if p.当().类 == r标识符 && p.当().文 == "pub" {
			p.i++
			continue
		}
		if p.当().类 == r标识符 && p.当().文 == "use" {
			for p.当().类 != r文末 && !p.是(";") {
				p.i++
			}
			p.吃(";")
			continue
		}
		if p.当().类 == r标识符 && p.当().文 == "fn" {
			项, err := p.解析函数()
			if err != nil {
				return nil, err
			}
			程.项 = append(程.项, 项)
			continue
		}
		if p.当().类 == r标识符 && p.当().文 == "const" {
			p.i++
			if p.当().类 == r标识符 && p.当().文 == "fn" {
				项, err := p.解析函数()
				if err != nil {
					return nil, err
				}
				程.项 = append(程.项, 项)
				continue
			}
			// const 名: 型 = 值;
			p.i++
			名 := p.进().文
			p.吃(":")
			型 := p.解析类型名()
			项 := r项{类: "const", 名: 名, 果: 型, 行: p.当().行}
			if p.吃("=") {
				值, err := p.解析式(0)
				if err != nil {
					return nil, err
				}
				项.值 = 值
			}
			p.吃(";")
			程.项 = append(程.项, 项)
			continue
		}
		if p.当().类 == r标识符 && (p.当().文 == "struct" || p.当().文 == "enum") {
			类 := p.进().文
			名 := p.进().文
			行 := p.当().行
			// 跳过泛型参数 <...>
			if p.是("<") {
				深 := 0
				for p.当().类 != r文末 {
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
			项 := r项{类: 类, 名: 名, 行: 行}
			// struct → Serica 记录；enum → Serica 联合（R-SER-198 后两者都有完整表示）
			if p.吃("{") {
				for p.当().类 != r文末 && !p.是("}") {
					if p.吃(",") {
						continue
					}
					// 跳过 #[...] 属性
					if p.是("#") {
						for p.当().类 != r文末 && !p.是("]") {
							p.i++
						}
						p.吃("]")
						continue
					}
					字段名 := p.进().文
					if 字段名 == "" {
						return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：%s %s 体里出现非标识符", 行, 类, 名)
					}
					字段型 := ""
					if 类 == "struct" {
						if !p.吃(":") {
							return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：struct %s 的字段 %s 缺类型标注", 行, 名, 字段名)
						}
						字段型 = p.解析类型名()
					} else if p.是("(") { // enum 变体携带类型：大值(i64)
						p.i++
						字段型 = p.解析类型名()
						// 多载荷元组变体（A(i64, i64)）在 Serica 联合里没有对应物，
						// 静默只取第一个类型就是静默降级，必须报错（§8.8）
						if p.是(",") {
							return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：enum %s 的变体 %s 带多个载荷（元组变体未覆盖）", 行, 名, 字段名)
						}
						p.吃(")")
					}
					项.段 = append(项.段, r参{名: 字段名, 型: 字段型})
					// 跳到逗号/右花括号（容忍类型里的复杂写法）
					for p.当().类 != r文末 && !p.是(",") && !p.是("}") {
						p.i++
					}
				}
				p.吃("}")
			} else {
				// tuple struct / unit enum 等形态：体上是 (...) 或 ;，暂不支持
				for p.当().类 != r文末 && !p.是(";") {
					p.i++
				}
				p.吃(";")
				return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：Rust 的 %s %s 不是花括号体形态（tuple struct 未覆盖）", 行, 类, 名)
			}
			程.项 = append(程.项, 项)
			continue
		}
		return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：顶层项 %q 不在 Rust 子集内", p.当().行, p.当().文)
	}
	return 程, nil
}

func (p *r分析) 解析类型名() string {
	// 类型可能带 & / mut / 泛型参数；这里只取主名
	for p.是("&") {
		p.i++
	}
	if p.当().类 == r标识符 && p.当().文 == "mut" {
		p.i++
	}
	名 := p.进().文
	// 泛型参数要留下来：`Option<i64>` → `可选〈整数〉` 全靠内层类型
	if p.是("<") {
		p.i++
		var 参 []string
		for p.当().类 != r文末 {
			if p.是(">") {
				p.i++
				break
			}
			参 = append(参, p.解析类型名())
			if p.吃(",") {
				continue
			}
			if p.是(">") {
				p.i++
				break
			}
		}
		if len(参) > 0 {
			名 = 名 + "<" + strings.Join(参, ",") + ">"
		}
	}
	// 跳过引用生命周期 'a
	if p.当().类 == r字符 {
		p.i++
	}
	return 名
}

func (p *r分析) 解析函数() (r项, error) {
	行 := p.当().行
	p.进() // fn
	项 := r项{类: "fn", 行: 行}
	项.名 = p.进().文
	if err := p.期望("("); err != nil {
		return 项, err
	}
	for !p.是(")") && p.当().类 != r文末 {
		p.吃("&")
		p.吃("mut")
		名 := p.进().文
		p.吃(":")
		型 := p.解析类型名()
		项.参 = append(项.参, r参{名, 型})
		if !p.吃(",") {
			break
		}
	}
	if err := p.期望(")"); err != nil {
		return 项, err
	}
	if p.吃("->") {
		项.果 = p.解析类型名()
	}
	// 跳过 where 子句
	if p.当().类 == r标识符 && p.当().文 == "where" {
		for p.当().类 != r文末 && !p.是("{") {
			p.i++
		}
	}
	if err := p.期望("{"); err != nil {
		return 项, err
	}
	体, err := p.解析句组()
	if err != nil {
		return 项, err
	}
	项.体 = 体
	return 项, nil
}

func (p *r分析) 解析句组() ([]*r句, error) {
	var 出 []*r句
	for p.当().类 != r文末 && !p.是("}") {
		s, err := p.解析句()
		if err != nil {
			return nil, err
		}
		if s != nil {
			出 = append(出, s)
		}
	}
	if err := p.期望("}"); err != nil {
		return nil, err
	}
	return 出, nil
}

func (p *r分析) 解析句() (*r句, error) {
	t := p.当()
	行 := t.行
	if t.类 == r标识符 {
		switch t.文 {
		case "let":
			p.i++
			p.吃("mut")
			名 := p.进().文
			型 := ""
			if p.吃(":") {
				型 = p.解析类型名()
			}
			var 值 *r式
			var err error
			if p.吃("=") {
				// `let x = match e { … };` — 表达式位置的 match 提升成匹配段
				if p.当().类 == r标识符 && p.当().文 == "match" {
					被匹配, 臂表, err := p.解析匹配臂()
					if err != nil {
						return nil, err
					}
					p.吃(";")
					return &r句{类: "匹配赋值", 名: 名, 型: 型, 式: 被匹配, 臂: 臂表, 行: 行}, nil
				}
				值, err = p.解析式(0)
				if err != nil {
					return nil, err
				}
			}
			p.吃(";")
			return &r句{类: "let", 名: 名, 型: 型, 式: 值, 行: 行}, nil
		case "if":
			return p.解析如果()
		case "while":
			p.i++
			条, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			if err := p.期望("{"); err != nil {
				return nil, err
			}
			体, err := p.解析句组()
			if err != nil {
				return nil, err
			}
			return &r句{类: "只要", 式: 条, 体: 体, 行: 行}, nil
		case "loop":
			p.i++
			if err := p.期望("{"); err != nil {
				return nil, err
			}
			体, err := p.解析句组()
			if err != nil {
				return nil, err
			}
			return &r句{类: "无限", 体: 体, 行: 行}, nil
		case "for":
			p.i++
			名 := p.进().文
			if p.当().类 == r标识符 && p.当().文 == "in" {
				p.i++
			}
			起, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			if !p.吃("..") && !p.吃("..=") {
				return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：for 只支持 `起..止` 区间形式", 行)
			}
			止, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			if err := p.期望("{"); err != nil {
				return nil, err
			}
			体, err := p.解析句组()
			if err != nil {
				return nil, err
			}
			return &r句{类: "遍历", 名: 名, 式: 起, 体: 体, 行: 行, 否则: []*r句{{类: "止", 式: 止}}}, nil
		case "return":
			p.i++
			var 值 *r式
			var err error
			if !p.是(";") {
				值, err = p.解析式(0)
				if err != nil {
					return nil, err
				}
			}
			p.吃(";")
			return &r句{类: "返回", 式: 值, 行: 行}, nil
		case "break":
			p.i++
			p.吃(";")
			return &r句{类: "停止", 行: 行}, nil
		case "continue":
			p.i++
			p.吃(";")
			return &r句{类: "跳过", 行: 行}, nil
		}
	}
	// 赋值 / 复合赋值 / 表达式语句
	左, err := p.解析式(0)
	if err != nil {
		return nil, err
	}
	if p.当().类 == r符号 {
		switch p.当().文 {
		case "=":
			p.i++
			if p.当().类 == r标识符 && p.当().文 == "match" {
				被匹配, 臂表, err := p.解析匹配臂()
				if err != nil {
					return nil, err
				}
				p.吃(";")
				return &r句{类: "匹配赋值", 名: 左.文, 式: 被匹配, 臂: 臂表, 行: 行}, nil
			}
			右, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			p.吃(";")
			return &r句{类: "赋值", 名: 左.文, 式: 右, 行: 行}, nil
		case "+=", "-=", "*=", "/=", "%=":
			运 := strings.TrimSuffix(p.进().文, "=")
			右, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			p.吃(";")
			合 := &r式{类: "二元", 运: 运, 左: 左, 右: 右, 行: 行}
			return &r句{类: "赋值", 名: 左.文, 式: 合, 行: 行}, nil
		}
	}
	p.吃(";")
	return &r句{类: "式", 式: 左, 行: 行}, nil
}

// 解析如果let 把 `if let Some(x) = e { … } else { … }` 翻成 `匹配：e。`
//
// Serica 侧的对应关系（§1.8.2.2）：`可选` 的两个内置成员是 `有值`/`无值`，
// 载荷成员名是 `值`，所以 Rust 里的绑定名 x 在 Serica 里就是 `e的值`——
// 体里所有对 x 的引用被替换成这个字段访问，不需要引入新变量。
func (p *r分析) 解析如果let(行 int) (*r句, error) {
	p.进() // let
	if p.当().类 != r标识符 {
		return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：`if let` 缺少变体名", 行)
	}
	变体 := p.当().文
	p.进()
	绑定 := ""
	if p.当().类 == r符号 && p.当().文 == "(" {
		p.进()
		if p.当().类 != r标识符 {
			return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：`if let` 的绑定名必须是标识符", 行)
		}
		绑定 = p.当().文
		p.进()
		p.吃(")")
	}
	p.吃("=")
	式, err := p.解析式(0)
	if err != nil {
		return nil, err
	}
	if 式.类 != "名" {
		return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：`if let` 的被匹配值必须是变量（Serica 的匹配只接受名字）", 行)
	}
	if err := p.期望("{"); err != nil {
		return nil, err
	}
	体, err := p.解析句组()
	if err != nil {
		return nil, err
	}
	var 否 []*r句
	if p.当().类 == r标识符 && p.当().文 == "else" {
		p.进()
		if p.当().类 == r标识符 && p.当().文 == "if" {
			return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：`else if` 形式的 if let 未覆盖；拆成两个独立的 if let", 行)
		}
		if err := p.期望("{"); err != nil {
			return nil, err
		}
		否, err = p.解析句组()
		if err != nil {
			return nil, err
		}
	}
	// 有值分支里的绑定名替换成 `e的值`
	有值, 无值 := 体, 否
	if 变体 == "None" {
		// `if let None = e`：条件成立的是无值分支
		有值, 无值 = 否, 体
	}
	if 绑定 != "" && len(有值) > 0 {
		替换标识符语句组(有值, 绑定, &r式{类: "字段", 左: 式, 文: "值", 行: 行})
	}
	return &r句{类: "匹配可选", 名: 式.文, 体: 有值, 否则: 无值, 行: 行}, nil
}

// 替换标识符语句组 把语句组里所有对 名 的引用换成 换（递归进分支与循环体）。
func 替换标识符语句组(句组 []*r句, 名 string, 换 *r式) {
	for _, 句 := range 句组 {
		替换标识符句(句, 名, 换)
	}
}

func 替换标识符句(句 *r句, 名 string, 换 *r式) {
	if 句 == nil {
		return
	}
	替换标识符式(句.式, 名, 换)
	替换标识符语句组(句.体, 名, 换)
	替换标识符语句组(句.否则, 名, 换)
}

func 替换标识符式(e *r式, 名 string, 换 *r式) {
	if e == nil {
		return
	}
	if e.类 == "名" && e.文 == 名 {
		*e = *换
		return
	}
	替换标识符式(e.左, 名, 换)
	替换标识符式(e.右, 名, 换)
	for _, 参 := range e.参 {
		替换标识符式(参, 名, 换)
	}
	for i := range e.段 {
		替换标识符式(e.段[i].值, 名, 换)
	}
}

// 解析匹配臂 读 `match <名字> { 模式 => 体, … }`。
//
// 只收变量作为被匹配值：Serica 的 `匹配：<项>。` 只接受名字（§1.6 句式 12）。
// 分支体如果是块，按语句组处理；如果是表达式，落成一条「记为」。
func (p *r分析) 解析匹配臂() (*r式, []*r臂, error) {
	行 := p.当().行
	p.进() // match
	被匹配, err := p.解析式(0)
	if err != nil {
		return nil, nil, err
	}
	if 被匹配.类 != "名" {
		return nil, nil, fmt.Errorf("第 %d 行：UNSUPPORTED：`match` 的被匹配值必须是变量（Serica 的匹配只接受名字）", 行)
	}
	if err := p.期望("{"); err != nil {
		return nil, nil, err
	}
	var 臂表 []*r臂
	for p.当().类 != r文末 && !p.是("}") {
		var 臂 r臂
		臂.行 = p.当().行
		switch {
		case p.当().类 == r符号 && p.当().文 == "_":
			p.进()
			臂.模式 = "其他"
		case p.当().类 == r标识符:
			名 := p.进().文
			if p.是("(") {
				p.进()
				if p.当().类 != r标识符 {
					return nil, nil, fmt.Errorf("第 %d 行：UNSUPPORTED：`match` 的模式绑定必须是标识符", 臂.行)
				}
				臂.绑定 = p.进().文
				if p.吃(",") { // Some(v, w) 之类的多载荷还没覆盖
					return nil, nil, fmt.Errorf("第 %d 行：UNSUPPORTED：`match` 的多载荷模式未覆盖", 臂.行)
				}
				if err := p.期望(")"); err != nil {
					return nil, nil, err
				}
				臂.模式 = 名
			} else {
				臂.模式 = 名
			}
		default:
			// 字面量模式：走表达式解析，取文本当情形值
			字面, err := p.解析式(0)
			if err != nil {
				return nil, nil, err
			}
			臂.模式 = 字面.文
		}
		if err := p.期望("=>"); err != nil {
			return nil, nil, err
		}
		if p.是("{") {
			p.进()
			体, err := p.解析句组()
			if err != nil {
				return nil, nil, err
			}
			臂.体 = 体
		} else {
			式, err := p.解析式(0)
			if err != nil {
				return nil, nil, err
			}
			臂.体 = []*r句{{类: "式", 式: 式, 行: 臂.行}}
		}
		臂表 = append(臂表, &臂)
		p.吃(",")
	}
	if err := p.期望("}"); err != nil {
		return nil, nil, err
	}
	return 被匹配, 臂表, nil
}

func (p *r分析) 解析如果() (*r句, error) {
	行 := p.当().行
	p.进() // if
	// `if let Some(x) = e { … }` → Serica 的 `匹配` 段（§1.8.2.2 可选只有匹配一条判别路）
	if p.当().类 == r标识符 && p.当().文 == "let" {
		return p.解析如果let(行)
	}
	条, err := p.解析式(0)
	if err != nil {
		return nil, err
	}
	if err := p.期望("{"); err != nil {
		return nil, err
	}
	体, err := p.解析句组()
	if err != nil {
		return nil, err
	}
	句 := &r句{类: "如果", 式: 条, 体: 体, 行: 行}
	if p.当().类 == r标识符 && p.当().文 == "else" {
		p.i++
		if p.当().类 == r标识符 && p.当().文 == "if" {
			内, err := p.解析如果()
			if err != nil {
				return nil, err
			}
			句.否则 = []*r句{内}
			return 句, nil
		}
		if err := p.期望("{"); err != nil {
			return nil, err
		}
		否体, err := p.解析句组()
		if err != nil {
			return nil, err
		}
		句.否则 = 否体
	}
	return 句, nil
}

// Rust 运算符优先级（数字大 = 更紧）。
func r优先级(op string) int {
	switch op {
	case "||":
		return 1
	case "&&":
		return 2
	case "==", "!=", "<", ">", "<=", ">=":
		return 3
	case "|":
		return 4
	case "^":
		return 5
	case "&":
		return 6
	case "<<", ">>":
		return 7
	case "+", "-":
		return 8
	case "*", "/", "%":
		return 9
	}
	return 0
}

func (p *r分析) 解析式(最低 int) (*r式, error) {
	左, err := p.解析一元()
	if err != nil {
		return nil, err
	}
	for {
		// `as` 比所有二元运算符都紧，而且要在循环**里**处理：
		// 放到循环外面的话 `a as f64 / b as f64` 只吃掉第一个 as 就返回，
		// 剩下的 `/ b as f64` 留给上层，报「期望 ")"，实得 "/"」
		if p.当().类 == r标识符 && p.当().文 == "as" {
			p.i++
			型 := p.解析类型名()
			左 = &r式{类: "as", 文: 型, 左: 左, 行: 左.行}
			continue
		}
		t := p.当()
		if t.类 != r符号 {
			break
		}
		级 := r优先级(t.文)
		if 级 == 0 || 级 <= 最低 {
			break
		}
		p.i++
		右, err := p.解析式(级)
		if err != nil {
			return nil, err
		}
		左 = &r式{类: "二元", 运: t.文, 左: 左, 右: 右, 行: t.行}
	}
	return 左, nil
}

func (p *r分析) 解析一元() (*r式, error) {
	t := p.当()
	if t.类 == r符号 {
		switch t.文 {
		case "-":
			p.i++
			子, err := p.解析一元()
			if err != nil {
				return nil, err
			}
			return &r式{类: "一元", 运: "-", 左: 子, 行: t.行}, nil
		case "!":
			p.i++
			子, err := p.解析一元()
			if err != nil {
				return nil, err
			}
			return &r式{类: "一元", 运: "!", 左: 子, 行: t.行}, nil
		case "&":
			// 引用在 Serica 侧无对应物：&x 直接取 x（GC 管理，无借用）
			p.i++
			p.吃("mut")
			return p.解析一元()
		case "(":
			p.i++
			内, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			if err := p.期望(")"); err != nil {
				return nil, err
			}
			return &r式{类: "括号", 左: 内, 行: t.行}, nil
		}
	}
	return p.解析后缀()
}

func (p *r分析) 解析后缀() (*r式, error) {
	t := p.当()
	var 基 *r式
	switch t.类 {
	case r整数:
		p.i++
		基 = &r式{类: "数", 文: 去Rust后缀(t.文), 行: t.行}
	case r小数:
		p.i++
		基 = &r式{类: "字", 文: 去Rust后缀(t.文), 行: t.行}
	case r文本:
		p.i++
		基 = &r式{类: "文", 文: t.文, 行: t.行}
	case r字符:
		p.i++
		基 = &r式{类: "字符", 文: t.文, 行: t.行}
	case r标识符:
		p.i++
		if t.文 == "true" {
			基 = &r式{类: "真假", 文: "真", 行: t.行}
		} else if t.文 == "false" {
			基 = &r式{类: "真假", 文: "假", 行: t.行}
		} else {
			基 = &r式{类: "名", 文: t.文, 行: t.行}
		}
	case r符号:
		if t.文 == "(" {
			p.i++
			内, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			if err := p.期望(")"); err != nil {
				return nil, err
			}
			基 = &r式{类: "括号", 左: 内, 行: t.行}
		} else {
			if t.文 == "{" {
				return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：match/if-let 表达式不在 Rust 转换子集内（Serica 用匹配：段表达，见 docs/converter-rust.md）", t.行)
			}
			return nil, fmt.Errorf("第 %d 行：无法解析的表达式起点 %q", t.行, t.文)
		}
	default:
		return nil, fmt.Errorf("第 %d 行：表达式意外结束", t.行)
	}
	// 后缀：宏 / 调用 / 索引 / 字段 / 方法调用
	for {
		if p.是("!") && 基.类 == "名" && (p.看(1).文 == "(" || p.看(1).文 == "[") {
			闭 := ")"
			if p.看(1).文 == "[" {
				闭 = "]"
			}
			p.i++ // !
			p.i++ // ( 或 [
			var 参 []*r式
			for !p.是(闭) && p.当().类 != r文末 {
				一, err := p.解析式(0)
				if err != nil {
					return nil, err
				}
				参 = append(参, 一)
				if !p.吃(",") {
					break
				}
			}
			if err := p.期望(闭); err != nil {
				return nil, err
			}
			基 = &r式{类: "宏", 文: 基.文, 参: 参, 行: 基.行}
			continue
		}
		if p.是("(") {
			p.i++
			var 参 []*r式
			for !p.是(")") && p.当().类 != r文末 {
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
			基 = &r式{类: "调用", 左: 基, 参: 参, 行: 基.行}
			continue
		}
		if p.是("[") {
			p.i++
			下, err := p.解析式(0)
			if err != nil {
				return nil, err
			}
			if err := p.期望("]"); err != nil {
				return nil, err
			}
			基 = &r式{类: "索引", 左: 基, 右: 下, 行: 基.行}
			continue
		}
		// enum 变体路径：Color::Red → 联合成员构造（§1.8.2.2）
		if p.是("::") {
			p.i++
			变体名 := p.进().文
			基 = &r式{类: "变体", 文: 基.文, 左: nil, 运: 变体名, 行: 基.行}
			continue
		}
		// struct 字面量：Point { x: 1, y: 2 } → Serica 记录构造（§1.7.3）
		// 只认已登记的 struct：否则 match c { ... } 的花括号会被误判成字面量
		if p.是("{") && 基.类 == "名" && p.结构[基.文] {
			p.i++
			var 段 []r字面段
			for p.当().类 != r文末 && !p.是("}") {
				if p.吃(",") {
					continue
				}
				字段名 := p.进().文
				if !p.吃(":") {
					return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：结构字面量字段 %s 缺冒号", p.当().行, 字段名)
				}
				值, err := p.解析式(0)
				if err != nil {
					return nil, err
				}
				段 = append(段, r字面段{名: 字段名, 值: 值})
			}
			if err := p.期望("}"); err != nil {
				return nil, err
			}
			基 = &r式{类: "结构", 文: 基.文, 段: 段, 行: 基.行}
			continue
		}
		if p.是(".") {
			p.i++
			名 := p.进().文
			// 方法调用：x.len() / x.as_str() / x.push(y) / x.to_string()
			if p.是("(") {
				p.i++
				var 参 []*r式
				for !p.是(")") && p.当().类 != r文末 {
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
				基 = &r式{类: "方法", 文: 名, 左: 基, 参: 参, 行: 基.行}
				continue
			}
			基 = &r式{类: "字段", 文: 名, 左: 基, 行: 基.行}
			continue
		}
		break
	}
	return 基, nil
}

// 去Rust后缀 去掉整数字面量的类型后缀与下划线分隔（1_000i64 → 1000）。
func 去Rust后缀(s string) string {
	s = strings.ReplaceAll(s, "_", "")
	// 0x / 0b / 0o 前缀保留十六进制能解析；十进制去掉 i64/u32 这类后缀
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		return s
	}
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
		i++
	}
	return s[:i]
}

// ConvertRust 转换一个 Rust 源文件。
func ConvertRust(路径 string) (string, error) {
	源, err := os.ReadFile(路径)
	if err != nil {
		return "", fmt.Errorf("读取 Rust 源文件失败：%v", err)
	}
	return 转换Rust源(string(源), 路径)
}

// 转换Rust源 从字符串源码转换（便于测试）。
func 转换Rust源(源, 路径 string) (string, error) {
	记, err := r词法分析(源)
	if err != nil {
		return "", fmt.Errorf("转换失败：%s：%v", 路径, err)
	}
	程, err := 解析R(记)
	if err != nil {
		return "", fmt.Errorf("转换失败：%s：%v", 路径, err)
	}
	t := &r转换{
		程序:  程,
		已用名: map[string]bool{},
		变量:  map[string]*r变量{},
		变量序: nil,
		函数:  map[string]*r函数项{},
		名缓存: map[string]string{},
		结构名: map[string]bool{},
		临时序: 0,
		文件名: 路径,
	}
	出, err := t.转换()
	if err != nil {
		return "", fmt.Errorf("转换失败：%s：%v", 路径, err)
	}
	return 出, nil
}
