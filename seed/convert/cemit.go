// C 前端的发射器：把 C 语法树翻成 Serica 源码（T-M7-02）。
package convert

import (
	"fmt"
	"strings"
)

const c占位名 = "占位"
const c输出变量 = "输出值"

// c变量 一个 C 变量在 Serica 侧的落地形态（一律是篇级全局）。
type c变量 struct {
	键      string
	C名     string
	Serica string
	类型     string // 整数 / 小数 / 文本 / 真假 / 列表〈整数〉
	是数组    bool
	维      []int
}

type c参数项 struct {
	C名     string
	Serica string
	类型     string
}

type c函数项 struct {
	C名     string
	Serica string
	返回     string // 整数 / 小数 / 文本 / 空
	参数     []c参数项
	体      []*c句
	行      int
	是主     bool
	已发射    bool
}

type c转换 struct {
	程序   *c程序
	已用名  map[string]bool
	变量表  map[string]*c变量
	变量序  []*c变量
	函数表  map[string]*c函数项
	前置   []string // 待补到正文前的临时语句
	额外函数 []string
	初值文  []string // 全局变量初始化（写进「规则」段开头）
	当前   *c函数项
	循环深度 int
	说明   map[string]string
	文件名  string
	需辅助  map[string]bool
	临时数  int
	固定名表 map[string]string // 记录名/字段名：同一个原名必须始终映射到同一个 Serica 名
}

// ============================ 名字与变量 ============================

// 占名 分配一个唯一且不含词表词的 Serica 名字。
func (t *c转换) 占名(候选 string) string {
	if 候选 == "" {
		候选 = "无名"
	}
	名 := 安全名(候选, t.已用名)
	t.已用名[名] = true
	return 名
}

// 变量 取得（或登记）一个 C 变量对应的全局变量。
func (t *c转换) 变量(键, c名, 类型 string, 是数组 bool, 维 []int) *c变量 {
	if v, ok := t.变量表[键]; ok {
		return v
	}
	v := &c变量{键: 键, C名: c名, 类型: 类型, 是数组: 是数组, 维: 维}
	if 是数组 {
		v.类型 = "列表〈整数〉"
	}
	v.Serica = t.占名(汉字化(键))
	t.变量表[键] = v
	t.变量序 = append(t.变量序, v)
	return v
}

// 查变量 按键找变量；找不到时按调用点报错。
func (t *c转换) 查变量(键 string) *c变量 {
	return t.变量表[键]
}

// 找变量 按 C 名找变量：先找当前函数的局部变量，再找篇级全局变量。
func (t *c转换) 找变量(名 string) *c变量 {
	if v := t.变量表[t.局部键(名)]; v != nil {
		return v
	}
	return t.变量表[全局键(名)]
}

// 全局键 / 局部键
func 全局键(名 string) string { return "全" + 名 }
func (t *c转换) 局部键(名 string) string {
	if t.当前 == nil {
		return "全" + 名
	}
	return t.当前.Serica + "_" + 名
}

