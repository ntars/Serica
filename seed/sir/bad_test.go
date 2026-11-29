package sir

import (
	"os"
	"path/filepath"
	"testing"
)

// Test坏样例全被拒 覆盖 T-M3-03 验收：手写的 5 个坏 `.sir` 必须被拒绝。
func Test坏样例全被拒(t *testing.T) {
	样例, err := filepath.Glob("../../tests/坏sir/*.sir")
	if err != nil || len(样例) != 5 {
		t.Fatalf("应有 5 个坏样例，实得 %d 个：%v", len(样例), err)
	}
	for _, 路径 := range 样例 {
		源, err := os.ReadFile(路径)
		if err != nil {
			t.Fatalf("读文件失败 %s：%v", 路径, err)
		}
		根, 解析错 := Parse(string(源))
		if len(解析错) > 0 {
			continue // 读阶段就拒绝，符合预期
		}
		if 诊断 := Validate(根); len(诊断) == 0 {
			t.Errorf("%s 应当被拒绝，但校验通过", filepath.Base(路径))
		}
	}
}
