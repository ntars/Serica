// Package parse 实现 Serica 的语法分析：把词法 token 序列还原成 AST。
//
// 依据《Serica 开发手册》§1.5（段）、§1.6（句）、§1.7（项）：
//   - 段分三类：声明段（遇下一个段标签或 EOF 止）、容器段（必须「段结束。」）、
//     叶子段（例 / 输出）。
//   - 容器段嵌套深度不超过 3 层（含最外层）。
//   - 声明段只能出现在顶层；段序按 §1.5.3 单调推进。
//   - 表达式没有括号（（）只作注释），全部靠拆句与优先级。
package parse

import (
	"fmt"
	"strings"

	"serica/seed/lex"
	"strconv"
)

// Parser 是语法分析器的状态。
type Parser struct {
	tokens []lex.Token
	pos    int
	errors []Error

	depth      int  // 容器段当前嵌套深度（顶层容器 = 1）
	inLoop     bool // 是否在循环段内（决定 停止循环 / 跳过本次 是否合法）
	inTry      bool // 是否在尝试段内
	inFinally  bool // 是否在收尾段内（禁止 返回）
	inSystem   bool // 是否在系统段内（汇编段只允许出现在这里）
	inParallel bool // 是否在并行段内（段体必须是赋值句）
	inMatch    bool // 是否在匹配段内（只允许 情形 / 其他）

	lastRank int // 顶层段序水位（§1.5.3）
	prevName string

	hasExample bool            // 是否出现过例段
	outputs    []string        // 输出段里的名字
	assigned   map[string]bool // 任何段里被赋过值的名字
	// 例段里被赋过值的名字（§1.5.8：只有落在输出段上的才是期望值）
	exampleAssigned map[string]bool
	records         map[string]bool // 记录名
	enums           map[string]bool // 枚举名
	channels        map[string]bool // 通道名（§1.11.5「接收：通道、目标名」要验证）
	failedName      bool

	lastArgsLabeled bool // 最近一次参数列表是否带「字段：」标签
	noMergeTail     bool // 正在解析「第 <项> 项」的下标，禁止把 项 并进名字
	inBranch        bool // 是否在条件分支内（分支句用「，」「；」分隔，不用句号）
}

// New 构造语法分析器。
func New(tokens []lex.Token) *Parser {
	return &Parser{
		tokens:          tokens,
		assigned:        map[string]bool{},
		exampleAssigned: map[string]bool{},
		records:         map[string]bool{},
		enums:           map[string]bool{},
		channels:        map[string]bool{},
	}
}

// Parse 分析整篇文章。
func (p *Parser) Parse() (*Article, []Error) {
	art := &Article{}
	if p.at(lex.TOK_书名号开) {
		p.next()
		var sb strings.Builder
		for !p.at(lex.TOK_书名号闭) && !p.at(lex.TOK_EOF) {
			sb.WriteString(p.next().Literal)
		}
		p.expect(lex.TOK_书名号闭, "右书名号")
		art.Name = sb.String()
	} else if p.at(lex.TOK_篇名) {
		art.Name = p.next().Literal
	} else {
		p.errorAt(p.current(), "篇名缺失：文件必须以《篇名》开头（§1.3）")
	}
	for p.current().Type != lex.TOK_EOF {
		if p.at(lex.TOK_书名号开) {
			p.errorAt(p.current(), "篇名重复：一个文件只能有一个篇名，第二处《…》不是段（§1.3 篇名）")
			p.next()
			for !p.at(lex.TOK_书名号闭) && !p.at(lex.TOK_EOF) {
				p.next()
			}
			p.eat(lex.TOK_书名号闭)
			continue
		}
		before := p.pos
		起 := p.current()
		if s := p.parseSection(); s != nil {
			if a, ok := s.(interface{ SetAt(int, int) }); ok {
				a.SetAt(起.Line, 起.Column)
			}
			art.Sections = append(art.Sections, s)
		}
		if p.pos == before { // 防御：任何分支都必须吃掉 token
			p.next()
		}
	}
	p.checkOutputs(art)
	return art, p.errors
}

// ── token 游标 ──────────────────────────────────────────────

func (p *Parser) current() lex.Token {
	if p.pos >= len(p.tokens) {
		return lex.Token{Type: lex.TOK_EOF}
	}
	return p.tokens[p.pos]
}

func (p *Parser) peek(n int) lex.Token {
	i := p.pos + n
	if i >= len(p.tokens) {
		return lex.Token{Type: lex.TOK_EOF}
	}
	return p.tokens[i]
}

func (p *Parser) next() lex.Token {
	t := p.current()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return t
}

func (p *Parser) at(t lex.TokenType) bool { return p.current().Type == t }

// 是名字token 判断当前 token 能否充当篇名/被引用名（标识符或词表词），
// 用来区分「《数学》」里的篇名与「》」「，」这类标点。
func (p *Parser) 是名字token() bool {
	switch p.current().Type {
	case lex.TOK_书名号开, lex.TOK_书名号闭, lex.TOK_方括号开, lex.TOK_方括号闭,
		lex.TOK_圆括号闭, lex.TOK_句号, lex.TOK_逗号, lex.TOK_顿号, lex.TOK_分号,
		lex.TOK_冒号, lex.TOK_EOF:
		return false
	}
	return p.current().Literal != ""
}

// atWord 判断当前 token 是否是某段关键字词（词表外的句式词，如「否则」）。
func (p *Parser) atWordOffset(n int, w string) bool {
	t := p.peek(n)
	return t.Type == lex.TOK_标识符 && t.Literal == w
}

func (p *Parser) atWord(w string) bool {
	t := p.current()
	return t.Type == lex.TOK_标识符 && t.Literal == w
}

func (p *Parser) eat(t lex.TokenType) bool {
	if p.at(t) {
		p.next()
		return true
	}
	return false
}

func (p *Parser) expect(t lex.TokenType, what string) bool {
	if p.eat(t) {
		return true
	}
	p.errorAt(p.current(), "缺少%s：此处应为「%s」，实得「%s」（§1.5）",
		what, t.String(), p.current().Literal)
	return false
}

func (p *Parser) expectQuiet(t lex.TokenType) {
	if p.at(t) {
		p.next()
	}
}

// stmtEnd 收束一条句：分支内由「，」「；」分隔，不要求句号（§1.6 句式 3）。
func (p *Parser) stmtEnd() {
	if p.inBranch {
		return
	}
	p.expect(lex.TOK_句号, "句号")
}

func (p *Parser) errorAt(t lex.Token, format string, args ...any) {
	p.errors = append(p.errors, Error{Line: t.Line, Column: t.Column, Message: fmt.Sprintf(format, args...)})
}

// 是词表词 判断一段文本是不是词表词（标识符不得与词表词同名，§1.3.12 规则 1）。
func 是词表词(s string) bool {
	if s == "" {
		return false
	}
	for _, w := range lex.WordList() {
		if w == s {
			return true
		}
	}
	return false
}

// skipTo 跳到句号（含）或段结束（不含）或 EOF，用于错误恢复。
func (p *Parser) skipToSentenceEnd() {
	for {
		t := p.current().Type
		if t == lex.TOK_EOF || t == lex.TOK_段结束 || isSectionKeyword(t) {
			return
		}
		p.next()
		if t == lex.TOK_句号 {
			return
		}
	}
}

// ── 段分类 ──────────────────────────────────────────────────

func isSectionKeyword(t lex.TokenType) bool {
	_, ok := 段名表[t]
	return ok
}

// isNestedContainer 判断某个段能否作为语句嵌在别的容器段里（§1.5.2）。
func isNestedContainer(t lex.TokenType) bool {
	switch t {
	case lex.TOK_循环, lex.TOK_匹配, lex.TOK_尝试, lex.TOK_并行, lex.TOK_系统,
		lex.TOK_函数, lex.TOK_通用, lex.TOK_汇编:
		return true
	}
	return false
}

func isDeclSection(t lex.TokenType) bool {
	switch t {
	case lex.TOK_导入, lex.TOK_常数, lex.TOK_类型, lex.TOK_记录, lex.TOK_枚举,
		lex.TOK_联合, lex.TOK_输入, lex.TOK_设定, lex.TOK_导出, lex.TOK_锁,
		lex.TOK_线程, lex.TOK_通道:
		return true
	}
	return false
}

// 段名表：27 个段标签 token → 段名。
var 段名表 = map[lex.TokenType]string{
	lex.TOK_导入: "导入", lex.TOK_常数: "常数", lex.TOK_类型: "类型",
	lex.TOK_记录: "记录", lex.TOK_枚举: "枚举", lex.TOK_联合: "联合",
	lex.TOK_输入: "输入", lex.TOK_设定: "设定", lex.TOK_导出: "导出",
	lex.TOK_锁: "锁", lex.TOK_线程: "线程", lex.TOK_通道: "通道",
	lex.TOK_函数: "函数", lex.TOK_通用: "通用", lex.TOK_规则: "规则",
	lex.TOK_循环: "循环", lex.TOK_匹配: "匹配", lex.TOK_情形: "情形",
	lex.TOK_其他: "其他", lex.TOK_尝试: "尝试", lex.TOK_出错: "出错",
	lex.TOK_收尾: "收尾", lex.TOK_并行: "并行", lex.TOK_系统: "系统",
	lex.TOK_汇编: "汇编", lex.TOK_例: "例", lex.TOK_输出: "输出",
}

// 段序表：数值越小越靠前（§1.5.3）。
var 段序表 = map[lex.TokenType]int{
	lex.TOK_导入: 1, lex.TOK_常数: 2, lex.TOK_类型: 3,
	lex.TOK_记录: 4, lex.TOK_枚举: 4, lex.TOK_联合: 4,
	lex.TOK_输入: 5, lex.TOK_设定: 6, lex.TOK_导出: 7,
	lex.TOK_锁: 8, lex.TOK_线程: 8, lex.TOK_通道: 8,
	lex.TOK_函数: 9, lex.TOK_通用: 9,
	lex.TOK_规则: 10, lex.TOK_循环: 10, lex.TOK_匹配: 10, lex.TOK_尝试: 10,
	lex.TOK_并行: 10, lex.TOK_系统: 10, lex.TOK_汇编: 10,
	lex.TOK_例: 11, lex.TOK_输出: 12,
}

