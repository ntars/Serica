package check

import (
	"strings"
	"testing"

	"serica/seed/lex"
	"serica/seed/parse"
)

// 解析 把源码串跑成 AST，用于 ARC 单测。
func 解析(t *testing.T, src string) *parse.Article {
	t.Helper()
	tokens, lexErrs := lex.New(src).Tokenize()
	if len(lexErrs) > 0 {
		t.Fatalf("词法错误：%v", lexErrs[0])
	}
	art, parseErrs := parse.New(tokens).Parse()
	if len(parseErrs) > 0 {
		t.Fatalf("语法错误：%v", parseErrs[0])
	}
	return art
}

// 各条规则至少一个插入点（手册 §1.10.2）。
func TestARC五条规则(t *testing.T) {
	源码 := `《自动内存》
设定：名额〈文本〉、副本〈文本〉、清单〈列表〈文本〉〉。

函数：取名额，参数为甲〈文本〉，结果为文本。
返回甲。
段结束。

规则：
名额记为「张三」。
副本记为名额。
清单记为列表【名额】。
段结束。

例：名额记为「张三」。副本记为「张三」。清单记为列表【「张三」】。

输出：名额、副本、清单。
`
	注 := ARC(解析(t, 源码))
	按规则 := map[int]int{}
	for _, n := range 注 {
		按规则[n.规则]++
	}
	for _, r := range []int{1, 2, 3, 4} {
		if 按规则[r] == 0 {
			t.Errorf("规则 %d 没有插入点，实际：%v", r, 注)
		}
	}
}

// 规则 5：弱引用赋值不持有；系统段不插 ARC（§1.10.4）。
func TestARC弱引用与系统段(t *testing.T) {
	源码 := `《自动内存弱引用》

记录：节点。
值〈整数〉。
下一个〈可选〈弱引用〈节点〉〉〉。

设定：甲〈文本〉、乙〈文本〉。

规则：
甲记为「张三」。
乙记为弱引用【甲】。
段结束。

例：甲记为「张三」。乙记为「张三」。

输出：甲、乙。
`
	注 := ARC(解析(t, 源码))
	有弱 := false
	for _, n := range 注 {
		if n.规则 == 5 && strings.Contains(n.String(), "乙") {
			有弱 = true
		}

	}
	if !有弱 {
		t.Errorf("缺少规则 5 的弱引用插入点：%v", 注)
	}
}
