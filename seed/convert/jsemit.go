// JS 前端的发射器：把 JS 语法树翻成 Serica 源码（T-M7-03）。
package convert

import (
	"fmt"
	"strings"
)

const js占位 = "占位"
const js输出 = "输出值"

// js变量 一个 JS 变量在 Serica 侧的落地形态（一律是篇级全局）。
type js变量 struct {
	键      string
	JS名    string
	Serica string
	类型     string // 整数 / 小数 / 文本 / 真假 / 列表〈整数〉
	是列表    bool
	已声明    bool
}

// js参数项 函数形参：Serica 形参名 + 函数体内的全局副本。
type js参数项 struct {
	JS名    string
	Serica string
	全局     string
	类型     string
}

// js函数项 一个 JS 函数对应的 Serica 函数段。
type js函数项 struct {
	JS名    string
	Serica string
	结果     string // 整数 / 小数 / 文本 / 真假 / 空
	参数     []js参数项
	体      []js句
	行      int
	父      *js函数项
	已推     bool
}

type js转换 struct {
	程    *js程
	已用名  map[string]bool
	变量表  map[string]*js变量
	变量序  []*js变量
	函数表  map[string]*js函数项
	函数序  []*js函数项
	前置   []string // 待补到正文前的临时语句
	额外函数 []string
	当前   *js函数项
	循环深度 int
	说明   map[string]string
	需辅助  map[string]bool
	临时数  int
	名字表  map[string]string
	文件名  string
	初值文  []string
}

// ============================ 名字与变量 ============================

// 占名 分配一个唯一且不含词表词的 Serica 名字。
func (t *js转换) 占名(候选 string) string {
	if 候选 == "" {
		候选 = "无名"
	}
	名 := 安全名(候选, t.已用名)
	t.已用名[名] = true
	return 名
}

// 作用域键 变量所属作用域：篇级为「全」，函数内为函数名。
func (t *js转换) 作用域键() string {
	if t.当前 == nil {
		return "全"
	}
	return t.当前.Serica
}

// 变量 取得（或登记）一个 JS 变量对应的全局变量。
func (t *js转换) 变量(作用域, 名 string) *js变量 {
	键 := 作用域 + "|" + 名
	if v, ok := t.变量表[键]; ok {
		return v
	}
	v := &js变量{键: 键, JS名: 名}
	v.Serica = t.占名(汉字化(名))
	t.变量表[键] = v
	t.变量序 = append(t.变量序, v)
	return v
}

// 找变量 从当前作用域沿函数链向上找变量。
func (t *js转换) 找变量(名 string) *js变量 {
	for f := t.当前; f != nil; f = f.父 {
		if v, ok := t.变量表[f.Serica+"|"+名]; ok {
			return v
		}
	}
	return t.变量表["全|"+名]
}

// 具名 登记一个固定名字的全局变量（辅助函数与输出缓冲用）。
func (t *js转换) 具名(名, 类型 string) {
	if _, ok := t.变量表["全|@@"+名]; ok {
		return
	}
	t.已用名[名] = true
	v := &js变量{键: "全|@@" + 名, JS名: 名, Serica: 名, 类型: 类型}
	t.变量表[v.键] = v
	t.变量序 = append(t.变量序, v)
}

// 新临时名 生成唯一的临时变量名（标识符里不许出现数字，用干支后缀）。
func (t *js转换) 新临时名() string {
	for {
		i := t.临时数
		t.临时数++
		候选 := "临时" + 序号词[i%10] + 序号词[(i/10)%10] + 序号词[(i/100)%10]
		if t.已用名[候选] {
			continue
		}
		t.已用名[候选] = true
		return 候选
	}
}

// 临时变量 登记一个临时全局并返回其名字。
func (t *js转换) 临时变量(类型 string) string {
	名 := t.新临时名()
	v := &js变量{键: "全|@@" + 名, JS名: 名, Serica: 名, 类型: 类型}
	t.变量表[v.键] = v
	t.变量序 = append(t.变量序, v)
	return 名
}

// 记临时 把中间式记进临时全局变量，返回变量名。
func (t *js转换) 记临时(式, 类型 string) string {
	名 := t.临时变量(类型)
	t.前置 = append(t.前置, 名+"记为"+式+"。\n")
	return 名
}

// 简单化 强制转换/函数实参必须是已声明的简单标识符（三地址层不给中间结果登记类型）。
func (t *js转换) 简单化(式, 类型 string) string {
	if js是简单名(式) {
		return 式
	}
	return t.记临时(式, 类型)
}

// js是简单名 判断生成出的文本是不是单个 Serica 标识符。
// 光看字符集不够：「伊小于甲」也全是汉字，但它显然不是标识符。
func js是简单名(文 string) bool {
	return 是简单标识符(文) && !含词表词(文)
}

// 收 把前置临时语句拼到正文前面。
func (t *js转换) 收(正文 string) string {
	var b strings.Builder
	for _, s := range t.前置 {
		b.WriteString(strings.TrimSuffix(s, "\n") + "\n")
	}
	t.前置 = nil
	正文 = strings.TrimSuffix(正文, "\n")
	if 正文 != "" {
		b.WriteString(正文 + "\n")
	}
	return b.String()
}

// ============================ 登记与检查 ============================

// 登记 把顶层与内嵌的函数声明全部收进函数表，并分配好名字。
func (t *js转换) 登记() error {
	var 收 func(体 []js句) error
	收 = func(体 []js句) error {
		for _, s := range 体 {
			if s.类 == "函数" {
				if _, ok := t.函数表[s.名]; ok {
					return fmt.Errorf("第 %d 行：函数 %s 重复定义", s.行, s.名)
				}
				t.登记函数(&js函数{名: s.名, 参数: s.参数, 体: s.体, 行: s.行})
			}
			if err := 收(s.体); err != nil {
				return err
			}
			if err := 收(s.否则); err != nil {
				return err
			}
			if err := 收(s.初始); err != nil {
				return err
			}
		}
		return nil
	}
	for _, f := range t.程.函数 {
		if _, ok := t.函数表[f.名]; ok {
			return fmt.Errorf("第 %d 行：函数 %s 重复定义", f.行, f.名)
		}
		t.登记函数(f)
	}
	return 收(t.程.语句)
}

