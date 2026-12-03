package lex

// 本文件提供词表与符号表的可机判计数（手册 §1.2 / §1.3 / 判据 3、4、R-SER-01/02）。
// 数据只有一份：词表词来自 lexer.go 的 词表词/词表类型 并行切片；
// 这里只补充「手册口径的分组」与「符号表 13 类」，不复制词表内容。

// WordGroup 是手册 §1.3 的一个分组。
type WordGroup struct {
	Name  string
	Count int
}

// WordGroups 是手册 §1.3 的逐组条目数。逐组相加 = 115。
// 用于对账，不参与分词。
var WordGroups = []WordGroup{
	{"段标签", 28},
	{"类型词", 15},
	{"值词", 6},
	{"赋值比较逻辑算术", 16},
	{"位运算", 6},
	{"控制", 8},
	{"函数与泛型", 4},
	{"结构访问", 3},
	{"集合", 7},
	{"内存与硬件", 12},
	{"并发", 10},
}

// GenericConstraints 是 §1.3.2 的 4 个约束词。手册的 115 逐组和不含它们，
// 但它们在词法层是词表词，单列出来避免「115 里到底有没有它们」的歧义。
var GenericConstraints = []string{"可比较", "可复制", "可排序", "可哈希"}

// Symbol 是符号表的一类。
type Symbol struct {
	Glyph string
	Duty  string
}

// Symbols 是手册 §1.2 的 13 类符号（封版）。
var Symbols = []Symbol{
	{"《》", "篇名；跨篇访问前缀"},
	{"：", "段标签终止；构造/调用的字段分隔"},
	{"。", "句终，一行一句"},
	{"；", "条件句两分支分界"},
	{"，", "条件引导；分支内多句分隔"},
	{"、", "并列项列举"},
	{"「」", "文本字面量；内部符号按字面处理"},
	{"『』", "含 」的文本，用于转义"},
	{"【】", "调用、构造、内置操作"},
	{"（）", "注释，不参与求值"},
	{"〈〉", "类型标注、类型参数、容量参数"},
	{"．", "小数点（全角，别于句号）"},
	{"0-9", "数字字面量、索引"},
}

// WordStats 返回词表条目数、唯一词形数、重复词形（按首次出现顺序）。
func WordStats() (total int, unique int, dups []string) {
	words := WordList()
	count := make(map[string]int, len(words))
	order := make([]string, 0, len(words))
	for _, w := range words {
		if _, ok := count[w]; !ok {
			order = append(order, w)
		}
		count[w]++
	}
	for _, w := range order {
		if count[w] > 1 {
			dups = append(dups, w)
		}
	}
	return len(words), len(count), dups
}

// WordGroupSum 返回手册逐组条目之和。
func WordGroupSum() int {
	sum := 0
	for _, g := range WordGroups {
		sum += g.Count
	}
	return sum
}

// SymbolCount 返回符号表类数。
func SymbolCount() int { return len(Symbols) }
