// Go 前端（T-M7-04）：用标准库 go/parser + go/ast 取语法树、go/types 取表达式类型，
// 再把 Go 子集翻成 Serica 源码。超出子集一律明确报错，不静默降级。
//
// 做法与 T-M7-01（Python 前端用 CPython 的 ast）完全对应：不自己写解析器。
package convert

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"sort"
	"strconv"
	"strings"
)

// 支持的导入包白名单。Go 的 import 里出现别的包一律报错。
var 支持的包 = map[string]bool{
	"fmt":     true,
	"strings": true,
	"sort":    true,
}

// go变量 一个 Go 变量在 Serica 侧的落地形态（一律是篇级全局变量）。
// go续行 一层循环在 continue 时必须先执行的那一句（for 的 post、range 的序号自增）。
type go续行 func() (string, error)

type go变量 struct {
	键      string
	源名     string
	Serica string
	类型     string // 整数 / 小数 / 文本 / 真假 / 列表〈整数〉
	是列表    bool
	是形参    bool
}

type go参数项 struct {
	源名     string
	Serica string
	类型     string
}

type go函数项 struct {
	源名     string
	Serica string
	返回     string // 整数 / 小数 / 文本 / 真假 / 列表〈整数〉/ 空
	参数     []go参数项
	体      *ast.BlockStmt
	行      int
	是主     bool
}

type go常量 struct {
	值  string // Serica 字面量文本
	类型 string
}

type go转换 struct {
	文件   *ast.File
	集    *token.FileSet
	信息   *types.Info
	路径   string
	已用名  map[string]bool
	变量表  map[string]*go变量
	变量序  []*go变量
	作用域  []map[string]*go变量 // 局部作用域栈（Go 允许同名变量在不同块里各是一个）
	函数表  map[string]*go函数项
	函数序  []string
	常量表  map[string]go常量
	导入   map[string]string
	前置   []string // 待补到正文前的临时语句
	额外函数 []string
	初值文  []string // 篇级变量初始化（写进「规则」段开头）
	当前   *go函数项
	循环深度 int
	在分支  bool      // 分支体内：前置里不许出现容器段
	前置槽  *[]string // 非空时：前置语句交给调用方插到容器段之外
	说明   map[string]string
	需辅助  map[string]bool
	临时数  int
	循环续行 []go续行 // 每层循环的「本轮收尾」（continue 时要就地补上）
	输出次数 int    // 语句级输出（fmt.Print/Println/Printf）的次数
	末次换行 bool   // 最后一次输出是否以换行结尾
}

// ConvertGo 把一个 Go 源文件转换成 Serica 源码（T-M7-04）。
func ConvertGo(路径 string) (string, error) {
	源, err := os.ReadFile(路径)
	if err != nil {
		return "", fmt.Errorf("读取 Go 源文件失败：%v", err)
	}
	return 转换Go源(string(源), 路径)
}

// 转换Go源 从字符串源码转换（便于测试）。
func 转换Go源(源, 路径 string) (string, error) {
	t, err := 建Go转换(源, 路径)
	if err != nil {
		return "", err
	}
	出, err := t.转换()
	if err != nil {
		return "", fmt.Errorf("转换失败：%s：%v", 路径, err)
	}
	return 出, nil
}

// 建Go转换 解析源码 + 类型检查（go/types 只为拿表达式类型，检查失败也继续）。
func 建Go转换(源, 路径 string) (*go转换, error) {
	集 := token.NewFileSet()
	文件, err := parser.ParseFile(集, 路径, 源, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("转换失败：%s：Go 语法解析失败：%v", 路径, err)
	}
	t := &go转换{
		文件:  文件,
		集:   集,
		路径:  路径,
		已用名: map[string]bool{},
		变量表: map[string]*go变量{},
		函数表: map[string]*go函数项{},
		常量表: map[string]go常量{},
		导入:  map[string]string{},
		说明:  map[string]string{},
		需辅助: map[string]bool{},
	}
	// go/types：表达式类型比 AST 形状可靠（整数字面量在 小数 上下文里是 小数）。
	信息 := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	配置 := types.Config{
		Importer: importer.ForCompiler(集, "source", nil),
		Error:    func(error) {}, // 类型错也不中断：后面还有自己的检查
	}
	配置.Check(文件.Name.Name, 集, []*ast.File{文件}, 信息)
	t.信息 = 信息
	return t, nil
}

