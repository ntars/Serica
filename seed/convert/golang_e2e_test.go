package convert_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"serica/seed/convert"
	"serica/seed/emit"
	"serica/seed/lex"
	"serica/seed/lower"
	"serica/seed/parse"
	"serica/seed/sir"
)

// go转成IR 转换并落到 sir。
func go转成IR(t *testing.T, go路径 string) *sir.Node {
	t.Helper()
	serica源码, err := convert.ConvertGo(go路径)
	if err != nil {
		t.Fatalf("%s: 转换失败：%v", go路径, err)
	}
	tokens, 词误 := lex.New(serica源码).Tokenize()
	if len(词误) > 0 {
		t.Fatalf("%s: 转换产物词法错误 %v\n%s", go路径, 词误, serica源码)
	}
	文, 语误 := parse.New(tokens).Parse()
	if len(语误) > 0 {
		t.Fatalf("%s: 转换产物语法错误 %v\n%s", go路径, 语误, serica源码)
	}
	根 := lower.Lower(文)
	if 诊 := sir.Validate(根); len(诊) > 0 {
		t.Fatalf("%s: 转换产物 SIR 校验失败 %v", go路径, 诊)
	}
	return 根
}

// TestGo前端四目标一致（T-M7-04）：tests/转换/go/*.go 转成 Serica 后，
// 四个后端编出来的程序输出必须与 `go run` 原程序逐字节一致。
func TestGo前端四目标一致(t *testing.T) {
	go工具, err := exec.LookPath("go")
	if err != nil {
		t.Skip("没有 go，跳过")
	}
	文件们, _ := filepath.Glob("../../tests/转换/go/*.go")
	if len(文件们) == 0 {
		t.Fatal("tests/转换/go 里没有样本")
	}
	for _, p := range 文件们 {
		名 := strings.TrimSuffix(filepath.Base(p), ".go")
		t.Run(名, func(t *testing.T) {
			期, err := exec.Command(go工具, "run", p).Output()
			if err != nil {
				t.Fatalf("go run 失败：%v", err)
			}
			根 := go转成IR(t, p)
			验一个目标(t, "llvm-ir", string(期), 根, Emitllvm)
			验一个目标(t, "go", string(期), 根, emit.EmitGo)
			验一个目标(t, "c", string(期), 根, EmitC)
			验一个目标(t, "rust", string(期), 根, emit.EmitRust)
		})
	}
}

