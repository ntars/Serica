package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"serica/seed/lex"
	"serica/seed/parse"
)

// 用例 是 cases.json 里的一条一致性用例。
// 说明：cases.json 的数组键名历史上叫「正例」，但里面同时装了 60 条反例，属历史命名，不去改动数据结构语义。
type 用例 struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`   // lex / parse / check / error
	File          string `json:"file"`   // 相对一致性目录
	Expect        string `json:"expect"` // ok / error
	ErrorContains string `json:"error_contains"`
	Layer         string `json:"layer"` // 词法/语法/名字/类型/语义
	Skip          string `json:"跳过"`    // 非空则挂起，原因写在这里（规格冲突等），计入「跳过」
}

type 套件 struct {
	Total      int      `json:"total"`
	Note       string   `json:"note"`
	LayerOrder []string `json:"层序"`
	Cases      []用例     `json:"正例"`
}

// 层序 是全套件判定的推进顺序（手册 §5.4 的错误码分段顺序）。
var 层序 = []string{"词法", "语法", "名字", "类型", "语义"}

// 层已实现 决定某层是否已被实现，未实现的层出 SKIP 而不是 FAIL。
// M0–M1 只实现到语法层；名字层随 M2 打开，类型层随 M2 打开，语义层随 M3 打开。
var 层已实现 = map[string]bool{
	"词法": true,
	"语法": true,
}

func cmdTest(args []string) int {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "错误：需要指定测试目录\n")
		return 1
	}
	dir := ""
	only := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--layer":
			if i+1 < len(args) {
				only = args[i+1]
				i++
			}
		default:
			if dir == "" {
				dir = args[i]
			}
		}
	}
	if dir == "" {
		fmt.Fprintf(os.Stderr, "错误：需要指定测试目录\n")
		return 1
	}

	s, err := 载入套件(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 1
	}
	if s.Total != len(s.Cases) {
		fmt.Printf("警告：cases.json 的 total=%d 与实际条目 %d 不一致\n", s.Total, len(s.Cases))
	}

	按层 := map[string]int{}
	for _, c := range s.Cases {
		按层[c.Layer]++
	}
	var 统计 []string
	for _, l := range 层序 {
		if n, ok := 按层[l]; ok {
			统计 = append(统计, fmt.Sprintf("%s %d", l, n))
		}
	}
	fmt.Printf("套件 %s：条目 %d（%s）\n", dir, len(s.Cases), strings.Join(统计, "，"))

	通过, 失败, 跳过 := 0, 0, 0
	var 失败清单, 挂起清单 []string
	for _, c := range s.Cases {
		if c.Skip != "" {
			跳过++
			挂起清单 = append(挂起清单, fmt.Sprintf("  %s %s：%s", c.ID, c.File, c.Skip))
			continue
		}
		if !层已实现[c.Layer] || (only != "" && c.Layer != only) {
			跳过++
			continue
		}
		ok, msg := 跑一条(dir, c)
		if ok {
			通过++
		} else {
			失败++
			失败清单 = append(失败清单, fmt.Sprintf("  %s %s（%s）：%s", c.ID, c.File, c.Layer, msg))
		}
	}

	for _, line := range 挂起清单 {
		fmt.Println("挂起" + line)
	}
	for _, line := range 失败清单 {
		fmt.Println(line)
	}
	fmt.Printf("\n通过 %d / 运行 %d（跳过 %d，失败 %d）\n", 通过, 通过+失败, 跳过, 失败)
	if 失败 > 0 {
		return 1
	}
	if 通过 == 0 {
		fmt.Println("警告：0 条用例被执行，不算通过")
		return 1
	}
	return 0
}

func 载入套件(dir string) (*套件, error) {
	path := filepath.Join(dir, "cases.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读不到 %s：%v", path, err)
	}
	var s 套件
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("解析 %s 失败：%v", path, err)
	}
	if len(s.LayerOrder) > 0 {
		层序 = s.LayerOrder
	}
	// 未标注层的用例按 kind 推断，推断不出则记为语义层（最后才跑）
	for i := range s.Cases {
		if s.Cases[i].Layer != "" {
			continue
		}
		switch s.Cases[i].Kind {
		case "lex":
			s.Cases[i].Layer = "词法"
		case "parse", "check":
			s.Cases[i].Layer = "语法"
		default:
			s.Cases[i].Layer = "语义"
		}
	}
	sort.SliceStable(s.Cases, func(i, j int) bool { return s.Cases[i].Layer < s.Cases[j].Layer })
	return &s, nil
}

// 跑一条 执行单条用例。返回 (是否与预期一致, 说明)。
func 跑一条(dir string, c 用例) (bool, string) {
	path := filepath.Join(dir, c.File)
	source, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Sprintf("读不到文件：%v", err)
	}

	l := lex.New(string(source))
	tokens, lexErrs := l.Tokenize()

	var 消息 []string
	for _, e := range lexErrs {
		消息 = append(消息, e.Error())
	}

	// 词法层用例只跑词法；其余层继续跑语法分析（词法已有错时也要收集语法消息，
	// 否则「函数：f，参数为甲」这类同时含词法/语法缺陷的反例会丢信息）
	if c.Layer != "词法" {
		p := parse.New(tokens)
		_, parseErrs := p.Parse()
		for _, e := range parseErrs {
			消息 = append(消息, e.Error())
		}
	}

	switch c.Expect {
	case "ok":
		if len(消息) > 0 {
			return false, "预期通过，实际报错：" + 消息[0]
		}
		return true, ""
	case "error":
		if len(消息) == 0 {
			return false, "预期报错，实际未报错"
		}
		if c.ErrorContains == "" {
			return true, ""
		}
		for _, m := range 消息 {
			if strings.Contains(m, c.ErrorContains) {
				return true, ""
			}
		}
		return false, fmt.Sprintf("预期错误含「%s」，实际为：%s", c.ErrorContains, 消息[0])
	default:
		return false, "未知 expect：" + c.Expect
	}
}
