// Package emit 把 `.sir`（L2 层）翻译成 LLVM IR 文本（手册 §4.4 T-M4-01）。
//
// 范围：整数/小数/真假/文本标量和记录、列表；控制流 if/loop/break/continue/try/parallel。
// 例外：catch/finally 分支暂不生成（M4 只保证正常路径），匹配段只支持整数与文本等值。
package emit

import (
	"fmt"
	"strconv"
	"strings"

	"serica/seed/sir"
)

// 模块 保存一个 `.sir` 模块里发射需要的符号。
type 模块 struct {
	记录     map[string][]字段
	全局     map[string]字段
	函数     map[string]*函数
	通用     map[string]*函数
	例子     [][]*sir.Node
	串       map[string]string
	串内容   map[string]string
	串序     []string
	已用块名 map[string]bool
	b        strings.Builder
	n        int
}

type 字段 struct {
	名   string
	类型 string
}

type 函数 struct {
	名      string
	参数    []字段
	结果    string
	体      *sir.Node
	类型参数 map[string]bool
}

type 变量 struct {
	槽 string // alloca 寄存器名
	类型 string // LLVM 类型
	言 string // Serica 类型名
}

type 上下文 struct {
	模   *模块
	函   *函数
	出   strings.Builder
	入口 []string
	变量 map[string]*变量
	寄存器 map[string]string // 已发出的 SSA 名 → LLVM 类型
	块序 int
	当前 string
	已终 bool
	循环 []循环帧
}

type 循环帧 struct {
	条件 string
	结束 string
}

// Emit 是入口：返回 LLVM IR 文本。
func Emit(root *sir.Node) (string, error) {
	m := &模块{
		记录: map[string][]字段{}, 全局: map[string]字段{}, 函数: map[string]*函数{}, 通用: map[string]*函数{},
		串: map[string]string{}, 串内容: map[string]string{}, 已用块名: map[string]bool{},
	}
	if err := m.收集(root); err != nil {
		return "", err
	}
	m.头()
	for _, 名 := range m.全局序() {
		g := m.全局[名]
		初值 := "zeroinitializer"
		if g.类型 == "Unit" || g.类型 == "空" {
			m.b.WriteString(fmt.Sprintf("@g_%s = global i64 0\n", 名))
			continue
		}
		switch m.ll(g.类型) {
		case "double":
			初值 = "0.0"
		case "i8*":
			初值 = "null"
		case "i1":
			初值 = "0"
		}
		m.b.WriteString(fmt.Sprintf("@g_%s = global %s %s\n", 名, m.槽类型(g.类型), 初值))
	}
	m.b.WriteString("\n")
	for _, 名 := range m.记录序() {
		m.发类型(名)
	}
	for _, 名 := range m.函数序() {
		文本, err := m.发函数(m.函数[名])
		if err != nil {
			return "", fmt.Errorf("函数 %s：%w", 名, err)
		}
		m.b.WriteString(文本)
	}
	for _, 名 := range m.通用序() {
		文本, err := m.发函数(m.通用[名])
		if err != nil {
			return "", fmt.Errorf("通用 %s：%w", 名, err)
		}
		m.b.WriteString(文本)
	}
	if err := m.发主函数(); err != nil {
		return "", err
	}
	m.尾()
	return m.b.String(), nil
}

func (m *模块) 收集(root *sir.Node) error {
	for _, 子 := range root.List {
		if len(子.List) == 0 {
			continue
		}
		switch 子.List[0].Atom {
		case "type":
			if len(子.List) < 3 {
				continue
			}
			名 := 子.List[1].Atom
			体 := 子.List[2]
			if 体.Atom != "" || len(体.List) == 0 {
				continue
			}
			if 体.List[0].Atom == "record" {
				var 字段们 []字段
				for _, f := range 体.List[1:] {
					if len(f.List) >= 3 && f.List[0].Atom == "field" {
						字段们 = append(字段们, 字段{名: f.List[1].Atom, 类型: 类型串(f.List[2])})
					}
				}
				m.记录[名] = 字段们
			}
		case "func", "generic":
			函, err := 读函数(子)
			if err != nil {
				return err
			}
			if 子.List[0].Atom == "func" {
				m.函数[函.名] = 函
			} else {
				m.通用[函.名] = 函
			}
		case "global":
			if len(子.List) >= 3 {
				m.全局[子.List[1].Atom] = 字段{名: 子.List[1].Atom, 类型: 类型串(子.List[2])}
			}
		case "example":
			体 := 找子句(子, "body")
			if 体 != nil {
				m.例子 = append(m.例子, 体.List[1:])
			}
		}
	}
	return nil
}

func 读函数(n *sir.Node) (*函数, error) {
	if len(n.List) < 2 {
		return nil, fmt.Errorf("函数节点缺名字")
	}
	f := &函数{名: n.List[1].Atom, 结果: "Unit", 类型参数: map[string]bool{}}
	for _, 子 := range n.List[2:] {
		if len(子.List) == 0 {
			continue
		}
		switch 子.List[0].Atom {
		case "params":
			for _, p := range 子.List[1:] {
				if len(p.List) >= 2 {
					f.参数 = append(f.参数, 字段{名: p.List[0].Atom, 类型: 类型串(p.List[1])})
				}
			}
		case "result":
			if len(子.List) >= 2 {
				f.结果 = 类型串(子.List[1])
			}
		case "type-params":
			for _, p := range 子.List[1:] {
				if len(p.List) >= 1 {
					f.类型参数[p.List[0].Atom] = true
				}
			}
		case "body":
			f.体 = 子
		}
	}
	return f, nil
}

func 找子句(n *sir.Node, 名 string) *sir.Node {
	for _, 子 := range n.List {
		if len(子.List) > 0 && 子.List[0].Atom == 名 {
			return 子
		}
	}
	return nil
}

func 类型串(n *sir.Node) string {
	if n == nil {
		return "Unit"
	}
	if n.Atom != "" {
		if n.Str {
			return strconv.Quote(n.Atom)
		}
		return n.Atom
	}
	部 := make([]string, 0, len(n.List))
	for _, 子 := range n.List {
		部 = append(部, 类型串(子))
	}
	return "(" + strings.Join(部, " ") + ")"
}

func (m *模块) 记录序() []string {
	出 := make([]string, 0, len(m.记录))
	for k := range m.记录 {
		出 = append(出, k)
	}
	sortStrings(出)
	return 出
}

func (m *模块) 全局序() []string {
	出 := make([]string, 0, len(m.全局))
	for k := range m.全局 {
		出 = append(出, k)
	}
	sortStrings(出)
	return 出
}

func (m *模块) 函数序() []string {
	出 := make([]string, 0, len(m.函数))
	for k := range m.函数 {
		出 = append(出, k)
	}
	sortStrings(出)
	return 出
}

