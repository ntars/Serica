// Go 前端的表达式发射：算术/比较/逻辑/调用/格式化（T-M7-04）。
package convert

import (
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

// ============================ 表达式 ============================

// go优先 返回二元算符在 Serica 里的结合优先级（§1.7.2，数字越大粘得越紧）：
// 乘除取余 4，加减 3，移位 2，比较 1，并且/或者 0。
func go优先(op token.Token) int {
	switch op {
	case token.MUL, token.QUO, token.REM:
		return 4
	case token.ADD, token.SUB:
		return 3
	case token.SHL, token.SHR:
		return 2
	case token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ:
		return 1
	}
	return 0
}

// 式 翻一个 Go 表达式，返回 Serica 文本与类型。
func (t *go转换) 式(e ast.Expr) (string, string, error) {
	switch x := e.(type) {
	case *ast.BasicLit:
		switch x.Kind {
		case token.INT:
			n, err := strconv.ParseInt(x.Value, 0, 64)
			if err != nil {
				return "", "", fmt.Errorf("第 %d 行：不支持的整数字面量 %s", t.行(x), x.Value)
			}
			return strconv.FormatInt(n, 10), "整数", nil
		case token.FLOAT:
			v, err := strconv.ParseFloat(x.Value, 64)
			if err != nil {
				return "", "", fmt.Errorf("第 %d 行：不支持的小数字面量 %s", t.行(x), x.Value)
			}
			return 小数文本(v), "小数", nil
		case token.STRING:
			s, err := strconv.Unquote(x.Value)
			if err != nil {
				return "", "", fmt.Errorf("第 %d 行：文本字面量解析失败：%v", t.行(x), err)
			}
			段 := t.文本片段(s)
			if len(段) == 0 {
				return "「」", "文本", nil
			}
			return strings.Join(段, "连接"), "文本", nil
		case token.CHAR:
			// Go 的 'a' 是 rune（整数码点）
			r, _, _, err := strconv.UnquoteChar(x.Value, '\'')
			if err != nil {
				return "", "", fmt.Errorf("第 %d 行：字符字面量解析失败：%v", t.行(x), err)
			}
			return strconv.FormatInt(int64(r), 10), "整数", nil
		}
		return "", "", fmt.Errorf("第 %d 行：不支持的字面量 %s", t.行(x), x.Value)
	case *ast.Ident:
		return t.取名字(x)
	case *ast.ParenExpr:
		文, 类, err := t.式(x.X)
		if err != nil {
			return "", "", err
		}
		// 括号就是「先算这一步」：Serica 没有括号，落成临时变量。
		if _, ok := 去掉括号(x.X).(*ast.BinaryExpr); ok {
			文 = t.记临时(文, 类)
		}
		return 文, 类, nil
	case *ast.BinaryExpr:
		return t.二元式(x)
	case *ast.UnaryExpr:
		return t.一元式(x)
	case *ast.CallExpr:
		return t.调用式(x)
	case *ast.IndexExpr:
		文, err := t.下标名(x)
		return 文, "整数", err
	case *ast.CompositeLit:
		return "", "", fmt.Errorf("第 %d 行：切片字面量只能出现在 var/:= 的初值位置", t.行(x))
	case *ast.SliceExpr:
		return "", "", fmt.Errorf("第 %d 行：不支持切片表达式 a[i:j]（Serica 的列表没有视图）", t.行(x))
	case *ast.StarExpr:
		return "", "", fmt.Errorf("第 %d 行：不支持指针解引用", t.行(x))
	case *ast.TypeAssertExpr:
		return "", "", fmt.Errorf("第 %d 行：不支持类型断言", t.行(x))
	case *ast.FuncLit:
		return "", "", fmt.Errorf("第 %d 行：不支持闭包/函数字面量", t.行(x))
	case *ast.SelectorExpr:
		return "", "", fmt.Errorf("第 %d 行：不支持结构体字段访问与包级变量", t.行(x))
	}
	return "", "", fmt.Errorf("第 %d 行：不支持的表达式 %T", t.行(e), e)
}

// 取名字 变量、常量、true/false。
func (t *go转换) 取名字(x *ast.Ident) (string, string, error) {
	switch x.Name {
	case "true":
		return "1大于0", "真假", nil
	case "false":
		return "0大于1", "真假", nil
	case "nil":
		return "", "", fmt.Errorf("第 %d 行：不支持 nil", t.行(x))
	case "_":
		return "", "", fmt.Errorf("第 %d 行：空白标识符 _ 不能当值使用", t.行(x))
	}
	if v := t.找变量(x.Name); v != nil {
		if v.是列表 {
			return "", "", fmt.Errorf("第 %d 行：切片 %s 只能通过下标或 append 使用", t.行(x), x.Name)
		}
		return v.Serica, v.类型, nil
	}
	if c, ok := t.常量表[x.Name]; ok {
		return c.值, c.类型, nil
	}
	if 项, ok := t.函数表[x.Name]; ok {
		return "", "", fmt.Errorf("第 %d 行：函数 %s 只能被调用，不能当值使用", t.行(x), 项.源名)
	}
	return "", "", fmt.Errorf("第 %d 行：未声明的变量 %s", t.行(x), x.Name)
}

// 一元式 -x / !x / ^x / &x。
func (t *go转换) 一元式(x *ast.UnaryExpr) (string, string, error) {
	switch x.Op {
	case token.SUB:
		文, 类, err := t.式(x.X)
		if err != nil {
			return "", "", err
		}
		if 类 == "小数" {
			t.需要零点()
			return "零点减去" + t.简单化(文, "小数"), "小数", nil
		}
		if 类 != "整数" {
			return "", "", fmt.Errorf("第 %d 行：不支持对 %s 取负", t.行(x), 类)
		}
		return "0减去" + t.简单化(文, "整数"), "整数", nil
	case token.ADD:
		return t.式(x.X)
	case token.NOT:
		return "", "", fmt.Errorf("第 %d 行：逻辑取反只支持出现在 if/for 条件里（转换器做分支对调）", t.行(x))
	case token.XOR:
		return "", "", fmt.Errorf("第 %d 行：不支持按位取反 ^", t.行(x))
	case token.AND:
		return "", "", fmt.Errorf("第 %d 行：不支持取地址 &", t.行(x))
	case token.ARROW:
		return "", "", fmt.Errorf("第 %d 行：不支持 channel 接收", t.行(x))
	}
	return "", "", fmt.Errorf("第 %d 行：不支持的一元运算 %s", t.行(x), x.Op)
}

// 二元式 算术、比较、逻辑、移位。
func (t *go转换) 二元式(x *ast.BinaryExpr) (string, string, error) {
	switch x.Op {
	case token.AND, token.OR, token.XOR, token.AND_NOT:
		return "", "", fmt.Errorf("第 %d 行：不支持按位运算 %s（llvm-ir 后端把按位与/或当加减处理，四目标不一致）", t.行(x), x.Op)
	}
	级 := go优先(x.Op)
	左, 左类, err := t.子式(x.X, 级, false, x.Op)
	if err != nil {
		return "", "", err
	}
	右, 右类, err := t.子式(x.Y, 级, true, x.Op)
	if err != nil {
		return "", "", err
	}
	switch x.Op {
	case token.LAND, token.LOR:
		if 左类 != "真假" || 右类 != "真假" {
			return "", "", fmt.Errorf("第 %d 行：%s 两侧必须是条件表达式（实得 %s / %s）", t.行(x), x.Op, 左类, 右类)
		}
		字 := "并且"
		if x.Op == token.LOR {
			字 = "或者"
		}
		return 左 + 字 + 右, "真假", nil
	case token.ADD:
		if 左类 == "文本" || 右类 == "文本" {
			if 左类 != "文本" || 右类 != "文本" {
				return "", "", fmt.Errorf("第 %d 行：文本只能与文本相加（实得 %s / %s）", t.行(x), 左类, 右类)
			}
			return 左 + "连接" + 右, "文本", nil
		}
	}
	if 是比较算符(x.Op) {
		// 比较：两端类型必须相同（§1.6.2）
		if 左类 == "文本" && 右类 == "文本" {
			// 文本比较在 llvm-ir 后端是 i64 结果，写进真假变量/返回值时会多套一次 trunc；
			// 走辅助函数，让比较只出现在条件位置。
			if x.Op == token.EQL || x.Op == token.NEQ {
				函 := "同文"
				if x.Op == token.NEQ {
					函 = "异文"
				}
				t.辅助函数(函)
				return 函 + "【" + t.简单化(左, "文本") + "、" + t.简单化(右, "文本") + "】", "真假", nil
			}
			return "", "", fmt.Errorf("第 %d 行：不支持文本的大小比较（只支持 等于/不等于）", t.行(x))
		}
		if 左类 == 右类 && (左类 == "整数" || 左类 == "小数") {
			return 左 + 比较词(x.Op) + 右, "真假", nil
		}
		if 左类 == "真假" && 右类 == "真假" {
			return "", "", fmt.Errorf("第 %d 行：不支持直接比较两个真假值（请用 ！ 或改写条件）", t.行(x))
		}
		if !数字类(左类) || !数字类(右类) {
			return "", "", fmt.Errorf("第 %d 行：不支持比较 %s 与 %s", t.行(x), 左类, 右类)
		}
	}
	if 左类 == "文本" || 右类 == "文本" || 左类 == "真假" || 右类 == "真假" {
		return "", "", fmt.Errorf("第 %d 行：不支持 %s 与 %s 的 %s 运算", t.行(x), 左类, 右类, x.Op)
	}
	// 整数与小数混算（只可能来自无类型常量）：整数一侧显式提升。
	if 左类 == "小数" || 右类 == "小数" {
		左 = t.转小数(左, 左类)
		右 = t.转小数(右, 右类)
		左类, 右类 = "小数", "小数"
	}
	switch x.Op {
	case token.ADD, token.SUB, token.MUL, token.QUO, token.REM:
		字 := map[token.Token]string{
			token.ADD: "加上", token.SUB: "减去", token.MUL: "乘以",
			token.QUO: "除以", token.REM: "取余",
		}[x.Op]
		return 左 + 字 + 右, 左类, nil
	case token.SHL, token.SHR:
		字 := "左移"
		if x.Op == token.SHR {
			字 = "右移"
		}
		return 左 + 字 + t.简单化(右, "整数"), "整数", nil
	case token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ:
		return 左 + 比较词(x.Op) + 右, "真假", nil
	}
	return "", "", fmt.Errorf("第 %d 行：不支持的二元运算 %s", t.行(x), x.Op)
}

// 子式 翻一个子表达式；优先级不够就先记进临时变量——Serica 没有括号（§1.7.3）。
func (t *go转换) 子式(e ast.Expr, 上层 int, 右侧 bool, 算符 token.Token) (string, string, error) {
	文, 类, err := t.式(e)
	if err != nil {
		return "", "", err
	}
	需 := false
	if 子, ok := 去掉括号(e).(*ast.BinaryExpr); ok {
		级 := go优先(子.Op)
		if 级 < 上层 {
			需 = true
		} else if 级 == 上层 && 右侧 && (算符 == token.SUB || 算符 == token.QUO || 算符 == token.REM) {
			需 = true
		} else if 级 == 上层 && (算符 == token.LAND || 算符 == token.LOR) && 子.Op != 算符 {
			// 并且/或者不得混用（§1.6.2）：先算成临时真假值
			需 = true
		}
	} else if _, ok := 去掉括号(e).(*ast.UnaryExpr); ok && 上层 > 0 {
		需 = true
	}
	if 需 {
		文 = t.记临时(文, 类)
	}
	return 文, 类, nil
}

// 是比较算符 判断是不是比较运算。
func 是比较算符(op token.Token) bool {
	switch op {
	case token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ:
		return true
	}
	return false
}

// 比较词 Serica 的比较词。
func 比较词(op token.Token) string {
	return map[token.Token]string{
		token.EQL: "等于", token.NEQ: "不等于", token.LSS: "小于",
		token.GTR: "大于", token.LEQ: "不大于", token.GEQ: "不小于",
	}[op]
}

// 数字类 判断类型是不是整数或小数。
func 数字类(类 string) bool { return 类 == "整数" || 类 == "小数" }

// 转小数 把整数表达式提升成小数（Rust 不做隐式提升）。
func (t *go转换) 转小数(文, 类 string) string {
	if 类 == "小数" {
		return 文
	}
	if 类 != "整数" {
		return 文
	}
	if isLiteralNumber(文) {
		return 文 + ".0"
	}
	return "转换〈小数〉【" + t.简单化(文, "整数") + "】"
}

// 下标名 列表元素：Serica 下标 1 基（§8.4/§8.6），复合下标一律先落临时变量
// （否则「加上1」会粘到表达式末尾）。
func (t *go转换) 下标名(e *ast.IndexExpr) (string, error) {
	基, ok := 去掉括号(e.X).(*ast.Ident)
	if !ok {
		return "", fmt.Errorf("第 %d 行：下标只能作用在一个变量上", t.行(e))
	}
	v := t.找变量(基.Name)
	if v == nil {
		return "", fmt.Errorf("第 %d 行：未声明的变量 %s", t.行(基), 基.Name)
	}
	if !v.是列表 {
		return "", fmt.Errorf("第 %d 行：%s 不是切片，不能下标访问", t.行(基), 基.Name)
	}
	文, 类, err := t.式(e.Index)
	if err != nil {
		return "", err
	}
	if 类 != "整数" {
		return "", fmt.Errorf("第 %d 行：下标必须是整数（实得 %s）", t.行(e.Index), 类)
	}
	if isLiteralNumber(文) {
		return v.Serica + "的第" + 加一(文) + "项", nil
	}
	return v.Serica + "的第" + t.简单化(文, "整数") + "加上1项", nil
}

// ============================ 文本片段 ============================

// 文本片段 把一段 Go 文本拆成 Serica 的「…」字面量与 字符【码点】片段。
// Serica 的文本字面量没有转义（§1.2.2），换行与引号只能靠 字符 拼出来。
func (t *go转换) 文本片段(文 string) []string {
	var 出 []string
	var 缓 strings.Builder
	刷 := func() {
		if 缓.Len() > 0 {
			出 = append(出, "「"+缓.String()+"」")
			缓.Reset()
		}
	}
	for _, r := range 文 {
		switch r {
		case '\n':
			刷()
			出 = append(出, "字符【10】")
		case '\t':
			刷()
			出 = append(出, "字符【9】")
		case '\r':
			刷()
			出 = append(出, "字符【13】")
		case '「', '」', '『', '』':
			刷()
			出 = append(出, fmt.Sprintf("字符【%d】", r))
		default:
			缓.WriteRune(r)
		}
	}
	刷()
	return 出
}

// ============================ 调用 ============================

// 调用返回类型 给 推断 用：只看用户函数与几个已知内建。
func (t *go转换) 调用返回类型(call *ast.CallExpr) string {
	if id, ok := call.Fun.(*ast.Ident); ok {
		if 项, ok := t.函数表[id.Name]; ok {
			if 项.返回 == "空" {
				return ""
			}
			return 项.返回
		}
		switch id.Name {
		case "len", "int", "int64", "int32", "rune", "byte":
			return "整数"
		case "float64":
			return "小数"
		case "string":
			return "文本"
		case "append", "make":
			return "列表〈整数〉"
		}
		return ""
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		if id, ok := sel.X.(*ast.Ident); ok {
			switch id.Name {
			case "strings":
				switch sel.Sel.Name {
				case "Contains", "HasPrefix", "HasSuffix":
					return "真假"
				case "Repeat":
					return "文本"
				}
			case "fmt":
				if sel.Sel.Name == "Sprintf" {
					return "文本"
				}
			}
		}
	}
	return ""
}

// 调用式 值位置的调用。
func (t *go转换) 调用式(call *ast.CallExpr) (string, string, error) {
	if 是类型转换(call) {
		return t.转换式(call)
	}
	if id, ok := call.Fun.(*ast.Ident); ok {
		switch id.Name {
		case "len":
			return t.长度式(call)
		case "append":
			return "", "", fmt.Errorf("第 %d 行：append 只能写成「a = append(a, x)」语句", t.行(call))
		case "make":
			return "", "", fmt.Errorf("第 %d 行：make 只能出现在 var/:= 的初值位置", t.行(call))
		case "cap", "copy", "delete", "panic", "recover", "print", "println", "new", "close", "min", "max":
			return "", "", fmt.Errorf("第 %d 行：不支持内建 %s", t.行(call), id.Name)
		}
		return t.用户调用式(call, id.Name)
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		if id, ok := sel.X.(*ast.Ident); ok {
			switch id.Name {
			case "fmt":
				if sel.Sel.Name == "Sprintf" {
					return t.格式化式(call, "Sprintf")
				}
				return "", "", fmt.Errorf("第 %d 行：fmt.%s 只能作为独立语句使用", t.行(call), sel.Sel.Name)
			case "strings":
				return t.文本库式(call, sel.Sel.Name)
			case "sort":
				return "", "", fmt.Errorf("第 %d 行：sort.%s 没有返回值，只能作为独立语句", t.行(call), sel.Sel.Name)
			}
			return "", "", fmt.Errorf("第 %d 行：不支持调用 %s.%s", t.行(call), id.Name, sel.Sel.Name)
		}
	}
	return "", "", fmt.Errorf("第 %d 行：不支持的调用形式", t.行(call))
}

// 是类型转换 判断调用是不是 int(x) / float64(x) / string(x) 这类转换。
func 是类型转换(call *ast.CallExpr) bool {
	id, ok := call.Fun.(*ast.Ident)
	if !ok || len(call.Args) != 1 {
		return false
	}
	switch id.Name {
	case "int", "int64", "int32", "int16", "int8", "float64", "string", "bool", "rune", "byte":
		return true
	}
	return false
}

// 转换式 显式类型转换。
func (t *go转换) 转换式(call *ast.CallExpr) (string, string, error) {
	目 := call.Fun.(*ast.Ident).Name
	子, 子类, err := t.式(call.Args[0])
	if err != nil {
		return "", "", err
	}
	switch 目 {
	case "int", "int64", "int32", "int16", "int8", "rune", "byte":
		文, err := t.转到(子, 子类, "整数", t.行(call))
		if err != nil {
			return "", "", err
		}
		return 文, "整数", nil
	case "float64":
		文, err := t.转到(子, 子类, "小数", t.行(call))
		if err != nil {
			return "", "", err
		}
		return 文, "小数", nil
	case "string":
		if 子类 != "整数" {
			return "", "", fmt.Errorf("第 %d 行：string(x) 只支持整数转文本（实得 %s）", t.行(call), 子类)
		}
		return "文本化【" + t.简单化(子, "整数") + "】", "文本", nil
	}
	return "", "", fmt.Errorf("第 %d 行：不支持转换成 %s（Serica 侧没有对应写法）", t.行(call), 目)
}

// 长度式 len(x)。
func (t *go转换) 长度式(call *ast.CallExpr) (string, string, error) {
	if len(call.Args) != 1 {
		return "", "", fmt.Errorf("第 %d 行：len 只支持一个参数", t.行(call))
	}
	if id, ok := 去掉括号(call.Args[0]).(*ast.Ident); ok {
		if v := t.找变量(id.Name); v != nil && v.是列表 {
			return v.Serica + "的项数", "整数", nil
		}
	}
	文, 类, err := t.式(call.Args[0])
	if err != nil {
		return "", "", err
	}
	switch 类 {
	case "文本":
		return t.简单化(文, 类) + "的字数", "整数", nil
	}
	return "", "", fmt.Errorf("第 %d 行：len 只支持切片与文本（实得 %s）", t.行(call), 类)
}

// 用户调用式 调用自己定义的函数。
func (t *go转换) 用户调用式(call *ast.CallExpr, 名 string) (string, string, error) {
	项, ok := t.函数表[名]
	if !ok {
		return "", "", fmt.Errorf("第 %d 行：调用了未定义的函数 %s", t.行(call), 名)
	}
	if 项.返回 == "空" {
		return "", "", fmt.Errorf("第 %d 行：没有返回值的函数 %s 不能用在表达式里", t.行(call), 名)
	}
	实参, err := t.实参表(call, 项)
	if err != nil {
		return "", "", err
	}
	return 项.Serica + "【" + strings.Join(实参, "、") + "】", 项.返回, nil
}

// 实参表 逐个实参转换到形参类型。
func (t *go转换) 实参表(call *ast.CallExpr, 项 *go函数项) ([]string, error) {
	if len(call.Args) != len(项.参数) {
		return nil, fmt.Errorf("第 %d 行：函数 %s 需要 %d 个参数，这里给了 %d 个",
			t.行(call), 项.源名, len(项.参数), len(call.Args))
	}
	var 出 []string
	for i, a := range call.Args {
		if 项.参数[i].类型 == "列表〈整数〉" {
			// 切片实参：只接受一个切片变量（Serica 侧的列表形参是引用，只能读）
			名, 好 := t.列表名(a)
			if !好 {
				return nil, fmt.Errorf("第 %d 行：实参 %d 需要一个 []int 切片变量", t.行(a), i+1)
			}
			出 = append(出, 名)
			continue
		}
		文, 类, err := t.式(a)
		if err != nil {
			return nil, err
		}
		文, err = t.转到(文, 类, 项.参数[i].类型, t.行(a))
		if err != nil {
			return nil, err
		}
		出 = append(出, 文)
	}
	return 出, nil
}

// 调用句 语句位置的调用。
func (t *go转换) 调用句(call *ast.CallExpr) (string, error) {
	if id, ok := call.Fun.(*ast.Ident); ok {
		if _, 有 := t.函数表[id.Name]; 有 {
			项 := t.函数表[id.Name]
			实参, err := t.实参表(call, 项)
			if err != nil {
				return "", err
			}
			return t.收(项.Serica + "【" + strings.Join(实参, "、") + "】。"), nil
		}
		switch id.Name {
		case "panic":
			return "", fmt.Errorf("第 %d 行：不支持 panic", t.行(call))
		}
		return "", fmt.Errorf("第 %d 行：调用了未定义的函数 %s", t.行(call), id.Name)
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", fmt.Errorf("第 %d 行：不支持的调用形式", t.行(call))
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", fmt.Errorf("第 %d 行：不支持的调用形式", t.行(call))
	}
	switch id.Name {
	case "fmt":
		switch sel.Sel.Name {
		case "Println", "Print", "Printf":
			return t.输出句(call, sel.Sel.Name)
		case "Sprintf":
			return "", fmt.Errorf("第 %d 行：fmt.Sprintf 的结果没有使用（它没有副作用）", t.行(call))
		case "Fprintf", "Fprintln", "Fprint", "Scanf", "Scan", "Sscan":
			return "", fmt.Errorf("第 %d 行：不支持 fmt.%s", t.行(call), sel.Sel.Name)
		}
		return "", fmt.Errorf("第 %d 行：不支持 fmt.%s", t.行(call), sel.Sel.Name)
	case "sort":
		if sel.Sel.Name != "Ints" {
			return "", fmt.Errorf("第 %d 行：不支持 sort.%s（白名单只有 sort.Ints；带闭包的 Slice/Sort 未覆盖）",
				t.行(call), sel.Sel.Name)
		}
		return t.排序句(call)
	case "strings":
		return "", fmt.Errorf("第 %d 行：strings.%s 没有副作用，不能独立成句", t.行(call), sel.Sel.Name)
	}
	return "", fmt.Errorf("第 %d 行：不支持调用 %s.%s", t.行(call), id.Name, sel.Sel.Name)
}

// ============================ 输出（fmt） ============================

// 输出项 一个输出实参翻成文本表达式。
func (t *go转换) 输出项(e ast.Expr) (string, string, error) {
	文, 类, err := t.式(e)
	if err != nil {
		return "", "", err
	}
	switch 类 {
	case "文本":
		return t.简单化(文, "文本"), 类, nil
	case "整数":
		return "文本化【" + t.简单化(文, "整数") + "】", 类, nil
	case "真假":
		t.辅助函数("布尔文")
		return t.记临时("布尔文【"+t.简单化(文, "真假")+"】", "文本"), 类, nil
	case "小数":
		return "", "", fmt.Errorf("第 %d 行：不能直接输出小数：四个后端对 文本化【小数】 的写法不一致"+
			"（llvm-ir 给 1.0、其余给 1），Go 的 %%v 又是最短往返表示；请用 fmt.Printf 的 %%.Nf", t.行(e))
	}
	return "", "", fmt.Errorf("第 %d 行：不支持输出 %s", t.行(e), 类)
}

// 输出句 fmt.Println / Print / Printf → 往 输出值 文本缓冲追加。
func (t *go转换) 输出句(call *ast.CallExpr, 式名 string) (string, error) {
	var 片 []string
	if 式名 == "Printf" {
		if len(call.Args) == 0 {
			return "", fmt.Errorf("第 %d 行：fmt.Printf 至少需要格式串", t.行(call))
		}
		格式, ok := call.Args[0].(*ast.BasicLit)
		if !ok || 格式.Kind != token.STRING {
			return "", fmt.Errorf("第 %d 行：fmt.Printf 的格式串必须是字面量（变量格式串需要运行时解析，未覆盖）", t.行(call))
		}
		串, err := strconv.Unquote(格式.Value)
		if err != nil {
			return "", fmt.Errorf("第 %d 行：格式串解析失败：%v", t.行(格式), err)
		}
		项们, err := 解析Go格式串(串, t.行(call))
		if err != nil {
			return "", err
		}
		实参 := call.Args[1:]
		用 := 0
		for _, 项 := range 项们 {
			if 项.类 == "文" {
				片 = append(片, t.文本片段(项.文)...)
				continue
			}
			if 用 >= len(实参) {
				return "", fmt.Errorf("第 %d 行：printf 格式串要求的参数比实际给的多", 项.行)
			}
			文, err := t.格式化(项, 实参[用])
			用++
			if err != nil {
				return "", err
			}
			片 = append(片, 文)
		}
		if 用 < len(实参) {
			return "", fmt.Errorf("第 %d 行：printf 给了多余的参数（格式串只用到 %d 个）", t.行(call), 用)
		}
	} else {
		var 前类 string
		for i, a := range call.Args {
			文, 类, err := t.输出项(a)
			if err != nil {
				return "", err
			}
			// Go 的规则：Println 一律用空格分隔；Print 只在两侧都不是文本时插空格。
			if i > 0 {
				if 式名 == "Println" || (前类 != "文本" && 类 != "文本") {
					片 = append(片, "「 」")
				}
			}
			片 = append(片, 文)
			前类 = 类
		}
		if 式名 == "Println" {
			片 = append(片, "字符【10】")
		} else if len(片) == 0 {
			return t.收(""), nil
		}
	}
	t.输出次数++
	t.末次换行 = len(片) > 0 && 片[len(片)-1] == "字符【10】"
	if len(片) == 0 {
		t.末次换行 = false
		return t.收(""), nil
	}
	return t.收(go输出变量 + "记为" + go输出变量 + "连接" + strings.Join(片, "连接") + "。"), nil
}

// 格式化式 fmt.Sprintf → 文本值。
func (t *go转换) 格式化式(call *ast.CallExpr, 式名 string) (string, string, error) {
	if len(call.Args) == 0 {
		return "", "", fmt.Errorf("第 %d 行：fmt.Sprintf 至少需要格式串", t.行(call))
	}
	格式, ok := call.Args[0].(*ast.BasicLit)
	if !ok || 格式.Kind != token.STRING {
		return "", "", fmt.Errorf("第 %d 行：fmt.Sprintf 的格式串必须是字面量", t.行(call))
	}
	串, err := strconv.Unquote(格式.Value)
	if err != nil {
		return "", "", fmt.Errorf("第 %d 行：格式串解析失败：%v", t.行(格式), err)
	}
	项们, err := 解析Go格式串(串, t.行(call))
	if err != nil {
		return "", "", err
	}
	实参 := call.Args[1:]
	用 := 0
	var 片 []string
	for _, 项 := range 项们 {
		if 项.类 == "文" {
			片 = append(片, t.文本片段(项.文)...)
			continue
		}
		if 用 >= len(实参) {
			return "", "", fmt.Errorf("第 %d 行：格式串要求的参数比实际给的多", 项.行)
		}
		文, err := t.格式化(项, 实参[用])
		用++
		if err != nil {
			return "", "", err
		}
		片 = append(片, 文)
	}
	if 用 < len(实参) {
		return "", "", fmt.Errorf("第 %d 行：给了多余的参数（格式串只用到 %d 个）", t.行(call), 用)
	}
	if len(片) == 0 {
		return "「」", "文本", nil
	}
	return strings.Join(片, "连接"), "文本", nil
}

// ============================ 格式串 ============================

type go格式项 struct {
	类   string // 文 / 参
	文   string
	转换  byte
	宽   int
	左对齐 bool
	零填  bool
	精度  int
	有精度 bool
	行   int
}

// 解析Go格式串 支持 %[flags][width][.prec]conv，conv ∈ d s v t f c %。
func 解析Go格式串(格式 string, 行 int) ([]go格式项, error) {
	var 出 []go格式项
	var 缓 strings.Builder
	i := 0
	for i < len(格式) {
		c := 格式[i]
		if c != '%' {
			缓.WriteByte(c)
			i++
			continue
		}
		if i+1 < len(格式) && 格式[i+1] == '%' {
			缓.WriteByte('%')
			i += 2
			continue
		}
		if 缓.Len() > 0 {
			出 = append(出, go格式项{类: "文", 文: 缓.String(), 行: 行})
			缓.Reset()
		}
		i++
		项 := go格式项{类: "参", 行: 行, 精度: 6}
		for i < len(格式) {
			if 格式[i] == '-' {
				项.左对齐 = true
				i++
				continue
			}
			if 格式[i] == '0' {
				项.零填 = true
				i++
				continue
			}
			if 格式[i] == '+' || 格式[i] == ' ' || 格式[i] == '#' {
				return nil, fmt.Errorf("第 %d 行：不支持格式标志「%c」", 行, 格式[i])
			}
			break
		}
		for i < len(格式) && 格式[i] >= '0' && 格式[i] <= '9' {
			项.宽 = 项.宽*10 + int(格式[i]-'0')
			i++
		}
		if i < len(格式) && 格式[i] == '.' {
			i++
			项.有精度 = true
			项.精度 = 0
			for i < len(格式) && 格式[i] >= '0' && 格式[i] <= '9' {
				项.精度 = 项.精度*10 + int(格式[i]-'0')
				i++
			}
		}
		if i >= len(格式) {
			return nil, fmt.Errorf("第 %d 行：格式串在「%%」之后意外结束", 行)
		}
		项.转换 = 格式[i]
		i++
		switch 项.转换 {
		case 'd', 'v', 's', 't', 'f', 'c':
		case 'x', 'X', 'o', 'e', 'E', 'g', 'G', 'q', 'b', 'p':
			return nil, fmt.Errorf("第 %d 行：不支持格式「%%%c」（只支持 %%d %%s %%v %%t %%f %%c，含宽度与精度）", 行, 项.转换)
		default:
			return nil, fmt.Errorf("第 %d 行：不认识的格式转换「%%%c」", 行, 项.转换)
		}
		出 = append(出, 项)
	}
	if 缓.Len() > 0 {
		出 = append(出, go格式项{类: "文", 文: 缓.String(), 行: 行})
	}
	return 出, nil
}

// 格式化 把一个实参按格式项翻成文本表达式。
func (t *go转换) 格式化(项 go格式项, 参 ast.Expr) (string, error) {
	文, 类, err := t.式(参)
	if err != nil {
		return "", err
	}
	var 结果 string
	转换 := 项.转换
	if 转换 == 'v' {
		// %v 按值的类型走：整数→十进制，文本→原样，真假→true/false
		switch 类 {
		case "整数":
			转换 = 'd'
		case "文本":
			转换 = 's'
		case "真假":
			转换 = 't'
		default:
			return "", fmt.Errorf("第 %d 行：%%v 只支持整数、文本、真假（%s），小数请用 %%.Nf", 项.行, 类)
		}
	}
	switch 转换 {
	case 'd':
		if 类 != "整数" {
			文, err = t.转到(文, 类, "整数", 项.行)
			if err != nil {
				return "", err
			}
		}
		结果 = "文本化【" + t.简单化(文, "整数") + "】"
	case 'f':
		if 类 != "小数" {
			文, err = t.转到(文, 类, "小数", 项.行)
			if err != nil {
				return "", err
			}
		}
		位 := 6
		if 项.有精度 {
			位 = 项.精度
		}
		t.辅助函数("定点")
		结果 = t.记临时("定点【"+t.简单化(文, "小数")+"、"+strconv.Itoa(位)+"】", "文本")
	case 's':
		if 类 != "文本" {
			return "", fmt.Errorf("第 %d 行：%%s 需要一个文本参数（实得 %s）", 项.行, 类)
		}
		结果 = t.简单化(文, "文本")
	case 't':
		if 类 != "真假" {
			return "", fmt.Errorf("第 %d 行：%%t 需要一个真假参数（实得 %s）", 项.行, 类)
		}
		t.辅助函数("布尔文")
		结果 = t.记临时("布尔文【"+t.简单化(文, "真假")+"】", "文本")
	case 'c':
		if 类 != "整数" {
			文, err = t.转到(文, 类, "整数", 项.行)
			if err != nil {
				return "", err
			}
		}
		结果 = t.记临时("字符【"+t.简单化(文, "整数")+"】", "文本")
	default:
		return "", fmt.Errorf("第 %d 行：不支持的格式转换「%%%c」", 项.行, 项.转换)
	}
	if 项.宽 <= 0 {
		return 结果, nil
	}
	结果 = t.简单化(结果, "文本")
	宽 := strconv.Itoa(项.宽)
	switch {
	case 项.零填 && 项.左对齐 == false && 转换 != 's':
		t.辅助函数("补零")
		return t.记临时("补零【"+结果+"、"+宽+"】", "文本"), nil
	case 项.左对齐:
		t.辅助函数("补右")
		return t.记临时("补右【"+结果+"、"+宽+"】", "文本"), nil
	}
	t.辅助函数("补宽")
	return t.记临时("补宽【"+结果+"、"+宽+"】", "文本"), nil
}

// ============================ 文本库 ============================

// 文本库式 strings.X。
func (t *go转换) 文本库式(call *ast.CallExpr, 名 string) (string, string, error) {
	对 := func(个数 int) error {
		if len(call.Args) != 个数 {
			return fmt.Errorf("第 %d 行：strings.%s 需要 %d 个参数，这里给了 %d 个",
				t.行(call), 名, 个数, len(call.Args))
		}
		return nil
	}
	switch 名 {
	case "Contains", "HasPrefix", "HasSuffix", "Repeat":
	case "ToUpper", "ToLower", "TrimSpace", "Fields", "Split", "Join", "Index", "Replace", "Compare":
		return "", "", fmt.Errorf("第 %d 行：不支持 strings.%s（未覆盖；文本大小写/切分需要逐字符映射）", t.行(call), 名)
	default:
		return "", "", fmt.Errorf("第 %d 行：不支持 strings.%s（白名单：Contains、HasPrefix、HasSuffix、Repeat）", t.行(call), 名)
	}
	switch 名 {
	case "Repeat":
		if err := 对(2); err != nil {
			return "", "", err
		}
		文, 类, err := t.式(call.Args[0])
		if err != nil {
			return "", "", err
		}
		if 类 != "文本" {
			return "", "", fmt.Errorf("第 %d 行：strings.Repeat 的第一个参数必须是文本（实得 %s）", t.行(call), 类)
		}
		次, 次类, err := t.式(call.Args[1])
		if err != nil {
			return "", "", err
		}
		if 次类 != "整数" {
			return "", "", fmt.Errorf("第 %d 行：strings.Repeat 的次数必须是整数（实得 %s）", t.行(call), 次类)
		}
		if isLiteralNumber(次) {
			n, _ := strconv.Atoi(次)
			if n < 0 {
				return "", "", fmt.Errorf("第 %d 行：strings.Repeat 的次数不能为负", t.行(call))
			}
		}
		t.辅助函数("重复")
		return "重复【" + t.简单化(文, "文本") + "、" + t.简单化(次, "整数") + "】", "文本", nil
	case "Contains":
		if err := 对(2); err != nil {
			return "", "", err
		}
		文, 类, err := t.式(call.Args[0])
		if err != nil {
			return "", "", err
		}
		子, 子类, err := t.式(call.Args[1])
		if err != nil {
			return "", "", err
		}
		if 类 != "文本" || 子类 != "文本" {
			return "", "", fmt.Errorf("第 %d 行：strings.Contains 需要两个文本参数（实得 %s / %s）", t.行(call), 类, 子类)
		}
		t.辅助函数("含子")
		return "含子【" + t.简单化(文, "文本") + "、" + t.简单化(子, "文本") + "】", "真假", nil
	}
	// HasPrefix / HasSuffix
	if err := 对(2); err != nil {
		return "", "", err
	}
	文, 类, err := t.式(call.Args[0])
	if err != nil {
		return "", "", err
	}
	子, 子类, err := t.式(call.Args[1])
	if err != nil {
		return "", "", err
	}
	if 类 != "文本" || 子类 != "文本" {
		return "", "", fmt.Errorf("第 %d 行：strings.%s 需要两个文本参数（实得 %s / %s）", t.行(call), 名, 类, 子类)
	}
	函 := "有前缀"
	if 名 == "HasSuffix" {
		函 = "有后缀"
	}
	t.辅助函数(函)
	return 函 + "【" + t.简单化(文, "文本") + "、" + t.简单化(子, "文本") + "】", "真假", nil
}

// ============================ 排序 ============================

// 排序句 sort.Ints(x)：生成一个专用排序函数（列表形参在 Rust 目标上不可变，
// 所以函数体直接操作那个篇级全局变量），再调用它。
func (t *go转换) 排序句(call *ast.CallExpr) (string, error) {
	if len(call.Args) != 1 {
		return "", fmt.Errorf("第 %d 行：sort.Ints 只支持一个参数", t.行(call))
	}
	id, ok := 去掉括号(call.Args[0]).(*ast.Ident)
	if !ok {
		return "", fmt.Errorf("第 %d 行：sort.Ints 的参数必须是一个切片变量", t.行(call))
	}
	v := t.找变量(id.Name)
	if v == nil || !v.是列表 {
		return "", fmt.Errorf("第 %d 行：sort.Ints 的参数必须是 []int 变量", t.行(call))
	}
	名 := t.占名("排序" + 序号词[len(t.额外函数)%len(序号词)] + 序号词[(len(t.额外函数)/10)%len(序号词)])
	序 := t.临时变量("整数")
	值 := t.临时变量("整数")
	位 := t.临时变量("整数")
	升 := t.临时变量("整数")
	var b strings.Builder
	b.WriteString("函数：" + 名 + "，结果为空。\n")
	b.WriteString(序 + "记为2。\n")
	b.WriteString("循环：只要" + 序 + "不大于" + v.Serica + "的项数。\n")
	b.WriteString(值 + "记为" + v.Serica + "的第" + 序 + "项。\n")
	b.WriteString(位 + "记为" + 序 + "减去1。\n")
	b.WriteString("循环：只要" + 位 + "不小于1并且" + v.Serica + "的第" + 位 + "项大于" + 值 + "。\n")
	b.WriteString(升 + "记为" + 位 + "加上1。\n")
	b.WriteString(v.Serica + "的第" + 升 + "项记为" + v.Serica + "的第" + 位 + "项。\n")
	b.WriteString(位 + "记为" + 位 + "减去1。\n")
	b.WriteString("段结束。\n")
	b.WriteString(升 + "记为" + 位 + "加上1。\n")
	b.WriteString(v.Serica + "的第" + 升 + "项记为" + 值 + "。\n")
	b.WriteString(序 + "记为" + 序 + "加上1。\n")
	b.WriteString("段结束。\n")
	b.WriteString("段结束。\n")
	t.额外函数 = append(t.额外函数, b.String())
	return t.收(名 + "【】。"), nil
}

// ============================ 类型转换 ============================

// 转到 把表达式的值从源类型转成目标类型。
func (t *go转换) 转到(文, 源, 目标 string, 行 int) (string, error) {
	if 源 == 目标 || 目标 == "" || 源 == "" {
		return 文, nil
	}
	switch {
	case 源 == "整数" && 目标 == "小数":
		if isLiteralNumber(文) {
			return 文 + ".0", nil
		}
		return "转换〈小数〉【" + t.简单化(文, "整数") + "】", nil
	case 源 == "小数" && 目标 == "整数":
		return "转换〈整数〉【" + t.简单化(文, "小数") + "】", nil
	case 源 == "真假" && 目标 == "整数":
		return "转换〈整数〉【" + t.简单化(文, "真假") + "】", nil
	case 源 == "真假" && 目标 == "文本":
		t.辅助函数("布尔文")
		return "布尔文【" + t.简单化(文, "真假") + "】", nil
	}
	return "", fmt.Errorf("第 %d 行：无法把 %s 转换成 %s", 行, 源, 目标)
}
