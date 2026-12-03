// Rust 前端的发射器：把 Rust 语法树翻成 Serica 源码（§8.2 的 P2）。
//
// 关键约束：Serica 没有括号（§1.7.3），所以凡是「Rust 优先级顺序与 Serica 不同」
// 的子式，都要先落一个临时变量再参与外层运算。实现方式是把临时变量语句写进
// 调用方传下来的 `pre` 缓冲（而不是全局缓冲），保证它与本句在同一位置、顺序正确。
package convert

import (
	"fmt"
	"strings"
)

const r占位名 = "占位"
const r输出变量 = "输出值"
const r换行名 = "换行符"

type r变量 struct {
	Rust名   string
	Serica名 string
	型       string // 整数 / 小数 / 文本 / 真假
}

type r函数项 struct {
	Rust名   string
	Serica名 string
	参       []r参
	参名      []string // Serica 名，与 参 对齐
	果       string   // 整数 / 小数 / 文本 / 真假 / 空
	体       []*r句
	是主      bool
	空占位     string // 函数内单边 if 补「否则」时用的局部布尔（首次记为假）
}

type r转换 struct {
	程序   *r程序
	已用名  map[string]bool
	变量   map[string]*r变量
	变量序  []*r变量
	函数   map[string]*r函数项
	结构名  map[string]bool // Rust struct/enum 名 → 有对应 Serica 记录/联合声明
	临时序  int
	名缓存  map[string]string
	文件名  string
	当前   *r函数项
	循环深  int
	在函数内 bool
}

// 名字 把 Rust 标识符转成不含词表词的汉字名（§8.5 策略 2：音译）。
func (t *r转换) 名字(原名 string) string {
	if v, ok := t.变量[原名]; ok {
		return v.Serica名
	}
	if 出, ok := t.名缓存[原名]; ok {
		return 出
	}
	var sb strings.Builder
	for _, 符 := range 原名 {
		if 符 == '_' {
			continue
		}
		if 符 > 127 {
			// 已经是汉字名（Rust 允许 Unicode 标识符）：原样保留，只做词表词防御
			sb.WriteRune(符)
			continue
		}
		if 汉, ok := 字母表[byte(符)]; ok {
			sb.WriteString(汉)
			continue
		}
		if 符 >= '0' && 符 <= '9' {
			// Serica 标识符不能含阿拉伯数字（词法 E1009/词表外），数字改汉字
			sb.WriteRune(数字汉字[符-'0'])
		}
	}
	基 := sb.String()
	if 基 == "" {
		基 = "名"
	}
	出 := 安全名(基, t.已用名)
	t.已用名[出] = true
	t.名缓存[原名] = 出
	return 出
}

// r类型 把 Rust 类型名映射成 Serica 类型词。
func r类型(型 string) string {
	// 泛型形态先拆：Option<T> → 可选〈T〉，Vec<T> → 列表
	if i := strings.Index(型, "<"); i > 0 && strings.HasSuffix(型, ">") {
		主 := 型[:i]
		内 := 型[i+1 : len(型)-1]
		switch 主 {
		case "Option":
			return "可选〈" + r类型(内) + "〉"
		case "Result":
			// 成败〈T、E〉：成功载荷是第一个类型参数，失败是第二个（§1.8.2.2）
			参 := strings.Split(内, ",")
			if len(参) == 2 {
				return "成败〈" + r类型(strings.TrimSpace(参[0])) + "、" + r类型(strings.TrimSpace(参[1])) + "〉"
			}
			return "成败〈整数、整数〉"
		case "Vec":
			// 参数化：Serica 的列表类型必须带元素类型，裸「列表」会生成
			// 未定义的类型引用（R-SER-213）
			return "列表〈" + r类型(内) + "〉"
		}
		return "整数"
	}
	switch 型 {
	case "i8", "i16", "i32", "i64", "i128", "u8", "u16", "u32", "u64", "u128", "usize", "isize":
		return "整数"
	case "f32", "f64":
		return "小数"
	case "bool":
		return "真假"
	case "String", "str":
		return "文本"
	}
	return "整数"
}

// 数字汉字 把阿拉伯数字换成汉字（Serica 标识符只允许汉字与下划线）。
var 数字汉字 = [10]rune{'零', '一', '二', '三', '四', '五', '六', '七', '八', '九'}

// 序号汉字 把 1.. 的序号编码成纯汉字，如 12 → 一二。
func 序号汉字(n int) string {
	if n <= 0 {
		return "零"
	}
	var 位 []rune
	for n > 0 {
		位 = append([]rune{数字汉字[n%10]}, 位...)
		n /= 10
	}
	return string(位)
}

