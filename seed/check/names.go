// Package check 做名字解析与类型校验（手册 §1.9 / §1.8）。
//
// 分层纪律（R-SER-11）：本包只看 AST，不碰源码文本，也不产生 token。
package check

import (
	"fmt"
	"strings"

	"serica/seed/diag"
	"serica/seed/lex"
	"serica/seed/parse"
)

// 禁名成员 是 §1.9.6 第 2 条点名的四个内置成员名。不能直接复用 内置成员名 整张表：
// 那张表还含 `值`、`错误`、`载荷`，而 tests/示例/栈.serica 正是用 `值` 当名字，
// 手册的禁名名单只有这四个（R-SER-197）
var 禁名成员 = map[string]bool{"有值": true, "无值": true, "成功": true, "失败": true}

// 是保留名 内置名与四个禁名成员都不许当标识符（§1.9.6 第 2 条 / E3006）
func 是保留名(s string) bool { return 内置名[s] || 禁名成员[s] }

// Error 是名字/类型层的诊断。位置信息尚未进 AST，行号列号记 0（见 ERRORS R-SER-38）。
type Error struct {
	Line    int
	Column  int
	Message string
}

// Code 返回错误码。
func (e Error) Code() string {
	if c := diag.Lookup(e.Message); c != "" {
		return c
	}
	return "E9xxx"
}

func (e Error) Error() string {
	return fmt.Sprintf("文件:%d:%d [%s] %s", e.Line, e.Column, e.Code(), e.Message)
}

// 内置名 与词法层的内置名表同源。
var 内置名 = map[string]bool{}

func init() {
	for _, n := range lex.BuiltinNames() {
		内置名[n] = true
	}
	for _, n := range lex.WordList() {
		词表词[n] = true
	}
}

// 词表词 只允许作引用（如 列表、截取、申请内存），不能作声明名。
var 词表词 = map[string]bool{}

// 成员名 是所有枚举/联合/可选/成败的成员名，允许在匹配与构造里裸用。
var 成员名 = map[string]bool{}

// 内置成员名：可选/成败 这类带标签容器的成员，名字层无法区分容器类型，交给类型层判定
var 内置成员名 = map[string]bool{"值": true, "有值": true, "无值": true, "成功": true, "失败": true, "错误": true, "载荷": true}

// 名表 是名字解析过程的状态。
type 名表 struct {
	篇级  map[string]bool
	导出项 []string        // `导出：` 段列出的名字（§1.9.4 校验用）
	字段  map[string]bool // 全篇记录字段名的并集（字段不存在 → E3009）
	有导入 bool
	错误  []Error
	行   int // 当前语句起始行（诊断三行用，§9.3）
	列   int
}

func 新名表() *名表 { return &名表{篇级: map[string]bool{}, 字段: map[string]bool{}} }

func (t *名表) 报(格式 string, 参数 ...any) {
	t.错误 = append(t.错误, Error{Line: t.行, Column: t.列, Message: fmt.Sprintf(格式, 参数...)})
}

// Names 做两遍名字解析：先收集全篇篇级名，再逐段检查引用（§1.9.5）。
func Names(art *parse.Article) []Error {
	t := 新名表()
	t.收集(art)
	t.检查导出项()
	t.检查(art)
	return t.错误
}

// 检查导出项 §1.9.4：`导出：` 只能列篇级名字。
// 必须在 t.收集 之后跑——导出段在段序里排在函数段之前，
// 扫到它时被导出的函数还没登记进篇级表。
func (t *名表) 检查导出项() {
	已见 := map[string]bool{}
	for _, n := range t.导出项 {
		if 已见[n] {
			t.报("名字重复：导出项「%s」列了不止一次（§1.9.4）", n)
			continue
		}
		已见[n] = true
		if !t.篇级[n] {
			t.报("导出项「%s」不是篇级名字：`导出：` 只能列篇级名（常数/类型/记录/枚举/联合/"+
				"输入/设定/锁/线程/通道/函数/通用），局部变量与参数不能导出（§1.9.4）", n)
		}
	}
}

