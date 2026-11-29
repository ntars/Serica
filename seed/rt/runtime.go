// Package runtime 保存随编译器一起装配的最小 C 运行时源码。
package rt

import _ "embed"

//go:embed runtime_c.txt
var 源码 string

// Source 返回 runtime.c 的全文，供 build 时写入临时目录。
func Source() string { return 源码 }
