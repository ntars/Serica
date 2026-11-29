package check

import (
	"fmt"
	"strings"

	"serica/seed/parse"
)

// 类型层（手册 §1.8）：局部推导 + 签名标注校验。
//
// 类型用字符串表示：标量写名字，复合写「构造〈实参〉」，
// 与 AST 的 TypeName 表示一致，避免过早引入结构化类型。

const (
	类整数 = "整数"
	类小数 = "小数"
	类真假 = "真假"
	类字符 = "字符"
	类文本 = "文本"
	类空  = "空"
	类未知 = "未知"
)

// 环境 是类型检查的上下文。
type 环境 struct {
	变量   map[string]string            // 名 → 类型（常数/设定/输入/参数/局部）
	函数   map[string]string            // 函数名 → 结果类型
	记录   map[string]map[string]string // 记录名 → 字段名→字段类型
	枚举   map[string][]string          // 枚举名 → 成员
	联合   map[string]map[string]string // 联合名 → 成员名→载荷类型
	泛型   map[string]bool              // 泛型类型参数名
	泛型约束 map[string]map[string]bool
	别名   map[string]string
	弱引用名 map[string]bool
	已赋值  map[string]bool
	常量   []string // 类型参数 → 约束集合
	导入   bool
	错误   []Error
	期望   string // 当前表达式的期望类型（上下文推导用）
}

func 新环境() *环境 {
	return &环境{
		变量: map[string]string{}, 函数: map[string]string{},
		记录: map[string]map[string]string{}, 枚举: map[string][]string{},
		联合: map[string]map[string]string{}, 泛型: map[string]bool{},
		泛型约束: map[string]map[string]bool{}, 别名: map[string]string{}, 弱引用名: map[string]bool{}, 已赋值: map[string]bool{},
	}
}

func (e *环境) 报(格式 string, 参数 ...any) {
	e.错误 = append(e.错误, Error{Message: fmt.Sprintf(格式, 参数...)})
}

// Types 做类型推断与校验。名字层已通过才调用。
func Types(art *parse.Article) []Error {
	e := 新环境()
	e.收集(art)
	e.检查(art)
	return e.错误
}

// 归一 把类型别名展开到基础类型（年龄 → 整数），并去掉外层〈〉。
func (e *环境) 归一(t string) string {
	t = 规整(t)
	for i := 0; i < 8; i++ {
		if 基, ok := e.别名[t]; ok && 基 != "" && 基 != t {
			t = 规整(基)
			continue
		}
		break
	}
	return t
}

func (e *环境) 收集(art *parse.Article) {
	for _, sec := range art.Sections {
		if ts, ok := sec.(*parse.TypeSection); ok {
			for _, t := range ts.Entries {
				if t.BaseType != "" {
					e.别名[t.Name] = 规整(t.BaseType)
				}
			}
		}
	}
	for _, sec := range art.Sections {
		switch s := sec.(type) {
		case *parse.InputSection:
			for _, p := range s.Params {
				e.变量[p.Name] = e.归一(p.TypeRef)
			}
		case *parse.ConstSection:
			for _, c := range s.Entries {
				e.变量[c.Name] = e.推断(c.Value)
				e.常量 = append(e.常量, c.Name)
			}
		case *parse.SetSection:
			for _, c := range s.Entries {
				e.变量[c.Name] = e.归一(c.TypeRef)
			}
		case *parse.RecordSection:
			for _, r := range s.Entries {
				字段 := map[string]string{}
				for _, f := range r.Fields {
					字段[f.Name] = e.归一(f.TypeRef)
				}
				e.记录[r.Name] = 字段
				for _, f := range r.Fields {
					if e.归一(f.TypeRef) == r.Name {
						e.报("类型递归无终止：「%s」按值包含自身（字段「%s」），须改为「指针〈%s〉」或「列表〈%s〉」（§1.8.2）", r.Name, f.Name, r.Name, r.Name)
					}
				}
			}
		case *parse.EnumSection:
			// 条目形如 [类型名, 成员…]
			if len(s.Entries) == 0 {
				continue
			}
			名 := s.Entries[0].Name
			var 成员 []string
			for i, m := range s.Entries {
				if i == 0 {
					continue
				}
				成员 = append(成员, m.Name)
			}
			e.枚举[名] = 成员
		case *parse.UnionSection:
			if len(s.Entries) == 0 {
				continue
			}
			名 := s.Entries[0].Name
			成员 := map[string]string{}
			for i, m := range s.Entries {
				if i == 0 {
					continue
				}
				成员[m.Name] = m.TypeRef
			}
			e.联合[名] = 成员
		case *parse.FunctionSection:
			e.函数[s.Name] = s.ResultType
			for _, p := range s.Params {
				e.变量[p.Name] = e.归一(p.TypeRef)
			}
		case *parse.GenericSection:
			e.函数[s.Name] = s.ResultType
			for _, tp := range s.TypeParams {
				e.泛型[tp] = true
				e.泛型约束[tp] = map[string]bool{}
				for _, c := range s.TypeConstraints[tp] {
					e.泛型约束[tp][c] = true
				}
			}
			for _, p := range s.Params {
				e.变量[p.Name] = e.归一(p.TypeRef)
			}
		}
	}
}

