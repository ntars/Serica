// Go 前端的语句发射：把 Go 语句树翻成 Serica 句子（T-M7-04）。
package convert

import (
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

const go占位名 = "占位"
const go输出变量 = "输出值"

// ============================ 函数 ============================

// 发射函数 生成一个 Go 函数对应的 Serica 函数段。
func (t *go转换) 发射函数(项 *go函数项) (string, error) {
	t.当前 = 项
	t.循环深度 = 1 // 「函数」段占一层容器段，函数体内最多再嵌 2 层循环
	结果 := 项.返回
	if 结果 == "" {
		结果 = "空"
	}
	头 := "函数：" + 项.Serica
	if len(项.参数) > 0 {
		var 段 []string
		for _, p := range 项.参数 {
			段 = append(段, p.Serica+"〈"+p.类型+"〉")
		}
		头 += "，参数为" + strings.Join(段, "、")
	}
	头 += "，结果为" + 结果 + "。"

	var b strings.Builder
	b.WriteString(头 + "\n")
	保域 := t.作用域
	t.作用域 = nil
	defer func() { t.作用域 = 保域 }()
	t.压域()
	// 形参是 Serica 参数（不许重新赋值，§1.9.2），函数体一律用全局副本。
	for i, p := range 项.参数 {
		if p.源名 == "" {
			continue
		}
		v := t.变量(项.Serica+"_"+p.源名, p.源名, p.类型)
		v.是形参 = true
		t.声明(p.源名, v)
		b.WriteString(v.Serica + "记为" + 项.参数[i].Serica + "。\n")
	}
	体, err := t.句组(项.体)
	if err != nil {
		return "", err
	}
	b.WriteString(体)
	if 结果 != "空" && !以返回结尾段(项.体) {
		switch 结果 {
		case "小数":
			b.WriteString("返回0.0。\n")
		case "文本":
			b.WriteString("返回「」。\n")
		case "真假":
			b.WriteString("返回0大于1。\n")
		default:
			b.WriteString("返回0。\n")
		}
	}
	b.WriteString("段结束。\n")
	t.当前 = nil
	return b.String(), nil
}

// 以返回结尾 判断语句列表最后一条是否是 return。
func 以返回结尾段(体 *ast.BlockStmt) bool {
	if 体 == nil || len(体.List) == 0 {
		return false
	}
	_, ok := 体.List[len(体.List)-1].(*ast.ReturnStmt)
	return ok
}

// 是空语句 判断一个语句是不是「没有内容」（*ast.EmptyStmt 或 nil 占位）。
func 是空语句(s ast.Stmt) bool {
	if e, ok := s.(*ast.EmptyStmt); ok {
		return e.Semicolon.IsValid() || e.Implicit
	}
	return false
}

// ============================ 语句 ============================

func (t *go转换) 句组(体 *ast.BlockStmt) (string, error) {
	if 体 == nil {
		return "", nil
	}
	t.压域()
	defer t.弹域()
	var b strings.Builder
	for _, s := range 体.List {
		if s == nil || 是空语句(s) {
			continue
		}
		文, err := t.句(s)
		if err != nil {
			return "", err
		}
		b.WriteString(文)
	}
	return b.String(), nil
}

func (t *go转换) 句(s ast.Stmt) (string, error) {
	switch x := s.(type) {
	case *ast.EmptyStmt:
		return "", nil
	case *ast.BlockStmt:
		return t.句组(x)
	case *ast.DeclStmt:
		return t.声明句(x)
	case *ast.AssignStmt:
		return t.赋值句(x)
	case *ast.IncDecStmt:
		return t.增减句(x)
	case *ast.ExprStmt:
		return t.表达式句(x)
	case *ast.IfStmt:
		return t.如果句(x)
	case *ast.ForStmt:
		return t.循环句(x)
	case *ast.RangeStmt:
		return t.遍历句(x)
	case *ast.SwitchStmt:
		return t.选择句(x)
	case *ast.TypeSwitchStmt:
		return "", fmt.Errorf("第 %d 行：不支持类型 switch", t.行(x))
	case *ast.ReturnStmt:
		return t.返回句(x)
	case *ast.BranchStmt:
		return t.跳转句(x)
	case *ast.DeferStmt:
		return "", fmt.Errorf("第 %d 行：不支持 defer", t.行(x))
	case *ast.GoStmt:
		return "", fmt.Errorf("第 %d 行：不支持 goroutine（go 语句）", t.行(x))
	case *ast.SendStmt:
		return "", fmt.Errorf("第 %d 行：不支持 channel 发送", t.行(x))
	case *ast.SelectStmt:
		return "", fmt.Errorf("第 %d 行：不支持 select", t.行(x))
	case *ast.LabeledStmt:
		return "", fmt.Errorf("第 %d 行：不支持标签语句（goto/label）", t.行(x))
	}
	return "", fmt.Errorf("第 %d 行：不支持的语句 %T", t.行(s), s)
}

// 声明句 函数内的 var / const 声明：变量已是全局，这里只生成初始化。
func (t *go转换) 声明句(d *ast.DeclStmt) (string, error) {
	gd, ok := d.Decl.(*ast.GenDecl)
	if !ok {
		return "", fmt.Errorf("第 %d 行：不支持的声明", t.行(d))
	}
	switch gd.Tok {
	case token.CONST:
		for _, s := range gd.Specs {
			vs := s.(*ast.ValueSpec)
			for i, n := range vs.Names {
				if i >= len(vs.Values) {
					return "", fmt.Errorf("第 %d 行：常量 %s 缺少初值", t.行(vs), n.Name)
				}
				c, err := t.常量值(vs.Values[i])
				if err != nil {
					return "", err
				}
				t.常量表[n.Name] = c
			}
		}
		return "", nil
	case token.VAR:
		var 出 []string
		for _, s := range gd.Specs {
			vs := s.(*ast.ValueSpec)
			if len(vs.Names) > 1 && len(vs.Values) > 1 {
				return "", fmt.Errorf("第 %d 行：不支持一次声明多个带初值的变量", t.行(vs))
			}
			for i, n := range vs.Names {
				if n.Name == "_" {
					continue
				}
				var 声明型 string
				if vs.Type != nil {
					var err error
					声明型, err = t.类型文本(vs.Type)
					if err != nil {
						return "", err
					}
				}
				var 初 ast.Expr
				if i < len(vs.Values) {
					初 = vs.Values[i]
				} else if len(vs.Values) == 1 && len(vs.Names) == 1 {
					初 = vs.Values[0]
				}
				if 初 != nil && 声明型 == "" {
					声明型 = t.推断(初)
				}
				if 声明型 == "" {
					return "", fmt.Errorf("第 %d 行：无法推断变量 %s 的类型，请写显式类型", t.行(n), n.Name)
				}
				v := t.变量(t.局部键(n.Name), n.Name, 声明型)
				文, err := t.初始化(v, 初)
				if err != nil {
					return "", err
				}
				出 = append(出, 文...)
			}
		}
		return t.收(strings.Join(出, "")), nil
	}
	return "", fmt.Errorf("第 %d 行：不支持的声明形式", t.行(gd))
}

// 初始化 生成变量初始化语句（列表走「清空 + 追加」，标量走赋值）。
func (t *go转换) 初始化(v *go变量, 初 ast.Expr) ([]string, error) {
	if 初 == nil {
		return nil, nil
	}
	if !v.是列表 {
		文, 类, err := t.式(初)
		if err != nil {
			return nil, err
		}
		文, err = t.转到(文, 类, v.类型, t.行(初))
		if err != nil {
			return nil, err
		}
		return []string{v.Serica + "记为" + 文 + "。\n"}, nil
	}
	// 列表：先清空，再逐项追加。
	出 := []string{清空句(v.Serica)}
	switch x := 初.(type) {
	case *ast.CompositeLit:
		if len(x.Elts) == 0 {
			return 出, nil
		}
		for _, el := range x.Elts {
			文, 类, err := t.式(el)
			if err != nil {
				return nil, err
			}
			if 类 != "整数" {
				return nil, fmt.Errorf("第 %d 行：只支持 []int 字面量（实得 %s）", t.行(el), 类)
			}
			if !是简单标识符(文) && !isLiteralNumber(文) {
				文 = t.记临时(文, "整数")
			}
			出 = append(出, "追加【"+v.Serica+"、"+文+"】。\n")
		}
		return 出, nil
	case *ast.Ident:
		if x.Name == "nil" {
			return 出, nil
		}
	case *ast.CallExpr:
		if 是make(x) {
			return t.填零(v, x, 出)
		}
	}
	return nil, fmt.Errorf("第 %d 行：不支持把表达式赋给切片 %s（Go 的 append 是否复用底层数组取决于容量，"+
		"Serica 的列表是引用，两者会分叉）；请用 []int{…} 字面量、make([…]) 或 var 声明", t.行(初), v.源名)
}

// 填零 make([]int, n) → 清空 + 追加 n 个 0。
func (t *go转换) 填零(v *go变量, make式 *ast.CallExpr, 出 []string) ([]string, error) {
	if len(make式.Args) < 2 {
		return nil, fmt.Errorf("第 %d 行：make 至少需要两个参数", t.行(make式))
	}
	文, 类, err := t.式(make式.Args[1])
	if err != nil {
		return nil, err
	}
	if 类 != "整数" {
		return nil, fmt.Errorf("第 %d 行：make 的长度必须是整数（实得 %s）", t.行(make式), 类)
	}
	长 := t.简单化(文, "整数")
	计 := t.临时变量("整数")
	出 = append(出, 计+"记为0。\n")
	出 = append(出, "循环：只要"+计+"小于"+长+"。\n")
	出 = append(出, "追加【"+v.Serica+"、0】。\n")
	出 = append(出, 计+"记为"+计+"加上1。\n")
	出 = append(出, "段结束。\n")
	return 出, nil
}

// 清空句 生成把列表清空的语句（Serica 没有列表清空内建）。
func 清空句(名 string) string {
	return "循环：只要" + 名 + "的项数大于0。\n删除【" + 名 + "、1】。\n段结束。\n"
}

// 表达式句 表达式当语句：只有调用有意义。
func (t *go转换) 表达式句(s *ast.ExprStmt) (string, error) {
	call, ok := s.X.(*ast.CallExpr)
	if !ok {
		return "", fmt.Errorf("第 %d 行：只有函数调用可以独立成句（实得 %T）", t.行(s), s.X)
	}
	return t.调用句(call)
}

// 增减句 ++ / --。
func (t *go转换) 增减句(s *ast.IncDecStmt) (string, error) {
	名, err := t.左值(s.X)
	if err != nil {
		return "", err
	}
	符 := "加上"
	if s.Tok == token.DEC {
		符 = "减去"
	}
	return t.收(名 + "记为" + 名 + 符 + "1。"), nil
}

// 左值 取一个可赋值的名字（变量或列表元素）。
func (t *go转换) 左值(e ast.Expr) (string, error) {
	switch x := e.(type) {
	case *ast.Ident:
		if x.Name == "_" {
			return "", fmt.Errorf("第 %d 行：空白标识符 _ 不能作赋值目标", t.行(x))
		}
		v := t.找变量(x.Name)
		if v == nil {
			if _, ok := t.常量表[x.Name]; ok {
				return "", fmt.Errorf("第 %d 行：常量 %s 不能赋值", t.行(x), x.Name)
			}
			return "", fmt.Errorf("第 %d 行：未声明的变量 %s", t.行(x), x.Name)
		}
		if v.是列表 {
			return "", fmt.Errorf("第 %d 行：不能整体给切片 %s 赋值（Serica 的列表是引用，Go 的切片是别名）；"+
				"请逐项赋值或用 append", t.行(x), x.Name)
		}
		return v.Serica, nil
	case *ast.IndexExpr:
		return t.下标名(x)
	case *ast.ParenExpr:
		return t.左值(x.X)
	}
	return "", fmt.Errorf("第 %d 行：赋值目标必须是变量或切片元素", t.行(e))
}

// 赋值句 赋值、:=、复合赋值。
func (t *go转换) 赋值句(s *ast.AssignStmt) (string, error) {
	if len(s.Lhs) != len(s.Rhs) {
		return "", fmt.Errorf("第 %d 行：不支持的多元赋值（Serica 一句只有一个赋值）", t.行(s))
	}
	if len(s.Lhs) > 1 {
		return "", fmt.Errorf("第 %d 行：不支持的多元赋值（Serica 一句只有一个赋值）", t.行(s))
	}
	左 := s.Lhs[0]
	右 := s.Rhs[0]
	// append 语句：a = append(a, x[, y])
	if call, ok := 去掉括号(右).(*ast.CallExpr); ok && 是内建(call, "append") {
		return t.追加句(s, 左, call)
	}
	if s.Tok == token.DEFINE {
		return t.定义句(s, 左, 右)
	}
	名, err := t.左值(左)
	if err != nil {
		return "", err
	}
	if s.Tok != token.ASSIGN {
		算 := map[token.Token]string{
			token.ADD_ASSIGN: "加上", token.SUB_ASSIGN: "减去", token.MUL_ASSIGN: "乘以",
			token.QUO_ASSIGN: "除以", token.REM_ASSIGN: "取余",
			token.AND_ASSIGN: "按位与", token.OR_ASSIGN: "按位或", token.XOR_ASSIGN: "按位异或",
			token.SHL_ASSIGN: "左移", token.SHR_ASSIGN: "右移",
		}[s.Tok]
		if 算 == "" {
			return "", fmt.Errorf("第 %d 行：不支持的复合赋值 %s", t.行(s), s.Tok)
		}
		if 算 == "按位与" || 算 == "按位或" || 算 == "按位异或" || 算 == "左移" || 算 == "右移" {
			return "", fmt.Errorf("第 %d 行：不支持位运算复合赋值（llvm-ir 后端把按位与/或当加减）", t.行(s))
		}
		目标类型 := t.左值类型(左)
		if 目标类型 == "文本" && 算 == "加上" {
			算 = "连接"
		}
		文, 类, err := t.式(右)
		if err != nil {
			return "", err
		}
		if 目标类型 != "" {
			文, err = t.转到(文, 类, 目标类型, t.行(右))
			if err != nil {
				return "", err
			}
			文 = t.简单化(文, 目标类型)
		}
		return t.收(名 + "记为" + 名 + 算 + 文 + "。"), nil
	}
	// 普通赋值
	目标类型 := t.左值类型(左)
	if 目标类型 == "列表〈整数〉" {
		return "", fmt.Errorf("第 %d 行：不能整体给切片赋值（Serica 的列表是引用）", t.行(s))
	}
	文, 类, err := t.式(右)
	if err != nil {
		return "", err
	}
	if 目标类型 != "" {
		文, err = t.转到(文, 类, 目标类型, t.行(右))
		if err != nil {
			return "", err
		}
	}
	return t.收(名 + "记为" + 文 + "。"), nil
}

// 定义句 := 声明并赋初值（变量一律提升成篇级全局，这里只发赋值句）。
func (t *go转换) 定义句(s *ast.AssignStmt, 左, 右 ast.Expr) (string, error) {
	id, ok := 左.(*ast.Ident)
	if !ok {
		return "", fmt.Errorf("第 %d 行：:= 左边只能是一个新变量", t.行(s))
	}
	if id.Name == "_" {
		// _ := x 在 Go 里非法；这里只可能是 _, v := ... 已被多元赋值挡住
		return "", fmt.Errorf("第 %d 行：不支持的 := 目标 _", t.行(s))
	}

	类型 := t.推断(右)
	if call, ok := 去掉括号(右).(*ast.CallExpr); ok {
		if 是make(call) {
			类型 = "列表〈整数〉"
		}
	}
	if 类型 == "" {
		return "", fmt.Errorf("第 %d 行：无法推断 %s 的类型，请写显式 var 声明", t.行(id), id.Name)
	}
	键 := t.局部键(id.Name)
	if _, 有 := t.变量表[键]; 有 {
		// Go 的块作用域允许同名变量在不同块里各是一个：给新的一份起个新键。
		for n := 2; ; n++ {
			试 := 键 + strconv.Itoa(n)
			if _, 有 := t.变量表[试]; !有 {
				键 = 试
				break
			}
		}
	}
	v := t.变量(键, id.Name, 类型)
	t.声明(id.Name, v)
	文, err := t.初始化(v, 右)
	if err != nil {
		return "", err
	}
	return t.收(strings.Join(文, "")), nil
}

// 左值类型 求赋值目标的 Serica 类型。
func (t *go转换) 左值类型(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		if v := t.找变量(x.Name); v != nil {
			return v.类型
		}
		if c, ok := t.常量表[x.Name]; ok {
			return c.类型
		}
	case *ast.IndexExpr:
		return "整数"
	case *ast.ParenExpr:
		return t.左值类型(x.X)
	}
	return ""
}

