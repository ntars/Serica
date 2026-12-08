package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"serica/seed/check"
	"serica/seed/convert"
	"serica/seed/diag"
	"serica/seed/docgen"
	"serica/seed/emit"
	"serica/seed/format"
	"serica/seed/lex"
	"serica/seed/link"
	"serica/seed/lower"
	"serica/seed/lsp"
	"serica/seed/packer"
	"serica/seed/parse"
	"serica/seed/rt"
	"serica/seed/sir"
)

func printUsage() {
	fmt.Fprintf(os.Stderr, `用法：serica <命令> [参数]

命令：
  lex   <文件>              输出 token 流
  check <文件>              词法 + 语法 + 名字 + 类型 + 语义
  ast   <文件>              输出可读 AST（手册 T-M1-04）
  ir    <文件>              输出三层 IR（见 --layer）
  sir   <文件>              输出 .sir 模块树
  arc   <文件>              输出 ARC 插入后的 IR
  build <文件> -o <产物> --target <目标> [-O0|-O1|-O2] [--检查泄漏] [--无异常]
  run   <文件> [--参数 …]   编译并运行
  convert <文件>            转换器（见 scripts/acceptance/converter*.sh）
  fmt   <文件> [--check]    格式化（§1.2.1：3.14 → 3．14）
  doc   <文件>              生成 Markdown 文档 [-o out.md]
  test  <目录>              跑例段 / 一致性套件
  pack  <目录>              打包成 .spkg
  lsp                       语言服务（stdio）
  version [--check]         版本，--check 核对 VERSION 文件
  words [--count]           词表计数（判据 3，总 115）
  symbols [--count]         符号表计数（判据 4，13 类）
  gate                      五项门禁
  perf  <文件> [--轮数 N]   性能门禁（§9.6：词法50ms/语法100ms/类型200ms/全链1s/内存100MB）
  acceptance [--seal]       验收台账（--seal 需 --确认）

已实现的开关：
  --target <目标>   llvm-ir | go | c | rust（build 与 run 共用）
  --参数 …          run 传给程序的命令行参数
  --profile <档>    std | bare（bare 退出码 2）
  --layer <层>      ir 的输出层（词法/语法/三地址）
  -o, --output <路径>  产物路径；扩展名决定是否只导出源码（.ll/.go/.c/.rs）
  --check           fmt/version 的核对模式
  --count           words/symbols 的计数模式
  --检查泄漏        build/run 时在入口尾部打印未释放块报告（§1.10.3）
  --无异常          build/run 时把「抛出」降级成「终止」、尝试段只留 body（§1.12.3）
  --确认            acceptance --seal 的人工确认位

手册提及但未给语义的开关（传了不生效，R-SER-312 已核实）：
  --保留类型信息（手册 L1754/L1828 各提及一次，未定义行为）
注：--严格 / --启用自动内存 / --诊断格式 / --目标 并非手册开关（R-SER-312 勘误）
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

// 解析一篇 依次跑词法、语法、导入链接、名字、类型、语义，把全部诊断打到 stdout；
// 返回非 nil 表示全层通过。
func 解析一篇(filename string) (*parse.Article, bool) {
	源码, _ := os.ReadFile(filename)
	article, 链接错 := link.Load(filename)
	if len(链接错) > 0 {
		for _, e := range 链接错 {
			打诊断(filename, 源码, e.Line, e.Column, e.Code(), e.Message)
		}
		return article, false
	}
	if article == nil {
		return nil, false
	}

	if 诊断 := check.Names(article); len(诊断) > 0 {
		for _, e := range 诊断 {
			打诊断(filename, 源码, e.Line, e.Column, e.Code(), e.Message)
		}
		return article, false
	}

	if 诊断 := check.Types(article); len(诊断) > 0 {
		for _, e := range 诊断 {
			打诊断(filename, 源码, e.Line, e.Column, e.Code(), e.Message)
		}
		return article, false
	}

	if 诊断 := check.Semantics(article); len(诊断) > 0 {
		for _, e := range 诊断 {
			打诊断(filename, 源码, e.Line, e.Column, e.Code(), e.Message)
		}
		return article, false
	}

	fmt.Fprintf(os.Stderr, "%s: 导入 %d 处，语法通过，名字通过，类型通过，语义通过\n", filepath.Base(filename), 数导入(article))
	return article, true
}

// 数导入 统计一篇里「导入：」段的项数，用于进度行。
func 数导入(art *parse.Article) int {
	n := 0
	for _, sec := range art.Sections {
		if s, ok := sec.(*parse.ImportSection); ok {
			n += len(s.Imports)
		}
	}
	return n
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
				fmt.Printf("%s    %s\n", prefix, name)
			}

		case *parse.LockSection:
			fmt.Printf("%s  锁段：\n", prefix)
			for _, name := range s.Names {
				fmt.Printf("%s    %s\n", prefix, name)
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
	目标 := "llvm-ir"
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
		case "--target":
			if i+1 < len(args) {
				i++
				目标 = args[i]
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
	// 三层 IR 各自可独立导出（手册 §2.2 / 判据 5 / R-SER-04）：
	//   L1 = Serica AST（本语言自己的树），L2 = .sir，L3 = 目标语言源码
	if 层 == 1 {
		printAST(文章, 0)
		return
	}
	模块 := lower.Lower(文章)
	if 层 == 3 {
		源码, err := 目标源码(模块, 目标)
		if err != nil {
			fmt.Printf("第 3 层生成失败：%v\n", err)
			os.Exit(1)
		}
		if 输出 != "" {
			if err := os.WriteFile(输出, []byte(源码), 0o644); err != nil {
				fmt.Printf("写文件失败：%v\n", err)
				os.Exit(1)
			}
			return
		}
		fmt.Print(源码)
		return
	}
	if 层 != 2 {
		fmt.Printf("第 %d 层不存在：三层 IR 只有 1（AST）/2（.sir）/3（目标源码）\n", 层)
		os.Exit(2)
	}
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
	// 参数顺序无关：标志与其值先行识别，剩下的第一个位置参数是源文件。
	文件 := ""
	目标 := "llvm-ir"
	配置 := "std"
	输出 := ""
	查泄漏 := false
	无异常 := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--target":
			if i+1 < len(args) {
				目标 = args[i+1]
				i++
			}
		case "--profile":
			if i+1 < len(args) {
				配置 = args[i+1]
				i++
			}
		case "-o", "--output":
			if i+1 < len(args) {
				输出 = args[i+1]
				i++
			}
		case "--检查泄漏":
			查泄漏 = true
		case "--无异常":
			无异常 = true
		default:
			if 文件 == "" && !strings.HasPrefix(args[i], "-") {
				文件 = args[i]
			}
		}
	}
	// `--检查泄漏`（手册 §1.10.3）：打开时发射器在入口尾部插运行时报告；发射后立刻复位。
	if 查泄漏 {
		emit.SetLeakCheck(true)
		defer emit.SetLeakCheck(false)
	}
	// `--无异常`（手册 §1.12.3）：抛出降级成终止、尝试段只留 body；降级后立刻复位。
	if 无异常 {
		lower.SetNoException(true)
		defer lower.SetNoException(false)
	}
	// §2.5 双 profile：std 是 v0.x 唯一可编译的 profile；bare 未实现时必须显式拒绝（R-SER-15）。
	switch 配置 {
	case "std":
	case "bare":
		fmt.Fprintln(os.Stderr, "错误：profile `bare` 在本版未实现。")
		fmt.Fprintln(os.Stderr, "      当前只有 `std` 可用：serica build --profile std")
		fmt.Fprintln(os.Stderr, "      原因与重新评估的前置条件见 docs/profile-bare.md")
		os.Exit(2)
	default:
		fmt.Fprintf(os.Stderr, "错误：未知 profile `%s`；本版只支持 std（bare 未实现，见 docs/profile-bare.md）\n", 配置)
		os.Exit(2)
	}
	if 文件 == "" {
		fmt.Println("用法：serica build <file.serica> [--target llvm-ir|go|c|rust] [--profile std] [-o out]")
		os.Exit(2)
	}
	switch 目标 {
	case "llvm-ir", "go", "c", "rust":
	default:
		fmt.Printf("目标 %s 未实现（本版支持 llvm-ir|go|c|rust）\n", 目标)
		os.Exit(2)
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
		源码, err := 目标源码(根, "c")
		if err != nil {
			fmt.Printf("代码生成失败：%v\n", err)
			os.Exit(1)
		}
		if 输出 == "" {
			输出 = 默认产物(文件)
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
		源码, err := 目标源码(根, "rust")
		if err != nil {
			fmt.Printf("代码生成失败：%v\n", err)
			os.Exit(1)
		}
		if 输出 == "" {
			输出 = 默认产物(文件)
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
		源码, err := 目标源码(根, "go")
		if err != nil {
			fmt.Printf("代码生成失败：%v\n", err)
			os.Exit(1)
		}
		if 输出 == "" {
			输出 = 默认产物(文件)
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
		输出 = 默认产物(文件)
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

// cmdRun 编译并运行（手册 §3.2 / §12.1：serica run <file> [--参数 …]）。
// 流程与 cmdBuild 的 llvm-ir 分支一致，只在最后一步执行产物并把退出码透传。
func cmdRun(args []string) {
	if len(args) == 0 {
		fmt.Println("用法：serica run <file.serica> [--target llvm-ir|go|c|rust] [--参数 …]")
		os.Exit(2)
	}
	文件 := args[0]
	// `--target` 是**本命令自己的**标志，不能像原来那样落进「程序参数」——
	// 否则 `serica run x --target go` 会把 --target 和 go 当成程序的两个参数，
	// 四个后端其实一个都没跑（全部走默认 llvm-ir）。验收脚本里的「四目标」
	// 检查因此一直假通过（R-SER-163）。
	目标 := "llvm-ir"
	var 程序参数 []string
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--target":
			if i+1 < len(args) {
				目标 = args[i+1]
				i++
			}
		case "--参数", "--":
			程序参数 = append(程序参数, args[i+1:]...)
			i = len(args)
		case "--检查泄漏", "--无异常":
			// 两个开关在下面统一处理
		default:
			程序参数 = append(程序参数, args[i])
		}
	}
	开关 := map[string]bool{}
	for _, a := range args {
		if a == "--检查泄漏" || a == "--无异常" {
			开关[a] = true
		}
	}
	if 开关["--检查泄漏"] {
		emit.SetLeakCheck(true)
		defer emit.SetLeakCheck(false)
	}
	if 开关["--无异常"] {
		lower.SetNoException(true)
		defer lower.SetNoException(false)
	}
	if _, err := os.Stat(文件); err != nil {
		fmt.Printf("错误：无法读取文件 %s: %v\n", 文件, err)
		os.Exit(1)
	}
	switch 目标 {
	case "llvm-ir":
	case "go", "c", "rust":
		// 非 LLVM 目标：借 cmdBuild 生成可执行文件再跑
		临时, err := os.MkdirTemp("", "serica-run-")
		if err != nil {
			fmt.Printf("建临时目录失败：%v\n", err)
			os.Exit(1)
		}
		defer os.RemoveAll(临时)
		产物 := filepath.Join(临时, "prog")
		// cmdBuild 的「已生成可执行文件」打在 stdout 上，会把运行结果的
		// 逐字节比对污染掉；构建期间的输出一律改道 stderr
		原Stdout := os.Stdout
		os.Stdout = os.Stderr
		cmdBuild([]string{文件, "--target", 目标, "-o", 产物})
		os.Stdout = 原Stdout
		运行 := exec.Command(产物, 程序参数...)
		运行.Stdout = os.Stdout
		运行.Stderr = os.Stderr
		运行.Stdin = os.Stdin
		if err := 运行.Run(); err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				os.Exit(ee.ExitCode())
			}
			fmt.Printf("运行失败：%v\n", err)
			os.Exit(1)
		}
		return
	default:
		fmt.Printf("目标 %s 未实现（本版支持 llvm-ir|go|c|rust）\n", 目标)
		os.Exit(2)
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
	ir, err := emit.Emit(根)
	if err != nil {
		fmt.Printf("代码生成失败：%v\n", err)
		os.Exit(1)
	}
	临时, err := os.MkdirTemp("", "serica-run-")
	if err != nil {
		fmt.Printf("建临时目录失败：%v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(临时)
	ll路径 := filepath.Join(临时, "prog.ll")
	rt路径 := filepath.Join(临时, "runtime.c")
	产物 := filepath.Join(临时, "prog")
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
	编译 := exec.Command(clang, "-O1", "-o", 产物, ll路径, rt路径)
	编译.Stderr = os.Stderr
	if err := 编译.Run(); err != nil {
		fmt.Printf("clang 失败：%v\n", err)
		os.Exit(1)
	}
	运行 := exec.Command(产物, 程序参数...)
	运行.Stdout = os.Stdout
	运行.Stderr = os.Stderr
	运行.Stdin = os.Stdin
	if err := 运行.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			os.Exit(ee.ExitCode())
		}
		fmt.Printf("运行失败：%v\n", err)
		os.Exit(1)
	}
}

func cmdFmt(args []string) {
	核对 := false
	var 文件们 []string
	for _, a := range args {
		switch a {
		case "--check", "-c":
			核对 = true
		default:
			文件们 = append(文件们, a)
		}
	}
	if len(文件们) == 0 {
		fmt.Fprintln(os.Stderr, "错误：需要指定文件（用法：serica fmt <file> [--check]）")
		os.Exit(1)
	}
	改数 := 0
	for _, 文件 := range 文件们 {
		源, err := os.ReadFile(文件)
		if err != nil {
			fmt.Fprintf(os.Stderr, "错误：无法读取文件 %s: %v\n", 文件, err)
			os.Exit(1)
		}
		新 := format.Format(string(源))
		if 新 == string(源) {
			if !核对 {
				fmt.Printf("%s：无需改动\n", 文件)
			}
			continue
		}
		改数++
		if 核对 {
			fmt.Printf("%s：需要格式化（serica fmt %s）\n", 文件, 文件)
			continue
		}
		if err := os.WriteFile(文件, []byte(新), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "错误：无法写入文件 %s: %v\n", 文件, err)
			os.Exit(1)
		}
		fmt.Printf("%s：已格式化\n", 文件)
	}
	if 核对 && 改数 > 0 {
		os.Exit(1)
	}
}

func cmdDoc(args []string) {
	var 文件 string
	var 输出 string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o", "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "错误：-o 需要指定输出文件")
				os.Exit(1)
			}
			i++
			输出 = args[i]
		default:
			文件 = args[i]
		}
	}
	if 文件 == "" {
		fmt.Fprintln(os.Stderr, "错误：需要指定文件（用法：serica doc <file> [-o out.md]）")
		os.Exit(1)
	}
	源码, err := os.ReadFile(文件)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：无法读取文件 %s: %v\n", 文件, err)
		os.Exit(1)
	}
	符, 词法错 := lex.New(string(源码)).Tokenize()
	if len(词法错) > 0 {
		for _, e := range 词法错 {
			fmt.Fprintf(os.Stderr, "%s: %v\n", 文件, e)
		}
		os.Exit(1)
	}
	篇, 语法错 := parse.New(符).Parse()
	if len(语法错) > 0 {
		for _, e := range 语法错 {
			fmt.Fprintf(os.Stderr, "%s: %v\n", 文件, e)
		}
		os.Exit(1)
	}
	文 := docgen.Generate(篇)
	if 输出 == "" {
		fmt.Print(文)
		return
	}
	if err := os.WriteFile(输出, []byte(文), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "错误：无法写入文件 %s: %v\n", 输出, err)
		os.Exit(1)
	}
	fmt.Printf("已生成 %s\n", 输出)
}

// cmdPerf 是手册 §9.6 的性能门禁：内置计时，报四段耗时加内存峰值。
// 用法：serica perf <file.serica> [--轮数 N]
func cmdPerf(args []string) {
	文件 := ""
	轮数 := 3
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--轮数":
			if i+1 < len(args) {
				i++
				fmt.Sscanf(args[i], "%d", &轮数)
			}
		default:
			if 文件 == "" && !strings.HasPrefix(args[i], "-") {
				文件 = args[i]
			}
		}
	}
	if 文件 == "" {
		fmt.Println("用法：serica perf <file.serica> [--轮数 N]")
		os.Exit(2)
	}
	源, err := os.ReadFile(文件)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：无法读取文件 %s: %v\n", 文件, err)
		os.Exit(1)
	}
	文本 := string(源)
	行数 := strings.Count(文本, "\n") + 1
	if 轮数 < 1 {
		轮数 = 1
	}

	var 词法最, 语法最, 类型最, 全链最 time.Duration
	var 峰值 uint64
	for 轮 := 0; 轮 < 轮数; 轮++ {
		var m0, m1 runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m0)

		起 := time.Now()
		符, 词法错 := lex.New(文本).Tokenize()
		耗 := time.Since(起)
		if 耗 > 词法最 {
			词法最 = 耗
		}
		if len(词法错) > 0 {
			fmt.Fprintf(os.Stderr, "%s: 词法错误 %d 处，无法测性能\n", 文件, len(词法错))
			os.Exit(1)
		}

		起 = time.Now()
		篇, 语法错 := parse.New(符).Parse()
		耗 = time.Since(起)
		if 耗 > 语法最 {
			语法最 = 耗
		}
		if len(语法错) > 0 {
			fmt.Fprintf(os.Stderr, "%s: 语法错误 %d 处，无法测性能\n", 文件, len(语法错))
			os.Exit(1)
		}

		起 = time.Now()
		_ = check.Types(篇)
		耗 = time.Since(起)
		if 耗 > 类型最 {
			类型最 = 耗
		}

		起 = time.Now()
		模 := lower.Lower(篇)
		if _, err := emit.Emit(模); err != nil {
			fmt.Fprintf(os.Stderr, "%s: 全链失败：%v\n", 文件, err)
			os.Exit(1)
		}
		耗 = time.Since(起)
		if 耗 > 全链最 {
			全链最 = 耗
		}

		runtime.ReadMemStats(&m1)
		if 用 := m1.HeapAlloc; 用 > 峰值 {
			峰值 = 用
		}
		_ = m0
	}

	判 := func(名 string, 实 time.Duration, 阈 time.Duration) bool {
		毫秒 := float64(实.Microseconds()) / 1000
		标 := "OK"
		if 实 > 阈 {
			标 = "超标"
		}
		fmt.Printf("%-14s %8.2f ms  阈值 %6.0f ms  %s\n", 名, 毫秒, 阈.Seconds()*1000, 标)
		return 实 <= 阈
	}
	fmt.Printf("（样本 %s：%d 行，取 %d 轮最大值）\n", filepath.Base(文件), 行数, 轮数)
	好 := 判("词法", 词法最, 50*time.Millisecond)
	好 = 判("语法", 语法最, 100*time.Millisecond) && 好
	好 = 判("类型检查", 类型最, 200*time.Millisecond) && 好
	好 = 判("全链编译", 全链最, time.Second) && 好

	兆 := float64(峰值) / (1024 * 1024)
	内存标 := "OK"
	if 兆 > 100 {
		内存标 = "超标"
		好 = false
	}
	fmt.Printf("%-14s %8.1f MB  阈值  100 MB  %s\n", "内存峰值", 兆, 内存标)
	if !好 {
		os.Exit(1)
	}
}

func cmdPack(args []string) {
	// 用法：
	//   serica pack <目录> [-o 包文件]     打包（默认 <目录名>.spkg）
	//   serica pack --检查 <包文件>        校验包完整性
	//   serica pack --解包 <包文件> <目录> 解包
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "用法：serica pack <目录> [-o 包.spkg]\n")
		fmt.Fprintf(os.Stderr, "      serica pack --检查 <包.spkg>\n")
		fmt.Fprintf(os.Stderr, "      serica pack --解包 <包.spkg> <目录>\n")
		os.Exit(2)
	}
	if args[0] == "--检查" {
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "错误：--检查 需要包文件\n")
			os.Exit(2)
		}
		清, 问题, err := packer.Verify(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "包不可用：%v\n", err)
			os.Exit(1)
		}
		if len(问题) > 0 {
			for _, q := range 问题 {
				fmt.Println("损坏：" + q)
			}
			os.Exit(1)
		}
		fmt.Printf("%s：格式 %s，包名 %s，%d 个文件，完整性通过\n",
			filepath.Base(args[1]), 清.Schema, 清.Name, len(清.Files))
		return
	}
	if args[0] == "--解包" {
		if len(args) < 3 {
			fmt.Fprintf(os.Stderr, "错误：--解包 需要包文件与目标目录\n")
			os.Exit(2)
		}
		清, 写出, err := packer.Unpack(args[1], args[2])
		if err != nil {
			fmt.Fprintf(os.Stderr, "解包失败：%v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s → %s：%d 个文件\n", 清.Name, args[2], len(写出))
		return
	}
	目录 := args[0]
	输出 := ""
	for i := 1; i < len(args); i++ {
		if args[i] == "-o" && i+1 < len(args) {
			输出 = args[i+1]
			i++
		}
	}
	清, err := packer.Pack(目录, 输出)
	if err != nil {
		fmt.Fprintf(os.Stderr, "打包失败：%v\n", err)
		os.Exit(1)
	}
	总 := 0
	for _, f := range 清.Files {
		总 += f.Bytes
	}
	if 输出 == "" {
		输出 = 清.Name + ".spkg"
	}
	fmt.Printf("%s：%d 个文件，%d 字节 → %s\n", 清.Name, len(清.Files), 总, 输出)
}

func cmdLSP() {
	// LSP over stdio：诊断走与 `serica check` 同一条管线。
	// 不打印任何东西到 stdout（那是协议通道）；错误只走 stderr。
	if err := lsp.Run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "lsp：%v\n", err)
		os.Exit(1)
	}
}

// 默认产物 省略 -o 时的输出路径：落 bin/，不污染仓库根目录（R-SER-14 编译产物不入库）。
func 默认产物(文件 string) string {
	名 := strings.TrimSuffix(filepath.Base(文件), ".serica")
	if err := os.MkdirAll("bin", 0o755); err != nil {
		return 名
	}
	return filepath.Join("bin", 名)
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
	case "perf":
		cmdPerf(args)
	case "gate":
		os.Exit(runGate(args))
	case "version":
		os.Exit(cmdVersion(args))
	case "words":
		os.Exit(cmdWords(args))
	case "symbols":
		os.Exit(cmdSymbols(args))
	case "acceptance":
		os.Exit(cmdAcceptance(args))
	default:
		fmt.Fprintf(os.Stderr, "未知命令：%s\n", command)
		printUsage()
		os.Exit(1)
	}
}

// cmdConvert 把其他语言源码转换成 Serica：serica convert <语言> <文件> [-o 输出]。
func cmdConvert(args []string) {
	if len(args) < 2 {
		fmt.Println("用法：serica convert <python|js|c|go|rust|dart> <文件> [-o 输出.serica]")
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
		源码, err = convert.ConvertC(文件)
	case "js", "javascript":
		源码, err = convert.ConvertJS(文件)
	case "go":
		源码, err = convert.ConvertGo(文件)
	case "rust", "rs":
		源码, err = convert.ConvertRust(文件)
	case "dart":
		源码, err = convert.ConvertDart(文件)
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

// 打诊断 按手册 §9.3 输出一条三行诊断（码位/显示列/建议）。
// check 层不带行列（AST 无位置，R-SER-38），此时 `行:列` 记 0:0，第二段退化为位置提示。
func 打诊断(filename string, 源码 []byte, 行, 列 int, 码, 消息 string) {
	if 行2, 列2, 纯 := diag.SplitPos(消息); 行2 > 0 {
		行, 列, 消息 = 行2, 列2, 纯
	}
	fmt.Print(diag.ThreeLines(filepath.Base(filename), 源码, 行, 列, 码, 消息))
}

// 目标源码 把 L2 模块发射成 L3 目标语言源码（手册 §2.2 的 L3 层）。
func 目标源码(模块 *sir.Node, 目标 string) (string, error) {
	// 发射期的降级提示统一打到 stderr：段被跳过时必须让人看得见（§1.4.6）
	emit.Warnings = nil
	defer func() {
		for _, w := range emit.Warnings {
			fmt.Fprintf(os.Stderr, "提示：%s\n", w)
		}
	}()
	switch 目标 {
	case "llvm-ir", "llvm", "":
		return emit.Emit(模块)
	case "go":
		return emit.EmitGo(模块)
	case "c":
		return emit.EmitC(模块)
	case "rust":
		return emit.EmitRust(模块)
	}
	return "", fmt.Errorf("未知目标「%s」：llvm-ir / go / c / rust", 目标)
}
