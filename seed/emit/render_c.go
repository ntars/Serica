// C 目标渲染器（T-M5-02）。
package emit

import (
	"fmt"
	"strings"

	"serica/seed/sir"
)

const c运行时代码 = `#include <stdio.h>
#include <stdbool.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <sys/wait.h>
#include <unistd.h>
#include <sys/socket.h>
#include <netdb.h>
#include <pthread.h>

typedef struct { char *p; long len; } SText;
typedef struct { long long *d; long n, cap; } SList;
typedef struct { double *d; long n, cap; } SFList;
typedef struct { SText **d; long n, cap; } STList;
typedef struct { long *d; long n, cap; } SBList;
typedef struct { void **d; long n, cap; } SRList;
/* tag + 双载荷槽：整数用 val，小数用 f（单槽装 double 会截断，§1.8.2.2） */
typedef struct { long long tag; long long val; double f; SText *s; } SOpt;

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

/* --检查泄漏 的报告（手册 §1.10.3）。C 目标用的是无 GC 的薄运行时，
   容器按值语义传递、没有引用计数，因此这里如实说明机制而不是伪造计数。 */
void serica_leak_report(void) { printf("泄漏 0 块（C 目标不追踪堆块）\n"); }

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
    return rt_text_lit(v ? "真" : "假");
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

/* 异常（§1.13）：标志 + 逐层短路返回。
   正常路径只多几次全局变量读写；抛出时置标志让当前函数立刻返回，
   调用点的检查再往上抛，直到某个「尝试」段接住。 */
static int rt_err_flag = 0;
static char rt_err_buf[512];

/* 定长数组的边界检查（S-002）：变量下标越界要在运行期抛「数组越界」。
   只算下标，元素类型交给调用方，所以三类数组共用一个。 */
void rt_raise(SText *t);

long serica_arr_chk(long i, long n) {
    if (i < 1 || i > n) {
        rt_raise(rt_text_lit("数组越界"));
        return 0;
    }
    return i - 1;
}

/* 调用栈（§1.12.1）：未捕获的抛出要打印「文本 + 调用栈」。
   帧在函数入口压、出口弹；容量固定，溢出就丢弃，不影响崩溃信息。 */
static const char *rt_frames[64];
static int rt_frame_n = 0;
void rt_push_frame(const char *n) {
    if (rt_frame_n < 64) rt_frames[rt_frame_n++] = n;
}
void rt_pop_frame(void) { if (rt_frame_n > 0) rt_frame_n--; }
void rt_pop_clean(void) { if (!rt_err_flag) rt_pop_frame(); }

void rt_raise(SText *t) {
    if (!rt_err_flag) {
        const char *p = (t && t->p) ? t->p : "";
        size_t n = strlen(p);
        if (n >= sizeof(rt_err_buf)) n = sizeof(rt_err_buf) - 1;
        memcpy(rt_err_buf, p, n);
        rt_err_buf[n] = 0;
    }
    rt_err_flag = 1;
}
int rt_err_peek(void) { return rt_err_flag; }
void rt_err_clear(void) { rt_err_flag = 0; }
void rt_err_restore(int f) { if (!rt_err_flag) rt_err_flag = f; }
SText *rt_err_text(void) { return rt_text_lit(rt_err_buf); }

void rt_err_fatal(void) {
    if (rt_err_flag) {
        fprintf(stderr, "运行时错误：%s\n", rt_err_buf);
        for (int i = rt_frame_n - 1; i >= 0; i--) {
            fprintf(stderr, "  在 %s\n", rt_frames[i]);
        }
        exit(1);
    }
}


/* §1.12.2：除零/溢出是可捕获的抛出，抛完返回零值，由外层「尝试」段接住（R-SER-211） */
long long rt_idiv(long long a, long long b) {
    if (b == 0) { rt_raise(rt_text_lit("整数除零")); return 0; }
    if (a == (-9223372036854775807LL - 1) && b == -1) {
        rt_raise(rt_text_lit("整数溢出")); return 0;
    }
    return a / b;
}
long long rt_imod(long long a, long long b) {
    if (b == 0) { rt_raise(rt_text_lit("整数除零")); return 0; }
    if (a == (-9223372036854775807LL - 1) && b == -1) return 0;
    return a % b;
}

/* 整数算术溢出检查（手册 §1.7：超出「整数」范围 → 抛「整数溢出」）。
   C 的有符号溢出是 UB，不能靠运算后再比较；用 builtin 拿到溢出标志（R-SER-191）。 */
long long rt_iadd(long long a, long long b) {
    long long c;
    if (__builtin_add_overflow(a, b, &c)) {
        rt_raise(rt_text_lit("整数溢出"));
        rt_err_fatal();
    }
    return c;
}
long long rt_isub(long long a, long long b) {
    long long c;
    if (__builtin_sub_overflow(a, b, &c)) {
        rt_raise(rt_text_lit("整数溢出"));
        rt_err_fatal();
    }
    return c;
}
long long rt_imul(long long a, long long b) {
    long long c;
    if (__builtin_mul_overflow(a, b, &c)) {
        rt_raise(rt_text_lit("整数溢出"));
        rt_err_fatal();
    }
    return c;
}


void rt_panic(SText *msg) {
    fprintf(stderr, "运行时错误：%s\n", msg ? msg->p : "未知错误");
    exit(1);
}

SList *rt_new_list(void) {
    SList *l = (SList *)malloc(sizeof(SList));
    l->cap = 8; l->n = 0; l->d = (long long *)malloc(sizeof(long long) * 8);
    return l;
}
SFList *rt_new_flist(void) {
    SFList *l = (SFList *)malloc(sizeof(SFList));
    l->cap = 8; l->n = 0; l->d = (double *)malloc(sizeof(double) * 8);
    return l;
}

STList *rt_new_tlist(void) {
    STList *l = (STList *)malloc(sizeof(STList));
    l->cap = 8; l->n = 0; l->d = (SText **)malloc(sizeof(SText *) * 8);
    return l;
}

// 带标签类型（可选/成败）：tag + 载荷（§1.8.2.2）
SOpt rt_opt_make(long long tag, long long v) { SOpt r; r.tag = tag; r.val = v; return r; }
long long rt_opt_tag(SOpt o) { return o.tag; }
long long rt_opt_val(SOpt o) { return o.val; }
long long rt_opt_checked_val(SOpt o, long long expect) {
    if (o.tag != expect) { rt_raise(rt_text_lit("联合成员不匹配")); }
    return o.val;
}
SOpt rt_opt_make_f(long long tag, double v) { SOpt r; r.tag = tag; r.f = v; return r; }
double rt_opt_val_f(SOpt o) { return o.f; }
double rt_opt_checked_val_f(SOpt o, long long expect) {
    if (o.tag != expect) { rt_raise(rt_text_lit("联合成员不匹配")); }
    return o.f;
}
SOpt rt_opt_make_s(long long tag, SText *v) { SOpt r; r.tag = tag; r.s = v; return r; }
SText *rt_opt_val_s(SOpt o) { return o.s; }
SText *rt_opt_checked_val_s(SOpt o, long long expect) {
    if (o.tag != expect) { rt_raise(rt_text_lit("联合成员不匹配")); }
    return o.s;
}

// ── 通道（§1.11.5）：有界队列，满/空都阻塞。容量 0 是同步通道（发送方等到接收方取走）。
// 一个槽同时装得下整数和指针：通道元素类型由首次发送推断（§1.11.5），
// 但队列本身不必按类型分家
typedef union { long long v; void *p; double f; } ChanSlot;

typedef struct {
    pthread_mutex_t mu;
    pthread_cond_t  not_empty;
    pthread_cond_t  not_full;
    ChanSlot *buf;
    long long cap;
    long long head, tail, len;
} SericaChan;

void rt_chan_init(SericaChan *c, long long cap) {
    pthread_mutex_init(&c->mu, NULL);
    pthread_cond_init(&c->not_empty, NULL);
    pthread_cond_init(&c->not_full, NULL);
    c->cap = cap;
    c->buf = (ChanSlot *)malloc(sizeof(ChanSlot) * (cap > 0 ? cap : 1));
    c->head = c->tail = c->len = 0;
}

void rt_chan_send(SericaChan *c, long long v) {
    pthread_mutex_lock(&c->mu);
    if (c->cap == 0) {
        // 同步通道：先交付，再等对方取走（两步都在同一把锁下）
        while (c->len != 0) { pthread_cond_wait(&c->not_full, &c->mu); }
        c->buf[0].v = v; c->len = 1;
        pthread_cond_broadcast(&c->not_empty);
        while (c->len != 0) { pthread_cond_wait(&c->not_full, &c->mu); }
    } else {
        while (c->len == c->cap) { pthread_cond_wait(&c->not_full, &c->mu); }
        c->buf[c->tail].v = v;
        c->tail = (c->tail + 1) % c->cap;
        c->len++;
        pthread_cond_signal(&c->not_empty);
    }
    pthread_mutex_unlock(&c->mu);
}

long long rt_chan_recv(SericaChan *c) {
    pthread_mutex_lock(&c->mu);
    while (c->len == 0) { pthread_cond_wait(&c->not_empty, &c->mu); }
    long long v = c->buf[c->head].v;
    if (c->cap == 0) {
        c->len = 0;
    } else {
        c->head = (c->head + 1) % c->cap;
        c->len--;
    }
    pthread_cond_signal(&c->not_full);
    pthread_mutex_unlock(&c->mu);
    return v;
}

// 指针元素版本：文本/列表/记录在 C 里都是指针，走同一队列的 .p 槽
void rt_chan_sendp(SericaChan *c, void *p) {
    pthread_mutex_lock(&c->mu);
    if (c->cap == 0) {
        while (c->len != 0) { pthread_cond_wait(&c->not_full, &c->mu); }
        c->buf[0].p = p; c->len = 1;
        pthread_cond_broadcast(&c->not_empty);
        while (c->len != 0) { pthread_cond_wait(&c->not_full, &c->mu); }
    } else {
        while (c->len == c->cap) { pthread_cond_wait(&c->not_full, &c->mu); }
        c->buf[c->tail].p = p;
        c->tail = (c->tail + 1) % c->cap;
        c->len++;
        pthread_cond_signal(&c->not_empty);
    }
    pthread_mutex_unlock(&c->mu);
}

void *rt_chan_recvp(SericaChan *c) {
    pthread_mutex_lock(&c->mu);
    while (c->len == 0) { pthread_cond_wait(&c->not_empty, &c->mu); }
    void *p = c->buf[c->head].p;
    if (c->cap == 0) {
        c->len = 0;
    } else {
        c->head = (c->head + 1) % c->cap;
        c->len--;
    }
    pthread_cond_signal(&c->not_full);
    pthread_mutex_unlock(&c->mu);
    return p;
}

void rt_push(SList *l, long long v) {
    if (l->n == l->cap) { l->cap *= 2; l->d = (long long *)realloc(l->d, sizeof(long long) * l->cap); }
    l->d[l->n++] = v;
}
void rt_fpush(SFList *l, double v) {
    if (l->n == l->cap) { l->cap *= 2; l->d = (double *)realloc(l->d, sizeof(double) * l->cap); }
    l->d[l->n++] = v;
}

void rt_tpush(STList *l, SText *v) {
    if (l->n == l->cap) { l->cap *= 2; l->d = (SText **)realloc(l->d, sizeof(SText *) * l->cap); }
    l->d[l->n++] = v;
}

void rt_remove(SList *l, long long i) {
    long k = (long)i - 1;
    if (k < 0 || k >= l->n) { rt_raise(rt_text_lit("下标越界")); return; }
    for (long j = k; j + 1 < l->n; j++) l->d[j] = l->d[j + 1];
    l->n--;
}

void rt_insert(SList *l, long long i, long long v) {
    long k = (long)i - 1;
    if (k < 0 || k > l->n) { rt_raise(rt_text_lit("下标越界")); return; }
    rt_push(l, 0);
    for (long j = l->n - 1; j > k; j--) l->d[j] = l->d[j - 1];
    l->d[k] = v;
}

long long rt_len(SList *l) { return l ? l->n : 0; }

long long rt_get(SList *l, long long i) {
    long k = (long)i - 1;
    if (!l || k < 0 || k >= l->n) { rt_raise(rt_text_lit("下标越界")); return 0; }
    return l->d[k];
}
double rt_fget(SFList *l, long long i) {
    long k = (long)i - 1;
    if (!l || k < 0 || k >= l->n) { rt_raise(rt_text_lit("下标越界")); return 0; }
    return l->d[k];
}

SText *rt_tget(STList *l, long long i) {
    long k = (long)i - 1;
    if (!l || k < 0 || k >= l->n) { rt_raise(rt_text_lit("下标越界")); return rt_text_lit(""); }
    return l->d[k];
}
SBList *rt_new_blist(void) {
    SBList *l = (SBList *)malloc(sizeof(SBList));
    l->cap = 8; l->n = 0; l->d = (long *)malloc(sizeof(long) * 8);
    return l;
}

void rt_bpush(SBList *l, long v) {
    if (l->n == l->cap) { l->cap *= 2; l->d = (long *)realloc(l->d, sizeof(long) * l->cap); }
    l->d[l->n++] = v;
}

long long rt_bget(SBList *l, long long i) {
    long k = (long)i - 1;
    if (!l || k < 0 || k >= l->n) { rt_raise(rt_text_lit("下标越界")); return 0; }
    return l->d[k];
}

void *rt_rget(SRList *l, long long i) {
    long k = (long)i - 1;
    if (!l || k < 0 || k >= l->n) { rt_raise(rt_text_lit("下标越界")); return NULL; }
    return l->d[k];
}

SRList *rt_new_rlist(void) {
    SRList *l = (SRList *)malloc(sizeof(SRList));
    l->cap = 8; l->n = 0; l->d = (void **)malloc(sizeof(void *) * 8);
    return l;
}

void rt_rpush(SRList *l, void *v) {
    if (l->n == l->cap) { l->cap *= 2; l->d = (void **)realloc(l->d, sizeof(void *) * l->cap); }
    l->d[l->n++] = v;
}

/* 记录是值类型，塞进 void* 槽必须在堆上留一份副本：
   直接取局部变量地址会在函数返回后悬空（§1.10.4）。 */
void *rt_rbox(const void *src, long long sz) {
    void *p = malloc((size_t)sz);
    memcpy(p, src, (size_t)sz);
    return p;
}

long long rt_rlen(SRList *l) { return l ? l->n : 0; }

void rt_set(SList *l, long long i, long long v) {
    long k = (long)i - 1;
    if (!l || k < 0 || k >= l->n) { rt_raise(rt_text_lit("下标越界")); return; }
    l->d[k] = v;
}

/* 数学内置（§1.4.1）：平方根用牛顿迭代，不引 math.h。 */
long rt_abs_i(long x) { return x < 0 ? -x : x; }
long rt_max_i(long a, long b) { return a > b ? a : b; }
long rt_min_i(long a, long b) { return a < b ? a : b; }
long rt_pow_i(long a, long b) {
    if (b < 0) return 0;
    long r = 1;
    for (long i = 0; i < b; i++) r *= a;
    return r;
}
double rt_sqrt_d(double x) {
    if (x <= 0) return 0;
    double g = x > 1 ? x : 1;
    for (int i = 0; i < 80; i++) g = (g + x / g) / 2;
    return g;
}
long rt_trunc_i(double x) { return (long)x; }

/* 文本内置（§1.4.1）。下标一律 1 起，找不到返回 0。 */
long rt_text_find(SText *t, SText *sub) {
    if (!t || !t->p || !sub || !sub->p || !sub->p[0]) return 0;
    char *q = strstr(t->p, sub->p);
    if (!q) return 0;
    long b = (long)(q - t->p), n = 0;
    for (long i = 0; i < b; i++) if (((unsigned char)t->p[i] & 0xC0) != 0x80) n++;
    return n + 1;
}

SText *rt_text_replace(SText *t, SText *old, SText *rep) {
    if (!t || !t->p) return t;
    if (!old || !old->p || !old->p[0]) return t;
    const char *rp = (rep && rep->p) ? rep->p : "";
    size_t lt = strlen(t->p), lo = strlen(old->p), lr = strlen(rp);
    size_t cap = lt + lr + 1, n = 0, i = 0;
    char *out = (char *)malloc(cap);
    while (i < lt) {
        if (i + lo <= lt && memcmp(t->p + i, old->p, lo) == 0) {
            if (n + lr + 1 > cap) { cap = (n + lr + 1) * 2; out = (char *)realloc(out, cap); }
            memcpy(out + n, rp, lr);
            n += lr;
            i += lo;
        } else {
            if (n + 2 > cap) { cap = cap * 2 + 2; out = (char *)realloc(out, cap); }
            out[n++] = t->p[i++];
        }
    }
    out[n] = 0;
    SText *r = (SText *)malloc(sizeof(SText));
    r->p = out;
    r->len = 0;
    for (size_t k = 0; k < n; k++) if (((unsigned char)out[k] & 0xC0) != 0x80) r->len++;
    return r;
}

long rt_text_cmp(SText *a, SText *b) {
    const char *x = (a && a->p) ? a->p : "";
    const char *y = (b && b->p) ? b->p : "";
    int c = strcmp(x, y);
    return c < 0 ? -1 : (c > 0 ? 1 : 0);
}

long rt_text_to_hexnum(SText *t) {
    if (!t || !t->p) return 0;
    return strtol(t->p, NULL, 16);
}

SText *rt_i64_to_hex(long v) {
    char buf[32];
    snprintf(buf, sizeof buf, "%lX", v);
    return rt_text_lit(buf);
}

SText *rt_i64_to_bin(long v) {
    if (v == 0) return rt_text_lit("0");
    unsigned long u = (unsigned long)v;
    char tmp[80];
    int k = 0;
    while (u && k < 79) { tmp[k++] = (char)('0' + (u & 1)); u >>= 1; }
    char buf[80];
    int n = 0;
    for (int i = k - 1; i >= 0; i--) buf[n++] = tmp[i];
    buf[n] = 0;
    return rt_text_lit(buf);
}

/* 系统内置（§1.4.1）：文件、参数、错误流、时间、随机、断言、终止。 */
static int rt_argc = 0;
static char **rt_argv = NULL;

void rt_init_args(int argc, char **argv) {
    rt_argc = argc;
    rt_argv = argv;
}

SText *rt_read_text(SText *path) {
    if (!path || !path->p) return rt_text_lit("");
    FILE *f = fopen(path->p, "rb");
    if (!f) return rt_text_lit("");
    fseek(f, 0, SEEK_END);
    long n = ftell(f);
    fseek(f, 0, SEEK_SET);
    if (n < 0) { fclose(f); return rt_text_lit(""); }
    char *buf = (char *)malloc((size_t)n + 1);
    size_t got = fread(buf, 1, (size_t)n, f);
    buf[got] = 0;
    fclose(f);
    SText *t = rt_text_lit(buf);
    free(buf);
    return t;
}

void rt_write_text(SText *path, SText *t) {
    if (!path || !path->p) return;
    FILE *f = fopen(path->p, "wb");
    if (!f) return;
    if (t && t->p) fwrite(t->p, 1, strlen(t->p), f);
    fclose(f);
}

SText *rt_read_arg(long i) {
    if (i < 0 || i >= rt_argc) return rt_text_lit("");
    return rt_text_lit(rt_argv[i]);
}

/* 环境变量：不存在时返回空文本（与各平台 getenv 一致，不报错）。 */
SText *rt_read_env(SText *k) {
    const char *v = getenv(k && k->p ? k->p : "");
    return rt_text_lit(v ? v : "");
}

/* 子进程句柄表：C 侧用 popen 拿管道，等 pclose 时取退出码。 */
static FILE *rt_procs[64];
static int rt_proc_n = 0;

long rt_spawn(SText *cmd) {
    if (!cmd || !cmd->p || cmd->p[0] == 0) return -1;
    if (rt_proc_n >= 64) return -1;
    FILE *p = popen(cmd->p, "r");
    if (!p) return -1;
    rt_procs[rt_proc_n] = p;
    rt_proc_n++;
    return rt_proc_n;
}

long rt_wait(long h) {
    if (h <= 0 || h > rt_proc_n) return -1;
    FILE *p = rt_procs[h - 1];
    if (!p) return -1;
    rt_procs[h - 1] = NULL;
    int rc = pclose(p);
    if (rc == -1) return -1;
    if (WIFEXITED(rc)) return WEXITSTATUS(rc);
    return -1;
}

/* 网络：TCP 客户端最小闭环。句柄 1..64，0 表示空槽。 */
static int rt_socks[64];

static int rt_split_addr(const char *s, char *host, size_t hn, char *port, size_t pn) {
    const char *c = strrchr(s, ':');
    if (!c) return -1;
    size_t hl = (size_t)(c - s);
    if (hl == 0 || hl >= hn) return -1;
    memcpy(host, s, hl);
    host[hl] = 0;
    snprintf(port, pn, "%s", c + 1);
    return 0;
}

long rt_connect(SText *addr) {
    if (!addr || !addr->p) return -1;
    char host[256], port[32];
    if (rt_split_addr(addr->p, host, sizeof host, port, sizeof port) != 0) return -1;
    struct addrinfo hints, *res = NULL;
    memset(&hints, 0, sizeof hints);
    hints.ai_family = AF_UNSPEC;
    hints.ai_socktype = SOCK_STREAM;
    if (getaddrinfo(host, port, &hints, &res) != 0 || !res) return -1;
    int fd = -1;
    for (struct addrinfo *p = res; p; p = p->ai_next) {
        fd = socket(p->ai_family, p->ai_socktype, p->ai_protocol);
        if (fd < 0) continue;
        if (connect(fd, p->ai_addr, p->ai_addrlen) == 0) break;
        close(fd);
        fd = -1;
    }
    freeaddrinfo(res);
    if (fd < 0) return -1;
    for (int i = 0; i < 64; i++) {
        if (rt_socks[i] == 0) { rt_socks[i] = fd; return i + 1; }
    }
    close(fd);
    return -1;
}

long rt_send_text(long h, SText *t) {
    if (h <= 0 || h > 64) return -1;
    int fd = rt_socks[h - 1];
    if (fd <= 0 || !t || !t->p) return -1;
    long n = (long)send(fd, t->p, strlen(t->p), 0);
    return n;
}

SText *rt_recv_text(long h) {
    if (h <= 0 || h > 64) return rt_text_lit("");
    int fd = rt_socks[h - 1];
    if (fd <= 0) return rt_text_lit("");
    char buf[4096];
    size_t n = 0;
    while (n < sizeof buf - 1) {
        char c;
        long r = (long)recv(fd, &c, 1, 0);
        if (r <= 0) break;
        if (c == '\n') break;
        buf[n++] = c;
    }
    buf[n] = 0;
    if (n > 0 && buf[n - 1] == '\r') buf[n - 1] = 0;
    return rt_text_lit(buf);
}

void rt_close_conn(long h) {
    if (h <= 0 || h > 64) return;
    int fd = rt_socks[h - 1];
    if (fd > 0) close(fd);
    rt_socks[h - 1] = 0;
}

void rt_write_err(SText *t) {
    if (!t || !t->p) return;
    fwrite(t->p, 1, strlen(t->p), stderr);
    fflush(stderr);
}

long rt_now(void) { return (long)time(NULL); }

void rt_sleep_ms(long ms) {
    if (ms <= 0) return;
    struct timespec ts;
    ts.tv_sec = (time_t)(ms / 1000);
    ts.tv_nsec = (long)((ms % 1000) * 1000000L);
    nanosleep(&ts, NULL);
}

long rt_rand_range(long a, long b) {
    static unsigned long seed = 0;
    if (b < a) return a;
    if (!seed) seed = (unsigned long)time(NULL) ^ 0x9E3779B97F4A7C15UL;
    seed = seed * 6364136223846793005UL + 1442695040888963407UL;
    unsigned long span = (unsigned long)(b - a) + 1UL;
    return a + (long)((seed >> 33) % span);
}

void rt_assert(long v) {
    if (!v) {
        fputs("断言失败\n", stderr);
        exit(1);
    }
}

void rt_exit(long c) { exit((int)c); }

/* 列表内置（§1.4.1）：排序返回新列表（升序），寻找返回 1 基下标或 0。 */
SList *rt_list_sort(SList *l) {
    long n = l ? l->n : 0;
    SList *r = rt_new_list();
    for (long i = 0; i < n; i++) rt_push(r, l->d[i]);
    for (long i = 1; i < n; i++) {
        long k = r->d[i], j = i - 1;
        while (j >= 0 && r->d[j] > k) { r->d[j + 1] = r->d[j]; j--; }
        r->d[j + 1] = k;
    }
    return r;
}

long rt_list_find(SList *l, long v) {
    if (!l) return 0;
    for (long i = 0; i < l->n; i++) if (l->d[i] == v) return i + 1;
    return 0;
}
`

