// Rust 目标渲染器（T-M5-01）。
package emit

import (
	"fmt"
	"strings"

	"serica/seed/sir"
)

const rust运行时代码 = `use std::process::exit;

#[derive(Clone, Default)]
pub struct SOpt { pub tag: i64, pub val: i64, pub f: f64, pub s: String }

pub fn rt_opt_make(tag: i64, v: i64) -> SOpt { SOpt { tag, val: v, f: 0.0, s: String::new() } }
pub fn rt_opt_tag(o: &SOpt) -> i64 { o.tag }
pub fn rt_opt_val(o: &SOpt) -> i64 { o.val }
pub fn rt_opt_checked_val(o: &SOpt, expect: i64) -> i64 {
    if o.tag != expect { rt_raise("联合成员不匹配"); return 0 }   // 可被「尝试：」捕获（§1.13）
    o.val
}
pub fn rt_opt_make_f(tag: i64, v: f64) -> SOpt { SOpt { tag, val: 0, f: v, s: String::new() } }
pub fn rt_opt_make_s(tag: i64, v: String) -> SOpt { SOpt { tag, val: 0, f: 0.0, s: v } }
pub fn rt_opt_val_s(o: &SOpt) -> String { o.s.clone() }
pub fn rt_opt_checked_val_s(o: &SOpt, expect: i64) -> String {
    if o.tag != expect { rt_raise("联合成员不匹配"); return String::new() }
    o.s.clone()
}
pub fn rt_opt_val_f(o: &SOpt) -> f64 { o.f }

// 通道（§1.11.5）：有界队列，满/空都阻塞；容量 0 是同步通道。
// 放在 Mutex 里而不是用 std::sync::mpsc：Env 要能 derive(Default)，
// 且发送/接收都要从同一个 &self 上取，内部可变性是唯一不用改调用点的做法。
// 通道元素：元素类型由首次发送推断（§1.11.5），队列本身用一个枚举装得下整数与文本
#[derive(Clone)]
pub enum ChanVal { I(i64), T(String) }

pub struct SericaChan {
    st: std::sync::Mutex<(usize, std::collections::VecDeque<ChanVal>)>,
    cv: std::sync::Condvar,
}

impl Default for SericaChan {
    fn default() -> Self {
        SericaChan {
            st: std::sync::Mutex::new((0, std::collections::VecDeque::new())),
            cv: std::sync::Condvar::new(),
        }
    }
}

impl SericaChan {
    pub fn new(cap: usize) -> Self {
        SericaChan {
            st: std::sync::Mutex::new((cap, std::collections::VecDeque::new())),
            cv: std::sync::Condvar::new(),
        }
    }
    pub fn recv_i64(&self) -> i64 {
        match self.recv() { ChanVal::I(i) => i, _ => 0 }
    }
    pub fn recv_text(&self) -> String {
        match self.recv() { ChanVal::T(s) => s, _ => String::new() }
    }
    pub fn send(&self, v: ChanVal) {
        let mut g = self.st.lock().unwrap();
        // 每轮重新读 g.0 / g.1.len()，不跨 wait 持有借用（否则 E0506）
        loop {
            let cap = g.0;
            if cap == 0 {
                if g.1.is_empty() { g.1.push_back(v); self.cv.notify_all(); break; }
            } else if g.1.len() < cap {
                g.1.push_back(v); self.cv.notify_all(); break;
            }
            g = self.cv.wait(g).unwrap();
        }
        if g.0 == 0 {
            // 同步通道：等接收方取走才算发完
            loop {
                if g.1.is_empty() { break; }
                g = self.cv.wait(g).unwrap();
            }
        }
    }
    pub fn recv(&self) -> ChanVal {
        let mut g = self.st.lock().unwrap();
        loop {
            if !g.1.is_empty() { break; }
            g = self.cv.wait(g).unwrap();
        }
        let v = g.1.pop_front().unwrap();
        self.cv.notify_all();
        v
    }
}
pub fn rt_opt_checked_val_f(o: SOpt, expect: i64) -> f64 {
    if o.tag != expect { rt_raise("联合成员不匹配"); return 0.0 }   // 可被「尝试：」捕获（§1.13）
    o.f
}

use std::any::Any;

#[derive(Clone, Default)]
pub struct LList { pub d: std::rc::Rc<std::cell::RefCell<Vec<i64>>> }

#[derive(Clone, Default)]
pub struct LFList { pub d: std::rc::Rc<std::cell::RefCell<Vec<f64>>> }

#[derive(Clone, Default)]
pub struct LTList { pub d: std::rc::Rc<std::cell::RefCell<Vec<String>>> }

#[derive(Clone, Default)]
pub struct LBList { pub d: std::rc::Rc<std::cell::RefCell<Vec<i64>>> }

#[derive(Clone, Default)]
pub struct LRList { pub d: std::rc::Rc<std::cell::RefCell<Vec<Box<dyn Any>>>> }

impl LBList {
    pub fn new() -> LBList { LBList { d: std::rc::Rc::new(std::cell::RefCell::new(Vec::new())) } }
}

impl LRList {
    pub fn new() -> LRList { LRList { d: std::rc::Rc::new(std::cell::RefCell::new(Vec::new())) } }
}

impl LTList {
    pub fn new() -> LTList { LTList { d: std::rc::Rc::new(std::cell::RefCell::new(Vec::new())) } }
}

impl LFList {
    pub fn new() -> LFList { LFList { d: std::rc::Rc::new(std::cell::RefCell::new(Vec::new())) } }
}

impl LList {
    pub fn new() -> LList { LList { d: std::rc::Rc::new(std::cell::RefCell::new(Vec::new())) } }
    pub fn of(v: Vec<i64>) -> LList {
        LList { d: std::rc::Rc::new(std::cell::RefCell::new(v)) }
    }
}

// 定长数组的边界检查（S-002）：变量下标越界要在运行期抛「数组越界」。
// 只算下标，元素类型交给调用方，所以三类数组共用一个。
pub fn rt_arr_chk(i: i64, n: usize) -> usize {
    if i < 1 || i as usize > n { rt_raise("数组越界"); return 0; }
    (i - 1) as usize
}

pub fn rt_new_list() -> LList { LList::new() }

pub fn rt_push(l: &mut LList, v: i64) { l.d.borrow_mut().push(v); }

pub fn rt_new_flist() -> LFList { LFList::new() }

pub fn rt_fpush(l: &mut LFList, v: f64) { l.d.borrow_mut().push(v); }

pub fn rt_new_tlist() -> LTList { LTList::new() }

pub fn rt_tpush(l: &mut LTList, v: String) { l.d.borrow_mut().push(v); }

pub fn rt_new_blist() -> LBList { LBList::new() }

pub fn rt_bpush(l: &mut LBList, v: i64) { l.d.borrow_mut().push(v); }

pub fn rt_bget(l: &LBList, i: i64) -> i64 {
    let k = (i - 1) as usize;
    let d = l.d.borrow();
    if k >= d.len() { drop(d); rt_raise("下标越界"); return 0; }
    d[k]
}

pub fn rt_new_rlist() -> LRList { LRList::new() }

pub fn rt_rpush(l: &mut LRList, v: Box<dyn Any>) { l.d.borrow_mut().push(v); }

pub fn rt_rget(l: &LRList, i: i64) -> Box<dyn Any> {
    let k = (i - 1) as usize;
    let mut d = l.d.borrow_mut();
    if k >= d.len() { drop(d); rt_raise("下标越界"); return Box::new(0 as i64); }
    d.remove(k)
}

pub fn rt_remove(l: &mut LList, i: i64) {
    let k = (i - 1) as usize;
    if k >= l.d.borrow().len() { rt_raise("下标越界"); return; }
    l.d.borrow_mut().remove(k);
}

pub fn rt_insert(l: &mut LList, i: i64, v: i64) {
    let k = (i - 1) as usize;
    if k > l.d.borrow().len() { rt_raise("下标越界"); return; }
    l.d.borrow_mut().insert(k, v);
}

pub fn rt_len(l: &LList) -> i64 { l.d.borrow().len() as i64 }

pub fn rt_get(l: &LList, i: i64) -> i64 {
    let k = (i - 1) as usize;
    let d = l.d.borrow();
    if k >= d.len() { drop(d); rt_raise("下标越界"); return 0; }
    d[k]
}

pub fn rt_fget(l: &LFList, i: i64) -> f64 {
    let k = (i - 1) as usize;
    let d = l.d.borrow();
    if k >= d.len() { drop(d); rt_raise("下标越界"); return 0.0; }
    d[k]
}

pub fn rt_tget(l: &LTList, i: i64) -> String {
    let k = (i - 1) as usize;
    let d = l.d.borrow();
    if k >= d.len() { drop(d); rt_raise("下标越界"); return String::new(); }
    d[k].clone()
}

pub fn rt_set(l: &mut LList, i: i64, v: i64) {
    let k = (i - 1) as usize;
    if k >= l.d.borrow().len() { rt_raise("下标越界"); return; }
    l.d.borrow_mut()[k] = v;
}

pub fn rt_text_len(s: &String) -> i64 { s.chars().count() as i64 }

pub fn rt_slice(s: &String, start: i64, end: i64) -> String {
    let 长 = s.chars().count() as i64;
    let mut a = if start < 1 { 1 } else { start };
    let mut b = if end > 长 + 1 { 长 + 1 } else { end };
    if b <= a { return String::new(); }
    if a > 长 { a = 长 + 1; }
    let 起 = (a - 1) as usize;
    let 止 = (b - 1) as usize;
    s.chars().skip(起).take(止 - 起).collect()
}

pub fn rt_concat(a: &String, b: &String) -> String {
    let mut r = a.clone();
    r.push_str(b);
    r
}

pub fn rt_text_eq(a: &String, b: &String) -> bool { a == b }

pub fn rt_print_text(s: &String) { print!("{}", s); }
pub fn rt_print_textln(s: &String) { println!("{}", s); }

// rt_leak_report 是 --检查泄漏 开关的报告（手册 §1.10.3）。Rust 由所有权管理，
// 语言层不暴露未释放块，这里如实报 0 并说明机制。
pub fn rt_leak_report() { println!("泄漏 0 块（Rust 由所有权管理）"); }
pub fn rt_print_i64(v: i64) { println!("{}", v); }

pub fn rt_text_from_i64(v: i64) -> String { v.to_string() }

pub fn rt_text_from_f64(v: f64) -> String { v.to_string() }

pub fn rt_text_from_char(v: i64) -> String {
    char::from_u32(v as u32).map(|c| c.to_string()).unwrap_or_default()
}

pub fn rt_text_from_bool(v: i64) -> String {
    if v != 0 { "真".to_string() } else { "假".to_string() }
}

pub fn rt_text_to_i64(s: &String) -> i64 { s.trim().parse::<i64>().unwrap_or(0) }

pub fn rt_text_to_f64(s: &String) -> f64 { s.trim().parse::<f64>().unwrap_or(0.0) }
pub fn rt_print_f64(v: f64) { println!("{}", v); }
pub fn rt_print_bool(v: bool) { println!("{}", if v { "真" } else { "假" }); }
pub fn rt_print_lit(s: &str) { println!("{}", s); }
// Bool 存储类型是 i64，cast 到 Bool 后要折回（R-SER-427）
pub fn rt_bool_to_i64(v: bool) -> i64 { if v { 1 } else { 0 } }

// 异常（§1.13）：标志 + 逐层短路返回。用静态缓冲避免全局 String。
static mut RT_ERR_FLAG: i32 = 0;
static mut RT_ERR_BUF: [u8; 512] = [0; 512];


// 整数算术溢出检查（手册 §1.7：超出「整数」范围 → 抛「整数溢出」）。
// 用 wrapping_* 而不是 + - *：Rust debug 下 + 会 panic，release 下 wrap，
// 两者都不能表达「抛 Serica 异常」（R-SER-191）。
pub fn rt_iadd(a: i64, b: i64) -> i64 {
    let c = a.wrapping_add(b);
    if (b > 0 && c < a) || (b < 0 && c > a) {
        rt_raise("整数溢出");
        rt_err_fatal();
    }
    c
}

pub fn rt_isub(a: i64, b: i64) -> i64 {
    let c = a.wrapping_sub(b);
    if (b < 0 && c < a) || (b > 0 && c > a) {
        rt_raise("整数溢出");
        rt_err_fatal();
    }
    c
}

pub fn rt_imul(a: i64, b: i64) -> i64 {
    if a == 0 || b == 0 {
        return 0;
    }
    let c = a.wrapping_mul(b);
    if c / b != a {
        rt_raise("整数溢出");
        rt_err_fatal();
    }
    c
}


// §1.12.2：除零/溢出是可捕获的抛出，抛完返回零值，由外层「尝试」段接住（R-SER-211）
pub fn rt_idiv(a: i64, b: i64) -> i64 {
    if b == 0 {
        rt_raise("整数除零");
        return 0;
    }
    if a == i64::MIN && b == -1 {
        rt_raise("整数溢出");
        return 0;
    }
    a.wrapping_div(b)
}

pub fn rt_imod(a: i64, b: i64) -> i64 {
    if b == 0 {
        rt_raise("整数除零");
        return 0;
    }
    if a == i64::MIN && b == -1 {
        return 0;
    }
    a.wrapping_rem(b)
}

pub fn rt_raise(msg: &str) {
    unsafe {
        if RT_ERR_FLAG == 0 {
            let b = msg.as_bytes();
            let n = if b.len() > 511 { 511 } else { b.len() };
            for i in 0..n {
                RT_ERR_BUF[i] = b[i];
            }
            RT_ERR_BUF[n] = 0;
        }
        RT_ERR_FLAG = 1;
    }
}
// 调用栈（§1.12.1）：未捕获的抛出要打印「文本 + 调用栈」。
static mut RT_FRAMES: [&str; 64] = [""; 64];
static mut RT_FRAME_N: usize = 0;
pub fn rt_push_frame(n: &'static str) {
    unsafe {
        if RT_FRAME_N < 64 {
            RT_FRAMES[RT_FRAME_N] = n;
            RT_FRAME_N += 1;
        }
    }
}
pub fn rt_pop_frame() { unsafe { if RT_FRAME_N > 0 { RT_FRAME_N -= 1; } } }

pub fn rt_err_peek() -> i32 { unsafe { RT_ERR_FLAG } }
pub fn rt_pop_clean() { if rt_err_peek() == 0 { rt_pop_frame() } }
pub fn rt_err_clear() { unsafe { RT_ERR_FLAG = 0 } }
pub fn rt_err_restore(f: i32) {
    unsafe {
        if RT_ERR_FLAG == 0 {
            RT_ERR_FLAG = f;
        }
    }
}
pub fn rt_err_text() -> String {
    unsafe {
        let mut n = 0usize;
        while n < 511 && RT_ERR_BUF[n] != 0 {
            n += 1;
        }
        String::from_utf8_lossy(&RT_ERR_BUF[0..n]).to_string()
    }
}
pub fn rt_err_fatal() {
    if rt_err_peek() != 0 {
        eprintln!("运行时错误：{}", rt_err_text());
        unsafe {
            let mut i = RT_FRAME_N;
            while i > 0 {
                i -= 1;
                eprintln!("  在 {}", RT_FRAMES[i]);
            }
        }
        exit(1);
    }
}

pub fn rt_panic(msg: &str) -> ! {
    eprintln!("运行时错误：{}", msg);
    exit(1);
}

// 数学内置（§1.4.1）
pub fn rt_abs_i(x: i64) -> i64 { if x < 0 { -x } else { x } }
pub fn rt_max_i(a: i64, b: i64) -> i64 { if a > b { a } else { b } }
pub fn rt_min_i(a: i64, b: i64) -> i64 { if a < b { a } else { b } }
pub fn rt_pow_i(a: i64, b: i64) -> i64 {
    let mut r: i64 = 1;
    let mut i: i64 = 0;
    while i < b { r *= a; i += 1; }
    r
}
pub fn rt_sqrt_d(x: f64) -> f64 {
    if x <= 0.0 { return 0.0; }
    let mut g: f64 = if x > 1.0 { x } else { 1.0 };
    let mut i: i32 = 0;
    while i < 80 { g = (g + x / g) / 2.0; i += 1; }
    g
}
pub fn rt_trunc_i(x: f64) -> i64 { x as i64 }

// 文本内置（§1.4.1）
pub fn rt_text_find(t: &String, sub: &String) -> i64 {
    if sub.is_empty() { return 0; }
    match t.find(sub.as_str()) {
        Some(b) => (t[..b].chars().count() as i64) + 1,
        None => 0,
    }
}

pub fn rt_text_replace(t: &String, old: &String, rep: &String) -> String {
    if old.is_empty() { return t.clone(); }
    t.replace(old.as_str(), rep.as_str())
}

pub fn rt_text_cmp(a: &String, b: &String) -> i64 {
    if a < b { -1 } else if a > b { 1 } else { 0 }
}

pub fn rt_text_to_hexnum(t: &String) -> i64 {
    i64::from_str_radix(t.trim(), 16).unwrap_or(0)
}

pub fn rt_i64_to_hex(v: i64) -> String { format!("{:X}", v) }

pub fn rt_i64_to_bin(v: i64) -> String {
    if v == 0 { return String::from("0"); }
    format!("{:b}", v)
}

// 系统内置（§1.4.1）
pub fn rt_read_text(path: &String) -> String {
    std::fs::read_to_string(path.as_str()).unwrap_or_default()
}

pub fn rt_write_text(path: &String, s: &String) {
    let _ = std::fs::write(path.as_str(), s.as_str());
}

pub fn rt_read_arg(i: i64) -> String {
    if i < 0 { return String::new(); }
    std::env::args().nth(i as usize).unwrap_or_default()
}

pub fn rt_write_err(s: &String) { eprint!("{}", s); }

/* 环境变量：不存在时返回空文本。 */
pub fn rt_read_env(k: &String) -> String {
    std::env::var(k.as_str()).unwrap_or_default()
}

/* 网络：TCP 客户端最小闭环。 */
static RT_CONNS: std::sync::Mutex<Vec<Option<std::io::BufReader<std::net::TcpStream>>>> =
    std::sync::Mutex::new(Vec::new());

pub fn rt_connect(addr: &String) -> i64 {
    match std::net::TcpStream::connect(addr.as_str()) {
        Ok(s) => {
            let mut v = RT_CONNS.lock().unwrap();
            v.push(Some(std::io::BufReader::new(s)));
            v.len() as i64
        }
        Err(_) => -1,
    }
}

pub fn rt_send_text(h: i64, s: &String) -> i64 {
    use std::io::Write;
    if h <= 0 { return -1; }
    let mut v = RT_CONNS.lock().unwrap();
    let k = (h - 1) as usize;
    if k >= v.len() { return -1; }
    match &mut v[k] {
        Some(br) => match br.get_mut().write_all(s.as_bytes()) {
            Ok(_) => s.len() as i64,
            Err(_) => -1,
        },
        None => -1,
    }
}

pub fn rt_recv_text(h: i64) -> String {
    use std::io::BufRead;
    if h <= 0 { return String::new(); }
    let mut v = RT_CONNS.lock().unwrap();
    let k = (h - 1) as usize;
    if k >= v.len() { return String::new(); }
    match &mut v[k] {
        Some(br) => {
            let mut 行 = String::new();
            match br.read_line(&mut 行) {
                Ok(_) => {
                    while 行.ends_with('\n') || 行.ends_with('\r') {
                        行.pop();
                    }
                    行
                }
                Err(_) => String::new(),
            }
        }
        None => String::new(),
    }
}

pub fn rt_close_conn(h: i64) {
    if h <= 0 { return; }
    let mut v = RT_CONNS.lock().unwrap();
    let k = (h - 1) as usize;
    if k < v.len() {
        v[k] = None;
    }
}

static RT_PROCS: std::sync::Mutex<Vec<Option<std::process::Child>>> =
    std::sync::Mutex::new(Vec::new());

pub fn rt_spawn(cmd: &String) -> i64 {
    let 段: Vec<&str> = cmd.split_whitespace().collect();
    if 段.is_empty() { return -1; }
    let mut c = std::process::Command::new(段[0]);
    for a in &段[1..] { c.arg(a); }
    match c.spawn() {
        Ok(ch) => {
            let mut v = RT_PROCS.lock().unwrap();
            v.push(Some(ch));
            v.len() as i64
        }
        Err(_) => -1,
    }
}

pub fn rt_wait(h: i64) -> i64 {
    if h <= 0 { return -1; }
    let mut v = RT_PROCS.lock().unwrap();
    let k = (h - 1) as usize;
    if k >= v.len() { return -1; }
    match v[k].take() {
        Some(mut ch) => match ch.wait() {
            Ok(st) => st.code().unwrap_or(-1) as i64,
            Err(_) => -1,
        },
        None => -1,
    }
}

pub fn rt_now() -> i64 {
    match std::time::SystemTime::now().duration_since(std::time::UNIX_EPOCH) {
        Ok(d) => d.as_secs() as i64,
        Err(_) => 0,
    }
}

pub fn rt_sleep_ms(ms: i64) {
    if ms <= 0 { return; }
    std::thread::sleep(std::time::Duration::from_millis(ms as u64));
}

static RT_SEED: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(0);

pub fn rt_rand_range(a: i64, b: i64) -> i64 {
    if b < a { return a; }
    use std::sync::atomic::Ordering;
    let mut cur = RT_SEED.load(Ordering::Relaxed);
    if cur == 0 {
        cur = std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .map(|d| d.as_nanos() as u64)
            .unwrap_or(0x9E37_79B9_7F4A_7C15)
            | 1;
    }
    cur = cur.wrapping_mul(6364136223846793005).wrapping_add(1442695040888963407);
    RT_SEED.store(cur, Ordering::Relaxed);
    let span = (b - a) as u64 + 1;
    a + ((cur >> 33) % span) as i64
}

pub fn rt_assert(v: bool) {
    if !v {
        eprintln!("断言失败");
        std::process::exit(1);
    }
}

pub fn rt_exit(c: i64) { std::process::exit(c as i32); }

// 列表内置（§1.4.1）
pub fn rt_list_sort(l: &LList) -> LList {
    let mut out: Vec<i64> = l.d.borrow().clone();
    out.sort();
    LList { d: std::rc::Rc::new(std::cell::RefCell::new(out)) }
}

pub fn rt_list_find(l: &LList, v: i64) -> i64 {
    let d = l.d.borrow();
    for (i, x) in d.iter().enumerate() {
        if *x == v { return i as i64 + 1; }
    }
    0
}
`

