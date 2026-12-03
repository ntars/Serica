// convertgo：Go → Serica 源码转换器（手册 §8，M7 P1 源语言，T-M7-04）。
//
// 不是运行时兼容层：把 Go 程序改写成可读的 Serica 程序（§8.1）。
// 用宿主标准库 go/parser + go/ast 做 L1 源 AST（与 Python 前端用 ast 同一决策，
// 见 §8.3「为什么允许用现成解析器」：转换器不参与自举链）。
//
// 用法：
//
//	go run ./tools/convertgo 输入.go [-o 输出.serica] [-报告 报告.txt]
//
// 支持的子集（§8.4 构造映射表）：
//
//	:= / var 声明、算术、比较、逻辑、if-else、for（三形式）、函数定义与 return、
//	fmt.Println/Printf、len、字符串拼接、下标（+1）、break/continue
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
)

// 词典 §8.5 策略 1：常见标识符 → 汉字名
var 词典 = map[string]string{
	"count": "计数", "total": "合计", "sum": "总和", "result": "结果",
	"res": "结果值", "value": "值", "val": "值", "name": "姓名",
	"text": "句本", "word": "词", "line": "行", "item": "项目",
	"items": "项目表", "data": "数据", "list": "清单", "num": "数值",
	"n": "次数", "m": "上界", "i": "序", "j": "列序", "k": "层次",
	"idx": "位置", "index": "位置", "length": "长度", "size": "大小",
	"max": "极大", "min": "极小", "avg": "平均", "score": "分数",
	"flag": "标志", "ok": "成功", "temp": "临时", "buf": "缓冲",
	"x": "甲", "y": "乙", "z": "丙", "a": "甲", "b": "乙", "c": "丙",
	"d": "丁", "e": "戊", "s": "串一", "t": "临时值", "acc": "累加值",
	"limit": "上限", "target": "目标", "key": "键", "pos": "指针位",
	"score1": "分数甲", "score2": "分数乙", "nums": "数表", "nums2": "数表二",
	"scores": "分数表", "values": "值表", "words": "词汇表", "lines": "行表",
	"args": "实参表",
}

// 危险词 §1.3：标识符任何位置都不能含这些完整词
var 危险词 = []string{
	"段结束", "停止循环", "跳过本次", "如果", "否则", "只要", "抛出", "返回",
	"记为", "加上", "减去", "乘以", "除以", "取余", "幂", "负",
	"等于", "不等于", "大于", "小于", "不大于", "不小于",
	"并且", "或者", "不是", "真", "假", "空", "零值",
	"整数", "小数", "真假", "字符", "文本", "数组", "列表", "指针",
	"函数", "可选", "成败", "弱引用", "易变", "项数", "字数", "第",
	"设定", "规则", "输入", "输出", "匹配", "情形", "其他",
	"尝试", "出错", "收尾", "并行", "系统", "汇编", "通用", "记录", "枚举", "联合",
	// 内置名（§1.4.1）同样是保留名（R-SER-147）
	"文本化",
    "转换整数",
    "转换小数",
    "转换文本",
    "转换字符",
    "读取文本",
    "写入文本",
    "读取参数",
    "写入错误",
    "寻找子串",
    "替换子串",
    "比较文本",
    "排序列表",
    "寻找列表",
    "位模式",
    "十六进制",
    "二进制",
    "断言",
    "终止",
    "绝对值",
    "最大值",
    "最小值",
    "平方根",
    "取整",
    "随机整数",
    "当前时间",
    "休眠",
}

var 汉字数 = "零一二三四五六七八九"

func 汉字序号(n int) string {
	if n < 10 {
		return string([]rune(汉字数)[n])
	}
	if n < 20 {
		if n == 10 {
			return "十"
		}
		return "十" + string([]rune(汉字数)[n%10])
	}
	if n < 100 {
		s := string([]rune(汉字数)[n/10]) + "十"
		if n%10 != 0 {
			s += string([]rune(汉字数)[n%10])
		}
		return s
	}
	return "多" + string([]rune(汉字数)[n%10])
}

