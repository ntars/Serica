package main

import "fmt"

// 数列工具：素数判定、因子个数、阶乘、斐波那契、最大公约数、最小公倍数。
// 覆盖：for 三形式、取余、多分支守卫句、函数互调、布尔转整数。

func 是偶数(n int) bool {
	if n%2 == 0 {
		return true
	}
	return false
}

func 是素数(n int) bool {
	if n < 2 {
		return false
	}
	d := 2
	for d*d <= n {
		if n%d == 0 {
			return false
		}
		d = d + 1
	}
	return true
}

func 因子个数(n int) int {
	count := 0
	d := 1
	for d <= n {
		if n%d == 0 {
			count = count + 1
		}
		d = d + 1
	}
	return count
}

func 因子和(n int) int {
	total := 0
	d := 1
	for d <= n {
		if n%d == 0 {
			total = total + d
		}
		d = d + 1
	}
	return total
}

func 阶乘(n int) int {
	r := 1
	i := 2
	for i <= n {
		r = r * i
		i = i + 1
	}
	return r
}

func 平方和(n int) int {
	total := 0
	i := 1
	for i <= n {
		total = total + i*i
		i = i + 1
	}
	return total
}

func 斐波那契(n int) int {
	a := 1
	b := 1
	i := 3
	for i <= n {
		c := a + b
		a = b
		b = c
		i = i + 1
	}
	return b
}

func 最大公约数(a int, b int) int {
	for b > 0 {
		t := a % b
		a = b
		b = t
	}
	return a
}

func 最小公倍数(a int, b int) int {
	g := 最大公约数(a, b)
	return a * b / g
}

func 素数个数(limit int) int {
	count := 0
	i := 2
	for i <= limit {
		if 是素数(i) {
			count = count + 1
		}
		i = i + 1
	}
	return count
}

func 完全数(limit int) int {
	best := 0
	i := 2
	for i <= limit {
		if 因子和(i)-i == i {
			best = i
		}
		i = i + 1
	}
	return best
}

func 真假值(b bool) int {
	if b {
		return 1
	}
	return 0
}

func main() {
	fmt.Println(阶乘(10))
	fmt.Println(斐波那契(20))
	fmt.Println(最大公约数(84, 36))
	fmt.Println(最小公倍数(21, 6))
	fmt.Println(因子个数(36))
	fmt.Println(因子和(36))
	fmt.Println(平方和(30))
	fmt.Println(素数个数(100))
	fmt.Println(完全数(1000))
	fmt.Println(真假值(是偶数(50)))
	fmt.Println(真假值(是素数(97)))
	fmt.Println(真假值(是素数(91)))
}
