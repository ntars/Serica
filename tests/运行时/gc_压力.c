/* T-M6-01 内存压力测试：幼代分配 → 标记-清除 → 晋升老代，检查存活字节不膨胀。 */
#include <stdio.h>
#include <stdlib.h>

#include "runtime.inc"

int main(void) {
    const long 轮数 = 200000;
    const long 根数 = 64;
    long 峰值 = 0;
    long 已回收 = 0;

    for (long i = 0; i < 轮数; i++) {
        SericaObj *o = serica_gc_alloc(64);
        /* 每 8 个对象挂一条引用链，模拟容器结构 */
        if (i % 8 == 0) {
            SericaObj *子 = serica_gc_alloc(32);
            serica_gc_addref(o, 子);
        }
        if (i < 根数) serica_gc_root_push(o);
        if (i % 5000 == 4999) {
            已回收 += serica_gc_collect();
            serica_gc_promote();
            long 活 = serica_gc_live_bytes();
            if (活 > 峰值) 峰值 = 活;
            /* 存活字节必须被根集约束：根 64 个（64B + 32B 子对象）× 若干代 */
            if (活 > 1024L * 1024L) {
                fprintf(stderr, "内存膨胀：live=%ld 字节\n", 活);
                return 2;
            }
        }
    }

    printf("轮数=%ld 分配=%ld 回收=%ld 存活=%ld 峰值=%ld 晋升=%ld 回收轮次=%ld\n",
           轮数, serica_gc_allocs(), 已回收, serica_gc_live_bytes(), 峰值,
           serica_gc_promoted(), serica_gc_collections());
    if (serica_gc_live_bytes() > 1024L * 1024L) return 3;
    if (已回收 <= 0) return 4;
    /* 无根回收：所有对象都必须被回收，存活归零才算不泄漏 */
    while (serica_gc_roots() > 0) serica_gc_root_pop();
    serica_gc_collect();
    if (serica_gc_live_bytes() != 0) {
        fprintf(stderr, "泄漏：存活 %ld 字节\n", serica_gc_live_bytes());
        return 5;
    }
    printf("GC 压力测试通过\n");
    return 0;
}