var 段序名 = map[int]string{
	1: "导入", 2: "常数", 3: "类型", 4: "记录/枚举/联合", 5: "输入", 6: "设定",
	7: "导出", 8: "锁/线程/通道", 9: "函数/通用", 10: "规则类", 11: "例", 12: "输出",
}

// ── 段分派 ──────────────────────────────────────────────────

// 段名反查：某些段标签带类型参数（如「通用〈甲型：可比较〉：」），
// 词表匹配不到带「：」的完整词，会退化成标识符。
var 段名反查 = map[string]lex.TokenType{
	"通用": lex.TOK_通用, "情形": lex.TOK_情形, "其他": lex.TOK_其他,
	"汇编": lex.TOK_汇编, "函数": lex.TOK_函数, "规则": lex.TOK_规则,
	"循环": lex.TOK_循环, "匹配": lex.TOK_匹配, "尝试": lex.TOK_尝试,
	"出错": lex.TOK_出错, "收尾": lex.TOK_收尾, "并行": lex.TOK_并行,
	"系统": lex.TOK_系统, "例": lex.TOK_例, "输出": lex.TOK_输出,
}

func (p *Parser) parseSection() Section {
	t := p.current()
	if t.Type == lex.TOK_标识符 && p.depth == 0 {
		if tt, ok := 段名反查[t.Literal]; ok && p.peek(1).Type == lex.TOK_尖括号开 {
			t.Type = tt
		}
	}
	if !isSectionKeyword(t.Type) {
		p.errorAt(t, "无法识别的段：token 为 %s（「%s」不是段标签，§1.5）", t.Type.String(), t.Literal)
		p.next()
		return nil
	}
	name := strings.TrimSuffix(t.Literal, "：")
	if p.depth > 0 {
		if isDeclSection(t.Type) {
			p.errorAt(t, "段序错误：声明段「%s」不能出现在容器段内，声明段只能写在顶层（§1.5.3）", name)
		}
	} else {
		if r, ok := 段序表[t.Type]; ok {
			if r < p.lastRank {
				p.errorAt(t, "段序错误：「%s」段不得出现在「%s」段之后（§1.5.3 段序）", name, p.prevName)
			} else {
				p.lastRank = r
				p.prevName = name // 段序错误消息要显示前一段名（此前漏赋值，恒为空串）
			}
		}
	}
	p.next()
	switch t.Type {
	case lex.TOK_导入:
		return p.parseImport()
	case lex.TOK_常数:
		return p.parseConst()
	case lex.TOK_类型:
		return p.parseTypeSection()
	case lex.TOK_记录:
		return p.parseRecord()
	case lex.TOK_枚举:
		return p.parseEnum()
	case lex.TOK_联合:
		return p.parseUnion()
	case lex.TOK_输入:
		return p.parseInput()
	case lex.TOK_设定:
		return p.parseSet()
	case lex.TOK_导出:
		return p.parseExport()
	case lex.TOK_锁:
		return p.parseLock()
	case lex.TOK_线程:
		return p.parseThread()
	case lex.TOK_通道:
		return p.parseChannel()
	case lex.TOK_函数:
		return p.parseFunction()
	case lex.TOK_通用:
		return p.parseGeneric()
	case lex.TOK_规则:
		return p.parseRule()
	case lex.TOK_循环:
		return p.parseLoop()
	case lex.TOK_匹配:
		return p.parseMatch()
	case lex.TOK_尝试:
		return p.parseTry()
	case lex.TOK_并行:
		return p.parseParallel()
	case lex.TOK_系统:
		return p.parseSystem()
	case lex.TOK_汇编:
		return p.parseAssembly()
	case lex.TOK_例:
		return p.parseExample()
	case lex.TOK_输出:
		return p.parseOutput()
	}
	return nil
}

// ── 声明段 ──────────────────────────────────────────────────

func (p *Parser) parseImport() Section {
	s := &ImportSection{Name: "导入"}
	for !isSectionKeyword(p.current().Type) && !p.at(lex.TOK_EOF) {
		if p.at(lex.TOK_书名号开) {
			p.next()
			var sb strings.Builder
			for !p.at(lex.TOK_书名号闭) && !p.at(lex.TOK_EOF) {
				sb.WriteString(p.next().Literal)
			}
			p.expectQuiet(lex.TOK_书名号闭)
			s.Imports = append(s.Imports, ImportEntry{Path: sb.String()})
		} else if p.at(lex.TOK_文本字面量) {
			s.Imports = append(s.Imports, ImportEntry{Path: p.next().Literal})
		} else {
			p.errorAt(p.current(), "导入项须是《篇名》或「路径」，实得「%s」", p.current().Literal)
			p.next()
			continue
		}
		// §1.9.3 L1436：`导入：` 后可跟多个篇名，用 `、` 分隔。
		// 以前每个导入项后面都硬要句号，`导入：《数学》、《文本》。`
		// 直接报 E2024「缺少句号」（R-SER-341）。
		if p.eat(lex.TOK_顿号) || p.eat(lex.TOK_逗号) {
			continue
		}
		p.expect(lex.TOK_句号, "句号")
	}
	return s
}

func (p *Parser) parseConst() Section {
	s := &ConstSection{Name: "常数"}
	for !isSectionKeyword(p.current().Type) && !p.at(lex.TOK_EOF) {
		// 常数名可以是标识符，也可以是词表词（如「零值」）——正例 全词.serica 就是这么写的（R-SER-139）
		if !p.at(lex.TOK_标识符) && !lex.IsWordToken(p.current().Type) {
			p.errorAt(p.current(), "常数额须以标识符开头，实得「%s」", p.current().Literal)
			p.next()
			continue
		}
		e := ConstEntry{Name: p.next().Literal}
		if p.at(lex.TOK_尖括号开) {
			p.parseTypeRef()
		}
		if !p.expect(lex.TOK_记为, "记为") {
			p.skipToSentenceEnd()
			continue
		}
		if v := p.parseExpr(); v != nil {
			e.Value = v
		}
		s.Entries = append(s.Entries, e)
		if p.eat(lex.TOK_顿号) {
			continue
		}
		p.expect(lex.TOK_句号, "句号")
	}
	return s
}

func (p *Parser) parseTypeSection() Section {
	s := &TypeSection{Name: "类型"}
	for !isSectionKeyword(p.current().Type) && !p.at(lex.TOK_EOF) {
		if !p.at(lex.TOK_标识符) {
			p.errorAt(p.current(), "类型段条目须以标识符开头，实得「%s」", p.current().Literal)
			p.next()
			continue
		}
		e := TypeEntry{Name: p.next().Literal}
		p.eat(lex.TOK_逗号)
		// 正例是 `类型：标识〈目标〉。`（§1.19 反例 24 的对照写法），
		// `记为` 是早期写法，两条都收（手册只列了 `〈〉` 这一条）
		if p.at(lex.TOK_尖括号开) {
			e.BaseType = p.parseTypeRef()
		} else if p.eat(lex.TOK_记为) {
			e.BaseType = p.parseTypeRef()
		}
		// `类型：甲。` 没有目标类型（§1.19 反例 24）：别名必须写成 `类型：甲〈整数〉。`
		if e.BaseType == "" {
			p.errorAt(p.current(), "类型别名「%s」缺少目标类型：应写成 `类型：%s〈整数〉。`（§1.19 反例 24 / E2035）", e.Name, e.Name)
		}
		s.Entries = append(s.Entries, e)
		if p.eat(lex.TOK_顿号) {
			continue
		}
		p.expect(lex.TOK_句号, "句号")
	}
	return s
}

func (p *Parser) parseRecord() Section {
	s := &RecordSection{Name: "记录"}
	for !isSectionKeyword(p.current().Type) && !p.at(lex.TOK_EOF) {
		if !p.at(lex.TOK_标识符) {
			p.errorAt(p.current(), "记录段条目须以标识符开头，实得「%s」", p.current().Literal)
			p.next()
			continue
		}
		name := p.next().Literal
		if p.at(lex.TOK_尖括号开) { // 字段行
			if len(s.Entries) == 0 {
				p.errorAt(p.current(), "记录字段「%s」前缺少记录声明", name)
				p.parseTypeRef()
				p.expect(lex.TOK_句号, "句号")
				continue
			}
			ref := p.parseTypeRef()
			e := &s.Entries[len(s.Entries)-1]
			e.Fields = append(e.Fields, RecordField{Name: name, TypeRef: ref})
			p.expect(lex.TOK_句号, "句号")
			continue
		}
		p.records[name] = true
		s.Entries = append(s.Entries, RecordEntry{Name: name})
		p.expect(lex.TOK_句号, "句号")
	}
	return s
}

func (p *Parser) parseEnum() Section {
	s := &EnumSection{Name: "枚举"}
	seen := map[string]bool{}
	for !isSectionKeyword(p.current().Type) && !p.at(lex.TOK_EOF) {
		if !p.at(lex.TOK_标识符) {
			p.errorAt(p.current(), "枚举段条目须以标识符开头，实得「%s」", p.current().Literal)
			p.next()
			continue
		}
		e := EnumEntry{Name: p.next().Literal}
		if seen[e.Name] {
			p.errorAt(p.tokens[p.pos-1], "枚举成员重复：「%s」（§1.5.5 枚举成员不得重名）", e.Name)
		}
		seen[e.Name] = true
		p.enums[e.Name] = true
		s.Entries = append(s.Entries, e)
		p.expect(lex.TOK_句号, "句号")
	}
	return s
}

func (p *Parser) parseUnion() Section {
	s := &UnionSection{Name: "联合"}
	for !isSectionKeyword(p.current().Type) && !p.at(lex.TOK_EOF) {
		if !p.at(lex.TOK_标识符) {
			p.errorAt(p.current(), "联合段条目须以标识符开头，实得「%s」", p.current().Literal)
			p.next()
			continue
		}
		e := UnionEntry{Name: p.next().Literal}
		if p.at(lex.TOK_尖括号开) {
			e.TypeRef = p.parseTypeRef()
		}
		p.eat(lex.TOK_顿号)
		s.Entries = append(s.Entries, e)
		p.expect(lex.TOK_句号, "句号")
	}
	return s
}