// TestGo前端明确报错 超出子集的构造必须明确报错（带行号），不静默降级。
func TestGo前端明确报错(t *testing.T) {
	// 整篇性问题（如没有 main）没有具体行号。
	无行号表 := map[string]bool{"没有main": true, "没有输出": true, "末尾没有换行": true}
	用例 := []struct {
		名 string
		源 string
		含 string
	}{
		{"map", "package main\n\nfunc main() {\n\tm := map[string]int{}\n\t_ = m\n}\n", "map"},
		{"结构体", "package main\n\ntype 点 struct {\n\tX int\n}\n\nfunc main() {\n\tvar p 点\n\t_ = p\n}\n", "类型声明"},
		{"goroutine", "package main\n\nfunc 活() {}\n\nfunc main() {\n\tgo 活()\n}\n", "goroutine"},
		{"指针", "package main\n\nfunc main() {\n\tx := 1\n\tp := &x\n\t_ = p\n}\n", "取地址"},
		{"闭包", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tf := func() int { return 1 }\n\tfmt.Println(f())\n}\n", "闭包"},
		{"多返回值", "package main\n\nfunc 两() (int, int) {\n\treturn 1, 2\n}\n\nfunc main() {\n\t_ = 两\n}\n", "多返回值"},
		{"递归", "package main\n\nimport \"fmt\"\n\nfunc 阶乘(n int) int {\n\tif n <= 1 {\n\t\treturn 1\n\t}\n\treturn n * 阶乘(n-1)\n}\n\nfunc main() {\n\tfmt.Println(阶乘(3))\n}\n", "递归"},
		{"defer", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tdefer fmt.Println(1)\n}\n", "defer"},
		{"按位与", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(6 & 3)\n}\n", "按位"},
		{"浮点输出", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tx := 1.5\n\tfmt.Println(x)\n}\n", "小数"},
		{"sort.Slice", "package main\n\nimport \"sort\"\n\nfunc main() {\n\ta := []int{3, 1}\n\tsort.Slice(a, func(i, j int) bool { return a[i] < a[j] })\n}\n", "sort.Slice"},
		{"非字面量格式串", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tf := \"%d\\n\"\n\tfmt.Printf(f, 1)\n}\n", "格式串必须是字面量"},
		{"空白导入", "package main\n\nimport _ \"strings\"\n\nfunc main() {}\n", "不支持导入形式"},
		{"未白名单包", "package main\n\nimport \"os\"\n\nfunc main() {\n\t_ = os.Args\n}\n", "白名单"},
		{"切片表达式", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\ta := []int{1, 2, 3}\n\tb := a[0:2]\n\tfmt.Println(b)\n}\n", "切片表达式"},
		{"方法", "package main\n\nimport \"fmt\"\n\ntype 计数器 struct {\n\t值 int\n}\n\nfunc (c 计数器) 取() int { return c.值 }\n\nfunc main() {\n\tvar c 计数器\n\tfmt.Println(c.取())\n}\n", "不支持方法"},
		{"文本range", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\ts := \"你好\"\n\tfor i, r := range s {\n\t\tfmt.Println(i, r)\n\t}\n}\n", "range 只支持遍历"},
		{"定长数组", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tvar a [3]int\n\tfmt.Println(a[0])\n}\n", "定长数组"},
		{"文本下标", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\ts := \"abc\"\n\tfmt.Println(s[0])\n}\n", "不是切片"},
		{"小数v", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tx := 2.5\n\tfmt.Printf(\"%v\\n\", x)\n}\n", "%v 只支持"},
		{"fallthrough", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tn := 1\n\tswitch n {\n\tcase 1:\n\t\tfmt.Println(1)\n\t\tfallthrough\n\tcase 2:\n\t\tfmt.Println(2)\n\t}\n}\n", "fallthrough"},
		{"goto", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\ti := 0\n\tgoto 结束\n\n结束:\n\tfmt.Println(i)\n}\n", "goto"},
		{"没有main", "package main\n\nfunc 别的() {}\n", "没有 func main"},
		{"切片整体赋值", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\ta := []int{1}\n\tb := []int{2}\n\ta = b\n\tfmt.Println(a[0])\n}\n", "整体给切片"},
		{"没有输出", "package main\n\nfunc main() {\n}\n", "没有任何输出"},
		{"末尾没有换行", "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Print(\"没有换行\")\n}\n", "末尾没有换行"},
		{"嵌套过深带return", "package main\n\nimport \"fmt\"\n\nfunc 查(a int, b int) int {\n\tif a > 0 {\n\t\tif b > 0 {\n\t\t\tfmt.Println(a)\n\t\t\treturn 1\n\t\t}\n\t}\n\treturn 0\n}\n\nfunc main() {\n\tfmt.Println(查(1, 2))\n}\n", "return"},
	}
	for _, c := range 用例 {
		t.Run(c.名, func(t *testing.T) {
			目录 := t.TempDir()
			路径 := filepath.Join(目录, "样本.go")
			if err := 写文件(路径, c.源); err != nil {
				t.Fatal(err)
			}
			_, err := convert.ConvertGo(路径)
			if err == nil {
				t.Fatalf("%s：应当明确报错，却转换成功", c.名)
			}
			if !strings.Contains(err.Error(), "转换失败") {
				t.Fatalf("%s：错误信息应带「转换失败」前缀：%v", c.名, err)
			}
			if !strings.Contains(err.Error(), c.含) {
				t.Fatalf("%s：错误信息应提到「%s」：%v", c.名, c.含, err)
			}
			if !无行号表[c.名] && !strings.Contains(err.Error(), "行") {
				t.Fatalf("%s：错误信息应带行号：%v", c.名, err)
			}
		})
	}
}

// 写文件 把样本源码写到临时目录。
func 写文件(路径, 内容 string) error {
	return os.WriteFile(路径, []byte(内容), 0o644)
}

// TestGo转储 调试用：SERICA_转储=样本路径 go test -run TestGo转储 会把转换产物写到 /tmp。
func TestGo转储(t *testing.T) {
	路径 := os.Getenv("SERICA_转储")
	if 路径 == "" {
		t.Skip("设置 SERICA_转储=<某.go> 才转储")
	}
	源码, err := convert.ConvertGo(路径)
	if err != nil {
		t.Fatalf("转换失败：%v", err)
	}
	出 := filepath.Join(os.TempDir(), "dump.serica")
	if err := os.WriteFile(出, []byte(源码), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("已写出 %s（%d 行）", 出, len(strings.Split(源码, "\n")))
}
