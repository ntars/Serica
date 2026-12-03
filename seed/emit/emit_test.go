package emit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"serica/seed/lex"
	"serica/seed/lower"
	"serica/seed/parse"
	"serica/seed/rt"
	"serica/seed/sir"
)

// Test示例编译运行 用 clang 把每个示例编译成可执行文件，输出与 .expected 逐字节比对（T-M4-01..03）。
func Test示例编译运行(t *testing.T) {
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("没有 clang，跳过")
	}
	文件们, _ := filepath.Glob("../../tests/示例/*.serica")
	if len(文件们) == 0 {
		t.Fatal("没找到示例")
	}
	临时 := t.TempDir()
	rt路径 := filepath.Join(临时, "runtime.c")
	if err := os.WriteFile(rt路径, []byte(rt.Source()), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range 文件们 {
		源码, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		词 := lex.New(string(源码))
		tokens, 词误 := 词.Tokenize()
		if len(词误) > 0 {
			t.Fatalf("%s: 词法错误 %v", f, 词误)
		}
		文, 语误 := parse.New(tokens).Parse()
		if len(语误) > 0 {
			t.Fatalf("%s: 语法错误 %v", f, 语误)
		}
		根 := lower.Lower(文)
		ir, err := Emit(根)
		if err != nil {
			t.Fatalf("%s: 发射失败 %v", f, err)
		}
		ll := filepath.Join(临时, "p.ll")
		if err := os.WriteFile(ll, []byte(ir), 0o644); err != nil {
			t.Fatal(err)
		}
		可执行 := filepath.Join(临时, "p")
		命 := exec.Command(clang, "-O1", "-o", 可执行, ll, rt路径)
		if 输出, err := 命.CombinedOutput(); err != nil {
			t.Fatalf("%s: clang 失败：%s", f, 输出)
		}
		实, err := exec.Command(可执行).Output()
		if err != nil {
			t.Fatalf("%s: 运行失败 %v", f, err)
		}
		期, err := os.ReadFile(filepath.Join("../../tests/示例", filepath.Base(f[:len(f)-len(".serica")])+".expected"))
		if err != nil {
			t.Fatalf("%s: 缺 .expected", f)
		}
		if string(实) != string(期) {
			t.Fatalf("%s: 输出不一致\n实际：%q\n期望：%q", f, string(实), string(期))
		}
	}
}

// TestGo目标示例 用 go 工具链把 10 个示例编成可执行文件，输出与 .expected 比对（T-M5-03）。
func TestGo目标示例(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("没有 go 工具链，跳过")
	}
	文件们, _ := filepath.Glob("../../tests/示例/*.serica")
	for _, f := range 文件们 {
		源码, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		词 := lex.New(string(源码))
		tokens, 词误 := 词.Tokenize()
		if len(词误) > 0 {
			t.Fatalf("%s: 词法错误 %v", f, 词误)
		}
		文, 语误 := parse.New(tokens).Parse()
		if len(语误) > 0 {
			t.Fatalf("%s: 语法错误 %v", f, 语误)
		}
		目标源码, err := EmitGo(lower.Lower(文))
		if err != nil {
			t.Fatalf("%s: 生成失败 %v", f, err)
		}
		目录 := t.TempDir()
		go文件 := filepath.Join(目录, "prog.go")
		if err := os.WriteFile(go文件, []byte(目标源码), 0o644); err != nil {
			t.Fatal(err)
		}
		可执行 := filepath.Join(目录, "prog")
		命 := exec.Command(goTool, "build", "-o", 可执行, go文件)
		命.Env = append(os.Environ(), "GO111MODULE=off", "GOFLAGS=")
		if 输出, err := 命.CombinedOutput(); err != nil {
			t.Fatalf("%s: go build 失败：%s", f, 输出)
		}
		实, err := exec.Command(可执行).Output()
		if err != nil {
			t.Fatalf("%s: 运行失败 %v", f, err)
		}
		期, err := os.ReadFile(filepath.Join("../../tests/示例", filepath.Base(f[:len(f)-len(".serica")])+".expected"))
		if err != nil {
			t.Fatal(err)
		}
		if string(实) != string(期) {
			t.Fatalf("%s: 输出不一致\n实际：%q\n期望：%q", f, string(实), string(期))
		}
	}
}

// TestC目标示例 与 TestRust目标示例 用 cc / rustc 编译 10 个示例并与 .expected 比对（T-M5-02/T-M5-01）。
func TestC目标示例(t *testing.T)    { 测目标(t, "cc", ".c", EmitC) }
func TestRust目标示例(t *testing.T) { 测目标(t, "rustc", ".rs", EmitRust) }