func (p *Parser) parseInput() Section {
	s := &InputSection{Name: "输入"}
	s.Params = p.parseParamList()
	return s
}

func (p *Parser) parseSet() Section {
	s := &SetSection{Name: "设定"}
	for _, e := range p.parseParamList() {
		s.Entries = append(s.Entries, SetEntry{Name: e.Name, TypeRef: e.TypeRef})
	}
	return s
}

func (p *Parser) parseParamList() []InputParam {
	var out []InputParam
	for !isSectionKeyword(p.current().Type) && !p.at(lex.TOK_EOF) {
		if !p.at(lex.TOK_标识符) {
			// 词表词当名字要报 E1012，而不是含糊的「须以标识符开头」（§1.3.12 规则 1）
			if 是词表词(p.current().Literal) {
				p.errorAt(p.current(), "标识符不得使用词表词：「%s」是词表词（§1.3.12）", p.current().Literal)
			} else {
				p.errorAt(p.current(), "参数须以标识符开头，实得「%s」", p.current().Literal)
			}
			p.next()
			continue
		}
		名tok := p.next()
		pr := InputParam{Name: 名tok.Literal}
		// `锁1〈整数〉`：`锁1` 在词法层已经切成 标识符`锁` + 数字`1`，
		// 这里上下文明确（名字后面只能是 `〈`），可以判定「名字里带 ASCII 数字」（§1.4.1）。
		if p.at(lex.TOK_数字) {
			p.errorAt(名tok, "标识符不得包含 ASCII 数字「%s」，标识符只由汉字与下划线组成（§1.4.1）", p.current().Literal)
		}
		if p.at(lex.TOK_尖括号开) {
			pr.TypeRef = p.parseTypeRef()
		} else {
			p.errorAt(p.current(), "参数「%s」缺少类型标注：须写「名〈类型〉」（§1.5.6）", pr.Name)
		}
		out = append(out, pr)
		if p.eat(lex.TOK_顿号) || p.eat(lex.TOK_逗号) {
			continue
		}
		p.expect(lex.TOK_句号, "句号")
		break
	}
	return out
}

func (p *Parser) parseExport() Section {
	s := &ExportSection{Name: "导出"}
	for !isSectionKeyword(p.current().Type) && !p.at(lex.TOK_EOF) {
		if p.at(lex.TOK_标识符) {
			s.Names = append(s.Names, p.next().Literal)
		} else {
			p.errorAt(p.current(), "导出项须是标识符，实得「%s」", p.current().Literal)
			p.next()
			continue
		}
		if p.eat(lex.TOK_顿号) || p.eat(lex.TOK_逗号) {
			continue
		}
		p.expect(lex.TOK_句号, "句号")
	}
	return s
}

func (p *Parser) parseLock() Section {
	s := &LockSection{Name: "锁"}
	for !isSectionKeyword(p.current().Type) && !p.at(lex.TOK_EOF) {
		if p.at(lex.TOK_标识符) {
			s.Names = append(s.Names, p.next().Literal)
		} else {
			p.errorAt(p.current(), "锁段条目须是标识符，实得「%s」", p.current().Literal)
			p.next()
			continue
		}
		if p.eat(lex.TOK_顿号) || p.eat(lex.TOK_逗号) {
			continue
		}
		p.expect(lex.TOK_句号, "句号")
	}
	return s
}

func (p *Parser) parseThread() Section {
	s := &ThreadSection{Name: "线程"}
	if p.at(lex.TOK_标识符) {
		s.Name = p.next().Literal
	}
	p.expect(lex.TOK_句号, "句号")
	return s
}

func (p *Parser) parseChannel() Section {
	s := &ChannelSection{Name: "通道", Capacity: "0"}
	if p.at(lex.TOK_标识符) {
		s.Name = p.next().Literal
		p.channels[s.Name] = true
	}
	if p.at(lex.TOK_尖括号开) {
		// 通道声明的 〈…〉 是**容量**（§1.11.5「通道：<名>〈容量〉」），
		// 不是元素类型——元素类型由首次发送的项推断
		p.next()
		var b strings.Builder
		for !p.at(lex.TOK_尖括号闭) && !p.at(lex.TOK_EOF) {
			b.WriteString(p.next().Literal)
		}
		p.expectQuiet(lex.TOK_尖括号闭)
		if b.Len() > 0 {
			s.Capacity = b.String()
		}
	} else if p.at(lex.TOK_尖括号开) == false && p.at(lex.TOK_标识符) {
		// 兼容旧写法：〈类型〉 形式的元素类型声明
		s.TypeRef = p.parseTypeRef()
	}
	p.expect(lex.TOK_句号, "句号")
	return s
}

// ── 容器段 ──────────────────────────────────────────────────

func (p *Parser) parseRule() Section {
	s := &RuleSection{Name: "规则"}
	s.Body = p.parseContainer("规则")
	return s
}

func (p *Parser) parseLoop() Section {
	s := &LoopSection{Name: "循环"}
	if p.eat(lex.TOK_只要) {
		if c := p.parseExpr(); c != nil {
			s.Condition = c
		}
		p.expect(lex.TOK_句号, "句号")
	}
	old := p.inLoop
	p.inLoop = true
	s.Body = p.parseContainer("循环")
	p.inLoop = old
	return s
}

func (p *Parser) parseMatch() Section {
	s := &MatchSection{Name: "匹配"}
	if !p.at(lex.TOK_句号) {
		s.Subject = p.parseExpr()
	}
	p.expect(lex.TOK_句号, "句号")
	old := p.inMatch
	p.inMatch = true
	seen := map[string]bool{}
	for {
		t := p.current().Type
		if t == lex.TOK_段结束 {
			p.next()
			break
		}
		if t == lex.TOK_EOF {
			p.errorAt(p.current(), "匹配段未收束：缺少「段结束。」（§1.5.1）")
			break
		}
		switch t {
		case lex.TOK_情形:
			at := p.next()
			pat := p.parseExpr()
			key := literalOf(pat)
			if key != "" {
				if seen[key] {
					p.errorAt(at, "情形重复：「%s」已出现过（§1.5.7）", key)
				}
				seen[key] = true
			}
			p.expect(lex.TOK_冒号, "冒号")
			body := p.parseCaseBody("情形")
			s.Cases = append(s.Cases, MatchCase{Pattern: pat, Body: body})
		case lex.TOK_其他:
			p.next() // 字面量为「其他：」，冒号已随词进入
			body := p.parseCaseBody("其他")
			s.Fallback = &OtherSection{Name: "其他", Body: body}
		case lex.TOK_循环, lex.TOK_匹配, lex.TOK_尝试, lex.TOK_并行, lex.TOK_规则, lex.TOK_函数:
			p.errorAt(p.current(), "匹配段内只允许「情形」「其他」子段，不得出现「%s」段（§1.5.7）",
				strings.TrimSuffix(p.current().Literal, "："))
			p.next()
			// 把不合法的子段整体跳过，避免误报连篇
			p.parseContainer("非法子段")
		default:
			p.errorAt(p.current(), "匹配段内只允许「情形」「其他」子段，实得「%s」", p.current().Literal)
			p.next()
		}
	}
	p.inMatch = old
	// 穷尽性检查移到类型层（§1.5.7 规则 9）：只有拿到被匹配者类型后，
	// 才能判断「联合/可选/成败列全成员」这个唯一例外。parser 层一律放过。
	return s
}

// 定位置 给刚解析出的语句回填起始行列（诊断三行要用，§9.3）。
func (p *Parser) 定位置(st Statement, 行, 列 int) {
	if s, ok := st.(interface{ SetAt(int, int) }); ok {
		s.SetAt(行, 列)
	}
}

func (p *Parser) parseCaseBody(kind string) []Statement {
	var body []Statement
	for {
		t := p.current().Type
		if t == lex.TOK_EOF || t == lex.TOK_段结束 || t == lex.TOK_情形 || t == lex.TOK_其他 || isSectionKeyword(t) {
			break
		}
		起 := p.current()
		if st, ok := p.parseStatement(); ok && st != nil {
			p.定位置(st, 起.Line, 起.Column)
			body = append(body, st)
		} else if !ok {
			return body
		}
	}
	if len(body) == 0 {
		p.errorAt(p.current(), "%s段体至少一句：空分支没有意义（§1.5.7）", kind)
	}
	return body
}

func (p *Parser) parseTry() Section {
	s := &TrySection{Name: "尝试"}
	oldTry := p.inTry
	p.inTry = true
	s.Body = p.parseContainer("尝试")
	p.inTry = oldTry
	for {
		switch p.current().Type {
		case lex.TOK_出错:
			p.next()       // 字面量「出错：」自带冒号
			p.inTry = true // 捕获段内遇到「收尾：」仍要交给本函数收束
			s.Catch = &ErrorSection{Name: "出错", Body: p.parseContainer("出错")}
			p.inTry = oldTry
		case lex.TOK_收尾:
			p.next() // 字面量「收尾：」自带冒号
			oldF := p.inFinally
			p.inFinally = true
			p.inTry = true
			s.Finally = &FinallySection{Name: "收尾", Body: p.parseContainer("收尾")}
			p.inTry = oldTry
			p.inFinally = oldF
		default:
			if s.Catch == nil {
				p.errorAt(p.current(), "尝试段缺少「出错：」子段：异常必须被捕获（§1.5.9 尝试）")
			}
			return s
		}
	}
}

