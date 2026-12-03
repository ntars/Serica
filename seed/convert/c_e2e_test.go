package convert_test

// T-M7-02 C 前端端到端测试：tests/转换/c/*.c 用转换器变成 Serica 源码后，
// 四个后端编译出来的程序输出必须与「cc -O0 -std=c11 编译原 C 程序」的输出
// 逐字节一致。转换器本身是自写解析器，不调用外部 C 编译器做语法分析。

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

// c转成IR 转换 → 词法/语法/语义校验 → 三地址 IR。
func c转成IR(t *testing.T, c路径 string) *sir.Node {
	t.Helper()
	serica源码, err := convert.ConvertC(c路径)
	if err != nil {
		t.Fatalf("%s: 转换失败：%v", c路径, err)
	}
	tokens, 词误 := lex.New(serica源码).Tokenize()
	if len(词误) > 0 {
		t.Fatalf("%s: 转换产物词法错误 %v\n%s", c路径, 词误, serica源码)
	}
	文, 语误 := parse.New(tokens).Parse()
	if len(语误) > 0 {
		t.Fatalf("%s: 转换产物语法错误 %v\n%s", c路径, 语误, serica源码)
	}
	根 := lower.Lower(文)
	if 诊 := sir.Validate(根); len(诊) > 0 {
		t.Fatalf("%s: 转换产物 SIR 校验失败 %v\n%s", c路径, 诊, serica源码)
	}
	return 根
}

// TestC前端四目标一致（T-M7-02）。
func TestC前端四目标一致(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("没有 cc，跳过")
	}
	文件们, _ := filepath.Glob("../../tests/转换/c/*.c")
	if len(文件们) == 0 {
		t.Fatal("tests/转换/c 里没有样本")
	}
	for _, c文件 := range 文件们 {
		名 := strings.TrimSuffix(filepath.Base(c文件), ".c")
		t.Run(名, func(t *testing.T) {
			期望, err := 跑C(t, cc, c文件)
			if err != nil {
				t.Fatalf("cc 运行原 C 程序失败：%v", err)
			}
			根 := c转成IR(t, c文件)
			验一个目标(t, "llvm-ir", 期望, 根, Emitllvm)
			验一个目标(t, "go", 期望, 根, emit.EmitGo)
			验一个目标(t, "c", 期望, 根, EmitC)
			验一个目标(t, "rust", 期望, 根, emit.EmitRust)
		})
	}
}

// 跑C 用 cc -O0 -std=c11 编译并运行原 C 程序，取期望输出。
func 跑C(t *testing.T, cc, c路径 string) (string, error) {
	t.Helper()
	目录 := t.TempDir()
	可执行 := filepath.Join(目录, "原程序")
	if 出, err := exec.Command(cc, "-O0", "-std=c11", "-o", 可执行, c路径).CombinedOutput(); err != nil {
		t.Fatalf("cc 编译失败：%s", 出)
	}
	实, err := exec.Command(可执行).Output()
	return string(实), err
}

// TestC前端明确报错 不支持的构造必须给出带行号的错误，不能静默降级。
func TestC前端明确报错(t *testing.T) {
	样本 := map[string]string{
		"fallthrough": "int main(void) { int x = 1; switch (x) { case 1: x = 2; case 2: break; } return 0; }",
		"非字面量case":    "int main(void) { int x = 1, y = 2; switch (x) { case y: break; } return 0; }",
		"goto":        "int main(void) { goto 标签; 标签: return 0; }",
		"递归":          "int f(int n) { if (n <= 1) { return 1; } return n * f(n - 1); }\nint main(void) { return f(3); }",
		"scanf":       "int main(void) { int x = 0; scanf(\"%d\", &x); return 0; }",
		"浮点数组":        "int main(void) { double a[3]; a[0] = 1.0; return 0; }",
		"按位与":         "int main(void) { int a = 6 & 3; return a; }",
		"带参宏":         "#define M(x) ((x)+1)\nint main(void) { return M(1); }",
		"结构体指针成员":     "struct S { int a; };\nint main(void) { struct S s; struct S *p = &s; return p->a; }",
		"联合":          "union U { int a; };\nint main(void) { return 0; }",
		"指针运算":        "int main(void) { int x = 1; int *p = &x; return *p; }",
		"非字面量格式串":     "int main(void) { char *f = \"%d\"; printf(f, 1); return 0; }",
	}
	for 名, 源 := range 样本 {
		t.Run(名, func(t *testing.T) {
			路径 := filepath.Join(t.TempDir(), 名+".c")
			if err := os.WriteFile(路径, []byte(源+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := convert.ConvertC(路径)
			if err == nil {
				t.Fatalf("这类构造应该明确报错，但转换成功了：%s", 源)
			}
			if !strings.Contains(err.Error(), "转换失败") {
				t.Fatalf("错误信息应带「转换失败」前缀：%v", err)
			}
		})
	}
}