type 转换器 struct {
	篇名    string
	名表    map[string]string
	全局名   map[string]string
	已用    map[string]bool
	序号    int
	输出序   int
	输出名   []string
	输出语句  []string
	报告    []string
	参数值   map[string]string
	类型表   map[string]string
	参数类型  map[string]string
	返回类型  map[string]string
	在函数   bool
}

func 新转换器(篇名 string) *转换器 {
	return &转换器{
		篇名: 篇名,
		名表: map[string]string{}, 全局名: map[string]string{}, 已用: map[string]bool{},
		参数值: map[string]string{}, 类型表: map[string]string{},
		参数类型: map[string]string{}, 返回类型: map[string]string{},
	}
}

func 含危险词(名 string) string {
	for _, w := range 危险词 {
		if strings.Contains(名, w) {
			return w
		}
	}
	return ""
}

// 名 源标识符 → 汉字名（§8.5 三策略）。
func (c *转换器) 名(原名 string) string {
	if n, ok := c.全局名[原名]; ok {
		return n
	}
	if n, ok := c.名表[原名]; ok {
		return n
	}
	if 全汉字(原名) && 含危险词(原名) == "" {
		c.名表[原名] = 原名
		c.已用[原名] = true
		return 原名
	}
	基 := 词典[原名]
	if 基 == "" {
		c.序号++
		基 = "名" + 汉字序号(c.序号)
		c.报告 = append(c.报告, fmt.Sprintf("名字策略 3：%q → %q", 原名, 基))
	}
	新 := 基
	k := 1
	for c.已用[新] {
		k++
		新 = 基 + 汉字序号(k)
	}
	c.已用[新] = true
	c.名表[原名] = 新
	return 新
}

func 全汉字(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < 0x4e00 || r > 0x9fff {
			return false
		}
	}
	return true
}

// 类型映射
func 类型文(t ast.Expr) string {
	switch x := t.(type) {
	case *ast.Ident:
		switch x.Name {
		case "int", "int64", "int32", "int16", "int8", "uint", "uint64":
			return "整数"
		case "string":
			return "文本"
		case "float64", "float32":
			return "小数"
		case "bool":
			return "真假"
		}
		return "整数"
	case *ast.ArrayType:
		return "列表〈" + 类型文(x.Elt) + "〉"
	}
	return "整数"
}

func 类型码(t ast.Expr) string {
	switch x := t.(type) {
	case *ast.Ident:
		switch x.Name {
		case "string":
			return "str"
		case "float64", "float32":
			return "float"
		case "bool":
			return "bool"
		}
		return "int"
	case *ast.ArrayType:
		return "list"
	}
	return "int"
}

// ---------- 表达式 ----------

func (c *转换器) 表达式(e ast.Expr) string {
	switch n := e.(type) {
	case *ast.BasicLit:
		switch n.Kind {
		case token.INT:
			return n.Value
		case token.FLOAT:
			return n.Value
		case token.STRING:
			// Go 双引号字面量 → Serica「」
			内 := strings.Trim(n.Value, "\"`")
			内 = strings.ReplaceAll(内, "「", "〔")
			内 = strings.ReplaceAll(内, "」", "〕")
			return "「" + 内 + "」"
		}
		return "0"
	case *ast.Ident:
		if n.Name == "true" {
			return "真"
		}
		if n.Name == "false" {
			return "假"
		}
		if v, ok := c.参数值[n.Name]; ok {
			return v
		}
		return c.名(n.Name)
	case *ast.ParenExpr:
		return c.表达式(n.X)
	case *ast.BinaryExpr:
		return c.二元(n)
	case *ast.UnaryExpr:
		if n.Op == token.NOT {
			return "不是" + c.表达式(n.X)
		}
		if n.Op == token.SUB {
			return "0减去" + c.表达式(n.X)
		}
		return c.表达式(n.X)
	case *ast.CallExpr:
		return c.调用(n)
	case *ast.IndexExpr:
		基 := c.表达式(n.X)
		位 := c.表达式(n.Index)
		c.报告 = append(c.报告, fmt.Sprintf("索引改写：%s[...] → 第(...)项（基数 0→1）", 基))
		return fmt.Sprintf("%s的第%s加上1项", 基, 位)
	case *ast.CompositeLit:
		// 切片/数组字面量 → 列表字面量（§1.6 句式 10）
		var 元 []string
		for _, e := range n.Elts {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				e = kv.Value
			}
			元 = append(元, c.表达式(e))
		}
		if len(元) == 0 {
			return "列表【】"
		}
		return "列表【" + strings.Join(元, "、") + "】"
	case *ast.SelectorExpr:
		return c.表达式(n.X)
	}
	c.不支持(e, fmt.Sprintf("表达式 %T", e))
	return "0"
}

