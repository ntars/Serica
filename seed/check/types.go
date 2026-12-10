package check

import (
	"fmt"
	"strconv"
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
	函数参  map[string][]string          // 函数名 → 形参类型（无返回值调用也要对账）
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
	行    int    // 当前语句起始行（诊断三行用，§9.3）
	列    int    // 当前语句起始列
	期望   string // 当前表达式的期望类型（上下文推导用）
	// 当前正在检查的函数：返回语句要拿它的结果类型对账（R-SER-93）
	当前函数 string
	当前结果 string
	篇级变量 map[string]string // 收集阶段结束时的 输入/设定/常量，进入函数时按它重建作用域
	篇级已赋 map[string]bool
}

func 新环境() *环境 {
	return &环境{
		变量: map[string]string{}, 函数: map[string]string{}, 函数参: map[string][]string{},
		记录: map[string]map[string]string{}, 枚举: map[string][]string{},
		联合: map[string]map[string]string{}, 泛型: map[string]bool{},
		泛型约束: map[string]map[string]bool{}, 别名: map[string]string{}, 弱引用名: map[string]bool{}, 已赋值: map[string]bool{},
	}
}

func (e *环境) 报(格式 string, 参数 ...any) {
	e.错误 = append(e.错误, Error{Line: e.行, Column: e.列, Message: fmt.Sprintf(格式, 参数...)})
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
		if h, ok := sec.(interface{ At() (int, int) }); ok {
			if 行, 列 := h.At(); 行 > 0 {
				e.行, e.列 = 行, 列
			}
		}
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
				e.查声明里的列表(c.TypeRef)
			}
		case *parse.RecordSection:
			for _, r := range s.Entries {
				字段 := map[string]string{}
				for _, f := range r.Fields {
					字段[f.Name] = e.归一(f.TypeRef)
					e.查声明里的列表(f.TypeRef)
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
			形参类型 := make([]string, 0, len(s.Params))
			for _, p := range s.Params {
				// 形参只在检查该函数时进入作用域（逐个函数隔离，§1.9.2 遮蔽只针对外层）
				形参类型 = append(形参类型, e.归一(p.TypeRef))
			}
			e.函数参[s.Name] = 形参类型
		case *parse.GenericSection:
			e.函数[s.Name] = s.ResultType
			泛形参 := make([]string, 0, len(s.Params))
			for _, p := range s.Params {
				泛形参 = append(泛形参, e.归一(p.TypeRef))
			}
			e.函数参[s.Name] = 泛形参
			for _, tp := range s.TypeParams {
				e.泛型[tp] = true
				e.泛型约束[tp] = map[string]bool{}
				for _, c := range s.TypeConstraints[tp] {
					e.泛型约束[tp][c] = true
				}
			}
		}
	}
	e.篇级变量 = 复制表(e.变量)
	e.篇级已赋 = 复制布(e.已赋值)
}

// 复制表 复制名字→类型表（进入/离开函数作用域时用）。
func 复制表(m map[string]string) map[string]string {
	r := make(map[string]string, len(m))
	for k, v := range m {
		r[k] = v
	}
	return r
}

// 复制布 复制布尔表（已赋值标记）。
func 复制布(m map[string]bool) map[string]bool {
	r := make(map[string]bool, len(m))
	for k, v := range m {
		r[k] = v
	}
	return r
}