// 新临时名 生成唯一的临时变量名（标识符里不许出现数字，用干支后缀）。
func (t *c转换) 新临时名() string {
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
func (t *c转换) 临时变量(类型 string) string {
	名 := t.新临时名()
	t.变量序 = append(t.变量序, &c变量{键: 名, C名: 名, Serica: 名, 类型: 类型})
	return 名
}

// 记临时 把中间式记进临时全局变量，返回变量名。
func (t *c转换) 记临时(式, 类型 string) string {
	名 := t.临时变量(类型)
	t.前置 = append(t.前置, 名+"记为"+式+"。\n")
	return 名
}

// 简单化 强制转换的实参必须是已声明的简单标识符：
// 三地址层不给 bin 指令的结果名登记类型，转换〈T〉【复杂式】会被渲染器当成
// 同类型直通（Go/Rust 于是生成类型不匹配的代码）。
func (t *c转换) 简单化(式, 类型 string) string {
	if 是简单标识符(式) {
		return 式
	}
	return t.记临时(式, 类型)
}

// 收 把前置临时语句拼到正文前面。
func (t *c转换) 收(正文 string) string {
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

// ============================ 辅助函数库 ============================

// 辅助函数 返回需要补进程序的 Serica 辅助函数（按需生成），以及它们占用的全局名。
func (t *c转换) 辅助函数(名 string) string {
	if t.说明[名] != "" {
		return t.说明[名]
	}
	var 文 string
	switch 名 {
	case "定点":
		文 = `函数：定点，参数为定点原值〈小数〉、定点位数〈整数〉，结果为文本。
定点符号记为「」。
定点绝值记为定点原值。
如果定点原值小于零点，定点符号记为「-」；否则，占位记为占位。
如果定点原值小于零点，定点绝值记为零点减去定点原值；否则，占位记为占位。
定点倍数记为1。
定点次记为0。
循环：只要定点次小于定点位数。
定点倍数记为定点倍数乘以10。
定点次记为定点次加上1。
段结束。
定点倍小记为转换〈小数〉【定点倍数】。
定点舍入记为定点绝值乘以定点倍小加上半点。
定点放大记为转换〈整数〉【定点舍入】。
定点整部记为定点放大除以定点倍数。
定点余部记为定点放大取余定点倍数。
定点小部记为文本化【定点余部】。
循环：只要定点小部的字数小于定点位数。
定点小部记为「0」连接定点小部。
段结束。
如果定点位数等于0，返回定点符号连接文本化【定点整部】；否则，占位记为占位。
返回定点符号连接文本化【定点整部】连接「.」连接定点小部。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"定点符号", "文本"}, {"定点绝值", "小数"}, {"定点倍数", "整数"},
			{"定点次", "整数"}, {"定点倍小", "小数"}, {"定点舍入", "小数"},
			{"定点放大", "整数"}, {"定点整部", "整数"}, {"定点余部", "整数"},
			{"定点小部", "文本"},
		} {
			t.临时变量具名(d.名, d.型)
		}
		t.需要零点()
	case "补宽":
		文 = `函数：补宽，参数为补宽原文〈文本〉、补宽宽度〈整数〉，结果为文本。
补宽果记为「」。
补宽次记为0。
循环：只要补宽次小于补宽宽度减去补宽原文的字数。
补宽果记为补宽果连接「 」。
补宽次记为补宽次加上1。
段结束。
返回补宽果连接补宽原文。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"补宽果", "文本"}, {"补宽次", "整数"},
		} {
			t.临时变量具名(d.名, d.型)
		}
	case "补零":
		文 = `函数：补零，参数为补零原文〈文本〉、补零宽度〈整数〉，结果为文本。
补零符号记为「」。
补零体记为补零原文。
补零体长记为补零原文的字数。
如果补零体长大于0，补零符号记为截取【补零原文、1、2】；否则，占位记为占位。
如果补零符号等于「-」，补零体记为截取【补零原文、2、补零体长加上1】；否则，补零符号记为「」。
补零果记为「」。
补零次记为0。
循环：只要补零体长加上补零次小于补零宽度。
补零果记为补零果连接「0」。
补零次记为补零次加上1。
段结束。
返回补零符号连接补零果连接补零体。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"补零符号", "文本"}, {"补零体", "文本"}, {"补零体长", "整数"},
			{"补零果", "文本"}, {"补零次", "整数"},
		} {
			t.临时变量具名(d.名, d.型)
		}
	case "补右":
		文 = `函数：补右，参数为补右原文〈文本〉、补右宽度〈整数〉，结果为文本。
补右果记为补右原文。
补右次记为0。
循环：只要补右次小于补右宽度减去补右原文的字数。
补右果记为补右果连接「 」。
补右次记为补右次加上1。
段结束。
返回补右果。
段结束。
`
		for _, d := range []struct{ 名, 型 string }{
			{"补右果", "文本"}, {"补右次", "整数"},
		} {
			t.临时变量具名(d.名, d.型)
		}
	default:
		return ""
	}
	t.说明[名] = 文
	t.需辅助[名] = true
	return 文
}

// 临时变量具名 登记一个固定名字的全局变量（辅助函数用）。
func (t *c转换) 临时变量具名(名, 类型 string) {
	if _, ok := t.变量表[名]; ok {
		return
	}
	t.已用名[名] = true
	t.变量表[名] = &c变量{键: 名, C名: 名, Serica: 名, 类型: 类型}
	t.变量序 = append(t.变量序, t.变量表[名])
}

func (t *c转换) 需要零点() {
	t.临时变量具名("零点", "小数")
	t.临时变量具名("半点", "小数")
	t.需辅助["零点"] = true
}

// ============================ 主流程 ============================

// 转换 把 C 程序翻成完整 Serica 源码。
func (t *c转换) 转换() (string, error) {
	if len(t.程序.函数) == 0 {
		return "", fmt.Errorf("C 程序里没有函数定义")
	}
	for _, f := range t.程序.函数 {
		if _, ok := t.函数表[f.名]; ok {
			return "", fmt.Errorf("第 %d 行：函数 %s 重复定义", f.行, f.名)
		}
		t.函数表[f.名] = t.登记函数(f)
	}
	if err := t.查递归(); err != nil {
		return "", err
	}
	t.临时变量具名(c占位名, "真假")
	t.临时变量具名(c输出变量, "文本")
	t.临时变量具名("换行符", "文本")
	for i := range t.程序.全局 {
		if err := t.全局声明(&t.程序.全局[i]); err != nil {
			return "", err
		}
	}

	var 函数文 []string
	for _, f := range t.程序.函数 {
		if f.名 == "main" {
			continue
		}
		文, err := t.发射函数(t.函数表[f.名])
		if err != nil {
			return "", err
		}
		函数文 = append(函数文, 文)
	}

	主 := t.函数表["main"]
	if 主 == nil {
		return "", fmt.Errorf("C 程序里没有 main 函数（转换结果的「规则」段由 main 充任）")
	}
	if len(主.参数) > 0 {
		return "", fmt.Errorf("第 %d 行：不支持带参数的 main（argc/argv 未覆盖）", 主.行)
	}
	主.是主 = true
	t.当前 = 主
	t.循环深度 = 1 // 「规则」段占一层
	主体, err := t.句组(主.体)
	if err != nil {
		return "", err
	}
	t.当前 = nil

	// 收尾：Serica 的「输出：」段会自动补一个换行，若缓冲末尾本来就是换行，
	// 就去掉一个，保证与原 C 程序逐字节一致。
	t.临时变量具名("收尾长", "整数")
	t.临时变量具名("收尾末", "文本")
	尾 := "收尾长记为输出值的字数。\n" +
		"收尾末记为「」。\n" +
		"如果收尾长大于0，收尾末记为截取【输出值、收尾长、收尾长加上1】；否则，占位记为占位。\n" +
		"如果收尾末等于换行符，输出值记为截取【输出值、1、收尾长】；否则，占位记为占位。\n"

	var b strings.Builder
	b.WriteString("《转换结果》\n\n")
	// 记录段要排在设定段之前（段序表 §1.3：记录/枚举/联合 是第 4 段，设定是第 6 段）
	for _, 记 := range t.程序.记录 {
		b.WriteString(t.发射记录(记))
		b.WriteString("\n")
	}
	var 段 []string
	for _, v := range t.变量序 {
		段 = append(段, v.Serica+"〈"+v.类型+"〉")
	}
	b.WriteString("设定：" + strings.Join(段, "、") + "。\n\n")

	for _, 名 := range []string{"定点", "补宽", "补零", "补右"} {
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
	if t.需辅助["零点"] {
		b.WriteString("零点记为0.0。\n")
		b.WriteString("半点记为0.5。\n")
	}
	for _, 文 := range t.初值文 {
		b.WriteString(文)
	}
	b.WriteString(主体)
	b.WriteString(尾)
	b.WriteString("段结束。\n\n")
	b.WriteString("输出：" + c输出变量 + "。\n")
	return b.String(), nil
}

// 登记函数 分配函数与其形参的 Serica 名字。
func (t *c转换) 登记函数(f *c函数) *c函数项 {
	项 := &c函数项{C名: f.名, 返回: f.返回, 体: f.体, 行: f.行}
	项.Serica = t.占名(汉字化(f.名))
	for _, p := range f.参数 {
		if p.名 == "" {
			continue
		}
		参 := c参数项{C名: p.名, 类型: p.类型}
		参.Serica = t.占名(项.Serica + 汉字化(p.名) + "参")
		项.参数 = append(项.参数, 参)
	}
	return 项
}

// 查递归 C 函数递归时，Serica 侧的局部变量（已是篇级全局）会被各层调用互相覆盖，
// 结果不确定，所以转换阶段直接明确报错。
func (t *c转换) 查递归() error {
	状态 := map[string]int{} // 0 未访问 / 1 访问中 / 2 已完成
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
			if err := t.扫调用(项.体, func(被 string) error {
				if _, ok := t.函数表[被]; ok {
					return 走(被, append(链, 名))
				}
				return nil
			}); err != nil {
				return err
			}
		}
		状态[名] = 2
		return nil
	}
	for _, f := range t.程序.函数 {
		if err := 走(f.名, nil); err != nil {
			return err
		}
	}
	return nil
}

// 扫调用 遍历语句树，回调其中的函数调用名。
func (t *c转换) 扫调用(体 []*c句, 回调 func(string) error) error {
	var 扫式 func(e *c式) error
	扫式 = func(e *c式) error {
		if e == nil {
			return nil
		}
		if e.类 == "调用" {
			if err := 回调(e.名); err != nil {
				return err
			}
		}
		for _, 子 := range []*c式{e.左, e.右, e.三} {
			if err := 扫式(子); err != nil {
				return err
			}
		}
		for _, 子 := range e.参 {
			if err := 扫式(子); err != nil {
				return err
			}
		}
		return nil
	}
	var 扫句 func(s *c句) error
	扫句 = func(s *c句) error {
		if s == nil {
			return nil
		}
		if err := 扫式(s.式); err != nil {
			return err
		}
		if err := 扫式(s.条件); err != nil {
			return err
		}
		if s.声明类 != nil {
			for _, 项 := range s.声明类.项 {
				if err := 扫式(项.初值); err != nil {
					return err
				}
				for _, x := range 项.数组初值 {
					if err := 扫式(x); err != nil {
						return err
					}
				}
			}
		}
		for _, 子 := range s.体 {
			if err := 扫句(子); err != nil {
				return err
			}
		}
		for _, 子 := range s.否则 {
			if err := 扫句(子); err != nil {
				return err
			}
		}
		return nil
	}
	for _, s := range 体 {
		if err := 扫句(s); err != nil {
			return err
		}
	}
	return nil
}

// ============================ 顶层声明 ============================

// 全局声明 登记全局变量并生成初始化语句（写进「规则」段开头）。
func (t *c转换) 全局声明(d *c声明) error {
	for _, 项 := range d.项 {
		v := t.变量(全局键(项.名), 项.名, t.字段类型(d.基), len(项.维) > 0, 项.维)
		文, err := t.初始化(v, d.基, 项)
		if err != nil {
			return err
		}
		t.初值文 = append(t.初值文, 文...)
	}
	return nil
}

// 初始化 生成变量初始化语句（数组走「清空 + 追加」，标量走赋值）。
func (t *c转换) 初始化(v *c变量, 基 string, 项 c声明项) ([]string, error) {
	var 出 []string
	if v.是数组 {
		总 := 1
		for _, n := range 项.维 {
			if n <= 0 {
				return nil, fmt.Errorf("第 %d 行：数组 %s 的长度必须是非零整数常量", 项.行, 项.名)
			}
			总 *= n
		}
		if 基 == "文本" {
			return nil, fmt.Errorf("第 %d 行：不支持 char 数组（文本缓冲区需要可变下标写入）；"+
				"请改用 char* 指向文本字面量", 项.行)
		}
		if 基 == "小数" || 基 == "真假" {
			return nil, fmt.Errorf("第 %d 行：只支持整数数组（Serica 的列表元素是 64 位整数，%s 数组未覆盖）", 项.行, 基)
		}
		出 = append(出, "循环：只要"+v.Serica+"的项数大于0。\n删除【"+v.Serica+"、1】。\n段结束。\n")
		for i := 0; i < 总; i++ {
			值 := "0"
			if 项.有数组初值 && i < len(项.数组初值) {
				文, _, err := t.式(项.数组初值[i])
				if err != nil {
					return nil, err
				}
				if !是简单标识符(文) || 文 == "" {
					文 = t.记临时(文, "整数")
				}
				值 = 文
			}
			出 = append(出, "追加【"+v.Serica+"、"+值+"】。\n")
		}
		return 出, nil
	}
	if 项.有文本初值 {
		段 := t.文本片段(项.文本初值)
		出 = append(出, v.Serica+"记为"+strings.Join(段, "连接")+"。\n")
		return 出, nil
	}
	if !项.有初值 {
		return 出, nil
	}
	文, 类, err := t.式(项.初值)
	if err != nil {
		return nil, err
	}
	文, err = t.转到(文, 类, v.类型, 项.行)
	if err != nil {
		return nil, err
	}
	出 = append(出, v.Serica+"记为"+文+"。\n")
	return 出, nil
}

// 转到 把表达式的值从源类型转成目标类型。
func (t *c转换) 转到(文, 源, 目标 string, 行 int) (string, error) {
	if 源 == 目标 {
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

// ============================ 语句 ============================

func (t *c转换) 句组(体 []*c句) (string, error) {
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

func (t *c转换) 句(s *c句) (string, error) {
	switch s.类 {
	case "空":
		return "", nil
	case "块":
		return t.句组(s.体)
	case "声明":
		return t.声明句(s)
	case "表达式":
		return t.表达式句(s)
	case "如果":
		return t.如果句(s)
	case "匹配":
		return t.匹配句(s)
	case "循环":
		return t.循环句(s)
	case "做":
		return t.做句(s)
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

// 声明句 局部声明：变量已是全局，这里只生成初始化。
func (t *c转换) 声明句(s *c句) (string, error) {
	d := s.声明类
	var 出 []string
	for _, 项 := range d.项 {
		v := t.变量(t.局部键(项.名), 项.名, t.字段类型(d.基), len(项.维) > 0, 项.维)
		文, err := t.初始化(v, d.基, 项)
		if err != nil {
			return "", err
		}
		出 = append(出, 文...)
	}
	return t.收(strings.Join(出, "")), nil
}

// 表达式句 表达式当语句：赋值、自增、函数调用、printf。
func (t *c转换) 表达式句(s *c句) (string, error) {
	e := s.式
	switch e.类 {
	case "调用":
		return t.调用句(e)
	case "赋值":
		return t.赋值句(e)
	case "后缀", "一元":
		if e.算 == "++" || e.算 == "--" {
			if e.左.类 != "名" {
				return "", fmt.Errorf("第 %d 行：++/-- 只支持简单变量", e.行)
			}
			名, err := t.左值(e.左)
			if err != nil {
				return "", err
			}
			符 := "加上"
			if e.算 == "--" {
				符 = "减去"
			}
			return t.收(名 + "记为" + 名 + 符 + "1。"), nil
		}
		return t.收(""), nil
	case "逗号":
		左, err := t.表达式句(&c句{类: "表达式", 行: e.行, 式: e.左})
		if err != nil {
			return "", err
		}
		右, err := t.表达式句(&c句{类: "表达式", 行: e.行, 式: e.右})
		if err != nil {
			return "", err
		}
		return 左 + 右, nil
	}
	// 纯值表达式（无副作用）：计算出来丢掉即可，不生成语句。
	if _, _, err := t.式(e); err != nil {
		return "", err
	}
	return t.收(""), nil
}

// 左值 取一个可赋值的名字（变量或数组元素）。
func (t *c转换) 左值(e *c式) (string, error) {
	switch e.类 {
	case "名":
		if v := t.找变量(e.名); v != nil {
			if v.是数组 {
				return "", fmt.Errorf("第 %d 行：不能整体给数组 %s 赋值", e.行, e.名)
			}
			return v.Serica, nil
		}
		return "", fmt.Errorf("第 %d 行：未声明的变量 %s", e.行, e.名)
	case "下标":
		文, err := t.下标名(e)
		if err != nil {
			return "", err
		}
		return 文, nil
	case "成员":
		// 记录字段赋值：`s.a = 1;` → `s的a记为1。`（§1.8.3）
		文, _, err := t.式(e)
		if err != nil {
			return "", err
		}
		return 文, nil
	}
	return "", fmt.Errorf("第 %d 行：赋值目标必须是变量、数组元素或记录字段", e.行)
}

func (t *c转换) 赋值句(e *c式) (string, error) {
	左, err := t.左值(e.左)
	if err != nil {
		return "", err
	}
	if e.算 == "=" {
		文, 类, err := t.式(e.右)
		if err != nil {
			return "", err
		}
		目 := ""
		switch e.左.类 {
		case "名":
			目 = t.找变量(e.左.名).类型
		case "下标":
			目 = t.数组元素类型(e.左)
		}
		if 目 != "" {
			文, err = t.转到(文, 类, 目, e.行)
			if err != nil {
				return "", err
			}
		}
		return t.收(左 + "记为" + 文 + "。"), nil
	}
	算 := map[string]string{
		"+=": "加上", "-=": "减去", "*=": "乘以", "/=": "除以", "%=": "取余",
		"<<=": "左移", ">>=": "右移",
	}[e.算]
	if 算 == "" {
		return "", fmt.Errorf("第 %d 行：不支持复合赋值「%s」（按位运算在 llvm-ir 后端不一致）", e.行, e.算)
	}
	右, _, err := t.式(e.右)
	if err != nil {
		return "", err
	}
	右 = t.简单化(右, "整数")
	// 复合赋值展开成「左 记为 左 算 右。」；下标里的临时变量只算一次，重复求值安全
	return t.收(左 + "记为" + 左 + 算 + 右 + "。"), nil
}

// 数组元素类型 数组元素在 Serica 侧一律是 整数。
func (t *c转换) 数组元素类型(e *c式) string { return "整数" }

func (t *c转换) 返回句(s *c句) (string, error) {
	if t.当前 == nil {
		return "", fmt.Errorf("第 %d 行：return 出现在函数之外", s.行)
	}
	if t.当前.是主 {
		// main 的 return 只表示「程序到此结束」；Serica 的「规则」段没有返回值，
		// 这里直接省掉（程序末尾的 return 0 因此完全消失）。
		return t.收(""), nil
	}
	if s.式 == nil {
		if t.当前.返回 != "空" {
			return "", fmt.Errorf("第 %d 行：函数 %s 需要返回值", s.行, t.当前.C名)
		}
		return t.收("返回。"), nil
	}
	文, 类, err := t.式(s.式)
	if err != nil {
		return "", err
	}
	if t.当前.返回 == "空" {
		return "", fmt.Errorf("第 %d 行：函数 %s 的返回类型是 void，但 return 带了值", s.行, t.当前.C名)
	}
	文, err = t.转到(文, 类, t.当前.返回, s.行)
	if err != nil {
		return "", err
	}
	return t.收("返回" + 文 + "。"), nil
}

// 只含返回 判断分支体是否只由 return 组成（Serica 的守卫句允许省略「否则」，§1.6 句式 3）。
func 只含返回(体 []*c句) bool {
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
// 「如果 C 返回X 否则 …」这种守卫形态会被摊平成顺序语句：
// Serica 允许「如果…，返回…。」不带「否则」，于是 else-if 链可以逐条落成守卫句，
// 既不需要提升函数，也不会丢掉外层函数的 return。
// 发射记录 生成 `记录：S。` + 每个成员一条 `<名>〈<类型>〉。`（§1.8.3）。
func (t *c转换) 发射记录(记 *c记录) string {
	var b strings.Builder
	b.WriteString("记录：" + t.固定名(记.名) + "。\n")
	for _, 字 := range 记.字段 {
		型 := t.字段类型(字.基)
		if len(字.维) > 0 {
			// 字段是数组：记录字段的类型写作 列表（Serica 的记录字段是值类型，
			// 定长数组字段没有对应写法，退成列表并在报告里说明）
			型 = "列表"
		}
		// 记录段的成员是裸句 `<名>〈<类型>〉。`，没有 `字段：` 前缀（§1.8.3）
		b.WriteString(t.固定名(字.名) + "〈" + 型 + "〉。\n")
	}
	// 记录段没有 `段结束。`：成员一直延续到下一个段头（§1.8.3）
	return b.String()
}

// 固定名 给记录名与字段名分配稳定的 Serica 名（占名 每次调用都会新分配）。
func (t *c转换) 固定名(原 string) string {
	if 名, ok := t.固定名表[原]; ok {
		return 名
	}
	// 与变量同一条路：先汉字化再占名，否则 ASCII 名会漏进 Serica 源码（E1009）
	名 := t.占名(汉字化(原))
	t.固定名表[原] = 名
	return 名
}

// 找记录 按 Serica 类型名找结构体定义。
func (t *c转换) 找记录(型 string) *c记录 {
	型 = strings.TrimPrefix(型, "结构:")
	for _, 记 := range t.程序.记录 {
		if t.固定名(记.名) == 型 || 记.名 == 型 {
			return 记
		}
	}
	return nil
}

// 字段类型 把字段的基类型映射成 Serica 类型词。
func (t *c转换) 字段类型(基 string) string {
	if 名, ok := strings.CutPrefix(基, "结构:"); ok {
		return t.固定名(名)
	}
	return 基
}

// 匹配句 把 switch 落成 Serica 的匹配段（§1.6 句式 12）。
//
// 每个 case 一个「情形<常量>：」分支，default 落成「其他：」。
// Serica 的分支不穿透，所以 C 里依赖 fallthrough 的写法在解析阶段就被拒。
func (t *c转换) 匹配句(s *c句) (string, error) {
	被匹配, _, err := t.式(s.式)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("匹配：" + 被匹配 + "。\n")
	for _, 分支 := range s.情形 {
		if 分支.值 == "" {
			b.WriteString("其他：\n")
		} else {
			b.WriteString("情形" + 分支.值 + "：\n")
		}
		for _, 内 := range 分支.体 {
			// switch 里的 break 已经由分支边界表达，不再单独发射
			if 内.类 == "中断" {
				continue
			}
			文, err := t.句(内)
			if err != nil {
				return "", err
			}
			b.WriteString(文)
		}
	}
	b.WriteString("段结束。\n")
	return b.String(), nil
}

func (t *c转换) 如果句(s *c句) (string, error) {
	var b strings.Builder
	for s.类 == "如果" && 只含返回(s.体) {
		前半 := t.前置
		t.前置 = nil
		条件 := s.条件
		尾部 := s.否则
		文, _, err := t.式(条件)
		if err != nil {
			return "", err
		}
		for _, x := range t.前置 {
			b.WriteString(x)
		}
		t.前置 = 前半
		支文, err := t.简单句组(s.体)
		if err != nil {
			return "", err
		}
		b.WriteString("如果" + 文 + "，" + 支文 + "。\n")
		if len(尾部) == 0 {
			return b.String(), nil
		}
		if len(尾部) == 1 && 尾部[0].类 == "如果" {
			s = 尾部[0]
			continue
		}
		rest, err := t.句组(尾部)
		if err != nil {
			return "", err
		}
		b.WriteString(rest)
		return b.String(), nil
	}
	return t.普通如果句(s, b.String())
}

// 普通如果句 老老实实生成「如果…，…；否则，…。」
func (t *c转换) 普通如果句(s *c句, 前缀 string) (string, error) {
	前半 := t.前置
	t.前置 = nil
	条件 := s.条件
	真体, 假体 := s.体, s.否则
	// 逻辑取反：Serica 里「不是」「等于假」在 Go/Rust 后端都生成错误的比较，
	// 所以在转换器里做结构化的分支对调，绝不发射取反表达式。
	if 反 := 取反(条件); 反 != nil {
		条件 = 反
		真体, 假体 = 假体, 真体
	}
	文, _, err := t.式(条件)
	if err != nil {
		return "", err
	}
	条件前 := t.前置
	t.前置 = 前半
	var b strings.Builder
	for _, x := range 条件前 {
		b.WriteString(x)
	}
	真, err := t.支(真体)
	if err != nil {
		return "", err
	}
	假, err := t.支(假体)
	if err != nil {
		return "", err
	}
	b.WriteString("如果" + 文 + "，" + 真 + "；否则，" + 假 + "。\n")
	return 前缀 + b.String(), nil
}

// 支 生成一个分支体（用「，」平铺的简单句）。
func (t *c转换) 支(体 []*c句) (string, error) {
	if len(体) == 0 {
		return c占位名 + "记为" + c占位名, nil
	}
	if 需提升(体) {
		调用, err := t.提升(体)
		if err != nil {
			return "", err
		}
		return 调用, nil
	}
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
		return c占位名 + "记为" + c占位名, nil
	}
	return strings.Join(段, "，"), nil
}

// 简单句组 把一组简单语句平铺成「，」分隔的片段。
func (t *c转换) 简单句组(体 []*c句) (string, error) {
	var 段 []string
	for _, s := range 体 {
		文, err := t.句(s)
		if err != nil {
			return "", err
		}
		for _, 行 := range strings.Split(文, "\n") {
			行 = strings.TrimSpace(行)
			行 = strings.TrimSuffix(行, "。")
			if 行 != "" {
				段 = append(段, 行)
			}
		}
	}
	if len(段) == 0 {
		return c占位名 + "记为" + c占位名, nil
	}
	return strings.Join(段, "，"), nil
}

// 需提升 判断分支体是否含容器段或需要语句序列的构造。
func 需提升(体 []*c句) bool {
	for _, s := range 体 {
		switch s.类 {
		case "如果", "循环", "做":
			return true
		case "声明":
			for _, 项 := range s.声明类.项 {
				if len(项.维) > 0 {
					return true
				}
			}
		}
		if s.类 == "表达式" && 含三元(s.式) {
			return true
		}
		if s.类 == "返回" && 含三元(s.式) {
			return true
		}
	}
	return false
}

// 含三元 判断表达式里是否含三目运算（三目要落成多行条件句）。
func 含三元(e *c式) bool {
	if e == nil {
		return false
	}
	if e.类 == "三元" {
		return true
	}
	for _, 子 := range []*c式{e.左, e.右, e.三} {
		if 含三元(子) {
			return true
		}
	}
	for _, 子 := range e.参 {
		if 含三元(子) {
			return true
		}
	}
	return false
}

// 提升 把一段语句搬进独立函数，返回调用句。
func (t *c转换) 提升(体 []*c句) (string, error) {
	名 := t.占名("块" + 序号词[len(t.额外函数)%len(序号词)] + 序号词[(len(t.额外函数)/10)%len(序号词)])
	保函数 := t.当前
	保深度 := t.循环深度
	保前置 := t.前置
	t.循环深度 = 1 // 「函数」段本身占一层容器段，函数体内最多再嵌 2 层循环
	t.前置 = nil
	for _, s := range 体 {
		if 含跳转(s, map[string]bool{"中断": true, "继续": true}) {
			return "", fmt.Errorf("第 %d 行：分支体嵌套超过 Serica 允许的 3 层容器段，需要提升成独立函数；"+
				"但块里有 break/continue，提升后会跳到错误的位置", s.行)
		}
		if 含跳转(s, map[string]bool{"返回": true}) {
			return "", fmt.Errorf("第 %d 行：分支体嵌套超过 Serica 允许的 3 层容器段，需要提升成独立函数；"+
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

// 含跳转 递归检查语句树里有没有指定类别的语句。
func 含跳转(s *c句, 类 map[string]bool) bool {
	if s == nil {
		return false
	}
	if 类[s.类] {
		return true
	}
	for _, 子 := range s.体 {
		if 含跳转(子, 类) {
			return true
		}
	}
	for _, 子 := range s.否则 {
		if 含跳转(子, 类) {
			return true
		}
	}
	return false
}

// 循环句 while：Serica 的「循环：只要…。」。
func (t *c转换) 循环句(s *c句) (string, error) {
	if t.循环深度 >= 3 {
		// 超过 3 层容器段：把整个循环搬进独立函数（break/continue 跟着走，语义不变）
		return t.提升循环(s)
	}
	前半 := t.前置
	t.前置 = nil
	文, _, err := t.式(s.条件)
	if err != nil {
		return "", err
	}
	重算 := t.前置
	t.前置 = 前半
	if len(重算) > 0 && 含跳转列表(s.体, "继续") {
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
func (t *c转换) 提升循环(s *c句) (string, error) {
	名 := t.占名("轮" + 序号词[len(t.额外函数)%len(序号词)] + 序号词[(len(t.额外函数)/10)%len(序号词)])
	保深度 := t.循环深度
	保前置 := t.前置
	t.循环深度 = 1
	t.前置 = nil
	if 含跳转列表(s.体, "返回") {
		return "", fmt.Errorf("第 %d 行：循环嵌套超过 Serica 允许的 3 层容器段，"+
			"需要把整个循环提升成独立函数；但循环体里有 return，提升后返回的是提升出的函数", s.行)
	}
	文, err := t.循环句(s)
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

// 含跳转列表 检查语句列表里有没有指定语句。
func 含跳转列表(体 []*c句, 类 string) bool {
	for _, s := range 体 {
		if 含跳转(s, map[string]bool{类: true}) {
			return true
		}
	}
	return false
}

// 做句 do-while：循环：只要真 …… 如果 <条件>，空；否则，停止循环。
func (t *c转换) 做句(s *c句) (string, error) {
	if t.循环深度 >= 3 {
		return t.提升循环(s)
	}
	if 含跳转列表(s.体, "继续") {
		return "", fmt.Errorf("第 %d 行：do-while 的循环体里用了 continue（会跳过条件判断），请改写", s.行)
	}
	var b strings.Builder
	b.WriteString("循环：只要真。\n")
	t.循环深度++
	体, err := t.句组(s.体)
	t.循环深度--
	if err != nil {
		return "", err
	}
	b.WriteString(体)
	前半 := t.前置
	t.前置 = nil
	条件 := s.条件
	if 反 := 取反(条件); 反 != nil {
		条件 = 反
		文, _, err := t.式(条件)
		if err != nil {
			return "", err
		}
		for _, x := range t.前置 {
			b.WriteString(x)
		}
		t.前置 = 前半
		b.WriteString("如果" + 文 + "，" + "停止循环；否则，" + c占位名 + "记为" + c占位名 + "。\n")
	} else {
		文, _, err := t.式(条件)
		if err != nil {
			return "", err
		}
		for _, x := range t.前置 {
			b.WriteString(x)
		}
		t.前置 = 前半
		b.WriteString("如果" + 文 + "，" + c占位名 + "记为" + c占位名 + "；否则，" + "停止循环。\n")
	}
	b.WriteString("段结束。\n")
	return b.String(), nil
}

// 取反 结构化求逻辑非：只处理能安全对调的形态（!X、比较、并且/或者）。
func 取反(e *c式) *c式 {
	if e == nil {
		return nil
	}
	if e.类 == "一元" && e.算 == "!" {
		return e.左
	}
	if e.类 == "二元" {
		switch e.算 {
		case "==":
			return &c式{类: "二元", 行: e.行, 算: "!=", 左: e.左, 右: e.右}
		case "!=":
			return &c式{类: "二元", 行: e.行, 算: "==", 左: e.左, 右: e.右}
		case "<":
			return &c式{类: "二元", 行: e.行, 算: ">=", 左: e.左, 右: e.右}
		case ">=":
			return &c式{类: "二元", 行: e.行, 算: "<", 左: e.左, 右: e.右}
		case ">":
			return &c式{类: "二元", 行: e.行, 算: "<=", 左: e.左, 右: e.右}
		case "<=":
			return &c式{类: "二元", 行: e.行, 算: ">", 左: e.左, 右: e.右}
		case "&&":
			左, 右 := 取反(e.左), 取反(e.右)
			if 左 != nil && 右 != nil {
				return &c式{类: "二元", 行: e.行, 算: "||", 左: 左, 右: 右}
			}
		case "||":
			左, 右 := 取反(e.左), 取反(e.右)
			if 左 != nil && 右 != nil {
				return &c式{类: "二元", 行: e.行, 算: "&&", 左: 左, 右: 右}
			}
		}
	}
	return nil
}