func (m *模块) 通用序() []string {
	出 := make([]string, 0, len(m.通用))
	for k := range m.通用 {
		出 = append(出, k)
	}
	sortStrings(出)
	return 出
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func (m *模块) 头() {
	m.b.WriteString("; Serica 编译器生成的 LLVM IR\n")
	m.b.WriteString("source_filename = \"serica\"\n\n")
	m.b.WriteString("declare i32 @printf(i8*, ...)\n")
	m.b.WriteString("declare i32 @putchar(i32)\n")
	m.b.WriteString("declare i64 @serica_text_len(i8*)\n")
	m.b.WriteString("declare i8* @serica_text_from(i8*)\n")
	m.b.WriteString("declare i8* @serica_text_concat(i8*, i8*)\n")
	m.b.WriteString("declare i8* @serica_text_from_int(i64)\n")
	m.b.WriteString("declare i8* @serica_text_from_bool(i64)\n")
	m.b.WriteString("declare i8* @serica_text_from_char(i64)\n")
	m.b.WriteString("declare i8* @serica_text_slice(i8*, i64, i64)\n")
	m.b.WriteString("declare i64 @serica_text_eq(i8*, i8*)\n")
	m.b.WriteString("declare void @serica_text_print(i8*)\n")
	m.b.WriteString("declare i8* @serica_list_new(i64)\n")
	m.b.WriteString("declare void @serica_list_append(i8*, i64)\n")
	m.b.WriteString("declare void @serica_list_insert(i8*, i64, i64)\n")
	m.b.WriteString("declare void @serica_list_remove(i8*, i64)\n")
	m.b.WriteString("declare i64 @serica_list_len(i8*)\n")
	m.b.WriteString("declare i64 @serica_list_get(i8*, i64)\n")
	m.b.WriteString("declare void @serica_list_set(i8*, i64, i64)\n")
	m.b.WriteString("declare void @serica_panic(i8*)\n")
	m.b.WriteString("declare i8* @serica_gc_alloc(i64)\n")
	m.b.WriteString("declare i32 @serica_print_lit(i8*)\n")
	m.b.WriteString("declare i8* @serica_text_from_i64(i64)\n")
	m.b.WriteString("declare i8* @serica_text_from_f64(double)\n")
	m.b.WriteString("declare i64 @serica_text_to_i64(i8*)\n")
	m.b.WriteString("declare double @serica_text_to_f64(i8*)\n\n")
}

func (m *模块) 尾() {
	if len(m.串序) == 0 {
		return
	}
	m.b.WriteString("\n")
	for _, 名 := range m.串序 {
		s := m.串内容[名]
		m.b.WriteString(fmt.Sprintf("%s = private unnamed_addr constant [%d x i8] c\"%s\\00\"\n",
			名, len(s)+1, 转义(s)))
	}
}

func 转义(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x20 && c < 0x7f && c != '"' && c != '\\' {
			b.WriteByte(c)
			continue
		}
		b.WriteString(fmt.Sprintf("\\%02X", c))
	}
	return b.String()
}

// ll 把类型串映射成 LLVM 类型。
func (m *模块) ll(t string) string {
	t = strings.TrimSpace(t)
	if t == "" {
		return "void"
	}
	if strings.HasPrefix(t, "(") {
		内 := strings.TrimPrefix(t, "(")
		if k := strings.IndexByte(内, ' '); k > 0 {
			头 := 内[:k]
			switch 头 {
			case "list", "array", "ptr", "opt", "result", "weak", "mut", "chan":
				return "i8*"
			}
		}
		return "i8*"
	}
	switch t {
	case "Int64", "Nat64", "Char", "整数", "正整数", "字符":
		return "i64"
	case "Float64", "小数":
		return "double"
	case "Bool", "真假":
		return "i1"
	case "Text", "文本":
		return "i8*"
	case "Unit", "空":
		return "void"
	}
	if _, ok := m.记录[t]; ok {
		return "%" + t + "*"
	}
	if _, ok := m.通用[t]; ok {
		return "i64"
	}
	return "i64"
}

// 槽类型 给出变量槽位的 LLVM 类型：Unit 变量按 i64 占位（不能用 void 分配）。
func (m *模块) 槽类型(t string) string {
	l := m.ll(t)
	if l == "void" {
		return "i64"
	}
	return l
}

func (m *模块) 发类型(名 string) {
	var 部 []string
	for _, f := range m.记录[名] {
		部 = append(部, m.ll(f.类型))
	}
	if len(部) == 0 {
		部 = []string{"i8"}
	}
	m.b.WriteString(fmt.Sprintf("%%%s = type { %s }\n", 名, strings.Join(部, ", ")))
}

func (m *模块) 新块() string {
	m.n++
	return fmt.Sprintf("b%d", m.n)
}

func (m *模块) 新串(s string) string {
	if 名, ok := m.串[s]; ok {
		return 名
	}
	名 := fmt.Sprintf("@.s%d", len(m.串序))
	m.串[s] = 名
	m.串内容[名] = s
	m.串序 = append(m.串序, 名)
	return 名
}

// 发函数 生成一个 LLVM 函数定义。
func (m *模块) 发函数(f *函数) (string, error) {
	结果 := m.ll(f.结果)
	参 := []string{}
	参名 := []string{}
	for i, p := range f.参数 {
		名 := fmt.Sprintf("%%p%d", i)
		参 = append(参, m.ll(p.类型)+" "+名)
		参名 = append(参名, 名)
	}
	c := &上下文{模: m, 函: f, 变量: map[string]*变量{}, 寄存器: map[string]string{}, 当前: "entry"}
	c.写(fmt.Sprintf("define %s @%s(%s) {\n", 结果, f.名, strings.Join(参, ", ")))
	c.写("entry:\n")
	// 参数落到 alloca，后续 load/store 统一
	for i, p := range f.参数 {
		槽 := fmt.Sprintf("%%v%d", i)
		c.入口 = append(c.入口, fmt.Sprintf("  %s = alloca %s\n", 槽, m.ll(p.类型)))
		c.入口 = append(c.入口, fmt.Sprintf("  store %s %s, %s* %s\n", m.ll(p.类型), 参名[i], m.ll(p.类型), 槽))
		c.变量[p.名] = &变量{槽: 槽, 类型: m.ll(p.类型), 言: p.类型}
	}
	// 先扫描全部 let，把槽位一次性在入口分配（循环体里的 let 每轮复用同一槽位）
	c.扫槽(f.体)
	for _, 行 := range c.入口 {
		c.写(行)
	}
	if err := c.发体(f.体); err != nil {
		return "", err
	}
	if !c.已终 {
		if 结果 == "void" {
			c.写("  ret void\n")
		} else if 结果 == "i1" {
			c.写("  ret i1 0\n")
		} else if 结果 == "i8*" {
			c.写("  ret i8* null\n")
		} else if 结果 == "double" {
			c.写("  ret double 0.0\n")
		} else {
			c.写(fmt.Sprintf("  ret %s 0\n", 结果))
		}
	}
	c.写("}\n\n")
	var b strings.Builder
	b.WriteString(c.出.String())
	return b.String(), nil
}

func (c *上下文) 写(s string) { c.出.WriteString(s) }

