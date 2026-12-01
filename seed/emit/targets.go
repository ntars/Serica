// 三地址程序：`.sir` 走一遍，产出与语言无关的指令序列，
// 再由 Go/C/Rust 三个渲染器输出源码（T-M5-01..03）。
package emit

import (
	"fmt"
	"strconv"
	"strings"

	"serica/seed/sir"
)

// 指令 是一条三地址语句。P 是附加操作数（参数、二元右值等）。
type 指令 struct {
	K string // decl|assign|textlit|bin|cmp|call|calldecl|if|else|endif|loop|loopcheck|loopend|
	// break|continue|ret|retunit|printtext|printi64|printf64|printlit|throw|strlit
	A string
	B string
	C string
	P []string
	T string
}

// 程序 是整模块的三地址形态。
type 程序 struct {
	记录 map[string][]字段
	全局 []字段
	函数 []*函数程序
	例子 [][]*sir.Node
	规则 *函数程序
	签名 map[string]string
}

type 函数程序 struct {
	名   string
	参数  []字段
	结果  string
	指令  []指令
	局部  []字段
	含循环 bool
	文本文 []string
}

// 编译到三地址 把模块翻成 程序。
func 编译到三地址(root *sir.Node) (*程序, error) {
	m := &模块{
		记录: map[string][]字段{}, 全局: map[string]字段{}, 函数: map[string]*函数{},
		通用: map[string]*函数{}, 串: map[string]string{}, 串内容: map[string]string{},
		已用块名: map[string]bool{},
	}
	if err := m.收集(root); err != nil {
		return nil, err
	}
	p := &程序{记录: m.记录, 例子: m.例子, 签名: map[string]string{}}
	for _, 名 := range m.全局序() {
		p.全局 = append(p.全局, m.全局[名])
	}
	for 名, f := range m.函数 {
		p.签名[名] = f.结果
	}
	for 名, f := range m.通用 {
		结 := f.结果
		if 是类型参数(f, 结) {
			结 = "Int64"
		}
		p.签名[名] = 结
	}
	for _, 名 := range m.函数序() {
		if err := p.发函数(m.函数[名], false); err != nil {
			return nil, fmt.Errorf("函数 %s：%w", 名, err)
		}
	}
	for _, 名 := range m.通用序() {
		if err := p.发函数(m.通用[名], true); err != nil {
			return nil, fmt.Errorf("通用 %s：%w", 名, err)
		}
	}
	for _, f := range p.函数 {
		if f.名 == "rule" {
			p.规则 = f
		}
	}
	if p.规则 == nil {
		return nil, fmt.Errorf("模块里没有规则函数 rule")
	}
	return p, nil
}

// 是类型参数 判断类型名是否为该泛型的类型参数（类型参数一律擦成 Int64）。
func 是类型参数(f *函数, t string) bool {
	if f.类型参数 != nil {
		if _, ok := f.类型参数[t]; ok {
			return true
		}
	}
	return false
}

func (p *程序) 发函数(f *函数, 泛型 bool) error {
	fp := &函数程序{名: f.名, 结果: f.结果}
	for _, 参 := range f.参数 {
		t := 参.类型
		if 泛型 && f.类型参数[t] {
			t = "Int64"
		}
		fp.参数 = append(fp.参数, 字段{名: 参.名, 类型: t})
	}
	if 泛型 && 是类型参数(f, fp.结果) {
		fp.结果 = "Int64"
	}
	if 泛型 {
		for i := range fp.参数 {
			if 是类型参数(f, fp.参数[i].类型) {
				fp.参数[i].类型 = "Int64"
			}
		}
	}
	if 泛型 {
		for i := range fp.局部 {
			if 是类型参数(f, fp.局部[i].类型) {
				fp.局部[i].类型 = "Int64"
			}
		}
	}
	p.签名[f.名] = fp.结果
	c := &三地址{程: p, 函: fp, 变量: map[string]string{}}
	for _, 参 := range fp.参数 {
		c.变量[参.名] = 参.类型
	}
	for _, g := range p.全局 {
		c.变量[g.名] = g.类型
	}
	for _, 子 := range f.体.List[1:] {
		if err := c.发语句(子); err != nil {
			return err
		}
	}
	if fp.结果 != "Unit" && (len(fp.指令) == 0 || fp.指令[len(fp.指令)-1].K != "ret") {
		fp.指令 = append(fp.指令, 指令{K: "retunit", T: fp.结果})
	}
	p.函数 = append(p.函数, fp)
	return nil
}

