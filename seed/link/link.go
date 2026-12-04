// Package link 做跨篇导入与链接（手册 §1.9.3 / §1.9.4）。
//
// 职责：
//  1. 读主篇，按「导入：」段递归读出被导入篇；
//  2. 把被导入篇的**声明类段**（常数/类型/记录/枚举/联合/函数/通用）并进主篇；
//  3. 把跨篇引用 `《数学》的平方【3】` 重写成同篇引用 `平方【3】`，
//     并校验「必须已导入」「必须已导出」（未导出的名字跨篇访问判错）。
//
// 分层纪律（R-SER-11）：只吃 AST、产出 AST，不碰源码文本。
package link

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"serica/seed/check"
	"serica/seed/lex"
	"serica/seed/parse"
)

// 篇 是一篇被加载的文章及其导出表。
type 篇 struct {
	名   string
	路径  string
	文章  *parse.Article
	导出  map[string]bool
	函数名 map[string]bool
	导入名 []string
	导入表 map[string]bool
}

// Load 从主文件出发完成导入、合并与跨篇引用重写。
// 搜索顺序：同目录 / std/ / 当前目录 / 导入路径原样。
func Load(主文件 string) (*parse.Article, []check.Error) {
	l := &加载器{已载: map[string]*篇{}, 篇表: map[string]*篇{}, 栈: map[string]bool{}}
	主, err := l.读一篇(主文件)
	if err != nil {
		return nil, []check.Error{{Message: fmt.Sprintf("%v", err)}}
	}
	if 主 == nil {
		// 词法或语法阶段已失败：错误已进 l.错误，这里不再造第二个消息。
		return nil, l.错误
	}
	if len(l.错误) > 0 {
		return 主.文章, l.错误
	}
	// 合并顺序：先依赖（深度优先），后主篇。
	合并 := &parse.Article{Name: 主.名}
	for _, p := range l.顺序 {
		if p == 主 {
			continue // 主篇自身在最后单独并，避免重复
		}
		合并.Sections = append(合并.Sections, p.文章.Sections...)
	}
	合并.Sections = append(合并.Sections, 主.文章.Sections...)
	// 重写主体：主篇与各被导入篇都可能有跨篇引用。
	for _, p := range append(l.顺序, 主) {
		for _, sec := range p.文章.Sections {
			重写段(sec, p, l)
		}
	}
	if len(l.错误) > 0 {
		return 合并, l.错误
	}
	return 合并, nil
}

type 加载器 struct {
	已载 map[string]*篇 // 绝对路径 → 篇
	篇表 map[string]*篇 // 篇名 → 篇（供跨篇校验）
	顺序 []*篇          // 依赖优先顺序
	栈  map[string]bool
	错误 []check.Error
}

// 读一篇 解析文件并递归处理它的导入段。
func (l *加载器) 读一篇(路径 string) (*篇, error) {
	abs, err := filepath.Abs(路径)
	if err != nil {
		abs = 路径
	}
	// 先查栈再查缓存：已载 是在**开始解析时**就登记的（下面 L109），
	// 所以「正在载入」和「已载完」在 已载 里长得一样。
	// 反过来的话，A→B→A 时第二跳命中的是 已载 的 A（还没解析完），
	// 环检测永远走不到，两篇互导静默通过（R-SER-341）。
	if l.栈[abs] {
		return nil, fmt.Errorf("导入成环：%s", 路径)
	}
	if p, ok := l.已载[abs]; ok {
		return p, nil
	}
	l.栈[abs] = true
	defer delete(l.栈, abs)

	data, err := os.ReadFile(路径)
	if err != nil {
		return nil, err
	}
	tokens, lexErrs := lex.New(string(data)).Tokenize()
	if len(lexErrs) > 0 {
		l.错误 = append(l.错误, check.Error{Message: lexErrs[0].Error()})
		return nil, nil
	}
	art, parseErrs := parse.New(tokens).Parse()
	if len(parseErrs) > 0 {
		l.错误 = append(l.错误, check.Error{Message: parseErrs[0].Error()})
		return nil, nil
	}
	p := &篇{名: art.Name, 路径: 路径, 文章: art, 导出: map[string]bool{}, 函数名: map[string]bool{}, 导入表: map[string]bool{}}
	l.已载[abs] = p
	for _, sec := range art.Sections {
		switch s := sec.(type) {
		case *parse.FunctionSection:
			p.函数名[s.Name] = true
		case *parse.GenericSection:
			p.函数名[s.Name] = true
		case *parse.ExportSection:
			for _, n := range s.Names {
				p.导出[n] = true
			}
		case *parse.ImportSection:
			for _, e := range s.Imports {
				名 := 篇名(e.Path)
				p.导入名 = append(p.导入名, 名)
				p.导入表[名] = true
				子路径, ok := 找篇文件(路径, e.Path)
				if !ok {
					l.错误 = append(l.错误, check.Error{Message: fmt.Sprintf("导入失败：《%s》找不到对应的篇文件（查过同目录与 std/）", 名)})
					continue
				}
				子, err := l.读一篇(子路径)
				if err != nil {
					l.错误 = append(l.错误, check.Error{Message: fmt.Sprintf("%v", err)})
					continue
				}
				if 子 == nil {
					continue
				}
				l.篇表[名] = 子
			}
		}
	}
	l.篇表[p.名] = p
	l.顺序 = append(l.顺序, p)
	return p, nil
}

