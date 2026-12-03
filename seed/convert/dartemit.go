// Dart 前端的发射器：把 Dart 语法树翻成 Serica 源码（手册 §8.2 的 P3）。
//
// 与 Rust 前端同一套约束：
//   - Serica 没有括号（§1.7.3），Rust/Dart 与 Serica 优先级顺序不同的子式先落临时变量
//   - Dart/Dart 的 0 基索引 → Serica 1 基（§8.4），下标先落临时再补 1
//   - §1.20 反例 19：函数体不得写篇级名，函数内变量不进「设定：」段
//   - §1.6 句式 3：条件句必须带「否则」分支，单边 if 补空分支
package convert

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const d占位名 = "占位"
const d输出变量 = "输出值"
const d换行名 = "换行符"

type d变量 struct {
	Dart名   string
	Serica名 string
	型       string // 整数 / 小数 / 文本 / 真假 / 列表〈整数〉
}

type d函数项 struct {
	Dart名   string
	Serica名 string
	参       []d参
	参名      []string
	果       string
	体       []*d句
	是主      bool
	空占位     string
}

type d转换 struct {
	程序   *d程序
	已用名  map[string]bool
	变量   map[string]*d变量
	变量序  []*d变量
	函数   map[string]*d函数项
	临时序  int
	名缓存  map[string]string
	文件名  string
	当前   *d函数项
	循环深  int
	在函数内 bool
}