func (c *上下文) 变量名(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '.' || ch == '$' || ch == '-' {
			b.WriteByte(ch)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// 扫槽 深度优先收集 let 声明的名字，入口统一 alloca。
func (c *上下文) 扫槽(n *sir.Node) {
	if n == nil {
		return
	}
	if len(n.List) > 0 && n.List[0].Atom == "let" && len(n.List) >= 4 {
		名 := n.List[1].Atom
		if _, ok := c.变量[名]; !ok {
			t := 类型串(n.List[2])
			槽 := fmt.Sprintf("%%l%d", len(c.入口))
			c.入口 = append(c.入口, fmt.Sprintf("  %s = alloca %s\n", 槽, c.模.槽类型(t)))
			c.变量[名] = &变量{槽: 槽, 类型: c.模.槽类型(t), 言: t}
		}
	}
	for _, 子 := range n.List {
		if len(子.List) > 0 {
			c.扫槽(子)
		}
	}
}

func (c *上下文) 发体(n *sir.Node) error {
	if n == nil {
		return nil
	}
	for _, 句 := range n.List {
		if 句.Atom != "" || len(句.List) == 0 {
			continue
		}
		if err := c.发语句(句); err != nil {
			return err
		}
	}
	return nil
}

func (c *上下文) 发语句(n *sir.Node) error {
	if n.Atom != "" || len(n.List) == 0 {
		return nil
	}
	switch 头 := n.List[0].Atom; 头 {
	case "let":
		return c.发let(n)
	case "set":
		return c.发set(n)
	case "set-index":
		return c.发setIndex(n)
	case "index":
		// 输出段中的索引表达式：求值后打印（如「甲的第1项」）
		if len(n.List) >= 3 {
			val, err := c.发下标(n)
			if err != nil {
				return err
			}
			// 直接打印整数结果（列表元素类型为 Int64）
			格式 := c.模.新串("%lld\n")
			指针 := fmt.Sprintf("%%f%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = getelementptr inbounds [4 x i8], [4 x i8]* %s, i64 0, i64 0\n", 指针, 格式))
			c.写(fmt.Sprintf("  call i32 (i8*, ...) @printf(i8* %s, i64 %s)\n", 指针, c.转(val, "i64")))
		}
		return nil
	case "if":
		return c.发if(n)
	case "loop":
		return c.发loop(n)
	case "break":
		if len(c.循环) == 0 {
			return fmt.Errorf("循环外出现 break")
		}
		c.写(fmt.Sprintf("  br label %%%s\n", c.循环[len(c.循环)-1].结束))
		c.已终 = true
		return nil
	case "continue":
		if len(c.循环) == 0 {
			return fmt.Errorf("循环外出现 continue")
		}
		c.写(fmt.Sprintf("  br label %%%s\n", c.循环[len(c.循环)-1].条件))
		c.已终 = true
		return nil
	case "return":
		v, err := c.发表达式(n.List[1])
		if err != nil {
			return err
		}
		目标 := c.模.ll(c.函.结果)
		vv := c.转(v, 目标)
		if 目标 == "void" {
			c.写("  ret void\n")
		} else {
			c.写(fmt.Sprintf("  ret %s %s\n", 目标, vv))
		}
		c.已终 = true
		return nil
	case "return-unit":
		c.写("  ret void\n")
		c.已终 = true
		return nil
	case "throw":
		if len(n.List) >= 2 {
			v, err := c.发表达式(n.List[1])
			if err != nil {
				return err
			}
			c.写(fmt.Sprintf("  call void @serica_panic(i8* %s)\n", c.转(v, "i8*")))
			c.写("  unreachable\n")
		}
		c.已终 = true
		return nil
	case "call":
		_, err := c.发调用(n, false)
		return err
	case "print":
		return c.发打印(n)
	case "try":
		// 正常路径：只发 body；catch/finally 留给 M4 后续（TODO R-SER-54）
		if b := 找子句(n, "body"); b != nil {
			return c.发体(b)
		}
		return nil
	case "parallel":
		if b := 找子句(n, "body"); b != nil {
			return c.发体(b)
		}
		return nil
	case "lock", "unlock":
		return nil
	case "atomic-加", "atomic-换":
		return c.发原子(n)
	case "chan-send", "chan-receive":
		return fmt.Errorf("通道操作要等 M6 运行时（T-M4-04 只留接口）")
	case "match":
		return c.发匹配(n)
	}
	return nil
}

func (c *上下文) 发let(n *sir.Node) error {
	if len(n.List) < 4 {
		return nil
	}
	名 := n.List[1].Atom
	v, err := c.发表达式(n.List[3])
	if err != nil {
		return err
	}
	变, ok := c.变量[名]
	if !ok {
		return fmt.Errorf("let 未预分配槽位：%s", 名)
	}
	// 列表字面量等可能与声明类型不完全一致，按声明类型转换
	vv := c.转(v, 变.类型)
	if 变.类型 == "void" {
		return nil
	}
	c.写(fmt.Sprintf("  store %s %s, %s* %s\n", 变.类型, vv, 变.类型, 变.槽))
	return nil
}

func (c *上下文) 发set(n *sir.Node) error {
	if len(n.List) < 3 {
		return nil
	}
	名 := n.List[1].Atom
	变, ok := c.变量[名]
	if !ok {
		if g, 是全局 := c.模.全局[名]; 是全局 {
			变 = &变量{槽: "@g_" + 名, 类型: c.模.槽类型(g.类型), 言: g.类型}
			c.变量[名] = 变
		}
	}
	if !ok {
		if 变 == nil {
			return fmt.Errorf("赋值目标未声明：%s", 名)
		}
	}
	v, err := c.发表达式(n.List[2])
	if err != nil {
		return err
	}
	c.写(fmt.Sprintf("  store %s %s, %s* %s\n", 变.类型, c.转(v, 变.类型), 变.类型, 变.槽))
	return nil
}

func (c *上下文) 发setIndex(n *sir.Node) error {
	if len(n.List) < 4 {
		return nil
	}
	名 := n.List[1].Atom
	变, ok := c.变量[名]
	if !ok {
		if g, 是全局 := c.模.全局[名]; 是全局 {
			变 = &变量{槽: "@g_" + 名, 类型: c.模.槽类型(g.类型), 言: g.类型}
			c.变量[名] = 变
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("下标赋值目标未声明：%s", 名)
	}
	// 只有列表（i8*）有运行时；其它先按整数数组处理
	idx, err := c.发表达式(n.List[2])
	if err != nil {
		return err
	}
	val, err := c.发表达式(n.List[3])
	if err != nil {
		return err
	}
	// 全局列表存的是 i8* 指针，取用前必须先 load；局部变量槽本身就是指针值
	表 := 变.槽
	if strings.HasPrefix(表, "@g_") {
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = load i8*, i8** %s\n", 值, 表))
		表 = 值
	}
	c.写(fmt.Sprintf("  call void @serica_list_set(i8* %s, i64 %s, i64 %s)\n",
		表, c.转(idx, "i64"), c.转(val, "i64")))
	return nil
}

func (c *上下文) 发if(n *sir.Node) error {
	if len(n.List) < 2 {
		return nil
	}
	cond, err := c.发表达式(n.List[1])
	if err != nil {
		return err
	}
	真 := c.模.新块()
	假 := c.模.新块()
	汇 := c.模.新块()
	c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", c.布尔(cond), 真, 假))
	c.写(真 + ":\n")
	c.已终 = false
	if t := 找子句(n, "then"); t != nil {
		if err := c.发体(t); err != nil {
			return err
		}
	}
	then终 := c.已终
	if !then终 {
		c.写(fmt.Sprintf("  br label %%%s\n", 汇))
	}
	c.写(假 + ":\n")
	c.已终 = false
	if e := 找子句(n, "else"); e != nil {
		if err := c.发体(e); err != nil {
			return err
		}
	}
	else终 := c.已终
	if !else终 {
		c.写(fmt.Sprintf("  br label %%%s\n", 汇))
	}
	c.写(汇 + ":\n")
	if then终 && else终 {
		c.写("  unreachable\n")
	}
	c.已终 = then终 && else终
	return nil
}

func (c *上下文) 发loop(n *sir.Node) error {
	条件块 := c.模.新块()
	体块 := c.模.新块()
	结束块 := c.模.新块()
	c.写(fmt.Sprintf("  br label %%%s\n", 条件块))
	c.写(条件块 + ":\n")
	var condV string
	if len(n.List) >= 2 {
		v, err := c.发表达式(n.List[1])
		if err != nil {
			return err
		}
		condV = c.布尔(v)
	} else {
		condV = "1"
	}
	c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", condV, 体块, 结束块))
	c.写(体块 + ":\n")
	c.循环 = append(c.循环, 循环帧{条件: 条件块, 结束: 结束块})
	defer func() { c.循环 = c.循环[:len(c.循环)-1] }()
	c.已终 = false
	if b := 找子句(n, "body"); b != nil {
		if err := c.发体(b); err != nil {
			return err
		}
	}
	if !c.已终 {
		c.写(fmt.Sprintf("  br label %%%s\n", 条件块))
	}
	c.写(结束块 + ":\n")
	c.已终 = false
	return nil
}

func (c *上下文) 发原子(n *sir.Node) error {
	if len(n.List) < 3 {
		return nil
	}
	名 := n.List[1].Atom
	变, ok := c.变量[名]
	if !ok {
		if g, 是全局 := c.模.全局[名]; 是全局 {
			变 = &变量{槽: "@g_" + 名, 类型: c.模.槽类型(g.类型), 言: g.类型}
			c.变量[名] = 变
		} else {
			return fmt.Errorf("原子操作目标未声明：%s", 名)
		}
	}
	旧 := fmt.Sprintf("%%a%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = load %s, %s* %s\n", 旧, 变.类型, 变.类型, 变.槽))
	v, err := c.发表达式(n.List[2])
	if err != nil {
		return err
	}
	新 := fmt.Sprintf("%%a%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = add %s %s, %s\n", 新, 变.类型, 旧, c.转(v, 变.类型)))
	c.写(fmt.Sprintf("  store %s %s, %s* %s\n", 变.类型, 新, 变.类型, 变.槽))
	return nil
}