func (e *环境) 检查(art *parse.Article) {
	for _, sec := range art.Sections {
		switch s := sec.(type) {
		case *parse.FunctionSection:
			e.检查体(s.Body)
		case *parse.GenericSection:
			e.检查泛型(s)
		case *parse.RuleSection:
			e.检查体(s.Body)
		case *parse.ExampleSection:
			e.检查体(s.Body)
		case *parse.LoopSection:
			e.检查体(s.Body)
		case *parse.TrySection:
			e.检查体(s.Body)
			if s.Catch != nil {
				e.检查体(s.Catch.Body)
			}
			if s.Finally != nil {
				e.检查体(s.Finally.Body)
			}
		case *parse.ParallelSection:
			e.检查体(s.Body)
		case *parse.SystemSection:
			e.检查体(s.Body)
		case *parse.ThreadSection:
			e.检查体(s.Body)
		}
	}
}

// 检查泛型 的约束求解（手册 §1.8.4：可比较/可复制/可排序/可哈希）。
func (e *环境) 检查泛型(s *parse.GenericSection) {
	// 先看体内用了哪些需要约束的运算
	需要 := map[string]map[string]bool{}
	for _, tp := range s.TypeParams {
		需要[tp] = map[string]bool{}
	}
	for _, p := range s.Params {
		e.变量[p.Name] = e.归一(p.TypeRef)
	}
	for _, st := range s.Body {
		e.扫约束(st, 需要)
	}
	for tp, 集 := range 需要 {
		声明 := e.泛型约束[tp]
		for 约束 := range 集 {
			if !声明[约束] {
				e.报("泛型约束不足：「%s」在体内需要「%s」约束，但类型参数没有声明（§1.8.4）", tp, 约束)
			}
		}
	}
	e.检查体(s.Body)
}

// 扫约束 找出体内对类型参数施加的运算要求。
func (e *环境) 扫约束(st parse.Statement, 需要 map[string]map[string]bool) {
	标记 := func(x parse.Expr) {
		e.扫项(x, 需要)
	}
	switch s := st.(type) {
	case *parse.AssignStmt:
		标记(s.Value)
	case *parse.IfStmt:
		标记(s.Condition)
		for _, b := range s.ThenBody {
			e.扫约束(b, 需要)
		}
		for _, b := range s.ElseBody {
			e.扫约束(b, 需要)
		}
	case *parse.ReturnStmt:
		if s.Value != nil {
			标记(s.Value)
		}
	case *parse.ThrowStmt:
		标记(s.Value)
	case *parse.CallStmt:
		for _, a := range s.Args {
			标记(a)
		}
	}
}

func (e *环境) 扫项(x parse.Expr, 需要 map[string]map[string]bool) {
	b, ok := x.(*parse.BinaryExpr)
	if !ok {
		return
	}
	约束 := ""
	switch b.Op {
	case "大于", "小于", "不大于", "不小于", "等于", "不等于":
		约束 = "可比较"
	case "而且", "并且", "或者":
		约束 = "可比较"
	}
	if 约束 == "" {
		return
	}
	for _, side := range []parse.Expr{b.Left, b.Right} {
		id, ok := side.(*parse.IdentRef)
		if !ok {
			continue
		}
		if _, 是 := 需要[id.Name]; 是 {
			需要[id.Name][约束] = true
			continue
		}
		// 体内常用的是值参数（甲），其类型才是类型参数（甲型）
		if t, ok := e.变量[id.Name]; ok {
			if _, 是 := 需要[t]; 是 {
				需要[t][约束] = true
			}
		}
	}
}

func (e *环境) 检查体(体 []parse.Statement) {
	for _, st := range 体 {
		e.检查语句(st)
	}
}

