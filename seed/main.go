package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"serica/seed/check"
	"serica/seed/convert"
	"serica/seed/emit"
	"serica/seed/lex"
	"serica/seed/lower"
	"serica/seed/parse"
	"serica/seed/rt"
	"serica/seed/sir"
)

func printUsage() {
	fmt.Fprintf(os.Stderr, `用法：serica <命令> [参数]

命令：
  lex   <文件>              输出 token 流
  check <文件>              词法 + 语法 + 名字 + 类型
  ir    <文件>              输出 IR 文本
  build <文件> -o <产物> --target <目标> [-O0|-O1|-O2]
  run   <文件> [--参数 …]   编译并运行
  fmt   <文件> [--check]    格式化
  doc   <文件>              生成阅读版（HTML）
  test  <目录>              跑例段
  pack  <目录>              打包
  lsp                       语言服务（stdio）

全局开关：
  --严格    禁止一切未定义行为，自举与 CI 必开
  --检查泄漏   运行时统计未释放块
  --无异常    裸机用，抛出变终止
  --启用自动内存 裸机打开 ARC
  --保留类型信息 保留泛型实例的类型名（调试用）
  --目标 <目标>   见手册 3.1
  --诊断格式 简/详 默认详（三行）
`)
}

func cmdLex(args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "错误：需要指定文件\n")
		os.Exit(1)
	}

	for _, filename := range args {
		source, err := os.ReadFile(filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "错误：无法读取文件 %s: %v\n", filename, err)
			os.Exit(1)
		}

		l := lex.New(string(source))
		tokens, errors := l.Tokenize()

		for _, e := range errors {
			fmt.Printf("%s\n", e.Error())
		}

		for _, tok := range tokens {
			fmt.Printf("%-20s %-15s L%d:C%d\n", tok.Type.String(), escapeString(tok.Literal), tok.Line, tok.Column)
		}
	}
}

func escapeString(s string) string {
	if s == "" {
		return "(空)"
	}
	// 转义特殊字符以便终端显示
	result := strings.ReplaceAll(s, "\n", "\\n")
	result = strings.ReplaceAll(result, "\t", "\\t")
	if len([]rune(result)) > 40 {
		runes := []rune(result)
		result = string(runes[:40]) + "…"
	}
	return result
}

func cmdCheck(args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "错误：需要指定文件\n")
		os.Exit(1)
	}
	for _, filename := range args {
		if _, ok := 解析一篇(filename); !ok {
			os.Exit(1)
		}
	}
}

// 解析一篇 依次跑词法、语法，把全部诊断打到 stdout；返回 nil 表示两层都通过。
func 解析一篇(filename string) (*parse.Article, bool) {
	source, err := os.ReadFile(filename)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：无法读取文件 %s: %v\n", filename, err)
		return nil, false
	}

	l := lex.New(string(source))
	tokens, errors := l.Tokenize()
	if len(errors) > 0 {
		for _, e := range errors {
			fmt.Printf("%s\n", e.Error())
		}
		return nil, false
	}

	p := parse.New(tokens)
	article, parseErrors := p.Parse()
	if len(parseErrors) > 0 {
		for _, e := range parseErrors {
			fmt.Printf("%s\n", e.Error())
		}
		return nil, false
	}

	if 诊断 := check.Names(article); len(诊断) > 0 {
		for _, e := range 诊断 {
			fmt.Printf("%s:%d:%d [%s] %s\n", filepath.Base(filename), e.Line, e.Column, e.Code(), e.Message)
		}
		return article, false
	}

	if 诊断 := check.Types(article); len(诊断) > 0 {
		for _, e := range 诊断 {
			fmt.Printf("%s:%d:%d [%s] %s\n", filepath.Base(filename), e.Line, e.Column, e.Code(), e.Message)
		}
		return article, false
	}

	fmt.Fprintf(os.Stderr, "%s: 词法 %d tokens，语法通过，名字通过，类型通过\n", filepath.Base(filename), len(tokens))
	return article, true
}

// cmdARC 打印 ARC 插入点（手册 §1.10.2 的五条规则）。
func cmdARC(args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "错误：需要指定文件\n")
		os.Exit(1)
	}
	fails := 0
	for _, filename := range args {
		article, ok := 解析一篇(filename)
		if !ok {
			fails++
			continue
		}
		fmt.Printf("%s：ARC 插入点\n", filepath.Base(filename))
		for _, n := range check.ARC(article) {
			fmt.Printf("  %s\n", n.String())
		}
	}
	if fails > 0 {
		os.Exit(1)
	}
}

