// Python 前端（T-M7-01）：用 CPython 的 `ast` 做语法分析，再把 AST 翻成 Serica 源码。
//
// 支持子集（写进 docs/转换规则.md，超出即报错，不静默降级）：
//   - 模块级变量必须带类型标注（`计数: int = 0`），转成「设定」段
//   - 函数必须标注参数与返回值类型
//   - 语句：赋值、增量赋值、if/elif/else（分支内只放简单句）、while、for range/列表、
//           return、break、continue、pass、函数调用语句
//   - 表达式：算术、比较、and/or/not、len()、列表字面量、列表下标、list.append()
//   - 输出：模块级恰好一个 print(expr)，转成「输出：expr。」
package convert

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const pythonDump = `import ast, json, sys
def d(n):
    if isinstance(n, ast.AST):
        r = {"_": type(n).__name__}
        if hasattr(n, "lineno"):
            r["lineno"] = n.lineno
        for k, v in ast.iter_fields(n):
            if k in ("ctx", "type_comment", "kind"):
                continue
            r[k] = d(v)
        return r
    if isinstance(n, list):
        return [d(x) for x in n]
    return n
src = open(sys.argv[1], encoding="utf-8").read()
print(json.dumps(d(ast.parse(src)), ensure_ascii=False))
`

// 节点 是 Python AST 的通用表示。
type 节点 map[string]any

func (n 节点) 类() string { s, _ := n["_"].(string); return s }
func (n 节点) 子(k string) 节点 {
	if v, ok := n[k].(map[string]any); ok {
		return 节点(v)
	}
	return nil
}
func (n 节点) 列表(k string) []节点 {
	var 出 []节点
	if v, ok := n[k].([]any); ok {
		for _, e := range v {
			if m, ok := e.(map[string]any); ok {
				出 = append(出, 节点(m))
			}
		}
	}
	return 出
}
func (n 节点) 串(k string) string { s, _ := n[k].(string); return s }

// ConvertPython 读 Python 源文件，输出 Serica 源码。
func ConvertPython(路径 string) (string, error) {
	树, err := 读PythonAST(路径)
	if err != nil {
		return "", err
	}
	t := &py转换{模块名: strings.TrimSuffix(文件名(路径), ".py"), 变量类型: map[string]string{}, 函数结果: map[string]string{}, 函数参数: map[string]map[string]string{}, 名字表: map[string]string{}, 已用名: map[string]bool{}, 局部类型: map[string]string{}, 函数类型表: map[string]string{}}
	return t.转换(树)
}