// 追加句 a = append(a, x) → 追加【a、x】。
func (t *go转换) 追加句(s *ast.AssignStmt, 左 ast.Expr, call *ast.CallExpr) (string, error) {
	id, ok := 左.(*ast.Ident)
	if !ok {
		return "", fmt.Errorf("第 %d 行：append 的结果只能赋回一个切片变量", t.行(s))
	}
	v := t.找变量(id.Name)
	if v == nil {
		return "", fmt.Errorf("第 %d 行：未声明的变量 %s", t.行(id), id.Name)
	}
	if !v.是列表 {
		return "", fmt.Errorf("第 %d 行：%s 不是切片，不能 append", t.行(id), id.Name)
	}
	if v.是形参 {
		return "", fmt.Errorf("第 %d 行：不支持原地 append 到形参 %s（Rust 目标不给列表形参发 mut，"+
			"且 Go 的 append 是否复用底层数组取决于容量）", t.行(id), id.Name)
	}
	if len(call.Args) < 2 {
		return "", fmt.Errorf("第 %d 行：append 至少需要两个参数", t.行(call))
	}
	if call.Ellipsis.IsValid() {
		return "", fmt.Errorf("第 %d 行：不支持 append 的 ... 展开形式", t.行(call))
	}
	目标, err := t.左值(左)
	if err != nil {
		return "", err
	}
	首, ok := 去掉括号(call.Args[0]).(*ast.Ident)
	if !ok || t.找变量(首.Name) != v {
		return "", fmt.Errorf("第 %d 行：append 的第一个参数必须是 %s 本身", t.行(call), id.Name)
	}
	var 出 []string
	for _, a := range call.Args[1:] {
		文, 类, err := t.式(a)
		if err != nil {
			return "", err
		}
		if 类 != "整数" {
			return "", fmt.Errorf("第 %d 行：只支持 []int 的 append（实得 %s）", t.行(a), 类)
		}
		if !是简单标识符(文) && !isLiteralNumber(文) {
			文 = t.记临时(文, "整数")
		}
		出 = append(出, "追加【"+目标+"、"+文+"】。\n")
	}
	return t.收(strings.Join(出, "")), nil
}

