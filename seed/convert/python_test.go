package convert

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 写临时 Python 文件并转换。
func 转换源(t *testing.T, 源 string) string {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("没有 python3，跳过 Python 前端测试")
	}
	dir := t.TempDir()
	路径 := filepath.Join(dir, "样本.py")
	if err := os.WriteFile(路径, []byte(源), 0o644); err != nil {
		t.Fatalf("写样本失败：%v", err)
	}
	出, err := ConvertPython(路径)
	if err != nil {
		t.Fatalf("转换失败：%v", err)
	}
	return 出
}

// 括号在 Serica 里不存在（§1.7.4），转换器必须把低优先级的子式先记进临时变量，
// 不能直接摊平——摊平会把 (甲+乙)除以丙 变成 甲加上乙除以丙，运行期结果就错了。
func TestConvertPython括号靠临时变量(t *testing.T) {
	出 := 转换源(t, `
甲: int = 7
乙: int = 3
丙: int = 2
中点: int = (甲 + 乙) // 丙
结果: str = str(中点)
print(结果)
`)
	if strings.Contains(出, "甲加上乙除以丙") {
		t.Fatalf("低优先级子式被摊平了：\n%s", 出)
	}
	if !strings.Contains(出, "记为甲加上乙。") {
		t.Fatalf("没有把 (甲+乙) 提升成临时变量：\n%s", 出)
	}
	if !strings.Contains(出, "中点记为") {
		t.Fatalf("中点赋值丢了：\n%s", 出)
	}
}

// 减号右侧的同类运算也得提升：甲减去（乙减去丙）≠ 甲减去乙减去丙。
func TestConvertPython右结合括号(t *testing.T) {
	出 := 转换源(t, `
甲: int = 7
乙: int = 3
丙: int = 2
值: int = 甲 - (乙 - 丙)
结果: str = str(值)
print(结果)
`)
	if strings.Contains(出, "甲减去乙减去丙") {
		t.Fatalf("右侧子式被摊平了：\n%s", 出)
	}
	if !strings.Contains(出, "记为乙减去丙。") {
		t.Fatalf("没有把 (乙-丙) 提升成临时变量：\n%s", 出)
	}
}

// str() 走「文本化」，文本相加要翻成「连接」，不能被当成整数加法。
func TestConvertPython文本拼接(t *testing.T) {
	出 := 转换源(t, `
甲: int = 1
结果: str = "值=" + str(甲)
print(结果)
`)
	if !strings.Contains(出, "连接文本化【") {
		t.Fatalf("文本相加没有翻成连接：\n%s", 出)
	}
	if strings.Contains(出, "加上文本化【") {
		t.Fatalf("文本相加被翻成整数加法：\n%s", 出)
	}
}