// 三地址 是把语句翻成指令的上下文。
type 三地址 struct {
	程  *程序
	函  *函数程序
	变量 map[string]string
	n  int
}

func (c *三地址) 新名() string {
	c.n++
	return fmt.Sprintf("t%d", c.n)
}

func (c *三地址) 加(条 指令) { c.函.指令 = append(c.函.指令, 条) }

func (c *三地址) 类型(名 string) string {
	if t, ok := c.变量[名]; ok {
		return t
	}
	return "Int64"
}

func (c *三地址) 发语句(n *sir.Node) error {
	if n == nil || len(n.List) == 0 {
		return nil
	}
	switch n.List[0].Atom {
	case "let":
		if len(n.List) < 4 {
			return nil
		}
		名 := n.List[1].Atom
		t := 类型串(n.List[2])
		值, err := c.表达式(n.List[3])
		if err != nil {
			return err
		}
		c.变量[名] = t
		c.加(指令{K: "decl", A: 名, B: 值, T: t})
	case "set":
		if len(n.List) < 3 {
			return nil
		}
		名 := n.List[1].Atom
		值, err := c.表达式(n.List[2])
		if err != nil {
			return err
		}
		c.加(指令{K: "assign", A: 名, B: 值, T: c.类型(名)})
	case "set-index":
		if len(n.List) < 4 {
			return nil
		}
		名 := n.List[1].Atom
		idx, err := c.表达式(n.List[2])
		if err != nil {
			return err
		}
		值, err := c.表达式(n.List[3])
		if err != nil {
			return err
		}
		c.加(指令{K: "call", A: "", B: "rt_set", P: []string{名, idx, 值}, T: "Unit"})
	case "if":
		if len(n.List) < 2 {
			return nil
		}
		条件, err := c.表达式(n.List[1])
		if err != nil {
			return err
		}
		c.加(指令{K: "if", A: 条件})
		if t := 找子句(n, "then"); t != nil {
			if err := c.发组(t.List[1:]); err != nil {
				return err
			}
		}
		if e := 找子句(n, "else"); e != nil {
			c.加(指令{K: "else"})
			if err := c.发组(e.List[1:]); err != nil {
				return err
			}
		}
		c.加(指令{K: "endif"})
	case "loop":
		c.加(指令{K: "loop"})
		if len(n.List) >= 2 {
			条件, err := c.表达式(n.List[1])
			if err != nil {
				return err
			}
			c.加(指令{K: "loopcheck", A: 条件})
		}
		if b := 找子句(n, "body"); b != nil {
			if err := c.发组(b.List[1:]); err != nil {
				return err
			}
		}
		c.加(指令{K: "loopend"})
	case "break":
		c.加(指令{K: "break"})
	case "continue":
		c.加(指令{K: "continue"})
	case "return":
		if len(n.List) < 2 {
			c.加(指令{K: "retunit"})
			return nil
		}
		v, err := c.表达式(n.List[1])
		if err != nil {
			return err
		}
		c.加(指令{K: "ret", A: v, T: c.函.结果})
	case "return-unit":
		c.加(指令{K: "retunit"})
	case "throw":
		if len(n.List) >= 2 {
			v, err := c.表达式(n.List[1])
			if err != nil {
				return err
			}
			c.加(指令{K: "throw", A: v})
		}
	case "call":
		_, err := c.调用(n, false)
		return err
	case "print":
		for _, 参 := range n.List[1:] {
			v, err := c.表达式(参)
			if err != nil {
				return err
			}
			switch c.言类型(参) {
			case "Text":
				c.加(指令{K: "printtext", A: v})
			case "Float64":
				c.加(指令{K: "printf64", A: v})
			default:
				c.加(指令{K: "printi64", A: v})
			}
		}
	case "try":
		if b := 找子句(n, "body"); b != nil {
			return c.发组(b.List[1:])
		}
	case "parallel":
		if b := 找子句(n, "body"); b != nil {
			return c.发组(b.List[1:])
		}
	case "lock", "unlock":
		return nil
	case "atomic-加":
		if len(n.List) < 3 {
			return nil
		}
		名 := n.List[1].Atom
		旧 := c.新名()
		c.加(指令{K: "decl", A: 旧, B: 名, T: c.类型(名)})
		v, err := c.表达式(n.List[2])
		if err != nil {
			return err
		}
		新 := c.新名()
		c.加(指令{K: "bin", A: 新, B: "add", P: []string{旧, v}, T: c.类型(名)})
		c.加(指令{K: "assign", A: 名, B: 新, T: c.类型(名)})
	case "match":
		if len(n.List) < 2 {
			return nil
		}
		主, err := c.表达式(n.List[1])
		if err != nil {
			return err
		}
		文本 := c.言类型(n.List[1]) == "Text"
		结束 := c.新名()
		c.加(指令{K: "loop"})
		c.加(指令{K: "loopcheck", A: "0"})
		for _, 子 := range n.List[2:] {
			if len(子.List) == 0 || 子.List[0].Atom != "case" || len(子.List) < 2 {
				continue
			}
			模, err := c.表达式(子.List[1])
			if err != nil {
				return err
			}
			条件 := c.新名()
			op := "eq"
			if 文本 {
				op = "teq"
			}
			c.加(指令{K: "cmp", A: 条件, B: op, P: []string{主, 模}, T: "Bool"})
			c.加(指令{K: "loop"})
			c.加(指令{K: "loopcheck", A: 条件})
			if b := 找子句(子, "body"); b != nil {
				if err := c.发组(b.List[1:]); err != nil {
					return err
				}
			}
			c.加(指令{K: "break"})
			c.加(指令{K: "loopend"})
		}
		c.加(指令{K: "break"})
		c.加(指令{K: "loopend"})
		_ = 结束
	}
	return nil
}