func (p *Parser) parseParallel() Section {
	s := &ParallelSection{Name: "并行"}
	old := p.inParallel
	p.inParallel = true
	if p.depth >= 3 {
		p.errorAt(p.current(), "容器段嵌套超过 3 层（并行段）：§1.5.2 规定最多 3 层")
	}
	p.depth++
	for {
		t := p.current().Type
		if t == lex.TOK_段结束 {
			p.next()
			break
		}
		if t == lex.TOK_EOF || isSectionKeyword(t) {
			p.errorAt(p.current(), "容器段未收束：并行段缺少「段结束。」（§1.5.1）")
			break
		}
		起 := p.current()
		st, ok := p.parseStatement()
		if !ok {
			break
		}
		// 回填起始行列：并行段的 body 语句以前没有位置，导致段内的诊断
		// 全部落到段前最后一条语句上，三行渲染的插入符指错行（R-SER-347）。
		if st != nil {
			p.定位置(st, 起.Line, 起.Column)
		}
		// §1.11.3 规定段内每条语句是一个任务（go 后端就发成一个个 goroutine）。
		// 加锁/解锁各成一条任务时，Lock 与 Unlock 会落在不同 goroutine，
		// go 报 `sync: unlock of unlocked mutex`——所以 §1.11.7 的加锁解法
		// 在并行段内不可用，段内只能各写各的名字（R-SER-222）。
		// `原子加：计数、1。` 也算「一句一步的单任务」：§1.11.6 说原子操作的返回值
		// 「可忽略」，语句形态等价于 `计数加上1`，不需要跨任务配对的锁（R-SER-379）。
		switch st.(type) {
		case *AssignStmt, *AtomicStmt:
		default:
			p.errorAt(p.current(), "并行段内每条必须是赋值句：段内每条语句是一个任务，锁不能跨任务配对（§1.5.9 并行）")
		}
		if st != nil {
			s.Body = append(s.Body, st)
		}
		if p.at(lex.TOK_逗号) {
			p.errorAt(p.current(), "并行段内每条必须是赋值句，不得用「，」连写：并行段体一行一句（§1.5.9）")
			p.next()
		}
	}
	p.depth--
	p.inParallel = old
	return s
}

func (p *Parser) parseSystem() Section {
	s := &SystemSection{Name: "系统"}
	old := p.inSystem
	p.inSystem = true
	s.Body = p.parseContainer("系统")
	p.inSystem = old
	return s
}

func (p *Parser) parseAssembly() Section {
	s := &AssemblySection{Name: "汇编"}
	if !p.inSystem {
		p.errorAt(p.tokens[p.pos-1], "汇编段只能在系统段内：系统层才允许内联汇编（§1.5.4）")
	}
	for {
		t := p.current().Type
		if t == lex.TOK_汇编结束 {
			p.next()
			break
		}
		if t == lex.TOK_EOF || t == lex.TOK_段结束 || isSectionKeyword(t) {
			p.errorAt(p.current(), "汇编段缺少「汇编结束。」：汇编段必须显式收束（§1.5.4）")
			break
		}
		s.Code += p.next().Literal + "\n"
	}
	return s
}

func (p *Parser) parseContainer(kind string) []Statement {
	if p.depth >= 3 {
		p.errorAt(p.current(), "容器段嵌套超过 3 层（%s 段）：§1.5.2 规定最多 3 层", kind)
	}
	p.depth++
	var body []Statement
	for {
		t := p.current().Type
		if t == lex.TOK_段结束 {
			p.next()
			break
		}
		if t == lex.TOK_EOF {
			p.errorAt(p.current(), "%s段未收束：缺少「段结束。」（容器段必须显式收束，§1.5.1）", kind)
			break
		}
		if p.inTry && (t == lex.TOK_出错 || t == lex.TOK_收尾) {
			break // 交给 parseTry 收束
		}
		if isSectionKeyword(t) {
			if isNestedContainer(t) {
				if sec := p.parseSection(); sec != nil {
					body = append(body, &SectionStmt{Section: sec})
				}
				continue
			}
			p.errorAt(p.current(), "容器段未收束：%s段缺少「段结束。」（遇到新段「%s」，§1.5.1）",
				kind, strings.TrimSuffix(p.current().Literal, "："))
			break
		}
		起 := p.current()
		st, ok := p.parseStatement()
		if !ok {
			break
		}
		if st != nil {
			p.定位置(st, 起.Line, 起.Column)
			body = append(body, st)
		}
	}
	p.depth--
	return body
}

func (p *Parser) parseFunction() Section {
	s := &FunctionSection{Name: "函数"}
	if p.at(lex.TOK_标识符) {
		s.Name = p.next().Literal
	} else {
		p.errorAt(p.current(), "函数段缺少函数名：须写「函数：名，参数为…」（§1.5.6）")
	}
	p.parseFuncHeader(&s.Params, &s.ResultType)
	s.Body = p.parseContainer("函数")
	return s
}

func (p *Parser) parseGeneric() Section {
	s := &GenericSection{Name: "通用"}
	if p.at(lex.TOK_尖括号开) {
		p.next()
		for p.current().Type != lex.TOK_尖括号闭 && !p.at(lex.TOK_EOF) {
			if p.at(lex.TOK_标识符) {
				tp := p.next().Literal
				s.TypeParams = append(s.TypeParams, tp)
				if p.eat(lex.TOK_冒号) {
					if s.TypeConstraints == nil {
						s.TypeConstraints = map[string][]string{}
					}
					for {
						if !isConstraintWord(p.current().Type) {
							break
						}
						s.TypeConstraints[tp] = append(s.TypeConstraints[tp], p.next().Literal)
						if !p.eat(lex.TOK_顿号) && !p.eat(lex.TOK_逗号) {
							break
						}
					}
				}
			} else {
				p.next()
			}
			if !p.eat(lex.TOK_顿号) && !p.eat(lex.TOK_逗号) {
				break
			}
		}
		p.expect(lex.TOK_尖括号闭, "右尖括号")
	}
	p.expect(lex.TOK_冒号, "冒号")
	if p.at(lex.TOK_标识符) {
		s.Name = p.next().Literal
	}
	p.parseFuncHeader(&s.Params, &s.ResultType)
	s.Body = p.parseContainer("通用")
	return s
}

// parseFuncHeader 解析「，参数为甲〈T〉、乙〈T〉，结果为T。」
func (p *Parser) parseFuncHeader(params *[]FuncParam, result *string) {
	p.eat(lex.TOK_逗号)
	if p.eat(lex.TOK_参数为) {
		for {
			if !p.at(lex.TOK_标识符) {
				p.errorAt(p.current(), "参数须以标识符开头，实得「%s」", p.current().Literal)
				break
			}
			名tok := p.next()
			fp := FuncParam{Name: 名tok.Literal}
			if p.at(lex.TOK_数字) {
				p.errorAt(名tok, "标识符不得包含 ASCII 数字「%s」，标识符只由汉字与下划线组成（§1.4.1）", p.current().Literal)
			}
			if p.at(lex.TOK_尖括号开) {
				fp.TypeRef = p.parseTypeRef()
			} else {
				p.errorAt(p.current(), "参数「%s」缺少类型标注：参数须写「名〈类型〉」（§1.5.6）", fp.Name)
			}
			*params = append(*params, fp)
			if !p.eat(lex.TOK_顿号) && !p.eat(lex.TOK_逗号) {
				break
			}
			if p.at(lex.TOK_结果为) {
				break
			}
		}
	}
	p.eat(lex.TOK_逗号)
	if p.eat(lex.TOK_结果为) {
		*result = p.parseTypeRef()
	}
	p.expect(lex.TOK_句号, "句号")
}

func (p *Parser) parseExample() Section {
	s := &ExampleSection{Name: "例"}
	p.hasExample = true
	for {
		t := p.current().Type
		if t == lex.TOK_EOF || t == lex.TOK_段结束 || isSectionKeyword(t) {
			break
		}
		if !p.at(lex.TOK_标识符) {
			p.errorAt(p.current(), "例段只允许赋值句，实得「%s」（§1.5.8）", p.current().Literal)
			p.next()
			continue
		}
		st, ok := p.parseStatement()
		if !ok {
			break
		}
		if st == nil {
			continue
		}
		if as, isAssign := st.(*AssignStmt); isAssign {
			// §1.5.8 L976–983 两条约束：例段的项必须编译期可求值（不许 IO）；
			// 例段必须至少断言一个输出名，否则这个例段什么也没验。
			if 名, ok := 扫例段IO(as.Value); ok {
				p.errorAt(lex.Token{Line: 1, Column: 1},
					"例段不许 IO：「%s」不是编译期可求值的操作，例段的项只能是字面量、构造、列表字面量或纯函数调用（§1.5.8）", 名)
			}
			p.exampleAssigned[as.Target] = true
		} else {
			p.errorAt(p.current(), "例段只允许赋值句：例用来给出期望值（§1.5.8）")
		}
		s.Body = append(s.Body, st)
	}
	return s
}

func (p *Parser) parseOutput() Section {
	s := &OutputSection{Name: "输出"}
	for {
		if p.at(lex.TOK_句号) {
			p.next()
			break
		}
		if p.at(lex.TOK_EOF) || isSectionKeyword(p.current().Type) {
			p.errorAt(p.current(), "输出段未收束：缺少句号（§1.5.10）")
			break
		}
		if p.at(lex.TOK_顿号) {
			p.errorAt(p.current(), "输出段的顿号后缺少项（§1.5.10 输出）")
			p.next()
			continue
		}
		if e := p.parseExpr(); e != nil {
			s.Values = append(s.Values, e)
			if n, ok := e.(*IdentRef); ok {
				p.outputs = append(p.outputs, n.Name)
			}
		} else {
			p.next()
			continue
		}
		if p.eat(lex.TOK_顿号) {
			continue
		}
		p.expect(lex.TOK_句号, "句号")
		break
	}
	if p.current().Type != lex.TOK_EOF {
		p.errorAt(p.current(), "输出段必须是最后一段：其后不得再有段（§1.5.3 段序 输出）")
	}
	return s
}

// checkOutputs 校验：输出项必须在规则段或例段被赋值过（§1.5.8）。
func (p *Parser) checkOutputs(art *Article) {
	for _, name := range p.outputs {
		if p.assigned[name] {
			continue
		}
		p.errorAt(lex.Token{Line: 1, Column: 1},
			"例段不符：输出项「%s」在规则段与例段都没有赋值，无法给出期望值（§1.5.8 例）", name)
	}
	// §1.5.8 反例表：「例：甲记为1。」但 `输出：` 是 `乙` → 未断言任何输出名，例段无效。
	// 出现在输出段的名字，其在例段的赋值才是期望值；一个都没落上就什么也没验。
	if p.hasExample && len(p.outputs) > 0 && len(p.exampleAssigned) > 0 {
		断言 := false
		for _, name := range p.outputs {
			if p.exampleAssigned[name] {
				断言 = true
				break
			}
		}
		if !断言 {
			p.errorAt(lex.Token{Line: 1, Column: 1},
				"例段无效：例里没有给任何输出项赋期望值（输出项是 %s），这个例段什么也没断言（§1.5.8 反例）",
				strings.Join(p.outputs, "、"))
		}
	}
}

