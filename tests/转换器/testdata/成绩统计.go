package main

import "fmt"

// 成绩统计：把一组分数按档次归并，算出总分、平均分与各档人数。
// 覆盖：函数定义与多分支守卫句、for 三形式、切片参数与下标、len、整数除法。

func 总分(scores []int) int {
	total := 0
	for i := 0; i < len(scores); i++ {
		total = total + scores[i]
	}
	return total
}

func 平均分(scores []int) int {
	n := len(scores)
	if n == 0 {
		return 0
	}
	t := 总分(scores)
	return t / n
}

func 档次(score int) string {
	if score >= 90 {
		return "优"
	}
	if score >= 80 {
		return "良"
	}
	if score >= 70 {
		return "中"
	}
	if score >= 60 {
		return "及格"
	}
	return "待提升"
}

func 数优(scores []int) int {
	count := 0
	for i := 0; i < len(scores); i++ {
		if 档次(scores[i]) == "优" {
			count = count + 1
		}
	}
	return count
}

func 数良(scores []int) int {
	count := 0
	for i := 0; i < len(scores); i++ {
		if 档次(scores[i]) == "良" {
			count = count + 1
		}
	}
	return count
}

func 数中(scores []int) int {
	count := 0
	for i := 0; i < len(scores); i++ {
		if 档次(scores[i]) == "中" {
			count = count + 1
		}
	}
	return count
}

func 数及格(scores []int) int {
	count := 0
	for i := 0; i < len(scores); i++ {
		if 档次(scores[i]) == "及格" {
			count = count + 1
		}
	}
	return count
}

func 数待提升(scores []int) int {
	count := 0
	for i := 0; i < len(scores); i++ {
		if 档次(scores[i]) == "待提升" {
			count = count + 1
		}
	}
	return count
}

func 最高分(scores []int) int {
	m := 0
	for i := 0; i < len(scores); i++ {
		if scores[i] > m {
			m = scores[i]
		}
	}
	return m
}

func 最低分(scores []int) int {
	m := 100
	for i := 0; i < len(scores); i++ {
		if scores[i] < m {
			m = scores[i]
		}
	}
	return m
}

func 及格以上(scores []int) int {
	count := 0
	for i := 0; i < len(scores); i++ {
		if scores[i] >= 60 {
			count = count + 1
		}
	}
	return count
}

func 差分(scores []int) int {
	return 最高分(scores) - 最低分(scores)
}

func main() {
	scores := []int{95, 82, 71, 60, 45, 88, 92, 76, 59, 83}
	fmt.Println(总分(scores))
	fmt.Println(平均分(scores))
	fmt.Println(最高分(scores))
	fmt.Println(最低分(scores))
	fmt.Println(及格以上(scores))
	fmt.Println(差分(scores))
	fmt.Println(数优(scores))
	fmt.Println(数良(scores))
	fmt.Println(数中(scores))
	fmt.Println(数及格(scores))
	fmt.Println(数待提升(scores))
}
