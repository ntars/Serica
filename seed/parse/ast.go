package parse

import (
	"fmt"

	"serica/seed/diag"
)

// 错误信息
type Error struct {
	Line    int
	Column  int
	Message string
}

// Code 返回错误码（E2xxx 起，见 seed/diag 与手册 §5.4）。
func (e Error) Code() string { return diag.Lookup(e.Message) }

func (e Error) Error() string {
	码 := e.Code()
	if 码 == "" {
		码 = "E9xxx"
	}
	return "文件:" + fmt.Sprintf("%d:%d", e.Line, e.Column) + " [" + 码 + "] " + e.Message
}

// ===== AST 节点类型 =====

// 文章（顶层）
type Article struct {
	Name     string // 篇名
	Sections []Section
}

// 段（section）— 按手册 4.2，共 28 种标签
type Section interface {
	SectionKind() string
	At() (int, int)
}

// 导入段
type ImportSection struct {
	Span
	Name    string // 导入：
	Imports []ImportEntry
}

func (s *ImportSection) SectionKind() string { return "导入" }

type ImportEntry struct {
	Path string // 文本字面量（模块路径）
	As   string // 可选的别名（例：导入「math」例：m）
}

// 常数段
type ConstSection struct {
	Span
	Name    string // 常数：
	Entries []ConstEntry
}

func (s *ConstSection) SectionKind() string { return "常数" }

type ConstEntry struct {
	Name  string // 标识符
	Value Expr   // 表达式（必须是常量表达式）
}

// 类型段
type TypeSection struct {
	Span
	Name    string // 类型：
	Entries []TypeEntry
}

func (s *TypeSection) SectionKind() string { return "类型" }

type TypeEntry struct {
	Name        string   // 标识符（类型名）
	BaseType    string   // 基础类型名（整数、文本等）
	Constraints []string // 约束词（可比较、可复制等，可选）
}

// 记录段
type RecordSection struct {
	Span
	Name    string // 记录：
	Entries []RecordEntry
}

func (s *RecordSection) SectionKind() string { return "记录" }

type RecordEntry struct {
	Name   string // 标识符（记录名）
	Fields []RecordField
}

type RecordField struct {
	Name    string // 字段名（标识符）
	TypeRef string // 类型引用
}

// 枚举段
type EnumSection struct {
	Span
	Name    string // 枚举：
	Entries []EnumEntry
}

func (s *EnumSection) SectionKind() string { return "枚举" }

type EnumEntry struct {
	Name  string // 标识符（枚举成员名）
	Value int    // 整数值（可选，默认从 0 递增）
}

// 联合段
type UnionSection struct {
	Span
	Name    string // 联合：
	Entries []UnionEntry
}

func (s *UnionSection) SectionKind() string { return "联合" }

type UnionEntry struct {
	Name    string // 标识符（联合成员名）
	TypeRef string // 类型引用
}

// 输入段
type InputSection struct {
	Span
	Name   string // 输入：
	Params []InputParam
}

func (s *InputSection) SectionKind() string { return "输入" }

type InputParam struct {
	Name    string // 标识符（参数名）
	TypeRef string // 类型引用
}

// 设定段
type SetSection struct {
	Span
	Name    string // 设定：
	Entries []SetEntry
}

func (s *SetSection) SectionKind() string { return "设定" }

type SetEntry struct {
	Name    string // 标识符（变量名）
	TypeRef string // 类型引用
}

// 导出段
type ExportSection struct {
	Span
	Name  string   // 导出：
	Names []string // 标识符列表（导出的名称）
}

func (s *ExportSection) SectionKind() string { return "导出" }

// 锁段
type LockSection struct {
	Span
	Name  string   // 锁：
	Names []string // 标识符列表（加锁的变量名）
}

func (s *LockSection) SectionKind() string { return "锁" }

// 线程段
type ThreadSection struct {
	Span
	Name string // 线程：
	Body []Statement
}

func (s *ThreadSection) SectionKind() string { return "线程" }

// 通道段
type ChannelSection struct {
	Span
	Name     string // 通道名
	Capacity string // 〈容量〉：0 = 同步通道（§1.11.5）
	TypeRef  string // 元素类型；空表示由首次发送推断（§1.11.5）
}

func (s *ChannelSection) SectionKind() string { return "通道" }

// 函数段
type FunctionSection struct {
	Span
	Name       string // 函数：
	Params     []FuncParam
	ResultType string // 结果类型（可选）
	Body       []Statement
}