// 收集 第一遍：篇级名字、记录字段、枚举成员、参数与遮蔽。
func (t *名表) 收集(art *parse.Article) {
	for _, sec := range art.Sections {
		if h, ok := sec.(interface{ At() (int, int) }); ok {
			if 行, 列 := h.At(); 行 > 0 {
				t.行, t.列 = 行, 列
			}
		}
		switch s := sec.(type) {
		case *parse.ImportSection:
			t.有导入 = true
		case *parse.ConstSection:
			for _, e := range s.Entries {
				t.登记篇级(e.Name, "常数")
			}
		case *parse.TypeSection:
			for _, e := range s.Entries {
				t.登记篇级(e.Name, "类型")
			}
		case *parse.RecordSection:
			for _, e := range s.Entries {
				t.登记篇级(e.Name, "记录")
				字段 := map[string]bool{}
				for _, f := range e.Fields {
					if 字段[f.Name] {
						t.报("名字重复：记录「%s」的字段「%s」重复声明（§1.9.2）", e.Name, f.Name)
					}
					字段[f.Name] = true
					t.字段[f.Name] = true
					if 是保留名(f.Name) {
						t.报("标识符不得使用内置名「%s」：内置名不能作名字（§1.9.6 / E3006）", f.Name)
					}
				}
			}
		case *parse.EnumSection:
			if len(s.Entries) > 0 {
				t.登记篇级(s.Entries[0].Name, "枚举")
			}
			成员 := map[string]bool{}
			for i, e := range s.Entries {
				if e.Name == s.Name || i == 0 {
					continue
				}
				if 成员[e.Name] {
					t.报("枚举成员重复：「%s」（§1.5.5 枚举成员不得重名）", e.Name)
				}
				if 是保留名(e.Name) {
					t.报("标识符不得使用内置名「%s」：内置名不能作名字（§1.9.6 / E3006）", e.Name)
				}
				成员[e.Name] = true
				成员名[e.Name] = true
			}
		case *parse.UnionSection:
			if len(s.Entries) > 0 {
				t.登记篇级(s.Entries[0].Name, "联合")
			}
			成员 := map[string]bool{}
			for i, e := range s.Entries {
				if e.Name == s.Name || i == 0 {
					continue
				}
				if 成员[e.Name] {
					t.报("名字重复：联合「%s」的成员「%s」重复声明（§1.9.2）", 段显示名(s.Name, s.Entries), e.Name)
				}
				if 是保留名(e.Name) {
					t.报("标识符不得使用内置名「%s」：内置名不能作名字（§1.9.6 / E3006）", e.Name)
				}
				成员[e.Name] = true
				成员名[e.Name] = true
			}
		case *parse.InputSection:
			for _, p := range s.Params {
				t.登记篇级(p.Name, "输入")
			}
		case *parse.SetSection:
			for _, e := range s.Entries {
				t.登记篇级(e.Name, "设定")
			}
		case *parse.ExportSection:
			for _, n := range s.Names {
				if 是保留名(n) {
					t.报("标识符不得使用内置名「%s」：内置名不能作名字（§1.9.6 / E3006）", n)
				}
				t.导出项 = append(t.导出项, n)
			}
		case *parse.LockSection:
			for _, n := range s.Names {
				t.登记篇级(n, "锁")
			}
		case *parse.ThreadSection:
			t.登记篇级(s.Name, "线程")
		case *parse.ChannelSection:
			t.登记篇级(s.Name, "通道")
		case *parse.FunctionSection:
			t.登记篇级(s.Name, "函数")
			t.收集参数(s.Name, s.Params)
		case *parse.GenericSection:
			t.登记篇级(s.Name, "通用")
			for _, p := range s.TypeParams {
				if 是保留名(p) {
					t.报("标识符不得使用内置名「%s」：内置名不能作名字（§1.9.6 / E3006）", p)
				}
			}
			t.收集参数(s.Name, s.Params)
		}
	}
}

func (t *名表) 收集参数(段名 string, 参数 []parse.FuncParam) {
	见 := map[string]bool{}
	for _, p := range 参数 {
		if 见[p.Name] {
			t.报("名字重复：%s 的参数「%s」重复声明（§1.9.2）", 段名, p.Name)
		}
		见[p.Name] = true
		if 是保留名(p.Name) {
			t.报("标识符不得使用内置名「%s」：内置名不能作名字（§1.9.6 / E3006）", p.Name)
		}
		if t.篇级[p.Name] {
			t.报("禁止遮蔽：参数「%s」与篇级名同名（§1.9.2 遮蔽）", p.Name)
		}
	}
}

// 段显示名 在段的 Name 为空时用首条目名（联合/枚举段的类型名可能落在条目里）。
func 段显示名(名 string, 条目 []parse.UnionEntry) string {
	if len(条目) > 0 {
		return 条目[0].Name
	}
	if 名 != "" {
		return 名
	}
	return "联合段"
}

func (t *名表) 登记篇级(名, 类 string) {
	if 名 == "" {
		return
	}
	if 是保留名(名) {
		t.报("内置名不可重定义：「%s」是内置名/词表词，不能作%s名（E3001 / §1.9.6）", 名, 类)
		return
	}
	if t.篇级[名] {
		t.报("名字重复：篇级名「%s」重复声明（§1.9.2）", 名)
		return
	}
	t.篇级[名] = true
}

// 检查 第二遍：段体内的引用与局部名。
func (t *名表) 检查(art *parse.Article) {
	for _, sec := range art.Sections {
		t.检查段(sec)
	}
}