// 渲染C 把三地址程序写成 C 源码。
func 渲染C(p *程序) string {
	r := &渲染{程: p, 语言: "c", 枚举集: 枚举名集(p), 变量类型: 全局类型表(p)}
	r.行("/* 由 Serica 编译器生成（目标：C） */")
	r.b.WriteString(c运行时代码)
	r.空行()
	if 常 := 枚举常量(p); len(常) > 0 {
		r.行("/* 枚举成员（§1.8.2：枚举用整数表示） */")
		for _, 一 := range 常 {
			片段 := strings.SplitN(一, "=", 2)
			r.行(fmt.Sprintf("#define %s %s", 片段[0], 片段[1]))
		}
		r.空行()
	}
	// 定长数组在 C 里不是可赋值类型，包一层 struct 才有值语义（§1.10.1）
	for _, 形 := range c数组类型集(p) {
		元, 长, _ := 数组形状(形)
		r.行(fmt.Sprintf("typedef struct { %s d[%s]; } %s;", cType(元), 长, c数组名(元, 长)))
	}
	if len(c数组类型集(p)) > 0 {
		r.空行()
	}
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
		t := r.类型(g.类型)
		if t == "void" {
			t = "long long"
		}
		r.行(fmt.Sprintf("%s %s;", t, g.名))
	}
	// 通道变量（§1.11.5）：结构体本身在文件作用域，缓冲与条件变量在主程序入口初始化
	for _, ch := range p.通道 {
		r.行(fmt.Sprintf("SericaChan ch_%s;", ch.名))
	}
	// 互斥量：C 的标识符不能是中文，按出现顺序编号成 mu_0、mu_1……
	// 手册 §1.11.4 要求加锁/解锁真生效；早先 C 这里是空实现（R-SER-181）
	if 锁 := 锁名集(p); len(锁) > 0 {
		r.锁名 = map[string]string{}
		for i, 名 := range 锁 {
			ascii := fmt.Sprintf("mu_%d", i)
			r.锁名[名] = ascii
			r.行("static pthread_mutex_t " + ascii + " = PTHREAD_MUTEX_INITIALIZER;")
		}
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
	// 并行任务函数定义放在最后：par_begin 处已在块内做了函数声明
	r.b.WriteString(r.尾.String())
	return r.b.String()
}

