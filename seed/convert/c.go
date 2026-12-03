// C 前端（T-M7-02）：自写 C 词法/语法分析器，把 C 程序翻成 Serica 源码。
//
// 设计要点（详见 PROGRESS.md「T-M7-02 C 前端」段）：
//   - 不调用任何外部 C 编译器做语法分析，全部自写；
//   - 变量（含函数局部变量）一律提升成篇级全局：分支里出现容器段时会被提升成
//     独立函数，那个函数看不到外层局部作用域，只有全局变量能跨段共享；
//   - printf 全部汇总进「输出值」文本缓冲，程序只有一个「输出：」语句；
//   - Serica 没有括号（§1.7.4）、下标 1 基（§8.4/§8.6），低优先级子式与复合
//     下标一律先落临时变量。
package convert

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// ============================ C 词法 ============================

type c记号类 int

const (
	c文末 c记号类 = iota
	c标识符
	c整数字面
	c小数字面
	c文本字面
	c字符字面
	c符号
)

type c记号 struct {
	类 c记号类
	文 string
	行 int
	整 int64
	小 float64
}

func (t c记号) String() string {
	if t.类 == c文末 {
		return "文件末尾"
	}
	return t.文
}

// C 运算符，长优先匹配。
var c运算符 = []string{
	"<<=", ">>=",
	"++", "--", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=",
	"==", "!=", "<=", ">=", "&&", "||", "<<", ">>", "->",
	"+", "-", "*", "/", "%", "=", "<", ">", "!", "&", "|", "^", "~",
	"?", ":", ";", ",", "(", ")", "[", "]", "{", "}", ".",
}

type c词法 struct {
	源  string
	位  int
	行  int
	宏  map[string]string
	展开 map[string]bool
	出  []c记号
}

// c词法分析 把 C 源码切成记号流（注释丢弃，预处理指令按需处理）。
func c词法分析(源 string) ([]c记号, error) {
	l := &c词法{源: 源, 行: 1, 宏: map[string]string{}, 展开: map[string]bool{}}
	if err := l.跑(); err != nil {
		return nil, err
	}
	l.出 = append(l.出, c记号{类: c文末, 行: l.行})
	return l.出, nil
}

func (l *c词法) 看() byte {
	if l.位 >= len(l.源) {
		return 0
	}
	return l.源[l.位]
}

func (l *c词法) 前(偏移 int) byte {
	if l.位+偏移 >= len(l.源) {
		return 0
	}
	return l.源[l.位+偏移]
}

// 行首 判断当前位置是否在逻辑行首（忽略行首空白）。
func (l *c词法) 行首() bool {
	i := l.位
	for i > 0 {
		c := l.源[i-1]
		if c == '\n' {
			return true
		}
		if c != ' ' && c != '\t' && c != '\r' {
			return false
		}
		i--
	}
	return true
}

func (l *c词法) 跑() error {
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
		case c == '#' && l.行首():
			if err := l.预处理(); err != nil {
				return err
			}
		case 是C标识符首(c):
			l.标识符()
		case c >= '0' && c <= '9':
			if err := l.数字(); err != nil {
				return err
			}
		case c == '.' && l.前(1) >= '0' && l.前(1) <= '9':
			if err := l.数字(); err != nil {
				return err
			}
		case c == '"':
			if err := l.文本(); err != nil {
				return err
			}
		case c == '\'':
			if err := l.字符(); err != nil {
				return err
			}
		default:
			匹配 := ""
			for _, op := range c运算符 {
				if strings.HasPrefix(l.源[l.位:], op) {
					匹配 = op
					break
				}
			}
			if 匹配 == "" {
				return fmt.Errorf("第 %d 行：无法识别的字符「%c」", l.行, c)
			}
			l.位 += len(匹配)
			l.出 = append(l.出, c记号{类: c符号, 文: 匹配, 行: l.行})
		}
	}
	return nil
}