func cmdAST(args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "错误：需要指定文件\n")
		os.Exit(1)
	}
	fails := 0
	for _, filename := range args {
		article, ok := 解析一篇(filename)
		if !ok {
			fails++
			continue
		}
		printAST(article, 0)
	}
	if fails > 0 {
		os.Exit(1)
	}
}

// 类型文本 在类型还没有尖括号时补上，避免打印出「〈〈整数〉〉」。
func 类型文本(t string) string {
	if strings.HasPrefix(t, "〈") {
		return t
	}
	return "〈" + t + "〉"
}

func printAST(article *parse.Article, indent int) {
	prefix := strings.Repeat("  ", indent)
	fmt.Printf("%s文章《%s》\n", prefix, article.Name)

	for _, section := range article.Sections {
		switch s := section.(type) {
		case *parse.ImportSection:
			fmt.Printf("%s  导入段：\n", prefix)
			for _, imp := range s.Imports {
				fmt.Printf("%s    %s", prefix, imp.Path)
				if imp.As != "" {
					fmt.Printf(" 例：%s", imp.As)
				}
				fmt.Println()
			}

		case *parse.ConstSection:
			fmt.Printf("%s  常数段：\n", prefix)
			for _, entry := range s.Entries {
				fmt.Printf("%s    %s", prefix, entry.Name)
				if entry.Value != nil {
					fmt.Printf(" 记为 %s", exprToString(entry.Value))
				}
				fmt.Println()
			}

		case *parse.TypeSection:
			fmt.Printf("%s  类型段：\n", prefix)
			for _, entry := range s.Entries {
				fmt.Printf("%s    %s", prefix, entry.Name)
				if entry.BaseType != "" {
					fmt.Print(类型文本(entry.BaseType))
				}
				if len(entry.Constraints) > 0 {
					fmt.Printf("（%s）", strings.Join(entry.Constraints, "、"))
				}
				fmt.Println()
			}

		case *parse.RecordSection:
			fmt.Printf("%s  记录段：\n", prefix)
			for _, entry := range s.Entries {
				fmt.Printf("%s    %s", prefix, entry.Name)
				if len(entry.Fields) > 0 {
					fmt.Printf("〈")
					for i, field := range entry.Fields {
						if i > 0 {
							fmt.Printf("、")
						}
						fmt.Printf("%s", field.Name)
						if field.TypeRef != "" {
							fmt.Print(类型文本(field.TypeRef))
						}
					}
					fmt.Printf("〉")
				}
				fmt.Println()
			}

		case *parse.EnumSection:
			fmt.Printf("%s  枚举段：\n", prefix)
			for _, entry := range s.Entries {
				fmt.Printf("%s    %s", prefix, entry.Name)
				if entry.Value != 0 {
					fmt.Printf(" = %d", entry.Value)
				}
				fmt.Println()
			}

		case *parse.UnionSection:
			fmt.Printf("%s  联合段：\n", prefix)
			for _, entry := range s.Entries {
				fmt.Printf("%s    %s", prefix, entry.Name)
				if entry.TypeRef != "" {
					fmt.Print(类型文本(entry.TypeRef))
				}
				fmt.Println()
			}

		case *parse.InputSection:
			fmt.Printf("%s  输入段：\n", prefix)
			for _, param := range s.Params {
				fmt.Printf("%s    %s", prefix, param.Name)
				if param.TypeRef != "" {
					fmt.Print(类型文本(param.TypeRef))
				}
				fmt.Println()
			}

		case *parse.SetSection:
			fmt.Printf("%s  设定段：\n", prefix)
			for _, entry := range s.Entries {
				fmt.Printf("%s    %s", prefix, entry.Name)
				if entry.TypeRef != "" {
					fmt.Print(类型文本(entry.TypeRef))
				}
				fmt.Println()
			}

		case *parse.ExportSection:
			fmt.Printf("%s  导出段：\n", prefix)
			for _, name := range s.Names {
				fmt.Printf("%s    %s", prefix, name)
			}

		case *parse.LockSection:
			fmt.Printf("%s  锁段：\n", prefix)
			for _, name := range s.Names {
				fmt.Printf("%s    %s", prefix, name)
			}

		case *parse.ThreadSection:
			fmt.Printf("%s  线程段：\n", prefix)
			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.ChannelSection:
			fmt.Printf("%s  通道段：\n", prefix)
			if s.TypeRef != "" {
				fmt.Printf("%s    元素类型〈%s〉\n", prefix, s.TypeRef)
			}

		case *parse.FunctionSection:
			fmt.Printf("%s  函数段：\n", prefix)
			fmt.Printf("%s    %s", prefix, s.Name)
			if len(s.Params) > 0 {
				fmt.Printf("（参数为〈")
				for i, param := range s.Params {
					if i > 0 {
						fmt.Printf("、")
					}
					fmt.Printf("%s", param.Name)
					if param.TypeRef != "" {
						fmt.Print(类型文本(param.TypeRef))
					}
				}
				fmt.Printf("〉")
			}
			if s.ResultType != "" {
				fmt.Printf(" 结果为%s", s.ResultType)
			}
			fmt.Println()

			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.GenericSection:
			fmt.Printf("%s  通用段：\n", prefix)
			fmt.Printf("%s    %s", prefix, s.Name)
			if len(s.TypeParams) > 0 {
				fmt.Printf("〈%s〉", strings.Join(s.TypeParams, "、"))
			}
			if len(s.Params) > 0 {
				fmt.Printf("（参数为〈")
				for i, param := range s.Params {
					if i > 0 {
						fmt.Printf("、")
					}
					fmt.Printf("%s", param.Name)
					if param.TypeRef != "" {
						fmt.Print(类型文本(param.TypeRef))
					}
				}
				fmt.Printf("〉")
			}
			if s.ResultType != "" {
				fmt.Printf(" 结果为%s", s.ResultType)
			}
			fmt.Println()

			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.RuleSection:
			fmt.Printf("%s  规则段：\n", prefix)
			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.LoopSection:
			fmt.Printf("%s  循环段：\n", prefix)
			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.MatchSection:
			fmt.Printf("%s  匹配段：\n", prefix)
			if s.Subject != nil {
				fmt.Printf("%s    匹配 %s\n", prefix, exprToString(s.Subject))
			}
			for _, case_ := range s.Cases {
				fmt.Printf("%s    情形：\n", prefix)
				for _, stmt := range case_.Body {
					printStatement(stmt, indent+3)
				}
			}
			if s.Fallback != nil {
				fmt.Printf("%s    其他：\n", prefix)
				for _, stmt := range s.Fallback.Body {
					printStatement(stmt, indent+3)
				}
			}

		case *parse.CaseSection:
			fmt.Printf("%s  情形段：\n", prefix)
			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.OtherSection:
			fmt.Printf("%s  其他段：\n", prefix)
			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.TrySection:
			fmt.Printf("%s  尝试段：\n", prefix)
			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.ErrorSection:
			fmt.Printf("%s  出错段：\n", prefix)
			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.FinallySection:
			fmt.Printf("%s  收尾段：\n", prefix)
			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.ParallelSection:
			fmt.Printf("%s  并行段：\n", prefix)
			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.SystemSection:
			fmt.Printf("%s  系统段：\n", prefix)
			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.AssemblySection:
			fmt.Printf("%s  汇编段：\n", prefix)
			if s.Code != "" {
				fmt.Printf("%s    %s\n", prefix, s.Code)
			}

		case *parse.ExampleSection:
			fmt.Printf("%s  例段：\n", prefix)
			for _, stmt := range s.Body {
				printStatement(stmt, indent+2)
			}

		case *parse.OutputSection:
			fmt.Printf("%s  输出段：\n", prefix)
			for _, expr := range s.Values {
				fmt.Printf("%s    %s\n", prefix, exprToString(expr))
			}

		default:
			fmt.Printf("%s  [未知段类型]\n", prefix)
		}
	}
}