// 临时 生成一个临时变量并返回其 Serica 名。
func (t *r转换) 临时(型 string) string {
	t.临时序++
	名 := "临" + 序号汉字(t.临时序)
	出 := 安全名(名, t.已用名)
	for t.已用名[出] {
		t.临时序++
		名 = "临" + 序号汉字(t.临时序)
		出 = 安全名(名, t.已用名)
	}
	t.已用名[出] = true
	t.变量[出] = &r变量{Serica名: 出, 型: 型}
	if !t.在函数内 {
		t.变量序 = append(t.变量序, t.变量[出])
	}
	return 出
}

// 登记变量 为 Rust 局部变量分配 Serica 名与类型。
func (t *r转换) 转类型(型 string) string {
	if t.结构名[型] {
		return t.名字(型)
	}
	return r类型(型)
}

func (t *r转换) 登记变量(原名, 型 string) string {
	if v, ok := t.变量[原名]; ok {
		if v.型 == "" && 型 != "" {
			v.型 = t.转类型(型)
		}
		return v.Serica名
	}
	名 := t.名字(原名)
	t.变量[原名] = &r变量{Rust名: 原名, Serica名: 名, 型: t.转类型(型)}
	// 函数内的名字是函数局部：写进「设定：」会变成篇级名，
	// 而 §1.20 反例 19 禁止函数体写篇级名（E5005）。
	if !t.在函数内 {
		t.变量序 = append(t.变量序, t.变量[原名])
	}
	return 名
}

// 登记参数 登记函数参数：只进名字表，不进「设定：」段。
// 参数若同时写进篇级设定段，会与函数参数同名 → 触发 §1.9.2 禁止遮蔽（E3003）。
func (t *r转换) 登记参数(原名, 型 string) string {
	if v, ok := t.变量[原名]; ok {
		return v.Serica名
	}
	名 := t.名字(原名)
	t.变量[原名] = &r变量{Rust名: 原名, Serica名: 名, 型: t.转类型(型)}
	return 名
}

// 变量类型 查一个 Rust 变量的 Serica 类型（未知按整数）。
func (t *r转换) 变量类型(原名 string) string {
	if v, ok := t.变量[原名]; ok && v.型 != "" {
		return v.型
	}
	return "整数"
}

// 转换 生成完整 Serica 源码。
func (t *r转换) 转换() (string, error) {
	// 先登记 Rust 的 struct/enum 名，让 `let p = Point {...}` 能推出记录类型
	for _, 项 := range t.程序.项 {
		if 项.类 == "struct" || 项.类 == "enum" {
			t.结构名[项.名] = true
		}
	}
	for i := range t.程序.项 {
		项 := &t.程序.项[i]
		switch 项.类 {
		case "fn":
			f := &r函数项{Rust名: 项.名, 果: t.转类型(项.果), 体: 项.体}
			if 项.果 == "" {
				f.果 = "空"
			}
			f.是主 = 项.名 == "main"
			if f.是主 {
				f.果 = "空"
				if len(项.参) > 0 {
					return "", fmt.Errorf("第 %d 行：不支持带参数的 main（args 未覆盖）", 项.行)
				}
			}
			f.Serica名 = t.名字(项.名)
			f.参 = 项.参
			t.函数[项.名] = f
		}
	}

	主 := t.函数["main"]
	if 主 == nil {
		return "", fmt.Errorf("Rust 程序里没有 main 函数（转换结果的「规则」段由 main 充任）")
	}

	// 先登记所有函数参数，保证参数名稳定（不随发射顺序变化）
	for _, 项 := range t.程序.项 {
		if 项.类 != "fn" {
			continue
		}
		for _, a := range 项.参 {
			t.登记参数(a.名, a.型)
		}
	}

	// 发射非主函数
	var 函数文 []string
	for _, 项 := range t.程序.项 {
		if 项.类 != "fn" || 项.名 == "main" {
			continue
		}
		f := t.函数[项.名]
		f.参名 = nil
		for _, a := range 项.参 {
			f.参名 = append(f.参名, t.变量[a.名].Serica名)
		}
		文, err := t.发射函数(f)
		if err != nil {
			return "", err
		}
		函数文 = append(函数文, 文)
	}

	// 主函数体 → 规则段
	t.当前 = 主
	t.循环深 = 1
	var 主体 strings.Builder

	// 常数落成设定量 + 规则段首句赋值
	for _, 项 := range t.程序.项 {
		if 项.类 != "const" {
			continue
		}
		名 := t.登记变量(项.名, 项.果)
		if 项.值 != nil {
			var pre strings.Builder
			值, _, err := t.式(项.值, &pre)
			if err != nil {
				return "", err
			}
			主体.WriteString(pre.String())
			主体.WriteString(名 + "记为" + 值 + "。\n")
		}
	}

	for _, s := range 主.体 {
		文, err := t.句(s)
		if err != nil {
			return "", err
		}
		主体.WriteString(文)
	}
	t.当前 = nil

	// 组装：篇名 → 设定 → 函数 → 规则 → 输出
	t.内部变量(r输出变量, "文本")
	t.内部变量(r换行名, "文本")
	t.内部变量("收尾长", "整数")
	t.内部变量("收尾末", "文本")
	t.内部变量(r占位名, "真假")

	var 段 []string
	for _, v := range t.变量序 {
		型 := v.型
		if 型 == "" {
			型 = "整数"
		}
		段 = append(段, v.Serica名+"〈"+型+"〉")
	}

	var b strings.Builder
	b.WriteString("《转换结果》\n\n")
	// 记录/联合段必须在设定之前（§1.5.3 段序）；Rust struct→记录、enum→联合（§1.21 映射表）
	for _, 项 := range t.程序.项 {
		if 项.类 != "struct" && 项.类 != "enum" {
			continue
		}
		段名 := "记录"
		if 项.类 == "enum" {
			段名 = "联合"
		}
		b.WriteString(段名 + "：" + t.名字(项.名) + "。\n")
		for _, f := range 项.段 {
			型 := t.转类型(f.型)
			if 型 == "" {
				型 = "整数" // enum 无载荷变体尿素占位；实际不读载荷
			}
			b.WriteString(t.名字(f.名) + "〈" + 型 + "〉。\n")
		}
		b.WriteString("\n")
	}
	if len(段) > 0 {
		b.WriteString("设定：" + strings.Join(段, "、") + "。\n\n")
	}
	for _, 文 := range 函数文 {
		b.WriteString(文)
		b.WriteString("\n")
	}
	b.WriteString("规则：\n")
	b.WriteString(r换行名 + "记为字符【10】。\n")
	b.WriteString(r输出变量 + "记为「」。\n")
	b.WriteString(主体.String())
	// 收尾：Serica 的「输出：」会自动补一个换行，缓冲末尾若已是换行要去掉一个
	b.WriteString("收尾长记为输出值的字数。\n")
	b.WriteString("如果收尾长大于0，收尾末记为截取【输出值、收尾长、收尾长加上1】；否则，收尾末记为「」。\n")
	b.WriteString("如果收尾末等于" + r换行名 + "，输出值记为截取【输出值、1、收尾长】；否则，" + r占位名 + "记为" + r占位名 + "。\n")
	b.WriteString("段结束。\n\n")
	b.WriteString("输出：" + r输出变量 + "。\n")
	return b.String(), nil
}