// 返回句 return。
func (t *go转换) 返回句(s *ast.ReturnStmt) (string, error) {
	if t.当前 == nil {
		return "", fmt.Errorf("第 %d 行：return 出现在函数之外", t.行(s))
	}
	if t.当前.是主 {
		return "", fmt.Errorf("第 %d 行：不支持在 main 里 return 提前结束（Serica 的「规则」段没有提前出口）；"+
			"请把主体包进 if 或抽成函数", t.行(s))
	}
	if len(s.Results) == 0 {
		if t.当前.返回 != "空" {
			return "", fmt.Errorf("第 %d 行：函数 %s 需要返回值", t.行(s), t.当前.源名)
		}
		return t.收("返回。"), nil
	}
	if len(s.Results) > 1 {
		return "", fmt.Errorf("第 %d 行：不支持多返回值", t.行(s))
	}
	文, 类, err := t.式(s.Results[0])
	if err != nil {
		return "", err
	}
	if t.当前.返回 == "空" {
		return "", fmt.Errorf("第 %d 行：函数 %s 没有返回值，但 return 带了值", t.行(s), t.当前.源名)
	}
	if t.当前.返回 == "真假" && !是简单标识符(文) {
		// llvm-ir 后端对「返回 <比较式>」会多套一次 trunc（文本比较返回 i64），
		// 先落成临时真假值再返回，四个后端就一致了。
		文 = t.记临时(文, "真假")
	}
	文, err = t.转到(文, 类, t.当前.返回, t.行(s))
	if err != nil {
		return "", err
	}
	return t.收("返回" + 文 + "。"), nil
}