func (t *js转换) 登记函数(f *js函数) *js函数项 {
	项 := &js函数项{JS名: f.名, 体: f.体, 行: f.行}
	项.Serica = t.占名(汉字化(f.名))
	for _, p := range f.参数 {
		参 := js参数项{JS名: p}
		参.Serica = t.占名(项.Serica + 汉字化(p) + "参")
		参.全局 = t.占名(项.Serica + 汉字化(p) + "本")
		项.参数 = append(项.参数, 参)
		// 形参在函数体内的引用一律指向全局副本（Serica 不许给形参重新赋值，§1.9.2）。
		v := &js变量{键: 项.Serica + "|" + p, JS名: p, Serica: 参.全局, 已声明: true}
		t.变量表[v.键] = v
		t.变量序 = append(t.变量序, v)
	}
	t.函数表[f.名] = 项
	t.函数序 = append(t.函数序, 项)
	return 项
}

// 查递归 JS 函数递归时，Serica 侧的局部变量（已是篇级全局）会被各层调用互相覆盖，
// 结果不确定，所以转换阶段直接明确报错。
func (t *js转换) 查递归() error {
	状态 := map[string]int{}
	var 走 func(名 string, 链 []string) error
	走 = func(名 string, 链 []string) error {
		switch 状态[名] {
		case 1:
			return fmt.Errorf("第 %d 行：函数 %s 递归（调用链 %s）；"+
				"Serica 的变量一律提升为篇级全局，递归会让各层调用互相覆盖，转换器明确不支持递归",
				t.函数表[名].行, 名, strings.Join(append(链, 名), " → "))
		case 2:
			return nil
		}
		状态[名] = 1
		if 项 := t.函数表[名]; 项 != nil {
			for _, 被 := range 扫调用(项.体) {
				if _, ok := t.函数表[被]; ok {
					if err := 走(被, append(链, 名)); err != nil {
						return err
					}
				}
			}
		}
		状态[名] = 2
		return nil
	}
	for _, f := range t.函数序 {
		if err := 走(f.JS名, nil); err != nil {
			return err
		}
	}
	return nil
}

// 扫调用 收集一段语句里调用到的函数名。
func 扫调用(体 []js句) []string {
	var 出 []string
	var 扫式 func(e *js式)
	扫式 = func(e *js式) {
		if e == nil {
			return
		}
		if e.类 == "调用" && e.左 != nil && e.左.类 == "名" {
			出 = append(出, e.左.文)
		}
		for _, 子 := range []*js式{e.左, e.右, e.三} {
			扫式(子)
		}
		for _, 子 := range e.参 {
			扫式(子)
		}
	}
	var 扫句 func(s js句)
	扫句 = func(s js句) {
		扫式(s.条件)
		扫式(s.式)
		扫式(s.迭代)
		for _, d := range s.声明们 {
			扫式(d.初值)
		}
		for _, 子 := range s.体 {
			扫句(子)
		}
		for _, 子 := range s.否则 {
			扫句(子)
		}
		for _, 子 := range s.初始 {
			扫句(子)
		}
		for _, 子 := range s.更新 {
			扫句(子)
		}
	}
	for _, s := range 体 {
		扫句(s)
	}
	return 出
}

// ============================ 静态类型推断 ============================

// 静态分析 JS 是动态类型，Serica 要求每个全局有确定类型，所以先做不动点推断：
// 变量类型取自首次赋值/声明初值，函数结果类型取自 return 表达式，形参类型取自实参。
func (t *js转换) 静态分析() error {
	for 轮 := 0; 轮 < 8; 轮++ {
		变化 := false
		t.当前 = nil
		if err := t.分析句组(t.程.语句, &变化); err != nil {
			return err
		}
		for _, f := range t.函数序 {
			t.当前 = f
			if err := t.分析句组(f.体, &变化); err != nil {
				return err
			}
		}
		if !变化 {
			break
		}
	}
	t.当前 = nil
	// 类型不明的变量按整数兜底（只可能是声明后从未赋值、也从未使用的变量）。
	for _, v := range t.变量序 {
		if v.类型 == "" {
			v.类型 = "整数"
		}
	}
	for _, f := range t.函数序 {
		if f.结果 == "" {
			f.结果 = "空"
		}
		for i := range f.参数 {
			if f.参数[i].类型 == "" {
				f.参数[i].类型 = "整数"
			}
		}
	}
	return nil
}

func (t *js转换) 分析句组(体 []js句, 变化 *bool) error {
	for _, s := range 体 {
		if err := t.分析句(s, 变化); err != nil {
			return err
		}
	}
	return nil
}

func (t *js转换) 分析句(s js句, 变化 *bool) error {
	switch s.类 {
	case "声明":
		for _, d := range s.声明们 {
			v := t.变量(t.作用域键(), d.名)
			v.已声明 = true
			if d.有初值 {
				if err := t.定型(v, d.初值, 变化); err != nil {
					return err
				}
			}
		}
	case "表达式":
		if s.式 != nil && s.式.类 == "赋值" && s.式.左 != nil && s.式.左.类 == "名" {
			v := t.变量(t.作用域键(), s.式.左.文)
			v.已声明 = true
			if s.式.文 == "=" {
				if err := t.定型(v, s.式.右, 变化); err != nil {
					return err
				}
			} else {
				// 复合赋值：x += y 的类型按 x + y 推，整数变量遇到小数就升级成小数
				// （JS 只有一个 number 类型，Serica 必须挑一边）。
				右型, err := t.副作用型(s.式.右)
				if err != nil {
					return err
				}
				if v.类型 == "文本" {
					// 文本 += 任何值：走 连接
				} else if 右型 == "小数" && v.类型 == "整数" {
					v.类型 = "小数"
					*变化 = true
				} else if 右型 == "整数" && v.类型 == "" {
					v.类型 = "整数"
					*变化 = true
				}
			}
		}
		if _, err := t.副作用型(s.式); err != nil {
			return err
		}
	case "如果":
		if err := t.分析式(s.条件, 变化); err != nil {
			return err
		}
		if err := t.分析句组(s.体, 变化); err != nil {
			return err
		}
		if err := t.分析句组(s.否则, 变化); err != nil {
			return err
		}
	case "循环":
		if err := t.分析式(s.条件, 变化); err != nil {
			return err
		}
		if err := t.分析句组(s.体, 变化); err != nil {
			return err
		}
	case "对循环":
		if err := t.分析句组(s.初始, 变化); err != nil {
			return err
		}
		if s.条件 != nil {
			if err := t.分析式(s.条件, 变化); err != nil {
				return err
			}
		}
		if err := t.分析句组(s.体, 变化); err != nil {
			return err
		}
		if err := t.分析句组(s.更新, 变化); err != nil {
			return err
		}
	case "遍历":
		v := t.变量(t.作用域键(), s.名)
		v.已声明 = true
		if v.类型 == "" {
			v.类型 = "整数"
			*变化 = true
		}
		if err := t.分析式(s.迭代, 变化); err != nil {
			return err
		}
		if err := t.分析句组(s.体, 变化); err != nil {
			return err
		}
	case "返回":
		if s.式 == nil {
			return nil
		}
		if t.当前 == nil {
			return fmt.Errorf("第 %d 行：顶层不能使用 return", s.行)
		}
		型, err := t.副作用型(s.式)
		if err != nil {
			return err
		}
		if 型 != "" && 型 != "空" && t.当前.结果 != 型 {
			if t.当前.结果 == "" {
				t.当前.结果 = 型
				*变化 = true
			} else if !可互转(t.当前.结果, 型) {
				return fmt.Errorf("第 %d 行：函数 %s 的 return 类型不一致（%s / %s）",
					s.行, t.当前.JS名, t.当前.结果, 型)
			}
		}
	case "块":
		return t.分析句组(s.体, 变化)
	case "函数":
		return nil
	}
	return nil
}