// 行 返回某个节点所在行号。
func (t *go转换) 行(n ast.Node) int {
	if n == nil {
		return 0
	}
	return t.集.Position(n.Pos()).Line
}

// ============================ 名字与变量 ============================

// 占名 分配一个唯一且不含词表词的 Serica 名字。
func (t *go转换) 占名(候选 string) string {
	if 候选 == "" {
		候选 = "无名"
	}
	名 := 安全名(候选, t.已用名)
	t.已用名[名] = true
	return 名
}

// 变量 取得（或登记）一个 Go 变量对应的全局变量。
func (t *go转换) 变量(键, 源名, 类型 string) *go变量 {
	if v, ok := t.变量表[键]; ok {
		return v
	}
	v := &go变量{键: 键, 源名: 源名, 类型: 类型, 是列表: strings.HasPrefix(类型, "列表")}
	v.Serica = t.占名(汉字化(键))
	t.变量表[键] = v
	t.变量序 = append(t.变量序, v)
	return v
}

// 具名 登记一个固定名字的全局变量（临时量、输出缓冲、辅助函数的工作变量）。
func (t *go转换) 具名(名, 类型 string) string {
	if v, ok := t.变量表[名]; ok {
		return v.Serica
	}
	t.已用名[名] = true
	v := &go变量{键: 名, 源名: 名, Serica: 名, 类型: 类型, 是列表: strings.HasPrefix(类型, "列表")}
	t.变量表[名] = v
	t.变量序 = append(t.变量序, v)
	return 名
}

// 全局键 / 局部键：Go 的局部变量一律提升成篇级全局，键里带函数名防撞。
func go全局键(名 string) string { return "全" + 名 }
func (t *go转换) 局部键(名 string) string {
	if t.当前 == nil {
		return "全" + 名
	}
	return t.当前.Serica + "_" + 名
}

// 压域 进入一个局部作用域。
func (t *go转换) 压域() {
	t.作用域 = append(t.作用域, map[string]*go变量{})
}

// 弹域 离开局部作用域。
func (t *go转换) 弹域() {
	if len(t.作用域) > 0 {
		t.作用域 = t.作用域[:len(t.作用域)-1]
	}
}

// 当前域 最内层的作用域。
func (t *go转换) 当前域() map[string]*go变量 {
	if len(t.作用域) == 0 {
		t.压域()
	}
	return t.作用域[len(t.作用域)-1]
}

// 声明到当前域。
func (t *go转换) 声明(名 string, v *go变量) {
	t.当前域()[名] = v
}

// 找变量 按 Go 名找变量：先由内向外找局部作用域，再找篇级全局。
func (t *go转换) 找变量(名 string) *go变量 {
	for i := len(t.作用域) - 1; i >= 0; i-- {
		if v, ok := t.作用域[i][名]; ok {
			return v
		}
	}
	if v := t.变量表[t.局部键(名)]; v != nil {
		// 形参副本：正文里引用形参名时指向篇级副本。
		return v
	}
	return t.变量表[go全局键(名)]
}