// 跳转句 break / continue / goto / fallthrough。
func (t *go转换) 跳转句(s *ast.BranchStmt) (string, error) {
	switch s.Tok {
	case token.BREAK:
		if t.循环深度 == 0 {
			return "", fmt.Errorf("第 %d 行：break 不在循环内", t.行(s))
		}
		return "停止循环。\n", nil
	case token.CONTINUE:
		if t.循环深度 == 0 {
			return "", fmt.Errorf("第 %d 行：continue 不在循环内", t.行(s))
		}
		// for 的 post / range 的序号自增在 continue 时也必须执行，这里就地补上。
		前 := ""
		if n := len(t.循环续行); n > 0 && t.循环续行[n-1] != nil {
			文, err := t.循环续行[n-1]()
			if err != nil {
				return "", err
			}
			前 = 文
		}
		return t.收(前) + "跳过本次。\n", nil
	case token.GOTO:
		return "", fmt.Errorf("第 %d 行：不支持 goto", t.行(s))
	case token.FALLTHROUGH:
		return "", fmt.Errorf("第 %d 行：不支持 switch 的 fallthrough", t.行(s))
	}
	return "", fmt.Errorf("第 %d 行：不支持的跳转 %s", t.行(s), s.Tok)
}

// ============================ 条件 ============================

// 条件文 翻一个条件表达式。裸的真假值要绕开一个后端坑：
// Rust 目标对「如果<名>」不做 env. 前缀（只有比较会先落临时变量），
// 所以裸真假一律写成 转换〈整数〉【名】等于1。
func (t *go转换) 条件文(e ast.Expr) (string, error) {
	文, 类, err := t.式(e)
	if err != nil {
		return "", err
	}
	if 类 != "真假" {
		return "", fmt.Errorf("第 %d 行：条件表达式的类型是 %s，不是真假", t.行(e), 类)
	}
	if 是条件式(e) {
		return 文, nil
	}
	return "转换〈整数〉【" + t.简单化(文, "真假") + "】等于1", nil
}

// 是条件式 判断表达式是否本身就是比较/逻辑组合（渲染成布尔表达式是安全的）。
func 是条件式(e ast.Expr) bool {
	switch x := 去掉括号(e).(type) {
	case *ast.BinaryExpr:
		switch x.Op {
		case token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ, token.LAND, token.LOR:
			return true
		}
	case *ast.UnaryExpr:
		return x.Op == token.NOT
	}
	return false
}

// 如果句 条件句：分支体只能是简单句，含控制流时整块提升成独立函数。
// 「if c { return x }」这种守卫形态摊平成顺序语句（§1.6 句式 3 允许省略「否则」）。
func (t *go转换) 如果句(s *ast.IfStmt) (string, error) {
	前, err := t.句组(&ast.BlockStmt{List: []ast.Stmt{s.Init}})
	if err != nil {
		return "", err
	}
	文, err := t.分支链(s.Cond, s.Body, s.Else)
	if err != nil {
		return "", err
	}
	return 前 + 文, nil
}

// 分支链 生成一条 if / else-if / else 链。
func (t *go转换) 分支链(条件 ast.Expr, 真 *ast.BlockStmt, 假 ast.Stmt) (string, error) {
	// if !X 归一成 if X，真体与假体对调——Serica 的「不是」在 Go/Rust 后端会生成非法比较。
	if u, ok := 去掉括号(条件).(*ast.UnaryExpr); ok && u.Op == token.NOT {
		条件 = u.X
		旧真 := 真
		新真 := &ast.BlockStmt{}
		if 假 != nil {
			if 块, ok := 假.(*ast.BlockStmt); ok {
				新真 = 块
			} else {
				新真 = &ast.BlockStmt{List: []ast.Stmt{假}}
			}
		}
		真, 假 = 新真, 旧真
	}
	// 守卫展平：「if A { if B { return x } }」写成「如果A并且B，返回x。」，
	// 免得把分支体提升成函数（提升后 return 语义会变，转换器只能报错）。
	if 文, 成, err := t.试守卫展平(条件, 真, 假); 成 {
		return 文, err
	}
	// 条件与分支体里的临时句都在「如果」之外算：分支体里只能有简单句，
	// 而守卫句要求分支体只含 返回/抛出。
	保槽 := t.前置槽
	取槽 := func() *[]string {
		槽 := []string{}
		t.前置槽 = &槽
		return &槽
	}
	条前置 := []string{}
	if 保槽 == nil {
		t.前置槽 = &条前置
	}
	条件文, err := t.条件文(条件)
	if err != nil {
		return "", err
	}
	// 真体
	前槽 := 取槽()
	守卫 := 只含返回段(真)
	var 真支 string
	if 守卫 {
		真支, err = t.简单句组(真)
	} else {
		真支, err = t.支(真)
	}
	if err != nil {
		return "", err
	}
	// 假体
	假槽 := []string{}
	var 假支, 余 string
	if 假 != nil {
		if 守卫 {
			t.前置槽 = &假槽
			余, err = t.续句(假)
		} else {
			t.前置槽 = &假槽
			假支, err = t.支语句(假)
		}
		if err != nil {
			return "", err
		}
	}
	t.前置槽 = 保槽

	var b strings.Builder
	if 保槽 == nil {
		for _, x := range 条前置 {
			b.WriteString(x)
		}
	}
	for _, x := range *前槽 {
		b.WriteString(x)
	}
	if 守卫 {
		b.WriteString("如果" + 条件文 + "，" + 真支 + "。\n")
		for _, x := range 假槽 {
			b.WriteString(x)
		}
		b.WriteString(余)
		return b.String(), nil
	}
	for _, x := range 假槽 {
		b.WriteString(x)
	}
	if 假 == nil {
		假支 = go占位名 + "记为" + go占位名
	}
	b.WriteString("如果" + 条件文 + "，" + 真支 + "；否则，" + 假支 + "。\n")
	return b.String(), nil
}

// go守卫 一条「条件成立就返回」的守卫句。
type go守卫 struct {
	条件 ast.Expr
	体  *ast.BlockStmt
}

// 试守卫展平 把 if 套 if、且内层只返回的形态摊平成一串守卫句。
func (t *go转换) 试守卫展平(条件 ast.Expr, 真 *ast.BlockStmt, 假 ast.Stmt) (string, bool, error) {
	组, ok := 收集守卫(条件, 真)
	if !ok {
		return "", false, nil
	}
	if 假 != nil {
		块, ok := 假.(*ast.BlockStmt)
		if !ok {
			块 = &ast.BlockStmt{List: []ast.Stmt{假}}
		}
		反 := go取反(条件)
		if 反 == nil {
			return "", false, nil
		}
		组二, ok := 收集守卫(反, 块)
		if !ok {
			return "", false, nil
		}
		组 = append(组, 组二...)
	}
	保槽 := t.前置槽
	var b strings.Builder
	for _, 卫 := range 组 {
		条槽 := []string{}
		t.前置槽 = &条槽
		条件文, err := t.条件文(卫.条件)
		if err != nil {
			t.前置槽 = 保槽
			return "", true, err
		}
		体槽 := []string{}
		t.前置槽 = &体槽
		支文, err := t.简单句组(卫.体)
		if err != nil {
			t.前置槽 = 保槽
			return "", true, err
		}
		for _, x := range 条槽 {
			b.WriteString(x)
		}
		for _, x := range 体槽 {
			b.WriteString(x)
		}
		b.WriteString("如果" + 条件文 + "，" + 支文 + "。\n")
	}
	t.前置槽 = 保槽
	return b.String(), true, nil
}