// 分析式 递归推断表达式内部的函数调用实参类型。
func (t *js转换) 分析式(e *js式, 变化 *bool) error {
	_, err := t.副作用型(e)
	return err
}

// 副作用型 推断表达式类型，并把实参类型回填到被调函数的形参上。
func (t *js转换) 副作用型(e *js式) (string, error) {
	if e == nil {
		return "", nil
	}
	if e.类 == "调用" {
		// 被调用者可能是 console / Math / 数组方法，不当作变量去推断。
		for _, 子 := range e.参 {
			if _, err := t.副作用型(子); err != nil {
				return "", err
			}
		}
	} else {
		for _, 子 := range []*js式{e.左, e.右, e.三} {
			if _, err := t.副作用型(子); err != nil {
				return "", err
			}
		}
		for _, 子 := range e.参 {
			if _, err := t.副作用型(子); err != nil {
				return "", err
			}
		}
	}
	if e.类 == "调用" && e.左 != nil && e.左.类 == "名" {
		if f, ok := t.函数表[e.左.文]; ok {
			for i, a := range e.参 {
				if i >= len(f.参数) {
					return "", fmt.Errorf("第 %d 行：函数 %s 需要 %d 个参数，这里给了 %d 个",
						e.行, f.JS名, len(f.参数), len(e.参))
				}
				型, err := t.推(a)
				if err != nil {
					return "", err
				}
				if 型 != "" && f.参数[i].类型 != 型 && f.参数[i].类型 == "" {
					f.参数[i].类型 = 型
					t.回填(f, i)
				}
			}
		}
	}
	return t.推(e)
}

// 回填 把形参类型写进函数体内的同名变量（函数体里的变量键与形参共用一份）。
func (t *js转换) 回填(f *js函数项, i int) {
	键 := f.Serica + "|" + f.参数[i].JS名
	if v, ok := t.变量表[键]; ok && v.类型 == "" {
		v.类型 = f.参数[i].类型
	}
}

// 定型 把表达式类型记到变量上。
func (t *js转换) 定型(v *js变量, e *js式, 变化 *bool) error {
	if e == nil {
		return nil
	}
	型, err := t.副作用型(e)
	if err != nil {
		return err
	}
	if 型 == "" || 型 == "空" {
		return nil
	}
	if v.类型 == "" {
		v.类型 = 型
		v.是列表 = strings.HasPrefix(型, "列表")
		*变化 = true
		return nil
	}
	if v.类型 != 型 && !可互转(v.类型, 型) {
		return fmt.Errorf("第 %d 行：变量 %s 的类型前后不一致（%s → %s）", e.行, v.JS名, v.类型, 型)
	}
	return nil
}

// 可互转 判断两个类型能否在赋值处相容（整数与小数之间允许显式提升）。
func 可互转(甲, 乙 string) bool {
	if 甲 == 乙 {
		return true
	}
	if (甲 == "整数" && 乙 == "小数") || (甲 == "小数" && 乙 == "整数") {
		return true
	}
	return false
}

// ============================ 主流程 ============================

// 转换 把 JS 程序翻成完整 Serica 源码。
func (t *js转换) 转换() (string, error) {
	if err := t.登记(); err != nil {
		return "", err
	}
	if err := t.查递归(); err != nil {
		return "", err
	}
	if err := t.静态分析(); err != nil {
		return "", err
	}
	t.具名(js占位, "真假")
	t.具名(js输出, "文本")
	t.具名("换行符", "文本")

	var 函数文 []string
	for _, f := range t.函数序 {
		文, err := t.发射函数(f)
		if err != nil {
			return "", err
		}
		函数文 = append(函数文, 文)
	}
	t.当前 = nil
	t.循环深度 = 1 // 「规则」段占一层容器段
	主体, err := t.句组(t.程.语句)
	if err != nil {
		return "", err
	}

	// 收尾：Serica 的「输出：」段会自动补一个换行，若缓冲末尾本来就是换行，
	// 就去掉一个，保证与原 JS 程序逐字节一致。
	t.具名("收尾长", "整数")
	t.具名("收尾末", "文本")
	尾 := "收尾长记为输出值的字数。\n" +
		"收尾末记为「」。\n" +
		"如果收尾长大于0，收尾末记为截取【输出值、收尾长、收尾长加上1】；否则，占位记为占位。\n" +
		"如果收尾末等于换行符，输出值记为截取【输出值、1、收尾长】；否则，占位记为占位。\n"

	var b strings.Builder
	b.WriteString("《转换结果》\n\n")
	var 段 []string
	for _, v := range t.变量序 {
		段 = append(段, v.Serica+"〈"+v.类型+"〉")
	}
	b.WriteString("设定：" + strings.Join(段, "、") + "。\n\n")

	for _, 名 := range js辅助顺序 {
		if t.需辅助[名] {
			b.WriteString(t.说明[名])
			b.WriteString("\n")
		}
	}
	for _, 文 := range 函数文 {
		b.WriteString(文)
		b.WriteString("\n")
	}
	for _, 文 := range t.额外函数 {
		b.WriteString(文)
		b.WriteString("\n")
	}

	b.WriteString("规则：\n")
	b.WriteString("换行符记为字符【10】。\n")
	for _, 文 := range t.初值文 {
		b.WriteString(文)
	}
	b.WriteString(主体)
	b.WriteString(尾)
	b.WriteString("段结束。\n\n")
	b.WriteString("输出：" + js输出 + "。\n")
	return b.String(), nil
}

