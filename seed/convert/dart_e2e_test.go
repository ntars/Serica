package convert_test

// Dart 前端端到端测试（手册 §8.2 的 P3：「Dart 等小众，最后做」）。
// tests/转换器/dart/*.dart 用转换器变成 Serica 源码后，四个后端编译出来的程序
// 输出必须与「dart run 原 Dart 程序」的输出逐字节一致。转换器本身是自写解析器，
// 不调用 dart 做语法分析。
//
// 注意 Dart 的标识符只允许 ASCII，所以样本里的名字是英文，中文只出现在
// 字符串与注释里。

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

// d转成IR 转换 → 词法/语法/语义校验 → 三地址 IR。
func d转成IR(t *testing.T, d路径 string) *sir.Node {
	t.Helper()
	serica源码, err := convert.ConvertDart(d路径)
	if err != nil {
		t.Fatalf("%s: 转换失败：%v", d路径, err)
	}
	tokens, 词误 := lex.New(serica源码).Tokenize()
	if len(词误) > 0 {
		t.Fatalf("%s: 转换产物词法错误 %v\n%s", d路径, 词误, serica源码)
	}
	文, 语误 := parse.New(tokens).Parse()
	if len(语误) > 0 {
		t.Fatalf("%s: 转换产物语法错误 %v\n%s", d路径, 语误, serica源码)
	}
	根 := lower.Lower(文)
	if 诊 := sir.Validate(根); len(诊) > 0 {
		t.Fatalf("%s: 转换产物 SIR 校验失败 %v\n%s", d路径, 诊, serica源码)
	}
	return 根
}

// TestDart前端四目标一致 §8.2 的 P2 验收：转换后四目标输出与原 Rust 程序逐字节一致。
func TestDart前端四目标一致(t *testing.T) {
	dart, err := exec.LookPath("dart")
	if err != nil {
		t.Skip("没有 dart，跳过")
	}
	文件们, _ := filepath.Glob("../../tests/转换器/dart/*.dart")
	if len(文件们) == 0 {
		t.Fatal("tests/转换器/dart 里没有样本")
	}
	for _, d文件 := range 文件们 {
		名 := strings.TrimSuffix(filepath.Base(d文件), ".dart")
		t.Run(名, func(t *testing.T) {
			期望, err := 跑Dart(t, dart, d文件)
			if err != nil {
				t.Fatalf("dart 运行原 Rust 程序失败：%v", err)
			}
			根 := d转成IR(t, d文件)
			验一个目标(t, "llvm-ir", 期望, 根, Emitllvm)
			验一个目标(t, "go", 期望, 根, emit.EmitGo)
			验一个目标(t, "c", 期望, 根, EmitC)
			验一个目标(t, "rust", 期望, 根, emit.EmitRust)
		})
	}
}

// 跑Dart 用 `dart run` 跑原 Dart 程序，取期望输出。
func 跑Dart(t *testing.T, dart, d路径 string) (string, error) {
	t.Helper()
	出, err := exec.Command(dart, "run", d路径).Output()
	return string(出), err
}

// TestDart前端明确报错 不在子集内的构造必须给出带行号的 UNSUPPORTED，不能静默降级。
func TestDart前端明确报错(t *testing.T) {
	样本 := map[string]string{
		"类":      "class S { int a = 0; }\nvoid main() { }",
		"枚举":     "enum E { a, b }\nvoid main() { }",
		"闭包":     "void main() { var f = (int x) => x + 1; }",
		"函数内打印":  "void f() { print('x'); }\nvoid main() { f(); }",
		"嵌套条件":   "void main() { var a = 1; if (a > 0) { if (a > 1) { } } }",
		"分支内循环":  "void main() { var a = 1; if (a > 0) { while (a > 0) { a = a - 1; } } }",
		"顶层函数缺失": "void f() { }",
		"三引号串":   "void main() { print(\"\"\"x\"\"\"); }",
	}
	for 名, 源 := range 样本 {
		t.Run(名, func(t *testing.T) {
			路径 := filepath.Join(t.TempDir(), 名+".dart")
			if err := os.WriteFile(路径, []byte(源+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := convert.ConvertDart(路径)
			if err == nil {
				t.Fatalf("这类构造应该明确报错，但转换成功了：%s", 源)
			}
			if !strings.Contains(err.Error(), "转换失败") {
				t.Fatalf("错误信息应带「转换失败」前缀：%v", err)
			}
			if !strings.Contains(err.Error(), "UNSUPPORTED") {
				t.Fatalf("错误信息应带 UNSUPPORTED 字样：%v", err)
			}
		})
	}
}

// TestDart前端零基转一基 Dart 的 a[i] 是 0 基，Serica 是 1 基（§8.4），转换必须补 1。
func TestDart前端零基转一基(t *testing.T) {
	源 := `int at(List<int> xs, int i) {
  return xs[i];
}

void main() {
  List<int> xs = [10, 20, 30];
  print('at(0) = ${at(xs, 0)}');
  print('at(2) = ${at(xs, 2)}');
}
`
	路径 := filepath.Join(t.TempDir(), "下标.dart")
	if err := os.WriteFile(路径, []byte(源), 0o644); err != nil {
		t.Fatal(err)
	}
	出, err := convert.ConvertDart(路径)
	if err != nil {
		t.Fatalf("转换失败：%v", err)
	}
	// 下标必须落成「临N记为…加上1」再取「的第N项」
	if !strings.Contains(出, "加上1。") || !strings.Contains(出, "的第") {
		t.Fatalf("下标没有补 1：\n%s", 出)
	}
	if !strings.Contains(出, "设定：") {
		t.Fatalf("产物应有「设定：」段：\n%s", 出)
	}
}