func printStatement(stmt parse.Statement, indent int) {
	prefix := strings.Repeat("  ", indent)

	switch s := stmt.(type) {
	case *parse.AssignStmt:
		fmt.Printf("%s%s 记为 %s\n", prefix, s.Target, exprToString(s.Value))

	case *parse.IfStmt:
		fmt.Printf("%s如果 %s\n", prefix, exprToString(s.Condition))
		for _, stmt := range s.ThenBody {
			printStatement(stmt, indent+1)
		}
		if len(s.ElseBody) > 0 {
			fmt.Printf("%s否则：\n", prefix)
			for _, stmt := range s.ElseBody {
				printStatement(stmt, indent+1)
			}
		}

	case *parse.LoopStmt:
		fmt.Printf("%s循环：\n", prefix)
		for _, stmt := range s.Body {
			printStatement(stmt, indent+1)
		}

	case *parse.BreakStmt:
		if s.Kind == "停止" {
			fmt.Printf("%s停止循环\n", prefix)
		} else {
			fmt.Printf("%s跳过本次\n", prefix)
		}

	case *parse.ReturnStmt:
		if s.Value != nil {
			fmt.Printf("%s返回 %s\n", prefix, exprToString(s.Value))
		} else {
			fmt.Printf("%s返回\n", prefix)
		}

	case *parse.ThrowStmt:
		fmt.Printf("%s抛出 %s\n", prefix, exprToString(s.Value))

	case *parse.LockStmt:
		fmt.Printf("%s加锁 %s\n", prefix, s.Name)

	case *parse.UnlockStmt:
		fmt.Printf("%s解锁 %s\n", prefix, s.Name)

	case *parse.AtomicStmt:
		if s.Op == "加" {
			fmt.Printf("%s原子加 %s 换为 %s\n", prefix, s.Name, exprToString(s.Val))
		} else {
			fmt.Printf("%s原子换 %s 为 %s\n", prefix, s.Name, exprToString(s.Val))
		}

	case *parse.ChannelStmt:
		if s.Op == "发送" {
			fmt.Printf("%s发送 %s 到 %s\n", prefix, exprToString(s.Value), s.Ch)
		} else {
			fmt.Printf("%s接收 %s 从 %s\n", prefix, exprToString(s.Value), s.Ch)
		}

	case *parse.CallStmt:
		fmt.Printf("%s调用 %s(%s)\n", prefix, s.Name, exprListToString(s.Args))

	case *parse.PrintStmt:
		fmt.Printf("%s输出 %s\n", prefix, exprListToString(s.Values))

	case *parse.SystemStmt:
		fmt.Printf("%s系统调用 %s(%s)\n", prefix, s.Op, exprListToString(s.Args))

	default:
		fmt.Printf("%s[未知语句类型]\n", prefix)
	}
}

