// Package sir 实现 `.sir`（Serica IR，手册 §2.3）的读写。
//
// `.sir` 是纯文本 S-表达式：括号是 ASCII `(` `)`，注释从 `;;` 到行尾，
// 原子是裸标识符 / 数字 / 双引号字符串，缩进固定 2 空格。名字用 ASCII
// （中文名经拼音表映射，见 pinyin.go），这样 Taycho-OS 与四个发射器都
// 不必关心中文编码。
package sir

import (
	"fmt"
	"strings"
)

// Node 是 S-表达式的一个节点：要么是原子（List 为空），要么是列表。
type Node struct {
	Atom string  // 原子文本（列表节点为空）
	Str  bool    // 原子是双引号字符串（打印时加引号，校验时不当作名字）
	List []*Node // 子节点（原子节点为空）
	Line int     // 起始行号，便于诊断
}

// 原子节点构造
func A(atom string) *Node { return &Node{Atom: atom} }

// S 构造字符串原子（打印时带双引号）。
func S(text string) *Node { return &Node{Atom: text, Str: true} }

// 列表节点构造
func L(items ...*Node) *Node { return &Node{List: items} }

// 是否原子
func (n *Node) IsAtom() bool { return n != nil && n.List == nil }

// 列表首元素（操作符/头），非列表返回空串
func (n *Node) Head() string {
	if n == nil || len(n.List) == 0 {
		return ""
	}
	return n.List[0].Atom
}

// 第 i 个子节点，越界返回 nil
func (n *Node) At(i int) *Node {
	if n == nil || i < 0 || i >= len(n.List) {
		return nil
	}
	return n.List[i]
}

// 打印成 `.sir` 文本：2 空格缩进，原子间单空格，列表换行展开。
func Print(n *Node) string {
	var sb strings.Builder
	printNode(&sb, n, 0, false)
	sb.WriteString("\n")
	return sb.String()
}

// PrintModule 打印模块并附固定头注释。
func PrintModule(n *Node) string {
	return ";; serica IR v1\n" + Print(n)
}

func printNode(sb *strings.Builder, n *Node, 深度 int, 行内 bool) {
	if n == nil {
		sb.WriteString("()")
		return
	}
	if n.IsAtom() {
		if n.Str {
			sb.WriteString("\"" + strings.ReplaceAll(n.Atom, "\"", "\\\"") + "\"")
			return
		}
		sb.WriteString(n.Atom)
		return
	}
	if !行内 {
		sb.WriteString(strings.Repeat("  ", 深度))
	}
	sb.WriteString("(")
	for i, 子 := range n.List {
		if i > 0 {
			sb.WriteString(" ")
		}
		if 子 != nil && !子.IsAtom() && 子.Head() != "" && len(子.List) > 1 && 可换行(子.Head()) {
			sb.WriteString("\n")
			printNode(sb, 子, 深度+1, false)
			continue
		}
		printNode(sb, 子, 深度+1, true)
	}
	sb.WriteString(")")
}

// 可换行 决定子列表是否另起一行：结构性子句展开，短表达式保持行内。
func 可换行(头 string) bool {
	switch 头 {
	case "let", "set", "set-index", "if", "then", "else", "loop", "body", "match",
		"case", "try", "catch", "finally", "parallel", "func", "generic", "type",
		"record", "field", "module", "params", "result", "const", "enum", "union":
		return true
	}
	return false
}

// quote 需要时给原子加引号（含空白或括号时）。
func quote(s string) string {
	if s == "" {
		return "\"\""
	}
	if strings.ContainsAny(s, " \t\n()\"") {
		return "\"" + strings.ReplaceAll(s, "\"", "\\\"") + "\""
	}
	return s
}

// 打印错误位置
func 位置(n *Node) string {
	if n == nil {
		return "?"
	}
	return fmt.Sprintf("第 %d 行", n.Line)
}
