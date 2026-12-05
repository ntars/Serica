// 语义层检查（手册 §1.6.5 / §1.8.2.1 / §1.10.4 / §1.11.7 / §1.20，错误码 E5xxx）。
//
// 分层纪律（R-SER-11）：本包只看 AST，不碰源码文本。语义层只补齐「语法与类型都通过
// 之后才成立」的规则，不做类型推断、不做降级。
package check

import (
	"fmt"
	"strings"

	"serica/seed/parse"
)

// Semantics 跑语义层检查：索引基数、常量除零、文章层越界、共享可变状态、函数写篇级名。
func Semantics(art *parse.Article) []Error {
	s := &语义检查{篇名: map[string]bool{}, 篇级: map[string]bool{}, 局部: map[string]bool{}}
	s.收集(art)
	s.检查(art)
	// 同一条消息只保留一次：AST 无位置，重复消息对使用者无信息量。
	见 := map[string]bool{}
	出 := s.错误[:0]
	for _, e := range s.错误 {
		if 见[e.Message] {
			continue
		}
		见[e.Message] = true
		出 = append(出, e)
	}
	return 出
}

type 语义检查 struct {
	篇名  map[string]bool
	篇级  map[string]bool // 输入 / 设定 / 导出 声明的可写篇级名
	在函数 bool
	系统层 bool
	错误  []Error
	行   int // 当前语句起始行（诊断三行用，§9.3）
	列   int
	持锁  []string // 已加锁未解锁的互斥量（§1.11.4 路径检查）
	// 局部 是当前函数体里的参数名与局部名：它们遮蔽同名篇级名。
	// 篇级名表是全篇平表（含导入篇），标准库 `最大公约数` 的参数就叫「甲」，
	// 不遮蔽的话主程序的 `输入：甲` 会让标准库函数报「读篇级可变名」（§1.16 规则 6）
	局部 map[string]bool
	// 并行· 是「当前正在检查的并行段」：段内不得读段外可变量（§1.6.5），
	// 但左侧目标名本身允许写。nil 表示不在并行段内。
	并行写 map[string]bool
}

func (s *语义检查) 报(格式 string, 参数 ...any) {
	s.错误 = append(s.错误, Error{Line: s.行, Column: s.列, Message: fmt.Sprintf(格式, 参数...)})
}

// 收集 先收篇级可写名与可导入篇名。
func (s *语义检查) 收集(art *parse.Article) {
	for _, sec := range art.Sections {
		switch v := sec.(type) {
		case *parse.ImportSection:
			for _, e := range v.Imports {
				s.篇名[strings.Trim(e.Path, "《》「」")] = true
			}
		case *parse.InputSection:
			for _, p := range v.Params {
				s.篇级[p.Name] = true
			}
		case *parse.SetSection:
			for _, p := range v.Entries {
				s.篇级[p.Name] = true
			}
		case *parse.ExportSection:
			for _, n := range v.Names {
				s.篇级[n] = true
			}
		}
	}
}

func (s *语义检查) 检查(art *parse.Article) {
	for _, sec := range art.Sections {
		if h, ok := sec.(interface{ At() (int, int) }); ok {
			if 行, 列 := h.At(); 行 > 0 {
				s.行, s.列 = 行, 列
			}
		}
		switch v := sec.(type) {
		case *parse.RecordSection:
			for _, r := range v.Entries {
				for _, f := range r.Fields {
					s.查类型引用(f.TypeRef)
				}
			}
		case *parse.TypeSection:
			for _, t := range v.Entries {
				s.查类型引用(t.BaseType)
			}
		case *parse.InputSection:
			for _, p := range v.Params {
				s.查类型引用(p.TypeRef)
			}
		case *parse.SetSection:
			for _, p := range v.Entries {
				s.查类型引用(p.TypeRef)
			}
		case *parse.ChannelSection:
			s.查类型引用(v.TypeRef)
		case *parse.FunctionSection:
			s.查类型引用(v.ResultType)
			for _, p := range v.Params {
				s.查类型引用(p.TypeRef)
			}
			s.在函数 = true
			加了 := s.进函数(v.Params)
			s.扫体(v.Body)
			s.出函数(加了)
			s.在函数 = false
		case *parse.GenericSection:
			s.查类型引用(v.ResultType)
			for _, p := range v.Params {
				s.查类型引用(p.TypeRef)
			}
			s.在函数 = true
			加了 := s.进函数(v.Params)
			s.扫体(v.Body)
			s.出函数(加了)
			s.在函数 = false
		case *parse.SystemSection:
			s.系统层 = true
			s.扫体(v.Body)
			s.系统层 = false
		case *parse.ThreadSection:
			s.扫体(v.Body)
		case *parse.RuleSection:
			s.扫体(v.Body)
		}
	}
}