// ── 句 ─────────────────────────────────────────────────────

func (p *Parser) parseStatement() (Statement, bool) {
	t := p.current()
	switch t.Type {
	case lex.TOK_中断:
		// §1.15 / §1.15.1：`中断【编号】记为<函数名>。`（R-SER-366）
		// 不能留在 isExprWord 里——那会把 `中断【14】` 当成函数调用，
		// 后面的「记为」就变成多余的 token。
		p.next()
		if !p.expect(lex.TOK_方括号开, "【") {
			p.skipToSentenceEnd()
			return nil, false
		}
		p.noMergeTail = true
		号 := p.parseExpr()
		p.noMergeTail = false
		if !p.expect(lex.TOK_方括号闭, "】") {
			p.skipToSentenceEnd()
			return nil, false
		}
		if !p.expect(lex.TOK_记为, "记为") {
			p.skipToSentenceEnd()
			return nil, false
		}
		名 := p.next()
		p.stmtEnd()
		return &InterruptStmt{Span: Span{Line: t.Line, Column: t.Column}, Number: 号, Handler: 名.Literal}, true
	case lex.TOK_内存屏障:
		// §1.15：`内存屏障。`（R-SER-364）
		p.next()
		p.stmtEnd()
		return &FenceStmt{Span: Span{Line: t.Line, Column: t.Column}}, true
	case lex.TOK_内联:
		// §1.15：`内联：<函数名>。`
		// 注意：`内联` 不在封版词表（115）里，lexer 从不产生 TOK_内联，
		// 所以这一支是死码，只为 bare profile 预留。
		// 现状与裁决见 docs/inline-spec-conflict.md。
		p.next()
		if !p.expect(lex.TOK_冒号, "：") {
			p.skipToSentenceEnd()
			return nil, false
		}
		名 := p.next()
		p.stmtEnd()
		return &InlineStmt{Span: Span{Line: t.Line, Column: t.Column}, Name: 名.Literal}, true
	case lex.TOK_如果:
		return p.parseIf()
	case lex.TOK_停止循环, lex.TOK_跳过本次:
		if !p.inLoop {
			p.errorAt(t, "「%s」只能出现在循环段内：循环外的跳出没有意义（§1.6 句 5）",
				strings.TrimSuffix(t.Literal, "。"))
		}
		p.next()
		kind := "停止"
		if t.Type == lex.TOK_跳过本次 {
			kind = "跳过"
		}
		p.stmtEnd()
		return &BreakStmt{Kind: kind}, true
	case lex.TOK_返回:
		if p.inFinally {
			p.errorAt(t, "收尾段内不得「返回」：收尾必须执行完（§1.5.9 收尾）")
		}
		p.next()
		r := &ReturnStmt{}
		if !p.at(lex.TOK_句号) {
			r.Value = p.parseExpr()
		}
		p.stmtEnd()
		return r, true
	case lex.TOK_抛出:
		p.next()
		v := p.parseExpr()
		p.stmtEnd()
		return &ThrowStmt{Value: v}, true
	case lex.TOK_加锁, lex.TOK_解锁:
		p.next()
		p.expect(lex.TOK_冒号, "冒号")
		name := ""
		if p.at(lex.TOK_标识符) {
			name = p.next().Literal
		}
		p.stmtEnd()
		if t.Type == lex.TOK_加锁 {
			return &LockStmt{Name: name}, true
		}
		return &UnlockStmt{Name: name}, true
	case lex.TOK_原子加, lex.TOK_原子换:
		p.next()
		p.expect(lex.TOK_冒号, "冒号")
		name := ""
		if p.at(lex.TOK_标识符) {
			name = p.next().Literal
		}
		if !p.eat(lex.TOK_逗号) {
			p.expect(lex.TOK_顿号, "顿号")
		}
		v := p.parseExpr()
		p.stmtEnd()
		op := "加"
		if t.Type == lex.TOK_原子换 {
			op = "换"
		}
		return &AtomicStmt{Op: op, Name: name, Val: v}, true
	case lex.TOK_创建线程, lex.TOK_等待线程:
		p.next()
		p.eat(lex.TOK_冒号)
		var args []Expr
		if p.at(lex.TOK_标识符) {
			args = append(args, &IdentRef{Name: p.next().Literal})
		}
		p.stmtEnd()
		return &CallStmt{Name: strings.TrimSuffix(t.Literal, "："), Args: args}, true
	case lex.TOK_发送:
		p.next()
		p.eat(lex.TOK_冒号)
		ch := ""
		if p.at(lex.TOK_标识符) {
			ch = p.next().Literal
		}
		if !p.eat(lex.TOK_逗号) {
			p.expect(lex.TOK_顿号, "顿号")
		}
		v := p.parseExpr()
		p.stmtEnd()
		return &ChannelStmt{Op: "发送", Ch: ch, Value: v}, true
	case lex.TOK_接收:
		if p.peek(1).Type != lex.TOK_方括号开 {
			// 手册 §1.11.5：`接收：通道、目标名。` —— 通道须已声明，收到后写目标名。
			p.next()
			p.eat(lex.TOK_冒号)
			ch := ""
			if p.at(lex.TOK_标识符) {
				ch = p.next().Literal
			}
			if !p.channels[ch] {
				p.errorAt(t, "「接收」的用法错误：「%s」不是通道，接收只用于通道（§1.11.5）", ch)
				p.skipToSentenceEnd()
				return nil, false
			}
			if !p.eat(lex.TOK_逗号) {
				p.expect(lex.TOK_顿号, "顿号")
			}
			目标 := p.parseExpr()
			p.stmtEnd()
			// `接收：通道、目标。` 本身就是把收到的值写进目标名，算一次赋值（§1.11.5）。
			// 以前没登记，`输出：目标。` 会误报 E2016「在规则段与例段都没有赋值」（R-SER-339）。
			if id, ok := 目标.(*IdentRef); ok {
				p.assigned[id.Name] = true
			}
			return &ChannelStmt{Op: "接收", Ch: ch, Value: 目标}, true
		}
		p.next()
		v := p.parseArgList()
		p.stmtEnd()
		ch := ""
		if len(v) > 0 {
			if r, ok := v[0].(*IdentRef); ok {
				ch = r.Name
			}
		}
		return &ChannelStmt{Op: "接收", Ch: ch}, true
	case lex.TOK_标识符:
		return p.parseIdentStmt()
	case lex.TOK_数字, lex.TOK_文本字面量:
		p.errorAt(t, "语句不能以「%s」开头：标识符不得以数字开头（§1.4.3）", t.Literal)
		p.skipToSentenceEnd()
		return nil, false
	case lex.TOK_汇编结束:
		p.errorAt(t, "汇编段提前终止：多余的「汇编结束。」没有对应的「汇编：」（§1.5.4）")
		p.next()
		return nil, false
	case lex.TOK_汇编:
		p.errorAt(t, "汇编段只能在系统段内出现，实得在容器段内（§1.5.4 系统）")
		p.next()
		for !p.at(lex.TOK_汇编结束) && !p.at(lex.TOK_EOF) && !isSectionKeyword(p.current().Type) {
			p.next()
		}
		p.eat(lex.TOK_汇编结束)
		return nil, true
	}
	if isExprWord(t.Type) && p.peek(1).Type == lex.TOK_方括号开 {
		p.next()
		args := p.parseArgList()
		p.stmtEnd()
		return &CallStmt{Name: t.Literal, Args: args}, true
	}
	if t.Type == lex.TOK_记为 {
		p.errorAt(t, "标识符不得使用词表词「记为」：词表词不能作名字（§1.4.3）")
	} else {
		p.errorAt(t, "无法识别的语句：token 为 %s（「%s」不在词表内）", t.Type.String(), t.Literal)
	}
	p.skipToSentenceEnd()
	return nil, false
}

func (p *Parser) parseIf() (Statement, bool) {
	p.next() // 如果
	s := &IfStmt{}
	s.Condition = p.parseCondition()
	if !p.at(lex.TOK_逗号) {
		p.errorAt(p.current(), "词表外：条件「%s」后出现「%s」，比较词必须在词表内（等于/不等于/大于/小于/不大于/不小于）",
			literalOf(s.Condition), p.current().Literal)
		p.skipToSentenceEnd()
		return s, false
	}
	p.next()
	oldBr := p.inBranch
	p.inBranch = true
	s.ThenBody = p.parseBranch("如果")
	p.inBranch = oldBr
	if p.eat(lex.TOK_分号) {
		if !p.atWord("否则") {
			p.errorAt(p.current(), "条件句缺少「否则」分支：句式 3 为「如果…，…；否则，…。」（§1.6）")
			p.skipToSentenceEnd()
			return s, false
		}
		p.next()
		p.expect(lex.TOK_逗号, "逗号")
		p.inBranch = true
		s.ElseBody = p.parseBranch("否则")
		p.inBranch = false
		if !p.eat(lex.TOK_句号) {
			p.errorAt(p.current(), "条件句缺少句号收束（§1.6 句式 3）")
		}
		return s, true
	}
	// 守卫句：分支体只含 抛出 / 返回 时允许省略「否则」（§1.6 句式 3 的守卫形态，
	// 示例 找最大/栈 依赖此形态：如果列表为空，抛出「…」。）
	if 只含终止句(s.ThenBody) {
		p.eat(lex.TOK_句号)
		return s, true
	}
	p.errorAt(p.current(), "条件句缺少「否则」分支：句式 3 要求「如果…，…；否则，…。」（§1.6）")
	p.eat(lex.TOK_句号)
	return s, false
}

// 只含终止句 判断分支是否只有 抛出/返回（守卫句，可省略「否则」）。
func 只含终止句(body []Statement) bool {
	if len(body) == 0 {
		return false
	}
	for _, st := range body {
		switch st.(type) {
		case *ThrowStmt, *ReturnStmt, *BreakStmt:
		default:
			return false
		}
	}
	return true
}

