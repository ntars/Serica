package convert_test

// T-M7-03 JS 前端端到端测试：tests/转换/js/*.js 用转换器变成 Serica 源码后，
// 四个后端编出来的程序输出必须与「node 运行原 JS 程序」的输出逐字节一致。
// 转换器本身是自写词法/语法分析器，不调用任何 JS 引擎做语法分析。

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

// js转成IR 转换 → 词法/语法/语义校验 → 三地址 IR。
func js转成IR(t *testing.T, js路径 string) *sir.Node {
	t.Helper()
	serica源码, err := convert.ConvertJS(js路径)
	if err != nil {
		t.Fatalf("%s: 转换失败：%v", js路径, err)
	}
	tokens, 词误 := lex.New(serica源码).Tokenize()
	if len(词误) > 0 {
		t.Fatalf("%s: 转换产物词法错误 %v\n%s", js路径, 词误, serica源码)
	}
	文, 语误 := parse.New(tokens).Parse()
	if len(语误) > 0 {
		t.Fatalf("%s: 转换产物语法错误 %v\n%s", js路径, 语误, serica源码)
	}
	根 := lower.Lower(文)
	if 诊 := sir.Validate(根); len(诊) > 0 {
		t.Fatalf("%s: 转换产物 SIR 校验失败 %v\n%s", js路径, 诊, serica源码)
	}
	return 根
}

// TestJS前端四目标一致（T-M7-03）。
func TestJS前端四目标一致(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("没有 node，跳过")
	}
	文件们, _ := filepath.Glob("../../tests/转换/js/*.js")
	if len(文件们) == 0 {
		t.Fatal("tests/转换/js 里没有样本")
	}
	for _, js文件 := range 文件们 {
		名 := strings.TrimSuffix(filepath.Base(js文件), ".js")
		t.Run(名, func(t *testing.T) {
			期望, err := exec.Command("node", js文件).Output()
			if err != nil {
				t.Fatalf("node 运行失败：%v", err)
			}
			根 := js转成IR(t, js文件)
			验一个目标(t, "llvm-ir", string(期望), 根, Emitllvm)
			验一个目标(t, "go", string(期望), 根, emit.EmitGo)
			验一个目标(t, "c", string(期望), 根, EmitC)
			验一个目标(t, "rust", string(期望), 根, emit.EmitRust)
		})
	}
}

// TestJS前端明确报错 不支持的构造必须给出带行号的错误，不能静默降级。
func TestJS前端明确报错(t *testing.T) {
	样本 := map[string]string{
		"类":       "class A { constructor() { this.x = 1; } }",
		"箭头函数":    "let f = (x) => x + 1;\nconsole.log(f(1));",
		"箭头函数二":   "let f = x => x + 1;\nconsole.log(f(1));",
		"try":     "try { let x = 1; } catch (e) { console.log(e); }",
		"switch":  "let x = 1;\nswitch (x) { case 1: break; }",
		"对象字面量":   "let o = { a: 1 };\nconsole.log(o.a);",
		"Map":     "let m = new Map();\nconsole.log(m);",
		"正则":      "let r = /ab+/;\nconsole.log(r);",
		"await":   "async function f() { await g(); }\nconsole.log(1);",
		"JSON":    "let o = JSON.parse(\"{}\");\nconsole.log(o);",
		"递归":      "function f(n) { if (n <= 1) return 1; return n * f(n - 1); }\nconsole.log(f(3));",
		"模板字符串":   "let name = \"a\";\nconsole.log(`hi ${name}`);",
		"forin":   "let a = [1];\nfor (const k in a) { console.log(k); }",
		"dowhile": "let i = 0;\ndo { i++; } while (i < 3);\nconsole.log(i);",
		"新建对象":    "let d = new Date();\nconsole.log(d);",
		"浮点数组":    "let a = [1.5, 2.5];\nconsole.log(a.length);",
		"文本数组":    "let a = [\"x\", \"y\"];\nconsole.log(a.length);",
		"科学计数法":   "let a = 1e21;\nconsole.log(a);",
		"空值":      "let a = null;\nconsole.log(a);",
		"未定义函数":   "console.log(nosuch(1));",
		"不支持的成员":  "let a = [1];\nconsole.log(a.slice(0, 1));",
	}
	for 名, 源 := range 样本 {
		t.Run(名, func(t *testing.T) {
			路径 := filepath.Join(t.TempDir(), 名+".js")
			if err := os.WriteFile(路径, []byte(源+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := convert.ConvertJS(路径)
			if err == nil {
				t.Fatalf("这类构造应该明确报错，但转换成功了：%s", 源)
			}
			if !strings.Contains(err.Error(), "转换失败") {
				t.Fatalf("错误信息应带「转换失败」前缀：%v", err)
			}
		})
	}
}