// 查类型引用 拦截文章层出现的指针 / 易变（§1.10.4：这两类只在系统段内合法）。
func (s *语义检查) 查类型引用(t string) {
	if s.系统层 || t == "" {
		return
	}
	if strings.Contains(t, "指针") {
		s.报("文章层不得使用「指针〈T〉」；指针只允许出现在「系统：」段内（§1.10.4）")
	}
	if strings.Contains(t, "易变") {
		s.报("文章层不得使用「易变〈T〉」；易变只允许出现在「系统：」段内（§1.20 反例 27）")
	}
}

// 进函数 把参数名登记为局部名，返回本次新增的那些（供 出函数 撤销）。
// 局部名遮蔽同名篇级名：标准库函数的 `甲` 参数与主程序的 `甲` 篇级名互不相干。
func (s *语义检查) 进函数(参数 []parse.FuncParam) []string {
	var 加了 []string
	for _, p := range 参数 {
		if !s.局部[p.Name] {
			s.局部[p.Name] = true
			加了 = append(加了, p.Name)
		}
	}
	return 加了
}

func (s *语义检查) 出函数(加了 []string) {
	for _, n := range 加了 {
		delete(s.局部, n)
	}
}

func (s *语义检查) 扫体(体 []parse.Statement) {
	深 := len(s.持锁)
	for _, st := range 体 {
		s.扫句(st)
	}
	// §1.11.4：加锁后所有路径必须解锁。留到本层结束时还挂着 → 报
	if len(s.持锁) > 深 {
		for _, 名 := range s.持锁[深:] {
			s.报("加锁后未解锁：「%s」在本层结束前没有配「解锁：%s。」（§1.11.4）", 名, 名)
		}
		s.持锁 = s.持锁[:深]
	}
}

func (s *语义检查) 扫句(st parse.Statement) {
	if h, ok := st.(interface{ At() (int, int) }); ok {
		if 行, 列 := h.At(); 行 > 0 {
			s.行, s.列 = 行, 列
		}
	}
	switch v := st.(type) {
	case *parse.AssignStmt:
		// `计数记为原子加：计数、1。` —— 原子操作返回**旧值**（§1.11.6），写回同一个
		// 名字等于把旧值覆盖回去，净效果为零，且四后端都静默输出 0（R-SER-379）。
		if a, ok := v.Value.(*parse.AtomicExpr); ok && a.Name == v.Target {
			s.报("原子操作「%s」返回旧值，不得写回同一个名字：这会把旧值覆盖回去，净效果为零；要自增请用语句形态「原子加：%s、n。」（§1.11.6）", a.Op, v.Target)
		}
		if s.在函数 && s.篇级[v.Target] && !s.局部[v.Target] {
			s.报("函数体不得写篇级名「%s」；需要改变篇级状态时改为返回并在「规则：」里赋值（§1.20 反例 19）", v.Target)
		}
		s.扫表达式(v.Index)
		s.扫表达式(v.Value)
	case *parse.IfStmt:
		s.扫表达式(v.Condition)
		s.扫体(v.ThenBody)
		s.扫体(v.ElseBody)
	case *parse.LoopStmt:
		s.扫体(v.Body)
	case *parse.ReturnStmt:
		// 提前退出前必须把锁都放掉，否则别的线程永远等（§1.11.4）
		if len(s.持锁) > 0 {
			s.报("加锁后提前返回未解锁：返回前须先「解锁：%s。」，或用「尝试：…收尾：解锁：%s。」兜住（§1.11.4）", s.持锁[len(s.持锁)-1], s.持锁[len(s.持锁)-1])
			// 已就这条路径报过，弹掉免得本层结束时再报一遍重码（R-SER-86）
			s.持锁 = s.持锁[:len(s.持锁)-1]
		}
		s.扫表达式(v.Value)
	case *parse.ThrowStmt:
		if len(s.持锁) > 0 {
			s.报("加锁后抛出未解锁：抛出前须先「解锁：%s。」，或用「尝试：…收尾：解锁：%s。」兜住（§1.11.4）", s.持锁[len(s.持锁)-1], s.持锁[len(s.持锁)-1])
			s.持锁 = s.持锁[:len(s.持锁)-1]
		}
		s.扫表达式(v.Value)
	case *parse.LockStmt:
		s.持锁 = append(s.持锁, v.Name)
	case *parse.UnlockStmt:
		if len(s.持锁) > 0 && s.持锁[len(s.持锁)-1] == v.Name {
			s.持锁 = s.持锁[:len(s.持锁)-1]
		} else if n := len(s.持锁); n > 0 {
			// 解锁的不是最后加的那把：说明有错配，按「最后一把」放掉并提示
			s.报("解锁的互斥量与最后加锁的不一致：最后加的是「%s」，这里解的是「%s」（§1.11.4）", s.持锁[n-1], v.Name)
			s.持锁 = s.持锁[:n-1]
		} else {
			s.报("解锁了没有加锁的互斥量「%s」（§1.11.4）", v.Name)
		}
	case *parse.AtomicStmt:
		s.扫表达式(v.Val)
	case *parse.ChannelStmt:
		s.扫表达式(v.Value)
	case *parse.CallStmt:
		s.查系统调用(v.Name)
		for _, a := range v.Args {
			s.扫表达式(a)
		}
	case *parse.PrintStmt:
		for _, x := range v.Values {
			s.扫表达式(x)
		}
	case *parse.SystemStmt:
		for _, x := range v.Args {
			s.扫表达式(x)
		}
	case *parse.SectionStmt:
		switch inner := v.Section.(type) {
		case *parse.ParallelSection:
			s.查并行(inner)
		case *parse.SystemSection:
			旧 := s.系统层
			s.系统层 = true
			s.扫体(inner.Body)
			s.系统层 = 旧
		case *parse.LoopSection:
			s.扫表达式(inner.Condition)
			s.扫体(inner.Body)
		case *parse.MatchSection:
			s.扫表达式(inner.Subject)
			for _, c := range inner.Cases {
				s.扫表达式(c.Pattern)
				s.扫体(c.Body)
			}
			if inner.Fallback != nil {
				s.扫体(inner.Fallback.Body)
			}
		case *parse.TrySection:
			s.扫体(inner.Body)
			if inner.Catch != nil {
				s.扫体(inner.Catch.Body)
			}
			if inner.Finally != nil {
				s.扫体(inner.Finally.Body)
			}
		}
	}
}