// 发射函数 生成一个 JS 函数对应的 Serica 函数段。
func (t *js转换) 发射函数(f *js函数项) (string, error) {
	t.当前 = f
	t.循环深度 = 1 // 「函数」段占一层容器段
	结果 := f.结果
	if 结果 == "" {
		结果 = "空"
	}
	头 := "函数：" + f.Serica
	if len(f.参数) > 0 {
		var 段 []string
		for _, p := range f.参数 {
			段 = append(段, p.Serica+"〈"+p.类型+"〉")
		}
		头 += "，参数为" + strings.Join(段, "、")
	}
	头 += "，结果为" + 结果 + "。"

	var b strings.Builder
	b.WriteString(头 + "\n")
	// 形参是 Serica 参数（不许重新赋值，§1.9.2），函数体一律用全局副本。
	for _, p := range f.参数 {
		v := t.变量(f.Serica, p.JS名)
		if v.类型 == "" {
			v.类型 = p.类型
		}
		b.WriteString(v.Serica + "记为" + p.Serica + "。\n")
	}
	体, err := t.句组(f.体)
	if err != nil {
		return "", err
	}
	t.前置 = nil
	b.WriteString(体)
	if 结果 != "空" && !js以返回结尾(f.体) {
		switch 结果 {
		case "小数":
			b.WriteString("返回0.0。\n")
		case "文本":
			b.WriteString("返回「」。\n")
		case "真假":
			b.WriteString("返回假。\n")
		default:
			b.WriteString("返回0。\n")
		}
	}
	b.WriteString("段结束。\n")
	t.当前 = nil
	return b.String(), nil
}

// 以返回结尾 判断语句列表最后一条是否是 return。
func js以返回结尾(体 []js句) bool {
	if len(体) == 0 {
		return false
	}
	return 体[len(体)-1].类 == "返回"
}

// ============================ 语句 ============================

func (t *js转换) 句组(体 []js句) (string, error) {
	var b strings.Builder
	for _, s := range 体 {
		文, err := t.句(s)
		if err != nil {
			return "", err
		}
		b.WriteString(文)
	}
	return b.String(), nil
}

func (t *js转换) 句(s js句) (string, error) {
	switch s.类 {
	case "空", "函数":
		// 函数声明已在「登记」阶段整体提升，这里不产生语句。
		return "", nil
	case "块":
		return t.句组(s.体)
	case "声明":
		return t.声明句(s)
	case "表达式":
		return t.表达式句(s)
	case "如果":
		return t.如果句(s)
	case "循环":
		return t.循环句(s)
	case "对循环":
		return t.对循环句(s)
	case "遍历":
		return t.遍历句(s)
	case "返回":
		return t.返回句(s)
	case "中断":
		if t.循环深度 == 0 {
			return "", fmt.Errorf("第 %d 行：break 不在循环内", s.行)
		}
		return "停止循环。\n", nil
	case "继续":
		if t.循环深度 == 0 {
			return "", fmt.Errorf("第 %d 行：continue 不在循环内", s.行)
		}
		return "跳过本次。\n", nil
	}
	return "", fmt.Errorf("第 %d 行：不支持的语句 %s", s.行, s.类)
}

// 声明句 变量声明（变量已是全局，这里只生成初始化）。
func (t *js转换) 声明句(s js句) (string, error) {
	var 出 []string
	for _, d := range s.声明们 {
		v := t.变量(t.作用域键(), d.名)
		v.已声明 = true
		if !d.有初值 {
			continue
		}
		// 空数组字面量没有上下文类型（E4003），改成就地清空：
		// 变量已经是篇级全局，函数重入时必须真的清空，否则会累积上一次调用留下的元素。
		if d.初值.类 == "数组" && len(d.初值.参) == 0 {
			出 = append(出, t.清空片段(v.Serica))
			continue
		}
		文, 类, err := t.式(d.初值)
		if err != nil {
			return "", err
		}
		if v.类型 == "" {
			v.类型 = 类
		}
		文, err = t.转到(文, 类, v.类型, d.行)
		if err != nil {
			return "", err
		}
		出 = append(出, v.Serica+"记为"+文+"。\n")
	}
	return t.收(strings.Join(出, "")), nil
}

// 返回句 return：规则段里的 return 直接结束程序（Serica 的「规则」段没有返回值）。
func (t *js转换) 返回句(s js句) (string, error) {
	if t.当前 == nil {
		if s.式 == nil {
			return t.收(""), nil
		}
		// 顶层 return 无意义，求值后丢弃（保持副作用）。
		if _, _, err := t.式(s.式); err != nil {
			return "", err
		}
		return t.收(""), nil
	}
	if s.式 == nil {
		if t.当前.结果 != "空" {
			return "", fmt.Errorf("第 %d 行：函数 %s 需要返回值", s.行, t.当前.JS名)
		}
		return t.收("返回。"), nil
	}
	文, 类, err := t.式(s.式)
	if err != nil {
		return "", err
	}
	if t.当前.结果 == "空" {
		return "", fmt.Errorf("第 %d 行：函数 %s 没有返回值，但 return 带了值", s.行, t.当前.JS名)
	}
	if 类 == "真假" && t.当前.结果 == "真假" {
		return t.收("返回" + 文 + "。"), nil
	}
	文, err = t.转到(文, 类, t.当前.结果, s.行)
	if err != nil {
		return "", err
	}
	return t.收("返回" + 文 + "。"), nil
}

// 转到 把表达式的值从源类型转成目标类型。
func (t *js转换) 转到(文, 源, 目标 string, 行 int) (string, error) {
	if 源 == 目标 || 目标 == "" {
		return 文, nil
	}
	switch {
	case 源 == "整数" && 目标 == "小数":
		return "转换〈小数〉【" + t.简单化(文, "整数") + "】", nil
	case 源 == "小数" && 目标 == "整数":
		return "转换〈整数〉【" + t.简单化(文, "小数") + "】", nil
	case 源 == "真假" && 目标 == "整数":
		return "转换〈整数〉【" + t.简单化(文, "真假") + "】", nil
	}
	return "", fmt.Errorf("第 %d 行：无法把 %s 转换成 %s", 行, 源, 目标)
}

// ============================ 条件 ============================

// 条件 把 JS 表达式翻成 Serica 的布尔条件文本。
// Serica 后端对「真假 与常量比较」的渲染不一致（等于假/不是 都会生成非法比较），
// 所以逻辑取反一律在转换器里做结构化对调（js取反），这里只保留正向形态。
func (t *js转换) 条件(e *js式) (string, string, error) {
	文, 类, err := t.式(e)
	if err != nil {
		return "", "", err
	}
	switch 类 {
	case "真假":
		if js是简单名(文) {
			// Rust 后端读篇级布尔变量做条件时不加 env. 前缀，统一过一层函数调用。
			// 这里不能再 简单化：那会把调用折回临时变量名，又变回裸布尔变量。
			t.辅助函数("显隐")
			return "显隐【" + 文 + "】", "真假", nil
		}
		return 文, "真假", nil
	case "整数":
		return 文 + "不等于0", "真假", nil
	case "小数":
		文 = t.简单化(文, "小数")
		return 文 + "不等于0.0", "真假", nil
	case "文本":
		文 = t.简单化(文, "文本")
		return 文 + "不等于「」", "真假", nil
	case "列表〈整数〉":
		文 = t.简单化(文, "列表〈整数〉")
		return 文 + "的项数大于0", "真假", nil
	}
	return "", "", fmt.Errorf("第 %d 行：无法把 %s 当作条件使用", e.行, 类)
}

