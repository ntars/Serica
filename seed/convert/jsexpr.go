// JS 前端的表达式与输出发射（T-M7-03）。
package convert

import (
	"fmt"
	"strconv"
	"strings"
)

// ============================ 类型推断 ============================

// 推 推断表达式在 Serica 侧的类型；空串表示「暂时推断不出来」（不动点迭代会补上）。
func (t *js转换) 推(e *js式) (string, error) {
	if e == nil {
		return "", nil
	}
	switch e.类 {
	case "整数":
		return "整数", nil
	case "小数":
		return "小数", nil
	case "文本":
		return "文本", nil
	case "真假":
		return "真假", nil
	case "空值":
		return "", fmt.Errorf("第 %d 行：不支持 %s（Serica 没有空值）", e.行, e.文)
	case "名":
		v := t.找变量(e.文)
		if v == nil {
			return "", fmt.Errorf("第 %d 行：未声明的变量 %s", e.行, e.文)
		}
		return v.类型, nil
	case "数组":
		for _, 项 := range e.参 {
			型, err := t.推(项)
			if err != nil {
				return "", err
			}
			if 型 != "" && 型 != "整数" {
				return "", fmt.Errorf("第 %d 行：数组元素只支持整数（Serica 的列表元素是 64 位整数，实得 %s）", e.行, 型)
			}
		}
		return "列表〈整数〉", nil
	case "下标":
		基, err := t.推(e.左)
		if err != nil {
			return "", err
		}
		if 基 != "" && 基 != "列表〈整数〉" {
			return "", fmt.Errorf("第 %d 行：只有整数数组能下标访问（实得 %s）", e.行, 基)
		}
		return "整数", nil
	case "成员":
		if e.文 == "length" {
			return "整数", nil
		}
		return "", fmt.Errorf("第 %d 行：不支持的成员「.%s」（只支持 .length）", e.行, e.文)
	case "调用":
		return t.推调用(e)
	case "一元":
		if e.文 == "!" {
			return "真假", nil
		}
		型, err := t.推(e.左)
		if err != nil {
			return "", err
		}
		return 型, nil
	case "二元":
		return t.推二元(e)
	case "三元":
		左, err := t.推(e.左)
		if err != nil {
			return "", err
		}
		右, err := t.推(e.右)
		if err != nil {
			return "", err
		}
		if 左 == "" {
			return 右, nil
		}
		if 右 == "" {
			return 左, nil
		}
		if 左 == 右 {
			return 左, nil
		}
		if 可互转(左, 右) {
			return "小数", nil
		}
		return "", fmt.Errorf("第 %d 行：三目的两个分支类型不同（%s / %s）", e.行, 左, 右)
	case "赋值":
		return t.推(e.右)
	case "自增":
		return t.推(e.左)
	}
	return "", fmt.Errorf("第 %d 行：不支持的表达式 %s", e.行, e.类)
}

// 推二元 推断二元运算的结果类型。
func (t *js转换) 推二元(e *js式) (string, error) {
	switch e.文 {
	case "==", "!=", "===", "!==", "<", ">", "<=", ">=", "&&", "||":
		return "真假", nil
	}
	左, err := t.推(e.左)
	if err != nil {
		return "", err
	}
	右, err := t.推(e.右)
	if err != nil {
		return "", err
	}
	if e.文 == "+" {
		if 左 == "文本" || 右 == "文本" {
			return "文本", nil
		}
		if 左 == "真假" || 右 == "真假" || strings.HasPrefix(左, "列表") || strings.HasPrefix(右, "列表") {
			return "", fmt.Errorf("第 %d 行：不支持 %s 与 %s 相加", e.行, 左, 右)
		}
	}
	if e.文 == "/" {
		return "小数", nil
	}
	if 左 == "小数" || 右 == "小数" {
		return "小数", nil
	}
	if 左 == "整数" && 右 == "整数" {
		return "整数", nil
	}
	return "", nil
}

// 推调用 推断函数调用/内置方法调用的结果类型。
// 记法：普通调用是 调用{文:"", 左:名}；方法调用是 调用{文:方法名, 左:对象}。
func (t *js转换) 推调用(e *js式) (string, error) {
	if e.左 == nil {
		return "", fmt.Errorf("第 %d 行：调用缺少被调用者", e.行)
	}
	if e.文 != "" {
		// 方法调用
		if e.左.类 == "名" {
			switch e.左.文 {
			case "Math":
				return t.推数学(e)
			case "Number":
				switch e.文 {
				case "parseInt":
					return "整数", nil
				case "isInteger":
					return "真假", nil
				}
				return "", fmt.Errorf("第 %d 行：不支持 Number.%s（只支持 parseInt/isInteger）", e.行, e.文)
			case "console":
				return "", nil
			}
		}
		基, err := t.推(e.左)
		if err != nil {
			return "", err
		}
		switch e.文 {
		case "push", "pop":
			if 基 != "" && 基 != "列表〈整数〉" {
				return "", fmt.Errorf("第 %d 行：只有整数数组能有 %s 方法（实得 %s）", e.行, e.文, 基)
			}
			return "整数", nil
		}
		return "", fmt.Errorf("第 %d 行：不支持的方法「.%s」（只支持 push/pop/length）", e.行, e.文)
	}
	if e.左.类 != "名" {
		return "", fmt.Errorf("第 %d 行：不支持这种调用形式", e.行)
	}
	switch e.左.文 {
	case "parseInt":
		return "整数", nil
	case "String":
		return "文本", nil
	case "console", "Math", "Number":
		return "", fmt.Errorf("第 %d 行：%s 只能作为独立语句或成员调用使用", e.行, e.左.文)
	}
	if f, ok := t.函数表[e.左.文]; ok {
		return f.结果, nil
	}
	return "", fmt.Errorf("第 %d 行：调用了未定义的函数 %s", e.行, e.左.文)
}