func (c *三地址) 发组(ns []*sir.Node) error {
	for _, n := range ns {
		if err := c.发语句(n); err != nil {
			return err
		}
	}
	return nil
}

// 表达式 发出一条或多条指令，返回结果寄存器/名字。
func (c *三地址) 表达式(n *sir.Node) (string, error) {
	if n == nil {
		return "0", nil
	}
	if n.Str {
		名 := c.新名()
		c.加(指令{K: "textlit", A: 名, B: n.Atom})
		return 名, nil
	}
	if n.Atom != "" {
		if 是整数(n.Atom) {
			return n.Atom, nil
		}
		if _, err := strconv.ParseFloat(n.Atom, 64); err == nil {
			return n.Atom, nil
		}
		switch n.Atom {
		case "true":
			return "1", nil
		case "false":
			return "0", nil
		}
		return n.Atom, nil
	}
	if len(n.List) == 0 {
		return "0", nil
	}
	switch n.List[0].Atom {
	case "binary":
		return c.二元(n)
	case "unary":
		if len(n.List) < 3 {
			return "0", nil
		}
		v, err := c.表达式(n.List[2])
		if err != nil {
			return "", err
		}
		名 := c.新名()
		switch n.List[1].Atom {
		case "not", "不是", "取反":
			c.加(指令{K: "cmp", A: 名, B: "not", P: []string{v}, T: "Bool"})
		case "neg", "负":
			c.加(指令{K: "bin", A: 名, B: "neg", P: []string{v}, T: c.类型(v)})
		default:
			return v, nil
		}
		return 名, nil
	case "call":
		return c.调用(n, true)
	case "collection":
		return c.集合(n)
	case "index":
		if len(n.List) < 3 {
			return "0", nil
		}
		表, err := c.表达式(n.List[1])
		if err != nil {
			return "", err
		}
		idx, err := c.表达式(n.List[2])
		if err != nil {
			return "", err
		}
		名 := c.新名()
		c.加(指令{K: "call", A: 名, B: "rt_get", P: []string{表, idx}, T: "Int64"})
		return 名, nil
	case "field":
		if len(n.List) < 3 {
			return "0", nil
		}
		基, err := c.表达式(n.List[1])
		if err != nil {
			return "", err
		}
		名 := c.新名()
		字段类型 := "Int64"
		基类型 := ""
		if len(n.List[1].List) == 0 {
			基类型 = c.变量[n.List[1].Atom]
		}
		for _, f := range c.程.记录[基类型] {
			if f.名 == n.List[2].Atom {
				字段类型 = f.类型
			}
		}
		c.加(指令{K: "decl", A: 名, B: "field", T: 字段类型, C: 基 + "." + n.List[2].Atom})
		c.函.指令[len(c.函.指令)-1].C = 基 + "." + n.List[2].Atom
		return 名, nil
	case "list-literal":
		名 := c.新名()
		c.加(指令{K: "call", A: 名, B: "rt_new_list", T: "(list Int64)"})
		for _, 元 := range n.List[1:] {
			v, err := c.表达式(元)
			if err != nil {
				return "", err
			}
			c.加(指令{K: "call", B: "rt_push", P: []string{名, v}, T: "Unit"})
		}
		return 名, nil
	case "zero":
		t := "Int64"
		if len(n.List) >= 2 {
			t = 类型串(n.List[1])
		}
		名 := c.新名()
		c.加(指令{K: "decl", A: 名, B: c.零(t), T: t})
		return 名, nil
	case "cast":
		// (cast 值 目标类型)：先算值，再按目标类型发一条 cast 指令
		if len(n.List) >= 3 {
			v, err := c.表达式(n.List[1])
			if err != nil {
				return "", err
			}
			目 := 类型串(n.List[2])
			源 := c.类型(v)
			if 目 == 源 {
				return v, nil
			}
			名 := c.新名()
			c.加(指令{K: "cast", A: 名, B: v, C: 目, T: 源})
			// 结果名必须登记类型：后续二元指令靠它决定结果类型
			c.变量[名] = 目
			return 名, nil
		}
	case "paren", "labeled":
		if len(n.List) >= 2 {
			return c.表达式(n.List[len(n.List)-1])
		}
	case "enum-member":
		return "0", nil
	}
	return "0", nil
}

