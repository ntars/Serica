package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"serica/seed/lex"
)

// 验收命令哈希台账（手册 §0A.6）。
//
// 台账目的：拦「编译不过就改测试期望值」。ACCEPTANCE.sha256 记录 tests/ 下所有文件与
// 验收脚本的哈希；ACCEPTANCE.log 记录每次封存的计数，数量减少即失败（R-SER-09）。
//
// 封存需人工确认：--seal 不带 --确认 时只打印提示并退出 3，防止模型自行封存。

const (
	台账文件 = "ACCEPTANCE.sha256"
	日志文件 = "ACCEPTANCE.log"
)

// 台账项 是一条「相对路径 → 哈希」。
type 台账项 struct {
	路径 string
	哈希 string
}

// cmdAcceptance 实现 `serica acceptance --seal [--确认]` 与 `--verify`。
func cmdAcceptance(args []string) int {
	seal, verify, confirm := false, false, false
	for _, a := range args {
		switch a {
		case "--seal":
			seal = true
		case "--verify":
			verify = true
		case "--确认", "--confirm":
			confirm = true
		}
	}
	if seal == verify {
		fmt.Println("用法：serica acceptance --seal [--确认] | --verify")
		return 2
	}
	if seal && !confirm {
		fmt.Println("封存需人工确认：供人核对 tests/ 与验收脚本后执行")
		fmt.Println("  go run ./seed acceptance --seal --确认")
		return 3
	}
	if seal {
		return 封存()
	}
	return 校验()
}

// 参与台账的文件：tests/ 下全部 + scripts/acceptance/ 下全部（若存在）。
func 台账文件集() ([]string, error) {
	根 := []string{"tests", filepath.Join("scripts", "acceptance")}
	var 出 []string
	for _, d := range 根 {
		if _, err := os.Stat(d); err != nil {
			continue
		}
		err := filepath.Walk(d, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			base := filepath.Base(p)
			if base == ".DS_Store" || strings.HasPrefix(base, ".") {
				return nil
			}
			出 = append(出, filepath.ToSlash(p))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(出)
	return 出, nil
}

func 哈希文件(p string) (string, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// 计数行 把「不许减少的数量」全部量化（R-SER-09 + 4 个冻结数字）。
func 计数行() string {
	正例 := 数文件(filepath.Join("tests", "一致性", "正例"), ".serica")
	反例 := 数文件(filepath.Join("tests", "一致性", "反例"), ".serica")
	句式 := 数文件(filepath.Join("tests", "一致性", "正例", "句式"), ".serica")
	条, ok, err条 := 用例计数(filepath.Join("tests", "一致性", "cases.json"))
	词表, _, _ := lex.WordStats()
	return fmt.Sprintf("COUNTS 正例=%d 反例=%d 句式=%d 词表=%d 符号表=%d CASES=%d OK=%d ERR=%d",
		正例, 反例, 句式, 词表, lex.SymbolCount(), 条, ok, err条)
}

func 数文件(dir, 后缀 string) int {
	n := 0
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if strings.HasSuffix(p, 后缀) && !strings.HasPrefix(filepath.Base(p), ".") {
			n++
		}
		return nil
	})
	return n
}

func 封存() int {
	文件, err := 台账文件集()
	if err != nil {
		fmt.Printf("遍历失败：%v\n", err)
		return 1
	}
	if len(文件) == 0 {
		fmt.Println("没有可封存的文件：tests/ 不存在")
		return 1
	}
	var sb strings.Builder
	for _, p := range 文件 {
		h, err := 哈希文件(p)
		if err != nil {
			fmt.Printf("哈希失败 %s：%v\n", p, err)
			return 1
		}
		fmt.Fprintf(&sb, "%s  %s\n", h, p)
	}
	if err := os.WriteFile(台账文件, []byte(sb.String()), 0o644); err != nil {
		fmt.Printf("写台账失败：%v\n", err)
		return 1
	}
	行 := 计数行()
	条目 := fmt.Sprintf("%s\n%s\nSHA256 文件=%d\nREASON 人工确认封存\n",
		time.Now().Format("2006-01-02 15:04:05"), 行, len(文件))
	f, err := os.OpenFile(日志文件, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Printf("写日志失败：%v\n", err)
		return 1
	}
	defer f.Close()
	if _, err := f.WriteString(条目); err != nil {
		fmt.Printf("写日志失败：%v\n", err)
		return 1
	}
	fmt.Printf("%s: 已封存 %d 个文件\n%s\n", 台账文件, len(文件), 行)
	return 0
}

func 校验() int {
	data, err := os.ReadFile(台账文件)
	if err != nil {
		fmt.Printf("未封存：读不到 %s（需人工确认后执行 acceptance --seal --确认）\n", 台账文件)
		return 3
	}
	旧 := map[string]string{}
	顺序 := []string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		字段 := strings.SplitN(line, "  ", 2)
		if len(字段) != 2 {
			fmt.Printf("台账行格式非法：%s\n", line)
			return 1
		}
		旧[字段[1]] = 字段[0]
		顺序 = append(顺序, 字段[1])
	}
	当前, err := 台账文件集()
	if err != nil {
		fmt.Printf("遍历失败：%v\n", err)
		return 1
	}
	见 := map[string]bool{}
	坏 := 0
	for _, p := range 当前 {
		h, err := 哈希文件(p)
		if err != nil {
			fmt.Printf("DIFF 读不到 %s：%v\n", p, err)
			坏++
			continue
		}
		期望, ok := 旧[p]
		if !ok {
			fmt.Printf("DIFF 新增 %s\n", p)
			坏++
			continue
		}
		见[p] = true
		if 期望 != h {
			fmt.Printf("DIFF 改动 %s\n  台账 %s\n  实算 %s\n", p, 期望, h)
			坏++
		}
	}
	for _, p := range 顺序 {
		if !见[p] {
			fmt.Printf("DIFF 删除 %s\n", p)
			坏++
		}
	}
	// 数量不许减少：与日志里最后一次 COUNTS 比。
	if 少 := 数量减少(); len(少) > 0 {
		for _, s := range 少 {
			fmt.Printf("DIFF 数量减少：%s\n", s)
		}
		坏++
	}
	if 坏 > 0 {
		fmt.Printf("acceptance: %d 处不一致\n", 坏)
		return 1
	}
	fmt.Printf("acceptance: OK（%d 个文件）\n", len(当前))
	return 0
}