func 是C标识符首(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func 是C标识符体(c byte) bool {
	return 是C标识符首(c) || (c >= '0' && c <= '9')
}

func (l *c词法) 标识符() {
	起 := l.位
	for l.位 < len(l.源) && 是C标识符体(l.看()) {
		l.位++
	}
	名 := l.源[起:l.位]
	// 对象式常量宏：直接按记号流展开（只支持不带参数的宏）
	if 体, ok := l.宏[名]; ok && !l.展开[名] {
		if 记, err := c词法分析(体); err == nil {
			l.展开[名] = true
			for _, t := range 记 {
				if t.类 != c文末 {
					t.行 = l.行
					l.出 = append(l.出, t)
				}
			}
			l.展开[名] = false
			return
		}
	}
	l.出 = append(l.出, c记号{类: c标识符, 文: 名, 行: l.行})
}

func (l *c词法) 数字() error {
	起 := l.位
	是小数 := false
	if l.看() == '0' && (l.前(1) == 'x' || l.前(1) == 'X') {
		l.位 += 2
		for l.位 < len(l.源) && 是十六进制(l.看()) {
			l.位++
		}
		文 := l.源[起:l.位]
		l.跳过后缀()
		值, err := strconv.ParseInt(文[2:], 16, 64)
		if err != nil {
			return fmt.Errorf("第 %d 行：无法解析十六进制字面量 %s", l.行, 文)
		}
		l.出 = append(l.出, c记号{类: c整数字面, 文: 文, 行: l.行, 整: 值})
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
	l.跳过后缀()
	if 是小数 {
		值, err := strconv.ParseFloat(文, 64)
		if err != nil {
			return fmt.Errorf("第 %d 行：无法解析小数字面量 %s", l.行, 文)
		}
		l.出 = append(l.出, c记号{类: c小数字面, 文: 文, 行: l.行, 小: 值})
		return nil
	}
	值, err := strconv.ParseInt(文, 10, 64)
	if err != nil {
		return fmt.Errorf("第 %d 行：无法解析整数字面量 %s", l.行, 文)
	}
	l.出 = append(l.出, c记号{类: c整数字面, 文: 文, 行: l.行, 整: 值})
	return nil
}

func 是十六进制(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func (l *c词法) 跳过后缀() {
	for l.位 < len(l.源) {
		switch l.看() {
		case 'u', 'U', 'l', 'L', 'f', 'F':
			l.位++
		default:
			return
		}
	}
}

func (l *c词法) 文本() error {
	起行 := l.行
	l.位++ // 开引号
	var b strings.Builder
	for {
		if l.位 >= len(l.源) || l.看() == '\n' {
			return fmt.Errorf("第 %d 行：文本字面量没有闭合（缺少引号）", 起行)
		}
		c := l.看()
		if c == '"' {
			l.位++
			break
		}
		if c == '\\' {
			文, 增行, err := l.转义()
			if err != nil {
				return err
			}
			b.WriteString(文)
			l.行 += 增行
			continue
		}
		b.WriteByte(c)
		l.位++
	}
	l.出 = append(l.出, c记号{类: c文本字面, 文: b.String(), 行: l.行})
	return nil
}

// 转义 解析反斜杠转义，返回实际文本。
func (l *c词法) 转义() (string, int, error) {
	l.位++ // 反斜杠
	if l.位 >= len(l.源) {
		return "", 0, fmt.Errorf("第 %d 行：转义不完整", l.行)
	}
	c := l.看()
	l.位++
	switch c {
	case 'n':
		return "\n", 0, nil
	case 't':
		return "\t", 0, nil
	case 'r':
		return "\r", 0, nil
	case '0':
		return "\x00", 0, nil
	case '\\':
		return "\\", 0, nil
	case '\'':
		return "'", 0, nil
	case '"':
		return "\"", 0, nil
	case 'a':
		return "\a", 0, nil
	case 'b':
		return "\b", 0, nil
	case 'f':
		return "\f", 0, nil
	case 'v':
		return "\v", 0, nil
	case '\n':
		return "", 1, nil // 续行
	}
	return string(c), 0, nil
}

func (l *c词法) 字符() error {
	起行 := l.行
	l.位++
	var 文 string
	if l.看() == '\\' {
		s, 增行, err := l.转义()
		if err != nil {
			return err
		}
		文 = s
		l.行 += 增行
	} else {
		if l.位 >= len(l.源) {
			return fmt.Errorf("第 %d 行：字符字面量没有闭合", 起行)
		}
		文 = string([]rune(l.源[l.位:])[0])
		l.位 += len(文)
	}
	if l.看() != '\'' {
		return fmt.Errorf("第 %d 行：字符字面量没有闭合（缺少 '）", 起行)
	}
	l.位++
	码 := int64(0)
	for _, r := range 文 {
		码 = int64(r)
		break
	}
	l.出 = append(l.出, c记号{类: c字符字面, 文: 文, 行: l.行, 整: 码})
	return nil
}

// 预处理 处理 # 开头的指令。#include/#pragma 跳过，#define 记对象式常量宏，
// #undef 删除宏；其余（含 #if/#ifdef）明确报错，不静默降级。
func (l *c词法) 预处理() error {
	起行 := l.行
	l.位++ // #
	for l.看() == ' ' || l.看() == '\t' {
		l.位++
	}
	起 := l.位
	for l.位 < len(l.源) && 是C标识符体(l.看()) {
		l.位++
	}
	指令 := l.源[起:l.位]
	余 := l.取到行末()
	switch 指令 {
	case "include", "pragma", "line":
		return nil
	case "define":
		return l.记宏(起行, 余)
	case "undef":
		名 := strings.TrimSpace(余)
		delete(l.宏, 名)
		return nil
	case "":
		return nil
	}
	return fmt.Errorf("第 %d 行：不支持预处理指令 #%s（只支持 #include/#pragma/#define 常量宏/#undef）", 起行, 指令)
}

func (l *c词法) 取到行末() string {
	起 := l.位
	for l.位 < len(l.源) && l.看() != '\n' {
		if l.看() == '\\' && l.前(1) == '\n' {
			l.位 += 2
			l.行++
			continue
		}
		l.位++
	}
	return l.源[起:l.位]
}

func (l *c词法) 记宏(行 int, 余 string) error {
	余 = strings.TrimSpace(余)
	i := 0
	for i < len(余) && 是C标识符体(余[i]) {
		i++
	}
	名 := 余[:i]
	if 名 == "" {
		return fmt.Errorf("第 %d 行：#define 缺少宏名", 行)
	}
	体 := strings.TrimSpace(余[i:])
	if strings.HasPrefix(体, "(") {
		return fmt.Errorf("第 %d 行：不支持带参数的宏 %s(...)（只支持对象式常量宏）", 行, 名)
	}
	if 体 == "" {
		return fmt.Errorf("第 %d 行：#define %s 没有值", 行, 名)
	}
	l.宏[名] = 体
	return nil
}

// ============================ C 语法树 ============================

type c式 struct {
	类 string // 整数/小数/文本/字符/名/调用/下标/一元/二元/三元/赋值/后缀
	行 int
	名 string
	文 string
	整 int64
	小 float64
	算 string
	左 *c式
	右 *c式
	三 *c式
	参 []*c式
}

// c情形 是 switch 的一个分支：`case <常量>: …` 或 `default: …`。
// Serica 的匹配段（§1.6 句式 12）正好是同一形状，所以 switch 直接落成匹配。
type c情形 struct {
	值 string // 情形常量；空表示 default
	体 []*c句
	行 int
}

type c句 struct {
	情形  []*c情形 // 类==匹配 时的分支（switch）
	类   string // 块/声明/表达式/如果/循环/做/返回/中断/继续/空/匹配
	行   int
	式   *c式
	体   []*c句
	否则  []*c句
	条件  *c式
	步进  []*c句
	声明类 *c声明
	声明项 []c声明项
	基类型 string
}

type c声明项 struct {
	名     string
	行     int
	维     []int
	有初值   bool
	初值    *c式
	有数组初值 bool
	数组初值  []*c式
	文本初值  string
	有文本初值 bool
}

type c声明 struct {
	基 string // 整数/小数/文本/真假
	行 int
	项 []c声明项
}

type c参数 struct {
	名  string
	类型 string
}

type c函数 struct {
	名  string
	行  int
	返回 string // 整数/小数/文本/空
	参数 []c参数
	体  []*c句
}

// c字段 是 struct 的一个成员：`int a;` / `double b[3];`
type c字段 struct {
	名 string
	行 int
	基 string // Serica 类型词（整数/小数/文本/真假/结构:名）
	维 []int
}

// c记录 是 `struct S { … };`——对应 Serica 的 `记录：S。`（§1.8.3）
type c记录 struct {
	名  string
	行  int
	字段 []c字段
}

type c程序 struct {
	全局 []c声明
	记录 []*c记录
	函数 []*c函数
}

// ============================ C 语法分析 ============================

type c语法 struct {
	记 []c记号
	位 int
}

func 解析C(记 []c记号) (*c程序, error) {
	p := &c语法{记: 记}
	return p.程序()
}

func (p *c语法) 当前() c记号 { return p.记[p.位] }

func (p *c语法) 看(偏移 int) c记号 {
	if p.位+偏移 >= len(p.记) {
		return p.记[len(p.记)-1]
	}
	return p.记[p.位+偏移]
}

func (p *c语法) 进() c记号 {
	t := p.记[p.位]
	if p.位 < len(p.记)-1 {
		p.位++
	}
	return t
}

func (p *c语法) 是(文 string) bool {
	t := p.当前()
	return t.类 == c符号 && t.文 == 文
}

func (p *c语法) 吃(文 string) bool {
	if p.是(文) {
		p.进()
		return true
	}
	return false
}

func (p *c语法) 期望(文 string) error {
	if !p.吃(文) {
		return fmt.Errorf("第 %d 行：期望「%s」，实得「%s」", p.当前().行, 文, p.当前())
	}
	return nil
}

func (p *c语法) 标识符() (string, error) {
	t := p.当前()
	if t.类 != c标识符 {
		return "", fmt.Errorf("第 %d 行：期望标识符，实得「%s」", t.行, t)
	}
	p.进()
	return t.文, nil
}

// C 类型关键字。
var c类型词 = map[string]bool{
	"void": true, "char": true, "short": true, "int": true, "long": true,
	"float": true, "double": true, "signed": true, "unsigned": true,
	"_Bool": true, "bool": true, "size_t": true,
}

var c修饰词 = map[string]bool{
	"const": true, "static": true, "extern": true, "register": true,
	"volatile": true, "inline": true, "auto": true,
}

// 类型前缀 读一串类型/修饰关键字，返回归一后的 Serica 类型与原始写法。
func (p *c语法) 类型前缀() (string, bool, error) {
	行 := p.当前().行
	有双 := false
	有浮 := false
	有字符 := false
	有真 := false
	有void := false
	见过 := false
	for {
		t := p.当前()
		if t.类 != c标识符 {
			break
		}
		switch {
		case c修饰词[t.文]:
			p.进()
			continue
		case c类型词[t.文]:
			见过 = true
			p.进()
			switch t.文 {
			case "unsigned":
				// 无符号与有符号在 Serica 侧都是 整数（64 位），不做区分
			case "long", "short", "signed", "int", "size_t":
			case "double":
				有双 = true
			case "float":
				有浮 = true
			case "char":
				有字符 = true
			case "_Bool", "bool":
				有真 = true
			case "void":
				有void = true
			}
			continue
		}
		break
	}
	if !见过 {
		// `struct S`：结构体是用具名类型，Serica 侧是 `记录：S。`
		if p.当前().类 == c标识符 && p.当前().文 == "struct" {
			保存 := p.位
			p.进()
			if p.当前().类 == c标识符 {
				名 := p.进().文
				return "结构:" + 名, true, nil
			}
			p.位 = 保存
			return "", false, fmt.Errorf("第 %d 行：struct 后缺少结构体名", 行)
		}
		if p.是("*") {
			return "", false, fmt.Errorf("第 %d 行：指针类型缺少基础类型", 行)
		}
		return "", false, nil
	}
	switch {
	case 有void:
		return "空", true, nil
	case 有真:
		return "真假", true, nil
	case 有浮 || 有双:
		return "小数", true, nil
	case 有字符:
		return "字符", true, nil
	}
	return "整数", true, nil
}

// 结构体定义 读 `struct S { int a; double b[3]; };`。
func (p *c语法) 结构体定义() (*c记录, error) {
	行 := p.当前().行
	p.进() // struct
	名 := p.进().文
	if !p.吃("{") {
		return nil, fmt.Errorf("第 %d 行：struct %s 缺少 {", 行, 名)
	}
	记 := &c记录{名: 名, 行: 行}
	for !p.吃("}") {
		if p.当前().类 == c文末 {
			return nil, fmt.Errorf("第 %d 行：struct %s 缺少 }", 行, 名)
		}
		if p.吃(";") {
			continue
		}
		基, 有类型, err := p.类型前缀()
		if err != nil {
			return nil, err
		}
		if !有类型 {
			return nil, fmt.Errorf("第 %d 行：struct %s 的字段缺少类型（实得「%s」）", p.当前().行, 名, p.当前())
		}
		if strings.HasPrefix(基, "结构:") {
			return nil, fmt.Errorf("第 %d 行：struct %s 的嵌套结构体字段未覆盖", p.当前().行, 名)
		}
		for {
			if p.是("*") {
				return nil, fmt.Errorf("第 %d 行：struct %s 的指针字段未覆盖", p.当前().行, 名)
			}
			字名 := p.进().文
			字 := c字段{名: 字名, 行: p.当前().行, 基: 基}
			for p.吃("[") {
				n, err := p.常量()
				if err != nil {
					return nil, err
				}
				if !p.吃("]") {
					return nil, fmt.Errorf("第 %d 行：字段 %s 的数组维度缺少 ]", 字.行, 字名)
				}
				字.维 = append(字.维, n)
			}
			记.字段 = append(记.字段, 字)
			if !p.吃(",") {
				break
			}
		}
		if !p.吃(";") {
			return nil, fmt.Errorf("第 %d 行：struct %s 的字段声明缺少 ;", p.当前().行, 名)
		}
	}
	p.吃(";") // `};`
	if len(记.字段) == 0 {
		return nil, fmt.Errorf("第 %d 行：struct %s 没有字段（Serica 的记录至少要一个字段）", 行, 名)
	}
	return 记, nil
}

// 程序 解析顶层：全局声明与函数定义。
func (p *c语法) 程序() (*c程序, error) {
	出 := &c程序{}
	for p.当前().类 != c文末 {
		if p.吃(";") {
			continue
		}
		// `struct S { … };` 在类型前缀 之前截下来：它没有「变量名」
		if p.当前().类 == c标识符 && p.当前().文 == "struct" &&
			p.看(1).类 == c标识符 && p.看(2).文 == "{" {
			记, err := p.结构体定义()
			if err != nil {
				return nil, err
			}
			出.记录 = append(出.记录, 记)
			continue
		}
		基, 有类型, err := p.类型前缀()
		if err != nil {
			return nil, err
		}
		if !有类型 {
			t := p.当前()
			return nil, fmt.Errorf("第 %d 行：顶层只支持函数定义与全局变量声明（实得「%s」）；"+
				"struct/union/typedef/枚举等构造不在 T-M7-02 支持范围", t.行, t)
		}
		// 函数定义或声明？
		保存 := p.位
		指针数 := 0
		for p.是("*") {
			指针数++
			p.进()
		}
		名 := ""
		if p.当前().类 == c标识符 {
			名 = p.进().文
		}
		if 名 != "" && p.是("(") {
			参, err := p.参数表()
			if err != nil {
				return nil, err
			}
			if p.吃(";") {
				continue // 函数原型：忽略（C 里只是声明）
			}
			if !p.是("{") {
				return nil, fmt.Errorf("第 %d 行：函数 %s 缺少函数体", p.当前().行, 名)
			}
			体, err := p.块()
			if err != nil {
				return nil, err
			}
			返回 := 基
			if 指针数 > 0 {
				if 基 != "字符" {
					return nil, fmt.Errorf("第 %d 行：函数 %s 返回指针（只支持 char* 作为文本）", p.当前().行, 名)
				}
				返回 = "文本"
			}
			if 返回 == "字符" {
				返回 = "整数"
			}
			出.函数 = append(出.函数, &c函数{名: 名, 行: c行号(p.记, 保存), 返回: 返回, 参数: 参, 体: 体})
			continue
		}
		// 全局变量：回到起点重解析
		p.位 = 保存
		声明, err := p.声明余下(基, 指针数)
		if err != nil {
			return nil, err
		}
		出.全局 = append(出.全局, *声明)
	}
	return 出, nil
}

// 行号 从记号流里找一个大致位置（用于报错）。
func c行号(记 []c记号, 位 int) int {
	if 位 >= 0 && 位 < len(记) {
		return 记[位].行
	}
	return 0
}

// 参数表 解析形参列表（调用前当前记号位于 "("）。
func (p *c语法) 参数表() ([]c参数, error) {
	if err := p.期望("("); err != nil {
		return nil, err
	}
	var 出 []c参数
	if p.吃(")") {
		return 出, nil
	}
	if p.吃("void") && p.是(")") {
		p.进()
		return 出, nil
	}
	for {
		基, 有类型, err := p.类型前缀()
		if err != nil {
			return nil, err
		}
		if !有类型 {
			t := p.当前()
			return nil, fmt.Errorf("第 %d 行：形参缺少类型（只支持 int/long/double/float/char/void）", t.行)
		}
		指针 := 0
		for p.是("*") {
			指针++
			p.进()
		}
		名 := ""
		if p.当前().类 == c标识符 {
			名 = p.进().文
		}
		for p.是("[") { // 形参数组：退化成指针，不支持
			return nil, fmt.Errorf("第 %d 行：不支持数组形参（形参只支持值传递的标量类型）", p.当前().行)
		}
		类 := 基
		if 指针 > 0 {
			if 基 != "字符" {
				return nil, fmt.Errorf("第 %d 行：形参指针只支持 char*（作为文本）", p.当前().行)
			}
			类 = "文本"
		}
		if 类 == "字符" {
			类 = "整数"
		}
		出 = append(出, c参数{名: 名, 类型: 类})
		if p.吃(",") {
			continue
		}
		break
	}
	if err := p.期望(")"); err != nil {
		return nil, err
	}
	return 出, nil
}

// 声明余下 解析声明符列表（当前记号位于第一个 * 或标识符）。
func (p *c语法) 声明余下(基 string, 指针数 int) (*c声明, error) {
	行 := p.当前().行
	出 := &c声明{基: 基, 行: 行}
	首指针 := 指针数
	for {
		指针 := 首指针
		首指针 = 0
		for p.吃("*") {
			指针++
		}
		名, err := p.标识符()
		if err != nil {
			return nil, err
		}
		项 := c声明项{名: 名, 行: p.当前().行}
		for p.是("[") {
			p.进()
			if p.吃("]") {
				项.维 = append(项.维, 0)
				continue
			}
			数, err := p.常量()
			if err != nil {
				return nil, fmt.Errorf("第 %d 行：数组长度必须是整数字面量（%v）", 行, err)
			}
			if err := p.期望("]"); err != nil {
				return nil, err
			}
			项.维 = append(项.维, 数)
		}
		if p.吃("=") {
			if p.是("{") {
				值, err := p.初值表()
				if err != nil {
					return nil, err
				}
				项.有数组初值 = true
				项.数组初值 = 值
			} else {
				值, err := p.赋值式()
				if err != nil {
					return nil, err
				}
				项.有初值 = true
				项.初值 = 值
			}
		}
		if 指针 > 0 && 基 != "字符" {
			return nil, fmt.Errorf("第 %d 行：只支持 char* 指针（作为文本），实得 %s*", 项.行, 基)
		}
		出.项 = append(出.项, 项)
		if p.吃(",") {
			continue
		}
		break
	}
	if err := p.同样文(";"); err != nil {
		return nil, err
	}
	return 出, nil
}

func (p *c语法) 同样文(文 string) error {
	if p.吃(文) {
		return nil
	}
	t := p.当前()
	return fmt.Errorf("第 %d 行：期望「%s」，实得「%s」", t.行, 文, t)
}

// 常量 读一个整数字面量（只用于数组长度）。
func (p *c语法) 常量() (int, error) {
	t := p.当前()
	if t.类 != c整数字面 {
		return 0, fmt.Errorf("实得「%s」", t)
	}
	p.进()
	return int(t.整), nil
}

// 初值表 解析 { 1, 2, 3 }（只支持一层，标量填零用 {0}）。
func (p *c语法) 初值表() ([]*c式, error) {
	if err := p.期望("{"); err != nil {
		return nil, err
	}
	var 出 []*c式
	for !p.是("}") {
		if p.是("{") {
			return nil, fmt.Errorf("第 %d 行：不支持嵌套的数组初值（%s）", p.当前().行, "只支持一维")
		}
		值, err := p.赋值式()
		if err != nil {
			return nil, err
		}
		出 = append(出, 值)
		if p.吃(",") {
			continue
		}
		break
	}
	if err := p.期望("}"); err != nil {
		return nil, err
	}
	return 出, nil
}

// 块 解析 { ... }。
func (p *c语法) 块() ([]*c句, error) {
	if err := p.期望("{"); err != nil {
		return nil, err
	}
	var 出 []*c句
	for !p.是("}") {
		if p.当前().类 == c文末 {
			return nil, fmt.Errorf("第 %d 行：复合语句没有闭合（缺少 }）", p.当前().行)
		}
		s, err := p.语句()
		if err != nil {
			return nil, err
		}
		if s != nil {
			出 = append(出, s)
		}
	}
	p.进()
	return 出, nil
}

func (p *c语法) 语句() (*c句, error) {
	t := p.当前()
	if p.吃(";") {
		return &c句{类: "空", 行: t.行}, nil
	}
	if p.是("{") {
		体, err := p.块()
		if err != nil {
			return nil, err
		}
		return &c句{类: "块", 行: t.行, 体: 体}, nil
	}
	if t.类 == c标识符 {
		switch t.文 {
		case "if":
			p.进()
			return p.如果句(t.行)
		case "while":
			p.进()
			return p.只要句(t.行)
		case "for":
			p.进()
			return p.循环句(t.行)
		case "do":
			p.进()
			return p.做句(t.行)
		case "return":
			p.进()
			if p.吃(";") {
				return &c句{类: "返回", 行: t.行}, nil
			}
			值, err := p.表达式()
			if err != nil {
				return nil, err
			}
			if err := p.同样文(";"); err != nil {
				return nil, err
			}
			return &c句{类: "返回", 行: t.行, 式: 值}, nil
		case "break":
			p.进()
			if err := p.同样文(";"); err != nil {
				return nil, err
			}
			return &c句{类: "中断", 行: t.行}, nil
		case "continue":
			p.进()
			if err := p.同样文(";"); err != nil {
				return nil, err
			}
			return &c句{类: "继续", 行: t.行}, nil
		case "switch":
			p.进()
			return p.选择句(t.行)
		case "goto":
			return nil, fmt.Errorf("第 %d 行：不支持 goto 语句", t.行)
		case "union", "enum", "typedef":
			return nil, fmt.Errorf("第 %d 行：不支持 %s（T-M7-02 只覆盖标量、一维数组与结构体）", t.行, t.文)
		}
		if 基, 有类型, err := p.类型前缀(); err != nil {
			return nil, err
		} else if 有类型 {
			声明, err := p.声明余下(基, 0)
			if err != nil {
				return nil, err
			}
			return &c句{类: "声明", 行: t.行, 声明类: 声明}, nil
		}
	}
	值, err := p.表达式()
	if err != nil {
		return nil, err
	}
	if err := p.同样文(";"); err != nil {
		return nil, err
	}
	return &c句{类: "表达式", 行: t.行, 式: 值}, nil
}

// 选择句 读 `switch (<式>) { case <常量>: … default: … }`。
//
// C 的 fallthrough 在 Serica 里没有对应（匹配分支不穿透），所以每个 case
// 的语句在遇到 `break` 时截断；没有 `break` 的 case 说明作者依赖穿透，
// 这种情形明确报错而不是悄悄改语义。
func (p *c语法) 选择句(行 int) (*c句, error) {
	if !p.吃("(") {
		return nil, fmt.Errorf("第 %d 行：switch 后缺少 (", 行)
	}
	被匹配, err := p.表达式()
	if err != nil {
		return nil, err
	}
	if !p.吃(")") {
		return nil, fmt.Errorf("第 %d 行：switch 条件后缺少 )", 行)
	}
	if !p.吃("{") {
		return nil, fmt.Errorf("第 %d 行：switch 后缺少 {", 行)
	}
	句 := &c句{类: "匹配", 行: 行, 式: 被匹配}
	var 当前 *c情形
	收束 := func() {
		if 当前 != nil {
			// 末尾的 break 只是「到此为止」，Serica 的分支天然不穿透
			if n := len(当前.体); n > 0 && 当前.体[n-1].类 == "中断" {
				当前.体 = 当前.体[:n-1]
			}
			句.情形 = append(句.情形, 当前)
			当前 = nil
		}
	}
	for !p.吃("}") {
		if p.当前().类 == c文末 {
			return nil, fmt.Errorf("第 %d 行：switch 缺少 }", 行)
		}
		if p.当前().类 == c标识符 && (p.当前().文 == "case" || p.当前().文 == "default") {
			// 上一个分支没有 break 就接到这里：原程序依赖 fallthrough，
			// Serica 的匹配分支不穿透，报错而不是悄悄改语义
			if 当前 != nil {
				n := len(当前.体)
				if n == 0 || 当前.体[n-1].类 != "中断" {
					return nil, fmt.Errorf("第 %d 行：switch 的 case 依赖 fallthrough（Serica 的匹配分支不穿透）", 当前.行)
				}
			}
			收束()
			分支 := &c情形{行: p.当前().行}
			if p.进().文 == "case" {
				值, err := p.表达式()
				if err != nil {
					return nil, err
				}
				文本, err := c常量文本(值)
				if err != nil {
					return nil, err
				}
				分支.值 = 文本
			}
			if !p.吃(":") {
				return nil, fmt.Errorf("第 %d 行：case/default 后缺少 :", 分支.行)
			}
			当前 = 分支
			continue
		}
		if 当前 == nil {
			return nil, fmt.Errorf("第 %d 行：switch 的第一个分支之前有语句", p.当前().行)
		}
		子, err := p.语句()
		if err != nil {
			return nil, err
		}
		当前.体 = append(当前.体, 子)
	}
	收束()
	return 句, nil
}

// c常量文本 把 case 标签的表达式变成 Serica 情形值（只支持字面量）。
func c常量文本(e *c式) (string, error) {
	switch e.类 {
	case "整数":
		return strconv.FormatInt(e.整, 10), nil
	case "字符":
		return strconv.FormatInt(e.整, 10), nil
	case "一元":
		if e.算 == "-" {
			内, err := c常量文本(e.左)
			if err != nil {
				return "", err
			}
			return "负" + 内, nil
		}
	}
	return "", fmt.Errorf("第 %d 行：不支持非字面量的 case 标签（Serica 的情形值必须是字面量）", e.行)
}

func (p *c语法) 如果句(行 int) (*c句, error) {
	if err := p.期望("("); err != nil {
		return nil, err
	}
	条件, err := p.表达式()
	if err != nil {
		return nil, err
	}
	if err := p.期望(")"); err != nil {
		return nil, err
	}
	子, err := p.子句()
	if err != nil {
		return nil, err
	}
	出 := &c句{类: "如果", 行: 行, 条件: 条件, 体: 子}
	if p.当前().类 == c标识符 && p.当前().文 == "else" {
		p.进()
		否, err := p.子句()
		if err != nil {
			return nil, err
		}
		出.否则 = 否
	}
	return 出, nil
}

// 子句 读一条语句并统一成语句列表。
func (p *c语法) 子句() ([]*c句, error) {
	s, err := p.语句()
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, nil
	}
	if s.类 == "块" {
		return s.体, nil
	}
	return []*c句{s}, nil
}

func (p *c语法) 只要句(行 int) (*c句, error) {
	if err := p.期望("("); err != nil {
		return nil, err
	}
	条件, err := p.表达式()
	if err != nil {
		return nil, err
	}
	if err := p.期望(")"); err != nil {
		return nil, err
	}
	体, err := p.子句()
	if err != nil {
		return nil, err
	}
	return &c句{类: "循环", 行: 行, 条件: 条件, 体: 体}, nil
}

// 循环句 把 for 脱糖成 { 初始化; while(条件) { 体; 步进 } }。
func (p *c语法) 循环句(行 int) (*c句, error) {
	if err := p.期望("("); err != nil {
		return nil, err
	}
	var 初 []*c句
	if p.吃(";") {
		// 无条件初始化
	} else if 基, 有类型, err := p.类型前缀(); err != nil {
		return nil, err
	} else if 有类型 {
		声明, err := p.声明余下(基, 0) // 吃掉分号
		if err != nil {
			return nil, err
		}
		初 = append(初, &c句{类: "声明", 行: 行, 声明类: 声明})
	} else {
		值, err := p.表达式()
		if err != nil {
			return nil, err
		}
		if err := p.同样文(";"); err != nil {
			return nil, err
		}
		初 = append(初, &c句{类: "表达式", 行: 行, 式: 值})
	}
	var 条件 *c式
	if !p.是(";") {
		c, err := p.表达式()
		if err != nil {
			return nil, err
		}
		条件 = c
	}
	if err := p.同样文(";"); err != nil {
		return nil, err
	}
	var 步进 []*c句
	if !p.是(")") {
		for {
			值, err := p.表达式()
			if err != nil {
				return nil, err
			}
			步进 = append(步进, &c句{类: "表达式", 行: 行, 式: 值})
			if p.吃(",") {
				continue
			}
			break
		}
	}
	if err := p.期望(")"); err != nil {
		return nil, err
	}
	体, err := p.子句()
	if err != nil {
		return nil, err
	}
	if 条件 == nil {
		条件 = &c式{类: "整数", 行: 行, 整: 1}
	}
	内 := append([]*c句{}, 体...)
	内 = append(内, 步进...)
	循环 := &c句{类: "循环", 行: 行, 条件: 条件, 体: 内}
	出 := append([]*c句{}, 初...)
	出 = append(出, 循环)
	return &c句{类: "块", 行: 行, 体: 出}, nil
}

// 做句 把 do-while 脱糖：循环：只要真。体；条件求值；如果条件为假，停止循环。
func (p *c语法) 做句(行 int) (*c句, error) {
	体, err := p.子句()
	if err != nil {
		return nil, err
	}
	if p.当前().类 != c标识符 || p.当前().文 != "while" {
		return nil, fmt.Errorf("第 %d 行：do 语句缺少 while", p.当前().行)
	}
	p.进()
	if err := p.期望("("); err != nil {
		return nil, err
	}
	条件, err := p.表达式()
	if err != nil {
		return nil, err
	}
	if err := p.期望(")"); err != nil {
		return nil, err
	}
	if err := p.同样文(";"); err != nil {
		return nil, err
	}
	return &c句{类: "做", 行: 行, 条件: 条件, 体: 体}, nil
}

// ============================ C 表达式 ============================

var c算符优先 = map[string]int{
	"||": 1, "&&": 2,
	"|": 3, "^": 4, "&": 5,
	"==": 6, "!=": 6,
	"<": 7, ">": 7, "<=": 7, ">=": 7,
	"<<": 8, ">>": 8,
	"+": 9, "-": 9,
	"*": 10, "/": 10, "%": 10,
}

var c赋值符 = map[string]bool{
	"=": true, "+=": true, "-=": true, "*=": true, "/=": true, "%=": true,
	"&=": true, "|=": true, "^=": true, "<<=": true, ">>=": true,
}

// 表达式 解析逗号表达式（只取最后一个值，用于 for 的步进等）。
func (p *c语法) 表达式() (*c式, error) {
	值, err := p.赋值式()
	if err != nil {
		return nil, err
	}
	for p.吃(",") {
		右, err := p.赋值式()
		if err != nil {
			return nil, err
		}
		值 = &c式{类: "逗号", 行: 值.行, 左: 值, 右: 右}
	}
	return 值, nil
}

func (p *c语法) 赋值式() (*c式, error) {
	左, err := p.三元式()
	if err != nil {
		return nil, err
	}
	t := p.当前()
	if t.类 == c符号 && c赋值符[t.文] {
		p.进()
		右, err := p.赋值式()
		if err != nil {
			return nil, err
		}
		return &c式{类: "赋值", 行: t.行, 算: t.文, 左: 左, 右: 右}, nil
	}
	return 左, nil
}

func (p *c语法) 三元式() (*c式, error) {
	条件, err := p.二元式(1)
	if err != nil {
		return nil, err
	}
	if p.吃("?") {
		真, err := p.赋值式()
		if err != nil {
			return nil, err
		}
		if err := p.期望(":"); err != nil {
			return nil, err
		}
		假, err := p.三元式()
		if err != nil {
			return nil, err
		}
		return &c式{类: "三元", 行: 条件.行, 三: 条件, 左: 真, 右: 假}, nil
	}
	return 条件, nil
}

func (p *c语法) 二元式(最小 int) (*c式, error) {
	左, err := p.一元式()
	if err != nil {
		return nil, err
	}
	for {
		t := p.当前()
		if t.类 != c符号 {
			return 左, nil
		}
		级, ok := c算符优先[t.文]
		if !ok || 级 < 最小 {
			return 左, nil
		}
		p.进()
		右, err := p.二元式(级 + 1)
		if err != nil {
			return nil, err
		}
		左 = &c式{类: "二元", 行: t.行, 算: t.文, 左: 左, 右: 右}
	}
}

func (p *c语法) 一元式() (*c式, error) {
	t := p.当前()
	if t.类 == c符号 {
		switch t.文 {
		case "-", "+", "!", "~":
			p.进()
			子, err := p.一元式()
			if err != nil {
				return nil, err
			}
			if t.文 == "+" {
				return 子, nil
			}
			return &c式{类: "一元", 行: t.行, 算: t.文, 左: 子}, nil
		case "++", "--":
			p.进()
			子, err := p.一元式()
			if err != nil {
				return nil, err
			}
			return &c式{类: "一元", 行: t.行, 算: t.文, 左: 子}, nil
		case "*", "&":
			return nil, fmt.Errorf("第 %d 行：不支持指针运算「%s」（T-M7-02 只支持 char* 作为文本）", t.行, t.文)
		case "(":
			// 类型转换 (int) / (double) / (char)
			if 基, ok := p.看类型转换(); ok {
				p.进() // (
				类型, _, err := p.类型前缀()
				if err != nil {
					return nil, err
				}
				指针 := 0
				for p.吃("*") {
					指针++
				}
				if err := p.期望(")"); err != nil {
					return nil, err
				}
				子, err := p.一元式()
				if err != nil {
					return nil, err
				}
				if 指针 > 0 && 基 != "字符" {
					return nil, fmt.Errorf("第 %d 行：不支持指针类型转换", t.行)
				}
				return &c式{类: "转换", 行: t.行, 文: 类型, 左: 子}, nil
			}
		}
	}
	return p.后缀式()
}

// 看类型转换 判断 "(" 后面是不是类型名（决定是强制转换还是括号表达式）。
func (p *c语法) 看类型转换() (string, bool) {
	i := 1
	for {
		t := p.看(i)
		if t.类 != c标识符 {
			return "", false
		}
		if c修饰词[t.文] {
			i++
			continue
		}
		if !c类型词[t.文] {
			return "", false
		}
		i++
		// 后面必须紧跟 ) 或 *
		下一 := p.看(i)
		if 下一.类 == c符号 && (下一.文 == ")" || 下一.文 == "*") {
			return t.文, true
		}
	}
}

func (p *c语法) 后缀式() (*c式, error) {
	值, err := p.基本式()
	if err != nil {
		return nil, err
	}
	for {
		t := p.当前()
		if t.类 != c符号 {
			return 值, nil
		}
		switch t.文 {
		case "(":
			p.进()
			var 参 []*c式
			if !p.是(")") {
				for {
					a, err := p.赋值式()
					if err != nil {
						return nil, err
					}
					参 = append(参, a)
					if p.吃(",") {
						continue
					}
					break
				}
			}
			if err := p.期望(")"); err != nil {
				return nil, err
			}
			if 值.类 != "名" {
				return nil, fmt.Errorf("第 %d 行：只能调用具名函数", t.行)
			}
			值 = &c式{类: "调用", 行: t.行, 名: 值.名, 参: 参}
		case "[":
			p.进()
			下, err := p.表达式()
			if err != nil {
				return nil, err
			}
			if err := p.期望("]"); err != nil {
				return nil, err
			}
			值 = &c式{类: "下标", 行: t.行, 左: 值, 右: 下}
		case "++", "--":
			p.进()
			值 = &c式{类: "后缀", 行: t.行, 算: t.文, 左: 值}
		case ".":
			p.进()
			if p.当前().类 != c标识符 {
				return nil, fmt.Errorf("第 %d 行：成员访问后缺少字段名", t.行)
			}
			名 := p.进().文
			值 = &c式{类: "成员", 行: t.行, 名: 名, 左: 值}
		case "->":
			return nil, fmt.Errorf("第 %d 行：不支持指针成员访问 `->`（Serica 的记录是值类型，没有指针字段）", t.行)
		default:
			return 值, nil
		}
	}
}

func (p *c语法) 基本式() (*c式, error) {
	t := p.当前()
	switch t.类 {
	case c整数字面:
		p.进()
		return &c式{类: "整数", 行: t.行, 整: t.整}, nil
	case c小数字面:
		p.进()
		return &c式{类: "小数", 行: t.行, 小: t.小}, nil
	case c字符字面:
		p.进()
		return &c式{类: "整数", 行: t.行, 整: t.整}, nil
	case c文本字面:
		p.进()
		文 := t.文
		for p.当前().类 == c文本字面 { // 相邻文本字面量拼接
			文 += p.进().文
		}
		return &c式{类: "文本", 行: t.行, 文: 文}, nil
	case c标识符:
		if t.文 == "sizeof" {
			return nil, fmt.Errorf("第 %d 行：不支持 sizeof 运算符", t.行)
		}
		p.进()
		return &c式{类: "名", 行: t.行, 名: t.文}, nil
	case c符号:
		if t.文 == "(" {
			p.进()
			值, err := p.表达式()
			if err != nil {
				return nil, err
			}
			if err := p.期望(")"); err != nil {
				return nil, err
			}
			return 值, nil
		}
	}
	return nil, fmt.Errorf("第 %d 行：无法解析表达式，遇到「%s」", t.行, t)
}

// ============================ 入口 ============================

// ConvertC 把一个 C 源文件转换成 Serica 源码（T-M7-02）。
func ConvertC(路径 string) (string, error) {
	源, err := os.ReadFile(路径)
	if err != nil {
		return "", fmt.Errorf("读取 C 源文件失败：%v", err)
	}
	return 转换C源(string(源), 路径)
}

// 转换C源 从字符串源码转换（便于测试）。
func 转换C源(源, 路径 string) (string, error) {
	记, err := c词法分析(源)
	if err != nil {
		return "", fmt.Errorf("转换失败：%s：%v", 路径, err)
	}
	程序, err := 解析C(记)
	if err != nil {
		return "", fmt.Errorf("转换失败：%s：%v", 路径, err)
	}
	t := &c转换{
		程序:   程序,
		已用名:  map[string]bool{},
		变量表:  map[string]*c变量{},
		函数表:  map[string]*c函数项{},
		说明:   map[string]string{},
		需辅助:  map[string]bool{},
		固定名表: map[string]string{},
		文件名:  路径,
	}
	出, err := t.转换()
	if err != nil {
		return "", fmt.Errorf("转换失败：%s：%v", 路径, err)
	}
	return 出, nil
}