func exprToString(expr parse.Expr) string {
	if expr == nil {
		return "(空)"
	}

	switch e := expr.(type) {
	case *parse.NumberLit:
		return e.Value

	case *parse.TextLit:
		return "「" + e.Value + "」"

	case *parse.CharLit:
		return "'" + string(e.Value) + "'"

	case *parse.BoolLit:
		if e.Value {
			return "真"
		}
		return "假"

	case *parse.IdentRef:
		return e.Name

	case *parse.IndexExpr:
		return exprToString(e.Target) + "【" + exprToString(e.Index) + "】"

	case *parse.CallExpr:
		return e.Name + "(" + exprListToString(e.Args) + ")"

	case *parse.BinaryExpr:
		return exprToString(e.Left) + e.Op + exprToString(e.Right)

	case *parse.UnaryExpr:
		return e.Op + exprToString(e.Operand)

	case *parse.ParenExpr:
		return "（" + exprToString(e.Inner) + "）"

	case *parse.CastExpr:
		return e.TypeName + "转换(" + exprToString(e.Value) + ")"

	case *parse.AddressExpr:
		return "地址(" + exprToString(e.Value) + ")"

	case *parse.DerefExpr:
		return "取值(" + exprToString(e.Value) + ")"

	case *parse.FieldExpr:
		return exprToString(e.Target) + "的" + e.Field

	case *parse.EnumMemberExpr:
		return e.EnumName + "." + e.Member

	case *parse.CollectionExpr:
		return e.Op + "(" + exprToString(e.Target) + ", " + exprListToString(e.Args) + ")"

	case *parse.LabeledArg:
		return e.Label + "：" + exprToString(e.Value)

	case *parse.ArrayLit:
		return "数组〈" + e.TypeName + "〉〈" + exprToString(e.Len) + "〉"
	case *parse.AllocExpr:
		if e.Size != nil {
			return "申请内存(" + e.TypeName + ", " + exprToString(e.Size) + ")"
		}
		return "申请内存(" + e.TypeName + ")"

	case *parse.NullLit:
		return e.TypeName

	default:
		return "[未知表达式]"
	}
}