// 推数学 Math.* 的结果类型。
func (t *js转换) 推数学(e *js式) (string, error) {
	switch e.文 {
	case "floor", "ceil", "round", "trunc":
		return "整数", nil
	case "abs":
		if len(e.参) != 1 {
			return "", fmt.Errorf("第 %d 行：Math.abs 只支持一个参数", e.行)
		}
		型, err := t.推(e.参[0])
		if err != nil {
			return "", err
		}
		if 型 == "小数" {
			return "小数", nil
		}
		return "整数", nil
	case "max", "min":
		if len(e.参) == 0 {
			return "", fmt.Errorf("第 %d 行：Math.%s 至少需要一个参数", e.行, e.文)
		}
		for _, a := range e.参 {
			型, err := t.推(a)
			if err != nil {
				return "", err
			}
			if 型 == "小数" {
				return "小数", nil
			}
		}
		return "整数", nil
	}
	return "", fmt.Errorf("第 %d 行：不支持 Math.%s（只支持 floor/ceil/round/trunc/abs/max/min）", e.行, e.文)
}

// ============================ 语句中的表达式 ============================

// 表达式句 表达式当语句：赋值、自增、函数调用、console.log。
func (t *js转换) 表达式句(s js句) (string, error) {
	e := s.式
	switch e.类 {
	case "调用":
		return t.调用句(e)
	case "赋值":
		return t.赋值句(e)
	case "自增":
		return t.自增句(e)
	}
	// 纯值表达式（无副作用）：算出来丢掉即可。
	if _, _, err := t.式(e); err != nil {
		return "", err
	}
	return t.收(""), nil
}

// 左值 取一个可赋值的名字（变量或数组元素）。
func (t *js转换) 左值(e *js式) (string, string, error) {
	switch e.类 {
	case "名":
		v := t.找变量(e.文)
		if v == nil {
			return "", "", fmt.Errorf("第 %d 行：未声明的变量 %s", e.行, e.文)
		}
		return v.Serica, v.类型, nil
	case "下标":
		文, err := t.下标式(e)
		if err != nil {
			return "", "", err
		}
		基, err := t.推(e.左)
		if err != nil {
			return "", "", err
		}
		if 基 != "列表〈整数〉" {
			return "", "", fmt.Errorf("第 %d 行：只有整数数组能按下标赋值（实得 %s）", e.行, 基)
		}
		return 文, "整数", nil
	}
	return "", "", fmt.Errorf("第 %d 行：赋值目标必须是变量或数组元素", e.行)
}

func (t *js转换) 赋值句(e *js式) (string, error) {
	左, 左类, err := t.左值(e.左)
	if err != nil {
		return "", err
	}
	if e.文 == "=" {
		if e.右.类 == "数组" && len(e.右.参) == 0 {
			// 清空数组：Serica 没有空列表字面量，改用循环删除（见下）。
			return t.清空句(e)
		}
		文, 类, err := t.式(e.右)
		if err != nil {
			return "", err
		}
		文, err = t.转到(文, 类, 左类, e.行)
		if err != nil {
			return "", err
		}
		return t.收(左 + "记为" + 文 + "。"), nil
	}
	if strings.HasPrefix(左类, "列表") {
		return "", fmt.Errorf("第 %d 行：数组不支持复合赋值", e.行)
	}
	算 := map[string]string{"+=": "加上", "-=": "减去", "*=": "乘以", "/=": "除以", "%=": "取余"}[e.文]
	if 算 == "" {
		return "", fmt.Errorf("第 %d 行：不支持复合赋值「%s」", e.行, e.文)
	}
	右, 右类, err := t.式(e.右)
	if err != nil {
		return "", err
	}
	if 左类 == "文本" && e.文 == "+=" {
		文, err := t.到文本(右, 右类, e.行)
		if err != nil {
			return "", err
		}
		return t.收(左 + "记为" + 左 + "连接" + 文 + "。"), nil
	}
	if 左类 == "小数" {
		右, err = t.转到(右, 右类, "小数", e.行)
		if err != nil {
			return "", err
		}
		右 = t.简单化(右, "小数")
	} else {
		右 = t.简单化(右, 右类)
	}
	return t.收(左 + "记为" + 左 + 算 + 右 + "。"), nil
}