var 算符 = map[token.Token]string{
	token.ADD: "加上", token.SUB: "减去", token.MUL: "乘以",
	token.REM: "取余", token.AND: "按位与", token.OR: "按位或",
	token.XOR: "按位异或", token.SHL: "左移", token.SHR: "右移",
}

var 比较符 = map[token.Token]string{
	token.EQL: "等于", token.NEQ: "不等于",
	token.LSS: "小于", token.GTR: "大于", token.LEQ: "不大于", token.GEQ: "不小于",
}

func (c *转换器) 二元(n *ast.BinaryExpr) string {
	左, 右 := c.表达式(n.X), c.表达式(n.Y)
	if op, ok := 比较符[n.Op]; ok {
		return 左 + op + 右
	}
	if n.Op == token.LAND {
		return 左 + "并且" + 右
	}
	if n.Op == token.LOR {
		return 左 + "或者" + 右
	}
	if n.Op == token.ADD && (c.推断(n.X) == "str" || c.推断(n.Y) == "str") {
		return 左 + "连接" + 右
	}
	if n.Op == token.QUO {
		// Go 的整数 / 是截断整除；Serica 的 `除以` 出小数 → 取整【a除以b】
		if c.推断(n.X) == "int" && c.推断(n.Y) == "int" {
			return "取整【" + 左 + "除以" + 右 + "】"
		}
		return 左 + "除以" + 右
	}
	if op, ok := 算符[n.Op]; ok {
		return 左 + op + 右
	}
	c.不支持(n, "二元算符 "+n.Op.String())
	return "0"
}

func (c *转换器) 调用(n *ast.CallExpr) string {
	// fmt.Println / fmt.Printf
	if sel, ok := n.Fun.(*ast.SelectorExpr); ok {
		if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "fmt" {
			if sel.Sel.Name == "Println" || sel.Sel.Name == "Print" {
				for _, a := range n.Args {
					c.登记输出(a)
				}
				return "0"
			}
			if sel.Sel.Name == "Printf" {
				// Printf 的格式串落成「文本化」拼接：每个实参各占一个输出行，格式串丢弃
				c.报告 = append(c.报告, "fmt.Printf 降级：格式串丢弃，实参逐个输出（§8.6）")
				for _, a := range n.Args[1:] {
					c.登记输出(a)
				}
				return "0"
			}
		}
	}
	名 := ""
	if id, ok := n.Fun.(*ast.Ident); ok {
		名 = id.Name
	}
	实 := make([]string, 0, len(n.Args))
	for _, a := range n.Args {
		实 = append(实, c.表达式(a))
	}
	switch 名 {
	case "len":
		后 := "项数"
		if len(n.Args) == 1 && c.推断(n.Args[0]) == "str" {
			后 = "字数"
		}
		if len(实) > 0 {
			return 实[0] + "的" + 后
		}
		return "0"
	case "append":
		c.不支持(n, "append（Serica 列表无追加语法）")
		return "0"
	case "make":
		c.不支持(n, "make（构造函数无对应）")
		return "0"
	case "string":
		return "文本化【" + 实[0] + "】"
	case "int":
		return "转换整数【" + 实[0] + "】"
	case "float64":
		return "转换小数【" + 实[0] + "】"
	}
	汉 := c.名(名)
	return 汉 + "【" + strings.Join(实, "、") + "】"
}