func (t *名表) 检查段(sec parse.Section) {
	switch s := sec.(type) {
	case *parse.FunctionSection:
		t.检查体(s.Name, s.Params, s.Body)
	case *parse.GenericSection:
		t.检查体(s.Name, s.Params, s.Body)
	case *parse.RuleSection:
		t.检查体(s.Name, nil, s.Body)
	case *parse.ExampleSection:
		t.检查体(s.Name, nil, s.Body)
	case *parse.LoopSection:
		if s.Condition != nil {
			t.检查项(s.Condition, map[string]bool{})
		}
		t.检查体(s.Name, nil, s.Body)
	case *parse.MatchSection:
		if s.Subject != nil {
			t.检查项(s.Subject, map[string]bool{})
		}
		局部 := map[string]bool{}
		for _, c := range s.Cases {
			for _, st := range c.Body {
				t.检查语句(st, 局部, nil, s.Name)
			}
		}
		if s.Fallback != nil {
			for _, st := range s.Fallback.Body {
				t.检查语句(st, 局部, nil, s.Name)
			}
		}
	case *parse.TrySection:
		t.检查体(s.Name, nil, s.Body)
		if s.Catch != nil {
			// §1.12.2：`错误` 是出错段里自动绑定的文本名，不需声明
			t.检查体含(s.Catch.Name, nil, s.Catch.Body, "错误")
		}
		if s.Finally != nil {
			t.检查体(s.Finally.Name, nil, s.Finally.Body)
		}
	case *parse.ParallelSection:
		t.检查体(s.Name, nil, s.Body)
	case *parse.SystemSection:
		t.检查体(s.Name, nil, s.Body)
	case *parse.ThreadSection:
		t.检查体(s.Name, nil, s.Body)
	}
}

// 检查体含 同 检查体，另外预置若干「段内自动绑定名」（`出错：` 的 `错误`）。
func (t *名表) 检查体含(段名 string, 参数 []parse.FuncParam, 体 []parse.Statement, 自动 ...string) {
	局部 := map[string]bool{}
	for _, 名 := range 自动 {
		局部[名] = true
	}
	for _, p := range 参数 {
		局部[p.Name] = true
	}
	for _, st := range 体 {
		t.检查语句(st, 局部, 参数, 段名)
	}
}

func (t *名表) 检查体(段名 string, 参数 []parse.FuncParam, 体 []parse.Statement) {
	局部 := map[string]bool{}
	for _, p := range 参数 {
		局部[p.Name] = true
	}
	for _, st := range 体 {
		t.检查语句(st, 局部, 参数, 段名)
	}
}

