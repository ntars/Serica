// C 目标渲染器（T-M5-02）。
package emit

import (
	"fmt"
	"strings"

	"serica/seed/sir"
)

const c运行时代码 = `#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct { char *p; long len; } SText;
typedef struct { long long *d; long n, cap; } SList;

static long rune_count(const char *s) {
    long n = 0;
    for (const unsigned char *q = (const unsigned char *)s; *q; q++)
        if ((*q & 0xC0) != 0x80) n++;
    return n;
}

static long rune_off(const char *s, long idx) {
    long n = 0;
    for (long i = 0; s[i]; i++) {
        if (((unsigned char)s[i] & 0xC0) != 0x80) {
            if (n == idx) return i;
            n++;
        }
    }
    return -1;
}

SText *rt_text_lit(const char *s) {
    SText *t = (SText *)malloc(sizeof(SText));
    t->p = strdup(s);
    t->len = rune_count(s);
    return t;
}

SText *rt_empty_text(void) { return rt_text_lit(""); }

long rt_text_len(SText *t) { return t ? t->len : 0; }

SText *rt_slice(SText *t, long start, long end) {
    if (!t) return rt_empty_text();
    if (start < 1) start = 1;
    if (end > t->len + 1) end = t->len + 1;
    if (end <= start) return rt_empty_text();
    long b0 = rune_off(t->p, start - 1);
    long b1 = rune_off(t->p, end - 1);
    if (b0 < 0) b0 = (long)strlen(t->p);
    if (b1 < 0) b1 = (long)strlen(t->p);
    SText *r = (SText *)malloc(sizeof(SText));
    r->p = (char *)malloc(b1 - b0 + 1);
    memcpy(r->p, t->p + b0, b1 - b0);
    r->p[b1 - b0] = 0;
    r->len = end - start;
    return r;
}

SText *rt_concat(SText *a, SText *b) {
    if (!a) return b ? b : rt_empty_text();
    if (!b) return a;
    SText *r = (SText *)malloc(sizeof(SText));
    r->p = (char *)malloc(strlen(a->p) + strlen(b->p) + 1);
    strcpy(r->p, a->p);
    strcat(r->p, b->p);
    r->len = a->len + b->len;
    return r;
}

int rt_text_eq(SText *a, SText *b) {
    if (!a || !b) return a == b;
    return strcmp(a->p, b->p) == 0;
}

void rt_print_text(SText *t) { if (t) fputs(t->p, stdout); }
void rt_print_textln(SText *t) { if (t) fputs(t->p, stdout); fputc('\n', stdout); }
void rt_print_i64(long long v) { printf("%lld\n", v); }

SText *rt_text_from_i64(long long v) {
    char buf[32];
    snprintf(buf, sizeof(buf), "%lld", v);
    return rt_text_lit(buf);
}

SText *rt_text_from_f64(double v) {
    char buf[64];
    snprintf(buf, sizeof(buf), "%g", v);
    return rt_text_lit(buf);
}

SText *rt_text_from_bool(long long v) {
    return rt_text_lit(v ? "True" : "False");
}

/* 字符【n】→ 单字符文本（UTF-8 编码，§1.8.1.1） */
SText *rt_text_from_char(long long v) {
    char buf[5];
    int n = 0;
    unsigned long u = (unsigned long)v;
    if (u < 0x80) {
        buf[n++] = (char)u;
    } else if (u < 0x800) {
        buf[n++] = (char)(0xC0 | (u >> 6));
        buf[n++] = (char)(0x80 | (u & 0x3F));
    } else if (u < 0x10000) {
        buf[n++] = (char)(0xE0 | (u >> 12));
        buf[n++] = (char)(0x80 | ((u >> 6) & 0x3F));
        buf[n++] = (char)(0x80 | (u & 0x3F));
    } else {
        buf[n++] = (char)(0xF0 | (u >> 18));
        buf[n++] = (char)(0x80 | ((u >> 12) & 0x3F));
        buf[n++] = (char)(0x80 | ((u >> 6) & 0x3F));
        buf[n++] = (char)(0x80 | (u & 0x3F));
    }
    buf[n] = 0;
    return rt_text_lit(buf);
}

long long rt_text_to_i64(SText *t) { return t ? strtoll(t->p, NULL, 10) : 0; }

double rt_text_to_f64(SText *t) { return t ? strtod(t->p, NULL) : 0.0; }
void rt_print_f64(double v) { printf("%g\n", v); }
void rt_print_bool(int v) { printf("%s\n", v ? "真" : "假"); }
void rt_print_lit(const char *s) { fputs(s, stdout); fputc('\n', stdout); }

void rt_panic(SText *msg) {
    fprintf(stderr, "运行时错误：%s\n", msg ? msg->p : "未知错误");
    exit(1);
}

SList *rt_new_list(void) {
    SList *l = (SList *)malloc(sizeof(SList));
    l->cap = 8; l->n = 0; l->d = (long long *)malloc(sizeof(long long) * 8);
    return l;
}

void rt_push(SList *l, long long v) {
    if (l->n == l->cap) { l->cap *= 2; l->d = (long long *)realloc(l->d, sizeof(long long) * l->cap); }
    l->d[l->n++] = v;
}

void rt_remove(SList *l, long long i) {
    long k = (long)i - 1;
    if (k < 0 || k >= l->n) rt_panic(rt_text_lit("下标越界"));
    for (long j = k; j + 1 < l->n; j++) l->d[j] = l->d[j + 1];
    l->n--;
}

void rt_insert(SList *l, long long i, long long v) {
    long k = (long)i - 1;
    if (k < 0 || k > l->n) rt_panic(rt_text_lit("下标越界"));
    rt_push(l, 0);
    for (long j = l->n - 1; j > k; j--) l->d[j] = l->d[j - 1];
    l->d[k] = v;
}

long long rt_len(SList *l) { return l ? l->n : 0; }

long long rt_get(SList *l, long long i) {
    long k = (long)i - 1;
    if (!l || k < 0 || k >= l->n) rt_panic(rt_text_lit("下标越界"));
    return l->d[k];
}

void rt_set(SList *l, long long i, long long v) {
    long k = (long)i - 1;
    if (!l || k < 0 || k >= l->n) rt_panic(rt_text_lit("下标越界"));
    l->d[k] = v;
}
`

