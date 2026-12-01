//go:build ignore

package main

import "fmt"

func main() {
	a := []int{5, 3, 8, 1}
	n := len(a)
	sum := 0
	for i := 0; i < n; i++ {
		sum += a[i]
	}
	fmt.Printf("n=%d sum=%d\n", n, sum)
}