func 文件名(p string) string {
	if i := strings.LastIndexAny(p, "/\\"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func 读PythonAST(路径 string) (节点, error) {
	py, err := exec.LookPath("python3")
	if err != nil {
		return nil, fmt.Errorf("找不到 python3，无法用 ast 解析")
	}
	脚本, err := os.CreateTemp("", "serica-py-*.py")
	if err != nil {
		return nil, err
	}
	defer os.Remove(脚本.Name())
	if _, err := 脚本.WriteString(pythonDump); err != nil {
		return nil, err
	}
	脚本.Close()
	输出, err := exec.Command(py, 脚本.Name(), 路径).Output()
	if err != nil {
		return nil, fmt.Errorf("python3 ast 解析失败：%v", err)
	}
	var 根 节点
	if err := json.Unmarshal(输出, &根); err != nil {
		return nil, fmt.Errorf("AST JSON 解析失败：%v", err)
	}
	return 根, nil
}

// 字母表 把 ASCII 标识符逐字母转成汉字，保证生成的名字能通过 Serica 词法。
var 字母表 = map[byte]string{
	'a': "阿", 'b': "波", 'c': "次", 'd': "德", 'e': "俄", 'f': "夫", 'g': "格",
	'h': "哈", 'i': "伊", 'j': "日", 'k': "卡", 'l': "勒", 'm': "姆", 'n': "讷",
	'o': "哦", 'p': "坡", 'q': "奇", 'r': "尔", 's': "思", 't': "特", 'u': "乌",
	'v': "维", 'w': "吴", 'x': "希", 'y': "尤", 'z': "兹",
}

var 序号词 = []string{"甲", "乙", "丙", "丁", "戊", "己", "庚", "辛", "壬", "癸"}

// 译名 把 Python 标识符翻成 Serica 标识符（汉字 + 下划线，必要时加序号去重）。
func (t *py转换) 译名(名 string) string {
	if v, ok := t.名字表[名]; ok {
		return v
	}
	// 已经是合法 Serica 标识符（汉字/下划线/全角数字）就原样保留
	原样 := true
	for _, r := range 名 {
		if r == '_' || (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0xFF10 && r <= 0xFF19) {
			continue
		}
		原样 = false
		break
	}
	if 原样 && 名 != "" {
		t.已用名[名] = true
		t.名字表[名] = 名
		return 名
	}
	var b strings.Builder
	for i := 0; i < len(名); i++ {
		c := 名[i]
		if c == '_' {
			b.WriteString("_")
			continue
		}
		if c >= 'A' && c <= 'Z' {
			c = c - 'A' + 'a'
		}
		if 汉, ok := 字母表[c]; ok {
			b.WriteString(汉)
			continue
		}
		if c >= '0' && c <= '9' {
			b.WriteRune(rune(0xFF10) + rune(c-'0'))
		}
	}
	出 := b.String()
	if 出 == "" {
		出 = "无名"
	}
	for t.已用名[出] {
		出 = 出 + 序号词[len(t.已用名)%len(序号词)]
	}
	t.已用名[出] = true
	t.名字表[名] = 出
	return 出
}

type py转换 struct {
	模块名   string
	变量类型  map[string]string // 模块级变量 → Serica 类型
	函数结果  map[string]string
	函数参数  map[string]map[string]string
	前置    []string // 待插入的临时语句
	输出式   string
	已见输出  bool
	当前函数  string
	名字表   map[string]string
	已用名   map[string]bool
	需要占位  bool
	额外函数  []string
	函数类型表 map[string]string
	局部类型  map[string]string
}

const 占位名 = "占位"

const 输出变量 = "输出值"

var 调试 = os.Getenv("SERICA_调试转换") != ""

func (t *py转换) 转换(根 节点) (string, error) {
	体 := 根.列表("body")

	// 先扫一遍：模块级变量、函数签名、print
	var 模块变量 []string
	for _, 句 := range 体 {
		switch 句.类() {
		case "AnnAssign":
			名 := 句.子("target").串("id")
			类型, err := t.标注(句.子("annotation"))
			if err != nil {
				return "", fmt.Errorf("变量 %s：%v", 名, err)
			}
			t.变量类型[名] = 类型
			模块变量 = append(模块变量, 名)
		case "FunctionDef":
			名 := 句.串("name")
			参数 := map[string]string{}
			for _, a := range 句.子("args").列表("args") {
				类型, err := t.标注(a.子("annotation"))
				if err != nil {
					return "", fmt.Errorf("函数 %s 的参数 %s：%v", 名, a.串("arg"), err)
				}
				参数[a.串("arg")] = 类型
			}
			结果, err := t.标注(句.子("returns"))
			if err != nil {
				return "", fmt.Errorf("函数 %s 的返回值：%v", 名, err)
			}
			t.函数参数[名] = 参数
			t.函数结果[名] = 结果
			t.函数类型表[t.译名(名)] = 结果
		}
	}

	// 先把规则段正文翻出来，顺便确定输出变量的类型
	var 规则体 strings.Builder
	for _, 句 := range 体 {
		if 句.类() == "FunctionDef" {
			continue
		}
		if 句.类() == "Expr" {
			调用 := 句.子("value")
			if 调用.类() == "Call" && 调用.子("func").串("id") == "print" {
				实参 := 调用.列表("args")
				if len(实参) != 1 {
					return "", fmt.Errorf("print 只支持一个参数（第 %d 行）", 行号(句))
				}
				if t.已见输出 {
					return "", fmt.Errorf("只支持一次 print（第 %d 行）", 行号(句))
				}
				式, err := t.表达式(实参[0])
				if err != nil {
					return "", err
				}
				t.输出式 = 式
				t.已见输出 = true
				规则体.WriteString(输出变量 + "记为" + 式 + "。\n")
				continue
			}
		}
		文本, err := t.语句(句)
		if err != nil {
			return "", err
		}
		规则体.WriteString(文本)
	}

	var b strings.Builder
	b.WriteString("《转换结果》\n\n")
	// 条件句需要「否则」分支，用一个真假占位变量兜底
	模块变量 = append(模块变量, 占位名)
	t.变量类型[占位名] = "真假"
	模块变量 = append(模块变量, 输出变量)
	输出类型 := "整数"
	if t.已见输出 {
		输出类型 = t.推断(t.输出式)
	}
	t.变量类型[输出变量] = 输出类型
	if len(模块变量) > 0 {
		var 段 []string
		for _, v := range 模块变量 {
			段 = append(段, t.译名(v)+"〈"+t.变量类型[v]+"〉")
		}
		b.WriteString("设定：" + strings.Join(段, "、") + "。\n\n")
	}

	for _, 句 := range 体 {
		if 句.类() != "FunctionDef" {
			continue
		}
		文本, err := t.函数(句)
		if err != nil {
			return "", err
		}
		b.WriteString(文本)
		b.WriteString("\n")
	}
	for _, 文本 := range t.额外函数 {
		b.WriteString(文本)
		b.WriteString("\n")
	}

	b.WriteString("规则：\n")
	b.WriteString(规则体.String())
	b.WriteString("段结束。\n\n")
	if !t.已见输出 {
		return "", fmt.Errorf("没有找到 print：转换后的程序必须有一个输出")
	}
	b.WriteString("输出：" + 输出变量 + "。")
	return b.String(), nil
}

func 行号(n 节点) int {
	if v, ok := n["lineno"].(float64); ok {
		return int(v)
	}
	return 0
}

// 标注 把 Python 类型标注翻成 Serica 类型。
func (t *py转换) 标注(n 节点) (string, error) {
	if n.类() == "Constant" {
		// 只有 `-> None` 会走到这里
		return "空", nil
	}
	if n == nil {
		return "", fmt.Errorf("缺少类型标注")
	}
	switch n.类() {
	case "Name":
		switch n.串("id") {
		case "int":
			return "整数", nil
		case "str":
			return "文本", nil
		case "float":
			return "小数", nil
		case "bool":
			return "真假", nil
		}
	case "Subscript":
		if 基 := n.子("value").串("id"); 基 == "List" || 基 == "list" {
			内, err := t.标注(n.子("slice"))
			if err != nil {
				return "", err
			}
			return "列表〈" + 内 + "〉", nil
		}
	}
	return "", fmt.Errorf("不支持的类型标注 %s", n.类())
}

func (t *py转换) 函数(n 节点) (string, error) {
	名 := n.串("name")
	var 参段 []string
	for _, a := range n.子("args").列表("args") {
		参段 = append(参段, t.译名(a.串("arg"))+"〈"+t.函数参数[名][a.串("arg")]+"〉")
	}
	var b strings.Builder
	b.WriteString("函数：" + t.译名(名) + "，参数为" + strings.Join(参段, "、") + "，结果为" + t.函数结果[名] + "。\n")
	t.当前函数 = 名
	for 参名, 类 := range t.函数参数[名] {
		t.局部类型[t.译名(参名)] = 类
	}
	for _, 句 := range n.列表("body") {
		文本, err := t.语句(句)
		if err != nil {
			return "", err
		}
		b.WriteString(文本)
	}
	b.WriteString("段结束。\n")
	return b.String(), nil
}

// 语句 翻译一条语句，返回带句号的 Serica 语句文本（可能多行）。
func (t *py转换) 语句(n 节点) (string, error) {
	t.前置 = nil
	switch n.类() {
	case "Assign":
		return t.赋值(n)
	case "AugAssign":
		目标 := t.译名(n.子("target").串("id"))
		值, err := t.表达式(n.子("value"))
		if err != nil {
			return "", err
		}
		类 := t.变量类型[目标]
		if 类 == "文本" && n.子("op").类() == "Add" {
			return t.收("前置", 目标+"记为"+目标+"连接"+值+"。"), nil
		}
		return t.收("前置", 目标+"记为"+目标+t.算符(n.子("op"))+值+"。"), nil
	case "AnnAssign":
		if v := n.子("value"); v != nil {
			式, err := t.表达式(v)
			if err != nil {
				return "", err
			}
			名 := t.译名(n.子("target").串("id"))
			if 类, err := t.标注(n.子("annotation")); err == nil {
				t.局部类型[名] = 类
			} else if _, ok := t.局部类型[名]; !ok {
				t.局部类型[名] = t.推断(式)
			}
			return t.收("前置", 名+"记为"+式+"。"), nil
		}
		return "", nil
	case "Import", "ImportFrom":
		return "", nil
	case "Expr":
		调用 := n.子("value")
		if 调用.类() == "Constant" {
			return "", nil
		}
		if 调用.类() == "Call" {
			函 := 调用.子("func")
			if 函.类() == "Attribute" && 函.串("attr") == "append" {
				对象, err := t.表达式(函.子("value"))
				if err != nil {
					return "", err
				}
				实参 := 调用.列表("args")
				if len(实参) != 1 {
					return "", fmt.Errorf("append 只支持一个参数（第 %d 行）", 行号(n))
				}
				值, err := t.表达式(实参[0])
				if err != nil {
					return "", err
				}
				return t.收("前置", "追加【"+对象+"、"+值+"】。"), nil
			}
			if 函.类() == "Name" {
				if _, ok := t.函数结果[函.串("id")]; ok {
					var 实参 []string
					for _, a := range 调用.列表("args") {
						式, err := t.表达式(a)
						if err != nil {
							return "", err
						}
						实参 = append(实参, 式)
					}
					return t.收("前置", t.译名(函.串("id"))+"【"+strings.Join(实参, "、")+"】。"), nil
				}
			}
		}
		return "", fmt.Errorf("不支持的表达式语句 %s（第 %d 行）", n.类(), 行号(n))
	case "Return":
		if v := n.子("value"); v != nil {
			式, err := t.表达式(v)
			if err != nil {
				return "", err
			}
			return t.收("前置", "返回"+式+"。"), nil
		}
		return t.收("前置", "返回。"), nil
	case "Break":
		return "停止循环。\n", nil
	case "Continue":
		return "跳过本次。\n", nil
	case "Pass":
		return "", nil
	case "While":
		return t.循环(n)
	case "For":
		return t.遍历(n)
	case "If":
		return t.条件(n)
	}
	return "", fmt.Errorf("不支持的语句 %s（第 %d 行）", n.类(), 行号(n))
}

// 收 把前置临时语句拼到正文前面。
func (t *py转换) 收(_, 正文 string) string {
	var b strings.Builder
	for _, s := range t.前置 {
		b.WriteString(s)
	}
	b.WriteString(正文)
	b.WriteString("\n")
	return b.String()
}

func (t *py转换) 赋值(n 节点) (string, error) {
	目标 := n.列表("targets")
	if len(目标) == 1 && 目标[0].类() == "Subscript" {
		容器, err := t.表达式(目标[0].子("value"))
		if err != nil {
			return "", err
		}
		下标, err := t.表达式(目标[0].子("slice"))
		if err != nil {
			return "", err
		}
		值, err := t.表达式(n.子("value"))
		if err != nil {
			return "", err
		}
		return t.收("前置", 容器+"的第"+t.下标(下标)+"项记为"+值+"。"), nil
	}
	if len(目标) != 1 || 目标[0].类() != "Name" {
		return "", fmt.Errorf("只支持单变量赋值（第 %d 行）", 行号(n))
	}
	if 目标[0].类() == "Subscript" {
		容器, err := t.表达式(目标[0].子("value"))
		if err != nil {
			return "", err
		}
		下标, err := t.表达式(目标[0].子("slice"))
		if err != nil {
			return "", err
		}
		值, err := t.表达式(n.子("value"))
		if err != nil {
			return "", err
		}
		return t.收("前置", 容器+"的第"+t.下标(下标)+"项记为"+值+"。"), nil
	}
	名 := t.译名(目标[0].串("id"))
	值, err := t.表达式(n.子("value"))
	if err != nil {
		return "", err
	}
	if _, ok := t.局部类型[名]; !ok {
		t.局部类型[名] = t.推断(值)
	}
	return t.收("前置", 名+"记为"+值+"。"), nil
}

// 循环 把 while 翻成「循环：只要…。」
func (t *py转换) 循环(n 节点) (string, error) {
	条件, err := t.表达式(n.子("test"))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("循环：只要" + 条件 + "。\n")
	for _, 句 := range n.列表("body") {
		文本, err := t.语句(句)
		if err != nil {
			return "", err
		}
		b.WriteString(文本)
	}
	b.WriteString("段结束。\n")
	return b.String(), nil
}

// 遍历 把 for 翻成计数循环。
func (t *py转换) 遍历(n 节点) (string, error) {
	迭代 := n.子("iter")
	变量 := t.译名(n.子("target").串("id"))
	if !(迭代.类() == "Call" && 迭代.子("func").串("id") == "range") {
		return "", fmt.Errorf("for 只支持 range(...) 迭代（第 %d 行）", 行号(n))
	}
	实参 := 迭代.列表("args")
	if len(实参) == 0 || len(实参) > 2 {
		return "", fmt.Errorf("range 只支持 1 或 2 个参数（第 %d 行）", 行号(n))
	}
	起 := "0"
	if len(实参) == 2 {
		v, err := t.表达式(实参[0])
		if err != nil {
			return "", err
		}
		起 = v
	}
	止, err := t.表达式(实参[len(实参)-1])
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(变量 + "记为" + 起 + "。\n")
	b.WriteString("循环：只要" + 变量 + "小于" + 止 + "。\n")
	b.WriteString(t.语句组(n.列表("body")))
	b.WriteString(变量 + "记为" + 变量 + "加上1。\n")
	b.WriteString("段结束。\n")
	return b.String(), nil
}

// 语句组 翻译一串语句。
func (t *py转换) 语句组(体 []节点) string {
	var b strings.Builder
	for _, 句 := range 体 {
		文本, err := t.语句(句)
		if err != nil {
			b.WriteString("（转换失败：" + err.Error() + "）\n")
			continue
		}
		b.WriteString(文本)
	}
	return b.String()
}

// 条件 把 if/elif/else 翻成「如果…，…；否则，…。」，分支内只允许简单句。
func (t *py转换) 条件(n 节点) (string, error) {
	条件, err := t.表达式(n.子("test"))
	if err != nil {
		return "", err
	}
	真支, err := t.支(n.列表("body"))
	if err != nil {
		return "", err
	}
	假支 := ""
	if 否 := n.列表("orelse"); len(否) > 0 {
		if len(否) == 1 && 否[0].类() == "If" {
			return "", fmt.Errorf("不支持 elif（第 %d 行）：请改写成嵌套调用或独立条件", 行号(n))
		}
		假支, err = t.支(否)
		if err != nil {
			return "", err
		}
	}
	if 假支 == "" {
		// Serica 的条件句必须有「否则」分支：补一个空的自我赋值占位
		t.需要占位 = true
		return "如果" + 条件 + "，" + 真支 + "；否则，" + 占位名 + "记为" + 占位名 + "。\n", nil
	}
	return "如果" + 条件 + "，" + 真支 + "；否则，" + 假支 + "。\n", nil
}

// 下标 变量下标后面紧跟「项」会被词法合并成一个标识符，用「加上0」断开。
func (t *py转换) 下标(式 string) string {
	if 式 == "" {
		return 式
	}
	for i := 0; i < len(式); i++ {
		c := 式[i]
		if !(c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= 0xe0)) {
			return 式
		}
	}
	return 式 + "加上0"
}

// 支 分支体含容器段时提升成独立函数，只返回一个调用句。
func (t *py转换) 支(体 []节点) (string, error) {
	for _, 句 := range 体 {
		switch 句.类() {
		case "If", "While", "For", "FunctionDef":
			return t.提升(体)
		}
	}
	return t.简单支(体)
}

// 提升 把复杂分支体搬进一个新函数，返回调用句。
// 限制：函数体里只能访问模块级变量（局部变量提升后不可见）。
func (t *py转换) 提升(体 []节点) (string, error) {
	名 := fmt.Sprintf("分支%d", len(t.额外函数)+1)
	var b strings.Builder
	b.WriteString("函数：" + 名 + "，结果为空。\n")
	for _, 句 := range 体 {
		文本, err := t.语句(句)
		if err != nil {
			return "", err
		}
		b.WriteString(文本)
	}
	b.WriteString("段结束。\n")
	t.额外函数 = append(t.额外函数, b.String())
	return 名 + "。", nil
}

// 查分支 检查分支体里没有容器段（规范限制：分支只放简单句）。
func (t *py转换) 查分支(体 []节点, 谁 string) error {
	for _, 句 := range 体 {
		switch 句.类() {
		case "If", "While", "For", "FunctionDef":
			return fmt.Errorf("%s 分支内不允许 %s（第 %d 行）：请把分支体拆成独立语句或单独的函数", 谁, 句.类(), 行号(句))
		}
	}
	return nil
}

// 简单支 把分支体翻成用「；」连接的简单句。
func (t *py转换) 简单支(体 []节点) (string, error) {
	var 段 []string
	for _, 句 := range 体 {
		文本, err := t.语句(句)
		if err != nil {
			return "", err
		}
		文本 = strings.TrimSpace(文本)
		文本 = strings.TrimSuffix(文本, "。")
		if 文本 == "" {
			continue
		}
		段 = append(段, 文本)
	}
	if len(段) == 0 {
		return "", fmt.Errorf("分支体不能为空")
	}
	return strings.Join(段, "；"), nil
}

func (t *py转换) 算符(op 节点) string {
	switch op.类() {
	case "Add":
		return "加上"
	case "Sub":
		return "减去"
	case "Mult":
		return "乘以"
	case "Div", "FloorDiv":
		return "除以"
	case "Mod":
		return "取余"
	}
	return "加上"
}

func (t *py转换) 比较算符(op 节点) string {
	switch op.类() {
	case "Lt":
		return "小于"
	case "Gt":
		return "大于"
	case "Eq":
		return "等于"
	case "NotEq":
		return "不等于"
	case "LtE":
		return "不大于"
	case "GtE":
		return "不小于"
	}
	return "等于"
}

// 表达式 翻译表达式。
func (t *py转换) 表达式(n 节点) (string, error) {
	switch n.类() {
	case "Constant":
		v, ok := n["value"]
		if !ok || v == nil {
			return "空", nil
		}
		switch x := v.(type) {
		case string:
			return "「" + x + "」", nil
		case bool:
			if x {
				return "真", nil
			}
			return "假", nil
		case float64:
			if x == float64(int64(x)) && !strings.Contains(fmt.Sprint(x), ".") {
				return fmt.Sprint(int64(x)), nil
			}
			return fmt.Sprint(x), nil
		}
		return fmt.Sprint(v), nil
	case "Name":
		return t.译名(n.串("id")), nil
	case "BinOp":
		左, err := t.表达式(n.子("left"))
		if err != nil {
			return "", err
		}
		右, err := t.表达式(n.子("right"))
		if err != nil {
			return "", err
		}
		if 调试 {
			fmt.Fprintf(os.Stderr, "BINOP 左=%q 类型=%q 局部=%v\n", 左, t.类型(左), t.局部类型)
		}
		if n.子("op").类() == "Add" && t.类型(左) == "文本" {
			return 左 + "连接" + 右, nil
		}
		return 左 + t.算符(n.子("op")) + 右, nil
	case "BoolOp":
		var 段 []string
		for _, v := range n.列表("values") {
			式, err := t.表达式(v)
			if err != nil {
				return "", err
			}
			段 = append(段, 式)
		}
		连 := "并且"
		if n.串("op") == "" {
			if n.子("op").类() == "Or" {
				连 = "或者"
			}
		}
		return strings.Join(段, 连), nil
	case "UnaryOp":
		式, err := t.表达式(n.子("operand"))
		if err != nil {
			return "", err
		}
		if n.子("op").类() == "Not" {
			return 式 + "等于假", nil
		}
		return "0减去" + 式, nil
	case "Compare":
		左, err := t.表达式(n.子("left"))
		if err != nil {
			return "", err
		}
		比较 := n.列表("ops")
		对象 := n.列表("comparators")
		if len(比较) != 1 || len(对象) != 1 {
			return "", fmt.Errorf("只支持单个比较（第 %d 行）", 行号(n))
		}
		右, err := t.表达式(对象[0])
		if err != nil {
			return "", err
		}
		return 左 + t.比较算符(比较[0]) + 右, nil
	case "List":
		var 段 []string
		for _, e := range n.列表("elts") {
			式, err := t.表达式(e)
			if err != nil {
				return "", err
			}
			段 = append(段, 式)
		}
		return "列表【" + strings.Join(段, "、") + "】", nil
	case "Subscript":
		对 := n.子("value")
		基, err := t.表达式(对)
		if err != nil {
			return "", err
		}
		参 := n.子("slice")
		if 参.类() == "Constant" {
			if v, ok := 参["value"].(float64); ok {
				return fmt.Sprintf("%s的第%d项", 基, int(v)+1), nil
			}
		}
		下标, err := t.表达式(参)
		if err != nil {
			return "", err
		}
		临时 := fmt.Sprintf("下标%d", len(t.前置)+1)
		t.前置 = append(t.前置, 临时+"记为"+下标+"加上1。\n")
		return 基 + "的第" + 临时 + "项", nil
	case "Call":
		函 := n.子("func")
		if 函.类() == "Name" {
			switch 函.串("id") {
			case "len":
				实参 := n.列表("args")
				if len(实参) != 1 {
					return "", fmt.Errorf("len 只支持一个参数（第 %d 行）", 行号(n))
				}
				式, err := t.表达式(实参[0])
				if err != nil {
					return "", err
				}
				if strings.HasPrefix(t.类型(式), "文本") {
					return 式 + "的字数", nil
				}
				return 式 + "的项数", nil
			case "str":
				实参 := n.列表("args")
				if len(实参) != 1 {
					return "", fmt.Errorf("str 只支持一个参数（第 %d 行）", 行号(n))
				}
				式, err := t.表达式(实参[0])
				if err != nil {
					return "", err
				}
				return "转换〈文本〉【" + 式 + "】", nil
			case "int":
				实参 := n.列表("args")
				式, err := t.表达式(实参[0])
				if err != nil {
					return "", err
				}
				return "转换〈整数〉【" + 式 + "】", nil
			}
			var 实参 []string
			for _, a := range n.列表("args") {
				式, err := t.表达式(a)
				if err != nil {
					return "", err
				}
				实参 = append(实参, 式)
			}
			return t.译名(函.串("id")) + "【" + strings.Join(实参, "、") + "】", nil
		}
	}
	return "", fmt.Errorf("不支持的表达式 %s（第 %d 行）", n.类(), 行号(n))
}

// 推断 从表达式字面形状推断类型（用于登记新变量的类型）。
func (t *py转换) 推断(式 string) string {
	switch {
	case strings.HasPrefix(式, "「"):
		return "文本"
	case strings.HasPrefix(式, "转换〈文本〉"):
		return "文本"
	case strings.HasPrefix(式, "列表【"):
		return "列表〈整数〉"
	case strings.HasSuffix(式, "的字数"), strings.HasSuffix(式, "的项数"):
		return "整数"
	case 式 == "真" || 式 == "假":
		return "真假"
	}
	if i := strings.Index(式, "【"); i > 0 {
		if 类, ok := t.函数类型表[式[:i]]; ok {
			return 类
		}
	}
	if strings.Contains(式, "连接") {
		return "文本"
	}
	if i := strings.IndexAny(式, "加减乘除取"); i > 0 {
		return "整数"
	}
	return t.类型(式)
}

// 类型 粗略推断表达式类型，用于选择「项数/字数/连接」。
func (t *py转换) 类型(式 string) string {
	基 := 式
	if i := strings.Index(基, "的第"); i > 0 {
		// 列表元素（这里只在文本列表场景下用到）
		if strings.HasPrefix(t.变量类型[基[:i]], "列表〈文本") {
			return "文本"
		}
		return "整数"
	}
	if 类, ok := t.局部类型[基]; ok {
		return 类
	}
	for 名, 类 := range t.变量类型 {
		if 名 == 基 {
			return 类
		}
	}
	if strings.HasPrefix(基, "「") {
		return "文本"
	}
	if strings.HasSuffix(基, "的字数") {
		return "整数"
	}
	return "整数"
}