func (c *上下文) 发匹配(n *sir.Node) error {
	if len(n.List) < 2 {
		return nil
	}
	主, err := c.发表达式(n.List[1])
	if err != nil {
		return err
	}
	结束 := c.模.新块()
	文本 := c.言类型(n.List[1]) == "Text"
	for _, 子 := range n.List[2:] {
		if 子.Atom != "" || len(子.List) == 0 {
			continue
		}
		switch 子.List[0].Atom {
		case "case":
			if len(子.List) < 2 {
				continue
			}
			目标块 := c.模.新块()
			下一 := c.模.新块()
			模值, err := c.发表达式(子.List[1])
			if err != nil {
				return err
			}
			var 比 string
			if 文本 {
				比 = fmt.Sprintf("%%m%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = call i64 @serica_text_eq(i8* %s, i8* %s)\n", 比, 主, 模值))
				c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", c.trunc(比), 目标块, 下一))
			} else {
				比 = fmt.Sprintf("%%m%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = icmp eq i64 %s, %s\n", 比, 主, 模值))
				c.写(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", 比, 目标块, 下一))
			}
			c.写(目标块 + ":\n")
			c.已终 = false
			if b := 找子句(子, "body"); b != nil {
				if err := c.发体(b); err != nil {
					return err
				}
			}
			if !c.已终 {
				c.写(fmt.Sprintf("  br label %%%s\n", 结束))
			}
			c.写(下一 + ":\n")
			c.已终 = false
		}
	}
	if e := 找子句(n, "else"); e != nil {
		if err := c.发体(e); err != nil {
			return err
		}
	}
	if !c.已终 {
		c.写(fmt.Sprintf("  br label %%%s\n", 结束))
	}
	c.写(结束 + ":\n")
	c.已终 = false
	return nil
}

func (c *上下文) 发打印(n *sir.Node) error {
	for _, 参 := range n.List[1:] {
		v, err := c.发表达式(参)
		if err != nil {
			return err
		}
		if c.言类型(参) == "Text" {
			c.写(fmt.Sprintf("  call void @serica_text_print(i8* %s)\n", c.转(v, "i8*")))
			c.写("  call i32 @putchar(i32 10)\n")
		} else {
			格式 := c.模.新串("%lld\n")
			指针 := fmt.Sprintf("%%f%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = getelementptr inbounds [4 x i8], [4 x i8]* %s, i64 0, i64 0\n", 指针, 格式))
			c.写(fmt.Sprintf("  call i32 (i8*, ...) @printf(i8* %s, i64 %s)\n", 指针, c.转(v, "i64")))
		}
	}
	return nil
}

// —— 表达式 ——

