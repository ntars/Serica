package check

import "testing"

// 系统段内不插 ARC：申请内存/释放内存由人手工管理（§1.10.4）。
func TestARC系统段不插入(t *testing.T) {
	源码 := `《自动内存系统段》
系统：
汇编：
无操作
汇编结束。
段结束。
`
	for _, n := range ARC(解析(t, 源码)) {
		t.Errorf("系统段不应产生 ARC 插入点，实得：%v", n)
	}
}