// 查并行 实现 §1.11.7 的最小可判定子集：同一个并行段内两个及以上任务写同一个篇级名，
// 且该写不在加锁/原子语句内 → E5004。不同任务写不同的名不报（无共享）。
func (s *语义检查) 查并行(p *parse.ParallelSection) {
	// §1.6.5：段数上限 16，超过就报——防止误写创建上千个线程
	if n := len(p.Body); n > 16 {
		s.报("并行段条目超过上限：段内 %d 条，上限 16 条（§1.6.5 防误写建上千线程）", n)
	}
	写次数 := map[string]int{}
	for _, st := range p.Body {
		switch v := st.(type) {
		case *parse.AssignStmt:
			if !s.篇级[v.Target] {
				continue
			}
			// §1.11.7：「读写必须在加锁与解锁之间，**或使用原子加/原子换**」。
			// 右值是原子表达式时这一写已经是原子的，不该计入「未加锁」（R-SER-379）。
			if _, 原子 := v.Value.(*parse.AtomicExpr); 原子 {
				continue
			}
			写次数[v.Target]++
		case *parse.AtomicStmt:
			// 语句形态的 `原子加：计数、1。` 本身就是 §1.11.7 允许的形式
			_ = v
		}
	}
	// 段内每条任务能写的只有左侧目标名；其余篇级可变量一律不许读写
	左侧 := map[string]bool{}
	for _, st := range p.Body {
		if a, ok := st.(*parse.AssignStmt); ok {
			左侧[a.Target] = true
		}
	}
	旧 := s.并行写
	s.并行写 = 左侧
	for _, st := range p.Body {
		// 逐句设位置：否则诊断落在并行段前最后一条语句上，插入符指错行
		if h, ok := st.(interface{ At() (int, int) }); ok {
			if 行, 列 := h.At(); 行 > 0 {
				s.行, s.列 = 行, 列
			}
		}
		s.扫句(st)
	}
	s.并行写 = 旧
	for 名, n := range 写次数 {
		if n >= 2 {
			s.报("共享可变状态「%s」未加锁：并行段内有 %d 个任务写同一名（§1.11.7）", 名, n)
		}
	}
}