// parseBranch 解析分支体：简单句用「，」分隔，遇「；」「。」止。
func (p *Parser) parseBranch(kind string) []Statement {
	var body []Statement
	for {
		t := p.current().Type
		if t == lex.TOK_EOF || t == lex.TOK_分号 || t == lex.TOK_句号 || t == lex.TOK_段结束 {
			break
		}
		if t == lex.TOK_如果 {
			p.errorAt(p.current(), "条件句的分支内不得再写条件句：分支只允许简单句（§1.6 条件）")
			p.next()
			p.parseCondition()
			break
		}
		if isSectionKeyword(t) || t == lex.TOK_循环 || t == lex.TOK_匹配 || t == lex.TOK_尝试 {
			p.errorAt(p.current(), "%s 分支内不得写容器段：分支只允许简单句（§1.6）", kind)
			break
		}
		起 := p.current()
		st, ok := p.parseSimpleStatement()
		if !ok {
			break
		}
		if st != nil {
			p.定位置(st, 起.Line, 起.Column)
			body = append(body, st)
		}
		if p.eat(lex.TOK_逗号) {
			continue
		}
		// ：「如果…，甲记为1；乙记为2；否则，…。」——分号把同分支的多条简单句串起来，
		// 只有当分号后不是「否则」时才是分支内的续句。
		if p.at(lex.TOK_分号) && !p.atWordOffset(1, "否则") && p.peek(1).Type != lex.TOK_句号 {
			p.next()
			continue
		}
		break
	}
	if len(body) == 0 {
		p.errorAt(p.current(), "%s 分支至少一句：空分支没有意义（§1.6）", kind)
	}
	return body
}

// parseSimpleStatement 解析分支内允许的简单句（赋值/调用/跳出/返回/抛出）。
func (p *Parser) parseSimpleStatement() (Statement, bool) {
	t := p.current().Type
	switch t {
	case lex.TOK_标识符:
		return p.parseIdentStmt()
	case lex.TOK_停止循环, lex.TOK_跳过本次, lex.TOK_返回, lex.TOK_抛出:
		return p.parseStatement()
	// 集合操作是词表词（不是普通标识符），语义上就是「调用」：
	// §1.6 句式 3 的分支允许调用，所以它们也得能写进分支里（R-SER-158）
	case lex.TOK_追加, lex.TOK_删除, lex.TOK_插入:
		return p.parseStatement()
	case lex.TOK_记为, lex.TOK_如果:
		if t == lex.TOK_记为 {
			p.errorAt(p.current(), "标识符不得使用词表词「记为」：词表词不能作名字（§1.4.3）")
		}
	}
	p.errorAt(p.current(), "分支内只允许简单句（赋值/调用/跳出/返回/抛出），实得「%s」", p.current().Literal)
	p.skipToSentenceEnd()
	return nil, false
}

// parseIdentStmt 解析以标识符开头的句：赋值、索引赋值、调用。
func (p *Parser) parseIdentStmt() (Statement, bool) {
	nameTok := p.next()
	name := nameTok.Literal
	// 「首项记为…」：词表优先会把 项 切成独立 token（§1.4.2），
	// 句首出现「标识符 + 项 + 记为」时按一个名字收并。
	if p.at(lex.TOK_项) && p.peek(1).Type == lex.TOK_记为 {
		p.next()
		name += "项"
	}
	switch p.current().Type {
	case lex.TOK_记为:
		p.next()
		v := p.parseExpr()
		p.stmtEnd()
		p.assigned[name] = true
		return &AssignStmt{Target: name, Value: v}, true
	case lex.TOK_尖括号开:
		类型 := p.parseTypeRef()
		if !p.expect(lex.TOK_记为, "记为") {
			p.skipToSentenceEnd()
			return nil, false
		}
		v := p.parseExpr()
		p.stmtEnd()
		p.assigned[name] = true
		return &AssignStmt{Target: name, Type: 类型, Value: v}, true
	case lex.TOK_的:
		// §1.15 系统层解引用写：`甲的地址的取值记为9。`
		// 必须在下面把「地址」当字段名之前拦下来——否则 `地址` 被读成字段名，
		// 紧接着 expect「记为」就撞上第二层的「的」（R-SER-359）。
		if p.peek(1).Type == lex.TOK_地址 || p.peek(1).Type == lex.TOK_取值 {
			基 := Expr(&IdentRef{Name: name})
			for p.at(lex.TOK_的) && (p.peek(1).Type == lex.TOK_地址 || p.peek(1).Type == lex.TOK_取值) {
				p.next()
				if p.current().Type == lex.TOK_地址 {
					p.next()
					基 = &AddressExpr{Value: 基}
				} else {
					p.next()
					基 = &DerefExpr{Value: 基}
				}
			}
			if !p.expect(lex.TOK_记为, "记为") {
				p.skipToSentenceEnd()
				return nil, false
			}
			v := p.parseExpr()
			p.stmtEnd()
			return &AssignStmt{Ptr: 基, Value: v}, true
		}
		p.next()
		if p.eat(lex.TOK_第) {
			p.noMergeTail = true // 禁止把「项」并进下标名字
			idx := p.parseExpr()
			p.noMergeTail = false
			p.expect(lex.TOK_项, "项")
			if !p.expect(lex.TOK_记为, "记为") {
				p.skipToSentenceEnd()
				return nil, false
			}
			v := p.parseExpr()
			p.stmtEnd()
			return &AssignStmt{Target: name, Index: idx, Value: v}, true
		}
		// 字段访问：「甲的数据记为…」或「甲的数据的第1项记为…」
		f := p.next().Literal
		var idx Expr
		// 字段后还能再跟一层「的」接下标（§1.8.2：记录字段里的列表元素）
		if p.at(lex.TOK_的) && p.peek(1).Type == lex.TOK_第 {
			p.next()
		}
		if p.eat(lex.TOK_第) {
			p.noMergeTail = true // 禁止把「项」并进下标名字
			idx = p.parseExpr()
			p.noMergeTail = false
			p.expect(lex.TOK_项, "项")
		}
		if !p.expect(lex.TOK_记为, "记为") {
			p.skipToSentenceEnd()
			return nil, false
		}
		v := p.parseExpr()
		p.stmtEnd()
		return &AssignStmt{Target: name, Field: f, Index: idx, Value: v}, true
	case lex.TOK_方括号开:
		args := p.parseArgList()
		p.stmtEnd()
		return &CallStmt{Name: name, Args: args}, true
	}
	// `乙1〈整数〉记为2。`：名字在词法层被切成 `乙` + `1`，这里上下文足以判定（R-SER-221）
	if p.at(lex.TOK_数字) {
		p.errorAt(p.current(), "标识符不得包含 ASCII 数字「%s」，标识符只由汉字与下划线组成（§1.4.1）", p.current().Literal)
		p.skipToSentenceEnd()
		return nil, false
	}
	p.errorAt(p.current(), "词表外：语句「%s」后出现「%s」，不在词表内 —— 赋值须用「记为」，调用须写「%s【…】」（§1.6）",
		name, p.current().Literal, name)
	p.skipToSentenceEnd()
	return nil, false
}

// ── 条件 ────────────────────────────────────────────────────

func (p *Parser) parseCondition() Expr {
	return p.parseOr()
}

// ── 项（表达式）────────────────────────────────────────────

func (p *Parser) parseExpr() Expr {
	return p.parseOr()
}