func (c *转换器) 推断(e ast.Expr) string {
	switch n := e.(type) {
	case *ast.BasicLit:
		switch n.Kind {
		case token.STRING:
			return "str"
		case token.FLOAT:
			return "float"
		}
		return "int"
	case *ast.Ident:
		if n.Name == "true" || n.Name == "false" {
			return "bool"
		}
		if t, ok := c.参数类型[n.Name]; ok {
			return t
		}
		return c.类型表[n.Name]
	case *ast.BinaryExpr:
		if 比较符[n.Op] != "" || n.Op == token.LAND || n.Op == token.LOR {
			return "bool"
		}
		if n.Op == token.ADD && (c.推断(n.X) == "str" || c.推断(n.Y) == "str") {
			return "str"
		}
		if n.Op == token.QUO {
			return "int"
		}
		return c.推断(n.X)
	case *ast.CallExpr:
		名 := ""
		if id, ok := n.Fun.(*ast.Ident); ok {
			名 = id.Name
		}
		switch 名 {
		case "len", "int":
			return "int"
		case "string":
			return "str"
		case "float64":
			return "float"
		}
		return c.返回类型[名]
	case *ast.CompositeLit:
		return "list"
	}
	return "int"
}

// ---------- 输出登记 ----------

func (c *转换器) 登记输出(e ast.Expr) {
	if c.在函数 {
		c.报告 = append(c.报告, "UNSUPPORTED：函数体内的 fmt.Println（Serica 输出段只在篇级）")
		return
	}
	c.输出序++
	槽 := "输出" + 汉字序号(c.输出序)
	for c.已用[槽] {
		c.输出序++
		槽 = "输出" + 汉字序号(c.输出序)
	}
	c.已用[槽] = true
	c.输出语句 = append(c.输出语句, fmt.Sprintf("%s记为%s。", 槽, c.表达式(e)))
	c.输出名 = append(c.输出名, 槽)
}

// ---------- 语句 ----------

func (c *转换器) 语句组(body *ast.BlockStmt) []string {
	if body == nil {
		return nil
	}
	var 出 []string
	for _, s := range body.List {
		出 = append(出, c.语句(s)...)
	}
	return 出
}

