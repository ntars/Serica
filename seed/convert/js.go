// JS 前端（T-M7-03）：自写 JavaScript 词法/语法分析器，把 JS 子集翻成 Serica 源码。
//
// 设计要点（详见 PROGRESS.md「T-M7-03 JS 前端」段）：
//   - 不调用任何外部 JS 引擎做语法分析，词法与语法全部自写；
//   - 变量（含函数局部变量）一律提升成篇级全局：分支里出现容器段时会被提升成
//     独立函数，那个函数看不到外层局部作用域，只有全局变量能跨段共享；
//   - console.log 全部汇总进「输出值」文本缓冲，程序只有一个「输出：」语句；
//   - Serica 没有括号（§1.7.4）、下标 1 基（§8.4/§8.6），低优先级子式与复合
//     下标一律先落临时变量。
package convert

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// ============================ JS 词法 ============================

type js记号类 int

const (
	js文末 js记号类 = iota
	js标识符
	js数字
	js文本
	js符号
)

type js记号 struct {
	类   js记号类
	文   string
	行   int
	整   int64
	小   float64
	是小数 bool
}

func (t js记号) String() string {
	if t.类 == js文末 {
		return "文件末尾"
	}
	return t.文
}

// js运算符 长优先匹配。
var js运算符 = []string{
	">>>=", "...", "===", "!==", "**=", "<<=", ">>=", ">>>",
	"=>", "==", "!=", "<=", ">=", "&&", "||", "??", "++", "--",
	"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "**", "<<", ">>",
	"+", "-", "*", "/", "%", "=", "<", ">", "!", "&", "|", "^", "~", "?",
	":", ";", ",", ".", "(", ")", "[", "]", "{", "}",
}

type js词法 struct {
	源 string
	位 int
	行 int
	出 []js记号
}

// js词法分析 把 JS 源码切成记号流（注释丢弃）。
func js词法分析(源 string) ([]js记号, error) {
	l := &js词法{源: 源, 行: 1}
	if err := l.跑(); err != nil {
		return nil, err
	}
	l.出 = append(l.出, js记号{类: js文末, 行: l.行})
	return l.出, nil
}

func (l *js词法) 看() byte {
	if l.位 >= len(l.源) {
		return 0
	}
	return l.源[l.位]
}

func (l *js词法) 前(偏移 int) byte {
	if l.位+偏移 >= len(l.源) {
		return 0
	}
	return l.源[l.位+偏移]
}

func (l *js词法) 跑() error {
	for l.位 < len(l.源) {
		c := l.看()
		switch {
		case c == '\n':
			l.位++
			l.行++
		case c == ' ' || c == '\t' || c == '\r':
			l.位++
		case c == '/' && l.前(1) == '/':
			for l.位 < len(l.源) && l.看() != '\n' {
				l.位++
			}
		case c == '/' && l.前(1) == '*':
			起 := l.行
			l.位 += 2
			for l.位 < len(l.源) && !(l.看() == '*' && l.前(1) == '/') {
				if l.看() == '\n' {
					l.行++
				}
				l.位++
			}
			if l.位 >= len(l.源) {
				return fmt.Errorf("第 %d 行：块注释没有闭合（/* 缺少 */）", 起)
			}
			l.位 += 2
		case 是JS标识符首(c):
			l.标识符()
		case c >= '0' && c <= '9':
			if err := l.数字(); err != nil {
				return err
			}
		case c == '.' && l.前(1) >= '0' && l.前(1) <= '9':
			if err := l.数字(); err != nil {
				return err
			}
		case c == '"' || c == '\'':
			if err := l.文本(c); err != nil {
				return err
			}
		case c == '`':
			return fmt.Errorf("第 %d 行：不支持模板字符串（反引号），请改用普通字符串拼接", l.行)
		default:
			匹配 := ""
			for _, op := range js运算符 {
				if strings.HasPrefix(l.源[l.位:], op) {
					匹配 = op
					break
				}
			}
			if 匹配 == "" {
				return fmt.Errorf("第 %d 行：无法识别的字符「%c」", l.行, c)
			}
			l.位 += len(匹配)
			l.出 = append(l.出, js记号{类: js符号, 文: 匹配, 行: l.行})
		}
	}
	return nil
}

