// Package docgen 从 Serica AST 生成 Markdown 文档（手册 §3.2 的 doc 命令）。
//
// 手册只要求「生成文档」，没有规定版式；这里按段顺序输出篇名、导入、声明、
// 函数签名、规则与输出。只描述结构，不执行、不发射代码。
package docgen

import (
	"fmt"
	"strings"

	"serica/seed/parse"
)

// Generate 把一篇 AST 渲染成 Markdown。
func Generate(a *parse.Article) string {
	if a == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", a.Name)
	fmt.Fprintf(&b, "> 由 `serica doc` 从源码结构生成，共 %d 个段。\n\n", len(a.Sections))

	var 导入, 声明, 函数, 规则, 输出 []string
	for _, s := range a.Sections {
		行 := 段行(s)
		if 行 == "" {
			continue
		}
		switch s.(type) {
		case *parse.ImportSection:
			导入 = append(导入, 行)
		case *parse.FunctionSection, *parse.GenericSection:
			函数 = append(函数, 行)
		case *parse.RuleSection:
			规则 = append(规则, 行)
		case *parse.OutputSection:
			输出 = append(输出, 行)
		default:
			声明 = append(声明, 行)
		}
	}
	for _, 组 := range []struct {
		标题 string
		行们 []string
	}{
		{"导入", 导入}, {"声明", 声明}, {"函数与通用", 函数}, {"规则", 规则}, {"输出", 输出},
	} {
		if len(组.行们) == 0 {
			continue
		}
		fmt.Fprintf(&b, "## %s\n\n", 组.标题)
		for _, 行 := range 组.行们 {
			b.WriteString(行)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// 段行 把一段渲染成一行 Markdown 列表项；空串表示这段没有可展示的结构。
func 段行(s parse.Section) string {
	switch v := s.(type) {
	case *parse.ImportSection:
		return fmt.Sprintf("- 导入：`%s`\n", v.Name)
	case *parse.ConstSection:
		var 名们 []string
		for _, e := range v.Entries {
			名们 = append(名们, e.Name)
		}
		return fmt.Sprintf("- 常数：%s\n", 代码列(名们))
	case *parse.RecordSection:
		var 出 []string
		for _, e := range v.Entries {
			var 段们 []string
			for _, f := range e.Fields {
				段们 = append(段们, "`"+f.Name+"`"+类型(f.TypeRef))
			}
			出 = append(出, fmt.Sprintf("- 记录 `%s`：%s\n", e.Name, strings.Join(段们, "、")))
		}
		return strings.Join(出, "")
	case *parse.EnumSection:
		var 名们 []string
		for _, e := range v.Entries {
			名们 = append(名们, e.Name)
		}
		return fmt.Sprintf("- 枚举 `%s`：%s\n", v.Name, 代码列(名们))
	case *parse.UnionSection:
		var 名们 []string
		for _, e := range v.Entries {
			名们 = append(名们, e.Name)
		}
		return fmt.Sprintf("- 联合 `%s`：%s\n", v.Name, 代码列(名们))
	case *parse.InputSection:
		var 名们 []string
		for _, p := range v.Params {
			名们 = append(名们, "`"+p.Name+"`"+类型(p.TypeRef))
		}
		return fmt.Sprintf("- 输入：%s\n", 原样列(名们))
	case *parse.SetSection:
		var 名们 []string
		for _, e := range v.Entries {
			名们 = append(名们, "`"+e.Name+"`"+类型(e.TypeRef))
		}
		return fmt.Sprintf("- 设定：%s\n", 原样列(名们))
	case *parse.ExportSection:
		return fmt.Sprintf("- 导出：`%s`\n", v.Name)
	case *parse.LockSection:
		return fmt.Sprintf("- 锁：`%s`\n", v.Name)
	case *parse.ThreadSection:
		return fmt.Sprintf("- 线程：`%s`\n", v.Name)
	case *parse.ChannelSection:
		return fmt.Sprintf("- 通道：`%s`〈%s〉\n", v.Name, v.TypeRef)
	case *parse.FunctionSection:
		return fmt.Sprintf("- 函数 `%s`(%s) → `%s`\n", v.Name, 参数列(v.Params), 或空(v.ResultType))
	case *parse.GenericSection:
		return fmt.Sprintf("- 通用 `%s`〈%s〉(%s) → `%s`\n", v.Name, strings.Join(v.TypeParams, "、"), 参数列(v.Params), 或空(v.ResultType))
	case *parse.RuleSection:
		return fmt.Sprintf("- 规则：%d 条语句\n", len(v.Body))
	case *parse.OutputSection:
		return fmt.Sprintf("- 输出：%d 项\n", len(v.Values))
	}
	return ""
}

func 原样列(项们 []string) string { return strings.Join(项们, "、") }

func 代码列(名们 []string) string {
	var 出 []string
	for _, 名 := range 名们 {
		出 = append(出, "`"+名+"`")
	}
	return strings.Join(出, "、")
}

func 参数列(参们 []parse.FuncParam) string {
	var 出 []string
	for _, p := range 参们 {
		出 = append(出, "`"+p.Name+"`"+类型(p.TypeRef))
	}
	return strings.Join(出, "、")
}

// 类型 把类型引用补成尖括号写法；parse 产出的 TypeRef 通常已经带 `〈…〉`。
func 类型(t string) string {
	if strings.HasPrefix(t, "〈") {
		return t
	}
	return "〈" + t + "〉"
}

func 或空(s string) string {
	if s == "" {
		return "空"
	}
	return s
}