// 渲染Rust 把三地址程序写成 Rust 源码。
func 渲染Rust(p *程序) string {
	r := &渲染{程: p, 语言: "rust", 枚举集: 枚举名集(p), 变量类型: 全局类型表(p)}
	r.行("// 由 Serica 编译器生成（目标：Rust）")
	r.b.WriteString(rust运行时代码)
	r.空行()
	// Rust 的 thread::scope 允许借用非 'static 数据；任务要跨线程拿 env，
	// 用裸指针包一层并显式声明 Send（§1.6.5 保证任务只写自己那个左侧名）
	// SendPtr 只在程序有全局量（也就是有 Env 结构体）时才存在，
	// 否则 rustc 会报「cannot find type Env in this scope」（R-SER-182）
	if len(p.全局) > 0 {
		r.行("// 并行任务传递用：裸指针 + 显式 Send（见 docs/parallel.md）")
		r.行("#[derive(Clone, Copy)]")
		r.行("pub struct SendPtr(pub *mut Env);")
		r.行("unsafe impl Send for SendPtr {}")
		r.空行()
	}
	if 常 := 枚举常量(p); len(常) > 0 {
		r.行("// 枚举成员（§1.8.2：枚举用整数表示）")
		for _, 一 := range 常 {
			片段 := strings.SplitN(一, "=", 2)
			r.行(fmt.Sprintf("pub const %s: i64 = %s;", 片段[0], 片段[1]))
		}
		r.空行()
	}
	// 锁：手册 §1.11.4 的加锁/解锁是显式配对的语句，用 AtomicBool 自旋锁实现
	if 锁 := 锁名集(p); len(锁) > 0 {
		r.锁名 = map[string]string{}
		r.行("// 互斥锁（§1.11.4）：加锁/解锁是显式配对的语句，用 AtomicBool 自旋")
		for i, 名 := range 锁 {
			ascii := fmt.Sprintf("MU_%d", i)
			r.锁名[名] = ascii
			r.行(fmt.Sprintf("static %s: std::sync::atomic::AtomicBool = std::sync::atomic::AtomicBool::new(false);", ascii))
		}
		r.空行()
	}
	for _, t := range 记录序(p) {
		r.行("#[derive(Clone, Default)]")
		r.行(fmt.Sprintf("pub struct %s {", t))
		r.缩++
		for _, f := range p.记录[t] {
			r.行(fmt.Sprintf("pub %s: %s,", f.名, rustType(f.类型)))
		}
		r.缩--
		r.行("}")
		r.空行()
	}
	if len(p.全局) > 0 {
		r.行("#[derive(Default)]")
		r.行("pub struct Env {")
		r.缩++
		for _, g := range p.全局 {
			t := r.类型(g.类型)
			if t == "" {
				t = "i64"
			}
			// 布尔列表全局变量用 LBList 类型（§1.7）
			if strings.HasPrefix(g.类型, "(list Bool)") || strings.HasPrefix(g.类型, "(list 真假)") {
				t = "LBList"
			}
			r.行(fmt.Sprintf("pub %s: %s,", g.名, t))
		}
		// 通道字段（§1.11.5）：Default 给容量 0，容量在 main 里按声明重建
		for _, ch := range p.通道 {
			r.行(fmt.Sprintf("pub ch_%s: SericaChan,", ch.名))
		}
		r.缩--
		r.行("}")
		r.空行()
	}

	for _, f := range p.函数 {
		r.行(r.函数签名(f))
		r.缩++
		r.发函数体(f)
		r.缩--
		r.行("}")
		r.空行()
	}
	r.发主程序Rust()
	return r.b.String()
}