func exprListToString(exprs []parse.Expr) string {
	parts := make([]string, len(exprs))
	for i, expr := range exprs {
		parts[i] = exprToString(expr)
	}
	return strings.Join(parts, "、")
}

// cmdIR 产出 `.sir`（手册 T-M3-02）。用法：serica ir <file> [--layer 2] [-o out.sir]
func cmdIR(args []string) {
	层 := 2
	输出 := ""
	var 文件 string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--layer":
			if i+1 < len(args) {
				i++
				fmt.Sscanf(args[i], "%d", &层)
			}
		case "-o", "--output":
			if i+1 < len(args) {
				i++
				输出 = args[i]
			}
		default:
			文件 = args[i]
		}
	}
	if 文件 == "" {
		fmt.Println("用法：serica ir <file> [--layer 2] [-o out.sir]")
		os.Exit(2)
	}
	文章, ok := 解析一篇(文件)
	if !ok {
		os.Exit(1)
	}
	if 层 != 2 {
		fmt.Printf("第 %d 层尚未实现（M5 之后）\n", 层)
		os.Exit(1)
	}
	模块 := lower.Lower(文章)
	if 错误 := sir.Validate(模块); len(错误) > 0 {
		for _, e := range 错误 {
			fmt.Println(e.Error())
		}
		os.Exit(1)
	}
	文本 := sir.PrintModule(模块)
	if 输出 != "" {
		if err := os.WriteFile(输出, []byte(文本+"\n"), 0o644); err != nil {
			fmt.Printf("写文件失败：%v\n", err)
			os.Exit(1)
		}
		return
	}
	fmt.Print(文本)
	fmt.Println()
}

// cmdSIR 校验一个 `.sir` 文件（手册 T-M3-03）。
func cmdSIR(args []string) {
	if len(args) == 0 {
		fmt.Println("用法：serica sir <file.sir>")
		os.Exit(2)
	}
	源, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Printf("错误：无法读取文件 %s: %v\n", args[0], err)
		os.Exit(1)
	}
	根, 解析错 := sir.Parse(string(源))
	if len(解析错) > 0 {
		for _, e := range 解析错 {
			fmt.Printf("%s:%s\n", filepath.Base(args[0]), e.Error())
		}
		os.Exit(1)
	}
	if 诊断 := sir.Validate(根); len(诊断) > 0 {
		for _, e := range 诊断 {
			fmt.Printf("%s:%s\n", filepath.Base(args[0]), e.Error())
		}
		os.Exit(1)
	}
	fmt.Printf("%s: .sir 校验通过\n", filepath.Base(args[0]))
}

