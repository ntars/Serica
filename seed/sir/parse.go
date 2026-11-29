package sir

import (
	"fmt"
	"strconv"
	"strings"
)

// Error 是 `.sir` 读写错误（格式不符 §2.3）。
type Error struct {
	Line    int
	Message string
}

func (e Error) Error() string { return fmt.Sprintf("第 %d 行：%s", e.Line, e.Message) }

type 词 struct {
	文本 string
	行   int
	是串 bool
}

// Parse 把 `.sir` 文本读成 S-表达式树。整份文本必须恰好是一个列表节点。
func Parse(src string) (*Node, []Error) {
	词表, errs := 分词(src)
	if len(errs) > 0 {
		return nil, errs
	}
	var 位置 int
	var 错误 []Error
	var 读一个 func() *Node
	读一个 = func() *Node {
		if 位置 >= len(词表) {
			return nil
		}
		t := 词表[位置]
		if t.文本 == ")" {
			错误 = append(错误, Error{Line: t.行, Message: "多余的右括号「)」"})
			位置++
			return nil
		}
		if t.文本 != "(" {
			位置++
			return &Node{Atom: t.文本, Str: t.是串, Line: t.行}
		}
		节点 := &Node{List: []*Node{}, Line: t.行}
		位置++
		for {
			if 位置 >= len(词表) {
				错误 = append(错误, Error{Line: t.行, Message: "列表未闭合：缺少「)」"})
				return 节点
			}
			if 词表[位置].文本 == ")" {
				位置++
				return 节点
			}
			子 := 读一个()
			if 子 == nil {
				return 节点
			}
			节点.List = append(节点.List, 子)
		}
	}
	根 := 读一个()
	if 根 == nil {
		return nil, []Error{{Line: 1, Message: "空输入：需要一个 (module …) 顶层列表"}}
	}
	if 根.IsAtom() {
		return nil, []Error{{Line: 根.Line, Message: "顶层必须是列表，不能是原子或字符串"}}
	}
	if 位置 < len(词表) {
		错误 = append(错误, Error{Line: 词表[位置].行, Message: "顶层只允许一个列表：多余内容"})
	}
	if len(错误) > 0 {
		return nil, 错误
	}
	return 根, nil
}

// 分词 处理 `;;` 注释、括号、双引号字符串与裸原子。
func 分词(src string) ([]词, []Error) {
	var 出 []词
	var 错误 []Error
	行 := 1
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\n':
			行++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == ';' && i+1 < len(src) && src[i+1] == ';':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '(' || c == ')':
			出 = append(出, 词{文本: string(c), 行: 行})
			i++
		case c == '"':
			起 := 行
			i++
			var sb strings.Builder
			闭合 := false
			for i < len(src) {
				if src[i] == '\\' && i+1 < len(src) {
					sb.WriteByte(src[i+1])
					i += 2
					continue
				}
				if src[i] == '"' {
					闭合 = true
					i++
					break
				}
				if src[i] == '\n' {
					行++
				}
				sb.WriteByte(src[i])
				i++
			}
			if !闭合 {
				错误 = append(错误, Error{Line: 起, Message: "字符串未闭合：缺少结尾的「\"」"})
				return 出, 错误
			}
			出 = append(出, 词{文本: sb.String(), 行: 起, 是串: true})
		default:
			起 := 行
			var sb strings.Builder
			for i < len(src) && !strings.ContainsRune(" \t\r\n()", rune(src[i])) {
				if src[i] == ';' && i+1 < len(src) && src[i+1] == ';' {
					break
				}
				sb.WriteByte(src[i])
				i++
			}
			出 = append(出, 词{文本: sb.String(), 行: 起})
		}
	}
	return 出, 错误
}

// Number 判断原子是否是十进制整数，返回数值。
func Number(s string) (int64, bool) {
	v, err := strconv.ParseInt(s, 10, 64)
	return v, err == nil
}