// 常初值 生成能在 static 里使用的常量表达式。
func 常初值(p *程序, t string) string {
	if 字段们, ok := p.记录[t]; ok {
		var 段 []string
		for _, f := range 字段们 {
			段 = append(段, f.名+": "+常初值(p, f.类型))
		}
		return t + " { " + strings.Join(段, ", ") + " }"
	}
	switch rustType(t) {
	case "LList":
		if strings.HasPrefix(t, "(list Bool)") || strings.HasPrefix(t, "(list 真假)") {
			return "LBList::new()"
		}
		if strings.HasPrefix(t, "(list 记录)") || strings.HasPrefix(t, "(list Record)") {
			return "LRList::new()"
		}
		return "LList::new()"
	case "String":
		return "String::new()"
	case "":
		return "0"
	}
	return 零字面("rust", t)
}

func (r *渲染) 发主程序Rust() {
	p := r.程
	r.行("fn main() {")
	r.缩++
	if len(p.全局) > 0 || len(p.通道) > 0 {
		r.行("let mut env = Env::default();")
	}
	// 通道按声明容量重建（Default 给的是容量 0）
	for _, ch := range p.通道 {
		r.行(fmt.Sprintf("env.ch_%s = SericaChan::new(%s);", ch.名, ch.容量))
	}
	for _, 例 := range 例子集(p) {
		r.行("{")
		r.缩++
		名表 := map[string]string{}
		// §1.6.6：`(expect 名 值)` 是期望值，规则段跑完要比对
		var 期望 []string
		期望值 := map[string]string{}
		for _, st := range 例 {
			if len(st.List) >= 3 && st.List[0].Atom == "expect" {
				名 := st.List[1].Atom
				值, _ := 例值Rust(r.程, st.List[2])
				if 值 == "" {
					// 同 C：解析不了就显式失败，不要静默丢掉断言（R-SER-349）
					r.行("rt_raise(\"例段期望值的写法本目标暂不支持（§1.6.6）：期望值只支持字面量、构造、列表字面量\");")
					r.行("rt_err_fatal();")
					continue
				}
				期望 = append(期望, 名)
				期望值[名] = 值
				continue
			}
			if len(st.List) < 4 || st.List[0].Atom != "let" {
				continue
			}
			名 := st.List[1].Atom
			t := 类型串(st.List[2])
			名表[名] = t
			r.发例值Rust在(t, 名, st.List[3], r.是全局名(名))
		}
		var 实参 []string
		for _, 参 := range p.规则.参数 {
			if t, ok := 名表[参.名]; ok {
				switch rustType(t) {
				case "String", "LList":
					实参 = append(实参, 参.名+".clone()")
				default:
					if _, 是记录 := p.记录[t]; 是记录 {
						实参 = append(实参, 参.名+".clone()")
					} else {
						实参 = append(实参, 参.名)
					}
				}
			} else {
				实参 = append(实参, 零字面("rust", 参.类型))
			}
		}
		if len(p.全局) > 0 {
			实参 = append([]string{"&mut env"}, 实参...)
		}
		结果 := p.规则.结果
		// Rust 的 Bool 存储类型是 i64（见 rustType），rustType("Bool") 返回 "i64"。
		// main 里的 `let r = rule()` 拿到的是 i64，要按 Bool 语义折回 bool 再打印。
		// Go/C 的 0/1 可以直接当 bool，只有 Rust 需要 `!= 0`（R-SER-427）。
		按Bool := strings.Contains(结果, "Bool") || strings.Contains(结果, "真假")
		if rustType(结果) == "" {
			r.行(fmt.Sprintf("rule(%s);", strings.Join(实参, ", ")))
		} else {
			r.行(fmt.Sprintf("let r = rule(%s);", strings.Join(实参, ", ")))
			r.行("if rt_err_peek() != 0 { rt_err_fatal(); std::process::exit(1); }")
			switch {
			case 按Bool:
				r.行("rt_print_bool(r != 0);")
			case rustType(结果) == "i64":
				r.行("rt_print_i64(r);")
			case rustType(结果) == "f64":
				r.行("rt_print_f64(r);")
			case rustType(结果) == "String":
				r.行("rt_print_textln(&r);")
			default:
				r.行("let _ = r;")
			}
		}
		// §1.6.6 第 3、4 步：比对期望值
		for _, 名 := range 期望 {
			实际 := 名
			if r.是全局名(名) {
				// 篇级全局在 Rust 里挂在 env 下
				实际 = "env." + 名
			} else if _, 是参 := 名表[名]; !是参 {
				if rustType(结果) == "" {
					continue
				}
				实际 = "r"
			}
			r.行(fmt.Sprintf("if %s != %s {", 实际, 期望值[名]))
			r.缩++
			r.行("rt_raise(\"例段断言失败：期望不符（§1.6.6）\");")
			r.行("rt_err_fatal();")
			r.缩--
			r.行("}")
		}
		r.缩--
		r.行("}")
	}
	if LeakCheckOn() {
		r.行("rt_leak_report();")
	}
	// 运行时异常标志必须在顶层收口（§1.12.2）：抛出只置标志，
	// 没人接住时这里打印并以 1 退出（R-SER-211）
	r.行("rt_err_fatal();")
	r.缩--
	r.行("}")
}

