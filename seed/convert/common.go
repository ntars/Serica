// 转换器共享辅助：命名、词表防御、索引基数换算。
// T-M7-01（Python 前端）与 T-M7-02（C 前端）共用。
package convert

import (
	"fmt"
	"strings"

	"serica/seed/lex"
)

// 字母表 把 ASCII 标识符逐字母转成汉字，保证生成的名字能通过 Serica 词法。
var 字母表 = map[byte]string{
	'a': "阿", 'b': "波", 'c': "次", 'd': "德", 'e': "俄", 'f': "夫", 'g': "格",
	'h': "哈", 'i': "伊", 'j': "日", 'k': "卡", 'l': "勒", 'm': "姆", 'n': "讷",
	'o': "哦", 'p': "坡", 'q': "奇", 'r': "尔", 's': "思", 't': "特", 'u': "乌",
	'v': "维", 'w': "吴", 'x': "希", 'y': "尤", 'z': "兹",
}

var 序号词 = []string{"甲", "乙", "丙", "丁", "戊", "己", "庚", "辛", "壬", "癸"}

// 安全名 把候选名改成不含词表词且未被占用的名字。
// 后缀追加消不掉前缀词（非空 → 非空甲 仍含「非」），必须整体替换。
func 安全名(基 string, 已用名 map[string]bool) string {
	if !含词表词(基) && !已用名[基] {
		return 基
	}
	for i := 0; i < 200; i++ {
		出 := "名" + 序号词[i%10] + 序号词[(i/10)%10]
		if !已用名[出] && !含词表词(出) {
			return 出
		}
	}
	return "名甲甲" + 序号词[len(已用名)%10]
}

// 含词表词 判断名字里是否出现任一词表词。词法按长优先切词，
// 名字只要「包含」词表词就会被切开（如 非空 → 非 + 空），所以必须按子串判定。
func 含词表词(名 string) bool {
	for w := range 词表词集 {
		if w != "" && strings.Contains(名, w) {
			return true
		}
	}
	return false
}

// 词表词集 用于名字防御：转换出的标识符不得含有词表词或内置名（§8.5 硬约束）。
// 词法按长优先切词，内置名表（§1.4.1）优先于词表匹配，所以名字里只要出现
// 内置名（如「绝对值」）也会被切开——两套词都得躲。
var 词表词集 = func() map[string]bool {
	m := make(map[string]bool)
	for _, w := range lex.WordList() {
		m[w] = true
	}
	for _, w := range lex.BuiltinNames() {
		m[w] = true
	}
	// 类型词与值词也要躲（整数/文本/真/假/空 …）
	for _, w := range []string{"整数", "正整数", "小数", "真假", "字符", "文本", "空",
		"数组", "列表", "指针", "可选", "成败", "弱引用", "易变", "可比较", "可复制",
		"可排序", "可哈希", "真", "假", "空指针", "空文本", "零值"} {
		m[w] = true
	}
	return m
}()

// 汉字化 纯转换：把 Python 标识符转成汉字形式，不登记、不去重。
func 汉字化(名 string) string {
	var b strings.Builder
	for i := 0; i < len(名); i++ {
		c := 名[i]
		if c == '_' {
			b.WriteString("_")
			continue
		}
		if c >= 'A' && c <= 'Z' {
			c = c - 'A' + 'a'
		}
		if 汉, ok := 字母表[c]; ok {
			b.WriteString(汉)
			continue
		}
		if c >= '0' && c <= '9' {
			// 全角数字不能进标识符（词法 E1004），数字一律换成汉字数字
			b.WriteRune([]rune("零一二三四五六七八九")[c-'0'])
			continue
		}
		if c >= 0x80 {
			b.WriteByte(c) // 汉字等多字节 UTF-8 原样保留
		}
	}
	return b.String()
}

// 加一 把半角数字字面量字符串加一并返回半角文本（§8.4：索引基数 +1）。
func 加一(字面 string) string {
	n := 0
	for i := 0; i < len(字面); i++ {
		c := 字面[i]
		if c < '0' || c > '9' {
			return 字面
		}
		n = n*10 + int(c-'0')
	}
	return fmt.Sprintf("%d", n+1)
}

// isLiteralNumber 判断字符串是否仅为纯数字字面量（如 "0", "123"）。
func isLiteralNumber(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// 是简单标识符 判断表达式文本是不是单个名字（汉字/下划线/全角数字），
// 只有这种下标才可以直接跟在「的第」后面。
func 是简单标识符(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r == '_' || (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0xFF10 && r <= 0xFF19) {
			continue
		}
		return false
	}
	return true
}