// 内部变量 登记转换器自己用的变量（输出缓冲、换行符、收尾辅助）。
func (t *r转换) 内部变量(名, 型 string) {
	if _, ok := t.变量[名]; ok {
		return
	}
	t.已用名[名] = true
	t.变量[名] = &r变量{Serica名: 名, 型: 型}
	t.变量序 = append(t.变量序, t.变量[名])
}

// 发射函数 生成一个 `函数：` 段。
func (t *r转换) 发射函数(f *r函数项) (string, error) {
	t.当前 = f
	t.在函数内 = true
	t.循环深 = 1
	var b strings.Builder
	b.WriteString("函数：" + f.Serica名)
	if len(f.参) > 0 {
		项 := make([]string, len(f.参))
		for i, a := range f.参 {
			项[i] = f.参名[i] + "〈" + t.转类型(a.型) + "〉"
		}
		b.WriteString("，参数为" + strings.Join(项, "、"))
	}
	b.WriteString("，结果为" + f.果 + "。\n")
	if 含如果(f.体) {
		// 单边 if 要补「否则」分支，而 Serica 不允许函数体写篇级名，
		// 也不能「自己赋自己」（E3007 未定义），所以先声明一个局部布尔。
		f.空占位 = t.临时("真假")
		b.WriteString(f.空占位 + "记为假。\n")
	}
	for i, s := range f.体 {
		// Rust 的尾表达式就是返回值；Serica 没有隐式返回，必须写成 `返回<项>。`（句式 6）
		if i == len(f.体)-1 && s.类 == "如果" {
			var pre strings.Builder
			文, err := t.发射如果尾(s, &pre, true)
			if err != nil {
				return "", err
			}
			b.WriteString(pre.String())
			b.WriteString(文)
			continue
		}
		if i == len(f.体)-1 && s.类 == "式" && s.式 != nil && s.式.类 != "宏" {
			var pre strings.Builder
			值, _, err := t.式(s.式, &pre)
			if err != nil {
				return "", err
			}
			b.WriteString(pre.String())
			b.WriteString("返回" + 值 + "。\n")
			continue
		}
		文, err := t.句(s)
		if err != nil {
			return "", err
		}
		b.WriteString(文)
	}
	b.WriteString("段结束。\n")
	t.当前 = nil
	t.在函数内 = false
	return b.String(), nil
}

// 句 发射一条语句。前置的临时变量语句由内部 pre 缓冲拼在本句之前。
func (t *r转换) 句(s *r句) (string, error) {
	var pre strings.Builder
	文, err := t.句入(s, &pre)
	if err != nil {
		return "", err
	}
	return pre.String() + 文, nil
}