func (r *渲染) 发主程序C() {
	r.行("int main(int argc, char **argv) {")
	r.缩++
	// 读取参数【n】要能看到 argv。早先 C 的 main 是 (void)、也没调 rt_init_args，
	// 于是「读取参数」永远返回空文本，读文件、命令行参数一路全废（R-SER-178）
	r.行("rt_init_args(argc, argv);")
	p := r.程
	// 全局列表在入口分配：全局变量默认是 NULL，不分配的话追加/下标全是空操作
	for _, g := range p.全局 {
		if strings.Contains(g.类型, "list") {
			初始化 := "rt_new_list"
			switch 列表槽型(g.类型) {
			case "Float64":
				初始化 = "rt_new_flist"
			case "Text":
				初始化 = "rt_new_tlist"
			case "Bool":
				初始化 = "rt_new_blist"
			case "Record":
				初始化 = "rt_new_rlist"
			}
			r.行(fmt.Sprintf("%s = %s();", g.名, 初始化))
		}
	}
	for _, ch := range p.通道 {
		r.行(fmt.Sprintf("rt_chan_init(&ch_%s, %s);", ch.名, ch.容量))
	}
	for _, 例 := range 例子集(p) {
		r.行("{")
		r.缩++
		名表 := map[string]string{}
		// §1.6.6：`(expect 名 值)` 是期望值，规则段跑完要比对
		var 期望 []string
		期望值 := map[string]string{}
		期望类型 := map[string]string{}
		for _, st := range 例 {
			if len(st.List) >= 3 && st.List[0].Atom == "expect" {
				名 := st.List[1].Atom
				值, _ := 例值C(r.程, st.List[2])
				if 值 == "" {
					// 例段期望值是复合表达式（函数调用等）：这个迷你解释器解析不了。
					// 以前直接 continue，等于**静默丢掉这条断言**，例段看起来通过
					// 其实什么都没验（R-SER-349）。宁可显式失败也不给假绿。
					r.行("rt_raise(rt_text_lit(\"例段期望值的写法本目标暂不支持（§1.6.6）：期望值只支持字面量、构造、列表字面量\"));")
					r.行("rt_err_fatal();")
					continue
				}
				期望 = append(期望, 名)
				期望值[名] = 值
				期望类型[名] = r.类型of(名)
				continue
			}
			if len(st.List) < 4 || st.List[0].Atom != "let" {
				continue
			}
			名 := st.List[1].Atom
			t := 类型串(st.List[2])
			名表[名] = t
			r.发例值C在(t, 名, st.List[3], r.是全局名(名))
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
			r.行("if (rt_err_peek() != 0) { rt_err_fatal(); return 0; }")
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
		// §1.6.6 第 3、4 步：比对期望值
		for _, 名 := range 期望 {
			实际 := 名
			if _, 是参 := 名表[名]; !是参 && !r.是全局名(名) {
				if cType(结果) == "void" {
					continue
				}
				实际 = "r"
			}
			// 文本在 C 里是 SText*：`!=` 比的是指针，内容相等要用 rt_text_eq
			switch cType(期望类型[名]) {
			case "SText*":
				r.行(fmt.Sprintf("if (!rt_text_eq(%s, %s)) {", 实际, 期望值[名]))
			default:
				r.行(fmt.Sprintf("if (%s != %s) {", 实际, 期望值[名]))
			}
			r.缩++
			r.行("rt_raise(rt_text_lit(\"例段断言失败：期望不符（§1.6.6）\"));")
			r.行("rt_err_fatal();")
			r.缩--
			r.行("}")
		}
		r.缩--
		r.行("}")
	}
	if LeakCheckOn() {
		r.行("serica_leak_report();")
	}
	// 运行时异常标志必须在顶层收口（§1.12.2）：抛出只置标志，
	// 没人接住时这里打印并以 1 退出（R-SER-211）
	r.行("rt_err_fatal();")
	r.行("return 0;")
	r.缩--
	r.行("}")
}

func (r *渲染) 发例值C(t, 名 string, n *sir.Node) {
	r.发例值C在(t, 名, n, false)
}

// 发例值C在 是 发例值C 的本体。只赋值=true 时不给名字加类型前缀——
// `设定：`/`输出：` 声明的名字在 C 里是模块级全局，例段里再 `long long jia = 10;`
// 会建一个同名局部遮住它，而 `rule()` 读的是全局，于是拿到 0（R-SER-348）。
func (r *渲染) 发例值C在(t, 名 string, n *sir.Node, 只赋值 bool) {
	ct := cType(t)
	声明 := func(值 string) string {
		if 只赋值 {
			return fmt.Sprintf("%s = %s;", 名, 值)
		}
		return fmt.Sprintf("%s %s = %s;", ct, 名, 值)
	}
	// 记录构造里有列表字面量字段：复合字面量表达不了「建列表 + 逐个 push」，
	// 只能展开成语句，否则 `考生【三科：列表【95、95、95】】` 会传进去一个空列表（R-SER-210）
	if n != nil && len(n.List) >= 2 && n.List[0].Atom == "call" && 有列表字面量字段(n) {
		if _, 是记录 := r.程.记录[n.List[1].Atom]; 是记录 {
			if !只赋值 {
				r.行(fmt.Sprintf("%s %s;", ct, 名))
			}
			for _, 参 := range n.List[2:] {
				if len(参.List) < 3 || 参.List[0].Atom != "labeled" {
					continue
				}
				字段 := 参.List[1].Atom
				子 := 参.List[len(参.List)-1]
				if 子 != nil && len(子.List) >= 1 && 子.List[0].Atom == "list-literal" {
					r.行(fmt.Sprintf("%s.%s = rt_new_list();", 名, 字段))
					for _, e := range 子.List[1:] {
						v, _ := 例值C(r.程, e)
						r.行(fmt.Sprintf("rt_push(%s.%s, %s);", 名, 字段, v))
					}
					continue
				}
				v, _ := 例值C(r.程, 子)
				if v == "" {
					v = "0"
				}
				r.行(fmt.Sprintf("%s.%s = %s;", 名, 字段, v))
			}
			return
		}
	}
	if 值, ok := 例值C(r.程, n); ok {
		r.行(声明(值))
		return
	}
	// 列表字面量：逐个 push
	if n != nil && len(n.List) >= 2 && n.List[0].Atom == "list-literal" {
		r.行(声明("rt_new_list()"))
		for _, e := range n.List[1:] {
			v, _ := 例值C(r.程, e)
			r.行(fmt.Sprintf("rt_push(%s, %s);", 名, v))
		}
		return
	}
	r.行(声明(零字面("c", t)))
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
					子 := 参.List[len(参.List)-1]
					v, _ := 例值C(p, 子)
					if v == "" && 子 != nil && len(子.List) >= 1 && 子.List[0].Atom == "list-literal" {
						// `列表【】`：C 里没有静态空列表字面量，只能调 rt_new_list()
						v = "rt_new_list()"
					}
					if v == "" {
						v = "0"
					}
					段 = append(段, "."+参.List[1].Atom+" = "+v)
				}
			}
			return "(struct " + n.List[1].Atom + "){ " + strings.Join(段, ", ") + " }", true
		}
	}
	return "", false
}

// 有列表字面量字段 判断记录构造里是否有 `字段：列表【…】` 形式的参数。
func 有列表字面量字段(n *sir.Node) bool {
	for _, 参 := range n.List[2:] {
		if len(参.List) < 3 || 参.List[0].Atom != "labeled" {
			continue
		}
		子 := 参.List[len(参.List)-1]
		if 子 != nil && len(子.List) >= 1 && 子.List[0].Atom == "list-literal" {
			return true
		}
	}
	return false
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

// c数组类型集 扫全程序，收集用到的定长数组类型串（去重保序）。
func c数组类型集(p *程序) []string {
	见 := map[string]bool{}
	var 出 []string
	收 := func(t string) {
		if 元, 长, ok := 数组形状(t); ok && 长 != "" {
			形 := "(array " + 元 + " " + 长 + ")"
			if !见[形] {
				见[形] = true
				出 = append(出, 形)
			}
		}
	}
	for _, g := range p.全局 {
		收(g.类型)
	}
	for _, f := range p.函数 {
		for _, 条 := range f.指令 {
			收(条.T)
		}
		for _, 局 := range f.局部 {
			收(局.类型)
		}
		for _, 参 := range f.参数 {
			收(参.类型)
		}
	}
	return 出
}