// 名字 把 Dart 标识符转成不含词表词的汉字名（§8.5 策略 2：音译）。
func (t *d转换) 名字(原名 string) string {
	if v, ok := t.变量[原名]; ok {
		return v.Serica名
	}
	if 出, ok := t.名缓存[原名]; ok {
		return 出
	}
	var sb strings.Builder
	for _, 符 := range 原名 {
		if 符 == '_' || 符 == '$' {
			continue
		}
		if 符 > 127 {
			sb.WriteRune(符)
			continue
		}
		if 汉, ok := 字母表[byte(符)]; ok {
			sb.WriteString(汉)
			continue
		}
		if 符 >= '0' && 符 <= '9' {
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

// d类型 Dart 类型名 → Serica 类型词。
func d类型(型 string) string {
	基 := 型
	if i := strings.Index(基, "<"); i >= 0 {
		基 = 基[:i]
	}
	switch 基 {
	case "int":
		return "整数"
	case "double", "num":
		return "小数"
	case "bool":
		return "真假"
	case "String":
		return "文本"
	case "List", "Iterable":
		return "列表〈整数〉"
	case "":
		return ""
	}
	return "整数"
}

// 临时 生成一个临时变量。
func (t *d转换) 临时(型 string) string {
	t.临时序++
	名 := "临" + 序号汉字(t.临时序)
	出 := 安全名(名, t.已用名)
	for t.已用名[出] {
		t.临时序++
		名 = "临" + 序号汉字(t.临时序)
		出 = 安全名(名, t.已用名)
	}
	t.已用名[出] = true
	t.变量[出] = &d变量{Serica名: 出, 型: 型}
	if !t.在函数内 {
		t.变量序 = append(t.变量序, t.变量[出])
	}
	return 出
}

// 登记变量 分配 Serica 名与类型。
func (t *d转换) 登记变量(原名, 型 string) string {
	if v, ok := t.变量[原名]; ok {
		if v.型 == "" && 型 != "" {
			v.型 = d类型(型)
		}
		return v.Serica名
	}
	名 := t.名字(原名)
	t.变量[原名] = &d变量{Dart名: 原名, Serica名: 名, 型: d类型(型)}
	if !t.在函数内 {
		t.变量序 = append(t.变量序, t.变量[原名])
	}
	return 名
}

// 登记变量型 与 登记变量 相同，但类型已经是 Serica 类型词（不再过 d类型）。
func (t *d转换) 登记变量型(原名, 型 string) string {
	if v, ok := t.变量[原名]; ok {
		if v.型 == "" && 型 != "" {
			v.型 = 型
		}
		return v.Serica名
	}
	名 := t.名字(原名)
	t.变量[原名] = &d变量{Dart名: 原名, Serica名: 名, 型: 型}
	if !t.在函数内 {
		t.变量序 = append(t.变量序, t.变量[原名])
	}
	return 名
}

// 登记参数 参数只进名字表，不进「设定：」段（否则与函数参数同名 → E3003 禁止遮蔽）。
func (t *d转换) 登记参数(原名, 型 string) string {
	if v, ok := t.变量[原名]; ok {
		return v.Serica名
	}
	名 := t.名字(原名)
	t.变量[原名] = &d变量{Dart名: 原名, Serica名: 名, 型: d类型(型)}
	return 名
}

// 变量类型 查 Dart 变量的 Serica 类型。
func (t *d转换) 变量类型(原名 string) string {
	if v, ok := t.变量[原名]; ok && v.型 != "" {
		return v.型
	}
	return "整数"
}

// 内部变量 登记转换器自用的篇级变量。
func (t *d转换) 内部变量(名, 型 string) {
	if _, ok := t.变量[名]; ok {
		return
	}
	t.已用名[名] = true
	t.变量[名] = &d变量{Serica名: 名, 型: 型}
	t.变量序 = append(t.变量序, t.变量[名])
}

// 转换 生成完整 Serica 源码。
func (t *d转换) 转换() (string, error) {
	for i := range t.程序.项 {
		项 := &t.程序.项[i]
		if 项.类 != "fn" {
			continue
		}
		f := &d函数项{Dart名: 项.名, 果: d类型(项.果), 体: 项.体, 参: 项.参}
		f.是主 = 项.名 == "main"
		if f.是主 {
			f.果 = "空"
			if len(项.参) > 0 {
				return "", fmt.Errorf("第 %d 行：不支持带参数的 main（args 未覆盖）", 项.行)
			}
		}
		f.Serica名 = t.名字(项.名)
		t.函数[项.名] = f
	}
	主 := t.函数["main"]
	if 主 == nil {
		return "", fmt.Errorf("UNSUPPORTED：Dart 程序里没有 main 函数（转换结果的「规则」段由 main 充任）")
	}
	for _, 项 := range t.程序.项 {
		if 项.类 != "fn" {
			continue
		}
		for _, a := range 项.参 {
			t.登记参数(a.名, a.型)
		}
	}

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

	t.当前 = 主
	t.在函数内 = false
	t.循环深 = 1
	var 主体 strings.Builder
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

	t.内部变量(d输出变量, "文本")
	t.内部变量(d换行名, "文本")
	t.内部变量("收尾长", "整数")
	t.内部变量("收尾末", "文本")
	t.内部变量(d占位名, "真假")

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
	if len(段) > 0 {
		b.WriteString("设定：" + strings.Join(段, "、") + "。\n\n")
	}
	for _, 文 := range 函数文 {
		b.WriteString(文)
		b.WriteString("\n")
	}
	b.WriteString("规则：\n")
	b.WriteString(d换行名 + "记为字符【10】。\n")
	b.WriteString(d输出变量 + "记为「」。\n")
	b.WriteString(主体.String())
	b.WriteString("收尾长记为输出值的字数。\n")
	b.WriteString("如果收尾长大于0，收尾末记为截取【输出值、收尾长、收尾长加上1】；否则，收尾末记为「」。\n")
	b.WriteString("如果收尾末等于" + d换行名 + "，输出值记为截取【输出值、1、收尾长】；否则，" + d占位名 + "记为" + d占位名 + "。\n")
	b.WriteString("段结束。\n\n")
	b.WriteString("输出：" + d输出变量 + "。\n")
	return b.String(), nil
}

// 发射函数 生成一个 `函数：` 段。
func (t *d转换) 发射函数(f *d函数项) (string, error) {
	t.当前 = f
	t.在函数内 = true
	t.循环深 = 1
	var b strings.Builder
	b.WriteString("函数：" + f.Serica名)
	if len(f.参) > 0 {
		项 := make([]string, len(f.参))
		for i, a := range f.参 {
			项[i] = f.参名[i] + "〈" + d类型(a.型) + "〉"
		}
		b.WriteString("，参数为" + strings.Join(项, "、"))
	}
	b.WriteString("，结果为" + f.果 + "。\n")
	if d含如果(f.体) {
		f.空占位 = t.临时("真假")
		b.WriteString(f.空占位 + "记为假。\n")
	}
	for _, s := range f.体 {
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

// 句 发射一条语句。
func (t *d转换) 句(s *d句) (string, error) {
	if s == nil {
		return "", nil
	}
	var pre strings.Builder
	文, err := t.句入(s, &pre)
	if err != nil {
		return "", err
	}
	return pre.String() + 文, nil
}

// 句入 发射一条语句，前置语句（临时变量、三元展开）写进 pre。
func (t *d转换) 句入(s *d句, pre *strings.Builder) (string, error) {
	switch s.类 {
	case "块":
		var b strings.Builder
		for _, 内 := range s.体 {
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
		return b.String(), nil
	case "声明":
		型 := ""
		if s.型 != "" {
			型 = d类型(s.型)
		} else if s.式 != nil {
			// 没有类型标注：按右值推断，函数调用取被调函数的返回类型
			型 = t.式类型(s.式)
			if 型 == "" {
				型 = "整数"
			}
		}
		名 := t.登记变量型(s.名, 型)
		if s.式 == nil {
			return "", nil
		}
		值, _, err := t.式(s.式, pre)
		if err != nil {
			return "", err
		}
		return 名 + "记为" + 值 + "。\n", nil
	case "赋值":
		return t.发射赋值(s, pre)
	case "如果":
		return t.发射如果(s, pre)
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
	case "做只要":
		// do { 体 } while (条件) → 先把体执行一次，再进循环
		var b strings.Builder
		for _, 内 := range s.体 {
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
		条, _, err := t.式(s.式, pre)
		if err != nil {
			return "", err
		}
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
	case "遍历C":
		var b strings.Builder
		if len(s.否则) > 0 && s.否则[0] != nil {
			文, err := t.句(s.否则[0])
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
		if s.式 == nil {
			return "", fmt.Errorf("第 %d 行：UNSUPPORTED：for 缺条件（无限循环用 while，Serica 侧需要显式条件）", s.行)
		}
		条, _, err := t.式(s.式, pre)
		if err != nil {
			return "", err
		}
		b.WriteString("循环：只要" + 条 + "。\n")
		t.循环深++
		for _, 内 := range s.体 {
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
		if s.左 != nil {
			// 步进是表达式（`i++` 已展开成 `i + 1`）：Serica 里不能只写表达式当语句，
			// 必须回到「记为」的形式
			if s.左.类 == "二元" && s.左.左 != nil && s.左.左.类 == "名" {
				文, err := t.句(&d句{类: "赋值", 左: s.左.左, 式: s.左, 行: s.行})
				if err != nil {
					return "", err
				}
				b.WriteString(文)
			} else {
				return "", fmt.Errorf("第 %d 行：UNSUPPORTED：for 的步进只支持 `i++`/`i--`/`i += n` 这类对单个变量的更新", s.行)
			}
		}
		t.循环深--
		b.WriteString("段结束。\n")
		return b.String(), nil
	case "遍历in":
		// for (var x in 集合) → 下标遍历
		名 := t.登记变量(s.名, "")
		集 := ""
		{ // 集合只允许是简单名（Serica 的「第N项」要求简单基）
			文, _, err := t.式(s.式, pre)
			if err != nil {
				return "", err
			}
			集 = 文
		}
		序 := t.临时("整数")
		var b strings.Builder
		b.WriteString(序 + "记为1。\n")
		条 := 序 + "不大于" + 集 + "的项数"
		b.WriteString("循环：只要" + 条 + "。\n")
		t.循环深++
		b.WriteString(名 + "记为" + 集 + "的第" + 序 + "项。\n")
		for _, 内 := range s.体 {
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
		b.WriteString(序 + "记为" + 序 + "加上1。\n")
		t.循环深--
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

// 发射赋值 处理 `x = v`、`obj.f = v`、`a[i] = v`。
func (t *d转换) 发射赋值(s *d句, pre *strings.Builder) (string, error) {
	值, _, err := t.式(s.式, pre)
	if err != nil {
		return "", err
	}
	switch s.左.类 {
	case "名":
		名 := t.名字(s.左.文)
		return 名 + "记为" + 值 + "。\n", nil
	case "字段":
		基, _, err := t.式(s.左.左, pre)
		if err != nil {
			return "", err
		}
		return 基 + "的" + t.名字(s.左.文) + "记为" + 值 + "。\n", nil
	case "下标":
		基, _, err := t.式(s.左.左, pre)
		if err != nil {
			return "", err
		}
		下, _, err := t.式子(s.左.右, 9, true, pre)
		if err != nil {
			return "", err
		}
		临 := t.临时("整数")
		pre.WriteString(临 + "记为" + 下 + "加上1。\n")
		return 基 + "的第" + 临 + "项记为" + 值 + "。\n", nil
	}
	return "", fmt.Errorf("第 %d 行：UNSUPPORTED：赋值目标 %s", s.行, s.左.类)
}

// 发射如果 生成条件句（分支只允许简单句，§1.6）。
func (t *d转换) 发射如果(s *d句, pre *strings.Builder) (string, error) {
	条, _, err := t.式(s.式, pre)
	if err != nil {
		return "", err
	}
	正, err := t.分支句(s.体)
	if err != nil {
		return "", err
	}
	if len(正) == 0 {
		正 = []string{t.空占位() + "记为" + t.空占位()}
	}
	出 := "如果" + 条 + "，" + strings.Join(正, "；")
	if len(s.否则) > 0 {
		if len(s.否则) == 1 && s.否则[0] != nil && s.否则[0].类 == "如果" {
			内文, err := t.发射如果(s.否则[0], pre)
			if err != nil {
				return "", err
			}
			出 += "；" + strings.TrimSuffix(strings.TrimSpace(内文), "。")
			return 出 + "。\n", nil
		}
		否, err := t.分支句(s.否则)
		if err != nil {
			return "", err
		}
		if len(否) == 0 {
			否 = []string{t.空占位() + "记为" + t.空占位()}
		}
		出 += "；否则，" + strings.Join(否, "；")
	} else {
		出 += "；否则，" + t.空占位() + "记为" + t.空占位()
	}
	return 出 + "。\n", nil
}

// 空占位 返回补「否则」分支时用的名字。
func (t *d转换) 空占位() string {
	if t.在函数内 && t.当前 != nil && t.当前.空占位 != "" {
		return t.当前.空占位
	}
	return d占位名
}

// 分支句 把一段语句压成「；」分隔的简单句列表。
func (t *d转换) 分支句(体 []*d句) ([]string, error) {
	var 出 []string
	for _, 内 := range 体 {
		if 内 == nil {
			continue
		}
		if 内.类 == "块" {
			子, err := t.分支句(内.体)
			if err != nil {
				return nil, err
			}
			出 = append(出, 子...)
			continue
		}
		switch 内.类 {
		case "如果", "只要", "做只要", "遍历C", "遍历in":
			return nil, fmt.Errorf("第 %d 行：UNSUPPORTED：条件句分支内又嵌控制语句（Serica 分支只允许简单句，§1.6）", 内.行)
		}
		文, err := t.句(内)
		if err != nil {
			return nil, err
		}
		for _, 行 := range strings.Split(strings.TrimSpace(文), "\n") {
			行 = strings.TrimSpace(行)
			if 行 == "" {
				continue
			}
			出 = append(出, strings.TrimSuffix(行, "。"))
		}
	}
	return 出, nil
}

// 发射式句 表达式语句：print 特殊处理，其余丢弃结果。
func (t *d转换) 发射式句(e *d式, 行 int, pre *strings.Builder) (string, error) {
	if e == nil {
		return "", nil
	}
	if e.类 == "调用" && e.左.类 == "名" && (e.左.文 == "print" || e.左.文 == "debugPrint") {
		return t.发射打印(e, pre)
	}
	_, _, err := t.式(e, pre)
	return "", err
}

// 发射打印 把 print(...) 翻成「输出值记为输出值连接…」。
func (t *d转换) 发射打印(e *d式, pre *strings.Builder) (string, error) {
	if t.在函数内 {
		return "", fmt.Errorf("第 %d 行：UNSUPPORTED：函数体内的 print 不在 Dart 子集内（Serica 函数体不得写篇级输出缓冲，§1.20 反例 19）；把打印移到 main", e.行)
	}
	var 片段 []string
	for _, a := range e.参 {
		文, err := t.打印值(a, pre)
		if err != nil {
			return "", err
		}
		片段 = append(片段, 文)
	}
	var b strings.Builder
	for _, f := range 片段 {
		b.WriteString(d输出变量 + "记为" + d输出变量 + "连接" + f + "。\n")
	}
	b.WriteString(d输出变量 + "记为" + d输出变量 + "连接" + d换行名 + "。\n")
	return b.String(), nil
}

// 打印值 把一个实参渲染成「连接」的操作数。
func (t *d转换) 打印值(e *d式, pre *strings.Builder) (string, error) {
	if e.类 == "文" && strings.Contains(e.文, "$") {
		return t.插值式(e.文, pre)
	}
	值, _, err := t.式(e, pre)
	if err != nil {
		return "", err
	}
	switch t.式类型(e) {
	case "真假":
		临 := t.临时("文本")
		空 := t.临时("真假")
		pre.WriteString(临 + "记为「false」。\n")
		pre.WriteString("如果" + 值 + "，" + 临 + "记为「true」；否则，" + 空 + "记为假。\n")
		return 临, nil
	case "文本":
		return 值, nil
	case "列表〈整数〉":
		return "", fmt.Errorf("第 %d 行：UNSUPPORTED：直接打印列表（Serica 侧需要逐项打印）", e.行)
	}
	return "文本化【" + 值 + "】", nil
}

// 插值式 把 Dart 的字符串插值 `'a $x b ${y}'` 翻成 Serica 的「连接【…】」。
func (t *d转换) 插值式(文 string, pre *strings.Builder) (string, error) {
	var 项 []string
	var 段 strings.Builder
	i := 0
	for i < len(文) {
		c := 文[i]
		if c == '$' && i+1 < len(文) {
			名 := ""
			子式 := (*d式)(nil)
			if 文[i+1] == '{' {
				j := strings.IndexByte(文[i+2:], '}')
				if j < 0 {
					return "", fmt.Errorf("字符串插值 ${ 未收束")
				}
				内文 := strings.TrimSpace(文[i+2 : i+2+j])
				i = i + 2 + j + 1
				// `${…}` 里是完整表达式：交给子解析器，再按表达式规则发射
				if 内文 != "" && !d是简单名(内文) {
					记号, err := d词法分析(内文)
					if err != nil {
						return "", err
					}
					子 := &d分析{记: 记号}
					e, err := 子.解析式(0)
					if err != nil {
						return "", err
					}
					if 子.当().类 != d文末 {
						return "", fmt.Errorf("字符串插值里的表达式没有读完：%q", 内文)
					}
					子式 = e
					名 = 内文
				} else {
					名 = 内文
				}
			} else {
				j := i + 1
				for j < len(文) {
					r, w := utf8.DecodeRuneInString(文[j:])
					if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
						j += w
						continue
					}
					break
				}
				名 = 文[i+1 : j]
				i = j
			}
			if 段.Len() > 0 {
				项 = append(项, t.文本式(段.String()))
				段.Reset()
			}
			if 子式 != nil {
				文, err := t.打印值(子式, pre)
				if err != nil {
					return "", err
				}
				项 = append(项, 文)
				continue
			}
			名 = strings.TrimSpace(名)
			if 名 == "" {
				return "", fmt.Errorf("字符串插值的变量名为空")
			}
			变量 := t.名字(名)
			if t.变量类型(名) == "文本" {
				项 = append(项, 变量)
			} else {
				项 = append(项, "文本化【"+变量+"】")
			}
			continue
		}
		段.WriteByte(c)
		i++
	}
	if 段.Len() > 0 {
		项 = append(项, t.文本式(段.String()))
	}
	if len(项) == 0 {
		return "「」", nil
	}
	return d连接式(项), nil
}

// d连接式 把若干文本片段串起来。Serica 的「连接【a、b】」是二元的，
// 传三个实参只会连前两个（静默丢尾巴），所以这里一律左折叠成嵌套二元式。
func d连接式(项 []string) string {
	if len(项) == 0 {
		return "「」"
	}
	出 := 项[0]
	for _, x := range 项[1:] {
		出 = 出 + "连接" + x
	}
	return 出
}

// d是简单名 判断字符串插值里的内容是否就是一个标识符。
func d是简单名(s string) bool {
	if s == "" {
		return false
	}
	for _, 符 := range s {
		if 符 == '_' || unicode.IsLetter(符) || unicode.IsDigit(符) {
			continue
		}
		return false
	}
	首, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(首) || 首 == '_'
}

// 文本式 渲染字符串字面量为 Serica 文本表达式。
func (t *d转换) 文本式(s string) string {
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
			项 = append(项, d换行名)
		}
	}
	if len(项) == 1 {
		return 项[0]
	}
	return "连接【" + strings.Join(项, "、") + "】"
}

// d推断类型 无类型标注时按字面量/表达式推一个。
func d推断类型(e *d式) string {
	switch e.类 {
	case "字":
		return "double"
	case "文":
		return "String"
	case "真假":
		return "bool"
	case "列表":
		return "List"
	case "二元":
		switch e.运 {
		case "==", "!=", "<", ">", "<=", ">=", "&&", "||":
			return "bool"
		case "/":
			return "double"
		}
		return "int"
	}
	return "int"
}

// d到Serica Dart 运算符 → Serica 词 + Serica 优先级（1 最紧，5 最松）。
func d到Serica(op string) (string, int, bool) {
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

// 式 发射表达式，返回 (文本, 优先级)。
func (t *d转换) 式(e *d式, pre *strings.Builder) (string, int, error) {
	if e == nil {
		return "0", 9, nil
	}
	switch e.类 {
	case "数", "字", "真假":
		return e.文, 9, nil
	case "文":
		if strings.Contains(e.文, "$") {
			文, err := t.插值式(e.文, pre)
			if err != nil {
				return "", 0, err
			}
			return 文, 9, nil
		}
		return t.文本式(e.文), 9, nil
	case "名":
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
		if e.运 == "~" {
			子, _, err := t.式(e.左, pre)
			if err != nil {
				return "", 0, err
			}
			return "取反" + 子, 1, nil
		}
		子, _, err := t.式(e.左, pre)
		if err != nil {
			return "", 0, err
		}
		return "不是" + 子, 5, nil
	case "二元":
		if e.运 == "~/" {
			// Serica 的「除以」优先级最高（1），`取整【a除以b】` 里 a、b 都必须比它更紧，
			// 否则 `a / (b * c)` 会被读成 `(a / b) * c`
			左, _, err := t.式子(e.左, 1, false, pre)
			if err != nil {
				return "", 0, err
			}
			右, _, err := t.式子(e.右, 1, true, pre)
			if err != nil {
				return "", 0, err
			}
			return "取整【" + 左 + "除以" + 右 + "】", 9, nil
		}
		// 文本相加就是拼接：Serica 侧用「连接」（`加上` 只对数值有效）
		if e.运 == "+" && (t.式类型(e.左) == "文本" || t.式类型(e.右) == "文本") {
			左, _, err := t.式(e.左, pre)
			if err != nil {
				return "", 0, err
			}
			右, _, err := t.式(e.右, pre)
			if err != nil {
				return "", 0, err
			}
			return 左 + "连接" + 右, 2, nil
		}
		词, 本级, ok := d到Serica(e.运)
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
	case "三元":
		// Serica 没有条件表达式：落一个临时变量 + 一条条件句
		型 := "整数"
		if d推断类型(e.三) == "double" || d推断类型(e.右) == "double" {
			型 = "小数"
		}
		临 := t.临时(型)
		条, _, err := t.式(e.左, pre)
		if err != nil {
			return "", 0, err
		}
		真值, _, err := t.式(e.三, pre)
		if err != nil {
			return "", 0, err
		}
		假值, _, err := t.式(e.右, pre)
		if err != nil {
			return "", 0, err
		}
		pre.WriteString("如果" + 条 + "，" + 临 + "记为" + 真值 + "；否则，" + 临 + "记为" + 假值 + "。\n")
		return 临, 9, nil
	case "调用":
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
	case "列表":
		var 项 []string
		for _, a := range e.参 {
			文, _, err := t.式(a, pre)
			if err != nil {
				return "", 0, err
			}
			项 = append(项, 文)
		}
		if len(项) == 0 {
			return "列表〈整数〉【】", 9, nil
		}
		return "列表〈整数〉【" + strings.Join(项, "、") + "】", 9, nil
	case "下标":
		基, _, err := t.式(e.左, pre)
		if err != nil {
			return "", 0, err
		}
		下, _, err := t.式子(e.右, 9, true, pre)
		if err != nil {
			return "", 0, err
		}
		临 := t.临时("整数")
		pre.WriteString(临 + "记为" + 下 + "加上1。\n")
		return 基 + "的第" + 临 + "项", 9, nil
	case "字段":
		基, _, err := t.式(e.左, pre)
		if err != nil {
			return "", 0, err
		}
		if e.文 == "length" {
			if t.式类型(e.左) == "文本" {
				return 基 + "的字数", 9, nil
			}
			return 基 + "的项数", 9, nil
		}
		return 基 + "的" + t.名字(e.文), 9, nil
	case "方法":
		基, _, err := t.式(e.左, pre)
		if err != nil {
			return "", 0, err
		}
		switch e.文 {
		case "length":
			if t.式类型(e.左) == "文本" {
				return 基 + "的字数", 9, nil
			}
			return 基 + "的项数", 9, nil
		case "add":
			if len(e.参) != 1 {
				return "", 0, fmt.Errorf("第 %d 行：UNSUPPORTED：add 只要一个实参", e.行)
			}
			值, _, err := t.式(e.参[0], pre)
			if err != nil {
				return "", 0, err
			}
			pre.WriteString("追加【" + 基 + "、" + 值 + "】。\n")
			return 基, 9, nil
		case "toString":
			return "文本化【" + 基 + "】", 9, nil
		case "toInt":
			return "转换〈整数〉【" + 基 + "】", 9, nil
		case "toDouble":
			return "转换〈小数〉【" + 基 + "】", 9, nil
		case "abs":
			return "绝对值【" + 基 + "】", 9, nil
		case "trim", "substring", "split", "toUpperCase", "toLowerCase", "contains", "indexOf":
			return "", 0, fmt.Errorf("第 %d 行：UNSUPPORTED：方法 .%s() 不在 Dart 子集内", e.行, e.文)
		}
		return "", 0, fmt.Errorf("第 %d 行：UNSUPPORTED：方法 .%s() 不在 Dart 子集内", e.行, e.文)
	}
	return "", 0, fmt.Errorf("第 %d 行：UNSUPPORTED：表达式 %s", e.行, e.类)
}

// 式子 发射子表达式；优先级冲突时先落临时变量（§1.7.3 无括号）。
func (t *d转换) 式子(e *d式, 父级 int, 右 bool, pre *strings.Builder) (string, int, error) {
	文, 级, err := t.式(e, pre)
	if err != nil {
		return "", 0, err
	}
	是算式 := 级 >= 1 && 级 <= 5
	if 是算式 && (级 > 父级 || (右 && 级 == 父级)) {
		型 := "整数"
		if t.式类型(e) == "小数" {
			型 = "小数"
			if t.在函数内 {
				return "", 0, fmt.Errorf("第 %d 行：UNSUPPORTED：函数内的小数中间值需要局部类型声明，Serica 目前只有篇级「设定：」段（R-SER-161）；把式子重排成不需要括号的顺序", e.行)
			}
		}
		临 := t.临时(型)
		pre.WriteString(临 + "记为" + 文 + "。\n")
		return 临, 9, nil
	}
	return 文, 级, nil
}

// 式类型 粗略推断表达式的 Serica 类型。
func (t *d转换) 式类型(e *d式) string {
	if e == nil {
		return "整数"
	}
	switch e.类 {
	case "真假":
		return "真假"
	case "文":
		return "文本"
	case "字":
		return "小数"
	case "数":
		return "整数"
	case "名":
		return t.变量类型(e.文)
	case "括号":
		return t.式类型(e.左)
	case "列表":
		return "列表〈整数〉"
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
			return "小数"
		case "~/":
			return "整数"
		}
		if t.式类型(e.左) == "小数" || t.式类型(e.右) == "小数" {
			return "小数"
		}
		return "整数"
	case "三元":
		if t.式类型(e.三) == "文本" {
			return "文本"
		}
		return t.式类型(e.三)
	case "方法":
		switch e.文 {
		case "length":
			return "整数"
		case "toString":
			return "文本"
		case "toInt":
			return "整数"
		case "toDouble":
			return "小数"
		}
		return "整数"
	case "下标":
		return "整数"
	case "字段":
		if e.文 == "length" {
			return "整数"
		}
	}
	return "整数"
}

// d含如果 判断句组里是否出现条件句（决定函数开头要不要声明空分支占位）。
func d含如果(体 []*d句) bool {
	for _, s := range 体 {
		if s == nil {
			continue
		}
		if s.类 == "如果" {
			return true
		}
		if d含如果(s.体) || d含如果(s.否则) {
			return true
		}
	}
	return false
}
