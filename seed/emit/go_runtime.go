package emit

// go运行时代码 是每个生成程序都会带上的最小运行时（T-M5-03）。
const go运行时代码 = `import (
	"fmt"
	"os"
)

// LList 是 Serica 的列表：1 起索引，元素统一按 int64 存放。
type LList struct {
	d []int64
}

func rt_new_list() *LList { return &LList{d: []int64{}} }

func rt_list_of(xs []int64) *LList { return &LList{d: xs} }

func rt_push(l *LList, v int64) { l.d = append(l.d, v) }

func rt_remove(l *LList, i int64) {
	k := int(i) - 1
	if k < 0 || k >= len(l.d) {
		rt_panic("下标越界")
	}
	l.d = append(l.d[:k], l.d[k+1:]...)
}

func rt_insert(l *LList, i int64, v int64) {
	k := int(i) - 1
	if k < 0 || k > len(l.d) {
		rt_panic("下标越界")
	}
	l.d = append(l.d, 0)
	copy(l.d[k+1:], l.d[k:])
	l.d[k] = v
}

func rt_len(l *LList) int64 { return int64(len(l.d)) }

func rt_get(l *LList, i int64) int64 {
	k := int(i) - 1
	if k < 0 || k >= len(l.d) {
		rt_panic("下标越界")
	}
	return l.d[k]
}

func rt_set(l *LList, i int64, v int64) {
	k := int(i) - 1
	if k < 0 || k >= len(l.d) {
		rt_panic("下标越界")
	}
	l.d[k] = v
}

func rt_text_len(s string) int64 { return int64(len([]rune(s))) }

func rt_slice(s string, 起, 止 int64) string {
	rs := []rune(s)
	a, b := int(起)-1, int(止)-1
	if a < 0 || b > len(rs) || a > b {
		rt_panic("截取越界")
	}
	return string(rs[a:b])
}

func rt_concat(a, b string) string { return a + b }

func rt_text_eq(a, b string) bool { return a == b }

func rt_print_text(s string) { fmt.Print(s) }

func rt_print_textln(s string) { fmt.Println(s) }

func rt_print_i64(v int64) { fmt.Println(v) }

func rt_print_f64(v float64) { fmt.Println(v) }

func rt_print_bool(v bool) {
	if v {
		fmt.Println("真")
	} else {
		fmt.Println("假")
	}
}

func rt_print_lit(s string) { fmt.Println(s) }

func rt_panic(msg string) {
	fmt.Fprintln(os.Stderr, "运行时错误："+msg)
	os.Exit(1)
}

func rt_text_from_i64(v int64) string { return fmt.Sprint(v) }

func rt_text_from_f64(v float64) string { return fmt.Sprint(v) }

// 字符【n】：单个 Unicode 标量 → 单字符文本（§1.8.1.1）。
func rt_text_from_char(v int64) string { return string(rune(v)) }

func rt_text_from_bool(v bool) string {
	if v {
		return "True"
	}
	return "False"
}

func rt_text_to_i64(s string) int64 {
	var v int64
	fmt.Sscan(s, &v)
	return v
}

func rt_text_to_f64(s string) float64 {
	var v float64
	fmt.Sscan(s, &v)
	return v
}

func rt_bool_i64(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
`