func (c *转换器) 语句(s ast.Stmt) []string {
	switch n := s.(type) {
	case *ast.AssignStmt:
		if n.Tok == token.DEFINE || n.Tok == token.ASSIGN {
			if len(n.Lhs) != 1 || len(n.Rhs) != 1 {
				c.不支持(n, "多重赋值")
				return nil
			}
			if id, ok := n.Lhs[0].(*ast.Ident); ok {
				c.类型表[id.Name] = c.推断(n.Rhs[0])
			}
			return []string{fmt.Sprintf("%s记为%s。", c.目标(n.Lhs[0]), c.表达式(n.Rhs[0]))}
		}
		if n.Tok == token.ADD_ASSIGN {
			return []string{fmt.Sprintf("%s记为%s加上%s。", c.目标(n.Lhs[0]), c.目标(n.Lhs[0]), c.表达式(n.Rhs[0]))}
		}
		if n.Tok == token.SUB_ASSIGN {
			return []string{fmt.Sprintf("%s记为%s减去%s。", c.目标(n.Lhs[0]), c.目标(n.Lhs[0]), c.表达式(n.Rhs[0]))}
		}
		if n.Tok == token.MUL_ASSIGN {
			return []string{fmt.Sprintf("%s记为%s乘以%s。", c.目标(n.Lhs[0]), c.目标(n.Lhs[0]), c.表达式(n.Rhs[0]))}
		}
		c.不支持(n, "赋值算符 "+n.Tok.String())
		return nil
	case *ast.DeclStmt:
		if gd, ok := n.Decl.(*ast.GenDecl); ok {
			var 出 []string
			for _, sp := range gd.Specs {
				if vs, ok := sp.(*ast.ValueSpec); ok {
					for i, 名 := range vs.Names {
						c.类型表[名.Name] = 类型码(vs.Type)
						if i < len(vs.Values) {
							出 = append(出, fmt.Sprintf("%s记为%s。", c.名(名.Name), c.表达式(vs.Values[i])))
						} else {
							零 := "0"
							if 类型码(vs.Type) == "str" {
								零 = "空文本"
							}
							出 = append(出, fmt.Sprintf("%s记为%s。", c.名(名.Name), 零))
						}
					}
				}
			}
			return 出
		}
		c.不支持(n, "声明语句")
		return nil
	case *ast.ReturnStmt:
		if len(n.Results) == 0 {
			return []string{"返回空。"}
		}
		return []string{fmt.Sprintf("返回%s。", c.表达式(n.Results[0]))}
	case *ast.IfStmt:
		if n.Init != nil {
			c.不支持(n, "if 前置语句（需手工提到循环外）")
		}
		return c.条件句(n)
	case *ast.ForStmt:
		return c.for句(n)
	case *ast.RangeStmt:
		c.不支持(n, "for range（Serica 循环只认「只要」条件）")
		return nil
	case *ast.BranchStmt:
		switch n.Tok {
		case token.BREAK:
			return []string{"停止循环。"}
		case token.CONTINUE:
			return []string{"跳过本次。"}
		}
		c.不支持(n, "分支语句 "+n.Tok.String())
		return nil
	case *ast.IncDecStmt:
		op := "加上"
		if n.Tok == token.DEC {
			op = "减去"
		}
		目 := c.目标(n.X)
		return []string{fmt.Sprintf("%s记为%s%s1。", 目, 目, op)}
	case *ast.ExprStmt:
		if call, ok := n.X.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "fmt" {
					c.调用(call)
					return nil
				}
			}
			表达式 := c.表达式(call)
			if strings.HasPrefix(表达式, "0") && 表达式 == "0" {
				return nil
			}
			c.不支持(n, "函数调用语句（Serica 无「只调用不取结果」的句式）")
			return nil
		}
		c.不支持(n, "表达式语句")
		return nil
	case *ast.BlockStmt:
		return c.语句组(n)
	}
	c.不支持(s, fmt.Sprintf("语句 %T", s))
	return nil
}

func (c *转换器) 目标(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		if v, ok := c.参数值[id.Name]; ok {
			return v
		}
		return c.名(id.Name)
	}
	return c.表达式(e)
}

func (c *转换器) 条件句(n *ast.IfStmt) []string {
	支 := c.语句组(n.Body)
	var 否 []string
	if n.Else != nil {
		switch e := n.Else.(type) {
		case *ast.BlockStmt:
			否 = c.语句组(e)
		case *ast.IfStmt:
			否 = c.条件句(e)
		}
	}
	if len(支) == 0 {
		支 = []string{"跳过本次。"}
	}
	if len(否) == 0 && 全终止(支) {
		return []string{fmt.Sprintf("如果%s，%s。", c.表达式(n.Cond), 拼句(支))}
	}
	if len(否) == 0 {
		否 = []string{c.恒等(支)}
	}
	return []string{fmt.Sprintf("如果%s，%s；否则，%s。", c.表达式(n.Cond), 拼句(支), 拼句(否))}
}

func 全终止(体 []string) bool {
	if len(体) == 0 {
		return false
	}
	for _, s := range 体 {
		if !strings.HasPrefix(s, "返回") && !strings.HasPrefix(s, "抛出") {
			return false
		}
	}
	return true
}

func 拼句(体 []string) string {
	out := make([]string, 0, len(体))
	for _, s := range 体 {
		out = append(out, strings.TrimSuffix(s, "。"))
	}
	return strings.Join(out, "，")
}