// 收集守卫 判断一个分支体能否摊平成守卫句。
func 收集守卫(条件 ast.Expr, 体 *ast.BlockStmt) ([]go守卫, bool) {
	if 只含返回段(体) {
		return []go守卫{{条件: 条件, 体: 体}}, true
	}
	if 体 != nil && len(体.List) == 1 {
		if 内, ok := 体.List[0].(*ast.IfStmt); ok && 内.Else == nil && 内.Init == nil {
			内组, ok := 收集守卫(内.Cond, 内.Body)
			if ok {
				新 := &ast.BinaryExpr{X: 条件, Op: token.LAND, Y: 内.Cond}
				for i := range 内组 {
					内组[i].条件 = 新
				}
				return 内组, true
			}
		}
	}
	return nil, false
}

// 续句 守卫句之后继续摊平：else 位置可以是任意语句序列。
func (t *go转换) 续句(s ast.Stmt) (string, error) {
	switch x := s.(type) {
	case *ast.BlockStmt:
		return t.句组(x)
	case *ast.IfStmt:
		return t.如果句(x)
	}
	return t.句(s)
}

// 支语句 把 else 位置的一条语句当成分支体翻。
func (t *go转换) 支语句(s ast.Stmt) (string, error) {
	switch x := s.(type) {
	case *ast.BlockStmt:
		return t.支(x)
	case *ast.IfStmt:
		// 分支体里不能再写条件句（§1.6.1）：else-if 提升成独立函数。
		return t.支(&ast.BlockStmt{List: []ast.Stmt{x}})
	}
	return t.支(&ast.BlockStmt{List: []ast.Stmt{s}})
}

// 只含返回 判断分支体是否只由 return 组成（Serica 的守卫句允许省略「否则」）。
func 只含返回段(体 *ast.BlockStmt) bool {
	if 体 == nil || len(体.List) == 0 {
		return false
	}
	for _, s := range 体.List {
		if _, ok := s.(*ast.ReturnStmt); !ok {
			return false
		}
	}
	return true
}

// 支 生成一个分支体（用「，」平铺的简单句）。
func (t *go转换) 支(体 *ast.BlockStmt) (string, error) {
	if 体 == nil || len(体.List) == 0 {
		return go占位名 + "记为" + go占位名, nil
	}
	if 需提升段(体.List) {
		调用, err := t.提升(体.List)
		if err != nil {
			return "", err
		}
		return 调用, nil
	}
	return t.简单句组(体)
}

// 简单句组 把一组简单语句平铺成「，」分隔的片段。
func (t *go转换) 简单句组(体 *ast.BlockStmt) (string, error) {
	var 段 []string
	保 := t.在分支
	t.在分支 = true
	defer func() { t.在分支 = 保 }()
	for _, s := range 体.List {
		文, err := t.句(s)
		if err != nil {
			return "", err
		}
		for _, 行 := range strings.Split(文, "\n") {
			行 = strings.TrimSpace(行)
			行 = strings.TrimSuffix(行, "。")
			if 行 == "" {
				continue
			}
			if strings.HasPrefix(行, "如果") || strings.HasPrefix(行, "循环") || strings.HasPrefix(行, "段结束") {
				return "", fmt.Errorf("第 %d 行：分支体里出现了容器段（%s）：Serica 的分支内只允许简单句（§1.9）",
					t.行(s), 行)
			}
			段 = append(段, 行)
		}
	}
	if len(段) == 0 {
		return go占位名 + "记为" + go占位名, nil
	}
	return strings.Join(段, "，"), nil
}

// 需提升 判断分支体是否含容器段或需要多条语句的构造。
func 需提升段(体 []ast.Stmt) bool {
	for _, s := range 体 {
		switch x := s.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.BlockStmt:
			return true
		case *ast.DeclStmt:
			return true
		case *ast.AssignStmt:
			for _, r := range x.Rhs {
				switch v := 去掉括号(r).(type) {
				case *ast.CompositeLit:
					return true
				case *ast.CallExpr:
					if 是make(v) {
						return true
					}
				}
			}
		case *ast.ExprStmt:
			if call, ok := x.X.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == "sort" && sel.Sel.Name == "Ints" {
						return true
					}
				}
			}
		}
	}
	return false
}

// 提升 把一段语句搬进独立函数，返回调用句。
func (t *go转换) 提升(体 []ast.Stmt) (string, error) {
	名 := t.占名("块" + 序号词[len(t.额外函数)%len(序号词)] + 序号词[(len(t.额外函数)/10)%len(序号词)])
	保函数 := t.当前
	保深度 := t.循环深度
	保前置 := t.前置
	保槽 := t.前置槽
	t.循环深度 = 1 // 「函数」段本身占一层容器段
	t.前置 = nil
	t.前置槽 = nil // 提升出的函数里产生的临时句必须留在它自己体内
	for _, s := range 体 {
		if 含跳转类(s, "break") || 含跳转类(s, "continue") {
			return "", fmt.Errorf("第 %d 行：分支体嵌套超过 Serica 允许的 3 层容器段，需要提升成独立函数；"+
				"但块里有 break/continue，提升后会跳到错误的位置", t.行(s))
		}
		有返回 := false
		ast.Inspect(s, func(n ast.Node) bool {
			if _, ok := n.(*ast.ReturnStmt); ok {
				有返回 = true
			}
			return !有返回
		})
		if 有返回 {
			return "", fmt.Errorf("第 %d 行：分支体嵌套超过 Serica 允许的 3 层容器段，需要提升成独立函数；"+
				"但块里有 return（提升后返回的是提升出的函数）。"+
				"请把内层判断写成「if A && B { return … }」这样的单层守卫句", t.行(s))
		}
	}
	文, err := t.句组(&ast.BlockStmt{List: 体})
	if err != nil {
		return "", err
	}
	余 := t.前置
	t.前置 = nil
	t.循环深度 = 保深度
	t.前置 = 保前置
	t.前置槽 = 保槽
	t.当前 = 保函数
	var b strings.Builder
	b.WriteString("函数：" + 名 + "，结果为空。\n")
	b.WriteString(文)
	for _, x := range 余 {
		b.WriteString(x)
	}
	b.WriteString("段结束。\n")
	t.额外函数 = append(t.额外函数, b.String())
	return 名 + "【】", nil
}