func (s *FunctionSection) SectionKind() string { return "函数" }

type FuncParam struct {
	Name    string // 标识符（参数名）
	TypeRef string // 类型引用
}

// 通用段（泛型函数）
type GenericSection struct {
	Span
	Name       string   // 通用：
	TypeParams []string // 类型参数列表
	// TypeConstraints 记录每个类型参数声明的约束词（可比较/可复制/可排序/可哈希）
	TypeConstraints map[string][]string
	Params          []FuncParam
	ResultType      string // 结果类型（可选）
	Body            []Statement
}

func (s *GenericSection) SectionKind() string { return "通用" }

// 规则段
type RuleSection struct {
	Span
	Name string // 规则：
	Body []Statement
}

func (s *RuleSection) SectionKind() string { return "规则" }

// 循环段
type LoopSection struct {
	Span
	Name      string // 循环：
	Condition Expr   // 只要条件（可选，「循环：只要…。」）
	Body      []Statement
}

func (s *LoopSection) SectionKind() string { return "循环" }

// 匹配段
type MatchSection struct {
	Span
	Name     string // 匹配：
	Subject  Expr   // 被匹配的表达式
	Cases    []MatchCase
	Fallback *OtherSection // 其他：分支（可选）
}

func (s *MatchSection) SectionKind() string { return "匹配" }

type MatchCase struct {
	Pattern Expr // 模式（值或标识符）
	Body    []Statement
}

// 情形段（匹配分支内的条件）
type CaseSection struct {
	Span
	Name string // 情形：
	Body []Statement
}

func (s *CaseSection) SectionKind() string { return "情形" }

// 其他段（匹配默认分支）
type OtherSection struct {
	Span
	Name string // 其他：
	Body []Statement
}

func (s *OtherSection) SectionKind() string { return "其他" }

// 尝试段
type TrySection struct {
	Span
	Name    string // 尝试：
	Body    []Statement
	Catch   *ErrorSection   // 出错：分支（必需）
	Finally *FinallySection // 收尾：分支（可选）
}

func (s *TrySection) SectionKind() string { return "尝试" }

// 出错段（异常处理）
type ErrorSection struct {
	Span
	Name string // 出错：
	Body []Statement
}

func (s *ErrorSection) SectionKind() string { return "出错" }

// 收尾段
type FinallySection struct {
	Span
	Name string // 收尾：
	Body []Statement
}

func (s *FinallySection) SectionKind() string { return "收尾" }

// 并行段
type ParallelSection struct {
	Span
	Name string // 并行：
	Body []Statement
}

func (s *ParallelSection) SectionKind() string { return "并行" }

// 系统段（裸机/硬件相关）
type SystemSection struct {
	Span
	Name string // 系统：
	Body []Statement
}

func (s *SystemSection) SectionKind() string { return "系统" }

// 汇编段
type AssemblySection struct {
	Span
	Name string // 汇编：
	Code string // 原始汇编代码（原样保留）
}

func (s *AssemblySection) SectionKind() string { return "汇编" }

// 例段（示例程序）
type ExampleSection struct {
	Span
	Name string // 例：
	Body []Statement
}

func (s *ExampleSection) SectionKind() string { return "例" }

// 输出段
type OutputSection struct {
	Span
	Name   string // 输出：
	Values []Expr // 要输出的表达式列表
}

func (s *OutputSection) SectionKind() string { return "输出" }

// ===== 表达式节点 =====

type Expr interface {
	ExprKind() string
}

// 数字字面量
type NumberLit struct {
	Value   string // 原始文本（整数或小数）
	IsFloat bool
}

func (n *NumberLit) ExprKind() string { return "数字" }

// 文本字面量
type TextLit struct {
	Value string // 引号内的内容
}

func (t *TextLit) ExprKind() string { return "文本" }

// 字符字面量
type CharLit struct {
	Value rune // Unicode 码点
}

func (c *CharLit) ExprKind() string { return "字符" }

// 真假字面量
type BoolLit struct {
	Value bool // true 或 false
}

func (b *BoolLit) ExprKind() string { return "真假" }

// 标识符引用
type IdentRef struct {
	Name string // 标识符名
}

func (i *IdentRef) ExprKind() string { return "标识符" }

// 索引访问（列表[整数]、数组[整数]）
type IndexExpr struct {
	Target Expr // 目标（列表或数组表达式）
	Index  Expr // 索引表达式
}