// 发表达式 返回寄存器/常量文本，类型由 言类型 推断。
func (c *上下文) 发表达式(n *sir.Node) (string, error) {
	if n == nil {
		return "0", nil
	}
	if n.Str {
		串 := c.模.新串(n.Atom)
		if true {
			指针 := fmt.Sprintf("%%s%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = getelementptr inbounds [%d x i8], [%d x i8]* %s, i64 0, i64 0\n",
				指针, len(n.Atom)+1, len(n.Atom)+1, 串))
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from(i8* %s)\n", 值, 指针))
			c.寄存器[值] = "i8*"
			return 值, nil
		}
	}
	if n.Atom != "" {
		if 是整数(n.Atom) {
			return n.Atom, nil
		}
		if _, err := strconv.ParseFloat(n.Atom, 64); err == nil {
			return n.Atom, nil
		}
		if n.Atom == "true" {
			return "1", nil
		}
		if n.Atom == "false" {
			return "0", nil
		}
		if 变, ok := c.变量[n.Atom]; ok {
			if 变.类型 == "void" {
				return "0", nil
			}
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = load %s, %s* %s\n", 值, 变.类型, 变.类型, 变.槽))
			c.寄存器[值] = 变.类型
			return 值, nil
		}
		if g, ok := c.模.全局[n.Atom]; ok {
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = load %s, %s* @g_%s\n", 值, c.模.槽类型(g.类型), c.模.槽类型(g.类型), n.Atom))
			c.寄存器[值] = c.模.槽类型(g.类型)
			return 值, nil
		}
		if _, ok := c.模.记录[n.Atom]; ok {
			return "null", nil
		}
		return "0", nil
	}
	if len(n.List) == 0 {
		return "0", nil
	}
	switch 头 := n.List[0].Atom; 头 {
	case "binary":
		return c.发二元(n)
	case "unary":
		return c.发一元(n)
	case "call":
		return c.发调用(n, true)
	case "index":
		return c.发下标(n)
	case "field":
		return c.发字段(n)
	case "list-literal":
		表 := c.模.新块() // 只借计数器生成唯一名
		_ = 表
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i8* @serica_list_new(i64 %d)\n", 值, maxInt(4, len(n.List)-1)))
		for _, 元 := range n.List[1:] {
			v, err := c.发表达式(元)
			if err != nil {
				return "", err
			}
			c.写(fmt.Sprintf("  call void @serica_list_append(i8* %s, i64 %s)\n", 值, c.转(v, "i64")))
		}
		return 值, nil
	case "array-literal":
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i8* @serica_list_new(i64 4)\n", 值))
		return 值, nil
	case "collection":
		return c.发集合(n)
	case "zero":
		t := ""
		if len(n.List) >= 2 {
			t = 类型串(n.List[1])
		}
		return c.零值(t), nil
	case "cast":
		return c.发转换(n)
	case "paren":
		if len(n.List) >= 2 {
			return c.发表达式(n.List[1])
		}
	case "enum-member":
		if len(n.List) >= 2 {
			return "0", nil
		}
	case "labeled":
		if len(n.List) >= 2 {
			return c.发表达式(n.List[len(n.List)-1])
		}
	case "address":
		if len(n.List) >= 2 {
			if id := n.List[1]; id.Atom != "" {
				if 变, ok := c.变量[id.Atom]; ok {
					return 变.槽, nil
				}
			}
		}
	case "deref":
		if len(n.List) >= 2 {
			return c.发表达式(n.List[1])
		}
	case "alloc":
		if len(n.List) >= 2 {
			t := c.模.ll(类型串(n.List[1]))
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_gc_alloc(i64 8)\n", 值))
			_ = t
			return 值, nil
		}
	}
	return "0", nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func 是整数(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[0] == '-' {
		i = 1
	}
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (c *上下文) 零值(t string) string {
	if t == "Text" || t == "文本" {
		return c.空文本()
	}
	if strings.HasPrefix(t, "(list") || strings.HasPrefix(t, "(array") {
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i8* @serica_list_new(i64 4)\n", 值))
		return 值
	}
	switch c.模.ll(t) {
	case "i64":
		return "0"
	case "double":
		return "0.0"
	case "i1":
		return "0"
	case "i8*":
		return c.空文本()
	}
	if _, ok := c.模.记录[t]; ok {
		return "null"
	}
	return "0"
}

// 空文本 生成一个空的 Text 常量（"" 的运行时表示）。
func (c *上下文) 空文本() string {
	串 := c.模.新串("")
	指针 := fmt.Sprintf("%%s%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = getelementptr inbounds [1 x i8], [1 x i8]* %s, i64 0, i64 0\n", 指针, 串))
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = call i8* @serica_text_from(i8* %s)\n", 值, 指针))
	c.寄存器[值] = "i8*"
	return 值
}

// 言类型 给出表达式的 Serica 类型（Text/Float64/Bool/Int64/记录名）。
func (c *上下文) 言类型(n *sir.Node) string {
	if n == nil {
		return "Int64"
	}
	if n.Atom != "" {
		if n.Str {
			return "Text"
		}
		if 是整数(n.Atom) {
			return "Int64"
		}
		if _, err := strconv.ParseFloat(n.Atom, 64); err == nil {
			return "Float64"
		}
		if n.Atom == "true" || n.Atom == "false" {
			return "Bool"
		}
		if 变, ok := c.变量[n.Atom]; ok {
			return 变.言
		}
		if g, ok := c.模.全局[n.Atom]; ok {
			return g.类型
		}
		if _, ok := c.模.记录[n.Atom]; ok {
			return n.Atom
		}
		return "Int64"
	}
	if len(n.List) == 0 {
		return "Int64"
	}
	switch 头 := n.List[0].Atom; 头 {
	case "binary":
		if len(n.List) >= 4 {
			op := n.List[1].Atom
			switch op {
			case "eq", "ne", "gt", "lt", "le", "ge", "and", "or":
				return "Bool"
			case "concat":
				return "Text"
			}
			左 := c.言类型(n.List[2])
			右 := c.言类型(n.List[3])
			if 左 == "Text" || 右 == "Text" {
				return "Text"
			}
			if 左 == "Float64" || 右 == "Float64" {
				return "Float64"
			}
			if 左 == "Bool" || 右 == "Bool" {
				return "Bool"
			}
			return "Int64"
		}
	case "unary":
		if len(n.List) >= 3 {
			if n.List[1].Atom == "not" {
				return "Bool"
			}
			return c.言类型(n.List[2])
		}
	case "collection":
		switch n.List[1].Atom {
		case "len-text", "len-list":
			return "Int64"
		case "concat":
			return "Text"
		case "slice":
			return "Text"
		}
	case "list-literal":
		return "(list Int64)"
	case "call":
		return c.调用类型(n)
	case "index":
		return "Int64"
	case "field":
		if len(n.List) >= 3 {
			基 := c.言类型(n.List[1])
			if f, ok := c.模.记录[基]; ok {
				for _, 字 := range f {
					if 字.名 == n.List[2].Atom {
						return 字.类型
					}
				}
			}
		}
	case "zero":
		if len(n.List) >= 2 {
			return 类型串(n.List[1])
		}
	case "cast":
		// (cast 值 目标类型)：类型看第三个元素，不是被转换的值
		if len(n.List) >= 3 {
			return 类型串(n.List[2])
		}
	case "paren":
		if len(n.List) >= 2 {
			return c.言类型(n.List[1])
		}
	case "labeled":
		if len(n.List) >= 2 {
			return c.言类型(n.List[len(n.List)-1])
		}
	}
	return "Int64"
}

// 调用类型 按函数/通用/记录/内置签名给出结果类型。
func (c *上下文) 调用类型(n *sir.Node) string {
	if len(n.List) < 2 {
		return "Int64"
	}
	名 := n.List[1].Atom
	if _, ok := c.模.记录[名]; ok {
		return 名
	}
	if f, ok := c.模.函数[名]; ok {
		return f.结果
	}
	if f, ok := c.模.通用[名]; ok {
		if f.类型参数[f.结果] {
			// 单态化：按第一个类型参数位置的实参定型
			for i, p := range f.参数 {
				if f.类型参数[p.类型] && i+2 < len(n.List) {
					return c.言类型(n.List[i+2])
				}
			}
			return "Int64"
		}
		return f.结果
	}
	switch 名 {
	case "截取", "jie_qu":
		return "Text"
	case "字数", "len_text", "wo_zi_shu":
		return "Int64"
	case "连接", "lian_jie":
		return "Text"
	case "文本化", "wen_ben_u5316", "转换文本":
		return "Text"
	case "字符", "zi_fu":
		return "Text"
	case "项数", "xiang_shu":
		return "Int64"
	}
	return "Int64"
}

func (c *上下文) trunc(reg string) string {
	if !strings.HasPrefix(reg, "%") {
		return reg
	}
	if c.寄存器[reg] == "i1" {
		return reg
	}
	值 := fmt.Sprintf("%%c%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = trunc i64 %s to i1\n", 值, reg))
	return 值
}

func (c *上下文) 布尔(v string) string {
	if v == "1" || v == "0" || v == "true" || v == "false" {
		if v == "true" {
			return "1"
		}
		if v == "false" {
			return "0"
		}
		return v
	}
	return v
}

