//go:build ignore

package main

import (
	"fmt"
	"sort"
)

// 篇级数据：Serica 的函数不能修改列表形参（Rust 目标不给列表形参发 mut），
// 所以排序统计这一类就地修改的算法都作用在篇级切量上。
var 原始 = []int{38, 27, 43, 3, 9, 82, 10, 5, 66, 71, 19, 2, 55, 44, 91, 13, 27, 8, 60, 34}
var 备份 = []int{38, 27, 43, 3, 9, 82, 10, 5, 66, 71, 19, 2, 55, 44, 91, 13, 27, 8, 60, 34}

// 冒泡排序：原地排 原始，返回交换次数（提前退出用 break）。
func 冒泡排序() int {
	n := len(原始)
	交换 := 0
	i := 0
	for i < n-1 {
		j := 0
		本轮 := 0
		for j < n-1-i {
			if 原始[j] > 原始[j+1] {
				临时 := 原始[j]
				原始[j] = 原始[j+1]
				原始[j+1] = 临时
				交换 = 交换 + 1
				本轮 = 本轮 + 1
			}
			j = j + 1
		}
		if 本轮 == 0 {
			break
		}
		i = i + 1
	}
	return 交换
}

// 逐位排序：原地排 备份，返回移动次数。
func 逐位排序() int {
	n := len(备份)
	移动 := 0
	i := 1
	for i < n {
		值 := 备份[i]
		位 := i - 1
		for 位 >= 0 {
			if 备份[位] <= 值 {
				break
			}
			备份[位+1] = 备份[位]
			移动 = 移动 + 1
			位 = 位 - 1
		}
		备份[位+1] = 值
		i = i + 1
	}
	return 移动
}

// 二分查找：原始 必须已有序，找不到返回 -1。
func 二分查找(目标 int) int {
	低 := 0
	高 := len(原始) - 1
	次数 := 0
	for 低 <= 高 {
		中 := (低 + 高) / 2
		次数 = 次数 + 1
		if 原始[中] == 目标 {
			return 中
		}
		if 原始[中] < 目标 {
			低 = 中 + 1
		} else {
			高 = 中 - 1
		}
	}
	return -1 - 次数
}

// 线性查找：返回下标，找不到返回 -1。
func 线性查找(目标 int) int {
	for i, v := range 原始 {
		if v == 目标 {
			return i
		}
	}
	return -1
}

// 求和：range 遍历，跳过能被 7 整除的项。
func 求和() int {
	和 := 0
	for _, v := range 原始 {
		if v%7 == 0 {
			continue
		}
		和 = 和 + v
	}
	return 和
}

// 平均值：小数运算，由 fmt.Printf 的 %.2f 负责格式化。
func 平均值() float64 {
	和 := 0
	for _, v := range 原始 {
		和 = 和 + v
	}
	return float64(和) / float64(len(原始))
}

// 中位数：长度是偶数时取中间两个的平均。
func 中位数() int {
	n := len(原始)
	if n%2 == 1 {
		return 原始[n/2]
	}
	甲 := 原始[n/2-1]
	乙 := 原始[n/2]
	return (甲 + 乙) / 2
}

// 逆序：原地翻转，返回交换次数。
func 逆序() int {
	左 := 0
	右 := len(备份) - 1
	次 := 0
	for 左 < 右 {
		临时 := 备份[左]
		备份[左] = 备份[右]
		备份[右] = 临时
		左 = 左 + 1
		右 = 右 - 1
		次 = 次 + 1
	}
	return 次
}

// 判有序：相邻项递增即为有序。
func 判有序() bool {
	i := 0
	for i < len(原始)-1 {
		if 原始[i] > 原始[i+1] {
			return false
		}
		i = i + 1
	}
	return true
}

// 等级：表达式 switch（各 case 为常量），超界走 default。
func 等级(分 int) string {
	switch 分 / 10 {
	case 10:
		return "优"
	case 9:
		return "优"
	case 8:
		return "良"
	case 7:
		return "中"
	case 6:
		return "及格"
	}
	return "不及格"
}

// 打印表：带宽度与左对齐的格式化输出。
func 打印表(标题 string) {
	fmt.Printf("%-6s %6s %8s\n", "序号", "数值", "等级")
	i := 0
	for i < len(原始) {
		分 := 原始[i]
		fmt.Printf("%-6d %6d %8s\n", i+1, 分, 等级(分))
		i = i + 1
	}
	fmt.Println(标题 + " 结束：共 " + fmt.Sprintf("%d", len(原始)) + " 项")
}

func main() {
	fmt.Println("== 排序统计 ==")
	交换 := 冒泡排序()
	fmt.Printf("冒泡排序：交换=%d，有序=%v\n", 交换, 判有序())

	移动 := 逐位排序()
	fmt.Printf("逐位排序：移动=%d\n", 移动)

	逆 := 逆序()
	fmt.Printf("逆序：交换=%d，首项=%d，末项=%d\n", 逆, 备份[0], 备份[len(备份)-1])

	sort.Ints(备份)
	fmt.Printf("sort.Ints 之后：首项=%d，末项=%d\n", 备份[0], 备份[len(备份)-1])

	命中 := 二分查找(43)
	落空 := 二分查找(100)
	fmt.Printf("二分查找：%d / %d\n", 命中, 落空)
	fmt.Printf("线性查找：%d / %d\n", 线性查找(66), 线性查找(100))

	fmt.Printf("求和=%d，平均=%.2f，中位数=%d\n", 求和(), 平均值(), 中位数())
	fmt.Println("最大与最小：" + fmt.Sprintf("%d %d", 原始[len(原始)-1], 原始[0]))
	打印表("原始表")

	好 := 0
	差 := 0
	for _, v := range 原始 {
		if 等级(v) == "不及格" {
			差 = 差 + 1
		} else {
			好 = 好 + 1
		}
	}
	fmt.Printf("及格 %d 项，不及格 %d 项\n", 好, 差)
	fmt.Println("== 完 ==")
}