func (i *IndexExpr) ExprKind() string { return "索引" }

// 函数调用
type CallExpr struct {
	Name string // 函数名（标识符或内置名）
	Args []Expr // 参数列表
}

func (c *CallExpr) ExprKind() string { return "调用" }

// 二元运算
type BinaryExpr struct {
	Op    string // 运算符（加上、减去、乘以、除以、取余、并且、或者、等于、不等于、大于、小于、不大于、不小于、按位与、按位或、按位异或、左移、右移、取反）
	Left  Expr   // 左操作数
	Right Expr   // 右操作数（一元运算时 Left 为 nil）
}

func (b *BinaryExpr) ExprKind() string { return "二元运算" }

// 一元运算
type UnaryExpr struct {
	Op      string // 运算符（负、取反）
	Operand Expr   // 操作数
}

func (u *UnaryExpr) ExprKind() string { return "一元运算" }

// 括号表达式
type ParenExpr struct {
	Inner Expr // 括号内的表达式
}

func (p *ParenExpr) ExprKind() string { return "括号" }

// 类型转换
type CastExpr struct {
	TypeName string // 目标类型名
	Value    Expr   // 被转换的表达式
}

func (c *CastExpr) ExprKind() string { return "转换" }

// 地址取址
type AddressExpr struct {
	Value Expr // 目标表达式
}

func (a *AddressExpr) ExprKind() string { return "地址" }

// 取值（指针解引用）
type DerefExpr struct {
	Value Expr // 目标表达式
}

func (d *DerefExpr) ExprKind() string { return "取值" }

// 结构体字段访问
type FieldExpr struct {
	Target Expr   // 目标（记录或枚举实例）
	Field  string // 字段名
}

func (f *FieldExpr) ExprKind() string { return "字段" }

// 枚举成员访问
type EnumMemberExpr struct {
	EnumName string // 枚举名
	Member   string // 成员名
}

func (e *EnumMemberExpr) ExprKind() string { return "枚举成员" }

// 跨篇引用（§1.9.3）：`《数学》的平方` 或 `《数学》的平方【3】`。
// 名字层与链接层负责把它换成同篇引用；下游（降级、发射）看不到这个节点。
type CrossRefExpr struct {
	Article string // 篇名（《》内）
	Name    string // 被引用的名字
	Args    []Expr // 非空表示跨篇调用
}

func (c *CrossRefExpr) ExprKind() string { return "跨篇引用" }

// 集合操作
type CollectionExpr struct {
	Op     string // 连接、截取、追加、删除、插入、字数、项数
	Target Expr   // 目标（列表或文本）
	Args   []Expr // 额外参数
}

func (c *CollectionExpr) ExprKind() string { return "集合操作" }

// 带标签的实参（记录/联合构造：学生【姓名：「张三」、分数：95】）
type LabeledArg struct {
	Label string // 字段名或成员名
	Value Expr   // 值
}

func (l *LabeledArg) ExprKind() string { return "标签参数" }

// 定长数组定量声明（数组〈整数〉〈3〉）
type ArrayLit struct {
	TypeName string // 元素类型（整数、文本、记录名…）
	Len      Expr   // 长度（编译期常量）；Items 非空时由元素个数给出
	Items    []Expr // 字面量元素：数组〈整数〉【90、85、77】（§1.8.2.1）
}

func (a *ArrayLit) ExprKind() string { return "定长数组" }

// 内存分配
type AllocExpr struct {
	TypeName string // 类型名
	Size     Expr   // 大小表达式（可选）
}

func (a *AllocExpr) ExprKind() string { return "分配" }

// 空值
type NullLit struct {
	TypeName string // 类型名（空指针、空文本等）
}

func (n *NullLit) ExprKind() string { return "空值" }

// ===== 语句节点 =====

// Span 是一条语句在源码里的起始位置。诊断三行要用它把插入符对准问题处（§9.3 / R-SER-05）。
// 内嵌进每个语句结构体后，At 被提升，所有语句自动满足 Statement 接口。
type Span struct {
	Line   int
	Column int
}

// At 返回语句起始行列。
func (s Span) At() (int, int) { return s.Line, s.Column }

// SetAt 在语句构造后回填起始位置（parser 在语句循环里统一调用）。
func (s *Span) SetAt(行, 列 int) { s.Line, s.Column = 行, 列 }

// Empty 判断位置是否还没填。
func (s Span) Empty() bool { return s.Line == 0 && s.Column == 0 }