func 是JS标识符首(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func 是JS标识符体(c byte) bool {
	return 是JS标识符首(c) || (c >= '0' && c <= '9')
}

func (l *js词法) 标识符() {
	起 := l.位
	for l.位 < len(l.源) && 是JS标识符体(l.看()) {
		l.位++
	}
	l.出 = append(l.出, js记号{类: js标识符, 文: l.源[起:l.位], 行: l.行})
}

func (l *js词法) 数字() error {
	起 := l.位
	是小数 := false
	if l.看() == '0' && (l.前(1) == 'x' || l.前(1) == 'X') {
		l.位 += 2
		起数 := l.位
		for l.位 < len(l.源) && js是十六进制(l.看()) {
			l.位++
		}
		值, err := strconv.ParseInt(l.源[起数:l.位], 16, 64)
		if err != nil {
			return fmt.Errorf("第 %d 行：无法解析十六进制字面量 %s", l.行, l.源[起:l.位])
		}
		l.出 = append(l.出, js记号{类: js数字, 文: l.源[起:l.位], 行: l.行, 整: 值})
		return nil
	}
	for l.位 < len(l.源) {
		c := l.看()
		if c >= '0' && c <= '9' {
			l.位++
			continue
		}
		if c == '.' && !是小数 && l.前(1) != '.' {
			是小数 = true
			l.位++
			continue
		}
		if (c == 'e' || c == 'E') && l.位+1 < len(l.源) &&
			(l.前(1) >= '0' && l.前(1) <= '9' || ((l.前(1) == '+' || l.前(1) == '-') && l.前(2) >= '0' && l.前(2) <= '9')) {
			是小数 = true
			l.位 += 2
			continue
		}
		break
	}
	文 := l.源[起:l.位]
	if 是小数 {
		值, err := strconv.ParseFloat(文, 64)
		if err != nil {
			return fmt.Errorf("第 %d 行：无法解析小数字面量 %s", l.行, 文)
		}
		l.出 = append(l.出, js记号{类: js数字, 文: 文, 行: l.行, 小: 值, 是小数: true})
		return nil
	}
	值, err := strconv.ParseInt(文, 10, 64)
	if err != nil {
		return fmt.Errorf("第 %d 行：无法解析整数字面量 %s", l.行, 文)
	}
	l.出 = append(l.出, js记号{类: js数字, 文: 文, 行: l.行, 整: 值})
	return nil
}

func js是十六进制(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// 文本 解析字符串字面量，引号可以是 " 或 '。
func (l *js词法) 文本(引号 byte) error {
	起行 := l.行
	l.位++
	var b strings.Builder
	for {
		if l.位 >= len(l.源) || l.看() == '\n' {
			return fmt.Errorf("第 %d 行：字符串字面量没有闭合", 起行)
		}
		c := l.看()
		if c == 引号 {
			l.位++
			break
		}
		if c == '\\' {
			l.位++
			if l.位 >= len(l.源) {
				return fmt.Errorf("第 %d 行：转义不完整", 起行)
			}
			e := l.看()
			l.位++
			switch e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '0':
				b.WriteByte(0)
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'v':
				b.WriteByte('\v')
			case '\\':
				b.WriteByte('\\')
			case '\'':
				b.WriteByte('\'')
			case '"':
				b.WriteByte('"')
			case 'u':
				if l.位+4 > len(l.源) {
					return fmt.Errorf("第 %d 行：\\u 转义不完整", 起行)
				}
				码, err := strconv.ParseInt(l.源[l.位:l.位+4], 16, 32)
				if err != nil {
					return fmt.Errorf("第 %d 行：\\u 转义需要 4 位十六进制", 起行)
				}
				l.位 += 4
				b.WriteRune(rune(码))
			case '\n':
				l.行++
			default:
				b.WriteByte(e)
			}
			continue
		}
		b.WriteByte(c)
		l.位++
	}
	l.出 = append(l.出, js记号{类: js文本, 文: b.String(), 行: 起行})
	return nil
}

// ============================ JS 语法树 ============================

// js程 一个 JS 源文件：顶层语句 + 函数声明。
type js程 struct {
	语句 []js句
	函数 []*js函数
}

type js函数 struct {
	名  string
	参数 []string
	体  []js句
	行  int
}

type js声明 struct {
	名   string
	初值 *js式
	有初值 bool
	行   int
}

type js句 struct {
	类   string // 声明 表达式 如果 循环 对循环 遍历 返回 中断 继续 块 函数 空
	行   int
	声明们 []js声明
	名   string // 遍历变量 / 函数名
	条件  *js式
	体   []js句
	否则  []js句
	式   *js式
	更新  []js句
	迭代  *js式
	参数  []string
	初始  []js句
}

type js式 struct {
	类  string // 整数 小数 文本 真假 空值 名 数组 下标 成员 调用 二元 一元 赋值 三元 自增
	行  int
	文  string
	整  int64
	小  float64
	真  bool
	左  *js式
	右  *js式
	三  *js式
	参  []*js式
}

// ============================ JS 语法 ============================

type js解析器 struct {
	记 []js记号
	位 int
}

// js语法分析 把记号流解析成语句树。
func js语法分析(记 []js记号) (*js程, error) {
	p := &js解析器{记: 记}
	程 := &js程{}
	for p.当前().类 != js文末 {
		if p.是(";") {
			p.前进()
			continue
		}
		if p.是("function") {
			f, err := p.函数声明()
			if err != nil {
				return nil, err
			}
			程.函数 = append(程.函数, f)
			continue
		}
		句, err := p.语句()
		if err != nil {
			return nil, err
		}
		程.语句 = append(程.语句, 句)
	}
	return 程, nil
}

func (p *js解析器) 当前() js记号 { return p.记[p.位] }

func (p *js解析器) 看(偏移 int) js记号 {
	if p.位+偏移 >= len(p.记) {
		return p.记[len(p.记)-1]
	}
	return p.记[p.位+偏移]
}

func (p *js解析器) 前进() js记号 {
	t := p.记[p.位]
	if p.位 < len(p.记)-1 {
		p.位++
	}
	return t
}

func (p *js解析器) 是(文 string) bool {
	t := p.当前()
	return (t.类 == js符号 || t.类 == js标识符) && t.文 == 文
}

func (p *js解析器) 吃掉(文 string) bool {
	if p.是(文) {
		p.前进()
		return true
	}
	return false
}

func (p *js解析器) 期望(文 string) error {
	if p.吃掉(文) {
		return nil
	}
	return fmt.Errorf("第 %d 行：期望「%s」，实得「%s」", p.当前().行, 文, p.当前())
}

// 语句 解析一条语句。
func (p *js解析器) 语句() (js句, error) {
	t := p.当前()
	行 := t.行
	if t.类 == js符号 {
		switch t.文 {
		case "{":
			p.前进()
			体, err := p.语句组("}")
			if err != nil {
				return js句{}, err
			}
			return js句{类: "块", 行: 行, 体: 体}, nil
		case ";":
			p.前进()
			return js句{类: "空", 行: 行}, nil
		}
	}
	if t.类 == js标识符 {
		switch t.文 {
		case "let", "const", "var":
			p.前进()
			声明们, err := p.声明列表()
			if err != nil {
				return js句{}, err
			}
			p.吃掉(";")
			return js句{类: "声明", 行: 行, 声明们: 声明们}, nil
		case "if":
			return p.如果句()
		case "while":
			return p.当句()
		case "for":
			return p.对句()
		case "do":
			return js句{}, fmt.Errorf("第 %d 行：不支持 do-while，请改写成 while", 行)
		case "function":
			f, err := p.函数声明()
			if err != nil {
				return js句{}, err
			}
			return js句{类: "函数", 行: 行, 名: f.名, 参数: f.参数, 体: f.体}, nil
		case "return":
			p.前进()
			if p.吃掉(";") || p.当前().类 == js文末 || p.是("}") {
				return js句{类: "返回", 行: 行}, nil
			}
			式, err := p.表达式()
			if err != nil {
				return js句{}, err
			}
			p.吃掉(";")
			return js句{类: "返回", 行: 行, 式: 式}, nil
		case "break":
			p.前进()
			if p.当前().类 == js标识符 && !p.是(";") {
				return js句{}, fmt.Errorf("第 %d 行：不支持带标签的 break", 行)
			}
			p.吃掉(";")
			return js句{类: "中断", 行: 行}, nil
		case "continue":
			p.前进()
			if p.当前().类 == js标识符 && !p.是(";") {
				return js句{}, fmt.Errorf("第 %d 行：不支持带标签的 continue", 行)
			}
			p.吃掉(";")
			return js句{类: "继续", 行: 行}, nil
		case "class", "switch", "try", "throw", "with", "import", "export", "async", "await", "yield", "delete", "typeof", "instanceof", "void":
			return js句{}, fmt.Errorf("第 %d 行：不支持「%s」语句", 行, t.文)
		}
	}
	// 表达式语句
	式, err := p.表达式()
	if err != nil {
		return js句{}, err
	}
	p.吃掉(";")
	return js句{类: "表达式", 行: 行, 式: 式}, nil
}

// 语句组 解析到指定收尾符为止的一串语句。
func (p *js解析器) 语句组(收尾 string) ([]js句, error) {
	var 体 []js句
	for {
		if p.当前().类 == js文末 {
			return nil, fmt.Errorf("第 %d 行：语句块没有闭合（缺少「%s」）", p.当前().行, 收尾)
		}
		if p.是(收尾) {
			p.前进()
			return 体, nil
		}
		if p.是(";") {
			p.前进()
			continue
		}
		句, err := p.语句()
		if err != nil {
			return nil, err
		}
		体 = append(体, 句)
	}
}

// 声明列表 解析 `a = 1, b, c = f()` 这样的声明项序列（不含前导关键字）。
func (p *js解析器) 声明列表() ([]js声明, error) {
	var 出 []js声明
	for {
		t := p.当前()
		if t.类 != js标识符 {
			return nil, fmt.Errorf("第 %d 行：声明需要一个变量名，实得「%s」", t.行, t)
		}
		p.前进()
		项 := js声明{名: t.文, 行: t.行}
		if p.是("=") {
			p.前进()
			式, err := p.赋值式()
			if err != nil {
				return nil, err
			}
			项.初值 = 式
			项.有初值 = true
		}
		出 = append(出, 项)
		if !p.吃掉(",") {
			break
		}
	}
	return 出, nil
}

func (p *js解析器) 如果句() (js句, error) {
	行 := p.当前().行
	p.前进() // if
	if err := p.期望("("); err != nil {
		return js句{}, err
	}
	条件, err := p.表达式()
	if err != nil {
		return js句{}, err
	}
	if err := p.期望(")"); err != nil {
		return js句{}, err
	}
	真体, err := p.子句体()
	if err != nil {
		return js句{}, err
	}
	句 := js句{类: "如果", 行: 行, 条件: 条件, 体: 真体}
	if p.是("else") {
		p.前进()
		假体, err := p.子句体()
		if err != nil {
			return js句{}, err
		}
		句.否则 = 假体
	}
	return 句, nil
}

// 子句体 解析 if/while/for 后面那条语句；单条语句也包成一层块。
func (p *js解析器) 子句体() ([]js句, error) {
	if p.是("{") {
		p.前进()
		return p.语句组("}")
	}
	句, err := p.语句()
	if err != nil {
		return nil, err
	}
	return []js句{句}, nil
}

func (p *js解析器) 当句() (js句, error) {
	行 := p.当前().行
	p.前进() // while
	if err := p.期望("("); err != nil {
		return js句{}, err
	}
	条件, err := p.表达式()
	if err != nil {
		return js句{}, err
	}
	if err := p.期望(")"); err != nil {
		return js句{}, err
	}
	体, err := p.子句体()
	if err != nil {
		return js句{}, err
	}
	return js句{类: "循环", 行: 行, 条件: 条件, 体: 体}, nil
}

// 对句 解析 for(;;) 与 for (x of 数组)。
func (p *js解析器) 对句() (js句, error) {
	行 := p.当前().行
	p.前进() // for
	if err := p.期望("("); err != nil {
		return js句{}, err
	}
	// 空条件 for (;;)
	if p.是(";") {
		p.前进()
		var 条件 *js式
		if !p.是(";") {
			式, err := p.表达式()
			if err != nil {
				return js句{}, err
			}
			条件 = 式
		}
		if err := p.期望(";"); err != nil {
			return js句{}, err
		}
		更新, err := p.更新子句()
		if err != nil {
			return js句{}, err
		}
		if err := p.期望(")"); err != nil {
			return js句{}, err
		}
		体, err := p.子句体()
		if err != nil {
			return js句{}, err
		}
		return js句{类: "对循环", 行: 行, 条件: 条件, 更新: 更新, 体: 体}, nil
	}
	var 初始 []js句
	if p.是("let") || p.是("const") || p.是("var") {
		起 := p.当前().行
		p.前进()
		t := p.当前()
		if t.类 != js标识符 {
			return js句{}, fmt.Errorf("第 %d 行：for 的初始化需要一个变量名，实得「%s」", t.行, t)
		}
		p.前进()
		if p.是("of") {
			p.前进()
			迭代, err := p.表达式()
			if err != nil {
				return js句{}, err
			}
			if err := p.期望(")"); err != nil {
				return js句{}, err
			}
			体, err := p.子句体()
			if err != nil {
				return js句{}, err
			}
			return js句{类: "遍历", 行: 行, 名: t.文, 迭代: 迭代, 体: 体}, nil
		}
		if p.是("in") {
			return js句{}, fmt.Errorf("第 %d 行：不支持 for...in，请改用 for...of 遍历数组", 起)
		}
		项 := js声明{名: t.文, 行: t.行}
		if p.吃掉("=") {
			式, err := p.赋值式()
			if err != nil {
				return js句{}, err
			}
			项.初值 = 式
			项.有初值 = true
		}
		初始 = append(初始, js句{类: "声明", 行: 起, 声明们: []js声明{项}})
		for p.吃掉(",") {
			声明们, err := p.声明列表()
			if err != nil {
				return js句{}, err
			}
			初始 = append(初始, js句{类: "声明", 行: 起, 声明们: 声明们})
		}
	} else if !p.是(";") {
		式, err := p.表达式()
		if err != nil {
			return js句{}, err
		}
		初始 = append(初始, js句{类: "表达式", 行: 行, 式: 式})
	}
	if err := p.期望(";"); err != nil {
		return js句{}, err
	}
	var 条件 *js式
	if !p.是(";") {
		式, err := p.表达式()
		if err != nil {
			return js句{}, err
		}
		条件 = 式
	}
	if err := p.期望(";"); err != nil {
		return js句{}, err
	}
	更新, err := p.更新子句()
	if err != nil {
		return js句{}, err
	}
	if err := p.期望(")"); err != nil {
		return js句{}, err
	}
	体, err := p.子句体()
	if err != nil {
		return js句{}, err
	}
	return js句{类: "对循环", 行: 行, 条件: 条件, 体: 体, 更新: 更新, 声明们: nil, 初始: 初始}, nil
}

// 更新子句 解析 for 的第三段（逗号分隔的表达式列表）。
func (p *js解析器) 更新子句() ([]js句, error) {
	var 出 []js句
	if p.是(")") {
		return 出, nil
	}
	for {
		式, err := p.表达式()
		if err != nil {
			return nil, err
		}
		出 = append(出, js句{类: "表达式", 行: 式.行, 式: 式})
		if !p.吃掉(",") {
			break
		}
	}
	return 出, nil
}

func (p *js解析器) 函数声明() (*js函数, error) {
	行 := p.当前().行
	p.前进() // function
	t := p.当前()
	if t.类 != js标识符 {
		return nil, fmt.Errorf("第 %d 行：函数声明缺少名字（不支持匿名函数表达式）", 行)
	}
	p.前进()
	f := &js函数{名: t.文, 行: 行}
	if err := p.期望("("); err != nil {
		return nil, err
	}
	if !p.是(")") {
		for {
			a := p.当前()
			if a.类 != js标识符 {
				return nil, fmt.Errorf("第 %d 行：函数参数必须是简单变量名，实得「%s」", a.行, a)
			}
			p.前进()
			f.参数 = append(f.参数, a.文)
			if !p.吃掉(",") {
				break
			}
		}
	}
	if err := p.期望(")"); err != nil {
		return nil, err
	}
	if err := p.期望("{"); err != nil {
		return nil, err
	}
	体, err := p.语句组("}")
	if err != nil {
		return nil, err
	}
	f.体 = 体
	return f, nil
}

// ============================ 表达式 ============================

// 表达式 解析一个完整表达式（含赋值与逗号之外的全部二元运算）。
func (p *js解析器) 表达式() (*js式, error) {
	return p.赋值式()
}

func (p *js解析器) 赋值式() (*js式, error) {
	左, err := p.三元式()
	if err != nil {
		return nil, err
	}
	t := p.当前()
	if t.类 == js符号 {
		switch t.文 {
		case "=", "+=", "-=", "*=", "/=", "%=":
			p.前进()
			右, err := p.赋值式()
			if err != nil {
				return nil, err
			}
			return &js式{类: "赋值", 行: t.行, 文: t.文, 左: 左, 右: 右}, nil
		case "=>":
			return nil, fmt.Errorf("第 %d 行：不支持箭头函数（=>），请改写成 function 声明", t.行)
		}
	}
	return 左, nil
}

func (p *js解析器) 三元式() (*js式, error) {
	条件, err := p.或式()
	if err != nil {
		return nil, err
	}
	if p.是("?") {
		行 := p.当前().行
		p.前进()
		真, err := p.赋值式()
		if err != nil {
			return nil, err
		}
		if err := p.期望(":"); err != nil {
			return nil, err
		}
		假, err := p.赋值式()
		if err != nil {
			return nil, err
		}
		return &js式{类: "三元", 行: 行, 三: 条件, 左: 真, 右: 假}, nil
	}
	return 条件, nil
}

func (p *js解析器) 或式() (*js式, error) {
	左, err := p.与式()
	if err != nil {
		return nil, err
	}
	for p.是("||") {
		行 := p.当前().行
		p.前进()
		右, err := p.与式()
		if err != nil {
			return nil, err
		}
		左 = &js式{类: "二元", 行: 行, 文: "||", 左: 左, 右: 右}
	}
	return 左, nil
}

func (p *js解析器) 与式() (*js式, error) {
	左, err := p.等式()
	if err != nil {
		return nil, err
	}
	for p.是("&&") {
		行 := p.当前().行
		p.前进()
		右, err := p.等式()
		if err != nil {
			return nil, err
		}
		左 = &js式{类: "二元", 行: 行, 文: "&&", 左: 左, 右: 右}
	}
	return 左, nil
}

func (p *js解析器) 等式() (*js式, error) {
	左, err := p.关系式()
	if err != nil {
		return nil, err
	}
	for {
		t := p.当前()
		if t.类 != js符号 || (t.文 != "==" && t.文 != "!=" && t.文 != "===" && t.文 != "!==") {
			return 左, nil
		}
		p.前进()
		右, err := p.关系式()
		if err != nil {
			return nil, err
		}
		左 = &js式{类: "二元", 行: t.行, 文: t.文, 左: 左, 右: 右}
	}
}

func (p *js解析器) 关系式() (*js式, error) {
	左, err := p.加式()
	if err != nil {
		return nil, err
	}
	for {
		t := p.当前()
		if t.类 != js符号 || (t.文 != "<" && t.文 != ">" && t.文 != "<=" && t.文 != ">=") {
			return 左, nil
		}
		p.前进()
		右, err := p.加式()
		if err != nil {
			return nil, err
		}
		左 = &js式{类: "二元", 行: t.行, 文: t.文, 左: 左, 右: 右}
	}
}

func (p *js解析器) 加式() (*js式, error) {
	左, err := p.乘式()
	if err != nil {
		return nil, err
	}
	for {
		t := p.当前()
		if t.类 != js符号 || (t.文 != "+" && t.文 != "-") {
			return 左, nil
		}
		p.前进()
		右, err := p.乘式()
		if err != nil {
			return nil, err
		}
		左 = &js式{类: "二元", 行: t.行, 文: t.文, 左: 左, 右: 右}
	}
}

func (p *js解析器) 乘式() (*js式, error) {
	左, err := p.一元式()
	if err != nil {
		return nil, err
	}
	for {
		t := p.当前()
		if t.类 != js符号 || (t.文 != "*" && t.文 != "/" && t.文 != "%" && t.文 != "**") {
			return 左, nil
		}
		if t.文 == "**" {
			return nil, fmt.Errorf("第 %d 行：不支持幂运算 **（Serica 没有对应运算符）", t.行)
		}
		p.前进()
		右, err := p.一元式()
		if err != nil {
			return nil, err
		}
		左 = &js式{类: "二元", 行: t.行, 文: t.文, 左: 左, 右: 右}
	}
}

func (p *js解析器) 一元式() (*js式, error) {
	t := p.当前()
	if t.类 == js符号 {
		switch t.文 {
		case "!", "-", "+":
			p.前进()
			子, err := p.一元式()
			if err != nil {
				return nil, err
			}
			return &js式{类: "一元", 行: t.行, 文: t.文, 左: 子}, nil
		case "++", "--":
			return nil, fmt.Errorf("第 %d 行：++/-- 只支持作为独立语句", t.行)
		case "~":
			return nil, fmt.Errorf("第 %d 行：不支持按位取反 ~（按位运算在 llvm-ir 后端不一致）", t.行)
		case "[", "{", "(":
			// 落到后缀式
		}
	}
	if t.类 == js标识符 && t.文 == "new" {
		return nil, fmt.Errorf("第 %d 行：不支持 new（没有对象与构造器）", t.行)
	}
	左, err := p.后缀式()
	if err != nil {
		return nil, err
	}
	return 左, nil
}

func (p *js解析器) 后缀式() (*js式, error) {
	左, err := p.基本式()
	if err != nil {
		return nil, err
	}
	for {
		t := p.当前()
		if t.类 != js符号 {
			return 左, nil
		}
		switch t.文 {
		case "[":
			p.前进()
			下标, err := p.表达式()
			if err != nil {
				return nil, err
			}
			if err := p.期望("]"); err != nil {
				return nil, err
			}
			左 = &js式{类: "下标", 行: t.行, 左: 左, 右: 下标}
		case ".":
			p.前进()
			名 := p.当前()
			if 名.类 != js标识符 {
				return nil, fmt.Errorf("第 %d 行：成员访问缺少名字", 名.行)
			}
			p.前进()
			if p.是("(") {
				p.前进()
				实参, err := p.实参表(")")
				if err != nil {
					return nil, err
				}
				左 = &js式{类: "调用", 行: 名.行, 文: 名.文, 左: 左, 参: 实参}
				continue
			}
			左 = &js式{类: "成员", 行: 名.行, 文: 名.文, 左: 左}
		case "(":
			p.前进()
			实参, err := p.实参表(")")
			if err != nil {
				return nil, err
			}
			左 = &js式{类: "调用", 行: t.行, 左: 左, 参: 实参}
		case "++", "--":
			p.前进()
			左 = &js式{类: "自增", 行: t.行, 文: t.文, 左: 左}
		default:
			return 左, nil
		}
	}
}

func (p *js解析器) 实参表(收尾 string) ([]*js式, error) {
	var 出 []*js式
	if p.吃掉(收尾) {
		return 出, nil
	}
	for {
		if p.是("...") {
			return nil, fmt.Errorf("第 %d 行：不支持展开运算符 ...", p.当前().行)
		}
		式, err := p.表达式()
		if err != nil {
			return nil, err
		}
		出 = append(出, 式)
		if !p.吃掉(",") {
			break
		}
	}
	if err := p.期望(收尾); err != nil {
		return nil, err
	}
	return 出, nil
}

func (p *js解析器) 基本式() (*js式, error) {
	t := p.当前()
	switch t.类 {
	case js数字:
		p.前进()
		if t.是小数 {
			return &js式{类: "小数", 行: t.行, 小: t.小, 文: t.文}, nil
		}
		return &js式{类: "整数", 行: t.行, 整: t.整, 文: t.文}, nil
	case js文本:
		p.前进()
		return &js式{类: "文本", 行: t.行, 文: t.文}, nil
	case js标识符:
		switch t.文 {
		case "true":
			p.前进()
			return &js式{类: "真假", 行: t.行, 真: true}, nil
		case "false":
			p.前进()
			return &js式{类: "真假", 行: t.行}, nil
		case "null", "undefined":
			p.前进()
			return &js式{类: "空值", 行: t.行, 文: t.文}, nil
		case "typeof", "instanceof", "new", "delete", "void", "await", "yield":
			return nil, fmt.Errorf("第 %d 行：不支持「%s」表达式", t.行, t.文)
		}
		p.前进()
		return &js式{类: "名", 行: t.行, 文: t.文}, nil
	case js符号:
		switch t.文 {
		case "(":
			p.前进()
			// 箭头函数的参数表形如 (a, b) => …，这里提前给出明确错误。
			式, err := p.表达式()
			if err != nil {
				return nil, err
			}
			if p.是("=>") {
				return nil, fmt.Errorf("第 %d 行：不支持箭头函数（=>），请改写成 function 声明", t.行)
			}
			if err := p.期望(")"); err != nil {
				return nil, err
			}
			return 式, nil
		case "[":
			p.前进()
			项, err := p.实参表("]")
			if err != nil {
				return nil, err
			}
			return &js式{类: "数组", 行: t.行, 参: 项}, nil
		case "{":
			return nil, fmt.Errorf("第 %d 行：不支持对象字面量 {}（Serica 没有对象类型）", t.行)
		}
	}
	return nil, fmt.Errorf("第 %d 行：无法解析的表达式起点「%s」", t.行, t)
}

// ============================ 入口 ============================

// ConvertJS 把 JS 源文件转换成 Serica 源码（T-M7-03）。
func ConvertJS(路径 string) (string, error) {
	数据, err := os.ReadFile(路径)
	if err != nil {
		return "", fmt.Errorf("转换失败：读取 %s 失败：%v", 路径, err)
	}
	记, err := js词法分析(string(数据))
	if err != nil {
		return "", fmt.Errorf("转换失败：JS 词法分析失败：%v", err)
	}
	程, err := js语法分析(记)
	if err != nil {
		return "", fmt.Errorf("转换失败：JS 语法分析失败：%v", err)
	}
	t := &js转换{
		程:    程,
		已用名:  map[string]bool{},
		变量表:  map[string]*js变量{},
		函数表:  map[string]*js函数项{},
		说明:   map[string]string{},
		需辅助:  map[string]bool{},
		名字表:  map[string]string{},
		文件名:  strings.TrimSuffix(js文件名(路径), ".js"),
	}
	源码, err := t.转换()
	if err != nil {
		return "", fmt.Errorf("转换失败：%v", err)
	}
	return 源码, nil
}

// 文件名 取路径里的文件名部分。
func js文件名(路径 string) string {
	if i := strings.LastIndexByte(路径, '/'); i >= 0 {
		return 路径[i+1:]
	}
	return 路径
}