package rt

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Test异常运行时 编译 tests/运行时/异常_压力.c，验证嵌套 try/finally 语义、栈展开与 Result（T-M6-03）。
func Test异常运行时(t *testing.T) {
	cc, err := exec.LookPath("clang")
	if err != nil {
		cc, err = exec.LookPath("cc")
	}
	if err != nil {
		t.Skip("没有 C 编译器，跳过")
	}
	目录 := t.TempDir()
	if err := os.WriteFile(filepath.Join(目录, "runtime.inc"), []byte(Source()), 0o644); err != nil {
		t.Fatal(err)
	}
	源码, err := os.ReadFile("../../tests/运行时/异常_压力.c")
	if err != nil {
		t.Fatal(err)
	}
	源路径 := filepath.Join(目录, "exception.c")
	if err := os.WriteFile(源路径, []byte(源码), 0o644); err != nil {
		t.Fatal(err)
	}
	可执行 := filepath.Join(目录, "exception")
	命 := exec.Command(cc, "-O1", "-I", 目录, "-o", 可执行, 源路径)
	if 输出, err := 命.CombinedOutput(); err != nil {
		t.Fatalf("编译失败：%s", 输出)
	}
	输出, err := exec.Command(可执行).Output()
	if err != nil {
		t.Fatalf("运行失败：%v", err)
	}
	if !strings.Contains(string(输出), "异常与 Result 运行时通过") {
		t.Fatalf("缺少通过标记：%s", 输出)
	}
	t.Log(strings.TrimSpace(string(输出)))

	// 未捕获异常：必须以退出码 70 结束，并在 stderr 打出错误文本
	命2 := exec.Command(可执行)
	命2.Env = append(os.Environ(), "SERICA_未捕获=1")
	出错 := 命2.Run()
	if 退出码(出错) != 70 {
		t.Fatalf("未捕获异常退出码应为 70，实为 %v", 出错)
	}
}

func 退出码(err error) int {
	if err == nil {
		return 0
	}
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode()
	}
	return -1
}
