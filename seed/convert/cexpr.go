// C 前端的表达式与语句发射（T-M7-02）。
package convert

import (
	"fmt"
	"strconv"
	"strings"
)

// ============================ 函数 ============================

// 发射函数 生成一个 C 函数对应的 Serica 函数段。
func (t *c转换) 发射函数(项 *c函数项) (string, error) {
	t.当前 = 项
	t.循环深度 = 1 // 「函数」段占一层容器段，函数体内最多再嵌 2 层循环
	结果 := 项.返回
	if 结果 == "空" {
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
	// 形参是 Serica 参数（不许重新赋值，§1.9.2），函数体一律用全局副本。
	for _, p := range 项.参数 {
		v := t.变量(项.Serica+"_"+p.C名, p.C名, p.类型, false, nil)
		b.WriteString(v.Serica + "记为" + p.Serica + "。\n")
	}
	体, err := t.句组(项.体)
	if err != nil {
		return "", err
	}
	b.WriteString(体)
	if 结果 != "空" && !以返回结尾(项.体) {
		switch 结果 {
		case "小数":
			b.WriteString("返回0.0。\n")
		case "文本":
			b.WriteString("返回「」。\n")
		default:
			b.WriteString("返回0。\n")
		}
	}
	b.WriteString("段结束。\n")
	t.当前 = nil
	return b.String(), nil
}

// 以返回结尾 判断语句列表最后一条是否是 return。
func 以返回结尾(体 []*c句) bool {
	if len(体) == 0 {
		return false
	}
	s := 体[len(体)-1]
	return s.类 == "返回"
}

// ============================ 表达式 ============================

// c优先 返回二元算符在 Serica 里的结合优先级（§1.7）：乘除取余 2，加减 1，其余 0。
func c优先(算 string) int {
	switch 算 {
	case "*", "/", "%":
		return 2
	case "+", "-":
		return 1
	}
	return 0
}

// 式 翻一个 C 表达式，返回 Serica 文本与类型。
func (t *c转换) 式(e *c式) (string, string, error) {
	switch e.类 {
	case "整数":
		return strconv.FormatInt(e.整, 10), "整数", nil
	case "小数":
		return 小数文本(e.小), "小数", nil
	case "文本":
		段 := t.文本片段(e.文)
		if len(段) == 0 {
			return "「」", "文本", nil
		}
		return strings.Join(段, "连接"), "文本", nil
	case "名":
		文, 类, err := t.取名字(e)
		return 文, 类, err
	case "调用":
		return t.调用式(e)
	case "成员":
		// 记录字段访问（§1.8.3）：`s.a` → `s的a`
		基, 基类, err := t.式(e.左)
		if err != nil {
			return "", "", err
		}
		型 := ""
		if 记 := t.找记录(基类); 记 != nil {
			for _, 字 := range 记.字段 {
				if t.占名(字.名) == t.占名(e.名) || 字.名 == e.名 {
					型 = t.字段类型(字.基)
					break
				}
			}
		}
		if 型 == "" {
			return "", "", fmt.Errorf("第 %d 行：记录里没有字段「%s」（基类型 %s）", e.行, e.名, 基类)
		}
		return 基 + "的" + t.固定名(e.名), 型, nil
	case "下标":
		文, err := t.下标名(e)
		return 文, "整数", err
	case "一元":
		return t.一元式(e)
	case "后缀":
		return "", "", fmt.Errorf("第 %d 行：++/-- 只能单独作语句（不能出现在表达式里）", e.行)
	case "二元":
		return t.二元式(e)
	case "三元":
		return t.三元式(e)
	case "转换":
		子, 子类, err := t.式(e.左)
		if err != nil {
			return "", "", err
		}
		目 := e.文
		if 目 == "字符" {
			目 = "整数"
		}
		if 目 == "空" || 目 == "真假" {
			return "", "", fmt.Errorf("第 %d 行：不支持转换成 %s", e.行, 目)
		}
		文, err := t.转到(子, 子类, 目, e.行)
		if err != nil {
			return "", "", err
		}
		return 文, 目, nil
	case "赋值":
		return "", "", fmt.Errorf("第 %d 行：赋值不是合法的表达式位置（Serica 只有赋值语句）", e.行)
	case "逗号":
		return "", "", fmt.Errorf("第 %d 行：不支持逗号表达式", e.行)
	}
	return "", "", fmt.Errorf("第 %d 行：不支持的表达式 %s", e.行, e.类)
}

// 小数文本 小数常量一律带小数点（Rust 不做隐式数值提升）。
func 小数文本(v float64) string {
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	// 科学计数法在 Serica 里不是合法字面量，展开成定点写法
	if strings.ContainsAny(s, "eE") {
		s = strconv.FormatFloat(v, 'f', -1, 64)
	}
	return s
}

func (t *c转换) 取名字(e *c式) (string, string, error) {
	v := t.找变量(e.名)
	if v == nil {
		if 项, ok := t.函数表[e.名]; ok {
			return "", "", fmt.Errorf("第 %d 行：函数 %s 只能被调用，不能当值使用", e.行, 项.C名)
		}
		return "", "", fmt.Errorf("第 %d 行：未声明的变量 %s", e.行, e.名)
	}
	if v.是数组 {
		return "", "", fmt.Errorf("第 %d 行：数组 %s 只能通过下标使用", e.行, e.名)
	}
	return v.Serica, v.类型, nil
}

// 一元式 处理 -x 与 ++/--（作为值使用时明确报错）。
func (t *c转换) 一元式(e *c式) (string, string, error) {
	switch e.算 {
	case "-":
		子, 类, err := t.式(e.左)
		if err != nil {
			return "", "", err
		}
		if 类 == "小数" {
			t.需要零点()
			子 = t.简单化(子, "小数")
			return "零点减去" + 子, "小数", nil
		}
		if 类 != "整数" {
			return "", "", fmt.Errorf("第 %d 行：不支持对 %s 取负", e.行, 类)
		}
		子 = t.简单化(子, "整数")
		return "0减去" + 子, "整数", nil
	case "!":
		return "", "", fmt.Errorf("第 %d 行：逻辑取反只支持出现在 if/while 条件里（转换器做分支对调）", e.行)
	case "~":
		return "", "", fmt.Errorf("第 %d 行：不支持按位取反 ~（按位运算在 llvm-ir 后端不一致）", e.行)
	case "++", "--":
		return "", "", fmt.Errorf("第 %d 行：++/-- 只能单独作语句", e.行)
	}
	return "", "", fmt.Errorf("第 %d 行：不支持的一元运算「%s」", e.行, e.算)
}

// 转小数 把整数表达式提升成小数（Rust 不做隐式提升）。
func (t *c转换) 转小数(文, 类 string) string {
	if 类 == "小数" {
		return 文
	}
	return "转换〈小数〉【" + t.简单化(文, "整数") + "】"
}

// 二元式 算术、比较、逻辑、移位。
func (t *c转换) 二元式(e *c式) (string, string, error) {
	算 := e.算
	switch 算 {
	case "&", "|", "^":
		return "", "", fmt.Errorf("第 %d 行：不支持按位运算「%s」（llvm-ir 后端把按位与/或当加减处理，结果不一致）", e.行, 算)
	}
	级 := c优先(算)
	左, 左类, err := t.子式(e.左, 级, false, 算)
	if err != nil {
		return "", "", err
	}
	右, 右类, err := t.子式(e.右, 级, true, 算)
	if err != nil {
		return "", "", err
	}
	// 逻辑与/或：两侧都能是 真假
	if 算 == "&&" || 算 == "||" {
		if 左类 != "真假" || 右类 != "真假" {
			return "", "", fmt.Errorf("第 %d 行：「%s」两侧必须是条件表达式（实得 %s / %s）", e.行, 算, 左类, 右类)
		}
		if 算 == "&&" {
			return 左 + "并且" + 右, "真假", nil
		}
		return 左 + "或者" + 右, "真假", nil
	}
	// 文本拼接
	if 算 == "+" && (左类 == "文本" || 右类 == "文本") {
		if 左类 != "文本" || 右类 != "文本" {
			return "", "", fmt.Errorf("第 %d 行：文本只能与文本相加（C 里这是指针运算）", e.行)
		}
		return 左 + "连接" + 右, "文本", nil
	}
	if 左类 == "文本" || 右类 == "文本" || 左类 == "真假" || 右类 == "真假" {
		return "", "", fmt.Errorf("第 %d 行：不支持 %s 与 %s 的「%s」运算", e.行, 左类, 右类, 算)
	}
	// 混合数值：整型一侧显式提升成小数
	if 左类 == "小数" || 右类 == "小数" {
		左 = t.转小数(左, 左类)
		右 = t.转小数(右, 右类)
		左类, 右类 = "小数", "小数"
	}
	switch 算 {
	case "+", "-", "*", "/", "%":
		字 := map[string]string{"+": "加上", "-": "减去", "*": "乘以", "/": "除以", "%": "取余"}[算]
		return 左 + 字 + 右, 左类, nil
	case "<<", ">>":
		字 := map[string]string{"<<": "左移", ">>": "右移"}[算]
		return 左 + 字 + t.简单化(右, "整数"), "整数", nil
	case "==", "!=", "<", ">", "<=", ">=":
		字 := map[string]string{
			"==": "等于", "!=": "不等于", "<": "小于", ">": "大于",
			"<=": "不大于", ">=": "不小于",
		}[算]
		return 左 + 字 + 右, "真假", nil
	}
	return "", "", fmt.Errorf("第 %d 行：不支持的二元运算「%s」", e.行, 算)
}

// 子式 翻一个子表达式；优先级不够就先记进临时变量——Serica 没有括号（§1.7.4）。
func (t *c转换) 子式(e *c式, 上层 int, 右侧 bool, 算符 string) (string, string, error) {
	文, 类, err := t.式(e)
	if err != nil {
		return "", "", err
	}
	需 := false
	switch e.类 {
	case "二元":
		级 := c优先(e.算)
		if 级 < 上层 {
			需 = true
		} else if 级 == 上层 && 右侧 && (算符 == "-" || 算符 == "/" || 算符 == "%") {
			需 = true
		}
	case "一元":
		if 上层 > 0 {
			需 = true
		}
	case "三元":
		if 上层 > 0 {
			需 = true
		}
	}
	if 需 {
		文 = t.记临时(文, 类)
	}
	return 文, 类, nil
}

// 三元式 三目运算：落成条件句 + 临时变量。
func (t *c转换) 三元式(e *c式) (string, string, error) {
	左, 左类, err := t.式(e.左)
	if err != nil {
		return "", "", err
	}
	右, 右类, err := t.式(e.右)
	if err != nil {
		return "", "", err
	}
	类 := 左类
	if 左类 == "整数" && 右类 == "小数" {
		左 = t.简单化(左, "整数")
		左 = "转换〈小数〉【" + 左 + "】"
		类 = "小数"
	} else if 左类 == "小数" && 右类 == "整数" {
		右 = "转换〈小数〉【" + t.简单化(右, "整数") + "】"
	} else if 左类 != 右类 {
		return "", "", fmt.Errorf("第 %d 行：三目的两个分支类型不同（%s / %s）", e.行, 左类, 右类)
	}
	名 := t.临时变量(类)
	条件 := e.三
	真体, 假体 := 左, 右
	if 反 := 取反(条件); 反 != nil {
		条件 = 反
		真体, 假体 = 假体, 真体
	}
	文, _, err := t.式(条件)
	if err != nil {
		return "", "", err
	}
	t.前置 = append(t.前置, "如果"+文+"，"+名+"记为"+真体+"；否则，"+名+"记为"+假体+"。\n")
	return 名, 类, nil
}

// 下标名 数组元素：Serica 下标 1 基（§8.4/§8.6），复合下标一律先落临时变量
// （否则「加上1」会粘到表达式末尾）。
func (t *c转换) 下标名(e *c式) (string, error) {
	var 下标们 []*c式
	cur := e
	for cur.类 == "下标" {
		下标们 = append([]*c式{cur.右}, 下标们...)
		cur = cur.左
	}
	if cur.类 != "名" {
		return "", fmt.Errorf("第 %d 行：下标只能作用在数组名上", e.行)
	}
	v := t.找变量(cur.名)
	if v == nil {
		return "", fmt.Errorf("第 %d 行：未声明的数组 %s", e.行, cur.名)
	}
	if !v.是数组 {
		return "", fmt.Errorf("第 %d 行：%s 不是数组，不能下标访问", e.行, cur.名)
	}
	if len(下标们) != len(v.维) {
		return "", fmt.Errorf("第 %d 行：数组 %s 是 %d 维，这里给了 %d 个下标",
			e.行, cur.名, len(v.维), len(下标们))
	}
	平 := ""
	for i, 下 := range 下标们 {
		文, 类, err := t.式(下)
		if err != nil {
			return "", err
		}
		if 类 != "整数" {
			return "", fmt.Errorf("第 %d 行：数组下标必须是整数（实得 %s）", 下.行, 类)
		}
		文 = t.简单化(文, "整数")
		if i == 0 {
			平 = 文
			continue
		}
		平 = t.记临时(平+"乘以"+strconv.Itoa(v.维[i])+"加上"+文, "整数")
	}
	if isLiteralNumber(平) {
		return v.Serica + "的第" + 加一(平) + "项", nil
	}
	return v.Serica + "的第" + t.简单化(平, "整数") + "加上1项", nil
}

// ============================ 文本片段 ============================

// 文本片段 把一段 C 文本拆成 Serica 的「…」字面量与 字符【码点】片段。
// Serica 的文本字面量没有转义（§1.2.2），换行与引号只能靠 字符 拼出来。
func (t *c转换) 文本片段(文 string) []string {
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

// ============================ 调用与输出 ============================

// 调用句 语句位置的函数调用。
func (t *c转换) 调用句(e *c式) (string, error) {
	switch e.名 {
	case "printf":
		return t.printf句(e)
	case "puts":
		if len(e.参) != 1 {
			return "", fmt.Errorf("第 %d 行：puts 需要一个参数", e.行)
		}
		文, 类, err := t.式(e.参[0])
		if err != nil {
			return "", err
		}
		if 类 != "文本" {
			return "", fmt.Errorf("第 %d 行：puts 只支持文本参数（实得 %s）", e.行, 类)
		}
		文 = t.简单化(文, "文本")
		return t.收(c输出变量 + "记为" + c输出变量 + "连接" + 文 + "连接换行符。"), nil
	case "putchar":
		if len(e.参) != 1 {
			return "", fmt.Errorf("第 %d 行：putchar 需要一个参数", e.行)
		}
		文, 类, err := t.式(e.参[0])
		if err != nil {
			return "", err
		}
		if 类 != "整数" {
			return "", fmt.Errorf("第 %d 行：putchar 只支持整数参数（实得 %s）", e.行, 类)
		}
		文 = t.简单化(文, "整数")
		return t.收(c输出变量 + "记为" + c输出变量 + "连接字符【" + 文 + "】。"), nil
	case "scanf", "getchar", "gets", "fgets", "fscanf":
		return "", fmt.Errorf("第 %d 行：不支持 %s（Serica 侧没有等价的输入内建）", e.行, e.名)
	}
	项, ok := t.函数表[e.名]
	if !ok {
		return "", fmt.Errorf("第 %d 行：调用了未定义的函数 %s", e.行, e.名)
	}
	if len(e.参) != len(项.参数) {
		return "", fmt.Errorf("第 %d 行：函数 %s 需要 %d 个参数，这里给了 %d 个",
			e.行, e.名, len(项.参数), len(e.参))
	}
	var 实参 []string
	for i, a := range e.参 {
		文, 类, err := t.式(a)
		if err != nil {
			return "", err
		}
		文, err = t.转到(文, 类, 项.参数[i].类型, a.行)
		if err != nil {
			return "", err
		}
		实参 = append(实参, 文)
	}
	调用 := 项.Serica + "【" + strings.Join(实参, "、") + "】"
	return t.收(调用 + "。"), nil
}

// 调用式 值位置的函数调用。
func (t *c转换) 调用式(e *c式) (string, string, error) {
	switch e.名 {
	case "printf", "puts", "putchar":
		return "", "", fmt.Errorf("第 %d 行：%s 只能作为独立语句使用", e.行, e.名)
	}
	项, ok := t.函数表[e.名]
	if !ok {
		return "", "", fmt.Errorf("第 %d 行：调用了未定义的函数 %s", e.行, e.名)
	}
	if 项.返回 == "空" {
		return "", "", fmt.Errorf("第 %d 行：void 函数 %s 的调用不能用在表达式里", e.行, e.名)
	}
	if len(e.参) != len(项.参数) {
		return "", "", fmt.Errorf("第 %d 行：函数 %s 需要 %d 个参数，这里给了 %d 个",
			e.行, e.名, len(项.参数), len(e.参))
	}
	var 实参 []string
	for i, a := range e.参 {
		文, 类, err := t.式(a)
		if err != nil {
			return "", "", err
		}
		文, err = t.转到(文, 类, 项.参数[i].类型, a.行)
		if err != nil {
			return "", "", err
		}
		实参 = append(实参, 文)
	}
	return 项.Serica + "【" + strings.Join(实参, "、") + "】", 项.返回, nil
}

// ============================ printf ============================

type c格式项 struct {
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

// 解析格式串 支持 %[flags][width][.prec][l/h]conv，conv ∈ d i u f F s c %。
func 解析格式串(格式 string, 行 int) ([]c格式项, error) {
	var 出 []c格式项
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
			出 = append(出, c格式项{类: "文", 文: 缓.String(), 行: 行})
			缓.Reset()
		}
		i++
		项 := c格式项{类: "参", 行: 行, 精度: 6}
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
		for i < len(格式) && (格式[i] == 'l' || 格式[i] == 'h' || 格式[i] == 'z') {
			i++
		}
		if i >= len(格式) {
			return nil, fmt.Errorf("第 %d 行：格式串在「%%」之后意外结束", 行)
		}
		项.转换 = 格式[i]
		i++
		switch 项.转换 {
		case 'd', 'i', 'u', 'f', 'F', 's', 'c':
		case 'x', 'X', 'o', 'e', 'E', 'g', 'G':
			return nil, fmt.Errorf("第 %d 行：不支持格式「%%%c」（只支持 %%d %%i %%u %%s %%c %%f，含宽度与精度）", 行, 项.转换)
		default:
			return nil, fmt.Errorf("第 %d 行：不认识的格式转换「%%%c」", 行, 项.转换)
		}
		出 = append(出, 项)
	}
	if 缓.Len() > 0 {
		出 = append(出, c格式项{类: "文", 文: 缓.String(), 行: 行})
	}
	return 出, nil
}

// printf句 把 printf 翻成对「输出值」文本缓冲的追加。
func (t *c转换) printf句(e *c式) (string, error) {
	if len(e.参) == 0 {
		return "", fmt.Errorf("第 %d 行：printf 至少需要格式串", e.行)
	}
	格式 := e.参[0]
	if 格式.类 != "文本" {
		return "", fmt.Errorf("第 %d 行：printf 的格式串必须是字面量（变量格式串需要运行时解析，未覆盖）", e.行)
	}
	项们, err := 解析格式串(格式.文, e.行)
	if err != nil {
		return "", err
	}
	实参 := e.参[1:]
	用 := 0
	var 片 []string
	for _, 项 := range 项们 {
		if 项.类 == "文" {
			片 = append(片, t.文本片段(项.文)...)
			continue
		}
		if 用 >= len(实参) {
			return "", fmt.Errorf("第 %d 行：printf 格式串要求的参数比实际给的多", 项.行)
		}
		参 := 实参[用]
		用++
		文, err := t.格式化(项, 参)
		if err != nil {
			return "", err
		}
		片 = append(片, 文)
	}
	if 用 < len(实参) {
		return "", fmt.Errorf("第 %d 行：printf 给了多余的参数（格式串只用到 %d 个）", e.行, 用)
	}
	if len(片) == 0 {
		return t.收(""), nil
	}
	return t.收(c输出变量 + "记为" + c输出变量 + "连接" + strings.Join(片, "连接") + "。"), nil
}

// 格式化 把一个实参按格式项翻成文本表达式。
func (t *c转换) 格式化(项 c格式项, 参 *c式) (string, error) {
	文, 类, err := t.式(参)
	if err != nil {
		return "", err
	}
	var 结果 string
	switch 项.转换 {
	case 'd', 'i', 'u':
		if 类 != "整数" {
			文, err = t.转到(文, 类, "整数", 项.行)
			if err != nil {
				return "", err
			}
		}
		文 = t.简单化(文, "整数")
		结果 = "文本化【" + 文 + "】"
	case 'f', 'F':
		if 类 != "小数" {
			文, err = t.转到(文, 类, "小数", 项.行)
			if err != nil {
				return "", err
			}
		}
		文 = t.简单化(文, "小数")
		t.辅助函数("定点")
		结果 = t.记临时("定点【"+文+"、"+strconv.Itoa(项.精度)+"】", "文本")
	case 's':
		if 类 != "文本" {
			return "", fmt.Errorf("第 %d 行：%%s 需要一个文本参数（实得 %s）", 项.行, 类)
		}
		结果 = t.简单化(文, "文本")
	case 'c':
		if 类 != "整数" {
			文, err = t.转到(文, 类, "整数", 项.行)
			if err != nil {
				return "", err
			}
		}
		文 = t.简单化(文, "整数")
		结果 = t.记临时("字符【"+文+"】", "文本")
	default:
		return "", fmt.Errorf("第 %d 行：不支持的格式转换「%%%c」", 项.行, 项.转换)
	}
	if 项.宽 <= 0 {
		return 结果, nil
	}
	结果 = t.简单化(结果, "文本")
	宽 := strconv.Itoa(项.宽)
	switch {
	case 项.零填 && 项.转换 != 's' && 项.转换 != 'c':
		t.辅助函数("补零")
		return t.记临时("补零【"+结果+"、"+宽+"】", "文本"), nil
	case 项.左对齐:
		t.辅助函数("补右")
		return t.记临时("补右【"+结果+"、"+宽+"】", "文本"), nil
	}
	t.辅助函数("补宽")
	return t.记临时("补宽【"+结果+"、"+宽+"】", "文本"), nil
}