// ============================ 控制流语句 ============================

// js只含返回 判断分支体是否只由 return 组成（Serica 的守卫句允许省略「否则」，§1.6 句式 3）。
func js只含返回(体 []js句) bool {
	if len(体) == 0 {
		return false
	}
	for _, s := range 体 {
		if s.类 != "返回" {
			return false
		}
	}
	return true
}

// 如果句 条件句：分支体只能是简单句，含控制流时整块提升成独立函数。
// 「如果 c 返回x 否则 …」这种守卫形态会被摊平成顺序语句，于是 else-if 链
// 逐条落成守卫句，既不需要提升函数，也不会丢掉外层函数的 return。
func (t *js转换) 如果句(s js句) (string, error) {
	var b strings.Builder
	当前 := s
	for {
		条件 := 当前.条件
		真体 := 当前.体
		假体 := 当前.否则
		if 反 := js可反转(条件); 反 != nil {
			条件 = 反
			真体, 假体 = 假体, 真体
		}
		前半 := t.前置
		t.前置 = nil
		文, _, err := t.条件(条件)
		if err != nil {
			return "", err
		}
		条件前 := t.前置
		t.前置 = 前半
		for _, x := range 条件前 {
			b.WriteString(x)
		}
		if js只含返回(真体) {
			支文, err := t.js简单句组(真体)
			if err != nil {
				return "", err
			}
			b.WriteString("如果" + 文 + "，" + 支文 + "。\n")
			if len(假体) == 0 {
				return b.String(), nil
			}
			if len(假体) == 1 && 假体[0].类 == "如果" {
				当前 = 假体[0]
				continue
			}
			其余, err := t.句组(假体)
			if err != nil {
				return "", err
			}
			b.WriteString(其余)
			return b.String(), nil
		}
		真, err := t.js支(真体)
		if err != nil {
			return "", err
		}
		假, err := t.js支(假体)
		if err != nil {
			return "", err
		}
		b.WriteString("如果" + 文 + "，" + 真 + "；否则，" + 假 + "。\n")
		return b.String(), nil
	}
}

// js支 生成一个分支体（用「，」平铺的简单句）。
func (t *js转换) js支(体 []js句) (string, error) {
	if len(体) == 0 {
		return js占位 + "记为" + js占位, nil
	}
	if js需提升(体) {
		return t.js提升(体)
	}
	return t.js简单句组(体)
}

// js简单句组 把一组简单语句平铺成「，」分隔的片段。
func (t *js转换) js简单句组(体 []js句) (string, error) {
	var 段 []string
	for _, s := range 体 {
		文, err := t.句(s)
		if err != nil {
			return "", err
		}
		for _, 行 := range strings.Split(文, "\n") {
			行 = strings.TrimSpace(行)
			行 = strings.TrimSuffix(行, "。")
			if 行 == "" {
				continue
			}
			if strings.HasPrefix(行, "如果") || strings.HasPrefix(行, "循环") || strings.HasPrefix(行, "段结束") {
				return "", fmt.Errorf("第 %d 行：分支体里出现了容器段（%s）："+
					"Serica 的分支内只允许简单句（§1.9）", s.行, 行)
			}
			段 = append(段, 行)
		}
	}
	if len(段) == 0 {
		return js占位 + "记为" + js占位, nil
	}
	return strings.Join(段, "，"), nil
}

// js需提升 判断分支体是否含容器段（分支里不能再写条件句或循环，§1.6.1）。
func js需提升(体 []js句) bool {
	for _, s := range 体 {
		switch s.类 {
		case "如果", "循环", "对循环", "遍历", "函数":
			return true
		case "块":
			if js需提升(s.体) {
				return true
			}
		}
	}
	return false
}

// js提升 把一段语句搬进独立函数，返回调用句。
func (t *js转换) js提升(体 []js句) (string, error) {
	名 := t.占名("块" + 序号词[len(t.额外函数)%len(序号词)] + 序号词[(len(t.额外函数)/10)%len(序号词)])
	保深度 := t.循环深度
	保前置 := t.前置
	保函数 := t.当前
	t.循环深度 = 1
	t.前置 = nil
	for _, s := range 体 {
		if js含跳转(s, map[string]bool{"中断": true, "继续": true}) {
			return "", fmt.Errorf("第 %d 行：分支体里嵌套了循环/条件，需要提升成独立函数；"+
				"但块里有 break/continue，提升后会跳到错误的位置", s.行)
		}
		if js含跳转(s, map[string]bool{"返回": true}) {
			return "", fmt.Errorf("第 %d 行：分支体里嵌套了循环/条件，需要提升成独立函数；"+
				"但块里有 return，提升后返回的是提升出的函数", s.行)
		}
	}
	文, err := t.句组(体)
	if err != nil {
		return "", err
	}
	t.循环深度 = 保深度
	t.前置 = 保前置
	t.当前 = 保函数
	var b strings.Builder
	b.WriteString("函数：" + 名 + "，结果为空。\n")
	b.WriteString(文)
	b.WriteString("段结束。\n")
	t.额外函数 = append(t.额外函数, b.String())
	return 名 + "【】", nil
}

// js含跳转 递归检查语句树里有没有指定类别的语句。
func js含跳转(s js句, 类 map[string]bool) bool {
	if 类[s.类] {
		return true
	}
	for _, 子 := range s.体 {
		if js含跳转(子, 类) {
			return true
		}
	}
	for _, 子 := range s.否则 {
		if js含跳转(子, 类) {
			return true
		}
	}
	for _, 子 := range s.初始 {
		if js含跳转(子, 类) {
			return true
		}
	}
	for _, 子 := range s.更新 {
		if js含跳转(子, 类) {
			return true
		}
	}
	return false
}

// js含跳转列表 检查语句列表里有没有指定语句。
func js含跳转列表(体 []js句, 类 string) bool {
	for _, s := range 体 {
		if js含跳转(s, map[string]bool{类: true}) {
			return true
		}
	}
	return false
}