func (p *Parser) parseOr() Expr {
	left := p.parseCompare()
	op := ""
	for {
		t := p.current().Type
		if t != lex.TOK_并且 && t != lex.TOK_或者 {
			break
		}
		name := p.next().Literal
		if op != "" && op != name {
			p.errorAt(p.tokens[p.pos-1], "并且 与 或者 不得混用：逻辑条件必须拆成两句（§1.6）")
		}
		op = name
		right := p.parseCompare()
		left = &BinaryExpr{Op: name, Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseCompare() Expr {
	left := p.parseShift()
	if isCompareOp(p.current().Type) {
		opTok := p.next()
		right := p.parseShift()
		left = &BinaryExpr{Op: opTok.Literal, Left: left, Right: right}
		if isCompareOp(p.current().Type) {
			p.errorAt(p.current(), "比较词不得连用：「%s」后再出现「%s」（§1.7.2）",
				opTok.Literal, p.current().Literal)
		}
	}
	return left
}

func isCompareOp(t lex.TokenType) bool {
	switch t {
	case lex.TOK_等于, lex.TOK_不等于, lex.TOK_大于, lex.TOK_小于, lex.TOK_不大于, lex.TOK_不小于:
		return true
	}
	return false
}

func (p *Parser) parseShift() Expr {
	left := p.parseAdd()
	for p.at(lex.TOK_左移) || p.at(lex.TOK_右移) {
		op := p.next().Literal
		right := p.parseAdd()
		left = &BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseAdd() Expr {
	left := p.parseMul()
	for {
		t := p.current().Type
		if t != lex.TOK_加上 && t != lex.TOK_减去 && t != lex.TOK_按位或 &&
			t != lex.TOK_按位异或 && t != lex.TOK_连接 {
			break
		}
		op := p.next().Literal
		if p.at(lex.TOK_句号) || p.at(lex.TOK_逗号) || p.at(lex.TOK_顿号) {
			p.errorAt(p.current(), "二元运算符「%s」缺少右操作数（§1.7 项）", op)
			return left
		}
		right := p.parseMul()
		left = &BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseMul() Expr {
	left := p.parseUnary()
	for {
		t := p.current().Type
		if t != lex.TOK_乘以 && t != lex.TOK_除以 && t != lex.TOK_取余 && t != lex.TOK_按位与 {
			break
		}
		op := p.next().Literal
		if p.at(lex.TOK_句号) || p.at(lex.TOK_逗号) || p.at(lex.TOK_顿号) {
			p.errorAt(p.current(), "二元运算符「%s」缺少右操作数（§1.7 项）", op)
			return left
		}
		right := p.parseUnary()
		left = &BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseUnary() Expr {
	switch p.current().Type {
	case lex.TOK_不是:
		// `不是` 是逻辑非，优先级低于比较：`不是甲等于0` = `不是(甲等于0)`（§1.7.2 / R-SER-132）
		op := p.next().Literal
		return &UnaryExpr{Op: op, Operand: p.parseCompare()}
	case lex.TOK_取反, lex.TOK_负:
		// 取反 / 负 是算术一元，优先级最高
		op := p.next().Literal
		return &UnaryExpr{Op: op, Operand: p.parseUnary()}
	}
	return p.parsePostfix()
}

func (p *Parser) parsePostfix() Expr {
	e := p.parsePrimary()
	for p.at(lex.TOK_的) {
		p.next()
		switch p.current().Type {
		case lex.TOK_项数:
			p.next()
			e = &CollectionExpr{Op: "项数", Target: e}
		case lex.TOK_字数:
			p.next()
			e = &CollectionExpr{Op: "字数", Target: e}
		case lex.TOK_第:
			p.next()
			p.noMergeTail = true
			idx := p.parseExpr()
			p.noMergeTail = false
			p.expect(lex.TOK_项, "项")
			e = &IndexExpr{Target: e, Index: idx}
		case lex.TOK_地址:
			p.next()
			e = &AddressExpr{Value: e}
		case lex.TOK_取值:
			p.next()
			e = &DerefExpr{Value: e}
		case lex.TOK_标识符:
			f := p.next().Literal
			e = &FieldExpr{Target: e, Field: f}
		default:
			p.errorAt(p.current(), "「的」后须接 项数/字数/第N项/字段名/地址/取值，实得「%s」（§1.7.3）",
				p.current().Literal)
			return e
		}
	}
	return e
}

func (p *Parser) parsePrimary() Expr {
	t := p.current()
	switch t.Type {
	case lex.TOK_原子加, lex.TOK_原子换:
		// 原子的表达式形态（§1.11.6：`原子加`/`原子换` 都返回旧值）。
		// 例句 `旧值记为原子加：计数、1。` 的右值是这里的表达式，不是语句。
		p.next()
		p.expect(lex.TOK_冒号, "冒号")
		名 := ""
		if p.at(lex.TOK_标识符) {
			名 = p.next().Literal
		} else {
			p.errorAt(p.current(), "「原子」操作缺少目标名：须写「原子加：名、值。」（§1.11.6）")
		}
		if !p.eat(lex.TOK_逗号) {
			p.expect(lex.TOK_顿号, "顿号")
		}
		v := p.parseExpr()
		op := "加"
		if t.Type == lex.TOK_原子换 {
			op = "换"
		}
		return &AtomicExpr{Op: op, Name: 名, Val: v}
	case lex.TOK_书名号开:
		// 跨篇引用（§1.9.3）：《篇名》的 名 【参数…】
		p.next()
		篇 := ""
		if p.是名字token() {
			篇 = p.next().Literal
		} else {
			p.errorAt(p.current(), "跨篇引用缺少篇名：《》内须写篇名（§1.9.3）")
		}
		p.expectQuiet(lex.TOK_书名号闭)
		if !p.at(lex.TOK_的) {
			p.errorAt(p.current(), "跨篇引用必须写「《%s》的」前缀，不允许省略（§1.9.3）", 篇)
			return &CrossRefExpr{Article: 篇}
		}
		p.next()
		名 := ""
		if p.是名字token() {
			名 = p.next().Literal
		} else {
			p.errorAt(p.current(), "跨篇引用缺少名字：《%s》的 后须写被引用的名字（§1.9.3）", 篇)
		}
		引用 := &CrossRefExpr{Article: 篇, Name: 名}
		if p.at(lex.TOK_方括号开) {
			引用.Args = p.parseArgList()
		}
		return 引用
	case lex.TOK_数字:
		p.next()
		return &NumberLit{Value: t.Literal, IsFloat: strings.ContainsAny(t.Literal, ".．")}
	case lex.TOK_文本字面量:
		p.next()
		return &TextLit{Value: t.Literal}
	case lex.TOK_真, lex.TOK_假:
		p.next()
		return &BoolLit{Value: t.Type == lex.TOK_真}
	case lex.TOK_空, lex.TOK_空指针, lex.TOK_空文本, lex.TOK_零值:
		p.next()
		return &NullLit{TypeName: t.Literal}
	case lex.TOK_圆括号开:
		p.errorAt(t, "表达式括号「（）」不提供：括号只用于注释，Serica 用拆句代替括号（§1.7.4 括号）")
		p.next()
		if e := p.parseExpr(); e != nil {
			p.expectQuiet(lex.TOK_圆括号闭)
			return &ParenExpr{Inner: e}
		}
		return nil
	case lex.TOK_转换:
		p.next()
		if p.at(lex.TOK_尖括号开) {
			name := p.parseTypeRef()
			args := p.parseArgList()
			var v Expr
			if len(args) > 0 {
				v = args[0]
			}
			return &CastExpr{TypeName: name, Value: v}
		}
		args := p.parseArgList()
		return &CallExpr{Name: t.Literal, Args: args}
	case lex.TOK_数组:
		p.next()
		name := "数组"
		if p.at(lex.TOK_尖括号开) {
			name += p.parseTypeRef()
		} else {
			// 手册里数组一律带元素类型（`数组〈整数〉`），裸 `数组` 无法确定元素布局（§1.8）
			p.errorAt(p.current(), "类型引用缺失：`数组` 须带元素类型，写成「数组〈整数〉」（§1.8）")
		}
		if p.at(lex.TOK_方括号开) {
			// 字面量：数组〈整数〉【90、85、77】，长度 = 元素个数（§1.8.2.1）
			return &ArrayLit{TypeName: name, Items: p.parseArgList()}
		}
		if p.at(lex.TOK_尖括号开) {
			// 定量声明：数组〈整数〉〈3〉
			p.next()
			长度 := p.parseExpr()
			p.expect(lex.TOK_尖括号闭, "右尖括号")
			return &ArrayLit{TypeName: name, Len: 长度}
		}
		p.errorAt(p.current(), "定长数组缺少长度：数组〈类型〉须带「【…】」或「〈长度〉」（§1.7.3 数组）")
		return &AllocExpr{TypeName: name}
	case lex.TOK_字符:
		p.next()
		args := p.parseArgList()
		if len(args) == 1 {
			if tl, ok := args[0].(*TextLit); ok && len([]rune(tl.Value)) == 1 {
				return &CharLit{Value: []rune(tl.Value)[0]}
			}
			// 字符是 u32 的 Unicode 标量值（§1.8 类型表）：
			// 0x110000 以上与代理区 0xD800–0xDFFF 都不是合法标量值
			if nl, ok := args[0].(*NumberLit); ok && !nl.IsFloat {
				if v, err := strconv.ParseInt(nl.Value, 10, 64); err == nil {
					if v < 0 || v > 0x10FFFF || (v >= 0xD800 && v <= 0xDFFF) {
						p.errorAt(p.current(), "字符标量值越界：须在 0..1114111（U+10FFFF）且不落在代理区 0xD800–0xDFFF，实得 %d（§1.8）", v)
					}
				}
			}
		}
		return &CallExpr{Name: "字符", Args: args}
	case lex.TOK_可选, lex.TOK_成败, lex.TOK_弱引用, lex.TOK_易变:
		p.next()
		name := t.Literal
		if p.at(lex.TOK_尖括号开) {
			name += p.parseTypeRef()
		}
		if p.at(lex.TOK_方括号开) {
			return &CallExpr{Name: name, Args: p.parseArgList()}
		}
		return &IdentRef{Name: name}
	case lex.TOK_列表:
		p.next()
		name := "列表"
		if p.at(lex.TOK_尖括号开) {
			name += p.parseTypeRef()
		}
		if p.at(lex.TOK_方括号开) {
			return &CallExpr{Name: name, Args: p.parseArgList()}
		}
		p.errorAt(p.current(), "列表项缺少内容：实得「%s」", p.current().Literal)
		return &CallExpr{Name: name}
	case lex.TOK_标识符:
		p.next()
		name := t.Literal
		if p.at(lex.TOK_项) && !p.noMergeTail && isNameTail(p.peek(1).Type) {
			p.next() // 「返回首项。」：项 被词表切成独立 token
			name += "项"
		}
		if p.at(lex.TOK_方括号开) {
			args := p.parseArgList()
			if p.records[name] && len(args) > 0 && !p.lastArgsLabeled {
				p.errorAt(t, "构造缺少字段名：记录「%s」的构造须写「字段：项」（§1.7.3 构造）", name)
			}
			return &CallExpr{Name: name, Args: args}
		}
		return &IdentRef{Name: name}
	}
	// 内置名 / 类型词作前缀调用
	if isExprWord(t.Type) {
		p.next()
		name := t.Literal
		if p.at(lex.TOK_尖括号开) {
			name += p.parseTypeRef()
		}
		if p.at(lex.TOK_方括号开) {
			return &CallExpr{Name: name, Args: p.parseArgList()}
		}
		return &IdentRef{Name: name}
	}
	// 二元运算符出现在「期待一个项」的位置，最常见的成因是把 `（…）` 当分组用了：
	// 手册 §1.4.5 规定 `（` 只能是注释，所以 `（甲加上乙）乘以丙` 里
	// `（甲加上乙）` 会被当注释吃掉，落到这里的正是后面的 `乘以`。
	// 光说「乘以不是项」指不到根因，补一句括号提示（§1.7.4 括号；R-SER-353）。
	switch t.Type {
	case lex.TOK_加上, lex.TOK_减去, lex.TOK_乘以, lex.TOK_除以, lex.TOK_取余,
		lex.TOK_大于, lex.TOK_小于, lex.TOK_不小于, lex.TOK_不大于,
		lex.TOK_等于, lex.TOK_不等于, lex.TOK_并且, lex.TOK_或者:
		p.errorAt(t, "无法解析表达式：token 为 %s（「%s」不是项，§1.7）。"+
			"若这里想用「（…）」分组：括号只用于注释、不能用来分组（§1.7.4），请拆句改写",
			t.Type.String(), t.Literal)
		p.next()
		return nil
	}
	p.errorAt(t, "无法解析表达式：token 为 %s（「%s」不是项，§1.7）", t.Type.String(), t.Literal)
	p.next()
	return nil
}

// parseArgList 解析「【项、项、…】」，返回项列表；记录是否出现过「字段：」前缀。
func (p *Parser) parseArgList() []Expr {
	labeled := false
	defer func() { p.lastArgsLabeled = labeled }()
	if !p.expect(lex.TOK_方括号开, "左方括号") {
		return nil
	}
	var out []Expr
	for {
		if p.at(lex.TOK_方括号闭) {
			p.next()
			return out
		}
		if p.at(lex.TOK_EOF) {
			p.errorAt(p.current(), "参数列表未闭合：缺少「】」")
			return out
		}
		if p.at(lex.TOK_顿号) {
			p.errorAt(p.current(), "参数列表出现空项：顿号后必须有项")
			p.next()
			continue
		}
		标签 := ""
		if (p.at(lex.TOK_标识符) || p.at(lex.TOK_文本字面量)) && p.peek(1).Type == lex.TOK_冒号 {
			labeled = true
			标签 = p.current().Literal
			p.next() // 字段名
			p.next() // 冒号
		}
		e := p.parseExpr()
		if e == nil {
			p.next()
			continue
		}
		if 标签 != "" && e != nil {
			e = &LabeledArg{Label: 标签, Value: e}
		}
		out = append(out, e)
		if p.eat(lex.TOK_顿号) || p.eat(lex.TOK_逗号) {
			continue
		}
		if p.at(lex.TOK_方括号闭) {
			p.next()
			return out
		}
		p.errorAt(p.current(), "参数列表须用「、」分隔并以「】」收束，实得「%s」", p.current().Literal)
		p.next()
	}
}

// ── 类型引用 ────────────────────────────────────────────────

func (p *Parser) parseTypeRef() string {
	if p.at(lex.TOK_尖括号开) {
		// 「甲〈整数〉」：调用点直接停在 〈 上，把整个括号组当类型
		p.next()
		var inner strings.Builder
		first := true
		for !p.at(lex.TOK_尖括号闭) && !p.at(lex.TOK_EOF) {
			if !first {
				inner.WriteString("、")
			}
			first = false
			if p.at(lex.TOK_数字) {
				inner.WriteString(p.next().Literal)
				continue
			}
			// 类型参数间的分隔符与约束冒号必须消费，否则循环不前进
			if p.at(lex.TOK_顿号) || p.at(lex.TOK_逗号) || p.at(lex.TOK_冒号) {
				if sep := p.next(); sep.Type == lex.TOK_冒号 {
					inner.WriteString("：")
				}
				continue
			}
			before := p.pos
			子 := p.parseTypeRef()
			if p.pos == before {
				p.next()
				continue
			}
			inner.WriteString(子)
		}
		p.expect(lex.TOK_尖括号闭, "右尖括号")
		return "〈" + inner.String() + "〉"
	}
	t := p.current()
	var sb strings.Builder
	switch {
	case isTypeWord(t.Type):
		sb.WriteString(t.Literal)
		p.next()
		// 宽度后缀（手册 §1.3 L589「不增词」）：整数8/16/32/64/128、
		// 正整数8/16/32/64、小数32/64 紧跟在类型词后，是同一类型的宽度，
		// 不是数组定量那种「正整数、8」两个类型参数。合并成单一类型名，
		// 让下游看到「正整数8」而非误导的「正整数、8」（R-SER-330）。
		// 宽度类型的完整语义尚未实现；此处只保证诊断准确。
		if p.at(lex.TOK_数字) && 是宽度后缀(t.Type, p.current().Literal) {
			sb.WriteString(p.next().Literal)
		}
	case t.Type == lex.TOK_标识符:
		sb.WriteString(t.Literal)
		p.next()
	default:
		p.errorAt(t, "类型引用缺失：此处需要类型（整数/文本/记录名等），实得「%s」", t.Literal)
		return ""
	}
	for p.at(lex.TOK_尖括号开) {
		p.next()
		sb.WriteString("〈")
		first := true
		for !p.at(lex.TOK_尖括号闭) && !p.at(lex.TOK_EOF) {
			if !first {
				sb.WriteString("、")
			}
			first = false
			if p.at(lex.TOK_数字) {
				sb.WriteString(p.next().Literal)
				continue
			}
			if p.at(lex.TOK_顿号) || p.at(lex.TOK_逗号) || p.at(lex.TOK_冒号) {
				if sep := p.next(); sep.Type == lex.TOK_冒号 {
					sb.WriteString("：")
				}
				continue
			}
			before := p.pos
			子 := p.parseTypeRef()
			if p.pos == before {
				// 解析器没前进：吞一个 token 打破死循环（诊断已记）
				p.next()
				continue
			}
			sb.WriteString(子)
		}
		p.expect(lex.TOK_尖括号闭, "右尖括号")
		sb.WriteString("〉")
	}
	return sb.String()
}

// 是宽度后缀 判断紧跟类型词的数字是否是手册 §1.3 L589 规定的宽度后缀。
// 整数：8/16/32/64/128；正整数：8/16/32/64；小数：32/64。
func 是宽度后缀(基 lex.TokenType, 数字 string) bool {
	var 允许 map[string]bool
	switch 基 {
	case lex.TOK_整数:
		允许 = map[string]bool{"8": true, "16": true, "32": true, "64": true, "128": true}
	case lex.TOK_正整数:
		允许 = map[string]bool{"8": true, "16": true, "32": true, "64": true}
	case lex.TOK_小数:
		允许 = map[string]bool{"32": true, "64": true}
	default:
		return false
	}
	return 允许[数字]
}

func isTypeWord(t lex.TokenType) bool {
	switch t {
	case lex.TOK_整数, lex.TOK_正整数, lex.TOK_小数, lex.TOK_真假, lex.TOK_字符,
		lex.TOK_文本, lex.TOK_空, lex.TOK_数组, lex.TOK_列表, lex.TOK_指针,
		lex.TOK_函数类型, lex.TOK_可选, lex.TOK_成败, lex.TOK_可比较, lex.TOK_可复制,
		lex.TOK_可排序, lex.TOK_可哈希, lex.TOK_弱引用, lex.TOK_易变:
		return true
	}
	return false
}

// isExprWord 判断能否作为项前缀的内置名 token。
func isExprWord(t lex.TokenType) bool {
	switch t {
	case lex.TOK_项数, lex.TOK_字数, lex.TOK_连接, lex.TOK_截取, lex.TOK_追加,
		lex.TOK_删除, lex.TOK_插入, lex.TOK_申请内存, lex.TOK_释放内存, lex.TOK_复制内存,
		lex.TOK_比较内存, lex.TOK_地址, lex.TOK_取值, lex.TOK_对齐为, lex.TOK_内存屏障,
		lex.TOK_端口读, lex.TOK_端口写, lex.TOK_内联, lex.TOK_创建线程,
		lex.TOK_等待线程, lex.TOK_发送, lex.TOK_接收, lex.TOK_公开, lex.TOK_私有,
		lex.TOK_转换:
		return true
	}
	return false
}

// isConstraintWord 判断是否是类型参数可用的约束词（§1.8.4）。
func isConstraintWord(t lex.TokenType) bool {
	switch t {
	case lex.TOK_可比较, lex.TOK_可复制, lex.TOK_可排序, lex.TOK_可哈希:
		return true
	}
	return false
}

// isNameTail 判断名字尾词合并后是否到达句子边界。
func isNameTail(t lex.TokenType) bool {
	switch t {
	case lex.TOK_句号, lex.TOK_顿号, lex.TOK_逗号, lex.TOK_分号,
		lex.TOK_方括号闭, lex.TOK_段结束, lex.TOK_EOF, lex.TOK_记为,
		lex.TOK_圆括号闭, lex.TOK_冒号:
		return true
	}
	return false
}

// literalOf 把项还原成文本，用于重复判断与错误消息。
func literalOf(e Expr) string {
	switch v := e.(type) {
	case *NumberLit:
		return v.Value
	case *TextLit:
		return "「" + v.Value + "」"
	case *IdentRef:
		return v.Name
	case *BoolLit:
		if v.Value {
			return "真"
		}
		return "假"
	case *NullLit:
		return v.TypeName
	}
	return ""
}

// ── 例段的两条约束（§1.5.8 L976–983）──────────────────────────

// 例段禁用名：含 IO 的内置操作。例段要做的是**编译期**断言，
// 求值必须纯（字面量、构造、列表字面量、纯函数调用）。
var 例段禁IO = map[string]bool{
	"读取文本": true, "写入文本": true, "读取参数": true, "写入错误": true,
	"读取环境": true, "启动程序": true, "等待程序": true,
	"打开连接": true, "发送文本": true, "接收文本": true, "关闭连接": true,
}

// 扫例段IO 递归找表达式里用到的 IO 内置，返回第一个命中的名字。
func 扫例段IO(e Expr) (string, bool) {
	switch v := e.(type) {
	case *CallExpr:
		if 例段禁IO[v.Name] {
			return v.Name, true
		}
		for _, a := range v.Args {
			if n, ok := 扫例段IO(a); ok {
				return n, true
			}
		}
	case *BinaryExpr:
		if n, ok := 扫例段IO(v.Left); ok {
			return n, true
		}
		if v.Right != nil {
			if n, ok := 扫例段IO(v.Right); ok {
				return n, true
			}
		}
	case *UnaryExpr:
		return 扫例段IO(v.Operand)
	case *ParenExpr:
		return 扫例段IO(v.Inner)
	case *CastExpr:
		return 扫例段IO(v.Value)
	case *IndexExpr:
		if n, ok := 扫例段IO(v.Target); ok {
			return n, true
		}
		return 扫例段IO(v.Index)
	case *FieldExpr:
		return 扫例段IO(v.Target)
	case *CollectionExpr:
		if n, ok := 扫例段IO(v.Target); ok {
			return n, true
		}
		for _, a := range v.Args {
			if n, ok := 扫例段IO(a); ok {
				return n, true
			}
		}
	case *LabeledArg:
		return 扫例段IO(v.Value)
	case *ArrayLit:
		for _, it := range v.Items {
			if n, ok := 扫例段IO(it); ok {
				return n, true
			}
		}
		if v.Len != nil {
			return 扫例段IO(v.Len)
		}
	case *AllocExpr:
		// 申请内存【4096】这类系统层内置同样不是编译期可求值的
		if n, ok := 扫例段IO(v.Size); ok {
			return n, true
		}
	}
	return "", false
}