func (t *名表) 检查语句(st parse.Statement, 局部 map[string]bool, 参数 []parse.FuncParam, 段名 string) {
	if h, ok := st.(interface{ At() (int, int) }); ok {
		if 行, 列 := h.At(); 行 > 0 {
			t.行, t.列 = 行, 列
		}
	}
	switch s := st.(type) {
	case *parse.AssignStmt:
		// 字段写（`册子的位置记为…`）与索引写（`甲的第1项记为…`）是改既有对象，
		// 不引入新名字，因此不参与遮蔽判断，也不登记到局部表。
		改既有 := s.Field != "" || s.Index != nil
		if !改既有 {
			// 这里**不能**拿 s.Target 跟参数表比「遮蔽」。§1.5.5 的 `X记为Y` 是
			// 「赋值，首次出现即声明」合一，所以 `数记为数加上1` 是给形参赋值，
			// 不是声明一个同名内层名。以前比了，于是手册 §1.13.1 的第一个泛型例子
			// （`交换` 里的 `左记为右`）直接报 E3003 跑不通（R-SER-343）。
			// 真正的遮蔽是「参数名撞篇级名」，在收集阶段验（反例 32）。
			if 是保留名(s.Target) {
				t.报("标识符不得使用内置名「%s」：内置名不能作名字（§1.9.6 / E3006）", s.Target)
			}
		}
		if s.Index != nil {
			t.检查项(s.Index, 局部)
		}
		t.检查项(s.Value, 局部)
		if !改既有 {
			局部[s.Target] = true
		}
	case *parse.IfStmt:
		t.检查项(s.Condition, 局部)
		for _, b := range s.ThenBody {
			t.检查语句(b, 局部, 参数, 段名)
		}
		for _, b := range s.ElseBody {
			t.检查语句(b, 局部, 参数, 段名)
		}
	case *parse.LoopStmt:
		for _, b := range s.Body {
			t.检查语句(b, 局部, 参数, 段名)
		}
	case *parse.ReturnStmt:
		if s.Value != nil {
			t.检查项(s.Value, 局部)
		}
	case *parse.ThrowStmt:
		t.检查项(s.Value, 局部)
	case *parse.PrintStmt:
		for _, v := range s.Values {
			t.检查项(v, 局部)
		}
	case *parse.CallStmt:
		t.检查调用(s.Name, s.Args, 局部)
	case *parse.ChannelStmt:
		if s.Value != nil {
			t.检查项(s.Value, 局部)
		}
	case *parse.AtomicStmt:
		t.检查项(s.Val, 局部)
	case *parse.SectionStmt:
		// 嵌套容器段与所在函数共享局部名字（§1.9.1），不能开新作用域
		switch v := s.Section.(type) {
		case *parse.LoopSection:
			if v.Condition != nil {
				t.检查项(v.Condition, 局部)
			}
			for _, b := range v.Body {
				t.检查语句(b, 局部, 参数, 段名)
			}
		case *parse.MatchSection:
			if v.Subject != nil {
				t.检查项(v.Subject, 局部)
			}
			for _, c := range v.Cases {
				for _, b := range c.Body {
					t.检查语句(b, 局部, 参数, 段名)
				}
			}
			if v.Fallback != nil {
				for _, b := range v.Fallback.Body {
					t.检查语句(b, 局部, 参数, 段名)
				}
			}
		case *parse.TrySection:
			for _, b := range v.Body {
				t.检查语句(b, 局部, 参数, 段名)
			}
			if v.Catch != nil {
				内 := map[string]bool{"错误": true}
				for k := range 局部 {
					内[k] = true
				}
				for _, b := range v.Catch.Body {
					t.检查语句(b, 内, 参数, 段名)
				}
			}
			if v.Finally != nil {
				for _, b := range v.Finally.Body {
					t.检查语句(b, 局部, 参数, 段名)
				}
			}
		case *parse.ParallelSection:
			for _, b := range v.Body {
				t.检查语句(b, 局部, 参数, 段名)
			}
		case *parse.SystemSection:
			for _, b := range v.Body {
				t.检查语句(b, 局部, 参数, 段名)
			}
		default:
			t.检查段(s.Section)
		}
	}
}

// 基名 去掉类型实参后缀：「列表〈整数〉」→「列表」。
func 基名(名 string) string {
	if i := strings.Index(名, "〈"); i >= 0 {
		return 名[:i]
	}
	return 名
}

func (t *名表) 检查调用(名 string, 实参 []parse.Expr, 局部 map[string]bool) {
	名 = 基名(名)
	if !t.已定义(名, 局部) && !是保留名(名) && !词表词[名] && !成员名[名] {
		if t.有导入 {
			t.报("跨篇引用必须写「《篇名》的」前缀：「%s」不在本篇（§1.9.3）", 名)
			return
		}
		t.报("名字未定义：「%s」没有在篇级、参数或本段「记为」中出现过（§1.9）", 名)
	}
	for _, a := range 实参 {
		t.检查项(a, 局部)
	}
}

func (t *名表) 已定义(名 string, 局部 map[string]bool) bool {
	return 局部[名] || t.篇级[名]
}

func (t *名表) 检查项(e parse.Expr, 局部 map[string]bool) {
	switch x := e.(type) {
	case nil:
		return
	case *parse.IdentRef:
		if !t.已定义(x.Name, 局部) && !是保留名(x.Name) && !词表词[x.Name] && !成员名[x.Name] {
			t.报("名字未定义：「%s」没有在篇级、参数或本段「记为」中出现过（§1.9）", x.Name)
		}
	case *parse.CallExpr:
		t.检查调用(x.Name, x.Args, 局部)
	case *parse.EnumMemberExpr:
		return
	case *parse.BinaryExpr:
		t.检查项(x.Left, 局部)
		t.检查项(x.Right, 局部)
	case *parse.UnaryExpr:
		t.检查项(x.Operand, 局部)
	case *parse.ParenExpr:
		t.检查项(x.Inner, 局部)
	case *parse.CastExpr:
		t.检查项(x.Value, 局部)
	case *parse.IndexExpr:
		t.检查项(x.Target, 局部)
		t.检查项(x.Index, 局部)
	case *parse.FieldExpr:
		t.检查项(x.Target, 局部)
		if !t.字段[x.Field] && !成员名[x.Field] && !内置成员名[x.Field] {
			t.报("字段不存在：「%s」不是任何记录的字段（§1.8.2 记录）", x.Field)
		}
	case *parse.CollectionExpr:
		t.检查项(x.Target, 局部)
		for _, a := range x.Args {
			t.检查项(a, 局部)
		}
	case *parse.AllocExpr:
		if x.Size != nil {
			t.检查项(x.Size, 局部)
		}
	case *parse.ArrayLit:
		t.检查项(x.Len, 局部)
	}
}