// 含跳转 递归检查语句树里有没有指定类别的跳转。
func 含跳转类(s ast.Stmt, 类 string) bool {
	有 := false
	ast.Inspect(s, func(n ast.Node) bool {
		if 有 {
			return false
		}
		if b, ok := n.(*ast.BranchStmt); ok {
			switch 类 {
			case "break":
				有 = b.Tok == token.BREAK
			case "continue":
				有 = b.Tok == token.CONTINUE
			}
		}
		return !有
	})
	return 有
}

// ============================ 循环 ============================

// 循环句 for 的三种形态。
func (t *go转换) 循环句(s *ast.ForStmt) (string, error) {
	if t.循环深度 >= 3 {
		return t.提升循环(s)
	}
	// 初始化语句先落在循环外
	前, err := t.句组(&ast.BlockStmt{List: []ast.Stmt{s.Init}})
	if err != nil {
		return "", err
	}
	前半 := t.前置
	t.前置 = nil
	条件文 := "1大于0"
	if s.Cond != nil {
		条件文, err = t.条件文(s.Cond)
		if err != nil {
			return "", err
		}
	}
	重算 := t.前置
	t.前置 = 前半
	if len(重算) > 0 && 含体跳转(s.Body, token.CONTINUE) {
		return "", fmt.Errorf("第 %d 行：循环条件里有复合运算（需要临时变量在段尾重算），"+
			"循环体又用了 continue——重算会被跳过。请把条件先算进一个变量", t.行(s))
	}
	var b strings.Builder
	b.WriteString(前)
	for _, x := range 重算 {
		b.WriteString(x)
	}
	b.WriteString("循环：只要" + 条件文 + "。\n")
	// post 语句在 continue 时也要执行：登记进循环栈，由 continue 就地补上。
	var 后置 go续行
	if s.Post != nil {
		结 := s.Post
		后置 = func() (string, error) { return t.句组(&ast.BlockStmt{List: []ast.Stmt{结}}) }
	}
	t.循环续行 = append(t.循环续行, 后置)
	t.循环深度++
	体, err := t.句组(s.Body)
	t.循环深度--
	t.循环续行 = t.循环续行[:len(t.循环续行)-1]
	if err != nil {
		return "", err
	}
	b.WriteString(体)
	if s.Post != nil {
		文, err := t.句组(&ast.BlockStmt{List: []ast.Stmt{s.Post}})
		if err != nil {
			return "", err
		}
		b.WriteString(文)
	}
	for _, x := range 重算 {
		b.WriteString(x)
	}
	b.WriteString("段结束。\n")
	return b.String(), nil
}

// 列表名 取一个切片变量（只支持简单标识符）的 Serica 名字。
func (t *go转换) 列表名(e ast.Expr) (string, bool) {
	id, ok := 去掉括号(e).(*ast.Ident)
	if !ok {
		return "", false
	}
	v := t.找变量(id.Name)
	if v == nil || !v.是列表 {
		return "", false
	}
	return v.Serica, true
}

// 含体跳转 检查循环体里有没有指定的跳转。
func 含体跳转(体 *ast.BlockStmt, tk token.Token) bool {
	有 := false
	ast.Inspect(体, func(n ast.Node) bool {
		if 有 {
			return false
		}
		if b, ok := n.(*ast.BranchStmt); ok && b.Tok == tk {
			有 = true
		}
		return !有
	})
	return 有
}

// 提升循环 把整个循环搬进独立函数。
func (t *go转换) 提升循环(s *ast.ForStmt) (string, error) {
	名 := t.占名("轮" + 序号词[len(t.额外函数)%len(序号词)] + 序号词[(len(t.额外函数)/10)%len(序号词)])
	保深度 := t.循环深度
	保前置 := t.前置
	保槽 := t.前置槽
	保续 := len(t.循环续行)
	t.循环深度 = 1
	t.前置 = nil
	t.前置槽 = nil
	if 含体跳转(s.Body, token.BREAK) || 含体跳转(s.Body, token.CONTINUE) {
		// break/continue 跟着提升函数走，语义不变，允许
	}
	文, err := t.循环句(s)
	if err != nil {
		return "", err
	}
	余 := t.前置
	t.前置 = nil
	t.循环深度 = 保深度
	t.前置 = 保前置
	t.前置槽 = 保槽
	t.循环续行 = t.循环续行[:保续]
	var b strings.Builder
	b.WriteString("函数：" + 名 + "，结果为空。\n")
	for _, x := range 余 {
		b.WriteString(x)
	}
	b.WriteString(文)
	b.WriteString("段结束。\n")
	t.额外函数 = append(t.额外函数, b.String())
	return 名 + "【】。\n", nil
}

// 遍历句 for … range …：只支持 []int。
func (t *go转换) 遍历句(s *ast.RangeStmt) (string, error) {
	if t.循环深度 >= 3 {
		return "", fmt.Errorf("第 %d 行：range 循环嵌套超过 Serica 允许的 3 层容器段，请手工拆开", t.行(s))
	}
	列, 好 := t.列表名(s.X)
	if !好 {
		return "", fmt.Errorf("第 %d 行：range 只支持遍历 []int 切片变量；文本与 map 的遍历语义未覆盖", t.行(s))
	}
	键名, 值名 := "", ""
	if s.Key != nil {
		if id, ok := s.Key.(*ast.Ident); ok && id.Name != "_" {
			键名 = id.Name
		}
	}
	if s.Value != nil {
		if id, ok := s.Value.(*ast.Ident); ok && id.Name != "_" {
			值名 = id.Name
		}
	}
	// 循环序号是 Serica 的 1 基下标；Go 的键是 0 基，需要减一。
	序 := t.临时变量("整数")
	前 := 序 + "记为1。\n"
	if 键名 != "" {
		kv := t.变量(t.局部键(键名), 键名, "整数")
		前 += kv.Serica + "记为0。\n"
	}
	if 值名 != "" {
		t.变量(t.局部键(值名), 值名, "整数")
	}
	t.循环续行 = append(t.循环续行, func() (string, error) { return 序 + "记为" + 序 + "加上1。\n", nil })
	var b strings.Builder
	b.WriteString(前)
	b.WriteString("循环：只要" + 序 + "不大于" + 列 + "的项数。\n")
	if 键名 != "" {
		kv := t.找变量(键名)
		b.WriteString(kv.Serica + "记为" + 序 + "减去1。\n")
	}
	if 值名 != "" {
		vv := t.找变量(值名)
		b.WriteString(vv.Serica + "记为" + 列 + "的第" + 序 + "项。\n")
	}
	t.循环深度++
	体, err := t.句组(s.Body)
	t.循环深度--
	if err != nil {
		return "", err
	}
	b.WriteString(体)
	b.WriteString(序 + "记为" + 序 + "加上1。\n")
	b.WriteString("段结束。\n")
	t.循环续行 = t.循环续行[:len(t.循环续行)-1]
	return b.String(), nil
}

// ============================ switch ============================

