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
	"serica/seed/rt"
	"serica/seed/sir"
)

// 转换并落到 sir。
func 转成IR(t *testing.T, py路径 string) *sir.Node {
	t.Helper()
	serica源码, err := convert.ConvertPython(py路径)
	if err != nil {
		t.Fatalf("%s: 转换失败：%v", py路径, err)
	}
	tokens, 词误 := lex.New(serica源码).Tokenize()
	if len(词误) > 0 {
		t.Fatalf("%s: 转换产物词法错误 %v\n%s", py路径, 词误, serica源码)
	}
	文, 语误 := parse.New(tokens).Parse()
	if len(语误) > 0 {
		t.Fatalf("%s: 转换产物语法错误 %v\n%s", py路径, 语误, serica源码)
	}
	根 := lower.Lower(文)
	if 诊 := sir.Validate(根); len(诊) > 0 {
		t.Fatalf("%s: 转换产物 SIR 校验失败 %v", py路径, 诊)
	}
	return 根
}

// TestPython前端四目标一致（T-M7-01）：tests/转换/python/*.py 转成 Serica 后，
// 四个后端编出来的程序输出必须与 CPython 原程序逐字节一致。
func TestPython前端四目标一致(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("没有 python3，跳过")
	}
	文件们, _ := filepath.Glob("../../tests/转换/python/*.py")
	if len(文件们) == 0 {
		t.Fatal("tests/转换/python 里没有样本")
	}
	for _, py := range 文件们 {
		名 := strings.TrimSuffix(filepath.Base(py), ".py")
		t.Run(名, func(t *testing.T) {
			期, err := exec.Command("python3", py).Output()
			if err != nil {
				t.Fatalf("python3 运行失败：%v", err)
			}
			根 := 转成IR(t, py)
			验一个目标(t, "llvm-ir", string(期), 根, Emitllvm)
			验一个目标(t, "go", string(期), 根, emit.EmitGo)
			验一个目标(t, "c", string(期), 根, EmitC)
			验一个目标(t, "rust", string(期), 根, emit.EmitRust)
		})
	}
}

func Emitllvm(root *sir.Node) (string, error) { return emit.Emit(root) }

func EmitC(root *sir.Node) (string, error) { return emit.EmitC(root) }

// 验一个目标 生成源码、编译、运行、逐字节比对。
func 验一个目标(t *testing.T, 目标 string, 期望 string, 根 *sir.Node, 生成 func(*sir.Node) (string, error)) {
	t.Helper()
	目录 := t.TempDir()
	可执行 := filepath.Join(目录, "prog")
	switch 目标 {
	case "llvm-ir":
		clang, err := exec.LookPath("clang")
		if err != nil {
			t.Log("没有 clang，跳过 llvm-ir")
			return
		}
		ir, err := 生成(根)
		if err != nil {
			t.Fatalf("llvm-ir 生成失败：%v", err)
		}
		ll路径 := filepath.Join(目录, "prog.ll")
		rt路径 := filepath.Join(目录, "runtime.c")
		if err := os.WriteFile(ll路径, []byte(ir), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(rt路径, []byte(rt.Source()), 0o644); err != nil {
			t.Fatal(err)
		}
		命 := exec.Command(clang, "-O1", "-o", 可执行, ll路径, rt路径)
		if 出, err := 命.CombinedOutput(); err != nil {
			t.Fatalf("clang 失败：%s", 出)
		}
	default:
		源码, err := 生成(根)
		if err != nil {
			t.Fatalf("%s 生成失败：%v", 目标, err)
		}
		switch 目标 {
		case "go":
			工具, err := exec.LookPath("go")
			if err != nil {
				t.Log("没有 go，跳过")
				return
			}
			路径 := filepath.Join(目录, "prog.go")
			if err := os.WriteFile(路径, []byte(源码), 0o644); err != nil {
				t.Fatal(err)
			}
			命 := exec.Command(工具, "build", "-o", 可执行, 路径)
			命.Env = append(os.Environ(), "GO111MODULE=off", "GOFLAGS=")
			if 出, err := 命.CombinedOutput(); err != nil {
				t.Fatalf("go build 失败：%s", 出)
			}
		case "c":
			工具, err := exec.LookPath("cc")
			if err != nil {
				t.Log("没有 cc，跳过")
				return
			}
			路径 := filepath.Join(目录, "prog.c")
			if err := os.WriteFile(路径, []byte(源码), 0o644); err != nil {
				t.Fatal(err)
			}
			if 出, err := exec.Command(工具, "-O1", "-o", 可执行, 路径).CombinedOutput(); err != nil {
				t.Fatalf("cc 失败：%s", 出)
			}
		case "rust":
			工具, err := exec.LookPath("rustc")
			if err != nil {
				t.Log("没有 rustc，跳过")
				return
			}
			路径 := filepath.Join(目录, "prog.rs")
			if err := os.WriteFile(路径, []byte(源码), 0o644); err != nil {
				t.Fatal(err)
			}
			if 出, err := exec.Command(工具, "-O", "-o", 可执行, 路径).CombinedOutput(); err != nil {
				t.Fatalf("rustc 失败：%s", 出)
			}
		}
	}
	实, err := exec.Command(可执行).Output()
	if err != nil {
		t.Fatalf("%s 运行失败：%v", 目标, err)
	}
	if string(实) != 期望 {
		t.Fatalf("%s 输出不一致\n实际：%q\n期望：%q", 目标, string(实), 期望)
	}
}