// 循环句 while：Serica 的「循环：只要…。」。
func (t *js转换) 循环句(s js句) (string, error) {
	if t.循环深度 >= 3 {
		// 超过 3 层容器段：把整个循环搬进独立函数（break/continue 跟着走，语义不变）
		return t.提升循环(s)
	}
	前半 := t.前置
	t.前置 = nil
	条件式 := s.条件
	if 条件式 == nil {
		条件式 = &js式{类: "真假", 行: s.行, 真: true}
	}
	文, _, err := t.条件(条件式)
	if err != nil {
		return "", err
	}
	重算 := t.前置
	t.前置 = 前半
	if len(重算) > 0 && js含跳转列表(s.体, "继续") {
		return "", fmt.Errorf("第 %d 行：循环条件里有复合运算（需要临时变量在段尾重算），"+
			"循环体又用了 continue——重算会被跳过。请把条件先算进一个变量", s.行)
	}
	var b strings.Builder
	for _, x := range 重算 {
		b.WriteString(x)
	}
	b.WriteString("循环：只要" + 文 + "。\n")
	t.循环深度++
	体, err := t.句组(s.体)
	t.循环深度--
	if err != nil {
		return "", err
	}
	b.WriteString(体)
	for _, x := range 重算 {
		b.WriteString(x)
	}
	b.WriteString("段结束。\n")
	return b.String(), nil
}

// 提升循环 把整个循环搬进独立函数。
func (t *js转换) 提升循环(s js句) (string, error) {
	名 := t.占名("轮" + 序号词[len(t.额外函数)%len(序号词)] + 序号词[(len(t.额外函数)/10)%len(序号词)])
	保深度 := t.循环深度
	保前置 := t.前置
	t.循环深度 = 1
	t.前置 = nil
	if js含跳转列表(s.体, "返回") {
		return "", fmt.Errorf("第 %d 行：循环嵌套超过 Serica 允许的 3 层容器段，"+
			"需要把整个循环提升成独立函数；但循环体里有 return，提升后返回的是提升出的函数", s.行)
	}
	// 在新函数里按「函数算一层」重新发射原语句：对循环/遍历 的脱糖逻辑照常生效。
	文, err := t.句(s)
	if err != nil {
		return "", err
	}
	t.循环深度 = 保深度
	t.前置 = 保前置
	var b strings.Builder
	b.WriteString("函数：" + 名 + "，结果为空。\n")
	b.WriteString(文)
	b.WriteString("段结束。\n")
	t.额外函数 = append(t.额外函数, b.String())
	return 名 + "【】。\n", nil
}

// 对循环句 for(init; cond; update) 脱糖成「初始化 + 循环 + 段尾更新」。
func (t *js转换) 对循环句(s js句) (string, error) {
	if t.循环深度 >= 3 {
		return t.提升循环(s)
	}
	初始, err := t.句组(s.初始)
	if err != nil {
		return "", err
	}
	if len(s.更新) == 0 {
		体 := js句{类: "循环", 行: s.行, 条件: s.条件, 体: s.体}
		文, err := t.循环句(体)
		if err != nil {
			return "", err
		}
		return 初始 + 文, nil
	}
	// 更新语句要放在循环体末尾；若循环体里有 continue，continue 会跳过它，
	// 所以改放循环体首部并用「首轮」标记跳过第一次——语义与 for 完全一致。
	保前置 := t.前置
	t.前置 = nil
	更新文, err := t.js简单句组(s.更新)
	if err != nil || len(t.前置) > 0 {
		t.前置 = 保前置
		if js含跳转列表(s.体, "继续") {
			return "", fmt.Errorf("第 %d 行：for 的更新语句需要临时变量，循环体又用了 continue；"+
				"请把更新改写成单个赋值语句", s.行)
		}
		t.前置 = nil
		体 := js句{类: "循环", 行: s.行, 条件: s.条件, 体: append(append([]js句{}, s.体...), s.更新...)}
		文, err := t.循环句(体)
		t.前置 = 保前置
		if err != nil {
			return "", err
		}
		return 初始 + 文, nil
	}
	t.前置 = 保前置
	if !js含跳转列表(s.体, "继续") {
		体 := js句{类: "循环", 行: s.行, 条件: s.条件, 体: append(append([]js句{}, s.体...), s.更新...)}
		文, err := t.循环句(体)
		if err != nil {
			return "", err
		}
		return 初始 + 文, nil
	}
	首 := t.临时变量("整数")
	头 := 首 + "记为1。\n"
	首支 := "如果" + 首 + "大于0，占位记为占位；否则，" + 更新文 + "。\n" + 首 + "记为0。\n"
	体 := js句{类: "循环", 行: s.行, 条件: s.条件, 体: s.体}
	文, err := t.循环句(体)
	if err != nil {
		return "", err
	}
	// 把「首支」插到循环体开头
	idx := strings.Index(文, "\n") // 「循环：只要…。」这一行之后
	if idx >= 0 {
		文 = 文[:idx+1] + 首支 + 文[idx+1:]
	}
	return 初始 + 头 + 文, nil
}

// 遍历句 for (x of 数组)：用下标循环取每一项。
func (t *js转换) 遍历句(s js句) (string, error) {
	if t.循环深度 >= 3 {
		return t.提升循环(s)
	}
	列文, 列类, err := t.式(s.迭代)
	if err != nil {
		return "", err
	}
	if 列类 != "列表〈整数〉" {
		return "", fmt.Errorf("第 %d 行：for...of 只能遍历整数数组（实得 %s）", s.行, 列类)
	}
	列名 := t.简单化(列文, "列表〈整数〉")
	下 := t.临时变量("整数")
	v := t.变量(t.作用域键(), s.名)
	if v.类型 == "" {
		v.类型 = "整数"
	}
	var b strings.Builder
	b.WriteString(下 + "记为0。\n")
	b.WriteString("循环：只要" + 下 + "小于" + 列名 + "的项数。\n")
	b.WriteString(v.Serica + "记为" + 列名 + "的第" + 下 + "加上1项。\n")
	// 下标自增放在取值之后、循环体之前：continue 跳到段尾时会重新判条件，
	// 下标已经推进过，不会原地死循环。
	b.WriteString(下 + "记为" + 下 + "加上1。\n")
	t.循环深度++
	体, err := t.句组(s.体)
	t.循环深度--
	if err != nil {
		return "", err
	}
	b.WriteString(体)
	b.WriteString("段结束。\n")
	return b.String(), nil
}