// 选择句 表达式 switch（各 case 为常量）→ 一串顺序守卫句，每个 case 体提升成函数。
// 因为 case 常量互不相同，顺序执行与 switch 等价；是否命中用整数 命中 记号跟踪，
// 这样「其他：」只在没命中时执行，不需要在分支里嵌容器段。
func (t *go转换) 选择句(s *ast.SwitchStmt) (string, error) {
	前, err := t.句组(&ast.BlockStmt{List: []ast.Stmt{s.Init}})
	if err != nil {
		return "", err
	}
	if s.Tag == nil {
		return "", fmt.Errorf("第 %d 行：不支持无条件 switch（请改写 if 链）", t.行(s))
	}
	标文, 标类, err := t.式(s.Tag)
	if err != nil {
		return "", err
	}
	标 := t.简单化(标文, 标类)
	if 标类 != "整数" && 标类 != "文本" {
		return "", fmt.Errorf("第 %d 行：switch 的标签只支持整数与文本（实得 %s）", t.行(s), 标类)
	}
	命中 := t.临时变量("整数")
	var b strings.Builder
	b.WriteString(前)
	// 标签的临时句要在守卫句之前算好（不能落进某个 case 的分支体里）。
	for _, x := range t.前置 {
		b.WriteString(x)
	}
	t.前置 = nil
	b.WriteString(命中 + "记为0。\n")
	var 兜底 *ast.CaseClause
	for _, c := range s.Body.List {
		cl, ok := c.(*ast.CaseClause)
		if !ok {
			return "", fmt.Errorf("第 %d 行：不支持 switch 里的 %T", t.行(c), c)
		}
		if cl.List == nil {
			兜底 = cl
			continue
		}
		var 条件 []string
		for _, v := range cl.List {
			文, 类, err := t.式(v)
			if err != nil {
				return "", err
			}
			if 类 != 标类 {
				return "", fmt.Errorf("第 %d 行：case 值类型 %s 与 switch 标签类型 %s 不一致", t.行(v), 类, 标类)
			}
			条件 = append(条件, 标+"等于"+t.简单化(文, 类))
		}
		体 := 去尾break(cl.Body)
		条件文 := strings.Join(条件, "或者")
		// 分支体里的临时句挪到守卫句之前。
		保槽 := t.前置槽
		槽 := []string{}
		t.前置槽 = &槽
		var 支文, 调用 string
		守卫 := 只含返回段(&ast.BlockStmt{List: 体})
		if 守卫 {
			// 各 case 都只返回：落成一串守卫句（§1.6 句式 3 允许省略「否则」）
			支文, err = t.简单句组(&ast.BlockStmt{List: 体})
			if err != nil {
				return "", err
			}
		} else {
			调用, err = t.提升(体)
			if err != nil {
				return "", err
			}
		}
		t.前置槽 = 保槽
		for _, x := range 槽 {
			b.WriteString(x)
		}
		if 守卫 {
			b.WriteString("如果" + 条件文 + "，" + 支文 + "。\n")
			continue
		}
		b.WriteString("如果" + 条件文 + "，" + 调用 + "，" + 命中 + "记为1；否则，" +
			go占位名 + "记为" + go占位名 + "。\n")
	}
	if 兜底 != nil && len(去尾break(兜底.Body)) > 0 {
		体 := 去尾break(兜底.Body)
		if 只含返回段(&ast.BlockStmt{List: 体}) {
			保槽 := t.前置槽
			槽 := []string{}
			t.前置槽 = &槽
			支文, err := t.简单句组(&ast.BlockStmt{List: 体})
			t.前置槽 = 保槽
			if err != nil {
				return "", err
			}
			for _, x := range 槽 {
				b.WriteString(x)
			}
			b.WriteString("如果" + 命中 + "等于0，" + 支文 + "。\n")
		} else {
			调用, err := t.提升(体)
			if err != nil {
				return "", err
			}
			b.WriteString("如果" + 命中 + "等于0，" + 调用 + "；否则，" + go占位名 + "记为" + go占位名 + "。\n")
		}
	}
	return t.收(b.String()), nil
}

// 去尾break 去掉 case 体末尾的 break（它在 Go 里是空操作）以及 case 体里直接出现的 break。
func 去尾break(体 []ast.Stmt) []ast.Stmt {
	var 出 []ast.Stmt
	for _, s := range 体 {
		if b, ok := s.(*ast.BranchStmt); ok && b.Tok == token.BREAK {
			continue
		}
		出 = append(出, s)
	}
	return 出
}

// ============================ 取反 ============================

// 取反 结构化求逻辑非：只处理能安全对调的形态（!X、比较、并且/或者）。
// Serica 的「不是」在 Go/Rust 后端会生成非法比较，所以转换器一律把条件与分支对调。
func go取反(e ast.Expr) ast.Expr {
	switch x := 去掉括号(e).(type) {
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			return x.X
		}
	case *ast.BinaryExpr:
		switch x.Op {
		case token.EQL:
			return &ast.BinaryExpr{X: x.X, Op: token.NEQ, Y: x.Y}
		case token.NEQ:
			return &ast.BinaryExpr{X: x.X, Op: token.EQL, Y: x.Y}
		case token.LSS:
			return &ast.BinaryExpr{X: x.X, Op: token.GEQ, Y: x.Y}
		case token.GEQ:
			return &ast.BinaryExpr{X: x.X, Op: token.LSS, Y: x.Y}
		case token.GTR:
			return &ast.BinaryExpr{X: x.X, Op: token.LEQ, Y: x.Y}
		case token.LEQ:
			return &ast.BinaryExpr{X: x.X, Op: token.GTR, Y: x.Y}
		case token.LAND, token.LOR:
			左, 右 := go取反(x.X), go取反(x.Y)
			if 左 != nil && 右 != nil {
				新 := token.LOR
				if x.Op == token.LOR {
					新 = token.LAND
				}
				return &ast.BinaryExpr{X: 左, Op: 新, Y: 右}
			}
		}
	}
	return nil
}

// ============================ 小工具 ============================