// 转 在需要时做整数/浮点/文本指针之间的位转换。
func (c *上下文) 转(v, 目标 string) string {
	if 目标 == "" || 目标 == "void" {
		return v
	}
	if 目标 == "double" {
		if c.寄存器[v] == "double" {
			return v
		}
	}
	if 目标 == "double" && !strings.Contains(v, ".") {
		if 是整数(v) {
			return v + ".0"
		}
		值 := fmt.Sprintf("%%d%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = sitofp i64 %s to double\n", 值, v))
		return 值
	}
	if 目标 == "i1" {
		if v == "0" || v == "1" {
			return v
		}
		if c.寄存器[v] == "i1" {
			return v
		}
		return c.trunc(v)
	}
	if 目标 == "i64" && c.寄存器[v] == "i1" {
		值 := fmt.Sprintf("%%z%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = zext i1 %s to i64\n", 值, v))
		return 值
	}
	return v
}

func (c *上下文) 发二元(n *sir.Node) (string, error) {
	if len(n.List) < 4 {
		return "0", nil
	}
	op := n.List[1].Atom
	左, err := c.发表达式(n.List[2])
	if err != nil {
		return "", err
	}
	右, err := c.发表达式(n.List[3])
	if err != nil {
		return "", err
	}
	左言 := c.言类型(n.List[2])
	右言 := c.言类型(n.List[3])
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++

	浮点 := 左言 == "Float64" || 右言 == "Float64"
	转浮 := func(s string, 已浮 bool) string {
		if 已浮 {
			return s
		}
		if 是整数(s) {
			return s + ".0"
		}
		值 := fmt.Sprintf("%%d%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = sitofp i64 %s to double\n", 值, s))
		return 值
	}
	if 左言 == "Text" || 右言 == "Text" || op == "concat" {
		switch op {
		case "concat":
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_concat(i8* %s, i8* %s)\n", 值, 左, 右))
			c.寄存器[值] = "i8*"
			return 值, nil
		case "eq", "ne":
			c.写(fmt.Sprintf("  %s = call i64 @serica_text_eq(i8* %s, i8* %s)\n", 值, 左, 右))
			if op == "eq" {
				return c.trunc(值), nil
			}
			反 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = icmp eq i64 %s, 0\n", 反, 值))
			return 反, nil
		}
	}

	switch op {
	case "add", "sub", "mul", "div", "mod", "shl", "shr", "and_bits", "or_bits", "xor_bits",
		"按位与", "按位或", "按位异或":
		if 浮点 && (op == "add" || op == "sub" || op == "mul" || op == "div") {
			a, b := 转浮(左, 左言 == "Float64"), 转浮(右, 右言 == "Float64")
			指令 := map[string]string{"add": "fadd", "sub": "fsub", "mul": "fmul", "div": "fdiv"}[op]
			c.写(fmt.Sprintf("  %s = %s double %s, %s\n", 值, 指令, a, b))
			c.寄存器[值] = "double"
			return 值, nil
		}
		指令 := map[string]string{
			"add": "add", "sub": "sub", "mul": "mul", "div": "sdiv", "mod": "srem",
			"shl": "shl", "shr": "ashr", "and_bits": "and", "按位与": "and",
			"or_bits": "or", "按位或": "or", "xor_bits": "xor", "按位异或": "xor",
		}[op]
		if 指令 == "" {
			指令 = op
		}
		if 替换, ok := map[string]string{"band": "and", "bor": "or", "bxor": "xor"}[指令]; ok {
			指令 = 替换
		}
		if 指令 == "" {
			指令 = "add"
		}
		c.写(fmt.Sprintf("  %s = %s i64 %s, %s\n", 值, 指令, 左, 右))
		c.寄存器[值] = "i64"
		return 值, nil
	case "eq", "ne", "gt", "lt", "ge", "le", "大于", "小于":
		指令 := map[string]string{"eq": "eq", "ne": "ne", "gt": "sgt", "lt": "slt",
			"ge": "sge", "le": "sle", "大于": "sgt", "小于": "slt"}[op]
		if 指令 == "" {
			// 语言层的比较词可能以中文出现在 .sir 里
			switch op {
			case "等于":
				指令 = "eq"
			case "不等于":
				指令 = "ne"
			case "大于":
				指令 = "sgt"
			case "小于":
				指令 = "slt"
			case "不小于":
				指令 = "sge"
			case "不大于":
				指令 = "sle"
			default:
				指令 = "eq"
			}
		}
		if 浮点 {
			f := map[string]string{"eq": "oeq", "ne": "one", "sgt": "ogt", "slt": "olt", "sge": "oge", "sle": "ole"}[指令]
			c.写(fmt.Sprintf("  %s = fcmp %s double %s, %s\n", 值, f, 转浮(左, 左言 == "Float64"), 转浮(右, 右言 == "Float64")))
			return 值, nil
		}
		c.写(fmt.Sprintf("  %s = icmp %s i64 %s, %s\n", 值, 指令, 左, 右))
		c.寄存器[值] = "i1"
		return 值, nil
	case "and":
		c.写(fmt.Sprintf("  %s = and i1 %s, %s\n", 值, c.布尔(左), c.布尔(右)))
		return 值, nil
	case "or":
		c.写(fmt.Sprintf("  %s = or i1 %s, %s\n", 值, c.布尔(左), c.布尔(右)))
		return 值, nil
	}
	c.写(fmt.Sprintf("  %s = add i64 %s, %s\n", 值, 左, 右))
	c.寄存器[值] = "i64"
	return 值, nil
}

func (c *上下文) 发一元(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	op := n.List[1].Atom
	v, err := c.发表达式(n.List[2])
	if err != nil {
		return "", err
	}
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	switch op {
	case "not", "取反", "不是":
		c.写(fmt.Sprintf("  %s = xor i1 %s, 1\n", 值, c.布尔(v)))
		return 值, nil
	case "neg", "负":
		c.写(fmt.Sprintf("  %s = sub i64 0, %s\n", 值, v))
		return 值, nil
	}
	return v, nil
}