// js可反转 只在「条件本身带否定」时做结构化对调：
// 纯比较保持原样（对调会把 else-if 链摊平成嵌套，反而丢失守卫句形态）。
func js可反转(e *js式) *js式 {
	if e == nil {
		return nil
	}
	if e.类 == "一元" && e.文 == "!" {
		return js取反(e)
	}
	if e.类 == "二元" && (e.文 == "==" || e.文 == "===" || e.文 == "!=" || e.文 == "!==") {
		if e.右 != nil && e.右.类 == "真假" {
			return js取反(e)
		}
		if e.左 != nil && e.左.类 == "真假" {
			return js取反(e)
		}
	}
	return nil
}

// js取反 结构化求逻辑非：只处理能安全对调的形态（!X、比较、并且/或者、与真假常量比较）。
func js取反(e *js式) *js式 {
	if e == nil {
		return nil
	}
	if e.类 == "一元" && e.文 == "!" {
		return e.左
	}
	if e.类 == "二元" {
		// x === true / x !== false 之类：直接取 x 本身的对调
		switch e.文 {
		case "==", "===":
			if e.右 != nil && e.右.类 == "真假" {
				if e.右.真 {
					return e.左
				}
				return &js式{类: "一元", 行: e.行, 文: "!", 左: e.左}
			}
			if e.左 != nil && e.左.类 == "真假" {
				if e.左.真 {
					return e.右
				}
				return &js式{类: "一元", 行: e.行, 文: "!", 左: e.右}
			}
			return &js式{类: "二元", 行: e.行, 文: "!=", 左: e.左, 右: e.右}
		case "!=", "!==":
			if e.右 != nil && e.右.类 == "真假" {
				if e.右.真 {
					return &js式{类: "一元", 行: e.行, 文: "!", 左: e.左}
				}
				return e.左
			}
			return &js式{类: "二元", 行: e.行, 文: "==", 左: e.左, 右: e.右}
		case "<":
			return &js式{类: "二元", 行: e.行, 文: ">=", 左: e.左, 右: e.右}
		case ">=":
			return &js式{类: "二元", 行: e.行, 文: "<", 左: e.左, 右: e.右}
		case ">":
			return &js式{类: "二元", 行: e.行, 文: "<=", 左: e.左, 右: e.右}
		case "<=":
			return &js式{类: "二元", 行: e.行, 文: ">", 左: e.左, 右: e.右}
		case "&&":
			左, 右 := js取反(e.左), js取反(e.右)
			if 左 != nil && 右 != nil {
				return &js式{类: "二元", 行: e.行, 文: "||", 左: 左, 右: 右}
			}
		case "||":
			左, 右 := js取反(e.左), js取反(e.右)
			if 左 != nil && 右 != nil {
				return &js式{类: "二元", 行: e.行, 文: "&&", 左: 左, 右: 右}
			}
		}
	}
	return nil
}

// ============================ 辅助函数库 ============================

// js辅助顺序 辅助函数的固定输出顺序（保证产物可复现）。
var js辅助顺序 = []string{
	"显隐", "取非", "逻辑文", "数转文", "列文",
	"落整", "抬整", "就近整", "绝值整", "绝值小", "数字值", "解析整",
}