// 篇名 去掉《》「」与 .serica 后缀，只留篇名。
func 篇名(s string) string {
	s = strings.Trim(s, "《》「」")
	s = strings.TrimSuffix(s, ".serica")
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	return s
}

// 找篇文件 按既定顺序查找被导入篇的源码文件。
func 找篇文件(发起路径, 导入项 string) (string, bool) {
	名 := 篇名(导入项)
	原 := strings.Trim(导入项, "「」")
	候选 := []string{
		filepath.Join(filepath.Dir(发起路径), 名+".serica"),
		filepath.Join("std", 名+".serica"),
		名 + ".serica",
		原,
		原 + ".serica",
	}
	for _, c := range 候选 {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c, true
		}
	}
	return "", false
}

// 声明类段：被导入篇里可并进主篇的段（§1.9.3 跨篇访问只到导出名）。
func 是声明段(sec parse.Section) bool {
	switch sec.(type) {
	case *parse.ConstSection, *parse.TypeSection, *parse.RecordSection,
		*parse.EnumSection, *parse.UnionSection, *parse.FunctionSection,
		*parse.GenericSection:
		return true
	}
	return false
}

// 重写段 把段内所有跨篇引用换成同篇引用，并做导出校验。
func 重写段(sec parse.Section, p *篇, l *加载器) {
	重写体 := func(体 []parse.Statement) {
		for _, st := range 体 {
			重写句(st, p, l)
		}
	}
	switch s := sec.(type) {
	case *parse.ConstSection:
		for i := range s.Entries {
			s.Entries[i].Value = 重写表达式(s.Entries[i].Value, p, l)
		}
	case *parse.FunctionSection:
		重写体(s.Body)
	case *parse.GenericSection:
		重写体(s.Body)
	case *parse.RuleSection:
		重写体(s.Body)
	case *parse.LoopSection:
		s.Condition = 重写表达式(s.Condition, p, l)
		重写体(s.Body)
	case *parse.MatchSection:
		s.Subject = 重写表达式(s.Subject, p, l)
		for i := range s.Cases {
			s.Cases[i].Pattern = 重写表达式(s.Cases[i].Pattern, p, l)
			重写体(s.Cases[i].Body)
		}
		if s.Fallback != nil {
			重写体(s.Fallback.Body)
		}
	case *parse.TrySection:
		重写体(s.Body)
		if s.Catch != nil {
			重写体(s.Catch.Body)
		}
		if s.Finally != nil {
			重写体(s.Finally.Body)
		}
	case *parse.ParallelSection:
		重写体(s.Body)
	case *parse.SystemSection:
		重写体(s.Body)
	case *parse.ThreadSection:
		重写体(s.Body)
	case *parse.ExampleSection:
		重写体(s.Body)
	case *parse.OutputSection:
		for i := range s.Values {
			s.Values[i] = 重写表达式(s.Values[i], p, l)
		}
	}
}