type Statement interface {
	StmtKind() string
	At() (int, int)
}

// 嵌套容器段作为语句（规则段里嵌循环/匹配/尝试/并行/系统段，§1.5.2）
type SectionStmt struct {
	Span
	Section Section // 被嵌套的容器段
}

func (s *SectionStmt) StmtKind() string { return "段" }

// 赋值语句（记为）
type AssignStmt struct {
	Span
	Field  string // 字段名（「甲的数据」赋值时非空）
	Target string // 标识符名
	Index  Expr   // 索引（「甲的第1项记为…」时非空，§1.6 句 11）
	Type   string // 带类型赋值「甲〈整数〉记为…」的声明类型（句式 2），空表示不声明
	// Ptr 解引用写的目标表达式（§1.15 系统层）：`甲的地址的取值记为9。`
	// 非空时 Target/Field/Index 都不用。
	Ptr Expr
	Value  Expr   // 右侧表达式
}

func (a *AssignStmt) StmtKind() string { return "赋值" }

// 内存屏障（§1.15）：`内存屏障。`
type FenceStmt struct{ Span }

func (f *FenceStmt) StmtKind() string { return "内存屏障" }

// 中断安装（§1.15.1）：`中断【14】记为页错误处理。`
type InterruptStmt struct {
	Span
	Number  Expr   // 中断编号
	Handler string // 处理函数名
}

func (i *InterruptStmt) StmtKind() string { return "中断" }

// 强制内联（§1.15）：`内联：<函数名>。`
type InlineStmt struct {
	Span
	Name string
}

func (i *InlineStmt) StmtKind() string { return "内联" }

// 条件语句（如果）
type IfStmt struct {
	Span
	Condition Expr // 条件表达式
	ThenBody  []Statement
	ElseBody  []Statement // 否则：分支（可选）
}

func (i *IfStmt) StmtKind() string { return "条件" }

// 循环语句
type LoopStmt struct {
	Span
	Body []Statement
}

func (l *LoopStmt) StmtKind() string { return "循环" }

// 跳出语句（停止循环、跳过本次）
type BreakStmt struct {
	Span
	Kind string // "停止" 或 "跳过"
}

func (b *BreakStmt) StmtKind() string { return "跳出" }

// 返回语句
type ReturnStmt struct {
	Span
	Value Expr // 返回值（可选，无返回值函数用「返回。」）
}

func (r *ReturnStmt) StmtKind() string { return "返回" }

// 抛出语句
type ThrowStmt struct {
	Span
	Value Expr // 抛出的异常值
}

func (t *ThrowStmt) StmtKind() string { return "抛出" }

// 加锁语句
type LockStmt struct {
	Span
	Name string // 标识符名
}

func (l *LockStmt) StmtKind() string { return "加锁" }

// 解锁语句
type UnlockStmt struct {
	Span
	Name string // 标识符名
}

func (u *UnlockStmt) StmtKind() string { return "解锁" }

// 原子操作
type AtomicStmt struct {
	Span
	Op   string // "加" 或 "换"
	Name string // 标识符名
	Val  Expr   // 值表达式
}

// AtomicExpr 原子的表达式形态（§1.11.6）：`原子加`/`原子换` 返回旧值。
// 与 AtomicStmt 同形，区别只在于出现位置——右值位置时旧值不能丢。
type AtomicExpr struct {
	Span
	Op   string
	Name string
	Val  Expr
}

func (*AtomicExpr) ExprKind() string { return "原子" }

func (a *AtomicStmt) StmtKind() string { return "原子操作" }

// 发送/接收语句
type ChannelStmt struct {
	Span
	Op    string // "发送" 或 "接收"
	Ch    string // 通道名
	Value Expr   // 发送的值或接收的目标（可选）
}

func (c *ChannelStmt) StmtKind() string { return "通道操作" }

// 函数调用语句
type CallStmt struct {
	Span
	Name string // 函数名（标识符或内置名）
	Args []Expr // 参数列表
}

func (c *CallStmt) StmtKind() string { return "调用语句" }

// 输出语句
type PrintStmt struct {
	Span
	Values []Expr // 要输出的表达式列表
}

func (p *PrintStmt) StmtKind() string { return "输出" }

// 系统调用语句
type SystemStmt struct {
	Span
	Op   string // "中断"、"端口读"、"端口写"、"内存屏障"
	Args []Expr // 参数列表
}

func (s *SystemStmt) StmtKind() string { return "系统调用" }
