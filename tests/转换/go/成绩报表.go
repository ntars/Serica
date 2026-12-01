//go:build ignore

package main

import (
	"fmt"
	"strings"
)

// 三个科目的成绩：切片按下标对齐同一个人。
const 人数 = 8

var 语文 = []int{88, 92, 76, 65, 94, 58, 81, 73}
var 数学 = []int{91, 84, 69, 78, 99, 45, 88, 62}
var 英语 = []int{79, 95, 88, 61, 86, 72, 90, 55}

// 姓名 下标 → 姓名（切片元素只能是整数，所以姓名走 switch）。
func 姓名(i int) string {
	switch i {
	case 0:
		return "陈一"
	case 1:
		return "林二"
	case 2:
		return "王三"
	case 3:
		return "赵四"
	case 4:
		return "钱五"
	case 5:
		return "孙六"
	case 6:
		return "李七"
	case 7:
		return "周八"
	}
	return "无名"
}

// 总分 三科之和。
func 总分(i int) int {
	return 语文[i] + 数学[i] + 英语[i]
}

// 平均分 三科平均，小数由 %.2f 负责格式化。
func 平均分(i int) float64 {
	return float64(总分(i)) / 3.0
}

// 等级 按平均分给等级：90 以上 A，80 以上 B，70 以上 C，60 以上 D，其余 E。
func 等级(分 float64) string {
	if 分 >= 90.0 {
		return "A"
	} else if 分 >= 80.0 {
		return "B"
	} else if 分 >= 70.0 {
		return "C"
	} else if 分 >= 60.0 {
		return "D"
	}
	return "E"
}

// 星级 等级 → 星级条（strings.Repeat 造重复文本）。
func 星级(等级文 string) string {
	switch 等级文 {
	case "A":
		return strings.Repeat("★", 5)
	case "B":
		return strings.Repeat("★", 4)
	case "C":
		return strings.Repeat("★", 3)
	case "D":
		return strings.Repeat("★", 2)
	}
	return strings.Repeat("★", 1)
}

// 柱状 分数 → 柱状条，每 5 分一格。
func 柱状(分 int) string {
	格 := 分 / 5
	if 格 < 0 {
		return ""
	}
	return strings.Repeat("█", 格)
}

// 判及格 只看数学与语文是否都过线。
func 判及格(i int) bool {
	if 语文[i] < 60 {
		return false
	}
	if 数学[i] < 60 {
		return false
	}
	if 英语[i] < 60 {
		return false
	}
	return true
}

// 最高分 返回最高总分与它的下标。
func 最高分() int {
	最高 := 总分(0)
	位 := 1
	for 位 < 人数 {
		if 总分(位) > 最高 {
			最高 = 总分(位)
		}
		位 = 位 + 1
	}
	return 最高
}

// 统计平均 全班总平均。
func 统计平均() float64 {
	和 := 0
	i := 0
	for i < 人数 {
		和 = 和 + 总分(i)
		i = i + 1
	}
	return float64(和) / float64(人数*3)
}

// 标题栏 打印表头（%s 用负宽度做左对齐）。
func 标题栏() {
	fmt.Printf("%-6s %-5s %6s %6s %7s %8s\n", "姓名", "语文", "数学", "英语", "平均分", "等级")
}

// 分隔线 用 strings.Repeat 造一条横线。
func 分隔线() {
	fmt.Println(strings.Repeat("-", 46))
}

func main() {
	fmt.Println("== 成绩报表 ==")
	标题栏()
	分隔线()

	i := 0
	及格数 := 0
	for i < 人数 {
		fmt.Printf("%-6s %5d %6d %6d %7.2f %8s\n",
			姓名(i), 语文[i], 数学[i], 英语[i], 平均分(i), 等级(平均分(i)))
		if 判及格(i) {
			及格数 = 及格数 + 1
		}
		i = i + 1
	}

	分隔线()
	fmt.Printf("人数=%d，及格=%d，全班平均=%.2f\n", 人数, 及格数, 统计平均())
	fmt.Println("最高总分：" + fmt.Sprintf("%d", 最高分()))
	fmt.Printf("最高总分占总满分比：%.1f%%\n", float64(最高分())/3.0)

	fmt.Print("紧凑输出：")
	fmt.Print(姓名(0), 语文[0], 数学[0], 英语[0])
	fmt.Println()
	fmt.Print("文本相邻不插空格：")
	fmt.Print("甲", "乙", "丙")
	fmt.Println()

	优 := 0
	for i = 0; i < 人数; i++ {
		等 := 等级(平均分(i))
		if 等 == "A" || 等 == "B" {
			优 = 优 + 1
		}
	}
	fmt.Printf("优良人数=%d\n", 优)

	fmt.Println("姓名含「王」：" + fmt.Sprintf("%t", strings.Contains(姓名(2), "王")))
	fmt.Println("陈一以陈开头：" + fmt.Sprintf("%t", strings.HasPrefix(姓名(0), "陈")))
	fmt.Println("林二以二结尾：" + fmt.Sprintf("%t", strings.HasSuffix(姓名(1), "二")))
	fmt.Println("无名含「王」：" + fmt.Sprintf("%t", strings.Contains("无名", "王")))

	fmt.Println("等级分布：")
	A := 0
	B := 0
	C := 0
	D := 0
	E := 0
	i = 0
	for i < 人数 {
		等 := 等级(平均分(i))
		if 等 == "A" {
			A = A + 1
		} else if 等 == "B" {
			B = B + 1
		} else if 等 == "C" {
			C = C + 1
		} else if 等 == "D" {
			D = D + 1
		} else {
			E = E + 1
		}
		i = i + 1
	}
	fmt.Printf("A=%d(%s) B=%d(%s) C=%d(%s) D=%d(%s) E=%d(%s)\n",
		A, 星级("A"), B, 星级("B"), C, 星级("C"), D, 星级("D"), E, 星级("E"))

	fmt.Println("数学分布：")
	i = 0
	for i < 人数 {
		fmt.Printf("%-6s %5d %s\n", 姓名(i), 数学[i], 柱状(数学[i]))
		i = i + 1
	}
	fmt.Println("== 完 ==")
}