// 清空句 把数组清空（JS 的 a = []）。
func (t *js转换) 清空句(e *js式) (string, error) {
	左, 左类, err := t.左值(e.左)
	if err != nil {
		return "", err
	}
	if 左类 != "列表〈整数〉" {
		return "", fmt.Errorf("第 %d 行：只有数组能赋空数组", e.行)
	}
	return t.收(t.清空片段(左)), nil
}

// 自增句 x++ / x-- （只支持作独立语句）。
func (t *js转换) 自增句(e *js式) (string, error) {
	左, 左类, err := t.左值(e.左)
	if err != nil {
		return "", err
	}
	符 := "加上"
	if e.文 == "--" {
		符 = "减去"
	}
	一 := "1"
	if 左类 == "小数" {
		一 = "1.0"
	}
	return t.收(左 + "记为" + 左 + 符 + 一 + "。"), nil
}

// ============================ 表达式 ============================

// js优先 返回二元算符在 Serica 里的结合优先级（§1.7）：乘除取余 2，加减 1，其余 0。
func js优先(算 string) int {
	switch 算 {
	case "*", "/", "%":
		return 2
	case "+", "-":
		return 1
	}
	return 0
}

// 式 翻一个 JS 表达式，返回 Serica 文本与类型。
func (t *js转换) 式(e *js式) (string, string, error) {
	switch e.类 {
	case "整数":
		return strconv.FormatInt(e.整, 10), "整数", nil
	case "小数":
		文, err := js小数文本(e.文, e.行)
		return 文, "小数", err
	case "文本":
		段 := t.文本片段(e.文)
		if len(段) == 0 {
			return "「」", "文本", nil
		}
		return strings.Join(段, "连接"), "文本", nil
	case "真假":
		// 真假字面量不能直接赋值（Go/Rust 后端把 0/1 当整数写进 bool 槽），
		// 用一次恒真的比较表达同一个值。
		if e.真 {
			return "1等于1", "真假", nil
		}
		return "1等于2", "真假", nil
	case "空值":
		return "", "", fmt.Errorf("第 %d 行：不支持 %s（Serica 没有空值）", e.行, e.文)
	case "名":
		v := t.找变量(e.文)
		if v == nil {
			if _, ok := t.函数表[e.文]; ok {
				return "", "", fmt.Errorf("第 %d 行：函数 %s 只能被调用，不能当值使用", e.行, e.文)
			}
			return "", "", fmt.Errorf("第 %d 行：未声明的变量 %s", e.行, e.文)
		}
		return v.Serica, v.类型, nil
	case "数组":
		var 项们 []string
		for _, 项 := range e.参 {
			文, 类, err := t.式(项)
			if err != nil {
				return "", "", err
			}
			if 类 != "整数" {
				return "", "", fmt.Errorf("第 %d 行：数组元素只支持整数（实得 %s）", e.行, 类)
			}
			项们 = append(项们, t.简单化(文, "整数"))
		}
		if len(项们) == 0 {
			return "", "", fmt.Errorf("第 %d 行：空数组字面量只能直接赋给数组变量（Serica 没有空列表字面量）", e.行)
		}
		return "列表【" + strings.Join(项们, "、") + "】", "列表〈整数〉", nil
	case "下标":
		文, err := t.下标式(e)
		return 文, "整数", err
	case "成员":
		return t.成员式(e)
	case "调用":
		return t.调用式(e)
	case "一元":
		return t.一元式(e)
	case "二元":
		return t.二元式(e)
	case "三元":
		return t.三元式(e)
	case "赋值":
		return "", "", fmt.Errorf("第 %d 行：赋值不是合法的表达式位置（Serica 只有赋值语句）", e.行)
	case "自增":
		return "", "", fmt.Errorf("第 %d 行：++/-- 只能单独作语句", e.行)
	}
	return "", "", fmt.Errorf("第 %d 行：不支持的表达式 %s", e.行, e.类)
}

// js小数文本 小数字面量必须带小数点（Rust 不做隐式数值提升）。
func js小数文本(原文 string, 行 int) (string, error) {
	if strings.ContainsAny(原文, "eE") {
		return "", fmt.Errorf("第 %d 行：不支持科学计数法字面量 %s（JS 会按 1e+21 这类形式打印，Serica 侧无对应表示）", 行, 原文)
	}
	return 原文, nil
}

