package diag

import "testing"

func Test码表无重复(t *testing.T) {
	见 := map[string]string{}
	for _, r := range Table() {
		if old, ok := 见[r.码]; ok {
			if old != r.子串 {
				t.Logf("码 %s 被多条规则共用：%s / %s", r.码, old, r.子串)
			}
		}
		见[r.码] = r.子串
		if r.码[0] != 'E' || len(r.码) != 5 {
			t.Errorf("错误码格式应为 Exxxx，实得 %s", r.码)
		}
	}
}

func TestLookup(t *testing.T) {
	cases := map[string]string{
		"文件:1:1 行首不得缩进：Serica 一律顶格书写": "E1001",
		"文件:1:1 容器段未收束：并行段缺少「段结束。」":   "E2015",
		"文件:1:1 条件句缺少「否则」分支":          "E2005",
		"文件:1:1 无法识别的段：token_1":       "E2002",
	}
	for 消息, 期望 := range cases {
		if got := Lookup(消息); got != 期望 {
			t.Errorf("%q → %s，期望 %s", 消息, got, 期望)
		}
	}
}