// 数量减少 比对日志里最后一次 COUNTS 与当前实测计数，返回减少项。
func 数量减少() []string {
	data, err := os.ReadFile(日志文件)
	if err != nil {
		return nil
	}
	var 最后 string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "COUNTS ") {
			最后 = strings.TrimSpace(line)
		}
	}
	if 最后 == "" {
		return nil
	}
	当前 := 计数行()
	解析 := func(s string) map[string]int {
		m := map[string]int{}
		for _, kv := range strings.Fields(strings.TrimPrefix(s, "COUNTS ")) {
			对 := strings.SplitN(kv, "=", 2)
			if len(对) != 2 {
				continue
			}
			var n int
			fmt.Sscanf(对[1], "%d", &n)
			m[对[0]] = n
		}
		return m
	}
	旧, 新 := 解析(最后), 解析(当前)
	var 少 []string
	for k, v := range 旧 {
		if nv, ok := 新[k]; ok && nv < v {
			少 = append(少, fmt.Sprintf("%s 台账=%d 实测=%d", k, v, nv))
		}
	}
	sort.Strings(少)
	return 少
}

// 用例计数 统计 cases.json 的条目数与 ok/err 数。
func 用例计数(p string) (总, ok, err条 int) {
	data, e := os.ReadFile(p)
	if e != nil {
		return 0, 0, 0
	}
	s := string(data)
	总 = strings.Count(s, `"id"`)
	ok = strings.Count(s, `"expect": "ok"`)
	err条 = strings.Count(s, `"expect": "error"`)
	return
}