func cmdBuild(args []string) {
	if len(args) == 0 {
		fmt.Println("用法：serica build <file.serica> [--target llvm-ir] [-o out]")
		os.Exit(2)
	}
	文件 := args[0]
	目标 := "llvm-ir"
	输出 := ""
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--target":
			if i+1 < len(args) {
				目标 = args[i+1]
				i++
			}
		case "-o", "--output":
			if i+1 < len(args) {
				输出 = args[i+1]
				i++
			}
		}
	}
	switch 目标 {
	case "llvm-ir", "go", "c", "rust":
	default:
		fmt.Printf("目标 %s 尚未实现（M5 起逐目标补齐）\n", 目标)
		os.Exit(1)
	}
	文, 好 := 解析一篇(文件)
	if !好 {
		os.Exit(1)
	}
	根 := lower.Lower(文)
	if 诊断 := sir.Validate(根); len(诊断) > 0 {
		for _, e := range 诊断 {
			fmt.Printf("%s:%s\n", filepath.Base(文件), e.Error())
		}
		os.Exit(1)
	}
	if 目标 == "c" {
		源码, err := emit.EmitC(根)
		if err != nil {
			fmt.Printf("代码生成失败：%v\n", err)
			os.Exit(1)
		}
		if 输出 == "" {
			输出 = strings.TrimSuffix(filepath.Base(文件), ".serica")
		}
		if strings.HasSuffix(输出, ".c") {
			if err := os.WriteFile(输出, []byte(源码), 0o644); err != nil {
				fmt.Printf("写文件失败：%v\n", err)
				os.Exit(1)
			}
			fmt.Printf("%s: 已生成 C 源码\n", 输出)
			return
		}
		临时, err := os.MkdirTemp("", "serica-c-")
		if err != nil {
			fmt.Printf("建临时目录失败：%v\n", err)
			os.Exit(1)
		}
		defer os.RemoveAll(临时)
		源路径 := filepath.Join(临时, "prog.c")
		if err := os.WriteFile(源路径, []byte(源码), 0o644); err != nil {
			fmt.Printf("写 C 源码失败：%v\n", err)
			os.Exit(1)
		}
		cc, err := exec.LookPath("cc")
		if err != nil {
			fmt.Println("找不到 C 编译器")
			os.Exit(1)
		}
		命令 := exec.Command(cc, "-O1", "-o", 输出, 源路径)
		命令.Stderr = os.Stderr
		if err := 命令.Run(); err != nil {
			fmt.Printf("cc 失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s: 已生成可执行文件（C）\n", 输出)
		return
	}
	if 目标 == "rust" {
		源码, err := emit.EmitRust(根)
		if err != nil {
			fmt.Printf("代码生成失败：%v\n", err)
			os.Exit(1)
		}
		if 输出 == "" {
			输出 = strings.TrimSuffix(filepath.Base(文件), ".serica")
		}
		if strings.HasSuffix(输出, ".rs") {
			if err := os.WriteFile(输出, []byte(源码), 0o644); err != nil {
				fmt.Printf("写文件失败：%v\n", err)
				os.Exit(1)
			}
			fmt.Printf("%s: 已生成 Rust 源码\n", 输出)
			return
		}
		临时, err := os.MkdirTemp("", "serica-rs-")
		if err != nil {
			fmt.Printf("建临时目录失败：%v\n", err)
			os.Exit(1)
		}
		defer os.RemoveAll(临时)
		源路径 := filepath.Join(临时, "prog.rs")
		if err := os.WriteFile(源路径, []byte(源码), 0o644); err != nil {
			fmt.Printf("写 Rust 源码失败：%v\n", err)
			os.Exit(1)
		}
		rc, err := exec.LookPath("rustc")
		if err != nil {
			fmt.Println("找不到 rustc")
			os.Exit(1)
		}
		命令 := exec.Command(rc, "-O", "-o", 输出, 源路径)
		命令.Stderr = os.Stderr
		if err := 命令.Run(); err != nil {
			fmt.Printf("rustc 失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s: 已生成可执行文件（Rust）\n", 输出)
		return
	}
	if 目标 == "go" {
		源码, err := emit.EmitGo(根)
		if err != nil {
			fmt.Printf("代码生成失败：%v\n", err)
			os.Exit(1)
		}
		if 输出 == "" {
			输出 = strings.TrimSuffix(filepath.Base(文件), ".serica")
		}
		if strings.HasSuffix(输出, ".go") {
			if err := os.WriteFile(输出, []byte(源码), 0o644); err != nil {
				fmt.Printf("写文件失败：%v\n", err)
				os.Exit(1)
			}
			fmt.Printf("%s: 已生成 Go 源码\n", 输出)
			return
		}
		临时, err := os.MkdirTemp("", "serica-go-")
		if err != nil {
			fmt.Printf("建临时目录失败：%v\n", err)
			os.Exit(1)
		}
		defer os.RemoveAll(临时)
		源路径 := filepath.Join(临时, "prog.go")
		if err := os.WriteFile(源路径, []byte(源码), 0o644); err != nil {
			fmt.Printf("写 Go 源码失败：%v\n", err)
			os.Exit(1)
		}
		go工具, err := exec.LookPath("go")
		if err != nil {
			fmt.Println("找不到 go 工具链")
			os.Exit(1)
		}
		命令 := exec.Command(go工具, "build", "-o", 输出, 源路径)
		命令.Env = append(os.Environ(), "GO111MODULE=off", "GOFLAGS=")
		命令.Stderr = os.Stderr
		if err := 命令.Run(); err != nil {
			fmt.Printf("go build 失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s: 已生成可执行文件（Go）\n", 输出)
		return
	}
	ir, err := emit.Emit(根)
	if err != nil {
		fmt.Printf("代码生成失败：%v\n", err)
		os.Exit(1)
	}
	if 输出 == "" {
		输出 = strings.TrimSuffix(filepath.Base(文件), ".serica")
	}
	if strings.HasSuffix(输出, ".ll") {
		if err := os.WriteFile(输出, []byte(ir), 0o644); err != nil {
			fmt.Printf("写文件失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s: 已生成 LLVM IR\n", 输出)
		return
	}
	临时, err := os.MkdirTemp("", "serica-build-")
	if err != nil {
		fmt.Printf("建临时目录失败：%v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(临时)
	ll路径 := filepath.Join(临时, "prog.ll")
	rt路径 := filepath.Join(临时, "runtime.c")
	if err := os.WriteFile(ll路径, []byte(ir), 0o644); err != nil {
		fmt.Printf("写 IR 失败：%v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(rt路径, []byte(rt.Source()), 0o644); err != nil {
		fmt.Printf("写运行时失败：%v\n", err)
		os.Exit(1)
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		fmt.Println("找不到 clang；请先安装 LLVM 工具链")
		os.Exit(1)
	}
	命令 := exec.Command(clang, "-O1", "-o", 输出, ll路径, rt路径)
	命令.Stderr = os.Stderr
	if err := 命令.Run(); err != nil {
		fmt.Printf("clang 失败：%v\n", err)
		os.Exit(1)
	}
	fmt.Printf("%s: 已生成可执行文件\n", 输出)
}

func cmdRun(args []string) {
	fmt.Println("运行时尚未实现（M6）")
	os.Exit(1)
}

func cmdFmt(args []string) {
	fmt.Println("格式化器尚未实现（M5）")
	os.Exit(1)
}

func cmdDoc(args []string) {
	fmt.Println("文档生成器尚未实现（M5）")
	os.Exit(1)
}

func cmdPack(args []string) {
	fmt.Println("包管理器尚未实现（M5）")
	os.Exit(1)
}

func cmdLSP() {
	fmt.Println("语言服务尚未实现（M5）")
	os.Exit(1)
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]
	args := os.Args[2:]

	switch command {
	case "lex":
		cmdLex(args)
	case "check":
		cmdCheck(args)
	case "ast":
		cmdAST(args)
	case "arc":
		cmdARC(args)
	case "ir":
		cmdIR(args)
	case "sir":
		cmdSIR(args)
	case "build":
		cmdBuild(args)
	case "convert":
		cmdConvert(args)
	case "run":
		cmdRun(args)
	case "fmt":
		cmdFmt(args)
	case "doc":
		cmdDoc(args)
	case "test":
		os.Exit(cmdTest(args))
	case "pack":
		cmdPack(args)
	case "lsp":
		cmdLSP()
	case "gate":
		os.Exit(runGate(args))
	case "version":
		os.Exit(cmdVersion(args))
	default:
		fmt.Fprintf(os.Stderr, "未知命令：%s\n", command)
		printUsage()
		os.Exit(1)
	}
}

// cmdConvert 把其他语言源码转换成 Serica：serica convert <语言> <文件> [-o 输出]。
func cmdConvert(args []string) {
	if len(args) < 2 {
		fmt.Println("用法：serica convert <python|js|c|go> <文件> [-o 输出.serica]")
		os.Exit(1)
	}
	语言 := args[0]
	文件 := args[1]
	输出 := ""
	for i := 2; i < len(args); i++ {
		if args[i] == "-o" && i+1 < len(args) {
			输出 = args[i+1]
			i++
		}
	}
	var 源码 string
	var err error
	switch 语言 {
	case "python", "py":
		源码, err = convert.ConvertPython(文件)
	case "c":
		err = fmt.Errorf("C 前端尚未实现（T-M7-02）")
	case "js", "javascript":
		err = fmt.Errorf("JS 前端尚未实现（T-M7-03）")
	case "go":
		err = fmt.Errorf("Go 前端尚未实现（T-M7-04）")
	default:
		err = fmt.Errorf("不支持的语言：%s", 语言)
	}
	if err != nil {
		fmt.Printf("转换失败：%v\n", err)
		os.Exit(1)
	}
	if 输出 == "" {
		输出 = strings.TrimSuffix(filepath.Base(文件), filepath.Ext(文件)) + ".serica"
	}
	if err := os.WriteFile(输出, []byte(源码), 0o644); err != nil {
		fmt.Printf("写文件失败：%v\n", err)
		os.Exit(1)
	}
	fmt.Printf("%s: 已转换 %s → Serica\n", 文件, 语言)
}