// 句入 发射一条语句，临时变量语句写进 pre。
func (t *r转换) 句入(s *r句, pre *strings.Builder) (string, error) {
	switch s.类 {
	case "let":
		型 := s.型
		if 型 == "" && s.式 != nil && (s.式.类 == "结构" || s.式.类 == "变体") {
			型 = s.式.文 // `let p = Point {...}` / `let c = Color::Red` → 类型来自名
		}
		if 型 == "" && s.式 != nil && s.式.类 == "宏" && s.式.文 == "vec" {
			型 = "Vec<i64>" // vec![…] 无标注时按整数元素推断（与 r类型 的 Vec→列表 对应）
		}
		名 := t.登记变量(s.名, 型)
		if s.式 == nil {
			return "", nil
		}
		值, _, err := t.式(s.式, pre)
		if err != nil {
			return "", err
		}
		return 名 + "记为" + 值 + "。\n", nil
	case "赋值":
		名 := t.名字(s.名)
		值, _, err := t.式(s.式, pre)
		if err != nil {
			return "", err
		}
		return 名 + "记为" + 值 + "。\n", nil
	case "如果":
		return t.发射如果(s, pre)
	case "匹配赋值":
		return t.发射匹配赋值(s, pre)
	case "匹配可选":
		// `if let` 的落点：Serica 的可选只能靠匹配判别（§1.8.2.2）
		var b strings.Builder
		b.WriteString("匹配：" + t.名字(s.名) + "。\n")
		b.WriteString("情形有值：\n")
		for _, 内 := range s.体 {
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
		b.WriteString("情形无值：\n")
		for _, 内 := range s.否则 {
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
		b.WriteString("段结束。\n")
		return b.String(), nil
	case "只要":
		条, _, err := t.式(s.式, pre)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		b.WriteString("循环：只要" + 条 + "。\n")
		t.循环深++
		for _, 内 := range s.体 {
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
		t.循环深--
		b.WriteString("段结束。\n")
		return b.String(), nil
	case "无限":
		var b strings.Builder
		b.WriteString("循环：只要1大于0。\n")
		t.循环深++
		for _, 内 := range s.体 {
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
		t.循环深--
		b.WriteString("段结束。\n")
		return b.String(), nil
	case "遍历":
		// for i in 起..止 → i记为起。只要i小于止：… i记为i加上1。
		名 := t.登记变量(s.名, "i64")
		起, _, err := t.式(s.式, pre)
		if err != nil {
			return "", err
		}
		止, _, err := t.式(s.否则[0].式, pre)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		b.WriteString(名 + "记为" + 起 + "。\n")
		b.WriteString("循环：只要" + 名 + "小于" + 止 + "。\n")
		t.循环深++
		for _, 内 := range s.体 {
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
		t.循环深--
		b.WriteString(名 + "记为" + 名 + "加上1。\n")
		b.WriteString("段结束。\n")
		return b.String(), nil
	case "返回":
		if s.式 == nil {
			return "返回。\n", nil
		}
		值, _, err := t.式(s.式, pre)
		if err != nil {
			return "", err
		}
		return "返回" + 值 + "。\n", nil
	case "停止":
		return "停止循环。\n", nil
	case "跳过":
		return "跳过本次。\n", nil
	case "式":
		return t.发射式句(s.式, s.行, pre)
	}
	return "", fmt.Errorf("第 %d 行：UNSUPPORTED：语句 %s", s.行, s.类)
}

// 发射匹配赋值 把 `let/赋值/返回 x = match e { … }` 展开成 Serica 的匹配段。
//
// 每个分支体里的表达式都改成「x 记为 <表达式>」——Serica 的匹配是容器段，
// 分支只能写语句，不能有值。
func (t *r转换) 发射匹配赋值(s *r句, pre *strings.Builder) (string, error) {
	目 := t.名字(s.名)
	if s.名 != "" {
		目 = t.登记变量(s.名, s.型)
	}
	var b strings.Builder
	b.WriteString("匹配：" + t.名字(s.式.文) + "。\n")
	有其他 := false
	for _, 臂 := range s.臂 {
		标签 := 臂.模式
		switch 臂.模式 {
		case "Some", "some":
			标签 = "有值"
		case "None", "none":
			标签 = "无值"
		case "_":
			标签 = "其他"
		case "Ok":
			标签 = "成功"
		case "Err":
			标签 = "失败"
		}
		// `其他：` 是独立的分支头，不能写成 `情形其他：`（§1.6 句式 12）
		if 标签 == "其他" {
			有其他 = true
			b.WriteString("其他：\n")
		} else {
			b.WriteString("情形" + 标签 + "：\n")
		}
		// 绑定名换成载荷访问：可选是 `e的值`，成败是 `e的成功` / `e的失败`（§1.8.2.2）
		载荷 := "值"
		if 臂.模式 == "Ok" {
			载荷 = "成功"
		}
		if 臂.模式 == "Err" {
			载荷 = "失败"
		}
		体 := 臂.体
		if 臂.绑定 != "" {
			体 = 追加克隆(体)
			替换标识符语句组(体, 臂.绑定, &r式{类: "字段", 左: s.式, 文: 载荷, 行: 臂.行})
		}
		for _, 内 := range 体 {
			if 内.类 == "式" && 内.式 != nil {
				var 局 strings.Builder
				值, _, err := t.式(内.式, &局)
				if err != nil {
					return "", err
				}
				b.WriteString(局.String())
				b.WriteString(目 + "记为" + 值 + "。\n")
				continue
			}
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
	}
	// Serica 的匹配除「联合/可选/成败且列全成员」外都必须有 `其他：`（§1.9）
	if !有其他 {
		列全 := true
		for _, 臂 := range s.臂 {
			if 臂.模式 != "Some" && 臂.模式 != "None" && 臂.模式 != "Ok" && 臂.模式 != "Err" {
				列全 = false
			}
		}
		if !列全 {
			b.WriteString("其他：\n" + 目 + "记为" + 目 + "。\n")
		}
	}
	b.WriteString("段结束。\n")
	return b.String(), nil
}

// 追加克隆 复制一份语句组，避免绑定替换改到别处的同一个节点。
func 追加克隆(组 []*r句) []*r句 {
	出 := make([]*r句, 0, len(组))
	for _, 句 := range 组 {
		副本 := *句
		副本.体 = 追加克隆(句.体)
		副本.否则 = 追加克隆(句.否则)
		出 = append(出, &副本)
	}
	return 出
}

// 发射如果 生成条件句（分支内多句用「；」分隔，§1.6 句式 3）。
func (t *r转换) 发射如果(s *r句, pre *strings.Builder) (string, error) {
	return t.发射如果尾(s, pre, false)
}

// 发射如果尾 关掉「尾表达式即返回值」的处理时用 false（默认）；
// 函数体的最后一句是 if、且分支尾是表达式时传 true，把 `{ Some(x) }`
// 这种块尾表达式落成 `返回<项>。`（Serica 没有隐式返回，§1.6 句式 6）。
func (t *r转换) 发射如果尾(s *r句, pre *strings.Builder, 尾 bool) (string, error) {
	条, _, err := t.式(s.式, pre)
	if err != nil {
		return "", err
	}
	var 正 []string
	for i, 内 := range s.体 {
		if 尾 && i == len(s.体)-1 && 内.类 == "式" && 内.式 != nil && 内.式.类 != "宏" {
			var 局 strings.Builder
			值, _, err := t.式(内.式, &局)
			if err != nil {
				return "", err
			}
			pre.WriteString(局.String())
			正 = append(正, "返回"+值)
			continue
		}
		if 内.类 == "如果" {
			return "", fmt.Errorf("第 %d 行：UNSUPPORTED：条件句分支内又嵌条件句（Serica 分支只允许简单句，§1.6）；把内层条件合并进外层（用 && / ||）或提前 return", 内.行)
		}
		文, err := t.句(内)
		if err != nil {
			return "", err
		}
		for _, 行 := range strings.Split(strings.TrimSpace(文), "\n") {
			行 = strings.TrimSpace(行)
			if 行 == "" {
				continue
			}
			if strings.HasSuffix(行, "：") {
				return "", fmt.Errorf("第 %d 行：条件句分支内不允许循环（Serica 分支只允许简单句）", 内.行)
			}
			正 = append(正, strings.TrimSuffix(行, "。"))
		}
	}
	出 := "如果" + 条 + "，" + strings.Join(正, "；")
	if len(s.否则) > 0 {
		if len(s.否则) == 1 && s.否则[0].类 == "如果" {
			内文, err := t.发射如果(s.否则[0], pre)
			if err != nil {
				return "", err
			}
			出 += "；" + strings.TrimSuffix(strings.TrimSpace(内文), "。")
			return 出 + "。\n", nil
		}
		var 否 []string
		for i, 内 := range s.否则 {
			if 尾 && i == len(s.否则)-1 && 内.类 == "式" && 内.式 != nil && 内.式.类 != "宏" {
				var 局 strings.Builder
				值, _, err := t.式(内.式, &局)
				if err != nil {
					return "", err
				}
				pre.WriteString(局.String())
				否 = append(否, "返回"+值)
				continue
			}
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			for _, 行 := range strings.Split(strings.TrimSpace(文), "\n") {
				行 = strings.TrimSpace(行)
				if 行 == "" {
					continue
				}
				if strings.HasSuffix(行, "：") {
					return "", fmt.Errorf("第 %d 行：条件句分支内不允许循环（Serica 分支只允许简单句）", 内.行)
				}
				否 = append(否, strings.TrimSuffix(行, "。"))
			}
		}
		出 += "；否则，" + strings.Join(否, "；")
	} else {
		// §1.6 句式 3：条件句必须带「否则」分支，单边 if 补一个空分支
		名 := r占位名
		if t.在函数内 && t.当前 != nil && t.当前.空占位 != "" {
			// 函数体不得写篇级名（§1.20 反例 19 / E5005）：用函数开头的局部布尔
			名 = t.当前.空占位
		}
		出 += "；否则，" + 名 + "记为" + 名
	}
	return 出 + "。\n", nil
}

// 发射式句 处理宏调用与普通表达式语句。
func (t *r转换) 发射式句(e *r式, 行 int, pre *strings.Builder) (string, error) {
	if e == nil {
		return "", nil
	}
	if e.类 == "宏" {
		switch e.文 {
		case "println", "print":
			return t.发射打印(e, e.文 == "println")
		case "assert":
			return "", nil
		}
		return "", fmt.Errorf("第 %d 行：UNSUPPORTED：宏 %s! 不在 Rust 子集内", 行, e.文)
	}
	// 普通表达式语句：丢弃结果
	_, _, err := t.式(e, pre)
	return "", err
}

// 发射打印 把 println!(...) 翻成「输出值记为输出值连接…」。
func (t *r转换) 发射打印(e *r式, 换行 bool) (string, error) {
	if t.在函数内 {
		return "", fmt.Errorf("第 %d 行：UNSUPPORTED：函数体内的 println! 不在 Rust 子集内（Serica 函数体不得写篇级输出缓冲，§1.20 反例 19）；把打印移到 main", e.行)
	}
	if len(e.参) == 0 {
		if 换行 {
			return r输出变量 + "记为" + r输出变量 + "连接" + r换行名 + "。\n", nil
		}
		return "", nil
	}
	var pre strings.Builder
	var 片段 []string
	首 := e.参[0]
	余 := 1
	if 首.类 == "文" {
		段 := strings.Split(首.文, "{}")
		for i, s := range 段 {
			if s != "" {
				片段 = append(片段, t.文本式(s))
			}
			if i < len(段)-1 && 余 < len(e.参) {
				文, err := t.打印值(e.参[余], &pre)
				if err != nil {
					return "", err
				}
				片段 = append(片段, 文)
				余++
			}
		}
	} else {
		文, err := t.打印值(首, &pre)
		if err != nil {
			return "", err
		}
		片段 = append(片段, 文)
	}
	var b strings.Builder
	b.WriteString(pre.String())
	for _, f := range 片段 {
		b.WriteString(r输出变量 + "记为" + r输出变量 + "连接" + f + "。\n")
	}
	if 换行 {
		b.WriteString(r输出变量 + "记为" + r输出变量 + "连接" + r换行名 + "。\n")
	}
	return b.String(), nil
}

// 打印值 把一个参数渲染成「连接」的操作数。
// 真假要打成 Rust 的 true/false：Serica 的「文本化」给的是 True/False，必须显式映射。
func (t *r转换) 打印值(e *r式, pre *strings.Builder) (string, error) {
	值, _, err := t.式(e, pre)
	if err != nil {
		return "", err
	}
	if t.式类型(e) != "真假" {
		return "文本化【" + 值 + "】", nil
	}
	// 真假：用一个临时文本变量承载 true/false
	临 := t.临时("文本")
	真名 := t.临时("真假")
	pre.WriteString(临 + "记为「false」。\n")
	pre.WriteString("如果" + 值 + "，" + 临 + "记为「true」；否则，" + 真名 + "记为假。\n")
	return 临, nil
}

// 式类型 粗略推断表达式的 Serica 类型（只用于决定打印时要不要映射真假）。
func (t *r转换) 式类型(e *r式) string {
	if e == nil {
		return "整数"
	}
	switch e.类 {
	case "真假":
		return "真假"
	case "文":
		return "文本"
	case "字符":
		return "字符"
	case "字":
		return "小数"
	case "数":
		return "整数"
	case "名":
		if e.文 == "None" {
			return "可选〈整数〉"
		}
		return t.变量类型(e.文)
	case "括号":
		return t.式类型(e.左)
	case "调用":
		if e.左 != nil && e.左.类 == "名" {
			if f, ok := t.函数[e.左.文]; ok {
				return f.果
			}
		}
		return "整数"
	case "一元":
		if e.运 == "!" {
			return "真假"
		}
		return t.式类型(e.左)
	case "二元":
		switch e.运 {
		case "==", "!=", "<", ">", "<=", ">=", "&&", "||":
			return "真假"
		case "/":
			if t.式类型(e.左) == "小数" || t.式类型(e.右) == "小数" {
				return "小数"
			}
			return "整数"
		}
		return t.式类型(e.左)
	case "as":
		return r类型(e.文)
	case "方法":
		if e.文 == "len" {
			return "整数"
		}
		return "文本"
	}
	return "整数"
}

// 文本式 把一个字符串字面量渲染成 Serica 文本表达式（含换行时拆成连接）。
func (t *r转换) 文本式(s string) string {
	if !strings.Contains(s, "\n") {
		return "「" + s + "」"
	}
	段 := strings.Split(s, "\n")
	var 项 []string
	for i, x := range 段 {
		if x != "" {
			项 = append(项, "「"+x+"」")
		}
		if i < len(段)-1 {
			项 = append(项, r换行名)
		}
	}
	if len(项) == 1 {
		return 项[0]
	}
	return "连接【" + strings.Join(项, "、") + "】"
}

// r到Serica 把 Rust 运算符映射成 Serica 词与优先级（1 最紧，5 最松）。
func r到Serica(op string) (string, int, bool) {
	switch op {
	case "+":
		return "加上", 2, true
	case "-":
		return "减去", 2, true
	case "*":
		return "乘以", 1, true
	case "/":
		return "除以", 1, true
	case "%":
		return "取余", 1, true
	case "==":
		return "等于", 4, true
	case "!=":
		return "不等于", 4, true
	case "<":
		return "小于", 4, true
	case ">":
		return "大于", 4, true
	case "<=":
		return "不大于", 4, true
	case ">=":
		return "不小于", 4, true
	case "&&":
		return "并且", 5, true
	case "||":
		return "或者", 5, true
	case "&":
		return "按位与", 1, true
	case "|":
		return "按位或", 2, true
	case "^":
		return "按位异或", 2, true
	case "<<":
		return "左移", 3, true
	case ">>":
		return "右移", 3, true
	}
	return "", 0, false
}

// 式 发射一个表达式，返回 (Serica 文本, Serica 优先级)。
func (t *r转换) 式(e *r式, pre *strings.Builder) (string, int, error) {
	if e == nil {
		return "0", 9, nil
	}
	switch e.类 {
	case "数", "字", "真假":
		return e.文, 9, nil
	case "文":
		return t.文本式(e.文), 9, nil
	case "字符":
		return "字符【" + fmt.Sprintf("%d", 首字节(e.文)) + "】", 9, nil
	case "名":
		if e.文 == "true" {
			return "1", 9, nil
		}
		if e.文 == "false" {
			return "0", 9, nil
		}
		// 无载荷的可选成员在 Rust 里是不带括号的 `None`，不是函数调用（§1.8.2.2）
		if e.文 == "None" && t.变量类型("None") == "整数" {
			return "可选【无值】", 9, nil
		}
		return t.名字(e.文), 9, nil
	case "括号":
		return t.式(e.左, pre)
	case "一元":
		if e.运 == "-" {
			子, _, err := t.式(e.左, pre)
			if err != nil {
				return "", 0, err
			}
			if strings.HasPrefix(子, "-") {
				return 子[1:], 9, nil
			}
			return "负" + 子, 1, nil
		}
		子, _, err := t.式(e.左, pre)
		if err != nil {
			return "", 0, err
		}
		return "不是" + 子, 5, nil
	case "二元":
		词, 本级, ok := r到Serica(e.运)
		if !ok {
			return "", 0, fmt.Errorf("第 %d 行：UNSUPPORTED：运算符 %s", e.行, e.运)
		}
		左, _, err := t.式子(e.左, 本级, false, pre)
		if err != nil {
			return "", 0, err
		}
		右, _, err := t.式子(e.右, 本级, true, pre)
		if err != nil {
			return "", 0, err
		}
		return 左 + 词 + 右, 本级, nil
	case "as":
		子, _, err := t.式(e.左, pre)
		if err != nil {
			return "", 0, err
		}
		return "转换〈" + r类型(e.文) + "〉【" + 子 + "】", 9, nil
	case "调用":
		// Rust 的 Option 构造 → Serica 可选（§1.8.2.2）：Some(x) 有值、None 无值
		if e.左.文 == "Some" && len(e.参) == 1 {
			文, _, err := t.式(e.参[0], pre)
			if err != nil {
				return "", 0, err
			}
			return "可选【有值：" + 文 + "】", 9, nil
		}
		if e.左.文 == "None" && len(e.参) == 0 {
			return "可选【无值】", 9, nil
		}
		// Result 的构造：Ok(x) → 成败【成功：x】、Err(e) → 成败【失败：e】
		if e.左.文 == "Ok" && len(e.参) == 1 {
			文, _, err := t.式(e.参[0], pre)
			if err != nil {
				return "", 0, err
			}
			return "成败【成功：" + 文 + "】", 9, nil
		}
		if e.左.文 == "Err" && len(e.参) == 1 {
			文, _, err := t.式(e.参[0], pre)
			if err != nil {
				return "", 0, err
			}
			return "成败【失败：" + 文 + "】", 9, nil
		}
		名 := t.名字(e.左.文)
		var 参 []string
		for _, a := range e.参 {
			文, _, err := t.式(a, pre)
			if err != nil {
				return "", 0, err
			}
			参 = append(参, 文)
		}
		if len(参) == 0 {
			return 名 + "【】", 9, nil
		}
		return 名 + "【" + strings.Join(参, "、") + "】", 9, nil
	case "变体":
		// enum 变体路径 Color::Red → 联合构造 `颜色【红：0】`（§1.8.2.2）
		return t.名字(e.文) + "【" + t.名字(e.运) + "：0】", 9, nil
	case "结构":
		// struct 字面量 → Serica 记录构造 `点【横：3、纵：4】`（§1.7.3）
		名 := t.名字(e.文)
		var 段 []string
		for _, f := range e.段 {
			文, _, err := t.式(f.值, pre)
			if err != nil {
				return "", 0, err
			}
			段 = append(段, t.名字(f.名)+"："+文)
		}
		return 名 + "【" + strings.Join(段, "、") + "】", 9, nil
	case "索引":
		基, _, err := t.式(e.左, pre)
		if err != nil {
			return "", 0, err
		}
		下, _, err := t.式子(e.右, 9, true, pre)
		if err != nil {
			return "", 0, err
		}
		// Rust 0 基 → Serica 1 基（§8.4）：下标先落临时变量，保证「第N项」里是简单名
		临 := t.临时("整数")
		pre.WriteString(临 + "记为" + 下 + "加上1。\n")
		return 基 + "的第" + 临 + "项", 9, nil
	case "字段":
		基, _, err := t.式(e.左, pre)
		if err != nil {
			return "", 0, err
		}
		return 基 + "的" + t.名字(e.文), 9, nil
	case "方法":
		基, _, err := t.式(e.左, pre)
		if err != nil {
			return "", 0, err
		}
		switch e.文 {
		case "len":
			if t.变量类型(e.左.文) == "文本" {
				return 基 + "的字数", 9, nil
			}
			return 基 + "的项数", 9, nil
		case "as_str", "to_string", "to_owned", "clone":
			return 基, 9, nil
		}
		return "", 0, fmt.Errorf("第 %d 行：UNSUPPORTED：方法 .%s() 不在 Rust 子集内", e.行, e.文)
	case "宏":
		// vec![a, b, c] 是有序字面量，Serica 的列表字面量语义等价（§1.10）
		if e.文 == "vec" {
			段 := make([]string, 0, len(e.参))
			for _, 参 := range e.参 {
				文, _, err := t.式(参, pre)
				if err != nil {
					return "", 0, err
				}
				段 = append(段, 文)
			}
			return "列表【" + strings.Join(段, "、") + "】", 9, nil
		}
		return "", 0, fmt.Errorf("第 %d 行：UNSUPPORTED：宏 %s! 不能出现在表达式位置", e.行, e.文)
	}
	return "", 0, fmt.Errorf("第 %d 行：UNSUPPORTED：表达式 %s", e.行, e.类)
}

// 式子 发射子表达式；优先级冲突时先落临时变量，保证无括号也等价（§1.7.3）。
func (t *r转换) 式子(e *r式, 父级 int, 右 bool, pre *strings.Builder) (string, int, error) {
	文, 级, err := t.式(e, pre)
	if err != nil {
		return "", 0, err
	}
	// 级 9 = 叶子（名/字面量/调用），永远比任何运算符紧，不落临时。
	// 级 1..5 = 运算符表达式，数字越大越松；比父松（或右侧同级）时才落临时。
	是算式 := 级 >= 1 && 级 <= 5
	if 是算式 && (级 > 父级 || (右 && 级 == 父级)) {
		型 := "整数"
		if t.式类型(e) == "小数" {
			型 = "小数"
			if t.在函数内 {
				// 函数内变量不进「设定：」段（§1.20 反例 19），而 Serica 没有
				// 局部类型标注语法，于是小数临时值拿不到类型槽，LLVM 后端会把它
				// 存进 i64 槽（R-SER-161）。这里明确划界，不生成坏代码。
				return "", 0, fmt.Errorf("第 %d 行：UNSUPPORTED：函数内的小数中间值需要局部类型声明，Serica 目前只有篇级「设定：」段（R-SER-161）；把式子重排成不需要括号的顺序（如 a * 1000.0 / b 而不是 a / b * 1000.0）", e.行)
			}
		}
		临 := t.临时(型)
		pre.WriteString(临 + "记为" + 文 + "。\n")
		return 临, 9, nil
	}
	return 文, 级, nil
}

// 含如果 判断句组里是否出现条件句（用于决定是否需要局部空分支占位）。
func 含如果(体 []*r句) bool {
	for _, s := range 体 {
		if s == nil {
			continue
		}
		if s.类 == "如果" {
			return true
		}
		if 含如果(s.体) || 含如果(s.否则) {
			return true
		}
	}
	return false
}

// 首字节 取字符串首字节（字符字面量用）。
func 首字节(s string) byte {
	if s == "" {
		return 0
	}
	return s[0]
}