func (c *转换器) 恒等(体 []string) string {
	for _, s := range 体 {
		if i := strings.Index(s, "记为"); i > 0 && !strings.Contains(s, "；") {
			目 := s[:i]
			return 目 + "记为" + 目
		}
	}
	return "跳过本次"
}

func (c *转换器) for句(n *ast.ForStmt) []string {
	if n.Init == nil && n.Cond == nil && n.Post == nil {
		c.不支持(n, "无条件 for 死循环")
		return nil
	}
	var 前 []string
	if n.Init != nil {
		前 = c.语句(n.Init)
	}
	if n.Cond == nil {
		c.不支持(n, "无条件的 for 循环")
		return 前
	}
	头 := fmt.Sprintf("循环：只要%s。", c.表达式(n.Cond))
	体 := c.语句组(n.Body)
	var 后 []string
	if n.Post != nil {
		后 = c.语句(n.Post)
	}
	out := append([]string{}, 前...)
	out = append(out, 头)
	out = append(out, 体...)
	out = append(out, 后...)
	out = append(out, "段结束。")
	return out
}

func (c *转换器) 不支持(n ast.Node, 说明 string) {
	行 := 0
	if n != nil {
		// 位置由调用方填充；这里只报构造名
	}
	c.报告 = append(c.报告, fmt.Sprintf("UNSUPPORTED（第 %d 行）：%s（§8.8）", 行, 说明))
}

// ---------- 顶层 ----------

func (c *转换器) 函数段(fd *ast.FuncDecl) []string {
	if fd.Name.Name == "main" {
		return c.语句组(fd.Body)
	}
	汉 := c.名(fd.Name.Name)
	c.全局名[fd.Name.Name] = 汉
	var 参 []string
	if fd.Type.Params != nil {
		for _, f := range fd.Type.Params.List {
			for _, 名 := range f.Names {
				参 = append(参, fmt.Sprintf("%s〈%s〉", c.名(名.Name), 类型文(f.Type)))
				c.参数类型[名.Name] = 类型码(f.Type)
			}
		}
	}
	果 := "空"
	if fd.Type.Results != nil && len(fd.Type.Results.List) > 0 {
		果 = 类型文(fd.Type.Results.List[0].Type)
		c.返回类型[fd.Name.Name] = 类型码(fd.Type.Results.List[0].Type)
	}
	头 := fmt.Sprintf("函数：%s，参数为%s，结果为%s。", 汉, strings.Join(参, "、"), 果)
	if len(参) == 0 {
		头 = fmt.Sprintf("函数：%s，结果为%s。", 汉, 果)
	}
	// 参数复制成局部副本（§1.9.2：Serica 参数不可再赋值）
	var 副本 []string
	c.参数值 = map[string]string{}
	if fd.Type.Params != nil {
		for _, f := range fd.Type.Params.List {
			for _, 名 := range f.Names {
				原 := c.名(名.Name)
				副 := 原 + "值"
				c.参数值[名.Name] = 副
				副本 = append(副本, fmt.Sprintf("%s记为%s。", 副, 原))
			}
		}
	}
	外层名表 := c.名表
	c.名表 = map[string]string{}
	c.在函数 = true
	体 := c.语句组(fd.Body)
	c.在函数 = false
	c.名表 = 外层名表
	c.参数值 = map[string]string{}
	out := []string{头}
	out = append(out, 副本...)
	out = append(out, 体...)
	out = append(out, "段结束。")
	return out
}