func 重写句(st parse.Statement, p *篇, l *加载器) {
	switch v := st.(type) {
	case *parse.AssignStmt:
		v.Index = 重写表达式(v.Index, p, l)
		v.Value = 重写表达式(v.Value, p, l)
	case *parse.IfStmt:
		v.Condition = 重写表达式(v.Condition, p, l)
		for _, s := range v.ThenBody {
			重写句(s, p, l)
		}
		for _, s := range v.ElseBody {
			重写句(s, p, l)
		}
	case *parse.LoopStmt:
		for _, s := range v.Body {
			重写句(s, p, l)
		}
	case *parse.ReturnStmt:
		v.Value = 重写表达式(v.Value, p, l)
	case *parse.ThrowStmt:
		v.Value = 重写表达式(v.Value, p, l)
	case *parse.AtomicStmt:
		v.Val = 重写表达式(v.Val, p, l)
	case *parse.ChannelStmt:
		v.Value = 重写表达式(v.Value, p, l)
	case *parse.CallStmt:
		for i := range v.Args {
			v.Args[i] = 重写表达式(v.Args[i], p, l)
		}
	case *parse.PrintStmt:
		for i := range v.Values {
			v.Values[i] = 重写表达式(v.Values[i], p, l)
		}
	case *parse.SystemStmt:
		for i := range v.Args {
			v.Args[i] = 重写表达式(v.Args[i], p, l)
		}
	case *parse.SectionStmt:
		重写段(v.Section, p, l)
	}
}

// 重写表达式 递归处理表达式；跨篇节点返回同篇节点（无位置信息，错误只带消息）。
func 重写表达式(e parse.Expr, p *篇, l *加载器) parse.Expr {
	if e == nil {
		return nil
	}
	switch v := e.(type) {
	case *parse.CrossRefExpr:
		for i := range v.Args {
			v.Args[i] = 重写表达式(v.Args[i], p, l)
		}
		if !p.导入表[v.Article] {
			l.错误 = append(l.错误, check.Error{Message: fmt.Sprintf("跨篇引用《%s》未在「导入：」段列出（§1.9.3）", v.Article)})
			return &parse.IdentRef{Name: v.Name}
		}
		if 目标, ok := l.篇表[v.Article]; ok && !目标.导出[v.Name] {
			l.错误 = append(l.错误, check.Error{Message: fmt.Sprintf("《%s》的「%s」未在导出段列出，跨篇访问判错（§1.9.4）", v.Article, v.Name)})
		}
		// 零参跨篇函数也要保持调用形态：退回 IdentRef 会被当成变量引用，
		// 类型推断随之落空（§1.9.3「《篇名》的 名」始终是访问）。
		是函数 := false
		if 目标, ok := l.篇表[v.Article]; ok {
			_, 是函数 = 目标.函数名[v.Name]
		}
		if 是函数 {
			return &parse.CallExpr{Name: v.Name, Args: v.Args}
		}
		return &parse.IdentRef{Name: v.Name}
	case *parse.IndexExpr:
		v.Target = 重写表达式(v.Target, p, l)
		v.Index = 重写表达式(v.Index, p, l)
	case *parse.CallExpr:
		for i := range v.Args {
			v.Args[i] = 重写表达式(v.Args[i], p, l)
		}
	case *parse.BinaryExpr:
		v.Left = 重写表达式(v.Left, p, l)
		v.Right = 重写表达式(v.Right, p, l)
	case *parse.UnaryExpr:
		v.Operand = 重写表达式(v.Operand, p, l)
	case *parse.ParenExpr:
		v.Inner = 重写表达式(v.Inner, p, l)
	case *parse.CastExpr:
		v.Value = 重写表达式(v.Value, p, l)
	case *parse.AddressExpr:
		v.Value = 重写表达式(v.Value, p, l)
	case *parse.DerefExpr:
		v.Value = 重写表达式(v.Value, p, l)
	case *parse.FieldExpr:
		v.Target = 重写表达式(v.Target, p, l)
	case *parse.CollectionExpr:
		v.Target = 重写表达式(v.Target, p, l)
		for i := range v.Args {
			v.Args[i] = 重写表达式(v.Args[i], p, l)
		}
	case *parse.ArrayLit:
		v.Len = 重写表达式(v.Len, p, l)
	case *parse.AllocExpr:
		v.Size = 重写表达式(v.Size, p, l)
	}
	return e
}