func (c *三地址) 零(t string) string {
	switch t {
	case "Text", "文本":
		return `"`
	case "Float64", "小数":
		return "0.0"
	case "Bool", "真假":
		return "0"
	}
	if strings.HasPrefix(t, "(list") || strings.HasPrefix(t, "list") {
		return "nil"
	}
	return "0"
}

func (c *三地址) 二元(n *sir.Node) (string, error) {
	if len(n.List) < 4 {
		return "0", nil
	}
	op := n.List[1].Atom
	// 并且/或者 必须短路（§1.7.4）：右侧只在需要时求值。
	if op == "and" || op == "并且" || op == "or" || op == "或者" {
		return c.短路(n, op)
	}
	左, err := c.表达式(n.List[2])
	if err != nil {
		return "", err
	}
	右, err := c.表达式(n.List[3])
	if err != nil {
		return "", err
	}
	左言 := c.言类型(n.List[2])
	右言 := c.言类型(n.List[3])
	名 := c.新名()
	switch op {
	case "concat", "连接":
		c.加(指令{K: "call", A: 名, B: "rt_concat", P: []string{左, 右}, T: "Text"})
		return 名, nil
	case "eq", "ne", "等于", "不等于":
		if 左言 == "Text" || 右言 == "Text" {
			b := "teq"
			if op == "ne" || op == "不等于" {
				b = "tne"
			}
			c.加(指令{K: "cmp", A: 名, B: b, P: []string{左, 右}, T: "Bool"})
			return 名, nil
		}
		指令操作 := "eq"
		if op == "ne" || op == "不等于" {
			指令操作 = "ne"
		}
		c.加(指令{K: "cmp", A: 名, B: 指令操作, P: []string{左, 右}, T: "Bool"})
		return 名, nil
	case "gt", "lt", "ge", "le", "大于", "小于", "不小于", "不大于":
		换 := map[string]string{"gt": "gt", "lt": "lt", "ge": "ge", "le": "le",
			"大于": "gt", "小于": "lt", "不小于": "ge", "不大于": "le"}[op]
		c.加(指令{K: "cmp", A: 名, B: 换, P: []string{左, 右}, T: "Bool"})
		return 名, nil
	case "and", "并且":
		c.加(指令{K: "cmp", A: 名, B: "and", P: []string{左, 右}, T: "Bool"})
		return 名, nil
	case "or", "或者":
		c.加(指令{K: "cmp", A: 名, B: "or", P: []string{左, 右}, T: "Bool"})
		return 名, nil
	}
	结果 := "Int64"
	if 左言 == "Float64" || 右言 == "Float64" {
		结果 = "Float64"
	} else if 左言 == "Text" || 右言 == "Text" {
		结果 = "Text"
	}
	换 := map[string]string{
		"add": "add", "加上": "add", "sub": "sub", "减去": "sub", "mul": "mul", "乘以": "mul",
		"div": "div", "除以": "div", "mod": "mod", "取余": "mod",
		"shl": "shl", "左移": "shl", "shr": "shr", "右移": "shr",
		"band": "band", "按位与": "band", "bor": "bor", "按位或": "bor",
		"bxor": "bxor", "按位异或": "bxor",
	}[op]
	if 换 == "" {
		换 = "add"
	}
	c.加(指令{K: "bin", A: 名, B: 换, P: []string{左, 右}, T: 结果})
	return 名, nil
}

