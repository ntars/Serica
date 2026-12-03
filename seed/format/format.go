// Package format 是 Serica 源码格式化器（手册 §1.2.1 / §3.2 的 fmt 命令）。
//
// 零空格词法下格式化器能动的只有三处，手册也都写死了：
//  1. 数字里的半角小数点 `.` 一律输出成全角 `．`（§1.2.1：`3.14` 与 `3．14` 等价，格式化器统一输出后者）；
//  2. 行首缩进判错（§1.2.1：缩进/半角空格判错）→ 去掉行首空白；
//  3. 行尾空白与文件末尾空行没有意义 → 去掉，末尾只留一个换行。
//
// 其余内容逐字符保留：注释、空行、段序都不改，保证 fmt 是幂等的。
package format

import (
	"strings"
	"unicode"
)

// Format 返回规范化后的源码。
func Format(源 string) string { return 格式化(源) }

// 需要改 报告 Format(源) 是否与 源 不同（fmt --check 用）。
func 需要改(源 string) bool { return Format(源) != 源 }

// Changed 是 需要改 的拉丁包装（跨包调用）。
func Changed(源 string) bool { return 需要改(源) }

// 格式化 逐行规范化后再处理数字里的半角小数点。
func 格式化(源 string) string {
	行们 := strings.Split(源, "\n")
	出 := make([]string, 0, len(行们))
	for _, 行 := range 行们 {
		行 = strings.TrimRight(行, " \t\r")
		行 = strings.TrimLeft(行, " \t")
		出 = append(出, 全角小数点(行))
	}
	// 去掉末尾空行，只留一个换行
	for len(出) > 0 && 出[len(出)-1] == "" {
		出 = 出[:len(出)-1]
	}
	if len(出) == 0 {
		return ""
	}
	return strings.Join(出, "\n") + "\n"
}

// 全角小数点 把「数字 . 数字」里的半角点换成全角点；其余字符原样保留。
func 全角小数点(行 string) string {
	符 := []rune(行)
	for i := 1; i < len(符)-1; i++ {
		if 符[i] != '.' {
			continue
		}
		if unicode.IsDigit(符[i-1]) && unicode.IsDigit(符[i+1]) {
			符[i] = '．'
		}
	}
	return string(符)
}
