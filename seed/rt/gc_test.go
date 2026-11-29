package rt

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGC压力 编译 tests/运行时/gc_压力.c 与 C 运行时，验证 GC 不崩且存活字节受根集约束（T-M6-01）。
func TestGC压力(t *testing.T) {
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
	源码, err := os.ReadFile("../../tests/运行时/gc_压力.c")
	if err != nil {
		t.Fatal(err)
	}
	源路径 := filepath.Join(目录, "gc_pressure.c")
	if err := os.WriteFile(源路径, []byte(源码), 0o644); err != nil {
		t.Fatal(err)
	}
	可执行 := filepath.Join(目录, "gc_pressure")
	命 := exec.Command(cc, "-O1", "-I", 目录, "-o", 可执行, 源路径)
	if 输出, err := 命.CombinedOutput(); err != nil {
		t.Fatalf("编译失败：%s", 输出)
	}
	输出, err := exec.Command(可执行).Output()
	if err != nil {
		t.Fatalf("运行失败：%v", err)
	}
	文本 := string(输出)
	if !strings.Contains(文本, "GC 压力测试通过") {
		t.Fatalf("缺少通过标记：%s", 文本)
	}
	t.Log(strings.TrimSpace(文本))
}