func 测目标(t *testing.T, 工具, 后缀 string, 生成 func(*sir.Node) (string, error)) {
	t.Helper()
	路, err := exec.LookPath(工具)
	if err != nil {
		t.Skip("没有 " + 工具 + "，跳过")
	}
	文件们, _ := filepath.Glob("../../tests/示例/*.serica")
	for _, f := range 文件们 {
		源码, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		词 := lex.New(string(源码))
		tokens, 词误 := 词.Tokenize()
		if len(词误) > 0 {
			t.Fatalf("%s: 词法错误 %v", f, 词误)
		}
		文, 语误 := parse.New(tokens).Parse()
		if len(语误) > 0 {
			t.Fatalf("%s: 语法错误 %v", f, 语误)
		}
		目标源码, err := 生成(lower.Lower(文))
		if err != nil {
			t.Fatalf("%s: 生成失败 %v", f, err)
		}
		目录 := t.TempDir()
		源路径 := filepath.Join(目录, "prog"+后缀)
		if err := os.WriteFile(源路径, []byte(目标源码), 0o644); err != nil {
			t.Fatal(err)
		}
		可执行 := filepath.Join(目录, "prog")
		var 命 *exec.Cmd
		if 工具 == "cc" {
			命 = exec.Command(路, "-O1", "-o", 可执行, 源路径)
		} else {
			命 = exec.Command(路, "-O", "-o", 可执行, 源路径)
		}
		if 输出, err := 命.CombinedOutput(); err != nil {
			t.Fatalf("%s: 编译失败：%s", f, 输出)
		}
		实, err := exec.Command(可执行).Output()
		if err != nil {
			t.Fatalf("%s: 运行失败 %v", f, err)
		}
		期, err := os.ReadFile(filepath.Join("../../tests/示例", filepath.Base(f[:len(f)-len(".serica")])+".expected"))
		if err != nil {
			t.Fatal(err)
		}
		if string(实) != string(期) {
			t.Fatalf("%s (%s): 输出不一致\n实际：%q\n期望：%q", f, 工具, string(实), string(期))
		}
	}
}

// Test调用栈打印 验证 §1.12.1「未捕获的抛出 → 打印文本 + 调用栈，退出码 1」（R-SER-216）。
// 调用栈走 stderr，`.expected` 那套只比 stdout，所以这里单独起一个测试。
func Test调用栈打印(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("没有 go 工具链，跳过")
	}
	源 := `《栈》
设定：结果〈整数〉、零〈整数〉。
函数：中间，参数为零参〈整数〉，结果为整数。
返回1除以零参。
段结束。
函数：外层，参数为参〈整数〉，结果为整数。
返回中间【参】。
段结束。
规则：
结果记为外层【零】。
段结束。
输出：结果。
`
	tokens, 词误 := lex.New(源).Tokenize()
	if len(词误) > 0 {
		t.Fatalf("词法错误 %v", 词误)
	}
	文, 语误 := parse.New(tokens).Parse()
	if len(语误) > 0 {
		t.Fatalf("语法错误 %v", 语误)
	}
	目标源码, err := EmitGo(lower.Lower(文))
	if err != nil {
		t.Fatalf("生成失败 %v", err)
	}
	目录 := t.TempDir()
	go文件 := filepath.Join(目录, "prog.go")
	if err := os.WriteFile(go文件, []byte(目标源码), 0o644); err != nil {
		t.Fatal(err)
	}
	可执行 := filepath.Join(目录, "prog")
	命 := exec.Command(goTool, "build", "-o", 可执行, go文件)
	命.Env = append(os.Environ(), "GO111MODULE=off", "GOFLAGS=")
	if 输出, err := 命.CombinedOutput(); err != nil {
		t.Fatalf("go build 失败：%s", 输出)
	}
	var 错 strings.Builder
	跑 := exec.Command(可执行)
	跑.Stderr = &错
	runErr := 跑.Run()
	if runErr == nil {
		t.Fatal("未捕获的抛出应当以非零码退出")
	}
	文错 := 跑.ProcessState.String()
	if !strings.Contains(文错, "exit status 1") {
		t.Fatalf("退出码应为 1，实际 %s", 文错)
	}
	栈 := 错.String()
	if !strings.Contains(栈, "运行时错误：整数除零") {
		t.Fatalf("缺少错误文本，stderr：%q", 栈)
	}
	// 三个帧都要在，且最内层在前
	if !strings.Contains(栈, "在 zhong_jian") || !strings.Contains(栈, "在 rule") {
		t.Fatalf("调用栈不完整，stderr：%q", 栈)
	}
	if strings.Index(栈, "zhong_jian") > strings.Index(栈, "rule") {
		t.Fatalf("调用栈顺序应最内层在前，stderr：%q", 栈)
	}
}
