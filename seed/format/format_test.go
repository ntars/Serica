package format

import "testing"

func Test全角小数点(t *testing.T) {
	例 := map[string]string{
		"乙记为3.14。":     "乙记为3．14。",
		"乙记为3．14。":     "乙记为3．14。",
		"甲记为42。":       "甲记为42。",
		"列表【1.5、2.5】。": "列表【1．5、2．5】。",
		"（说明：版本1.0。）：": "（说明：版本1．0。）：",
	}
	for 入, 望 := range 例 {
		if 得 := 全角小数点(入); 得 != 望 {
			t.Errorf("全角小数点(%q) = %q，期望 %q", 入, 得, 望)
		}
	}
}

func Test格式化是幂等的(t *testing.T) {
	源 := "《篇》\n\n设定：甲〈小数〉。\n\n规则：\n  甲记为3.14。   \n段结束。\n\n\n"
	一 := Format(源)
	二 := Format(一)
	if 一 != 二 {
		t.Fatalf("fmt 不幂等：\n一=%q\n二=%q", 一, 二)
	}
	望 := "《篇》\n\n设定：甲〈小数〉。\n\n规则：\n甲记为3．14。\n段结束。\n"
	if 一 != 望 {
		t.Fatalf("Format = %q，期望 %q", 一, 望)
	}
	if Changed("《篇》\n\n设定：甲〈小数〉。\n\n规则：\n甲记为3．14。\n段结束。\n") {
		t.Error("已格式化的文件不该报需要改")
	}
}