// 短路 把「并且」「或者」发成条件分支：右侧只在左侧不够用时才求值（§1.7.4）。
// 结果落在 Bool 临时变量里，两个分支各自只写一次。
func (c *三地址) 短路(n *sir.Node, op string) (string, error) {
	左, err := c.表达式(n.List[2])
	if err != nil {
		return "", err
	}
	名 := c.新名()
	c.变量[名] = "Bool"
	c.加(指令{K: "decl", A: 名, B: 布尔字面(左), T: "Bool"})
	是或 := op == "or" || op == "或者"
	条件 := 名
	if 是或 {
		条件 = "!" + 名
	}
	c.加(指令{K: "if", A: 条件})
	右, err := c.表达式(n.List[3])
	if err != nil {
		return "", err
	}
	c.加(指令{K: "assign", A: 名, B: 右, T: "Bool"})
	c.加(指令{K: "endif"})
	return 名, nil
}

func (c *三地址) 集合(n *sir.Node) (string, error) {
	if len(n.List) < 3 {
		return "0", nil
	}
	op := n.List[1].Atom
	名 := c.新名()
	switch op {
	case "len-text", "字数":
		v, err := c.表达式(n.List[2])
		if err != nil {
			return "", err
		}
		c.加(指令{K: "call", A: 名, B: "rt_text_len", P: []string{v}, T: "Int64"})
		return 名, nil
	case "len-list", "项数":
		v, err := c.表达式(n.List[2])
		if err != nil {
			return "", err
		}
		c.加(指令{K: "call", A: 名, B: "rt_len", P: []string{v}, T: "Int64"})
		return 名, nil
	case "slice", "截取":
		if len(n.List) < 5 {
			return "0", nil
		}
		a, err := c.表达式(n.List[2])
		if err != nil {
			return "", err
		}
		起, err := c.表达式(n.List[3])
		if err != nil {
			return "", err
		}
		止, err := c.表达式(n.List[4])
		if err != nil {
			return "", err
		}
		c.加(指令{K: "call", A: 名, B: "rt_slice", P: []string{a, 起, 止}, T: "Text"})
		return 名, nil
	}
	return "0", nil
}

func (c *三地址) 调用(n *sir.Node, 要值 bool) (string, error) {
	if len(n.List) < 2 {
		return "0", nil
	}
	名 := n.List[1].Atom
	实参 := n.List[2:]
	var 已发 []string
	for _, 参 := range 实参 {
		v, err := c.表达式(参)
		if err != nil {
			return "", err
		}
		已发 = append(已发, v)
	}
	switch 名 {
	case "字符", "zi_fu":
		if len(已发) >= 1 {
			if c.言类型(实参[0]) == "Text" {
				return 已发[0], nil
			}
			名 := c.新名()
			c.加(指令{K: "call", A: 名, B: "rt_text_from_char", P: []string{已发[0]}, T: "Text"})
			return 名, nil
		}
		return "\"\"", nil
	case "追加", "zhui_jia", "append":
		c.加(指令{K: "call", B: "rt_push", P: 已发, T: "Unit"})
		return "0", nil
	case "删除", "shan_chu", "remove":
		c.加(指令{K: "call", B: "rt_remove", P: 已发, T: "Unit"})
		return "0", nil
	case "插入", "cha_ru", "insert":
		c.加(指令{K: "call", B: "rt_insert", P: 已发, T: "Unit"})
		return "0", nil
	case "文本化", "wen_ben_u5316", "转换文本":
		if len(已发) >= 1 {
			名 := c.新名()
			函 := "rt_text_from_i64"
			if len(实参) >= 1 {
				switch c.言类型(实参[0]) {
				case "Bool", "真假":
					函 = "rt_text_from_bool"
				case "Float64", "小数":
					函 = "rt_text_from_f64"
				}
			}
			c.加(指令{K: "call", A: 名, B: 函, P: 已发[:1], T: "Text"})
			return 名, nil
		}
		return "\"\"", nil
	case "连接", "lian_jie":
		if len(已发) >= 2 {
			名 := c.新名()
			c.加(指令{K: "call", A: 名, B: "rt_concat", P: 已发[:2], T: "Text"})
			return 名, nil
		}
		return "\"\"", nil
	case "字数", "len_text":
		if len(已发) >= 1 {
			名 := c.新名()
			c.加(指令{K: "call", A: 名, B: "rt_text_len", P: 已发[:1], T: "Int64"})
			return 名, nil
		}
		return "0", nil
	case "jie_qu", "截取":
		if len(已发) >= 3 {
			名 := c.新名()
			c.加(指令{K: "call", A: 名, B: "rt_slice", P: 已发[:3], T: "Text"})
			return 名, nil
		}
	}
	// 记录构造
	if _, ok := c.程.记录[名]; ok {
		槽 := c.新名()
		c.加(指令{K: "decl", A: 槽, B: "record", T: 名})
		for i, 参 := range 实参 {
			if len(参.List) < 3 || 参.List[0].Atom != "labeled" || i >= len(已发) {
				continue
			}
			c.加(指令{K: "assign", A: 槽 + "." + 参.List[1].Atom, B: 已发[i], T: "字段"})
		}
		return 槽, nil
	}
	// 普通函数/通用
	结 := c.程.签名[名]
	if 结 == "" {
		结 = "Unit"
	}
	if 要值 && 结 != "Unit" {
		临时 := c.新名()
		c.加(指令{K: "call", A: 临时, B: 名, P: 已发, T: 结})
		return 临时, nil
	}
	c.加(指令{K: "call", B: 名, P: 已发, T: "Unit"})
	return "0", nil
}

