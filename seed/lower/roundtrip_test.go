package lower

import (
	"os"
	"path/filepath"
	"testing"

	"serica/seed/check"
	"serica/seed/lex"
	"serica/seed/parse"
	"serica/seed/sir"
)

// 读一篇 把源文件读到 AST（语法/名字/类型都干净才返回）。
func 读一篇(t *testing.T, 路径 string) *parse.Article {
	t.Helper()
	源, err := os.ReadFile(路径)
	if err != nil {
		t.Fatalf("读文件失败 %s：%v", 路径, err)
	}
	记号, 词法错 := lex.New(string(源)).Tokenize()
	if len(词法错) > 0 {
		t.Fatalf("%s 词法错误：%v", 路径, 词法错[0])
	}
	文章, 语法错 := parse.New(记号).Parse()
	if len(语法错) > 0 {
		t.Fatalf("%s 语法错误：%v", 路径, 语法错[0])
	}
	if d := check.Names(文章); len(d) > 0 {
		t.Fatalf("%s 名字错误：%v", 路径, d[0])
	}
	if d := check.Types(文章); len(d) > 0 {
		t.Fatalf("%s 类型错误：%v", 路径, d[0])
	}
	return 文章
}

// TestRoundTrip全部示例 覆盖 T-M3-01 / T-M3-02 验收：每个示例都能降级成
// `.sir`，`.sir` 能重新读回，且重打印与原文本完全相同。
func TestRoundTrip全部示例(t *testing.T) {
	样例, err := filepath.Glob("../../tests/示例/*.serica")
	if err != nil || len(样例) == 0 {
		t.Fatalf("找不到示例：%v", err)
	}
	for _, 路径 := range 样例 {
		文章 := 读一篇(t, 路径)
		模块 := Lower(文章)
		if d := sir.Validate(模块); len(d) > 0 {
			t.Errorf("%s 生成的 .sir 自身校验失败：%v", filepath.Base(路径), d[0])
			continue
		}
		一 := sir.PrintModule(模块)
		回, 错 := sir.Parse(一)
		if len(错) > 0 {
			t.Errorf("%s 的 .sir 读不回：%v", filepath.Base(路径), 错[0])
			continue
		}
		二 := sir.PrintModule(回)
		if 一 != 二 {
			t.Errorf("%s 的 .sir round-trip 不一致。\n原：\n%s\n重打印：\n%s", filepath.Base(路径), 一, 二)
		}
	}
}
