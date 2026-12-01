// Rust 目标渲染器（T-M5-01）。
package emit

import (
	"fmt"
	"strings"

	"serica/seed/sir"
)

const rust运行时代码 = `use std::process::exit;

#[derive(Clone, Default)]
pub struct LList { pub d: std::rc::Rc<std::cell::RefCell<Vec<i64>>> }

impl LList {
    pub fn new() -> LList { LList { d: std::rc::Rc::new(std::cell::RefCell::new(Vec::new())) } }
    pub fn of(v: Vec<i64>) -> LList {
        LList { d: std::rc::Rc::new(std::cell::RefCell::new(v)) }
    }
}

pub fn rt_new_list() -> LList { LList::new() }

pub fn rt_push(l: &mut LList, v: i64) { l.d.borrow_mut().push(v); }

pub fn rt_remove(l: &mut LList, i: i64) {
    let k = (i - 1) as usize;
    if k >= l.d.borrow().len() { rt_panic("下标越界"); }
    l.d.borrow_mut().remove(k);
}

pub fn rt_insert(l: &mut LList, i: i64, v: i64) {
    let k = (i - 1) as usize;
    if k > l.d.borrow().len() { rt_panic("下标越界"); }
    l.d.borrow_mut().insert(k, v);
}

pub fn rt_len(l: &LList) -> i64 { l.d.borrow().len() as i64 }

pub fn rt_get(l: &LList, i: i64) -> i64 {
    let k = (i - 1) as usize;
    let d = l.d.borrow();
    if k >= d.len() { drop(d); rt_panic("下标越界"); }
    d[k]
}

pub fn rt_set(l: &mut LList, i: i64, v: i64) {
    let k = (i - 1) as usize;
    if k >= l.d.borrow().len() { rt_panic("下标越界"); }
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
pub fn rt_print_i64(v: i64) { println!("{}", v); }

pub fn rt_text_from_i64(v: i64) -> String { v.to_string() }

pub fn rt_text_from_f64(v: f64) -> String { v.to_string() }

pub fn rt_text_from_char(v: i64) -> String {
    char::from_u32(v as u32).map(|c| c.to_string()).unwrap_or_default()
}

pub fn rt_text_from_bool(v: bool) -> String {
    if v { "True".to_string() } else { "False".to_string() }
}

pub fn rt_text_to_i64(s: &String) -> i64 { s.trim().parse::<i64>().unwrap_or(0) }

pub fn rt_text_to_f64(s: &String) -> f64 { s.trim().parse::<f64>().unwrap_or(0.0) }
pub fn rt_print_f64(v: f64) { println!("{}", v); }
pub fn rt_print_bool(v: bool) { println!("{}", if v { "真" } else { "假" }); }
pub fn rt_print_lit(s: &str) { println!("{}", s); }

pub fn rt_panic(msg: &str) -> ! {
    eprintln!("运行时错误：{}", msg);
    exit(1);
}
`

// 渲染Rust 把三地址程序写成 Rust 源码。
func 渲染Rust(p *程序) string {
	r := &渲染{程: p, 语言: "rust"}
	r.行("// 由 Serica 编译器生成（目标：Rust）")
	r.b.WriteString(rust运行时代码)
	r.空行()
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
			t := rustType(g.类型)
			if t == "" {
				t = "i64"
			}
			r.行(fmt.Sprintf("pub %s: %s,", g.名, t))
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
	if len(p.全局) > 0 {
		r.行("let mut env = Env::default();")
	}
	for _, 例 := range 例子集(p) {
		r.行("{")
		r.缩++
		名表 := map[string]string{}
		for _, st := range 例 {
			if len(st.List) < 4 || st.List[0].Atom != "let" {
				continue
			}
			名 := st.List[1].Atom
			t := 类型串(st.List[2])
			名表[名] = t
			r.发例值Rust(t, 名, st.List[3])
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
		if rustType(结果) == "" {
			r.行(fmt.Sprintf("rule(%s);", strings.Join(实参, ", ")))
		} else {
			r.行(fmt.Sprintf("let r = rule(%s);", strings.Join(实参, ", ")))
			switch rustType(结果) {
			case "i64":
				r.行("rt_print_i64(r);")
			case "f64":
				r.行("rt_print_f64(r);")
			case "bool":
				r.行("rt_print_bool(r);")
			case "String":
				r.行("rt_print_textln(&r);")
			default:
				r.行("let _ = r;")
			}
		}
		r.缩--
		r.行("}")
	}
	r.缩--
	r.行("}")
}

func (r *渲染) 发例值Rust(t, 名 string, n *sir.Node) {
	rt := rustType(t)
	if 值, ok := 例值Rust(r.程, n); ok {
		if rt == "LList" && strings.HasPrefix(值, "LList::of") {
			r.行(fmt.Sprintf("let mut %s = %s;", 名, 值))
			return
		}
		r.行(fmt.Sprintf("let mut %s: %s = %s;", 名, rt, 值))
		return
	}
	if n != nil && len(n.List) >= 2 && n.List[0].Atom == "list-literal" {
		r.行(fmt.Sprintf("let mut %s = LList::new();", 名))
		for _, e := range n.List[1:] {
			v, _ := 例值Rust(r.程, e)
			r.行(fmt.Sprintf("rt_push(&mut %s, %s);", 名, v))
		}
		return
	}
	r.行(fmt.Sprintf("let mut %s: %s = %s;", 名, rt, 零字面("rust", t)))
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
					v, _ := 例值Rust(p, 参.List[len(参.List)-1])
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