// 渲染C 把三地址程序写成 C 源码。
func 渲染C(p *程序) string {
	r := &渲染{程: p, 语言: "c"}
	r.行("/* 由 Serica 编译器生成（目标：C） */")
	r.b.WriteString(c运行时代码)
	r.空行()
	for _, t := range 记录序(p) {
		r.行(fmt.Sprintf("struct %s {", t))
		r.缩++
		for _, f := range p.记录[t] {
			r.行(fmt.Sprintf("%s %s;", cType(f.类型), f.名))
		}
		r.缩--
		r.行("};")
		r.行(fmt.Sprintf("typedef struct %s %s;", t, t))
		r.空行()
	}
	for _, g := range p.全局 {
		t := cType(g.类型)
		if t == "void" {
			t = "long long"
		}
		r.行(fmt.Sprintf("%s %s;", t, g.名))
	}
	r.空行()
	for _, f := range p.函数 {
		r.行(strings.TrimSuffix(strings.TrimSpace(r.函数签名(f)), "{") + ";")
	}
	r.空行()
	for _, f := range p.函数 {
		r.行(r.函数签名(f))
		r.缩++
		r.发函数体(f)
		r.缩--
		r.行("}")
		r.空行()
	}
	r.发主程序C()
	return r.b.String()
}

func (r *渲染) 发主程序C() {
	r.行("int main(void) {")
	r.缩++
	p := r.程
	// 全局列表在入口分配：全局变量默认是 NULL，不分配的话追加/下标全是空操作
	for _, g := range p.全局 {
		if strings.Contains(g.类型, "list") {
			r.行(fmt.Sprintf("%s = rt_new_list();", g.名))
		}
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
			r.发例值C(t, 名, st.List[3])
		}
		var 实参 []string
		for _, 参 := range p.规则.参数 {
			if _, ok := 名表[参.名]; ok {
				实参 = append(实参, 参.名)
			} else {
				实参 = append(实参, 零字面("c", 参.类型))
			}
		}
		结果 := p.规则.结果
		if cType(结果) == "void" {
			r.行(fmt.Sprintf("rule(%s);", strings.Join(实参, ", ")))
		} else {
			r.行(fmt.Sprintf("%s r = rule(%s);", cType(结果), strings.Join(实参, ", ")))
			switch cType(结果) {
			case "long long":
				r.行("rt_print_i64(r);")
			case "double":
				r.行("rt_print_f64(r);")
			case "int":
				r.行("rt_print_bool(r);")
			case "SText*":
				r.行("rt_print_textln(r);")
			default:
				r.行("(void)r;")
			}
		}
		r.缩--
		r.行("}")
	}
	r.行("return 0;")
	r.缩--
	r.行("}")
}

func (r *渲染) 发例值C(t, 名 string, n *sir.Node) {
	ct := cType(t)
	if 值, ok := 例值C(r.程, n); ok {
		r.行(fmt.Sprintf("%s %s = %s;", ct, 名, 值))
		return
	}
	// 列表字面量：逐个 push
	if n != nil && len(n.List) >= 2 && n.List[0].Atom == "list-literal" {
		r.行(fmt.Sprintf("%s %s = rt_new_list();", ct, 名))
		for _, e := range n.List[1:] {
			v, _ := 例值C(r.程, e)
			r.行(fmt.Sprintf("rt_push(%s, %s);", 名, v))
		}
		return
	}
	r.行(fmt.Sprintf("%s %s = %s;", ct, 名, 零字面("c", t)))
}

// 例值C 生成 C 表达式；文本字面量走 rt_text_lit，记录构造用复合字面量。
func 例值C(p *程序, n *sir.Node) (string, bool) {
	if n == nil {
		return "0", false
	}
	if n.Str {
		return "rt_text_lit(" + c字符串(n.Atom) + ")", true
	}
	if n.Atom != "" {
		return n.Atom, true
	}
	if len(n.List) >= 2 && n.List[0].Atom == "call" {
		if _, ok := p.记录[n.List[1].Atom]; ok {
			var 段 []string
			for _, 参 := range n.List[2:] {
				if len(参.List) >= 3 && 参.List[0].Atom == "labeled" {
					v, _ := 例值C(p, 参.List[len(参.List)-1])
					段 = append(段, "."+参.List[1].Atom+" = "+v)
				}
			}
			return "(struct " + n.List[1].Atom + "){ " + strings.Join(段, ", ") + " }", true
		}
	}
	return "", false
}

func c字符串(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range []byte(s) {
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				b.WriteString(fmt.Sprintf(`\x%02x""`, c))
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// EmitC 把 `.sir` 翻成 C 源码（T-M5-02）。
func EmitC(root *sir.Node) (string, error) {
	p, err := 编译到三地址(root)
	if err != nil {
		return "", err
	}
	return 渲染C(p), nil
}