func (e *环境) 检查语句(st parse.Statement) {
	switch s := st.(type) {
	case *parse.AssignStmt:
		if s.Index != nil {
			e.推断(s.Index)
		}
		值 := e.归一(e.推断(s.Value))
		目标, 已知 := e.变量[s.Target]
		if 已知 && s.Index != nil {
			目标 = 元素类型(目标)
		}
		if !已知 || 目标 == "" {
			// 无标注的局部：按右值类型绑定
			e.变量[s.Target] = 值
			return
		}
		if !兼容(目标, 值) {
			e.报("类型不符：「%s」声明为「%s」，右值是「%s」（§1.8）", s.Target, 目标, 显示(值))
		}
		if 窄化(目标, 值) {
			e.报("隐式窄化：「%s」是「%s」，赋给「%s」会丢精度，须写「转换〈%s〉【…】」（§1.8.3）",
				s.Target, 显示(值), 目标, 目标)
		}
	case *parse.IfStmt:
		条件 := e.推断(s.Condition)
		if 条件 != 类真假 && 条件 != 类未知 {
			e.报("条件必须是「真假」，实得「%s」（§1.6 句式 3）", 显示(条件))
		}
		e.检查体(s.ThenBody)
		e.检查体(s.ElseBody)
	case *parse.LoopStmt:
		e.检查体(s.Body)
	case *parse.ReturnStmt:
		if s.Value != nil {
			e.推断(s.Value)
		}
	case *parse.ThrowStmt:
		e.推断(s.Value)
	case *parse.PrintStmt:
		for _, v := range s.Values {
			e.推断(v)
		}
	case *parse.CallStmt:
		for i, a := range s.Args {
			if 名, ok := a.(*parse.IdentRef); ok {
				_ = 名
				_ = i
			}
			e.推断(a)
		}
	case *parse.ChannelStmt:
		if s.Value != nil {
			e.推断(s.Value)
		}
	case *parse.AtomicStmt:
		e.推断(s.Val)
	}
}

// 推断 返回表达式的类型；无法判定时返回 类未知。
func (e *环境) 推断(x parse.Expr) string {
	switch v := x.(type) {
	case nil:
		return 类未知
	case *parse.NumberLit:
		if v.IsFloat {
			return 类小数
		}
		return 类整数
	case *parse.TextLit:
		return 类文本
	case *parse.CharLit:
		return 类字符
	case *parse.BoolLit:
		return 类真假
	case *parse.NullLit:
		return 类空
	case *parse.IdentRef:
		if t, ok := e.变量[v.Name]; ok {
			return t
		}
		if e.泛型[v.Name] {
			return v.Name
		}
		return 类未知
	case *parse.ParenExpr:
		return e.推断(v.Inner)
	case *parse.CastExpr:
		e.推断(v.Value)
		return 规整(v.TypeName)
	case *parse.UnaryExpr:
		内 := e.推断(v.Operand)
		if v.Op == "不是" {
			return 类真假
		}
		return 内
	case *parse.BinaryExpr:
		左 := e.推断(v.Left)
		右 := e.推断(v.Right)
		switch v.Op {
		case "并且", "或者":
			return 类真假
		case "等于", "不等于", "大于", "小于", "不大于", "不小于":
			return 类真假
		case "连接":
			return 类文本
		case "左移", "右移", "按位与", "按位或", "按位异或", "取余":
			return 类整数
		case "除以":
			if 左 == 类小数 || 右 == 类小数 {
				return 类小数
			}
			return 类整数
		case "加上", "减去", "乘以":
			if 左 == 类小数 || 右 == 类小数 {
				return 类小数
			}
			return 类整数
		}
		return 类未知
	case *parse.IndexExpr:
		容器 := e.推断(v.Target)
		return 元素类型(容器)
	case *parse.FieldExpr:
		目标 := e.推断(v.Target)
		if 基名(目标) == "可选" || 基名(目标) == "成败" {
			e.报("读取未激活成员：「%s」的成员必须先经匹配段激活（§1.8.4）", 显示(目标))
			return 类未知
		}
		if 字段, ok := e.记录[目标]; ok {
			if t, ok := 字段[v.Field]; ok {
				return t
			}
		}
		return 类未知
	case *parse.EnumMemberExpr:
		return v.EnumName
	case *parse.CollectionExpr:
		switch v.Op {
		case "字数", "项数":
			return 类整数
		case "连接":
			return 类文本
		case "截取":
			return 类文本
		}
		return 类未知
	case *parse.ArrayLit:
		e.推断(v.Len)
		元 := 规整(v.TypeName)
		if strings.HasPrefix(元, "数组〈") {
			return 元
		}
		return "数组〈" + 元 + "〉"
	case *parse.AllocExpr:
		return "指针〈" + v.TypeName + "〉"
	case *parse.CallExpr:
		return e.推断调用(v)
	}
	return 类未知
}

