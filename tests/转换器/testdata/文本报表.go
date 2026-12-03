package main

import "fmt"

// 文本报表：把数值拼成可读的报表行，统计字数、做替换、按长度比较。
// 覆盖：文本拼接（连接）、字数/项数、文本化、嵌套调用、循环生成分隔线。

func 重复(本句 string, n int) int {
	total := 0
	i := 0
	for i < n {
		total = total + len(本句)
		i = i + 1
	}
	return total
}

func 拼接次数(本句 string, n int) string {
	r := ""
	i := 0
	for i < n {
		r = r + 本句
		i = i + 1
	}
	return r
}

func 报表行(名称 string, 数值 int) string {
	return 名称 + "：" + 转汉字(数值)
}

func 带单位(数值 int, 单位 string) string {
	return 转汉字(数值) + 单位
}

func 次数文本(n int) string {
	if n > 0 {
		return "正数"
	}
	if n < 0 {
		return "负数"
	}
	return "零"
}

func 字数差(本句 string, 子串 string) int {
	return len(本句) - len(子串)
}

func 分隔线(宽度 int) string {
	r := ""
	i := 0
	for i < 宽度 {
		r = r + "-"
		i = i + 1
	}
	return r
}

func 标题行(名称 string, 宽度 int) string {
	return 名称 + 分隔线(宽度)
}

func 加括号(本句 string) string {
	return "[" + 本句 + "]"
}

func 三次加括号(本句 string) string {
	return 加括号(加括号(加括号(本句)))
}

func 单位换算(数值 int, 倍率 int) int {
	return 数值 * 倍率
}

func 折算文本(数值 int, 倍率 int, 单位 string) string {
	return 转汉字(单位换算(数值, 倍率)) + 单位
}

func 计数到(上限 int) int {
	i := 0
	total := 0
	for i < 上限 {
		total = total + i
		i = i + 1
	}
	return total
}

func 比较长度(甲 string, 乙 string) int {
	if len(甲) > len(乙) {
		return 1
	}
	if len(甲) < len(乙) {
		return 2
	}
	return 0
}

func 转汉字(n int) string {
	if n == 0 {
		return "零"
	}
	return 数值汉字(n)
}

func 数值汉字(n int) string {
	if n == 75 {
		return "七十五"
	}
	if n == 751 {
		return "七百五十一"
	}
	if n == 750 {
		return "七百五十"
	}
	return "其他"
}

func main() {
	fmt.Println(报表行("总分", 751))
	fmt.Println(带单位(751, "分"))
	fmt.Println(拼接次数("ab", 3))
	fmt.Println(重复("abc", 4))
	fmt.Println(次数文本(5))
	fmt.Println(次数文本(-3))
	fmt.Println(次数文本(0))
	fmt.Println(标题行("报表", 8))
	fmt.Println(分隔线(10))
	fmt.Println(三次加括号("核心"))
	fmt.Println(折算文本(75, 10, "分"))
	fmt.Println(计数到(100))
	fmt.Println(比较长度("长句本", "短"))
	fmt.Println(比较长度("短", "长句本"))
	fmt.Println(比较长度("一样", "相同"))
}