// 一元式 处理 -x、+x 与 !x。
func (t *js转换) 一元式(e *js式) (string, string, error) {
	switch e.文 {
	case "-":
		子, 类, err := t.式(e.左)
		if err != nil {
			return "", "", err
		}
		switch 类 {
		case "小数":
			t.辅助函数("零点")
			子 = t.简单化(子, "小数")
			return "零点减去" + 子, "小数", nil
		case "整数":
			子 = t.简单化(子, "整数")
			return "0减去" + 子, "整数", nil
		}
		return "", "", fmt.Errorf("第 %d 行：不支持对 %s 取负", e.行, 类)
	case "+":
		return t.式(e.左)
	case "!":
		子, 类, err := t.式(e.左)
		if err != nil {
			return "", "", err
		}
		if 类 != "真假" {
			return "", "", fmt.Errorf("第 %d 行：! 只能作用在布尔表达式上（实得 %s）", e.行, 类)
		}
		t.辅助函数("取非")
		return t.简单化("取非【"+t.简单化(子, "真假")+"】", "真假"), "真假", nil
	}
	return "", "", fmt.Errorf("第 %d 行：不支持的一元运算「%s」", e.行, e.文)
}

// 二元式 算术、比较、逻辑、字符串拼接。
func (t *js转换) 二元式(e *js式) (string, string, error) {
	算 := e.文
	switch 算 {
	case "==", "!=", "===", "!==":
		// 与真假常量比较：Serica 后端渲染「等于假」会生成非法比较，直接结构化改写。
		if e.右 != nil && e.右.类 == "真假" {
			子, 类, err := t.式(e.左)
			if err != nil {
				return "", "", err
			}
			if 类 != "真假" {
				return "", "", fmt.Errorf("第 %d 行：不能用真假常量与 %s 比较", e.行, 类)
			}
			正 := e.右.真 == (算 == "==" || 算 == "===")
			if 正 {
				return 子, "真假", nil
			}
			t.辅助函数("取非")
			return t.简单化("取非【"+t.简单化(子, "真假")+"】", "真假"), "真假", nil
		}
	}
	if 算 == "&&" || 算 == "||" {
		// Serica 的 并且/或者 用在值位置时，llvm-ir 后端会把 i64 结果 trunc 成 i1 编不过；
		// 这里改成显式分支，顺便保住 JS 的短路语义（右侧不进分支就不求值）。
		左, 左类, err := t.式(e.左)
		if err != nil {
			return "", "", err
		}
		if 左类 != "真假" {
			return "", "", fmt.Errorf("第 %d 行：「%s」左侧必须是布尔表达式（实得 %s）", e.行, 算, 左类)
		}
		临 := t.临时变量("真假")
		t.前置 = append(t.前置, 临+"记为"+左+"。\n")
		保 := t.前置
		t.前置 = nil
		右, 右类, err := t.式(e.右)
		if err != nil {
			return "", "", err
		}
		右前 := t.前置
		t.前置 = 保
		if 右类 != "真假" {
			return "", "", fmt.Errorf("第 %d 行：「%s」右侧必须是布尔表达式（实得 %s）", e.行, 算, 右类)
		}
		if len(右前) > 0 {
			return "", "", fmt.Errorf("第 %d 行：「%s」右侧需要临时变量，放不进分支体；请先把右侧算进一个变量", e.行, 算)
		}
		t.辅助函数("显隐")
		条件文 := "显隐【" + 临 + "】"
		if 算 == "&&" {
			t.前置 = append(t.前置, "如果"+条件文+"，"+临+"记为"+右+"；否则，"+js占位+"记为"+js占位+"。\n")
		} else {
			t.前置 = append(t.前置, "如果"+条件文+"，"+js占位+"记为"+js占位+"；否则，"+临+"记为"+右+"。\n")
		}
		return 临, "真假", nil
	}
	级 := js优先(算)
	左, 左类, err := t.子式(e.左, 级, false, 算)
	if err != nil {
		return "", "", err
	}
	右, 右类, err := t.子式(e.右, 级, true, 算)
	if err != nil {
		return "", "", err
	}
	if 算 == "&&" || 算 == "||" {
		if 左类 != "真假" || 右类 != "真假" {
			return "", "", fmt.Errorf("第 %d 行：「%s」两侧必须是布尔表达式（实得 %s / %s）", e.行, 算, 左类, 右类)
		}
		if 算 == "&&" {
			return 左 + "并且" + 右, "真假", nil
		}
		return 左 + "或者" + 右, "真假", nil
	}
	// 字符串拼接：任一侧是文本，另一侧按 JS 的规则转成文本
	if 算 == "+" && (左类 == "文本" || 右类 == "文本") {
		左文, err := t.到文本带类型(左, 左类, e.行)
		if err != nil {
			return "", "", err
		}
		右文, err := t.到文本带类型(右, 右类, e.行)
		if err != nil {
			return "", "", err
		}
		return 左文 + "连接" + 右文, "文本", nil
	}
	if 左类 == "真假" || 右类 == "真假" || strings.HasPrefix(左类, "列表") || strings.HasPrefix(右类, "列表") {
		return "", "", fmt.Errorf("第 %d 行：不支持 %s 与 %s 的「%s」运算", e.行, 左类, 右类, 算)
	}
	if 算 == "%" {
		if 左类 != "整数" || 右类 != "整数" {
			return "", "", fmt.Errorf("第 %d 行：取余只支持整数（Serica 的取余不作用于小数）", e.行)
		}
		return 左 + "取余" + 右, "整数", nil
	}
	// 混合数值：整型一侧显式提升成小数（Rust 不做隐式提升）
	if 算 != "==" && 算 != "!=" && 算 != "<" && 算 != ">" && 算 != "<=" && 算 != ">=" && 算 != "===" && 算 != "!==" {
		if 左类 == "小数" || 右类 == "小数" || 算 == "/" {
			左 = t.转小数(左, 左类)
			右 = t.转小数(右, 右类)
			左类, 右类 = "小数", "小数"
		}
	} else if 左类 == "小数" || 右类 == "小数" {
		左 = t.转小数(左, 左类)
		右 = t.转小数(右, 右类)
		左类, 右类 = "小数", "小数"
	}
	switch 算 {
	case "+", "-", "*", "/":
		字 := map[string]string{"+": "加上", "-": "减去", "*": "乘以", "/": "除以"}[算]
		return 左 + 字 + 右, 左类, nil
	case "==", "===":
		return 左 + "等于" + 右, "真假", nil
	case "!=", "!==":
		return 左 + "不等于" + 右, "真假", nil
	case "<":
		return 左 + "小于" + 右, "真假", nil
	case ">":
		return 左 + "大于" + 右, "真假", nil
	case "<=":
		return 左 + "不大于" + 右, "真假", nil
	case ">=":
		return 左 + "不小于" + 右, "真假", nil
	}
	return "", "", fmt.Errorf("第 %d 行：不支持的二元运算「%s」", e.行, 算)
}

