package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// 版本 是 VERSION 文件在程序里的唯一投影（手册 §9.1，R-SER-13）。
// 改版本只改 VERSION，然后同步这一行；`serica version --check` 会核对。
const 版本 = "0.0.1"

func cmdVersion(args []string) int {
	check := false
	for _, a := range args {
		if a == "--check" {
			check = true
		}
	}
	if !check {
		fmt.Println(版本)
		return 0
	}

	data, err := os.ReadFile("VERSION")
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL 读不到 VERSION：%v\n", err)
		return 1
	}
	实际 := strings.TrimSpace(string(data))
	if 实际 != 版本 {
		fmt.Fprintf(os.Stderr, "FAIL VERSION=%s 与程序常量 %s 不一致\n", 实际, 版本)
		return 1
	}
	fmt.Printf("version: %s 一致\n", 版本)
	return 0
}

type gateItem struct {
	name string
	fn   func() error
}

func runGate(args []string) int {
	full := false
	for _, a := range args {
		if a == "--full" {
			full = true
		}
	}

	// 一次性跑全量套件：一致性运行器按「层已实现」跳过未开层（词法→语法→名字→类型→语义），
	// 已开层全绿才算 PASS（手册 §9.2 反谎报：0 条执行不算通过）。
	一致性 := []string{"run", "./seed", "test", "tests/一致性/"}
	_ = full

	items := []gateItem{
		{"build", func() error { return runCmd("go", "build", "./...") }},
		{"vet", func() error { return runCmd("go", "vet", "./seed/...") }},
		{"test", func() error { return runCmd("go", "test", "./...") }},
		{"consistency", func() error { return runCmd("go", 一致性...) }},
		{"version", func() error { return runCmd("go", "run", "./seed", "version", "--check") }},
		{"nowords", checkNoBinaries},
	}

	fails := 0
	for _, it := range items {
		fmt.Printf("[%s] ", it.name)
		if err := it.fn(); err != nil {
			fmt.Printf("FAIL: %v\n", err)
			fails++
			continue
		}
		fmt.Println("PASS")
	}
	if fails > 0 {
		fmt.Printf("\ngate: %d 项失败\n", fails)
		return 1
	}
	fmt.Println("\ngate: ALL PASS")
	return 0
}

func runCmd(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return nil
}

// R-SER-14：不许提交编译产物
func checkNoBinaries() error {
	out, err := exec.Command("git", "ls-files").Output()
	if err != nil {
		return err
	}
	var bad []string
	for _, f := range strings.Split(string(out), "\n") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		base := filepath.Base(f)
		if base == "serica" || strings.HasSuffix(f, ".ll") ||
			strings.HasSuffix(f, ".o") || strings.HasSuffix(f, ".a") {
			bad = append(bad, f)
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("以下编译产物被提交：%v", bad)
	}
	return nil
}