func (c *上下文) 发集合(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	op := n.List[1].Atom
	switch op {
	case "len-text", "len_text", "字数":
		v, err := c.发表达式(n.List[2])
		if err != nil {
			return "", err
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i64 @serica_text_len(i8* %s)\n", 值, v))
		return 值, nil
	case "len-list", "项数":
		v, err := c.发表达式(n.List[2])
		if err != nil {
			return "", err
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i64 @serica_list_len(i8* %s)\n", 值, v))
		return 值, nil
	case "slice", "截取":
		if len(n.List) < 5 {
			return "0", nil
		}
		a, err := c.发表达式(n.List[2])
		if err != nil {
			return "", err
		}
		起, err := c.发表达式(n.List[3])
		if err != nil {
			return "", err
		}
		止, err := c.发表达式(n.List[4])
		if err != nil {
			return "", err
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call i8* @serica_text_slice(i8* %s, i64 %s, i64 %s)\n", 值, a, 起, 止))
		return 值, nil
	}
	return "0", nil
}

func (c *上下文) 发下标(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	表, err := c.发表达式(n.List[1])
	if err != nil {
		return "", err
	}
	idx, err := c.发表达式(n.List[2])
	if err != nil {
		return "", err
	}
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = call i64 @serica_list_get(i8* %s, i64 %s)\n", 值, 表, idx))
	return 值, nil
}

func (c *上下文) 发字段(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	基 := c.言类型(n.List[1])
	表, ok := c.模.记录[基]
	if !ok {
		return "0", nil
	}
	序 := -1
	for i, f := range 表 {
		if f.名 == n.List[2].Atom {
			序 = i
			break
		}
	}
	if 序 < 0 {
		return "0", nil
	}
	指针, err := c.发表达式(n.List[1])
	if err != nil {
		return "", err
	}
	值 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	字段类型 := c.模.ll(表[序].类型)
	c.写(fmt.Sprintf("  %s = getelementptr inbounds %%%s, %%%s* %s, i32 0, i32 %d\n",
		值, 基, 基, 指针, 序))
	载 := fmt.Sprintf("%%t%d", c.模.n)
	c.模.n++
	c.写(fmt.Sprintf("  %s = load %s, %s* %s\n", 载, 字段类型, 字段类型, 值))
	c.寄存器[载] = 字段类型
	return 载, nil
}

// 发调用 处理内置集合操作、记录构造与普通函数调用。
func (c *上下文) 发调用(n *sir.Node, 要值 bool) (string, error) {
	if len(n.List) < 2 {
		return "0", nil
	}
	名 := n.List[1].Atom
	实参 := n.List[2:]

	switch 名 {
	case "字符", "zi_fu":
		if len(实参) >= 1 {
			v, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			if c.言类型(实参[0]) == "Text" || c.寄存器[v] == "i8*" {
				return v, nil
			}
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_char(i64 %s)\n", 值, c.转(v, "i64")))
			c.寄存器[值] = "i8*"
			return 值, nil
		}
		return "0", nil
	case "文本化", "wen_ben_u5316", "zhuan_huan_wen_ben", "转换文本":
		if len(实参) >= 1 {
			v, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			if c.言类型(实参[0]) == "Text" || c.寄存器[v] == "i8*" {
				return v, nil
			}
			if c.寄存器[v] == "double" || c.言类型(实参[0]) == "Float64" {
				值 := fmt.Sprintf("%%t%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_f64(double %s)\n", 值, c.转(v, "double")))
				c.寄存器[值] = "i8*"
				return 值, nil
			}
			if c.寄存器[v] == "i1" || c.言类型(实参[0]) == "Bool" {
				值 := fmt.Sprintf("%%t%d", c.模.n)
				c.模.n++
				c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_bool(i64 %s)\n", 值, c.转(v, "i64")))
				c.寄存器[值] = "i8*"
				return 值, nil
			}
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_int(i64 %s)\n", 值, c.转(v, "i64")))
			c.寄存器[值] = "i8*"
			return 值, nil
		}
		return "0", nil
	case "连接", "lian_jie":
		if len(实参) >= 2 {
			左, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			右, err := c.发表达式(实参[1])
			if err != nil {
				return "", err
			}
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_concat(i8* %s, i8* %s)\n", 值, 左, 右))
			c.寄存器[值] = "i8*"
			return 值, nil
		}
		return "0", nil
	case "字数", "len_text", "zi_shu":
		if len(实参) >= 1 {
			v, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i64 @serica_text_len(i8* %s)\n", 值, v))
			c.寄存器[值] = "i64"
			return 值, nil
		}
		return "0", nil
	case "追加", "zhui_jia", "append":
		if len(实参) >= 2 {
			表, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			值, err := c.发表达式(实参[1])
			if err != nil {
				return "", err
			}
			c.写(fmt.Sprintf("  call void @serica_list_append(i8* %s, i64 %s)\n", 表, c.转(值, "i64")))
		}
		return "0", nil
	case "删除", "shan_chu", "remove":
		if len(实参) >= 2 {
			表, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			值, err := c.发表达式(实参[1])
			if err != nil {
				return "", err
			}
			c.写(fmt.Sprintf("  call void @serica_list_remove(i8* %s, i64 %s)\n", 表, c.转(值, "i64")))
		}
		return "0", nil
	case "插入", "cha_ru", "insert":
		if len(实参) >= 3 {
			表, err := c.发表达式(实参[0])
			if err != nil {
				return "", err
			}
			位, err := c.发表达式(实参[1])
			if err != nil {
				return "", err
			}
			值, err := c.发表达式(实参[2])
			if err != nil {
				return "", err
			}
			c.写(fmt.Sprintf("  call void @serica_list_insert(i8* %s, i64 %s, i64 %s)\n", 表, 位, 值))
		}
		return "0", nil
	}

	// 记录构造：名字是已登记的类型
	if 表, ok := c.模.记录[名]; ok {
		槽 := fmt.Sprintf("%%r%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = alloca %%%s\n", 槽, 名))
		for _, 参 := range 实参 {
			if 参.Atom != "" || len(参.List) < 3 || 参.List[0].Atom != "labeled" {
				continue
			}
			字段名 := 参.List[1].Atom
			序 := -1
			for i, f := range 表 {
				if f.名 == 字段名 {
					序 = i
					break
				}
			}
			if 序 < 0 {
				continue
			}
			值, err := c.发表达式(参.List[2])
			if err != nil {
				return "", err
			}
			字段类型 := c.模.ll(表[序].类型)
			指针 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = getelementptr inbounds %%%s, %%%s* %s, i32 0, i32 %d\n",
				指针, 名, 名, 槽, 序))
			c.写(fmt.Sprintf("  store %s %s, %s* %s\n", 字段类型, c.转(值, 字段类型), 字段类型, 指针))
		}
		return 槽, nil
	}

	// 取大 这类通用函数：类型参数已擦成 i64
	if f, ok := c.模.通用[名]; ok {
		var 已发 []string
		for i, 参 := range 实参 {
			v, err := c.发表达式(参)
			if err != nil {
				return "", err
			}
			声明 := "i64"
			if i < len(f.参数) {
				声明 = c.模.ll(f.参数[i].类型)
			}
			已发 = append(已发, fmt.Sprintf("%s %s", 声明, c.转(v, 声明)))
		}
		结果 := c.模.ll(f.结果)
		if 结果 == "void" || !要值 {
			c.写(fmt.Sprintf("  call void @%s(%s)\n", 名, strings.Join(已发, ", ")))
			return "0", nil
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call %s @%s(%s)\n", 值, 结果, 名, strings.Join(已发, ", ")))
		c.寄存器[值] = 结果
		return 值, nil
	}

	if f, ok := c.模.函数[名]; ok {
		var 已发 []string
		for i, 参 := range 实参 {
			v, err := c.发表达式(参)
			if err != nil {
				return "", err
			}
			声明 := "i64"
			if i < len(f.参数) {
				声明 = c.模.ll(f.参数[i].类型)
			}
			已发 = append(已发, fmt.Sprintf("%s %s", 声明, c.转(v, 声明)))
		}
		结果 := c.模.ll(f.结果)
		if 结果 == "void" || !要值 {
			c.写(fmt.Sprintf("  call void @%s(%s)\n", 名, strings.Join(已发, ", ")))
			return "0", nil
		}
		值 := fmt.Sprintf("%%t%d", c.模.n)
		c.模.n++
		c.写(fmt.Sprintf("  %s = call %s @%s(%s)\n", 值, 结果, 名, strings.Join(已发, ", ")))
		c.寄存器[值] = 结果
		return 值, nil
	}

	// 内置函数名回退（名字层给的是拼音，这里两种都认）
	switch 名 {
	case "jie_qu":
		if len(实参) >= 3 {
			a, _ := c.发表达式(实参[0])
			起, _ := c.发表达式(实参[1])
			止, _ := c.发表达式(实参[2])
			值 := fmt.Sprintf("%%t%d", c.模.n)
			c.模.n++
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_slice(i8* %s, i64 %s, i64 %s)\n", 值, a, 起, 止))
			return 值, nil
		}
	}
	return "0", nil
}