func (e *环境) 检查(art *parse.Article) {
	for _, sec := range art.Sections {
		if h, ok := sec.(interface{ At() (int, int) }); ok {
			if 行, 列 := h.At(); 行 > 0 {
				e.行, e.列 = 行, 列
			}
		}
		switch s := sec.(type) {
		case *parse.FunctionSection:
			旧变量, 旧已赋 := e.变量, e.已赋值
			e.变量 = 复制表(e.篇级变量)
			e.已赋值 = 复制布(e.篇级已赋)
			for _, p := range s.Params {
				e.变量[p.Name] = e.归一(p.TypeRef)
			}
			e.当前函数, e.当前结果 = s.Name, s.ResultType
			e.检查体(s.Body)
			e.当前函数, e.当前结果 = "", ""
			e.变量, e.已赋值 = 旧变量, 旧已赋
		case *parse.GenericSection:
			e.当前函数, e.当前结果 = s.Name, s.ResultType
			e.检查泛型(s)
			e.当前函数, e.当前结果 = "", ""
		case *parse.RuleSection:
			// 规则段没有声明结果类型，返回语句不参与结果对账
			e.当前函数, e.当前结果 = "规则", ""
			e.检查体(s.Body)
			e.当前函数, e.当前结果 = "", ""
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

// 可匹配 判断一个类型能否作为 `匹配：` 的项（§1.6.3）。
// 标量、枚举、带标签类型可以；容器、指针、记录不行。
func (e *环境) 可匹配(t string) bool {
	t = e.归一(t)
	switch t {
	case "", 类未知, 类空:
		return true
	case 类整数, 类小数, 类字符, 类文本, 类真假, "正整数":
		return true
	}
	if e.泛型[t] {
		return true
	}
	if _, ok := e.枚举[t]; ok {
		return true
	}
	for _, 前缀 := range []string{"可选〈", "成败〈"} {
		if strings.HasPrefix(t, 前缀) {
			return true
		}
	}
	if e.联合[t] != nil {
		return true
	}
	return false
}

// 情形字面类型 给出情形值的字面类型；不是字面量（枚举成员、带标签成员名）返回空串。
func 情形字面类型(x parse.Expr) string {
	switch v := x.(type) {
	case *parse.NumberLit:
		if v.IsFloat {
			return 类小数
		}
		return 类整数
	case *parse.TextLit:
		return 类文本
	case *parse.BoolLit:
		return 类真假
	case *parse.CharLit:
		return 类字符
	}
	return ""
}

// 可排序 判断一个类型是否支持全序比较（§1.13.2 约束词「可排序」）。
// 标量（整数/正整数/小数/字符/文本/真假）有定义；容器、记录、联合、指针没有。
func (e *环境) 可排序(t string) bool {
	t = e.归一(t)
	switch t {
	case "", 类未知, 类空:
		return true // 推断不出就别拦，交给下游
	case 类整数, 类小数, 类字符, 类文本, 类真假, "正整数":
		return true
	}
	if e.泛型[t] {
		return true // 泛型体内由约束负责，实例化时再验
	}
	for _, 前缀 := range []string{"列表〈", "数组〈", "字典〈", "指针〈", "可选〈", "成败〈"} {
		if strings.HasPrefix(t, 前缀) {
			return false
		}
	}
	// 记录 / 联合 / 枚举 都是复合值，没有定义全序
	if _, ok := e.记录[t]; ok {
		return false
	}
	if _, ok := e.联合[t]; ok {
		return false
	}
	if _, ok := e.枚举[t]; ok {
		return false
	}
	return true
}

// 剥容器元素 把「列表〈T〉」「数组〈T〉〈N〉」「可选〈T〉」剥成 T。
func 剥容器元素(t string) (string, bool) {
	for _, 前缀 := range []string{"列表〈", "数组〈", "可选〈", "成败〈"} {
		if strings.HasPrefix(t, 前缀) {
			余 := t[len(前缀):]
			if i := strings.Index(余, "〉"); i > 0 {
				return 余[:i], true
			}
		}
	}
	return "", false
}

// 满足约束 判断具体类型能否满足一个约束词（§1.13.2）。
func (e *环境) 满足约束(t, 约束 string) bool {
	t = e.归一(t)
	if t == "" || t == 类未知 || t == 类空 || e.泛型[t] {
		return true // 推断不出或仍是类型参数：不在这里拦
	}
	switch 约束 {
	case "可复制":
		// 标量与容器都能赋值传参；记录是值类型浅复制（§1.20 #24）
		return true
	case "可比较":
		return e.可比较(t)
	case "可排序":
		return e.可排序(t)
	case "可哈希":
		return e.可比较(t) // 与可比较同域：复合值不能直接进匹配
	}
	return true
}

// 可比较 判断一个类型能否用「等于/不等于」（§1.13.2 约束词「可比较」）。
func (e *环境) 可比较(t string) bool {
	// 序比较是「可比较」的超集检查之外的另一维：能比等于不代表能排全序，
	// 但复合值两样都不行，所以直接复用判据。
	return e.可排序(t)
}

// 要求可排序 在序比较处拦不可排序的操作数。
func (e *环境) 要求可排序(n *parse.BinaryExpr, t string) {
	if e.可排序(t) {
		return
	}
	e.报("类型不符：运算符「%s」要求全序，而「%s」没有定义全序（§1.13.2 可排序）。"+
		"复合值请逐字段比较，或先取标量字段再比", n.Op, 显示(e.归一(t)))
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

// 字段类型 给出「记录.字段」的类型；查不到返回空串（由调用方决定是否报错）。
func (e *环境) 字段类型(记录名, 字段 string) string {
	if 字段 == "" {
		return ""
	}
	if f, ok := e.记录[基名(记录名)]; ok {
		if t, ok := f[字段]; ok {
			return t
		}
	}
	return ""
}

func (e *环境) 检查体(体 []parse.Statement) {
	for _, st := range 体 {
		e.检查语句(st)
	}
}

func (e *环境) 检查语句(st parse.Statement) {
	// 语句起始位置进诊断，三行渲染才有插入符可对（§9.3 / R-SER-05）
	if h, ok := st.(interface{ At() (int, int) }); ok {
		if 行, 列 := h.At(); 行 > 0 {
			e.行, e.列 = 行, 列
		}
	}
	if ss, ok := st.(*parse.SectionStmt); ok {
		if ms, ok := ss.Section.(*parse.MatchSection); ok {
			// §1.20 反例 57：情形名必须属于被匹配者的带标签类型。
			// 只对 可选/成败/联合 校验（整数、文本、真假、枚举的匹配保持原样）
			类型 := e.归一(e.推断(ms.Subject))
			基 := 基名(类型)
			合法 := map[string]bool{}
			检查 := false
			switch {
			case 基 == "可选":
				合法 = map[string]bool{"有值": true, "无值": true}
				检查 = true
			case 基 == "成败":
				合法 = map[string]bool{"成功": true, "失败": true}
				检查 = true
			case e.联合[基] != nil:
				for k := range e.联合[基] {
					合法[k] = true
				}
				检查 = true
			}
			if 检查 {
				for _, c := range ms.Cases {
					if id, ok := c.Pattern.(*parse.IdentRef); ok && !合法[id.Name] {
						e.报("成员名不属于该类型：「%s」不是「%s」的成员（§1.20 反例 57）", id.Name, 类型)
					}
				}
			} else {
				// §1.6.3：『匹配的项类型与 `情形` 值类型必须一致』。
				// 以前这条完全没查，`匹配：等级。`（整数）配 `情形「优秀」：`（文本）
				// 五层全绿，llvm/go/rust 三后端编译失败，C 后端静默跳过该情形
				// 直接落 `其他`，输出看起来正常但逻辑是错的（R-SER-345）。
				if !e.可匹配(类型) {
					e.报("类型不符：`匹配：` 的项是「%s」，它不是可匹配类型（§1.6.3）。"+
						"可匹配的只有标量、枚举与带标签类型（联合/可选/成败）", 显示(类型))
				} else {
					for _, c := range ms.Cases {
						if 字 := 情形字面类型(c.Pattern); 字 != "" {
							期 := e.归一(类型)
							if 期 != 类未知 && 期 != 字 && !(字 == 类整数 && 期 == "正整数") {
								e.报("类型不符：`情形` 的值是「%s」，而被匹配的项是「%s」——"+
									"项类型与情形值类型必须一致（§1.6.3）", 显示(字), 显示(期))
							}
						}
					}
				}
			}
			// §1.5.7 规则 9 / §1.20 反例 59：匹配缺「其他」要穷尽。
			// 唯一例外：联合/可选/成败且全部成员已列出（穷尽性编译期可证）。
			if ms.Fallback == nil && len(ms.Cases) > 0 {
				列全 := false
				if 检查 {
					列全 = true
					for k := range 合法 {
						出现 := false
						for _, c := range ms.Cases {
							if id, ok := c.Pattern.(*parse.IdentRef); ok && id.Name == k {
								出现 = true
							}
						}
						if !出现 {
							列全 = false
							break
						}
					}
				}
				if !列全 {
					e.报("匹配段缺少「其他」分支：必须穷尽（§1.5.7 其他）")
				}
			}
		}
	}
	switch s := st.(type) {
	case *parse.AssignStmt:
		if s.Index != nil {
			e.推断(s.Index)
		}
		值 := e.归一(e.推断(s.Value))
		// 带类型赋值「甲〈整数〉记为…」：声明类型即目标类型（句式 2）
		if s.Type != "" {
			e.变量[s.Target] = e.归一(s.Type)
			if e.归一(s.Type) == "正整数" && (是负数常量(s.Value) || 是负数字面量(s.Value)) {
				e.报("类型不符：「%s」声明为「正整数」，不接受负数（§1.8）", s.Target)
			}
			// 窄化是「类型不符」的更具体情形：命中窄化时只报 E4002，
			// 不叠一条笼统的 E4001（同一处两条诊断 = 刷屏，见 ERRORS R-SER-154）。
			if !兼容(e.归一(s.Type), 值) && !窄化(e.归一(s.Type), 值) {
				e.报("类型不符：「%s」声明为「%s」，右值是「%s」（§1.8）", s.Target, e.归一(s.Type), 显示(值))
			}
			if 窄化(e.归一(s.Type), 值) {
				e.报("隐式窄化：「%s」是「%s」，赋给「%s」会丢精度，须写「转换〈%s〉【…】」（§1.8.3）",
					s.Target, 显示(值), e.归一(s.Type), e.归一(s.Type))
			}
			return
		}
		目标, 已知 := e.变量[s.Target]
		if 已知 && s.Index != nil {
			目标 = 元素类型(目标)
		}
		if 已知 && s.Field != "" {
			// 字段写：目标是字段的类型，不是对象本身的类型（§1.8.2）
			目标 = e.字段类型(目标, s.Field)
		}
		if !已知 || 目标 == "" {
			// 无标注的局部：按右值类型绑定
			e.变量[s.Target] = 值
			return
		}
		if 目标 == "正整数" && (是负数常量(s.Value) || 是负数字面量(s.Value)) {
			e.报("类型不符：「%s」声明为「正整数」，不接受负数（§1.8）", s.Target)
		}
		// 带标签构造的载荷检查：目标类型是 `可选〈T〉`/`成败〈T〉` 而右值是
		// `可选【有值：…】` 时，推断右值此刻拿不到 T（构造名里不带类型参数），
		// 得靠目标类型解出载荷再比对（§1.8.2 检查第 3 条 / E4014，R-SER-229）。
		e.校带标签载荷(s.Value, 目标)
		if !兼容(目标, 值) && !窄化(目标, 值) {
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
			实 := e.推断(s.Value)
			e.校返回(s.Value, 实)
		} else if e.当前结果 != "" && e.当前结果 != 类空 {
			e.报("返回缺失值：「%s」声明结果类型为「%s」，这里裸写返回（§1.9）", e.当前函数, e.当前结果)
		}
	case *parse.ThrowStmt:
		e.推断(s.Value)
	case *parse.PrintStmt:
		for _, v := range s.Values {
			e.推断(v)
		}
	case *parse.CallStmt:
		for _, a := range s.Args {
			e.推断(a)
		}
		// 无返回值调用也要对账形参（§1.6 句式 14），否则 `真假` 能一路传到整数形参
		if 形参, ok := e.函数参[s.Name]; ok {
			if len(s.Args) != len(形参) {
				e.报("参数个数不符：「%s」要 %d 个，实给 %d 个（§1.6 句式 14）", s.Name, len(形参), len(s.Args))
				return
			}
			for i, a := range s.Args {
				实 := e.归一(e.推断(a))
				if 实 == 类未知 || 实 == 类空 {
					continue
				}
				// `正整数` 不接受负数（§1.8 L1106 / R-SER-308）：
				// 赋值路径已拦，但函数调用的实参走这里，务必同步拦。
				if 形参[i] == "正整数" && (是负数常量(a) || 是负数字面量(a)) {
					e.报("类型不符：第%d个实参声明为「正整数」，不接受负数（§1.8）", i+1)
				}
				// 形参是泛型类型参数（`甲型`）时不比对：真实类型由单态化按实参绑定，
				// 拿 `甲型` 去比 `整数` 永远不等。手册 §1.13.1 的 `交换【甲、乙】`
				// 就是这么被误报成「参数类型不符」的（R-SER-343）。
				if e.泛型[形参[i]] {
					continue
				}
				if !兼容(形参[i], 实) {
					e.报("参数类型不符：「%s」第 %d 个参数声明为「%s」，实得「%s」（§1.8）", s.Name, i+1, 形参[i], 显示(实))
				}
			}
		}
	case *parse.ChannelStmt:
		if s.Value != nil {
			e.推断(s.Value)
		}
	case *parse.AtomicStmt:
		e.推断(s.Val)
		e.查原子目标(s.Name, s.Op)
	}
}

// 查原子目标 校验原子操作的目标类型（§1.11.6：只用于 整数/正整数/指针）。
// 真假在 LLVM 里是 i1，`atomicrmw xchg ... i1` 不是 clang 接受的合法 IR
// （atomic memory access' size must be byte-sized），所以必须编译期拒绝。
func (e *环境) 查原子目标(名, 操作 string) {
	if 名 == "" {
		return
	}
	类, ok := e.变量[名]
	if !ok {
		return // 未声明由名字检查报 E3007，不在类型层重复
	}
	switch e.归一(类) {
	case 类整数, 类字符, 类未知:
		// 正整数在类型层归到 类整数；指针尚未建模，一律放行
		return
	}
	e.报("原子%s的目标「%s」是「%s」：原子操作只用于 整数/正整数/指针（§1.11.6）", 操作, 名, 显示(e.归一(类)))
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
		// 零参函数引用即调用，类型取其结果类型（R-SER-293）。局部变量优先，
		// 所以在 变量 表之后查——遮蔽仍然生效。
		if 参, ok := e.函数参[v.Name]; ok && len(参) == 0 {
			if t, ok := e.函数[v.Name]; ok {
				return 规整(t)
			}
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
			// 序比较（>、<、>=、<=）要求全序，也就是 §1.13.2 的「可排序」。
			// 以前这里直接返回真假，列表/数组/记录拿来比也能过，
			// 然后三个后端在代码生成阶段炸、C 后端还静默给出 `假`（R-SER-344）。
			if v.Op != "等于" && v.Op != "不等于" {
				// 两个操作数都不可排序时只报一次：diagq 约定单文件单码不重复。
				if !e.可排序(左) {
					e.要求可排序(v, 左)
				} else if !e.可排序(右) {
					e.要求可排序(v, 右)
				}
			}
			return 类真假
		case "连接":
			return 类文本
		case "左移", "右移", "按位与", "按位或", "按位异或", "取余":
			return 类整数
		case "除以":
			e.拒真假(v, "除以", 左, 右)
			e.拒混算(v, "除以", 左, 右)
			if 左 == 类小数 || 右 == 类小数 {
				return 类小数
			}
			return 类整数
		case "加上", "减去", "乘以":
			e.拒真假(v, "加上/减去/乘以", 左, 右)
			e.拒混算(v, "加上/减去/乘以", 左, 右)
			if 左 == 类小数 || 右 == 类小数 {
				return 类小数
			}
			return 类整数
		}
		return 类未知
	case *parse.IndexExpr:
		容器 := e.推断(v.Target)
		// 文本没有按字符取下标的能力（§1.3.8 的 `第…项` 只用于列表/数组/定长数组）。
		// 早先不拦，Go 后端会把文本当列表发 rt_get，编译期就成了
		// `cannot use 文 (variable of type string) as *LList value`（R-SER-175）
		if 基名(容器) == "文本" {
			e.报("文本不能取下标：`第…项` 只用于列表与数组；取长度用「文本的项数」（§1.3.8）")
			return 类未知
		}
		元 := 元素类型(容器)
		// 定长数组的字面量下标越界在编译期就该报（§1.8.2.1 / E5009）
		if 内, 长, ok := 数组类型(容器); ok && 长 > 0 {
			if k, 是常量 := 编译期常量(v.Index); 是常量 && (k < 1 || k > 长) {
				e.报("数组下标越界：`数组〈%s〉〈%d〉` 的下标是 %d，合法范围 1..%d（§1.8.2.1 / E5009）", 内, 长, k, 长)
			}
		}
		return 元
	case *parse.FieldExpr:
		目标 := e.推断(v.Target)
		// 带标签类型读未激活成员是运行时错误（§1.8.2.2 规则 5），编译期一律放行；
		// 由 rt_opt_checked_val 在运行时按 tag 判断并抛「联合成员不匹配」。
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
		内 := strings.TrimSuffix(strings.TrimPrefix(元, "数组〈"), "〉")
		if 内 == "" {
			内 = "整数"
		}
		// 字面量：长度 = 元素个数；定量声明：长度必须是编译期常量（§1.8.2.1）
		长 := len(v.Items)
		if 长 == 0 {
			if v.Len == nil {
				e.报("定长数组必须有长度：`数组〈%s〉【】` 不合法，改用 `数组〈%s〉〈N〉` 或 `列表〈%s〉`（§1.8.2.1 / E4010）", 内, 内, 内)
				return "数组〈" + 内 + "〉"
			}
			if n, ok := 编译期常量(v.Len); ok {
				长 = n
			} else {
				e.报("定长数组长度必须是编译期常量：`数组〈%s〉〈…〉` 的长度不是常量，改用 `列表〈%s〉`（§1.8.2.1 / E4011）", 内, 内)
				return "数组〈" + 内 + "〉"
			}
		}
		if 长 <= 0 {
			e.报("定长数组必须有长度：长度必须是正整数（§1.8.2.1 / E4010）")
			return "数组〈" + 内 + "〉"
		}
		return "数组〈" + 内 + "〉〈" + strconv.Itoa(长) + "〉"
	case *parse.AllocExpr:
		return "指针〈" + v.TypeName + "〉"
	case *parse.CallExpr:
		return e.推断调用(v)
	}
	return 类未知
}

func (e *环境) 推断调用(v *parse.CallExpr) string {
	名 := 基名(v.Name)
	// 列表构造统一先查元素类型：`列表〈文本〉【…】` 这类带元素的形态
	// 以前没有专门分支，会一路走到 emit 才炸，C 后端还静默截断精度（R-SER-336）。
	if strings.HasPrefix(v.Name, "列表〈") {
		e.查列表元素类型(v.Name)
	}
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
			return v.Name
		}
		// 反例 #54：`可选【7】` —— 恰好一个参数，但没写成员名。
		// 以前这里只查参数个数、不查是否带标签，于是静默放过（R-SER-198 阶段 A）。
		// 无载荷成员 `可选【无值】`/`成败【失败】` 本来就没有冒号值，允许裸标识符。
		if id, ok := v.Args[0].(*parse.IdentRef); ok {
			if id.Name != "无值" && id.Name != "失败" {
				e.报("构造带标签类型必须写成员名：「%s」的实参须写成「成员名：值」（§1.20 反例 54）", 名)
			}
		} else {
			_, _, 有标签 := 拆标签(v.Args[0])
			if !有标签 {
				e.报("构造带标签类型必须写成员名：「%s」的实参须写成「成员名：值」（§1.20 反例 54）", 名)
			}
		}
		// 载荷类型（§1.8.2 编译器检查第 3 条 / E4014）。记录与联合分支早就做了，
		// 这里原来只查「恰好一个」「须写成员名」，`可选〈整数〉` 收文本载荷竟然四项全过（R-SER-229）。
		if 标签, 值, 有标签 := 拆标签(v.Args[0]); 有标签 && 值 != nil {
			if 载, ok := 带标签载荷(e.期望, 名); ok {
				e.期望 = 载
				实 := e.推断(值)
				e.期望 = ""
				if !兼容(e.归一(载), e.归一(实)) {
					e.报("成员载荷类型不符：「%s」声明为「%s」，实得「%s」（§1.8.2）", 标签, 载, 显示(实))
				}
			} else {
				e.推断(值)
			}
		}
		return v.Name
	}
	if strings.HasPrefix(v.Name, "列表〈") && len(v.Args) == 0 {
		// `列表〈整数〉【】`：元素类型已在调用名里写明（§1.7.3）
		e.查列表元素类型(v.Name)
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
		// 普通函数调用必须对账形参与实参（§1.6 句式 14）。
		// 此前这里只 e.推断(a) 不比对，`正整数` 形参传 `负5`/`文本` 都能过（R-SER-309）。
		if 形, ok := e.函数参[名]; ok {
			if len(v.Args) != len(形) {
				e.报("参数个数不符：「%s」要 %d 个，实给 %d 个（§1.6 句式 14）", 名, len(形), len(v.Args))
			} else {
				for i, a := range v.Args {
					实 := e.归一(e.推断(a))
					if 实 == 类未知 || 实 == 类空 {
						continue
					}
					if 形[i] == "正整数" && (是负数常量(a) || 是负数字面量(a)) {
						e.报("类型不符：「%s」第%d个参数声明为「正整数」，不接受负数（§1.8）", 名, i+1)
					}
				}
				// 类型参数按实参绑定成具体类型（§1.13.3 单态化），再验它满足不满足
				// 声明的约束（§1.13.2「不满足约束的实例化在编译期报错」）。
				// 不绑的话 `结果记为取大【甲、乙】` 的右值类型是「甲型」，
				// 跟「整数」不兼容，报 E4001（R-SER-343）。
				绑定 := map[string]string{}
				for i, p := range 形 {
					if e.泛型[p] {
						if 实 := e.归一(e.推断(v.Args[i])); 实 != 类未知 && 实 != 类空 {
							绑定[p] = 实
						}
						continue
					}
					// `列表〈甲型〉` 这类容器形参：剥一层元素类型再绑
					if 内, ok := 剥容器元素(p); ok && e.泛型[内] {
						if 实内, ok := 剥容器元素(e.归一(e.推断(v.Args[i]))); ok {
							绑定[内] = 实内
						}
					}
				}
				for tp, 具体 := range 绑定 {
					for 约束 := range e.泛型约束[tp] {
						if e.满足约束(具体, 约束) {
							continue
						}
						e.报("泛型约束不足：实例化把「%s」绑成「%s」，它不满足「%s」约束（§1.13.2）",
							tp, 显示(具体), 约束)
					}
				}
				if e.泛型[t] {
					if 具体, ok := 绑定[t]; ok {
						t = 具体
					}
				}
			}
		}
		return t
	}
	// 内置操作（§1.4.1）：有签名就按签名比对参数并给出返回类型，
	// 没有签名说明该名字在本版根本没实现，交给发射器报错。
	if 果 := 内置结果类型(名); 果 != "" {
		if s := 内置签名[名]; len(s.参) > 0 {
			if len(v.Args) != len(s.参) {
				e.报("内置操作「%s」需要 %d 个参数，实得 %d 个（§1.4.1）", 名, len(s.参), len(v.Args))
			}
			for i, a := range v.Args {
				实 := e.推断(a)
				if i >= len(s.参) || s.参[i] == "任意" {
					continue
				}
				if !兼容(e.归一(s.参[i]), e.归一(实)) {
					e.报("内置操作「%s」第 %d 个参数应为「%s」，实得「%s」（§1.4.1）", 名, i+1, s.参[i], 显示(实))
				}
			}
			return 果
		}
		for _, a := range v.Args {
			e.推断(a)
		}
		return 果
	}
	for _, a := range v.Args {
		e.推断(a)
	}
	return 类未知
}

// 拒真假 拦住「真假 当整数算」——这类错一旦放过，会一路错到目标语言报语法错。
// 拒混算 拦「整数 + 小数」这类隐式混算（§1.8）。
// 静默提升会让结果宽度由后端自己决定：Go 推 float64、C 可能截断成 int，
// 四目标一致性就靠运气了（R-SER-226）。
func (e *环境) 拒混算(v *parse.BinaryExpr, 位 string, 左, 右 string) {
	if 左 == 类未知 || 右 == 类未知 {
		return
	}
	左小 := 左 == 类小数
	右小 := 右 == 类小数
	if 左小 == 右小 {
		return
	}
	e.报("整数与小数不得隐式混算：「%s」两侧一侧整数一侧小数，须显式转换（§1.8）", 位)
}

func (e *环境) 拒真假(v *parse.BinaryExpr, 位 string, 左, 右 string) {
	for _, t := range []string{左, 右} {
		if e.归一(t) == 类真假 {
			e.报("运算「%s」不接受真假操作数：先显式分支成整数（§1.8）", 位)
			return
		}
	}
}

// 校返回 比对返回值的实得类型与当前声明的结果类型。
func (e *环境) 校返回(值 parse.Expr, 实 string) {
	if e.当前结果 == "" || e.当前结果 == 类未知 {
		return
	}
	目 := e.归一(e.当前结果)
	得 := e.归一(实)
	if 得 == 类未知 || 得 == 类空 {
		return
	}
	if !兼容(目, 得) {
		e.报("返回类型不符：「%s」声明结果为「%s」，实得「%s」（§1.9）", e.当前函数, e.当前结果, 显示(实))
	}
}

// 拆标签 把「字段：值」拆成 (字段, 值, 有标签)。
func 拆标签(x parse.Expr) (string, parse.Expr, bool) {
	switch v := x.(type) {
	case *parse.LabeledArg:
		return v.Label, v.Value, true
	}
	return "", x, false
}

// 是负数常量 判断右值是否为编译期可知的负数字面量（`负5` / `-5`）。
// 手册 §1.8 L1106：`正整数` 不接受 `负`（R-SER-305/306）。
// 只认字面量；变量取负（`负甲`）不在编译期可知范围，暂不拦。
func 是负数常量(x parse.Expr) bool {
	u, ok := x.(*parse.UnaryExpr)
	if !ok || (u.Op != "负" && u.Op != "取反" && u.Op != "-") {
		return false
	}
	// `Op` 本身已经是负号，操作数就是正的整数字面量（`负5` → Op:"负", Value:"5"）。
	// 所以要判的是「操作数是整数字面量」，不是「操作数值带负号」。
	if n, ok := u.Operand.(*parse.NumberLit); ok {
		return !n.IsFloat
	}
	return false
}

// 有些词法器把 `负5` 直接合成为 NumberLit{Value:"-5"}（不生成 UnaryExpr），
// 所以字面量本身带负号也要认。
func 是负数字面量(x parse.Expr) bool {
	if n, ok := x.(*parse.NumberLit); ok && !n.IsFloat {
		return strings.HasPrefix(n.Value, "-")
	}
	return false
}

// 兼容 判断「值」能否直接放进「目标」（不做隐式窄化）。
// 查声明里的列表 扫声明类型串里出现的每个 `列表〈T〉`，对其元素类型做支持性检查。
// 记录字段、参数、设定段都走这里（R-SER-336）。
func (e *环境) 查声明里的列表(声明 string) {
	for 余 := 声明; ; {
		i := strings.Index(余, "列表〈")
		if i < 0 {
			return
		}
		余 = 余[i+len("列表〈"):]
		j := strings.Index(余, "〉")
		if j < 0 {
			return
		}
		e.查列表元素类型("列表〈" + 余[:j] + "〉")
	}
}

// 查列表元素类型 拦下本版还没实现的列表元素类型。
// 四个后端的列表运行时都只存 int64（`LList.d []int64`、
// `typedef struct { long long *d; ... } SList`），所以只有整数类元素能真跑。
// 小数已走专用浮点槽（四目标对拍）；文本/真假 仍会一路绿灯到 emit 才炸，
// C 后端更糟——double 隐式转 long long 静默截断精度。手册 §1.8.2 L1263 确实写了 `成绩〈列表〈小数〉〉`，
// 属「手册有规格、运行时未做」，在此明确报出来而不是让它炸在编译里（R-SER-336）。
func (e *环境) 查列表元素类型(名 string) {
	内 := strings.TrimSuffix(strings.TrimPrefix(名, "列表〈"), "〉")
	switch e.归一(内) {
	case "整数", "正整数", "字符":
		return // 都是 int64 槽，能跑
	case "小数":
		return // 浮点列表走专用槽（rt_new_flist / rt_fget），四目标对拍
	case "文本":
		return // 文本列表走专用槽（rt_new_tlist / rt_tget），四目标对拍
	case "真假":
		return // 布尔列表走专用槽（rt_new_blist / rt_bget），四目标对拍
	case "记录":
		return // 记录列表走专用槽（rt_new_rlist / rt_rpush / rt_rget），四目标对拍
	}
	// 非内置类型名：放行（用户定义的记录类型走记录列表专用槽）
	// 内置非记录类型（指针、数组、函数、联合等）不支持作为列表元素
	内置非记录 := map[string]bool{
		"指针": true, "引用": true, "数组": true, "函数": true, "联合": true, "情形": true,
	}
	if 内置非记录[e.归一(内)] {
		e.报("本版未实现：元素类型只支持 整数/正整数/字符/小数/文本/真假/记录。")
	}
}

// 剥包装 判断 t 是否是 `前缀〈内〉` 形态并取出内层类型。
func 剥包装(t, 前缀 string) (string, bool) {
	if !strings.HasPrefix(t, 前缀+"〈") || !strings.HasSuffix(t, "〉") {
		return "", false
	}
	return strings.TrimSuffix(strings.TrimPrefix(t, 前缀+"〈"), "〉"), true
}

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
	// 易变〈T〉/指针〈T〉 在类型层放行，交给语义层报「文章层不得使用」（§1.20 反例 27、§1.10.4）。
	// 否则类型层的笼统 E4001「右值是整数」会先短路，语义层那句专门的
	// 「易变只允许出现在「系统：」段内」永远发不出来（R-SER-334）。
	if 内, ok := 剥包装(目标, "易变"); ok && (值 == 内 || 兼容(内, 值)) {
		return true
	}
	if 内, ok := 剥包装(目标, "指针"); ok && (值 == 内 || 兼容(内, 值)) {
		return true
	}
	// 泛型参数接受任意实参，约束由 §1.8.4 单独检查
	if 目标 == "整数" && 值 == "正整数" {
		return true
	}
	// 字面量 0/正数放进正整数：负数字面量已在赋值/实参处拦（R-SER-307/308），
	// 这里仍放行类型层面的「整数 → 正整数」（§1.8 L1106）。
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

// 元素类型 取「列表〈T〉」/「数组〈T〉〈N〉」的元素类型。
// 定长数组类型串带两段尖括号，按第一个「〉」切，否则会把长度吃进元素类型（R-SER-108）。
// 数组类型 拆出定长数组的元素类型与长度；不是定长数组返回 ok=false。
func 数组类型(t string) (元 string, 长 int, ok bool) {
	if !strings.HasPrefix(t, "数组〈") {
		return "", 0, false
	}
	余 := t[len("数组〈"):]
	i := strings.Index(余, "〉")
	if i <= 0 {
		return "", 0, false
	}
	元 = 余[:i]
	尾 := 余[i+len("〉"):]
	if !strings.HasPrefix(尾, "〈") {
		return 元, 0, false
	}
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(尾, "〈"), "〉"))
	if err != nil || n <= 0 {
		return 元, 0, false
	}
	return 元, n, true
}

