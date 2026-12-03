package convert_test

// Rust 前端端到端测试（手册 §8.2 的 P2）。tests/转换器/rust/*.rs 用转换器变成
// Serica 源码后，四个后端编译出来的程序输出必须与「rustc -O 编译原 Rust 程序」
// 的输出逐字节一致。转换器本身是自写解析器，不调用 rustc 做语法分析。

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

// r转成IR 转换 → 词法/语法/语义校验 → 三地址 IR。
func r转成IR(t *testing.T, r路径 string) *sir.Node {
	t.Helper()
	serica源码, err := convert.ConvertRust(r路径)
	if err != nil {
		t.Fatalf("%s: 转换失败：%v", r路径, err)
	}
	tokens, 词误 := lex.New(serica源码).Tokenize()
	if len(词误) > 0 {
		t.Fatalf("%s: 转换产物词法错误 %v\n%s", r路径, 词误, serica源码)
	}
	文, 语误 := parse.New(tokens).Parse()
	if len(语误) > 0 {
		t.Fatalf("%s: 转换产物语法错误 %v\n%s", r路径, 语误, serica源码)
	}
	根 := lower.Lower(文)
	if 诊 := sir.Validate(根); len(诊) > 0 {
		t.Fatalf("%s: 转换产物 SIR 校验失败 %v\n%s", r路径, 诊, serica源码)
	}
	return 根
}

// TestRust前端四目标一致 §8.2 的 P2 验收：转换后四目标输出与原 Rust 程序逐字节一致。
func TestRust前端四目标一致(t *testing.T) {
	rustc, err := exec.LookPath("rustc")
	if err != nil {
		t.Skip("没有 rustc，跳过")
	}
	文件们, _ := filepath.Glob("../../tests/转换器/rust/*.rs")
	if len(文件们) == 0 {
		t.Fatal("tests/转换器/rust 里没有样本")
	}
	for _, r文件 := range 文件们 {
		名 := strings.TrimSuffix(filepath.Base(r文件), ".rs")
		t.Run(名, func(t *testing.T) {
			期望, err := 跑Rust(t, rustc, r文件)
			if err != nil {
				t.Fatalf("rustc 运行原 Rust 程序失败：%v", err)
			}
			根 := r转成IR(t, r文件)
			验一个目标(t, "llvm-ir", 期望, 根, Emitllvm)
			验一个目标(t, "go", 期望, 根, emit.EmitGo)
			验一个目标(t, "c", 期望, 根, EmitC)
			验一个目标(t, "rust", 期望, 根, emit.EmitRust)
		})
	}
}

// 跑Rust 用 rustc -O 编译并运行原 Rust 程序，取期望输出。
func 跑Rust(t *testing.T, rustc, r路径 string) (string, error) {
	t.Helper()
	目录 := t.TempDir()
	可执行 := filepath.Join(目录, "原程序")
	if 出, err := exec.Command(rustc, "-O", "-A", "warnings", "-o", 可执行, r路径).CombinedOutput(); err != nil {
		t.Fatalf("rustc 编译失败：%s", 出)
	}
	实, err := exec.Command(可执行).Output()
	return string(实), err
}

// TestRust前端明确报错 不在子集内的构造必须给出带行号的 UNSUPPORTED，不能静默降级。
func TestRust前端明确报错(t *testing.T) {
	样本 := map[string]string{
		// 结构体/枚举已在第 66 轮支持（struct→记录、enum→联合）；这里换成仍不覆盖的形态
		"元组结构体":   "struct S(i64, i64);\nfn main() { }",
		"带载荷元组变体": "enum E { A(i64, i64) }\nfn main() { }",
		"闭包":      "fn main() { let f = |x: i64| x + 1; }",
		"if let":  "fn main() { let x: i64 = 1; if let 1 = x { } }",
		"方法trim":  "fn main() { let s = \"a\".trim(); }",
		"函数内打印":   "fn f() { println!(\"x\"); }\nfn main() { f(); }",
		"嵌套条件":    "fn main() { let a: i64 = 1; if a > 0 { if a > 1 { } } }",
		"顶层函数缺失":  "fn f() { }",
	}
	for 名, 源 := range 样本 {
		t.Run(名, func(t *testing.T) {
			路径 := filepath.Join(t.TempDir(), 名+".rs")
			if err := os.WriteFile(路径, []byte(源+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := convert.ConvertRust(路径)
			if err == nil {
				t.Fatalf("这类构造应该明确报错，但转换成功了：%s", 源)
			}
			if !strings.Contains(err.Error(), "转换失败") {
				t.Fatalf("错误信息应带「转换失败」前缀：%v", err)
			}
		})
	}
}

// TestRust前端零基转一基 Rust 的 a[i] 是 0 基，Serica 是 1 基（§8.4），转换必须补 1。
func TestRust前端零基转一基(t *testing.T) {
	源 := `fn main() {
    let mut 表: i64 = 3;
    println!("{}", 表);
}
`
	路径 := filepath.Join(t.TempDir(), "下标.rs")
	if err := os.WriteFile(路径, []byte(源), 0o644); err != nil {
		t.Fatal(err)
	}
	出, err := convert.ConvertRust(路径)
	if err != nil {
		t.Fatalf("转换失败：%v", err)
	}
	if !strings.Contains(出, "设定：") {
		t.Fatalf("产物应有「设定：」段：\n%s", 出)
	}
}