func (r *渲染) 发例值Rust(t, 名 string, n *sir.Node) {
	r.发例值Rust在(t, 名, n, false)
}

// 发例值Rust在 是 发例值Rust 的本体。只赋值=true 时写 `env.名`——
// `设定：`/`输出：` 声明的名字在 Rust 里是 env 结构体字段，例段里再
// `let mut jia` 会建同名局部，而 rule 读 `env.jia`，于是拿到 0（R-SER-348）。
func (r *渲染) 发例值Rust在(t, 名 string, n *sir.Node, 只赋值 bool) {
	rt := rustType(t)
	赋值 := func(值 string) string {
		if 只赋值 {
			return fmt.Sprintf("env.%s = %s;", 名, 值)
		}
		return fmt.Sprintf("let mut %s: %s = %s;", 名, rt, 值)
	}
	// 同 C：记录构造里的列表字面量字段要在结构体建好之后逐个 push（R-SER-210）
	if n != nil && len(n.List) >= 2 && n.List[0].Atom == "call" && 有列表字面量字段(n) {
		if _, 是记录 := r.程.记录[n.List[1].Atom]; 是记录 {
			前缀 := ""
			if 只赋值 {
				前缀 = "env." // 全局记录：字段赋值也走 env 字段
			} else {
				r.行(fmt.Sprintf("let mut %s: %s = %s::default();", 名, rt, rt))
			}
			for _, 参 := range n.List[2:] {
				if len(参.List) < 3 || 参.List[0].Atom != "labeled" {
					continue
				}
				字段 := 参.List[1].Atom
				子 := 参.List[len(参.List)-1]
				if 子 != nil && len(子.List) >= 1 && 子.List[0].Atom == "list-literal" {
					r.行(fmt.Sprintf("%s%s.%s = rt_new_list();", 前缀, 名, 字段))
					for _, e := range 子.List[1:] {
						v, _ := 例值Rust(r.程, e)
						r.行(fmt.Sprintf("rt_push(&mut %s%s.%s, %s);", 前缀, 名, 字段, v))
					}
					continue
				}
				v, _ := 例值Rust(r.程, 子)
				if v == "" {
					v = "0"
				}
				r.行(fmt.Sprintf("%s%s.%s = %s;", 前缀, 名, 字段, v))
			}
			return
		}
	}
	if 值, ok := 例值Rust(r.程, n); ok {
		if rt == "LList" && strings.HasPrefix(值, "LList::of") && !只赋值 {
			r.行(fmt.Sprintf("let mut %s = %s;", 名, 值))
			return
		}
		r.行(赋值(值))
		return
	}
	if n != nil && len(n.List) >= 2 && n.List[0].Atom == "list-literal" {
		if strings.HasPrefix(t, "(list Bool)") || strings.HasPrefix(t, "(list 真假)") {
			if 只赋值 {
				r.行(fmt.Sprintf("env.%s = rt_new_blist();", 名))
			} else {
				r.行(fmt.Sprintf("let mut %s = rt_new_blist();", 名))
			}
			for _, e := range n.List[1:] {
				v, _ := 例值Rust(r.程, e)
				r.行(fmt.Sprintf("rt_bpush(&mut %s, %s);", 名, v))
			}
			return
		}
		if strings.HasPrefix(t, "(list 记录)") || strings.HasPrefix(t, "(list Record)") {
			if 只赋值 {
				r.行(fmt.Sprintf("env.%s = rt_new_rlist();", 名))
			} else {
				r.行(fmt.Sprintf("let mut %s = rt_new_rlist();", 名))
			}
			for _, e := range n.List[1:] {
				v, _ := 例值Rust(r.程, e)
				r.行(fmt.Sprintf("rt_rpush(&mut %s, %s);", 名, v))
			}
			return
		}
		if 只赋值 {
			r.行(fmt.Sprintf("env.%s = LList::new();", 名))
		} else {
			r.行(fmt.Sprintf("let mut %s = LList::new();", 名))
		}
		for _, e := range n.List[1:] {
			v, _ := 例值Rust(r.程, e)
			r.行(fmt.Sprintf("rt_push(&mut %s, %s);", 名, v))
		}
		return
	}
	r.行(赋值(零字面("rust", t)))
}