// 辅助函数 按需返回要补进程序的 Serica 辅助函数文本。
func (t *js转换) 辅助函数(名 string) string {
	if 名 == "零点" {
		t.具名("零点", "小数")
		t.需辅助["零点"] = true
		return ""
	}
	if t.说明[名] != "" {
		return t.说明[名]
	}
	var 文 string
	switch 名 {
	case "显隐":
		// Rust 后端读篇级布尔变量做条件时不加 env. 前缀（if 甲 { 而不是 if env.甲 {），
		// 过一层函数调用即可绕开；语义是恒等。
		文 = `函数：显隐，参数为显隐值〈真假〉，结果为真假。
返回显隐值。
段结束。
`
	case "取非":
		文 = `函数：取非，参数为取非值〈真假〉，结果为真假。
如果取非值，返回假；否则，返回真。
段结束。
`
	case "逻辑文":
		文 = `函数：逻辑文，参数为逻辑值〈真假〉，结果为文本。
如果逻辑值，返回「true」；否则，返回「false」。
段结束。
`
	case "数转文":
		// JS 的 Number→string 是「能唯一还原该 double 的最短十进制」。
		// 这里穷举位数 n=1..限：把整个值放大 10^n 取整，再除回去与原文比较，
		// 第一个能原样还原的 n 就是最短位数（四目标逐字节一致，不依赖 %g/%f）。
		文 = `函数：数转文，参数为数文入〈小数〉，结果为文本。
数文整记为转换〈整数〉【数文入】。
数文回记为转换〈小数〉【数文整】。
如果数文回等于数文入，返回文本化【数文整】；否则，占位记为占位。
数文符记为「」。
数文绝记为数文入。
如果数文入小于零点，数文符记为「-」；否则，占位记为占位。
如果数文入小于零点，数文绝记为零点减去数文入；否则，占位记为占位。
数文整记为转换〈整数〉【数文绝】。
数文零记为转换〈小数〉【数文整】。
数文余记为数文绝减去数文零。
数文长记为1。
数文止记为数文整。
循环：只要数文止不小于10。
数文止记为数文止除以10。
数文长记为数文长加上1。
段结束。
数文限记为17。
如果数文整大于0，数文限记为17减去数文长；否则，占位记为占位。
数文次记为1。
数文倍记为10。
数文倍小记为10.0。
数文成记为0。
数文位记为0。
数文位次记为15。
数文定倍记为1000000000000000。
数文定倍小记为1000000000000000.0。
循环：只要数文次不大于数文限。
数文放记为数文余乘以数文倍小加上0.5。
数文试记为转换〈整数〉【数文放】。
如果数文试小于数文倍，数文试值记为数文零加上转换〈小数〉【数文试】除以数文倍小；否则，数文试值记为数文零减去1.0。
如果数文试值等于数文绝，数文成记为1，数文位记为数文试，数文位次记为数文次，数文定倍记为数文倍，数文定倍小记为数文倍小，停止循环；否则，占位记为占位。
数文次记为数文次加上1。
数文倍记为数文倍乘以10。
数文倍小记为数文倍小乘以10.0。
段结束。
如果数文成大于0，占位记为占位；否则，数文位记为0，数文位次记为15。
数文原记为数文位。
数文优记为数文原。
数文优值记为数文零加上转换〈小数〉【数文优】除以数文定倍小。
数文距记为数文绝减去数文优值。
如果数文距小于零点，数文距记为数文零减去数文距；否则，占位记为占位。
数文邻记为数文原减去1。
数文邻值记为数文零加上转换〈小数〉【数文邻】除以数文定倍小。
数文邻距记为数文绝减去数文邻值。
如果数文邻距小于零点，数文邻距记为数文零减去数文邻距；否则，占位记为占位。
如果数文邻值等于数文绝并且数文邻距小于数文距，数文优记为数文邻，数文距记为数文邻距；否则，占位记为占位。
数文邻记为数文原加上1。
数文邻值记为数文零加上转换〈小数〉【数文邻】除以数文定倍小。
数文邻距记为数文绝减去数文邻值。
如果数文邻距小于零点，数文邻距记为数文零减去数文邻距；否则，占位记为占位。
如果数文邻值等于数文绝并且数文邻距小于数文距，数文优记为数文邻，数文距记为数文邻距；否则，占位记为占位。
数文位记为数文优。
数文小部记为文本化【数文位】。
数文差记为数文位次减去数文小部的字数。
循环：只要数文差大于0。
数文小部记为「0」连接数文小部。
数文差记为数文差减去1。
段结束。
循环：只要数文小部的字数大于1。
数文末记为数文小部的字数。
数文末字记为截取【数文小部、数文末、数文末加上1】。
如果数文末字等于「0」，数文小部记为截取【数文小部、1、数文末】；否则，停止循环。
段结束。
返回数文符连接文本化【数文整】连接「.」连接数文小部。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"数文整", "整数"}, {"数文回", "小数"}, {"数文符", "文本"}, {"数文绝", "小数"},
			{"数文零", "小数"},
			{"数文次", "整数"}, {"数文倍", "整数"}, {"数文倍小", "小数"}, {"数文位", "整数"},
			{"数文位次", "整数"}, {"数文成", "整数"}, {"数文放", "小数"}, {"数文试", "整数"},
			{"数文试值", "小数"}, {"数文小部", "文本"}, {"数文差", "整数"}, {"数文末", "整数"},
			{"数文末字", "文本"}, {"数文长", "整数"}, {"数文止", "整数"}, {"数文限", "整数"},
			{"数文定倍", "整数"}, {"数文原", "整数"}, {"数文优", "整数"}, {"数文优值", "小数"},
			{"数文距", "小数"}, {"数文邻", "整数"}, {"数文邻值", "小数"}, {"数文邻距", "小数"},
			{"数文定倍小", "小数"},
		} {
			t.具名(d.名, d.型)
		}
		t.辅助函数("零点")
	case "列文":
		文 = `函数：列文，参数为列文入〈列表〈整数〉〉，结果为文本。
列文出记为「」。
列文次记为1。
循环：只要列文次不大于列文入的项数。
如果列文次大于1，列文出记为列文出连接「, 」；否则，占位记为占位。
列文出记为列文出连接文本化【列文入的第列文次项】。
列文次记为列文次加上1。
段结束。
如果列文入的项数大于0，返回「[ 」连接列文出连接「 ]」；否则，返回「[]」。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"列文出", "文本"}, {"列文次", "整数"},
		} {
			t.具名(d.名, d.型)
		}
	case "落整":
		文 = `函数：落整，参数为落整入〈小数〉，结果为整数。
落整本记为转换〈整数〉【落整入】。
落整回记为转换〈小数〉【落整本】。
如果落整回大于落整入，返回落整本减去1；否则，返回落整本。
段结束。
`
		t.具名("落整本", "整数")
		t.具名("落整回", "小数")
	case "抬整":
		文 = `函数：抬整，参数为抬整入〈小数〉，结果为整数。
抬整本记为转换〈整数〉【抬整入】。
抬整回记为转换〈小数〉【抬整本】。
如果抬整回小于抬整入，返回抬整本加上1；否则，返回抬整本。
段结束。
`
		t.具名("抬整本", "整数")
		t.具名("抬整回", "小数")
	case "就近整":
		文 = `函数：就近整，参数为就近入〈小数〉，结果为整数。
就近加记为就近入加上0.5。
返回落整【就近加】。
段结束。
`
		t.具名("就近加", "小数")
		t.辅助函数("落整")
	case "绝值整":
		文 = `函数：绝值整，参数为绝整入〈整数〉，结果为整数。
如果绝整入小于0，返回0减去绝整入；否则，返回绝整入。
段结束。
`
	case "绝值小":
		文 = `函数：绝值小，参数为绝小入〈小数〉，结果为小数。
如果绝小入小于零点，返回零点减去绝小入；否则，返回绝小入。
段结束。
`
		t.辅助函数("零点")
	case "数字值":
		文 = `函数：数字值，参数为数位入〈文本〉，结果为整数。
如果数位入等于「0」，返回0；否则，占位记为占位。
如果数位入等于「1」，返回1；否则，占位记为占位。
如果数位入等于「2」，返回2；否则，占位记为占位。
如果数位入等于「3」，返回3；否则，占位记为占位。
如果数位入等于「4」，返回4；否则，占位记为占位。
如果数位入等于「5」，返回5；否则，占位记为占位。
如果数位入等于「6」，返回6；否则，占位记为占位。
如果数位入等于「7」，返回7；否则，占位记为占位。
如果数位入等于「8」，返回8；否则，占位记为占位。
如果数位入等于「9」，返回9；否则，占位记为占位。
返回0减去1。
段结束。
`
	case "解析整":
		文 = `函数：解析整，参数为解析入〈文本〉，结果为整数。
解析出记为0。
解析次记为1。
解析符记为1。
解析长记为解析入的字数。
解析字记为「」。
如果解析长大于0，解析字记为截取【解析入、1、2】；否则，占位记为占位。
如果解析字等于「-」，解析符记为0减去1，解析次记为2；否则，占位记为占位。
循环：只要解析次不大于解析长。
解析字记为截取【解析入、解析次、解析次加上1】。
解析数记为数字值【解析字】。
如果解析数小于0，停止循环；否则，占位记为占位。
解析出记为解析出乘以10加上解析数。
解析次记为解析次加上1。
段结束。
返回解析出乘以解析符。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"解析出", "整数"}, {"解析次", "整数"}, {"解析符", "整数"},
			{"解析长", "整数"}, {"解析字", "文本"}, {"解析数", "整数"},
		} {
			t.具名(d.名, d.型)
		}
		t.辅助函数("数字值")
	default:
		return ""
	}
	t.说明[名] = 文
	t.需辅助[名] = true
	return 文
}

// 清空片段 生成把列表删空的循环。Serica 的列表是值类型（§1.8.2.1），
// 通过函数传参会传副本，所以只能在原地用 删除 逐项删。
func (t *js转换) 清空片段(名 string) string {
	return "循环：只要" + 名 + "的项数大于0。\n删除【" + 名 + "、" + 名 + "的项数】。\n段结束。\n"
}