// 去掉括号 剥掉多余的括号节点。
func 去掉括号(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

// 是内建 判断调用是不是某个内建（append/make/len）。
func 是内建(call *ast.CallExpr, 名 string) bool {
	id, ok := call.Fun.(*ast.Ident)
	return ok && id.Name == 名
}

// 是make 判断调用是不是 make([]int, n)。
func 是make(call *ast.CallExpr) bool {
	if !是内建(call, "make") {
		return false
	}
	_, ok := call.Args[0].(*ast.ArrayType)
	return ok
}

// ============================ 辅助函数 ============================

// 辅助函数 返回需要补进程序的 Serica 辅助函数（按需生成）。
func (t *go转换) 辅助函数(名 string) string {
	if t.说明[名] != "" {
		return t.说明[名]
	}
	var 文 string
	switch 名 {
	case "定点":
		文 = `函数：定点，参数为定点原值〈小数〉、定点位数〈整数〉，结果为文本。
定点符号记为「」。
定点绝值记为定点原值。
如果定点原值小于零点，定点符号记为「-」；否则，占位记为占位。
如果定点原值小于零点，定点绝值记为零点减去定点原值；否则，占位记为占位。
定点倍数记为1。
定点次记为0。
循环：只要定点次小于定点位数。
定点倍数记为定点倍数乘以10。
定点次记为定点次加上1。
段结束。
定点倍小记为转换〈小数〉【定点倍数】。
定点舍入记为定点绝值乘以定点倍小加上半点。
定点放大记为转换〈整数〉【定点舍入】。
定点整部记为定点放大除以定点倍数。
定点余部记为定点放大取余定点倍数。
定点小部记为文本化【定点余部】。
循环：只要定点小部的字数小于定点位数。
定点小部记为「0」连接定点小部。
段结束。
如果定点位数等于0，返回定点符号连接文本化【定点整部】；否则，占位记为占位。
返回定点符号连接文本化【定点整部】连接「.」连接定点小部。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"定点符号", "文本"}, {"定点绝值", "小数"}, {"定点倍数", "整数"},
			{"定点次", "整数"}, {"定点倍小", "小数"}, {"定点舍入", "小数"},
			{"定点放大", "整数"}, {"定点整部", "整数"}, {"定点余部", "整数"},
			{"定点小部", "文本"},
		} {
			t.具名(d.名, d.型)
		}
		t.需要零点()
	case "补宽":
		文 = `函数：补宽，参数为补宽原文〈文本〉、补宽宽度〈整数〉，结果为文本。
补宽果记为「」。
补宽次记为0。
循环：只要补宽次小于补宽宽度减去补宽原文的字数。
补宽果记为补宽果连接「 」。
补宽次记为补宽次加上1。
段结束。
返回补宽果连接补宽原文。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"补宽果", "文本"}, {"补宽次", "整数"},
		} {
			t.具名(d.名, d.型)
		}
	case "补零":
		文 = `函数：补零，参数为补零原文〈文本〉、补零宽度〈整数〉，结果为文本。
补零符号记为「」。
补零体记为补零原文。
补零体长记为补零原文的字数。
如果补零体长大于0，补零符号记为截取【补零原文、1、2】；否则，占位记为占位。
如果补零符号等于「-」，补零体记为截取【补零原文、2、补零体长加上1】；否则，补零符号记为「」。
补零果记为「」。
补零次记为0。
循环：只要补零体长加上补零次小于补零宽度。
补零果记为补零果连接「0」。
补零次记为补零次加上1。
段结束。
返回补零符号连接补零果连接补零体。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"补零符号", "文本"}, {"补零体", "文本"}, {"补零体长", "整数"},
			{"补零果", "文本"}, {"补零次", "整数"},
		} {
			t.具名(d.名, d.型)
		}
	case "补右":
		文 = `函数：补右，参数为补右原文〈文本〉、补右宽度〈整数〉，结果为文本。
补右果记为补右原文。
补右次记为0。
循环：只要补右次小于补右宽度减去补右原文的字数。
补右果记为补右果连接「 」。
补右次记为补右次加上1。
段结束。
返回补右果。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"补右果", "文本"}, {"补右次", "整数"},
		} {
			t.具名(d.名, d.型)
		}
	case "布尔文":
		// Go 的 %v/Println 打 bool 是 true/false，而 Serica 的 文本化【真假】给 True/False。
		文 = `函数：布尔文，参数为布尔文原值〈真假〉，结果为文本。
如果布尔文原值，返回「true」；否则，返回「false」。
段结束。
`
	case "含子":
		文 = `函数：含子，参数为含子原文〈文本〉、含子子文〈文本〉，结果为真假。
含子果记为0大于1。
含子子长记为含子子文的字数。
如果含子子长大于含子原文的字数，返回0大于1；否则，占位记为占位。
含子位记为1。
循环：只要含子位加上含子子长不大于含子原文的字数加上1。
如果截取【含子原文、含子位、含子位加上含子子长】等于含子子文，含子果记为1大于0；否则，占位记为占位。
含子位记为含子位加上1。
段结束。
返回含子果。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"含子果", "真假"}, {"含子子长", "整数"}, {"含子位", "整数"},
		} {
			t.具名(d.名, d.型)
		}
	case "同文":
		文 = `函数：同文，参数为同文甲〈文本〉、同文乙〈文本〉，结果为真假。
同文果记为0大于1。
如果同文甲等于同文乙，同文果记为1大于0；否则，占位记为占位。
返回同文果。
段结束。
`
		t.具名("同文果", "真假")
	case "异文":
		文 = `函数：异文，参数为异文甲〈文本〉、异文乙〈文本〉，结果为真假。
异文果记为0大于1。
如果异文甲不等于异文乙，异文果记为1大于0；否则，占位记为占位。
返回异文果。
段结束。
`
		t.具名("异文果", "真假")
	case "重复":
		文 = `函数：重复，参数为重复原文〈文本〉、重复次数〈整数〉，结果为文本。
重复果记为「」。
重复次记为0。
循环：只要重复次小于重复次数。
重复果记为重复果连接重复原文。
重复次记为重复次加上1。
段结束。
返回重复果。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"重复果", "文本"}, {"重复次", "整数"},
		} {
			t.具名(d.名, d.型)
		}
	case "有前缀":
		// llvm-ir 后端对「返回 <比较式>」会多套一次 trunc，所以先落成变量再返回。
		文 = `函数：有前缀，参数为有前缀原文〈文本〉、有前缀前文〈文本〉，结果为真假。
有前缀果记为0大于1。
如果有前缀前文的字数大于有前缀原文的字数，返回0大于1；否则，占位记为占位。
如果截取【有前缀原文、1、有前缀前文的字数加上1】等于有前缀前文，有前缀果记为1大于0；否则，占位记为占位。
返回有前缀果。
段结束。
`
		t.具名("有前缀果", "真假")
	case "有后缀":
		文 = `函数：有后缀，参数为有后缀原文〈文本〉、有后缀后文〈文本〉，结果为真假。
有后缀果记为0大于1。
如果有后缀后文的字数大于有后缀原文的字数，返回0大于1；否则，占位记为占位。
有后缀起记为有后缀原文的字数减去有后缀后文的字数加上1。
如果截取【有后缀原文、有后缀起、有后缀原文的字数加上1】等于有后缀后文，有后缀果记为1大于0；否则，占位记为占位。
返回有后缀果。
段结束。
`
		t.具名("有后缀起", "整数")
		t.具名("有后缀果", "真假")
	default:
		return ""
	}
	t.说明[名] = 文
	t.需辅助[名] = true
	return 文
}

func (t *go转换) 需要零点() {
	t.具名("零点", "小数")
	t.具名("半点", "小数")
	t.需辅助["零点"] = true
}

// 数字文本 整数常量的 Serica 文本。
func 数字文本(n int64) string { return strconv.FormatInt(n, 10) }