// 编译期常量 判断长度表达式是否编译期可求值（整数字面量或已绑定的常量名）。
func 编译期常量(x parse.Expr) (int, bool) {
	switch v := x.(type) {
	case *parse.NumberLit:
		if v.IsFloat {
			return 0, false
		}
		if n, err := strconv.Atoi(v.Value); err == nil {
			return n, true
		}
	case *parse.ParenExpr:
		return 编译期常量(v.Inner)
	}
	return 0, false
}

func 元素类型(容器 string) string {
	i := strings.Index(容器, "〈")
	if i < 0 {
		return 类未知
	}
	余 := 容器[i+len("〈"):]
	if j := strings.Index(余, "〉"); j >= 0 {
		return 余[:j]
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

// 带标签载荷 从期望类型里解出载荷：`可选〈整数〉`/`成败〈文本〉` → `整数`/`文本`。
// 期望不是该形状时返回 false，调用方按「无法判定」放行（不误报）。
func 带标签载荷(期望, 构造名 string) (string, bool) {
	前 := 构造名 + "〈"
	if !strings.HasPrefix(期望, 前) || !strings.HasSuffix(期望, "〉") {
		return "", false
	}
	内 := 期望[len(前) : len(期望)-len("〉")]
	if 内 == "" {
		return "", false
	}
	// 多载荷（`成败〈整数、文本〉`）载荷形状取决于成员，这里不判，免得误报
	if strings.Contains(内, "、") {
		return "", false
	}
	return 内, true
}

// 校带标签载荷 比对 `可选【有值：x】`/`成败【成功：x】` 的载荷类型。
func (e *环境) 校带标签载荷(右 parse.Expr, 目标 string) {
	call, ok := 右.(*parse.CallExpr)
	if !ok || len(call.Args) != 1 {
		return
	}
	载, ok := 带标签载荷(目标, 基名(call.Name))
	if !ok {
		return
	}
	标签, 值, 有标签 := 拆标签(call.Args[0])
	if !有标签 || 值 == nil || (标签 != "有值" && 标签 != "成功") {
		return
	}
	旧 := e.期望
	e.期望 = 载
	实 := e.推断(值)
	e.期望 = 旧
	if !兼容(e.归一(载), e.归一(实)) {
		e.报("成员载荷类型不符：「%s」声明为「%s」，实得「%s」（§1.8.2）", 标签, 载, 显示(实))
	}
}