// 例值Rust 生成 Rust 表达式；字符串字面量转 String。
func 例值Rust(p *程序, n *sir.Node) (string, bool) {
	if n == nil {
		return "0", false
	}
	if n.Str {
		return c字符串(n.Atom) + ".to_string()", true
	}
	if n.Atom != "" {
		return n.Atom, true
	}
	if len(n.List) >= 2 && n.List[0].Atom == "call" {
		if _, ok := p.记录[n.List[1].Atom]; ok {
			var 段 []string
			for _, 参 := range n.List[2:] {
				if len(参.List) >= 3 && 参.List[0].Atom == "labeled" {
					子 := 参.List[len(参.List)-1]
					v, _ := 例值Rust(p, 子)
					if v == "" && 子 != nil && len(子.List) >= 1 && 子.List[0].Atom == "list-literal" {
						// `列表【】`：Rust 里空 Vec 要写明类型，交给 rt_new_list 的返回值推断
						v = "rt_new_list()"
					}
					if v == "" {
						v = "0"
					}
					段 = append(段, 参.List[1].Atom+": "+v)
				}
			}
			return n.List[1].Atom + " { " + strings.Join(段, ", ") + " }", true
		}
	}
	return "", false
}

// EmitRust 把 `.sir` 翻成 Rust 源码（T-M5-01）。
func EmitRust(root *sir.Node) (string, error) {
	p, err := 编译到三地址(root)
	if err != nil {
		return "", err
	}
	return 渲染Rust(p), nil
}