// 新临时名 生成唯一的临时变量名（标识符里不许出现数字，用干支后缀）。
func (t *go转换) 新临时名() string {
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
func (t *go转换) 临时变量(类型 string) string {
	名 := t.新临时名()
	t.变量序 = append(t.变量序, &go变量{键: 名, 源名: 名, Serica: 名, 类型: 类型})
	return 名
}

// 记临时 把中间式记进临时全局变量，返回变量名。
func (t *go转换) 记临时(式, 类型 string) string {
	名 := t.临时变量(类型)
	t.前置 = append(t.前置, 名+"记为"+式+"。\n")
	return 名
}

// 简单化 强制转换/内建的实参必须是已声明的简单标识符。
func (t *go转换) 简单化(式, 类型 string) string {
	if 是简单标识符(式) {
		return 式
	}
	return t.记临时(式, 类型)
}

// 收 把前置临时语句拼到正文前面。设了前置槽时交给调用方——分支体里不能有容器段，
// 临时句只能挪到「如果」句之外。
func (t *go转换) 收(正文 string) string {
	if t.前置槽 != nil {
		*t.前置槽 = append(*t.前置槽, t.前置...)
		t.前置 = nil
		正文 = strings.TrimSuffix(正文, "\n")
		if 正文 != "" {
			return 正文 + "\n"
		}
		return ""
	}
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

// ============================ 主流程 ============================

// 转换 把 Go 程序翻成完整 Serica 源码。
func (t *go转换) 转换() (string, error) {
	if err := t.收导入(); err != nil {
		return "", err
	}
	// 固定名先占位，免得 Go 变量把它们抢走。
	t.具名(go占位名, "真假")
	t.具名(go输出变量, "文本")
	t.具名("换行符", "文本")
	if err := t.登记函数(); err != nil {
		return "", err
	}
	if err := t.收声明(); err != nil {
		return "", err
	}
	if err := t.查递归(); err != nil {
		return "", err
	}

	var 函数文 []string
	for _, 名 := range t.函数序 {
		项 := t.函数表[名]
		if 项.是主 {
			continue
		}
		文, err := t.发射函数(项)
		if err != nil {
			return "", err
		}
		函数文 = append(函数文, 文)
	}

	主 := t.主函数()
	if 主 == nil {
		return "", fmt.Errorf("没有 func main（转换结果的「规则」段由 main 充任）")
	}
	t.当前 = 主
	t.循环深度 = 1 // 「规则」段占一层容器段
	主体, err := t.句组(主.体)
	if err != nil {
		return "", err
	}
	t.当前 = nil

	// 收尾：Serica 的「输出：」段会自动补一个换行；若缓冲末尾本来就是换行，
	// 就去掉一个，保证与 `go run` 的输出逐字节一致。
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

	for _, 名 := range []string{"定点", "补宽", "补零", "补右", "布尔文", "含子", "重复", "有前缀", "有后缀", "同文", "异文"} {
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

	if t.输出次数 == 0 {
		return "", fmt.Errorf("程序没有任何输出（fmt.Print / Println / Printf）：" +
			"Serica 的「输出：」段必须有一个输出值，没有输出的程序无法与 go run 逐字节比对")
	}
	if !t.末次换行 {
		return "", fmt.Errorf("程序的输出末尾没有换行：Serica 的「输出：」段会自动补一个换行，" +
			"所以最后一个输出必须是 fmt.Println 或带 \\n 的 fmt.Printf（否则会多出一个字节）")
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
	b.WriteString("输出：" + go输出变量 + "。\n")
	return b.String(), nil
}

// 主函数 找出 func main。
func (t *go转换) 主函数() *go函数项 {
	for _, 名 := range t.函数序 {
		if 项 := t.函数表[名]; 项.是主 {
			return 项
		}
	}
	return nil
}

// 收导入 校验 import 白名单。
func (t *go转换) 收导入() error {
	for _, d := range t.文件.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		for _, s := range gd.Specs {
			is, ok := s.(*ast.ImportSpec)
			if !ok {
				continue
			}
			路 := strings.Trim(is.Path.Value, "\"")
			名 := 路
			if i := strings.LastIndex(路, "/"); i >= 0 {
				名 = 路[i+1:]
			}
			if is.Name != nil {
				名 = is.Name.Name
			}
			if 名 == "_" || 名 == "." {
				return fmt.Errorf("第 %d 行：不支持导入形式 %q（只支持具名包）", t.行(is), 名)
			}
			if !支持的包[名] {
				return fmt.Errorf("第 %d 行：不支持导入 %s（Go 前端白名单：fmt、strings、sort）", t.行(is), 路)
			}
			t.导入[名] = 路
		}
	}
	return nil
}

// ============================ 声明 ============================

// 登记函数 分配函数与其形参的 Serica 名字（先登记全部，再发射，便于前向调用）。
func (t *go转换) 登记函数() error {
	for _, d := range t.文件.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if fd.Recv != nil {
			return fmt.Errorf("第 %d 行：不支持方法（接收者 %s）：Serica 只有函数", t.行(fd), 类型文本(fd.Recv.List[0].Type))
		}
		if fd.Body == nil {
			return fmt.Errorf("第 %d 行：不支持外部函数声明（无函数体）", t.行(fd))
		}
		名 := fd.Name.Name
		if 名 == "init" {
			return fmt.Errorf("第 %d 行：不支持 init 函数", t.行(fd))
		}
		if _, 有 := t.函数表[名]; 有 {
			return fmt.Errorf("第 %d 行：函数 %s 重复定义", t.行(fd), 名)
		}
		项 := &go函数项{源名: 名, 体: fd.Body, 行: t.行(fd), 是主: 名 == "main"}
		项.Serica = t.占名(汉字化(名))
		参, 果, err := t.函数签名(fd)
		if err != nil {
			return err
		}
		for i := range 参 {
			if 参[i].源名 == "" {
				return fmt.Errorf("第 %d 行：不支持无名形参（请在函数签名里给参数起名）", 项.行)
			}
			参[i].Serica = t.占名(项.Serica + 汉字化(参[i].源名) + "参")
		}
		项.参数 = 参
		项.返回 = 果
		if 项.是主 {
			if len(项.参数) > 0 || 果 != "空" {
				return fmt.Errorf("第 %d 行：不支持带参数或返回值的 main", 项.行)
			}
		}
		t.函数表[名] = 项
		t.函数序 = append(t.函数序, 名)
	}
	return nil
}

// 函数签名 解析形参与返回值类型。
func (t *go转换) 函数签名(fd *ast.FuncDecl) ([]go参数项, string, error) {
	var 参 []go参数项
	if fd.Type.Params != nil {
		for _, f := range fd.Type.Params.List {
			if len(f.Names) == 0 {
				// func f(int, int) 形式：算一个匿名参数
				类型, err := t.类型文本(f.Type)
				if err != nil {
					return nil, "", err
				}
				参 = append(参, go参数项{源名: "", 类型: 类型})
				continue
			}
			类型, err := t.类型文本(f.Type)
			if err != nil {
				return nil, "", err
			}
			for _, n := range f.Names {
				if n.Name == "_" {
					return nil, "", fmt.Errorf("第 %d 行：不支持空白形参 _", t.行(n))
				}
				参 = append(参, go参数项{源名: n.Name, 类型: 类型})
			}
		}
	}
	果 := "空"
	if fd.Type.Results != nil {
		n := 0
		for _, f := range fd.Type.Results.List {
			if len(f.Names) == 0 {
				n++
			} else {
				n += len(f.Names)
			}
		}
		if n > 1 {
			return nil, "", fmt.Errorf("第 %d 行：不支持多返回值（Serica 一个函数只有一个结果）", t.行(fd))
		}
		if n == 1 {
			类型, err := t.类型文本(fd.Type.Results.List[0].Type)
			if err != nil {
				return nil, "", err
			}
			果 = 类型
		}
	}
	return 参, 果, nil
}

// 收声明 处理篇级 const / var / type。
func (t *go转换) 收声明() error {
	for _, d := range t.文件.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok {
			continue
		}
		switch gd.Tok {
		case token.TYPE:
			return fmt.Errorf("第 %d 行：不支持类型声明（Go 前端只覆盖标量与整数列表）", t.行(gd))
		case token.CONST:
			for _, s := range gd.Specs {
				vs := s.(*ast.ValueSpec)
				for i, n := range vs.Names {
					var 值 ast.Expr
					if i < len(vs.Values) {
						值 = vs.Values[i]
					}
					if 值 == nil {
						return fmt.Errorf("第 %d 行：常量 %s 缺少初值", t.行(vs), n.Name)
					}
					c, err := t.常量值(值)
					if err != nil {
						return err
					}
					t.常量表[n.Name] = c
				}
			}
		case token.VAR:
			for _, s := range gd.Specs {
				vs := s.(*ast.ValueSpec)
				if len(vs.Names) > 1 && len(vs.Values) > 1 {
					return fmt.Errorf("第 %d 行：不支持一次声明多个带初值的变量", t.行(vs))
				}
				for i, n := range vs.Names {
					if n.Name == "_" {
						continue
					}
					var 声明型 string
					if vs.Type != nil {
						var err error
						声明型, err = t.类型文本(vs.Type)
						if err != nil {
							return err
						}
					}
					var 初 ast.Expr
					if i < len(vs.Values) {
						初 = vs.Values[i]
					} else if len(vs.Values) == 1 && len(vs.Names) == 1 {
						初 = vs.Values[0]
					}
					if 初 != nil && 声明型 == "" {
						声明型 = t.推断(初)
					}
					if 声明型 == "" {
						return fmt.Errorf("第 %d 行：无法推断变量 %s 的类型，请写显式类型", t.行(n), n.Name)
					}
					v := t.变量(go全局键(n.Name), n.Name, 声明型)
					文, err := t.初始化(v, 初)
					if err != nil {
						return err
					}
					t.初值文 = append(t.初值文, 文...)
				}
			}
			continue
		default:
			continue
		}
	}
	return nil
}

// 常量值 求一个编译期常量的 Serica 字面量。
func (t *go转换) 常量值(e ast.Expr) (go常量, error) {
	switch x := e.(type) {
	case *ast.BasicLit:
		switch x.Kind {
		case token.INT:
			n, err := strconv.ParseInt(x.Value, 0, 64)
			if err != nil {
				return go常量{}, fmt.Errorf("第 %d 行：不支持的整数字面量 %s", t.行(x), x.Value)
			}
			return go常量{值: strconv.FormatInt(n, 10), 类型: "整数"}, nil
		case token.STRING:
			s, err := strconv.Unquote(x.Value)
			if err != nil {
				return go常量{}, fmt.Errorf("第 %d 行：文本字面量解析失败：%v", t.行(x), err)
			}
			段 := t.文本片段(s)
			if len(段) == 0 {
				return go常量{值: "「」", 类型: "文本"}, nil
			}
			return go常量{值: strings.Join(段, "连接"), 类型: "文本"}, nil
		case token.FLOAT:
			v, err := strconv.ParseFloat(x.Value, 64)
			if err != nil {
				return go常量{}, fmt.Errorf("第 %d 行：不支持的小数字面量 %s", t.行(x), x.Value)
			}
			return go常量{值: 小数文本(v), 类型: "小数"}, nil
		}
		return go常量{}, fmt.Errorf("第 %d 行：不支持的常量字面量 %s", t.行(x), x.Value)
	case *ast.Ident:
		if c, ok := t.常量表[x.Name]; ok {
			return c, nil
		}
		return go常量{}, fmt.Errorf("第 %d 行：常量 %s 未定义", t.行(x), x.Name)
	case *ast.UnaryExpr:
		c, err := t.常量值(x.X)
		if err != nil {
			return go常量{}, err
		}
		if x.Op == token.SUB && c.类型 == "整数" {
			return go常量{值: "0减去" + c.值, 类型: "整数"}, nil
		}
		if x.Op == token.SUB && c.类型 == "小数" {
			return go常量{值: "0.0减去" + c.值, 类型: "小数"}, nil
		}
	case *ast.BinaryExpr:
		左, err := t.常量值(x.X)
		if err != nil {
			return go常量{}, err
		}
		右, err := t.常量值(x.Y)
		if err != nil {
			return go常量{}, err
		}
		if 左.类型 == "文本" && 右.类型 == "文本" && x.Op == token.ADD {
			return go常量{值: 左.值 + "连接" + 右.值, 类型: "文本"}, nil
		}
		if 左.类型 == "整数" && 右.类型 == "整数" {
			字 := map[token.Token]string{
				token.ADD: "加上", token.SUB: "减去", token.MUL: "乘以",
				token.QUO: "除以", token.REM: "取余",
			}[x.Op]
			if 字 != "" {
				return go常量{值: 左.值 + 字 + 右.值, 类型: "整数"}, nil
			}
		}
	}
	return go常量{}, fmt.Errorf("第 %d 行：不支持的常量表达式（只支持字面量与常量四则运算）", t.行(e))
}

// ============================ 类型 ============================

// 类型文本 把 Go 的语法类型翻成 Serica 类型名。
func (t *go转换) 类型文本(e ast.Expr) (string, error) {
	switch x := e.(type) {
	case *ast.Ident:
		switch x.Name {
		case "int", "int64", "int32", "int16", "int8", "uint", "uint64", "uint32", "uint16", "uint8", "byte", "rune":
			return "整数", nil
		case "float64":
			return "小数", nil
		case "string":
			return "文本", nil
		case "bool":
			return "真假", nil
		}
		if c, ok := t.常量表[x.Name]; ok {
			return c.类型, nil
		}
		return "", fmt.Errorf("第 %d 行：不支持的类型 %s", t.行(e), x.Name)
	case *ast.ArrayType:
		if x.Len != nil {
			return "", fmt.Errorf("第 %d 行：不支持定长数组 [N]T（Serica 侧请用列表）", t.行(e))
		}
		元, err := t.类型文本(x.Elt)
		if err != nil {
			return "", err
		}
		if 元 != "整数" {
			return "", fmt.Errorf("第 %d 行：只支持 []int 切片（Serica 的列表元素是 64 位整数），不支持 []%s", t.行(e), 元)
		}
		return "列表〈整数〉", nil
	case *ast.StarExpr:
		return "", fmt.Errorf("第 %d 行：不支持指针", t.行(e))
	case *ast.MapType:
		return "", fmt.Errorf("第 %d 行：不支持 map", t.行(e))
	case *ast.InterfaceType:
		return "", fmt.Errorf("第 %d 行：不支持 interface", t.行(e))
	case *ast.StructType:
		return "", fmt.Errorf("第 %d 行：不支持 struct", t.行(e))
	case *ast.ChanType:
		return "", fmt.Errorf("第 %d 行：不支持 channel", t.行(e))
	case *ast.FuncType:
		return "", fmt.Errorf("第 %d 行：不支持函数类型", t.行(e))
	case *ast.SelectorExpr:
		return "", fmt.Errorf("第 %d 行：不支持类型 %s", t.行(e), 类型文本(e))
	}
	return "", fmt.Errorf("第 %d 行：不支持的类型写法", t.行(e))
}

// 推断 推断一个表达式的 Serica 类型。
func (t *go转换) 推断(e ast.Expr) string {
	if 型, ok := t.查类型(e); ok {
		return 型
	}
	switch x := e.(type) {
	case *ast.BasicLit:
		switch x.Kind {
		case token.INT:
			return "整数"
		case token.FLOAT:
			return "小数"
		case token.STRING, token.CHAR:
			return "文本"
		}
	case *ast.Ident:
		if x.Name == "true" || x.Name == "false" {
			return "真假"
		}
		if v := t.找变量(x.Name); v != nil {
			return v.类型
		}
		if c, ok := t.常量表[x.Name]; ok {
			return c.类型
		}
	case *ast.BinaryExpr:
		switch x.Op {
		case token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ, token.LAND, token.LOR:
			return "真假"
		case token.ADD:
			if t.推断(x.X) == "文本" {
				return "文本"
			}
		}
		if t.推断(x.X) == "小数" || t.推断(x.Y) == "小数" {
			return "小数"
		}
		return "整数"
	case *ast.ParenExpr:
		return t.推断(x.X)
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			return "真假"
		}
		return t.推断(x.X)
	case *ast.CallExpr:
		if 型 := t.调用返回类型(x); 型 != "" {
			return 型
		}
	case *ast.CompositeLit:
		return "列表〈整数〉"
	case *ast.IndexExpr:
		if t.推断(x.X) == "列表〈整数〉" {
			return "整数"
		}
	}
	return ""
}

