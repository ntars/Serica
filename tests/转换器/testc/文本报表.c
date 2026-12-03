/*
 * 文本报表（C 版）
 *
 * 覆盖：const char* 参数、strlen、字符串字面量拼接、printf 的多说明符、
 *       while / do-while、字符数组。
 *
 * 编译：cc -O2 -o 文本报表 文本报表.c
 */

#include <stdio.h>
#include <string.h>

/* 句子的字数。 */
int 句长(const char *s) {
    return strlen(s);
}

/* 两个字数的差。 */
int 长度差(const char *a, const char *b) {
    return strlen(a) - strlen(b);
}

/* 比较两个句子长度：甲长返回 1，乙长返回 2，一样返回 0。 */
int 比长度(const char *a, const char *b) {
    int la = strlen(a);
    int lb = strlen(b);
    if (la > lb) {
        return 1;
    }
    if (la < lb) {
        return 2;
    }
    return 0;
}

/* 分隔线长度：n 个短横。 */
int 线长(int 宽度) {
    return 宽度;
}

/* 次数描述。 */
int 次数档(int n) {
    if (n > 0) {
        return 1;
    }
    if (n < 0) {
        return 2;
    }
    return 0;
}

/* 单位换算。 */
int 折算(int 数值, int 倍率) {
    return 数值 * 倍率;
}

/* 累加 0..n-1。 */
int 计数到(int 上限) {
    int total = 0;
    int i = 0;
    while (i < 上限) {
        total = total + i;
        i = i + 1;
    }
    return total;
}

/* 数字转文字的档位名（用码点表示，避免建表）。 */
int 档位码(int 分数) {
    if (分数 >= 90) {
        return 4;
    }
    if (分数 >= 80) {
        return 3;
    }
    if (分数 >= 70) {
        return 2;
    }
    if (分数 >= 60) {
        return 1;
    }
    return 0;
}

/* 报表行的数值部分：分数乘以权重。 */
int 加权(int 分数, int 权重) {
    return 分数 * 权重;
}

/* 一行里最多几列（样例里固定）。 */
int 列数(void) {
    return 4;
}

/* 三角形面积的两倍（避免小数）：底乘高。 */
int 倍面积(int 底, int 高) {
    return 底 * 高;
}

/* 矩形周长。 */
int 周长(int 长, int 宽) {
    return 2 * (长 + 宽);
}

/* 平均值（整数）。 */
int 平均(int 总和, int 个数) {
    if (个数 == 0) {
        return 0;
    }
    return 总和 / 个数;
}

/* 百分比（整数，返回 0-100）。 */
int 百分比(int 部分, int 全体) {
    if (全体 == 0) {
        return 0;
    }
    return 部分 * 100 / 全体;
}

/* 位数（十进制）。 */
int 位宽(int n) {
    if (n < 0) {
        n = -n;
    }
    if (n == 0) {
        return 1;
    }
    int c = 0;
    while (n > 0) {
        c = c + 1;
        n = n / 10;
    }
    return c;
}

/* 重复累加：把 句 的字节长度累加 n 次。 */
int 重复长(const char *s, int n) {
    int total = 0;
    int i = 0;
    while (i < n) {
        total = total + strlen(s);
        i = i + 1;
    }
    return total;
}

/* 用 do-while 求 1..n 的平方和。 */
int 平方和(int n) {
    int total = 0;
    int i = 1;
    do {
        total = total + i * i;
        i = i + 1;
    } while (i <= n);
    return total;
}

/* 两个数里的较大者。 */
int 较大(int a, int b) {
    if (a > b) {
        return a;
    }
    return b;
}

/* 两个数里的较小者。 */
int 较小(int a, int b) {
    if (a < b) {
        return a;
    }
    return b;
}

/* 三个数的中位（用较大/较小组合，不排序）。 */
int 中位(int a, int b, int c) {
    int 大 = 较大(较大(a, b), c);
    int 小 = 较小(较小(a, b), c);
    return a + b + c - 大 - 小;
}

/* 累乘到 n。 */
int 连乘(int n) {
    int r = 1;
    int i = 1;
    while (i <= n) {
        r = r * i;
        i = i + 1;
    }
    return r;
}

/* 交错和：1 - 2 + 3 - 4 ... 到 n。 */
int 交错和(int n) {
    int total = 0;
    for (int i = 1; i <= n; i++) {
        if (i % 2 == 0) {
            total = total - i;
        } else {
            total = total + i;
        }
    }
    return total;
}

/* 报表页脚里的一行字数（含分隔线）。 */
int 页脚长(int 宽度) {
    return 线长(宽度) + 句长("sum");
}

int main(void) {
    int 分数 = 75;
    int 总分 = 751;
    int 人数 = 10;

    printf("%d\n", 句长("report"));
    printf("%d\n", 长度差("longsentence", "short"));
    printf("%d\n", 比长度("longsentence", "short"));
    printf("%d\n", 比长度("short", "longsentence"));
    printf("%d\n", 比长度("same", "same"));
    printf("%d\n", 次数档(5));
    printf("%d\n", 次数档(-3));
    printf("%d\n", 次数档(0));
    printf("%d\n", 折算(75, 10));
    printf("%d\n", 计数到(100));
    printf("%d\n", 档位码(分数));
    printf("%d\n", 加权(分数, 人数));
    printf("%d\n", 列数());
    printf("%d\n", 倍面积(12, 7));
    printf("%d\n", 周长(12, 7));
    printf("%d\n", 平均(总分, 人数));
    printf("%d\n", 百分比(分数, 100));
    printf("%d\n", 位宽(123456));
    printf("%d\n", 重复长("abc", 4));
    printf("%d\n", 平方和(30));

    printf("总数：%d 分\n", 总分);
    printf("人数：%d 人，平均：%d 分\n", 人数, 平均(总分, 人数));
    printf("百分比：%d\n", 百分比(分数, 100));
    printf("长句：%d，短句：%d\n", 句长("report"), 句长("ab"));
    printf("面积两倍：%d，周长：%d\n", 倍面积(12, 7), 周长(12, 7));
    printf("重复长：%d，平方和：%d\n", 重复长("abc", 4), 平方和(30));
    printf("档位 %d，加权 %d，位宽 %d\n", 档位码(分数), 加权(分数, 人数), 位宽(123456));

    printf("%d\n", 较大(12, 7));
    printf("%d\n", 较小(12, 7));
    printf("%d\n", 中位(9, 24, 15));
    printf("%d\n", 连乘(10));
    printf("%d\n", 交错和(10));
    printf("%d\n", 页脚长(8));
    printf("较大 %d，较小 %d，中位 %d\n", 较大(12, 7), 较小(12, 7), 中位(9, 24, 15));
    printf("连乘 %d，交错和 %d，页脚 %d\n", 连乘(10), 交错和(10), 页脚长(8));

    return 0;
}