func (c *转换器) 转换(f *ast.File) string {
	var 函数 []string
	var 顶层 []string
	for _, d := range f.Decls {
		switch x := d.(type) {
		case *ast.FuncDecl:
			if x.Name.Name == "main" {
				// main 是规则段本体（§1.5：规则段是篇级主流程）
				顶层 = append(顶层, c.语句组(x.Body)...)
				continue
			}
			函数 = append(函数, c.函数段(x)...)
		case *ast.GenDecl:
			if x.Tok == token.VAR || x.Tok == token.CONST {
				顶层 = append(顶层, c.语句(&ast.DeclStmt{Decl: x})...)
			}
		}
	}
	行 := []string{"《" + c.篇名 + "》", ""}
	if len(函数) > 0 {
		行 = append(行, 函数...)
		行 = append(行, "")
	}
	行 = append(行, "规则：")
	行 = append(行, "（源标识符按手册第八章名字策略映射，详见转换报告。）")
	行 = append(行, 顶层...)
	行 = append(行, c.输出语句...)
	行 = append(行, "段结束。", "")
	if len(c.输出名) == 0 {
		行 = append(行, "输出：空文本。")
		c.报告 = append(c.报告, "程序没有输出调用，输出段占位为「空文本」")
	} else {
		行 = append(行, "输出："+strings.Join(c.输出名, "、")+"。")
	}
	return strings.Join(行, "\n") + "\n"
}

// 篇名只能是汉字（§1.4.1）
func 汉字化(s string) string {
	表 := map[rune]rune{'a': '甲', 'b': '乙', 'c': '丙', 'd': '丁', 'e': '戊', 'f': '己',
		'g': '庚', 'h': '辛', 'i': '壬', 'j': '癸', 'k': '子', 'l': '丑', 'm': '寅',
		'n': '卯', 'o': '辰', 'p': '巳', 'q': '午', 'r': '未', 's': '申', 't': '酉',
		'u': '戌', 'v': '亥', 'w': '天', 'x': '地', 'y': '玄', 'z': '黄'}
	var 出 []rune
	for _, r := range s {
		if r >= 0x4e00 && r <= 0x9fff {
			出 = append(出, r)
			continue
		}
		if 汉, ok := 表[r]; ok {
			出 = append(出, 汉)
			continue
		}
		if r >= 'A' && r <= 'Z' {
			if 汉, ok := 表[r+32]; ok {
				出 = append(出, 汉)
			}
		}
	}
	if len(出) == 0 {
		return "转换结果"
	}
	return string(出)
}

func main() {
	// 位置参数可能写在 -o 之前（`convertgo a.go -o b.serica`），flag 包遇到首个非 flag
	// 参数就停止解析，所以这里手写扫描。
	var 源, 出, 报告路 string
	argv := os.Args[1:]
	for i := 0; i < len(argv); i++ {
		switch argv[i] {
		case "-o":
			i++
			if i < len(argv) {
				出 = argv[i]
			}
		case "-报告", "--报告", "-report":
			i++
			if i < len(argv) {
				报告路 = argv[i]
			}
		default:
			if 源 == "" {
				源 = argv[i]
			}
		}
	}
	if 源 == "" {
		fmt.Fprintln(os.Stderr, "用法：go run ./tools/convertgo 输入.go [-o 输出.serica] [-报告 报告.txt]")
		os.Exit(2)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, 源, nil, parser.ParseComments)
	if err != nil {
		fmt.Fprintln(os.Stderr, "解析失败："+err.Error())
		os.Exit(1)
	}
	篇名 := 汉字化(strings.TrimSuffix(源[strings.LastIndex(源, "/")+1:], ".go"))
	转 := 新转换器(篇名)
	结果 := 转.转换(f)
	if 出 == "" {
		出 = strings.TrimSuffix(源, ".go") + ".serica"
	}
	if err := os.WriteFile(出, []byte(结果), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "写文件失败："+err.Error())
		os.Exit(1)
	}
	行 := []string{"转换报告：" + 源 + " → " + 出, "篇名：" + 篇名,
		"输出名：" + strings.Join(转.输出名, "、")}
	if len(转.报告) == 0 {
		行 = append(行, "无降级、无跳过")
	} else {
		sort.SliceStable(转.报告, func(i, j int) bool { return false })
		行 = append(行, 转.报告...)
	}
	文 := strings.Join(行, "\n") + "\n"
	if 报告路 != "" {
		os.WriteFile(报告路, []byte(文), 0o644)
	} else {
		fmt.Fprint(os.Stderr, 文)
	}
}