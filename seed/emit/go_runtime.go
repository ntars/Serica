package emit

// go运行时代码 是每个生成程序都会带上的最小运行时（T-M5-03）。
const go运行时代码 = `import (
	"bufio"
	"net"
	"os/exec"
	"fmt"
	"os"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"reflect"
	"unsafe"
)

// rt_ptradd §1.15 指针偏移：按字节、不改类型（R-SER-361）。
// 放在运行时里是为了让 reflect/unsafe 两个 import 永远有消费者——
// Go 不接受未使用的 import。
// rt_fence_slot §1.15 内存屏障的落点：对无竞争变量做一次原子读，
// 在 Go 的内存模型里构成全屏障（R-SER-364）。
var rt_fence_slot uint64

func rt_ptradd(p any, n int64) unsafe.Pointer {
	return unsafe.Pointer(uintptr(reflect.ValueOf(p).Pointer()) + uintptr(n))
}

// 让 atomic 包永远算「被使用」：有的程序没有「原子加」，Go 会报 imported and not used
var _ = atomic.AddInt64

// 同理让 sync 包算被使用（没有锁的程序不需要声明任何 Mutex）
var _ = sync.Mutex{}

// SOpt 是 Serica 带标签类型（可选/成败）的值表示：tag + 载荷（§1.8.2.2）。
// tag: 有值/成功=1，无值/失败=0。
type SOpt struct {
	tag int64
	val int64
	f   float64 // 小数载荷槽；整数载荷只用 val
	s   string  // 文本载荷槽：带文本错误信息的成败走这里（手册 1.8.2 的除数为 0 例子）
}

func rt_opt_make(tag int64, v int64) SOpt { return SOpt{tag: tag, val: v} }
func rt_opt_tag(o SOpt) int64             { return o.tag }
func rt_opt_val(o SOpt) int64             { return o.val }

// rt_opt_checked_val 读未激活成员 → 运行时抛「联合成员不匹配」（§1.8.2.2 规则 5）
func rt_opt_checked_val(o SOpt, expect int64) int64 {
	if o.tag != expect { rt_raise("联合成员不匹配"); return 0 }   // 走错误标志，可被「尝试：」捕获（§1.13）
	return o.val
}

// 小数载荷另开一格：i64 槽装 float64 会截断（§1.8.2.2 联合成员可声明不同类型）
func rt_opt_make_f(tag int64, v float64) SOpt { return SOpt{tag: tag, f: v} }
func rt_opt_make_s(tag int64, v string) SOpt   { return SOpt{tag: tag, s: v} }
func rt_opt_val_s(o SOpt) string               { return o.s }
func rt_opt_checked_val_s(o SOpt, expect int64) string {
	if o.tag != expect { rt_raise("联合成员不匹配"); return "" }
	return o.s
}
func rt_opt_val_f(o SOpt) float64             { return o.f }
func rt_opt_checked_val_f(o SOpt, expect int64) float64 {
	if o.tag != expect { rt_raise("联合成员不匹配"); return 0 }   // 走错误标志，可被「尝试：」捕获（§1.13）
	return o.f
}

// LList 是 Serica 的列表：1 起索引，元素统一按 int64 存放。
type LList struct {
	d []int64
}

// LFList 是 Serica 的小数列表：与 LList 分开存，避免 C 后端那种静默截断。
type LFList struct {
	d []float64
}

func rt_new_flist() *LFList { return &LFList{d: []float64{}} }

func rt_fpush(l *LFList, v float64) { l.d = append(l.d, v) }

func rt_fget(l *LFList, i int64) float64 {
	k := int(i) - 1
	if k < 0 || k >= len(l.d) {
		rt_raise("下标越界")
		return 0
	}
	return l.d[k]
}

// LTList 是 Serica 的文本列表：元素直接存 string。
type LTList struct {
	d []string
}

func rt_new_tlist() *LTList { return &LTList{d: []string{}} }

func rt_tpush(l *LTList, v string) { l.d = append(l.d, v) }

func rt_tget(l *LTList, i int64) string {
	k := int(i) - 1
	if k < 0 || k >= len(l.d) {
		rt_raise("下标越界")
		return ""
	}
	return l.d[k]
}

// LBList 是 Serica 的布尔列表：元素存为 int64（0/1）。
type LBList struct {
	d []int64
}

func rt_new_blist() *LBList { return &LBList{d: []int64{}} }

func rt_bpush(l *LBList, v int64) { l.d = append(l.d, v) }

func rt_bget(l *LBList, i int64) int64 {
	k := int(i) - 1
	if k < 0 || k >= len(l.d) {
		rt_raise("下标越界")
		return 0
	}
	return l.d[k]
}

// LRList 是 Serica 的记录列表：元素存为 interface{}（任何记录类型）。
type LRList struct {
	d []any
}

func rt_new_rlist() *LRList { return &LRList{d: []any{}} }

func rt_rpush(l *LRList, v any) { l.d = append(l.d, v) }

func rt_rget(l *LRList, i int64) any {
	k := int(i) - 1
	if k < 0 || k >= len(l.d) {
		rt_raise("下标越界")
		return nil
	}
	return l.d[k]
}

func rt_rlen(l *LRList) int64 { return int64(len(l.d)) }

func rt_new_list() *LList { return &LList{d: []int64{}} }

func rt_list_of(xs []int64) *LList { return &LList{d: xs} }

func rt_push(l *LList, v int64) { l.d = append(l.d, v) }

func rt_remove(l *LList, i int64) {
	k := int(i) - 1
	if k < 0 || k >= len(l.d) {
		rt_raise("下标越界")
		return
	}
	l.d = append(l.d[:k], l.d[k+1:]...)
}

func rt_insert(l *LList, i int64, v int64) {
	k := int(i) - 1
	if k < 0 || k > len(l.d) {
		rt_raise("下标越界")
		return
	}
	l.d = append(l.d, 0)
	copy(l.d[k+1:], l.d[k:])
	l.d[k] = v
}

func rt_len(l *LList) int64 { return int64(len(l.d)) }

func rt_get(l *LList, i int64) int64 {
	k := int(i) - 1
	if k < 0 || k >= len(l.d) {
		rt_raise("下标越界")
		return 0
	}
	return l.d[k]
}

func rt_set(l *LList, i int64, v int64) {
	k := int(i) - 1
	if k < 0 || k >= len(l.d) {
		rt_raise("下标越界")
		return
	}
	l.d[k] = v
}

func rt_text_len(s string) int64 { return int64(len([]rune(s))) }

// rt_slice 是「截取」（手册 §1.10.2）。手册只写「索引从 1，终点不含」，
// 没规定越界怎么办。C/Rust/llvm-ir 三个后端都是截断到边界，
// 只有这里 panic，于是同一个程序四个目标结果不同（R-SER-180）。
// 统一按截断走：越界的起点收到 0，终点收到长度。
func rt_slice(s string, 起, 止 int64) string {
	rs := []rune(s)
	a, b := int(起)-1, int(止)-1
	if a < 0 {
		a = 0
	}
	if a > len(rs) {
		a = len(rs)
	}
	if b > len(rs) {
		b = len(rs)
	}
	if b < a {
		b = a
	}
	return string(rs[a:b])
}

func rt_concat(a, b string) string { return a + b }

func rt_text_eq(a, b string) bool { return a == b }

func rt_print_text(s string) { fmt.Print(s) }

func rt_print_textln(s string) { fmt.Println(s) }

// rt_leak_report 是 --检查泄漏 开关的报告（手册 §1.10.3）。Go 由 GC 管理，
// 语言层不暴露未释放块，这里如实报 0 并说明机制。
func rt_leak_report() { fmt.Println("泄漏 0 块（Go 由 GC 管理）") }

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

// 异常（§1.13）：标志 + 逐层短路返回。
var rtErrFlag int
var rtErrMsg string


// 整数算术的溢出检查（手册 §1.7：结果超出「整数」范围 → 抛「整数溢出」）。
// 这几层包装还有一个副作用：它们把常量表达式变成函数调用，避免 Go 在编译期
// 就把「9223372036854775807 + 1」判成「常量溢出」而拒绝编译（R-SER-191）。
func rt_iadd(a, b int64) int64 {
	c := a + b
	if (b > 0 && c < a) || (b < 0 && c > a) {
		rt_raise("整数溢出")
		return 0
	}
	return c
}

func rt_isub(a, b int64) int64 {
	c := a - b
	if (b < 0 && c < a) || (b > 0 && c > a) {
		rt_raise("整数溢出")
		return 0
	}
	return c
}

func rt_imul(a, b int64) int64 {
	if a == 0 || b == 0 {
		return 0
	}
	c := a * b
	if c/b != a {
		rt_raise("整数溢出")
		return 0
	}
	return c
}


// 除法/取余的运行期检查（手册 §1.7：运行期除零抛「整数除零」；
// 最小整数除以 -1 是 i64 溢出特例，抛「整数溢出」）
func rt_idiv(a, b int64) int64 {
	// §1.12.2：除零是可捕获的抛出，不能直接退出，交给外层「尝试」段（R-SER-211）
	if b == 0 {
		rt_raise("整数除零")
		return 0
	}
	if a == -9223372036854775808 && b == -1 {
		rt_raise("整数溢出")
		return 0
	}
	return a / b
}

func rt_imod(a, b int64) int64 {
	if b == 0 {
		rt_raise("整数除零")
		return 0
	}
	if a == -9223372036854775808 && b == -1 {
		return 0
	}
	return a % b
}

func rt_raise(msg string) {
	if rtErrFlag == 0 {
		rtErrMsg = msg
	}
	rtErrFlag = 1
}

func rt_err_peek() int { return rtErrFlag }
func rt_err_clear()    { rtErrFlag = 0 }
func rt_err_restore(f int) {
	if rtErrFlag == 0 {
		rtErrFlag = f
	}
}
func rt_err_text() string { return rtErrMsg }
// 定长数组的边界检查（S-002）：变量下标越界要在运行期抛「数组越界」。
// 只算下标，元素类型交给调用方，所以三类数组共用一个。
func rt_arr_chk(i int64, n int64) int64 {
	if i < 1 || i > n {
		rt_raise("数组越界")
		return 0
	}
	return i - 1
}

// 调用栈（§1.12.1）：未捕获的抛出要打印「文本 + 调用栈」。
// 帧在函数入口压、出口弹；容量固定，溢出就丢弃最内层，不影响崩溃信息。
var rtFrames [64]string
var rtFrameN int

func rt_push_frame(n string) {
	if rtFrameN < len(rtFrames) {
		rtFrames[rtFrameN] = n
		rtFrameN++
	}
}

func rt_pop_frame() {
	if rtFrameN > 0 {
		rtFrameN--
	}
}

// 异常返回（函数把错误往上抛）时帧要留在栈上，fatal 才打印得到完整链路。
func rt_pop_clean() {
	if rtErrFlag == 0 {
		rt_pop_frame()
	}
}

func rt_err_fatal() {
	if rtErrFlag != 0 {
		fmt.Fprintln(os.Stderr, "运行时错误："+rtErrMsg)
		for i := rtFrameN - 1; i >= 0; i-- {
			fmt.Fprintln(os.Stderr, "  在 "+rtFrames[i])
		}
		os.Exit(1)
	}
}

func rt_panic(msg string) {
	fmt.Fprintln(os.Stderr, "运行时错误："+msg)
	os.Exit(1)
}

func rt_text_from_i64(v int64) string { return fmt.Sprint(v) }

func rt_text_from_f64(v float64) string { return fmt.Sprint(v) }

// 字符【n】：单个 Unicode 标量 → 单字符文本（§1.8.1.1）。
func rt_text_from_char(v int64) string { return string(rune(v)) }

// 布尔文本化：Bool 列表元素 rt_bget 返回 int64（0/1），所以这里收 int64；
// Go 的 Bool 存储类型是 bool，但列表取元素走 i64 通道（R-SER-426/435）。
func rt_text_from_bool(v int64) string {
	if v != 0 {
		return "真"
	}
	return "假"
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

// 数学内置（§1.4.1）
func rt_abs_i(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

func rt_max_i(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func rt_min_i(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func rt_pow_i(a, b int64) int64 {
	r := int64(1)
	for i := int64(0); i < b; i++ {
		r *= a
	}
	return r
}

func rt_sqrt_d(x float64) float64 {
	if x <= 0 {
		return 0
	}
	g := x
	if g < 1 {
		g = 1
	}
	for i := 0; i < 80; i++ {
		g = (g + x/g) / 2
	}
	return g
}

func rt_trunc_i(x float64) int64 { return int64(x) }

// 文本内置（§1.4.1）：下标 1 起，找不到返回 0。
func rt_text_find(t, sub string) int64 {
	if sub == "" {
		return 0
	}
	i := strings.Index(t, sub)
	if i < 0 {
		return 0
	}
	return int64(len([]rune(t[:i]))) + 1
}

func rt_text_replace(t, old, rep string) string {
	if old == "" {
		return t
	}
	return strings.ReplaceAll(t, old, rep)
}

func rt_text_cmp(a, b string) int64 {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func rt_text_to_hexnum(t string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(t), 16, 64)
	if err != nil {
		return 0
	}
	return v
}

func rt_i64_to_hex(v int64) string {
	return strings.ToUpper(strconv.FormatInt(v, 16))
}

func rt_i64_to_bin(v int64) string {
	if v == 0 {
		return "0"
	}
	return strconv.FormatInt(v, 2)
}

// 系统内置（§1.4.1）
func rt_read_text(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

func rt_write_text(path, s string) { _ = os.WriteFile(path, []byte(s), 0o644) }

func rt_read_arg(i int64) string {
	k := int(i)
	if k < 0 || k >= len(os.Args) {
		return ""
	}
	return os.Args[k]
}

func rt_write_err(s string) { fmt.Fprint(os.Stderr, s) }

// rt_read_env 读环境变量；不存在时返回空文本（不报错，与各平台 getenv 一致）。
func rt_read_env(k string) string { return os.Getenv(k) }

// rt_spawn 启动一个程序（按空白切分命令与参数），返回句柄；失败返回 -1。
var rt_spawned = map[int64]*exec.Cmd{}
var rt_spawn_seq int64

func rt_spawn(cmd string) int64 {
	段 := strings.Fields(cmd)
	if len(段) == 0 {
		return -1
	}
	c := exec.Command(段[0], 段[1:]...)
	if err := c.Start(); err != nil {
		return -1
	}
	rt_spawn_seq++
	rt_spawned[rt_spawn_seq] = c
	return rt_spawn_seq
}

// rtConn 是一条 TCP 连接加一行缓冲读。
type rtConn struct {
	c net.Conn
	r *bufio.Reader
}

var rt_conns = map[int64]*rtConn{}
var rt_conn_seq int64

// rt_connect 连到 "host:port"，返回句柄；失败 -1。
func rt_connect(addr string) int64 {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return -1
	}
	rt_conn_seq++
	rt_conns[rt_conn_seq] = &rtConn{c: c, r: bufio.NewReader(c)}
	return rt_conn_seq
}

// rt_send_text 发一段文本，返回字节数；句柄无效 -1。
func rt_send_text(h int64, s string) int64 {
	k, ok := rt_conns[h]
	if !ok {
		return -1
	}
	n, err := k.c.Write([]byte(s))
	if err != nil {
		return -1
	}
	return int64(n)
}

// rt_recv_text 读一行（去掉行尾换行）；句柄无效或对端关闭返回空文本。
func rt_recv_text(h int64) string {
	k, ok := rt_conns[h]
	if !ok {
		return ""
	}
	行, err := k.r.ReadString('\n')
	行 = strings.TrimRight(行, "\r\n")
	if err != nil && 行 == "" {
		return ""
	}
	return 行
}

// rt_close_conn 关连接。
func rt_close_conn(h int64) {
	k, ok := rt_conns[h]
	if !ok {
		return
	}
	k.c.Close()
	delete(rt_conns, h)
}

// rt_wait 等待句柄对应的程序结束，返回退出码；句柄无效返回 -1。
func rt_wait(h int64) int64 {
	c, ok := rt_spawned[h]
	if !ok {
		return -1
	}
	delete(rt_spawned, h)
	err := c.Wait()
	if err == nil {
		return 0
	}
	if e, ok := err.(*exec.ExitError); ok {
		return int64(e.ExitCode())
	}
	return -1
}

func rt_now() int64 { return time.Now().Unix() }

func rt_sleep_ms(ms int64) {
	if ms <= 0 {
		return
	}
	time.Sleep(time.Duration(ms) * time.Millisecond)
}

func rt_rand_range(a, b int64) int64 {
	if b < a {
		return a
	}
	return a + rand.Int63n(b-a+1)
}

func rt_assert(v bool) {
	if !v {
		fmt.Fprintln(os.Stderr, "断言失败")
		os.Exit(1)
	}
}

func rt_exit(c int64) { os.Exit(int(c)) }

// 列表内置（§1.4.1）：排序返回新列表，寻找返回 1 基下标或 0。
func rt_list_sort(l *LList) *LList {
	out := make([]int64, len(l.d))
	copy(out, l.d)
	for i := 1; i < len(out); i++ {
		k := out[i]
		j := i - 1
		for j >= 0 && out[j] > k {
			out[j+1] = out[j]
			j--
		}
		out[j+1] = k
	}
	return &LList{d: out}
}

func rt_list_find(l *LList, v int64) int64 {
	for i, x := range l.d {
		if x == v {
			return int64(i) + 1
		}
	}
	return 0
}
`
