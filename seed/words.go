package main

import (
	"fmt"

	"serica/seed/lex"
)

// cmdWords 实现 `serica words [--count]`（手册判据 3 / R-SER-01）。
// --count 只输出条目数；不带参数输出分组与去重对账，便于反谎报核对。
func cmdWords(args []string) int {
	total, unique, dups := lex.WordStats()
	count := false
	for _, a := range args {
		if a == "--count" {
			count = true
		}
	}
	if count {
		fmt.Println(total)
		return 0
	}
	fmt.Printf("词表：TOTAL=%d UNIQUE=%d DUP=%d\n", total, unique, len(dups))
	if len(dups) > 0 {
		counter := map[string]int{}
		for _, w := range lex.WordList() {
			counter[w]++
		}
		fmt.Print("重复词形：")
		for i, w := range dups {
			if i > 0 {
				fmt.Print("、")
			}
			fmt.Printf("%s×%d", w, counter[w])
		}
		fmt.Println()
	}
	// 手册 §1.3 写「去重后 112」，但它自己那张表只有两行真有两个位置：
	// 「函数」（段标签/类型词）与「空」（类型词/值词）；第三行「《篇名》」的位置二是「—」，
	// 没有第二个位置就不构成重复。按表算应为 113，和这里一致。别改实现去凑那个数。
	fmt.Printf("去重口径：%d = %d 条目 − %d 处同形异位（手册 §1.3 正文写 112，按其表应作 113）\n", unique, total, len(dups))
	fmt.Print("分组：")
	for i, g := range lex.WordGroups {
		if i > 0 {
			fmt.Print(" / ")
		}
		fmt.Printf("%s %d", g.Name, g.Count)
	}
	fmt.Printf("\n分组和：%d（手册 §1.3 口径）\n", lex.WordGroupSum())
	fmt.Printf("泛型约束（不计入 115）：%d\n", len(lex.GenericConstraints))
	return 0
}

// cmdSymbols 实现 `serica symbols [--count]`（手册判据 4 / R-SER-02）。
func cmdSymbols(args []string) int {
	count := false
	for _, a := range args {
		if a == "--count" {
			count = true
		}
	}
	if count {
		fmt.Println(lex.SymbolCount())
		return 0
	}
	fmt.Printf("符号表：TOTAL=%d\n", lex.SymbolCount())
	for i, s := range lex.Symbols {
		fmt.Printf("%2d. %s — %s\n", i+1, s.Glyph, s.Duty)
	}
	return 0
}