// 子式 翻一个子表达式；优先级不够就先记进临时变量——Serica 没有括号（§1.7.4）。
func (t *js转换) 子式(e *js式, 上层 int, 右侧 bool, 算符 string) (string, string, error) {
	文, 类, err := t.式(e)
	if err != nil {
		return "", "", err
	}
	需 := false
	switch e.类 {
	case "二元":
		级 := js优先(e.文)
		if 级 > 0 && 级 < 上层 {
			需 = true
		} else if 级 > 0 && 级 == 上层 && 右侧 && (算符 == "-" || 算符 == "/" || 算符 == "%") {
			需 = true
		} else if 级 == 0 && 上层 > 0 && strings.ContainsAny(e.文, "+-*/%") {
			需 = true
		}
		// Serica 的 并且/或者 不得在同一层混用（§1.6 优先级 5），交错的一侧先落临时变量。
		if (算符 == "&&" || 算符 == "||") && (e.文 == "&&" || e.文 == "||") && e.文 != 算符 {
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

// 转小数 把整数表达式提升成小数（Rust 不做隐式提升）。
func (t *js转换) 转小数(文, 类 string) string {
	if 类 != "整数" {
		return 文
	}
	return "转换〈小数〉【" + t.简单化(文, "整数") + "】"
}

// 三元式 三目运算：落成条件句 + 临时变量。
func (t *js转换) 三元式(e *js式) (string, string, error) {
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
		左 = t.转小数(左, 左类)
		类 = "小数"
	} else if 左类 == "小数" && 右类 == "整数" {
		右 = t.转小数(右, 右类)
	} else if 左类 != 右类 {
		return "", "", fmt.Errorf("第 %d 行：三目的两个分支类型不同（%s / %s）", e.行, 左类, 右类)
	}
	名 := t.临时变量(类)
	条件 := e.三
	真体, 假体 := 左, 右
	if 反 := js可反转(条件); 反 != nil {
		条件 = 反
		真体, 假体 = 假体, 真体
	}
	前半 := t.前置
	t.前置 = nil
	文, _, err := t.条件(条件)
	if err != nil {
		return "", "", err
	}
	条件前 := t.前置
	t.前置 = 前半
	for _, x := range 条件前 {
		t.前置 = append(t.前置, x)
	}
	t.前置 = append(t.前置, "如果"+文+"，"+名+"记为"+真体+"；否则，"+名+"记为"+假体+"。\n")
	return 名, 类, nil
}

// 成员式 x.length。
func (t *js转换) 成员式(e *js式) (string, string, error) {
	if e.文 != "length" {
		return "", "", fmt.Errorf("第 %d 行：不支持的成员「.%s」（只支持 .length）", e.行, e.文)
	}
	基, 基类, err := t.基址(e.左)
	if err != nil {
		return "", "", err
	}
	基 = t.简单化(基, 基类)
	if 基类 == "文本" {
		return 基 + "的字数", "整数", nil
	}
	if 基类 == "列表〈整数〉" {
		return 基 + "的项数", "整数", nil
	}
	return "", "", fmt.Errorf("第 %d 行：%s 没有 length 属性", e.行, 基类)
}

// 下标式 数组元素：Serica 下标 1 基（§8.4/§8.6），复合下标一律先落临时变量
// （否则「加上1」会粘到表达式末尾）。
func (t *js转换) 下标式(e *js式) (string, error) {
	基, 基类, err := t.基址(e.左)
	if err != nil {
		return "", err
	}
	if 基类 != "列表〈整数〉" {
		return "", fmt.Errorf("第 %d 行：%s 不是整数数组，不能下标访问", e.行, 基类)
	}
	基 = t.简单化(基, "列表〈整数〉")
	下标, 类, err := t.式(e.右)
	if err != nil {
		return "", err
	}
	if 类 != "整数" {
		return "", fmt.Errorf("第 %d 行：数组下标必须是整数（实得 %s）", e.行, 类)
	}
	if isLiteralNumber(下标) {
		return 基 + "的第" + 加一(下标) + "项", nil
	}
	return 基 + "的第" + t.简单化(下标, "整数") + "加上1项", nil
}

// ============================ 文本与输出 ============================

// 文本片段 把一段 JS 文本拆成 Serica 的「…」字面量与 字符【码点】片段。
// Serica 的文本字面量没有转义（§1.2.2），换行与引号只能靠 字符 拼出来。
func (t *js转换) 文本片段(文 string) []string {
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

// 基址 取数组/文本的基址（整体引用数组是合法的，只要不当作值参与运算）。
func (t *js转换) 基址(e *js式) (string, string, error) {
	if e.类 == "名" {
		v := t.找变量(e.文)
		if v == nil {
			return "", "", fmt.Errorf("第 %d 行：未声明的变量 %s", e.行, e.文)
		}
		return v.Serica, v.类型, nil
	}
	return t.式(e)
}

// 到文本 把任意类型的表达式翻成 Serica 的文本表达式。
func (t *js转换) 到文本(文, 类 string, 行 int) (string, error) {
	return t.到文本带类型(文, 类, 行)
}

func (t *js转换) 到文本带类型(文, 类 string, 行 int) (string, error) {
	switch 类 {
	case "文本":
		return 文, nil
	case "整数":
		return "文本化【" + t.简单化(文, "整数") + "】", nil
	case "小数":
		t.辅助函数("数转文")
		return t.简单化("数转文【"+t.简单化(文, "小数")+"】", "文本"), nil
	case "真假":
		t.辅助函数("逻辑文")
		return t.简单化("逻辑文【"+t.简单化(文, "真假")+"】", "文本"), nil
	case "列表〈整数〉":
		t.辅助函数("列文")
		return t.简单化("列文【"+t.简单化(文, "列表〈整数〉")+"】", "文本"), nil
	}
	return "", fmt.Errorf("第 %d 行：无法把 %s 转成文本", 行, 类)
}

// 调用句 语句位置的调用。
func (t *js转换) 调用句(e *js式) (string, error) {
	if e.左 == nil {
		return "", fmt.Errorf("第 %d 行：调用缺少被调用者", e.行)
	}
	if e.文 != "" {
		// 方法调用
		if e.左.类 == "名" {
			switch e.左.文 {
			case "console":
				if e.文 != "log" {
					return "", fmt.Errorf("第 %d 行：不支持 console.%s（只支持 console.log）", e.行, e.文)
				}
				return t.输出句(e)
			case "Math", "Number", "parseInt", "String":
				// 语句位置的纯值调用：算出来丢掉。
				if _, _, err := t.调用式(e); err != nil {
					return "", err
				}
				return t.收(""), nil
			}
		}
		switch e.文 {
		case "push":
			if len(e.参) != 1 {
				return "", fmt.Errorf("第 %d 行：push 只支持一个参数", e.行)
			}
			基, 基类, err := t.基址(e.左)
			if err != nil {
				return "", err
			}
			if 基类 != "列表〈整数〉" {
				return "", fmt.Errorf("第 %d 行：push 只支持整数数组（实得 %s）", e.行, 基类)
			}
			基 = t.简单化(基, "列表〈整数〉")
			值, 类, err := t.式(e.参[0])
			if err != nil {
				return "", err
			}
			if 类 != "整数" {
				return "", fmt.Errorf("第 %d 行：push 的元素必须是整数（实得 %s）", e.行, 类)
			}
			return t.收("追加【" + 基 + "、" + t.简单化(值, "整数") + "】。"), nil
		case "pop":
			if _, _, err := t.弹出(e); err != nil {
				return "", err
			}
			return t.收(""), nil
		}
		return "", fmt.Errorf("第 %d 行：不支持的方法调用「.%s」", e.行, e.文)
	}
	if e.左.类 != "名" {
		return "", fmt.Errorf("第 %d 行：不支持这种调用语句", e.行)
	}
	switch e.左.文 {
	case "parseInt", "String":
		if _, _, err := t.调用式(e); err != nil {
			return "", err
		}
		return t.收(""), nil
	case "console", "Math", "Number":
		return "", fmt.Errorf("第 %d 行：%s 只支持成员调用", e.行, e.左.文)
	}
	项, ok := t.函数表[e.左.文]
	if !ok {
		return "", fmt.Errorf("第 %d 行：调用了未定义的函数 %s", e.行, e.左.文)
	}
	实参, err := t.实参(e, 项)
	if err != nil {
		return "", err
	}
	return t.收(项.Serica + "【" + strings.Join(实参, "、") + "】。"), nil
}

// 实参 按形参类型转换一组实参。
func (t *js转换) 实参(e *js式, 项 *js函数项) ([]string, error) {
	if len(e.参) != len(项.参数) {
		return nil, fmt.Errorf("第 %d 行：函数 %s 需要 %d 个参数，这里给了 %d 个",
			e.行, 项.JS名, len(项.参数), len(e.参))
	}
	var 出 []string
	for i, a := range e.参 {
		文, 类, err := t.式(a)
		if err != nil {
			return nil, err
		}
		文, err = t.转到(文, 类, 项.参数[i].类型, a.行)
		if err != nil {
			return nil, err
		}
		出 = append(出, t.简单化(文, 项.参数[i].类型))
	}
	return 出, nil
}

// 输出句 console.log：把每个实参转成文本，空格分隔后追加到输出缓冲。
func (t *js转换) 输出句(e *js式) (string, error) {
	var 片 []string
	for i, a := range e.参 {
		if i > 0 {
			片 = append(片, "「 」")
		}
		文, 类, err := t.式(a)
		if err != nil {
			return "", err
		}
		if 类 == "文本" && a.类 == "文本" {
			// 字面量直接入缓冲，省掉一次 文本化
			片 = append(片, t.文本片段(a.文)...)
			continue
		}
		文, err = t.到文本带类型(文, 类, a.行)
		if err != nil {
			return "", err
		}
		片 = append(片, t.简单化(文, "文本"))
	}
	if len(片) == 0 {
		return t.收(js输出 + "记为" + js输出 + "连接换行符。"), nil
	}
	return t.收(js输出 + "记为" + js输出 + "连接" + strings.Join(片, "连接") + "连接换行符。"), nil
}

// 弹出 数组 pop()：取末项并删除。
func (t *js转换) 弹出(e *js式) (string, string, error) {
	基, 基类, err := t.基址(e.左)
	if err != nil {
		return "", "", err
	}
	if 基类 != "列表〈整数〉" {
		return "", "", fmt.Errorf("第 %d 行：pop 只支持整数数组（实得 %s）", e.行, 基类)
	}
	基 = t.简单化(基, "列表〈整数〉")
	长 := t.临时变量("整数")
	值 := t.临时变量("整数")
	t.前置 = append(t.前置, 长+"记为"+基+"的项数。\n")
	t.前置 = append(t.前置, 值+"记为"+基+"的第"+长+"项。\n")
	t.前置 = append(t.前置, "删除【"+基+"、"+长+"】。\n")
	return 值, "整数", nil
}

// 调用式 值位置的调用。
func (t *js转换) 调用式(e *js式) (string, string, error) {
	if e.左 == nil {
		return "", "", fmt.Errorf("第 %d 行：调用缺少被调用者", e.行)
	}
	if e.文 != "" {
		if e.左.类 == "名" {
			switch e.左.文 {
			case "Math":
				return t.数学式(e)
			case "Number":
				return t.数字式(e)
			case "console":
				return "", "", fmt.Errorf("第 %d 行：console.log 只能作为独立语句使用", e.行)
			}
		}
		switch e.文 {
		case "pop":
			return t.弹出(e)
		case "push":
			return "", "", fmt.Errorf("第 %d 行：push 的返回值不作为值使用，请单独成句", e.行)
		}
		return "", "", fmt.Errorf("第 %d 行：不支持的方法「.%s」", e.行, e.文)
	}
	if e.左.类 != "名" {
		return "", "", fmt.Errorf("第 %d 行：不支持这种调用形式", e.行)
	}
	switch e.左.文 {
	case "parseInt":
		return t.解析整式(e)
	case "String":
		if len(e.参) != 1 {
			return "", "", fmt.Errorf("第 %d 行：String 只支持一个参数", e.行)
		}
		文, 类, err := t.式(e.参[0])
		if err != nil {
			return "", "", err
		}
		文, err = t.到文本带类型(文, 类, e.行)
		if err != nil {
			return "", "", err
		}
		return 文, "文本", nil
	case "console", "Math", "Number":
		return "", "", fmt.Errorf("第 %d 行：%s 只支持成员调用", e.行, e.左.文)
	}
	项, ok := t.函数表[e.左.文]
	if !ok {
		return "", "", fmt.Errorf("第 %d 行：调用了未定义的函数 %s", e.行, e.左.文)
	}
	if 项.结果 == "空" {
		return "", "", fmt.Errorf("第 %d 行：函数 %s 没有返回值，不能用在表达式里", e.行, e.左.文)
	}
	实参, err := t.实参(e, 项)
	if err != nil {
		return "", "", err
	}
	return 项.Serica + "【" + strings.Join(实参, "、") + "】", 项.结果, nil
}

// 解析整式 parseInt / Number.parseInt。
func (t *js转换) 解析整式(e *js式) (string, string, error) {
	if len(e.参) < 1 || len(e.参) > 2 {
		return "", "", fmt.Errorf("第 %d 行：parseInt 支持 1 个参数（基数固定为 10）", e.行)
	}
	文, 类, err := t.式(e.参[0])
	if err != nil {
		return "", "", err
	}
	if 类 != "文本" {
		文, err = t.到文本带类型(文, 类, e.行)
		if err != nil {
			return "", "", err
		}
	}
	t.辅助函数("解析整")
	t.辅助函数("数字值")
	return t.简单化("解析整【"+t.简单化(文, "文本")+"】", "整数"), "整数", nil
}

// 数学式 Math.floor/ceil/round/trunc/abs/max/min。
func (t *js转换) 数学式(e *js式) (string, string, error) {
	switch e.文 {
	case "floor", "ceil", "trunc", "round":
		if len(e.参) != 1 {
			return "", "", fmt.Errorf("第 %d 行：Math.%s 只支持一个参数", e.行, e.文)
		}
		文, 类, err := t.式(e.参[0])
		if err != nil {
			return "", "", err
		}
		if 类 == "整数" {
			return 文, "整数", nil
		}
		if 类 != "小数" {
			return "", "", fmt.Errorf("第 %d 行：Math.%s 的参数必须是数值（实得 %s）", e.行, e.文, 类)
		}
		文 = t.简单化(文, "小数")
		switch e.文 {
		case "floor":
			t.辅助函数("落整")
			return t.简单化("落整【"+文+"】", "整数"), "整数", nil
		case "trunc":
			return "转换〈整数〉【" + 文 + "】", "整数", nil
		case "ceil":
			t.辅助函数("抬整")
			return t.简单化("抬整【"+文+"】", "整数"), "整数", nil
		}
		t.辅助函数("就近整")
		return t.简单化("就近整【"+文+"】", "整数"), "整数", nil
	case "abs":
		if len(e.参) != 1 {
			return "", "", fmt.Errorf("第 %d 行：Math.abs 只支持一个参数", e.行)
		}
		文, 类, err := t.式(e.参[0])
		if err != nil {
			return "", "", err
		}
		switch 类 {
		case "整数":
			t.辅助函数("绝值整")
			return t.简单化("绝值整【"+t.简单化(文, "整数")+"】", "整数"), "整数", nil
		case "小数":
			t.辅助函数("绝值小")
			return t.简单化("绝值小【"+t.简单化(文, "小数")+"】", "小数"), "小数", nil
		}
		return "", "", fmt.Errorf("第 %d 行：Math.abs 的参数必须是数值（实得 %s）", e.行, 类)
	case "max", "min":
		if len(e.参) == 0 {
			return "", "", fmt.Errorf("第 %d 行：Math.%s 至少需要一个参数", e.行, e.文)
		}
		类, err := t.推数学(e)
		if err != nil {
			return "", "", err
		}
		var 值们 []string
		for _, a := range e.参 {
			文, 子类, err := t.式(a)
			if err != nil {
				return "", "", err
			}
			if 类 == "小数" {
				文 = t.转小数(文, 子类)
			}
			值们 = append(值们, t.简单化(文, 类))
		}
		果 := 值们[0]
		for _, 文 := range 值们[1:] {
			临 := t.临时变量(类)
			符 := "大于"
			if e.文 == "min" {
				符 = "小于"
			}
			t.前置 = append(t.前置, "如果"+文+符+果+"，"+临+"记为"+文+"；否则，"+临+"记为"+果+"。\n")
			果 = 临
		}
		return 果, 类, nil
	}
	return "", "", fmt.Errorf("第 %d 行：不支持 Math.%s（只支持 floor/ceil/round/trunc/abs/max/min）", e.行, e.文)
}

// 数字式 Number.parseInt / Number.isInteger。
func (t *js转换) 数字式(e *js式) (string, string, error) {
	switch e.文 {
	case "parseInt":
		return t.解析整式(e)
	case "isInteger":
		if len(e.参) != 1 {
			return "", "", fmt.Errorf("第 %d 行：Number.isInteger 只支持一个参数", e.行)
		}
		文, 类, err := t.式(e.参[0])
		if err != nil {
			return "", "", err
		}
		if 类 == "整数" {
			return "1等于1", "真假", nil
		}
		if 类 != "小数" {
			return "", "", fmt.Errorf("第 %d 行：Number.isInteger 的参数必须是数值（实得 %s）", e.行, 类)
		}
		文 = t.简单化(文, "小数")
		整 := t.临时变量("整数")
		回 := t.临时变量("小数")
		t.前置 = append(t.前置, 整+"记为转换〈整数〉【"+文+"】。\n")
		t.前置 = append(t.前置, 回+"记为转换〈小数〉【"+整+"】。\n")
		果 := t.临时变量("真假")
		t.前置 = append(t.前置, "如果"+回+"等于"+文+"，"+果+"记为1等于1；否则，"+果+"记为1等于2。\n")
		return 果, "真假", nil
	}
	return "", "", fmt.Errorf("第 %d 行：不支持的 Number.%s", e.行, e.文)
}