// 查类型 从 go/types 的信息里取表达式的 Serica 类型。
func (t *go转换) 查类型(e ast.Expr) (string, bool) {
	if t.信息 == nil {
		return "", false
	}
	tv, ok := t.信息.Types[e]
	if !ok || tv.Type == nil {
		return "", false
	}
	return 类型名(tv.Type)
}

// 类型名 把 go/types 的类型翻成 Serica 类型名。
func 类型名(型 types.Type) (string, bool) {
	switch x := 型.(type) {
	case *types.Basic:
		switch x.Kind() {
		case types.Int, types.Int8, types.Int16, types.Int32, types.Int64,
			types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64,
			types.Uintptr, types.UntypedInt:
			return "整数", true
		case types.Float32, types.Float64, types.UntypedFloat:
			return "小数", true
		case types.String, types.UntypedString:
			return "文本", true
		case types.Bool, types.UntypedBool:
			return "真假", true
		}
	case *types.Slice:
		if 元, ok := 类型名(x.Elem()); ok && 元 == "整数" {
			return "列表〈整数〉", true
		}
	}
	return "", false
}

// 类型文本 给错误信息用的类型短名。
func 类型文本(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.ArrayType:
		return "[]" + 类型文本(x.Elt)
	case *ast.StarExpr:
		return "*" + 类型文本(x.X)
	case *ast.MapType:
		return "map"
	case *ast.SelectorExpr:
		return 类型文本(x.X) + "." + x.Sel.Name
	}
	return "类型"
}

// ============================ 递归检查 ============================

// 查递归 Go 函数递归时，Serica 侧的局部变量（已是篇级全局）会被各层调用互相覆盖，
// 结果不确定，所以转换阶段直接明确报错。
func (t *go转换) 查递归() error {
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
			for _, 被 := range t.扫调用(项.体) {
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
	for _, 名 := range t.函数序 {
		if err := 走(名, nil); err != nil {
			return err
		}
	}
	return nil
}

// 扫调用 收集一段语句树里调用的函数名（去重后按名字排序，保证产物可复现）。
func (t *go转换) 扫调用(n ast.Node) []string {
	集 := map[string]bool{}
	ast.Inspect(n, func(节点 ast.Node) bool {
		if call, ok := 节点.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok {
				集[id.Name] = true
			}
		}
		return true
	})
	var 出 []string
	for 名 := range 集 {
		出 = append(出, 名)
	}
	sort.Strings(出)
	return 出
}