// 发主函数 按例段生成可执行入口：逐例调用规则并打印结果。
func (m *模块) 发主函数() error {
	规则, ok := m.函数["rule"]
	if !ok {
		return fmt.Errorf("模块里没有规则函数 rule")
	}
	c := &上下文{模: m, 函: 规则, 变量: map[string]*变量{}, 寄存器: map[string]string{}, 当前: "entry"}
	m.b.WriteString("define i32 @main() {\n")
	m.b.WriteString("entry:\n")
	// 全局列表在入口分配：@g_x 声明成 i8* null，不分配的话追加/下标全是空操作
	for _, 名 := range m.全局序() {
		g := m.全局[名]
		if m.槽类型(g.类型) != "i8*" || !strings.Contains(g.类型, "list") {
			continue
		}
		句 := fmt.Sprintf("%%g%d", m.n)
		m.n++
		m.b.WriteString(fmt.Sprintf("  %s = call i8* @serica_list_new(i64 0)\n", 句))
		m.b.WriteString(fmt.Sprintf("  store i8* %s, i8** @g_%s\n", 句, 名))
	}
	结果 := m.ll(规则.结果)
	例子集 := m.例子
	if len(例子集) == 0 {
		// 没有例段的程序是「主程序」：按零参数调用一次并打印结果
		例子集 = [][]*sir.Node{nil}
	}
	for _, 例 := range 例子集 {
		值 := map[string]*sir.Node{}
		for _, 句 := range 例 {
			if 句.Atom == "" && len(句.List) >= 4 && 句.List[0].Atom == "let" {
				值[句.List[1].Atom] = 句.List[3]
			}
		}
		var 参 []string
		for _, p := range 规则.参数 {
			var v string
			var err error
			if 式, ok := 值[p.名]; ok {
				v, err = c.发表达式(式)
				if err != nil {
					return err
				}
			} else {
				v = c.零值(p.类型)
			}
			m.b.WriteString(c.出.String())
			c.出.Reset()
			参 = append(参, fmt.Sprintf("%s %s", m.ll(p.类型), c.转(v, m.ll(p.类型))))
		}
		调用 := ""
		if 结果 == "void" {
			m.b.WriteString(fmt.Sprintf("  call void @rule(%s)\n", strings.Join(参, ", ")))
		} else {
			调用 = fmt.Sprintf("%%m%d", m.n)
			m.n++
			m.b.WriteString(fmt.Sprintf("  %s = call %s @rule(%s)\n", 调用, 结果, strings.Join(参, ", ")))
		}
		m.发输出(结果, 调用, c)
	}
	m.b.WriteString("  ret i32 0\n}\n")
	return nil
}

// 发输出 把一次规则调用结果写到 stdout（整数一行、文本一行、真假写「真/假」）。
func (m *模块) 发输出(结果, 值 string, c *上下文) {
	switch 结果 {
	case "void":
		return
	case "i64":
		格式 := m.新串("%lld\n")
		指针 := fmt.Sprintf("%%p%d", m.n)
		m.n++
		m.b.WriteString(fmt.Sprintf("  %s = getelementptr inbounds [6 x i8], [6 x i8]* %s, i64 0, i64 0\n", 指针, 格式))
		m.b.WriteString(fmt.Sprintf("  call i32 (i8*, ...) @printf(i8* %s, i64 %s)\n", 指针, 值))
	case "double":
		格式 := m.新串("%g\n")
		指针 := fmt.Sprintf("%%p%d", m.n)
		m.n++
		m.b.WriteString(fmt.Sprintf("  %s = getelementptr inbounds [3 x i8], [3 x i8]* %s, i64 0, i64 0\n", 指针, 格式))
		m.b.WriteString(fmt.Sprintf("  call i32 (i8*, ...) @printf(i8* %s, double %s)\n", 指针, 值))
	case "i8*":
		m.b.WriteString(fmt.Sprintf("  call void @serica_text_print(i8* %s)\n", 值))
		m.b.WriteString("  call i32 @putchar(i32 10)\n")
	case "i1":
		真块 := fmt.Sprintf("p%d", m.n)
		m.n++
		假块 := fmt.Sprintf("p%d", m.n)
		m.n++
		汇 := fmt.Sprintf("p%d", m.n)
		m.n++
		m.b.WriteString(fmt.Sprintf("  br i1 %s, label %%%s, label %%%s\n", 值, 真块, 假块))
		m.b.WriteString(真块 + ":\n")
		真文 := m.新串("真")
		m.b.WriteString(fmt.Sprintf("  call i32 @serica_print_lit(i8* %s)\n", 真文))
		m.b.WriteString(fmt.Sprintf("  br label %%%s\n", 汇))
		m.b.WriteString(假块 + ":\n")
		假文 := m.新串("假")
		m.b.WriteString(fmt.Sprintf("  call i32 @serica_print_lit(i8* %s)\n", 假文))
		m.b.WriteString(fmt.Sprintf("  br label %%%s\n", 汇))
		m.b.WriteString(汇 + ":\n")
	}
}

// 发转换 处理 (cast 值 目标类型)：目前支持整数/小数/真假与文本互转。
func (c *上下文) 发转换(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	v, err := c.发表达式(n.List[1])
	if err != nil {
		return "", err
	}
	目 := c.模.ll(n.List[2].Atom)
	源 := c.寄存器[v]
	if 源 == "" {
		// 字面量不走寄存器：按字形判断，别把 3.9 当成 i64
		源 = "i64"
		if !是整数(v) {
			if _, err := strconv.ParseFloat(v, 64); err == nil {
				源 = "double"
			}
		}
	}
	if 目 == 源 {
		return v, nil
	}
	值 := fmt.Sprintf("%%c%d", c.模.n)
	c.模.n++
	switch 目 {
	case "i8*":
		switch 源 {
		case "i64":
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_i64(i64 %s)\n", 值, v))
		case "double":
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_f64(double %s)\n", 值, v))
		case "i1":
			扩 := c.转(v, "i64")
			c.写(fmt.Sprintf("  %s = call i8* @serica_text_from_i64(i64 %s)\n", 值, 扩))
		default:
			return "null", nil
		}
	case "i64":
		switch 源 {
		case "i8*":
			c.写(fmt.Sprintf("  %s = call i64 @serica_text_to_i64(i8* %s)\n", 值, v))
		case "double":
			c.写(fmt.Sprintf("  %s = fptosi double %s to i64\n", 值, v))
		case "i1":
			c.写(fmt.Sprintf("  %s = zext i1 %s to i64\n", 值, v))
		}
	case "double":
		switch 源 {
		case "i64":
			c.写(fmt.Sprintf("  %s = sitofp i64 %s to double\n", 值, v))
		case "i8*":
			c.写(fmt.Sprintf("  %s = call double @serica_text_to_f64(i8* %s)\n", 值, v))
		}
	case "i1":
		if 源 == "i64" {
			小 := c.trunc(v)
			c.寄存器[小] = "i1"
			return 小, nil
		}
	}
	c.寄存器[值] = 目
	return 值, nil
}