func (c *三地址) 言类型(n *sir.Node) string {
	if n == nil {
		return "Int64"
	}
	if n.Str {
		return "Text"
	}
	if n.Atom != "" {
		if _, err := strconv.ParseFloat(n.Atom, 64); err == nil && !是整数(n.Atom) {
			return "Float64"
		}
		if t, ok := c.变量[n.Atom]; ok {
			return t
		}
		return "Int64"
	}
	if len(n.List) == 0 {
		return "Int64"
	}
	switch n.List[0].Atom {
	case "binary":
		if len(n.List) >= 4 {
			switch n.List[1].Atom {
			case "eq", "ne", "gt", "lt", "ge", "le", "and", "or", "等于", "不等于", "大于", "小于", "不小于", "不大于", "并且", "或者":
				return "Bool"
			case "concat", "连接":
				return "Text"
			}
			左 := c.言类型(n.List[2])
			右 := c.言类型(n.List[3])
			if 左 == "Float64" || 右 == "Float64" {
				return "Float64"
			}
			if 左 == "Text" || 右 == "Text" {
				return "Text"
			}
		}
	case "collection":
		switch n.List[1].Atom {
		case "len-text", "len-list", "字数", "项数":
			return "Int64"
		case "slice", "截取", "concat", "连接":
			return "Text"
		}
	case "list-literal":
		return "(list Int64)"
	case "call":
		if len(n.List) >= 2 {
			名 := n.List[1].Atom
			if _, ok := c.程.记录[名]; ok {
				return 名
			}
			if c.程.规则 != nil {
				for _, f := range c.程.函数 {
					if f.名 == 名 {
						return f.结果
					}
				}
			}
			switch 名 {
			case "jie_qu", "截取", "连接", "字符", "zi_fu":
				return "Text"
			}
		}
	case "cast":
		if len(n.List) >= 3 {
			return 类型串(n.List[2])
		}
	case "zero":
		if len(n.List) >= 2 {
			return 类型串(n.List[1])
		}
	}
	return "Int64"
}

// EmitGo 把 `.sir` 翻成 Go 源码（T-M5-03）。
func EmitGo(root *sir.Node) (string, error) {
	p, err := 编译到三地址(root)
	if err != nil {
		return "", err
	}
	return 渲染Go(p), nil
}

// 例子集 返回可执行入口要跑的例段；没有例段时给一个空例（按零参数调用规则）。
func 例子集(p *程序) [][]*sir.Node {
	if len(p.例子) > 0 {
		return p.例子
	}
	return [][]*sir.Node{nil}
}

// 布尔字面 把 0/1 换成渲染器认得的布尔字面，方便 Go/Rust 生成合法源码。
func 布尔字面(值 string) string {
	switch 值 {
	case "1":
		return "true"
	case "0":
		return "false"
	}
	return 值
}