func (e *环境) 推断调用(v *parse.CallExpr) string {
	名 := 基名(v.Name)
	// 带标签类型构造：记录名 / 联合名 / 枚举名 / 可选 / 成败
	if 字段, ok := e.记录[名]; ok {
		见 := map[string]bool{}
		for _, a := range v.Args {
			标签, 值, 有标签 := 拆标签(a)
			if !有标签 {
				continue
			}
			if 见[标签] {
				e.报("构造重复字段：「%s」写了两遍（§1.8.2 记录）", 标签)
			}
			见[标签] = true
			声明, 存在 := 字段[标签]
			if !存在 {
				e.报("成员名不属于该类型：「%s」不是记录「%s」的字段（§1.8.2）", 标签, 名)
				continue
			}
			if 值 != nil {
				e.期望 = 声明
				实 := e.推断(值)
				e.期望 = ""
				if !兼容(e.归一(声明), e.归一(实)) {
					e.报("成员载荷类型不符：「%s」声明为「%s」，实得「%s」（§1.8.2）", 标签, 声明, 显示(实))
				}
			}
		}
		return 名
	}
	if 成员, ok := e.联合[名]; ok {
		if len(v.Args) != 1 {
			e.报("带标签类型必须恰好一个成员：「%s」给了 %d 个（§1.8.2）", 名, len(v.Args))
			return 名
		}
		标签, 值, 有标签 := 拆标签(v.Args[0])
		if !有标签 {
			e.推断(v.Args[0])
			return 名
		}
		声明, 存在 := 成员[标签]
		if !存在 {
			e.报("成员名不属于该类型：「%s」不是联合「%s」的成员（§1.8.2）", 标签, 名)
			return 名
		}
		if 值 != nil {
			e.期望 = 声明
			实 := e.推断(值)
			e.期望 = ""
			if !兼容(e.归一(声明), e.归一(实)) {
				e.报("成员载荷类型不符：「%s」声明为「%s」，实得「%s」（§1.8.2）", 标签, 声明, 显示(实))
			}
		}
		return 名
	}
	if 名 == "可选" || 名 == "成败" {
		if len(v.Args) != 1 {
			e.报("带标签类型必须恰好一个成员：「%s」给了 %d 个（§1.8.2）", 名, len(v.Args))
		}
		return v.Name
	}
	if 名 == "列表" && len(v.Args) == 0 {
		// 上下文给了期望类型（记录字段、参数）时，空列表的元素类型由期望决定
		if strings.HasPrefix(e.期望, "列表") {
			回 := e.期望
			e.期望 = ""
			return 回
		}
		e.报("类型无法推断：空列表须写「列表〈元素类型〉【】」（§1.7.3）")
		return 类未知
	}
	if t, ok := e.函数[名]; ok {
		for _, a := range v.Args {
			e.推断(a)
		}
		return t
	}
	for _, a := range v.Args {
		e.推断(a)
	}
	return 类未知
}

// 拆标签 把「字段：值」拆成 (字段, 值, 有标签)。
func 拆标签(x parse.Expr) (string, parse.Expr, bool) {
	switch v := x.(type) {
	case *parse.LabeledArg:
		return v.Label, v.Value, true
	}
	return "", x, false
}

// 兼容 判断「值」能否直接放进「目标」（不做隐式窄化）。
func 兼容(目标, 值 string) bool {
	if 目标 == "" || 目标 == 类未知 || 值 == "" || 值 == 类未知 || 值 == 类空 {
		return true
	}
	if 目标 == 值 {
		return true
	}
	// 容器类型实参可省略：可选 与 可选〈整数〉、成败 与 成败〈整数、文本〉
	if 基名(目标) == 基名(值) && (strings.Contains(目标, "〈") || strings.Contains(值, "〈")) {
		return true
	}
	// 整数可提升为小数
	if 目标 == 类小数 && 值 == 类整数 {
		return true
	}
	// 泛型参数接受任意实参，约束由 §1.8.4 单独检查
	if 目标 == "整数" && 值 == "正整数" {
		return true
	}
	// 字面量 0/正数放进正整数：常量正性由常量求值另行核对（TODO）
	if 目标 == "正整数" && 值 == 类整数 {
		return true
	}
	return false
}

// 窄化 判断是否会把「值」隐式塞进更窄的「目标」。
func 窄化(目标, 值 string) bool {
	return 目标 == 类整数 && 值 == 类小数
}

// 元素类型 取列表/数组/指针的元素类型。
// 规整 去掉声明类型外围的〈〉，使声明里的「〈整数〉」与推断出的「整数」可比。
func 规整(t string) string {
	t = strings.TrimSpace(t)
	if strings.HasPrefix(t, "〈") && strings.HasSuffix(t, "〉") {
		return t[len("〈") : len(t)-len("〉")]
	}
	return t
}

func 元素类型(容器 string) string {
	if i := strings.Index(容器, "〈"); i >= 0 && strings.HasSuffix(容器, "〉") {
		return 容器[i+len("〈") : len(容器)-len("〉")]
	}
	return 类未知
}

// 显示 把「未知」写成人能读的形式。
func 显示(t string) string {
	if t == "" {
		return 类未知
	}
	return t
}