// 查系统调用 拦截文章层的内存/硬件内置操作（§1.10.4、§1.20 反例 14/15/20/27）。
func (s *语义检查) 查系统调用(名 string) {
	if s.系统层 {
		return
	}
	switch 名 {
	case "申请内存", "释放内存", "复制内存", "比较内存":
		s.报("文章层不得调用「%s」；内存内置操作只允许在「系统：」段内（§1.10.4）", 名)
	}
}

func (s *语义检查) 扫表达式(e parse.Expr) {
	if e == nil {
		return
	}
	switch v := e.(type) {
	case *parse.IndexExpr:
		if n, ok := v.Index.(*parse.NumberLit); ok && n.Value == "0" {
			s.报("索引从 1 起，不得写「第0项」（§1.8.2.1）")
		}
		s.扫表达式(v.Target)
		s.扫表达式(v.Index)
	case *parse.BinaryExpr:
		if v.Op == "除以" {
			if n, ok := v.Right.(*parse.NumberLit); ok && n.Value == "0" {
				s.报("常量除零：除数是字面量 0，编译期即报错（§1.20 反例 11）")
			}
		}
		s.扫表达式(v.Left)
		s.扫表达式(v.Right)
	case *parse.UnaryExpr:
		s.扫表达式(v.Operand)
	case *parse.ParenExpr:
		s.扫表达式(v.Inner)
	case *parse.CastExpr:
		s.查类型引用(v.TypeName)
		s.扫表达式(v.Value)
	case *parse.AddressExpr:
		if !s.系统层 {
			s.报("文章层不得取地址「甲的地址」；地址只允许在「系统：」段内（§1.20 反例 14）")
		}
		s.扫表达式(v.Value)
	case *parse.DerefExpr:
		if !s.系统层 {
			s.报("文章层不得取值（指针解引用）；只允许在「系统：」段内（§1.10.4）")
		}
		s.扫表达式(v.Value)
	case *parse.AllocExpr:
		if !s.系统层 {
			s.报("文章层不得申请内存；只允许在「系统：」段内（§1.10.4）")
		}
		s.扫表达式(v.Size)
	case *parse.IdentRef:
		// §1.16 硬规则 6：普通函数是纯的——「不读篇级可变名、不写篇级名」。
		// 写的那半在 扫句 里（E5005），读的这半一直缺（R-SER-205）。
		// 设 `设定：` 声明的是可变名；`常数：`、参数、局部名不受限。
		if s.在函数 && s.篇级[v.Name] && !s.局部[v.Name] && !s.系统层 {
			s.报("函数体不得读篇级可变名「%s」；共享状态须显式传参，或用锁保护后经「系统：」段访问（§1.16 规则 6）", v.Name)
		}
		// §1.6.5：并行段内不得读写段外可变量，只可读「常数：」与参数。
		// 左侧目标名（本段要写的那些）不受限，否则手册要求的 `设定：` +
		// `并行：` 组合自己就违规了。手册说这条报 E5002，但 E5002 已被
		// 「常量除零」占用，这里按语义落到 E5006（不得读篇级可变名）（R-SER-347）。
		if s.并行写 != nil && s.篇级[v.Name] && !s.并行写[v.Name] && !s.局部[v.Name] && !s.系统层 {
			s.报("并行段内不得读段外可变量「%s」；只可读「常数：」与参数，"+
				"要带进任务的数据先算好再作为参数传入（§1.6.5）", v.Name)
		}
	case *parse.FieldExpr:
		s.扫表达式(v.Target)
	case *parse.CallExpr:
		// `字符【「中国」】` 在 parse 层退化成了 `字符("中国")` 的调用（只有单个
		// rune 才转成 CharLit）。手册 §1.16 规则 28 要求恰一个标量值，所以在这里拦截。
		// 注意不能放在 parse 层：seed test 的 runner 不把 parse 错误判为失败（R-SER-206）
		if v.Name == "字符" || v.Name == "字" {
			for _, a := range v.Args {
				if tl, ok := a.(*parse.TextLit); ok && len([]rune(tl.Value)) != 1 {
					s.报("字符字面量必须恰一个标量值：字符【「…」】里只能有一个字符（§1.20 反例 60）")
				}
			}
		}
		s.查系统调用(v.Name)
		for _, a := range v.Args {
			s.扫表达式(a)
		}
	case *parse.CollectionExpr:
		s.扫表达式(v.Target)
		for _, a := range v.Args {
			s.扫表达式(a)
		}
	case *parse.ArrayLit:
		s.查类型引用(v.TypeName)
		s.扫表达式(v.Len)
	}
}
