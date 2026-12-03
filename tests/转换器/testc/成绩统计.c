/*
 * 成绩统计（C 版）
 *
 * 覆盖：一维数组、数组形参、for / while、多函数互调、printf 的格式串
 *       （整数说明符、字面段、转义换行）、if 的多级守卫句。
 *
 * 编译：cc -O2 -o 成绩统计 成绩统计.c
 */

#include <stdio.h>

/* 总分：把分数表里的每一项累加。 */
int 总分(int *scores, int n) {
    int total = 0;
    for (int i = 0; i < n; i++) {
        total = total + scores[i];
    }
    return total;
}

/* 平均分：总分除以人数，整数截断。 */
int 平均分(int *scores, int n) {
    if (n == 0) {
        return 0;
    }
    int t = 总分(scores, n);
    return t / n;
}

/* 档次：按分数返回档次名（返回码，0=待提升 1=及格 2=中 3=良 4=优）。 */
int 档次(int score) {
    if (score >= 90) {
        return 4;
    }
    if (score >= 80) {
        return 3;
    }
    if (score >= 70) {
        return 2;
    }
    if (score >= 60) {
        return 1;
    }
    return 0;
}

/* 数某一档的人数。 */
int 数档(int *scores, int n, int 目标档) {
    int count = 0;
    for (int i = 0; i < n; i++) {
        if (档次(scores[i]) == 目标档) {
            count = count + 1;
        }
    }
    return count;
}

/* 最高分。 */
int 最高分(int *scores, int n) {
    int m = 0;
    for (int i = 0; i < n; i++) {
        if (scores[i] > m) {
            m = scores[i];
        }
    }
    return m;
}

/* 最低分：从 100 往下找。 */
int 最低分(int *scores, int n) {
    int m = 100;
    for (int i = 0; i < n; i++) {
        if (scores[i] < m) {
            m = scores[i];
        }
    }
    return m;
}

/* 及格人数。 */
int 及格以上(int *scores, int n) {
    int count = 0;
    int i = 0;
    while (i < n) {
        if (scores[i] >= 60) {
            count = count + 1;
        }
        i = i + 1;
    }
    return count;
}

/* 极差：最高分减最低分。 */
int 极差(int *scores, int n) {
    return 最高分(scores, n) - 最低分(scores, n);
}

/* 高于平均分的人数。 */
int 高于平均(int *scores, int n) {
    int avg = 平均分(scores, n);
    int count = 0;
    for (int i = 0; i < n; i++) {
        if (scores[i] > avg) {
            count = count + 1;
        }
    }
    return count;
}

/* 中位数：对有序表取中间（这里假定已升序，样例里手动构造）。 */
int 中位数(int *scores, int n) {
    if (n == 0) {
        return 0;
    }
    if (n % 2 == 1) {
        return scores[n / 2];
    }
    int a = scores[n / 2 - 1];
    int b = scores[n / 2];
    return (a + b) / 2;
}

/* 偶数分的人数。 */
int 偶数分(int *scores, int n) {
    int count = 0;
    for (int i = 0; i < n; i++) {
        if (scores[i] % 2 == 0) {
            count = count + 1;
        }
    }
    return count;
}

/* 分数段人数：low <= 分数 < high。 */
int 段内人数(int *scores, int n, int low, int high) {
    int count = 0;
    for (int i = 0; i < n; i++) {
        if (scores[i] >= low && scores[i] < high) {
            count = count + 1;
        }
    }
    return count;
}

/* 离差平方和：Σ(x-平均)^2，用来衡量离散程度。 */
int 离差平方和(int *scores, int n) {
    int avg = 平均分(scores, n);
    int total = 0;
    for (int i = 0; i < n; i++) {
        int d = scores[i] - avg;
        total = total + d * d;
    }
    return total;
}

/* 平均离差平方（未开根，只做整数除法）。 */
int 平均离差(int *scores, int n) {
    if (n == 0) {
        return 0;
    }
    return 离差平方和(scores, n) / n;
}

/* 前 位 项之和：用来做累积分布。 */
int 累计到(int *scores, int n, int 位) {
    int total = 0;
    int 止 = 位;
    if (止 > n) {
        止 = n;
    }
    for (int i = 0; i < 止; i++) {
        total = total + scores[i];
    }
    return total;
}

/* 相邻两项的最大间隔。 */
int 最大间隔(int *scores, int n) {
    if (n < 2) {
        return 0;
    }
    int m = 0;
    for (int i = 1; i < n; i++) {
        int d = scores[i] - scores[i - 1];
        if (d < 0) {
            d = -d;
        }
        if (d > m) {
            m = d;
        }
    }
    return m;
}

/* 最长连续及格段长度。 */
int 最长连续及格(int *scores, int n) {
    int 当前 = 0;
    int 最长 = 0;
    /* Serica 的条件句分支里不能再嵌条件句，这里拆成三条并列判断，语义等价：
       及格则当前加一、再比最长；不及格则清零。 */
    for (int i = 0; i < n; i++) {
        if (scores[i] >= 60) {
            当前 = 当前 + 1;
        }
        if (scores[i] >= 60 && 当前 > 最长) {
            最长 = 当前;
        }
        if (scores[i] < 60) {
            当前 = 0;
        }
    }
    return 最长;
}

/* 全距内的满分人数（100 分）。 */
int 满分人数(int *scores, int n) {
    int count = 0;
    for (int i = 0; i < n; i++) {
        if (scores[i] == 100) {
            count = count + 1;
        }
    }
    return count;
}

/* 加权总分：前面的分数权重更高（权重 = n - i）。 */
int 加权总分(int *scores, int n) {
    int total = 0;
    for (int i = 0; i < n; i++) {
        total = total + scores[i] * (n - i);
    }
    return total;
}

int main(void) {
    int scores[10] = {95, 82, 71, 60, 45, 88, 92, 76, 59, 83};
    int n = 10;

    printf("%d\n", 总分(scores, n));
    printf("%d\n", 平均分(scores, n));
    printf("%d\n", 最高分(scores, n));
    printf("%d\n", 最低分(scores, n));
    printf("%d\n", 及格以上(scores, n));
    printf("%d\n", 极差(scores, n));
    printf("%d\n", 高于平均(scores, n));
    printf("%d\n", 偶数分(scores, n));
    printf("%d\n", 数档(scores, n, 4));
    printf("%d\n", 数档(scores, n, 3));
    printf("%d\n", 数档(scores, n, 2));
    printf("%d\n", 数档(scores, n, 1));
    printf("%d\n", 数档(scores, n, 0));
    printf("%d\n", 段内人数(scores, n, 60, 80));
    printf("%d\n", 段内人数(scores, n, 80, 101));

    printf("总分：%d 分，人数：%d 人\n", 总分(scores, n), n);
    printf("极差：%d，平均：%d\n", 极差(scores, n), 平均分(scores, n));
    printf("优 %d 人，良 %d 人\n", 数档(scores, n, 4), 数档(scores, n, 3));

    printf("%d\n", 离差平方和(scores, n));
    printf("%d\n", 平均离差(scores, n));
    printf("%d\n", 累计到(scores, n, 5));
    printf("%d\n", 最大间隔(scores, n));
    printf("%d\n", 最长连续及格(scores, n));
    printf("%d\n", 满分人数(scores, n));
    printf("%d\n", 加权总分(scores, n));
    printf("离差平方和 %d，平均离差 %d\n", 离差平方和(scores, n), 平均离差(scores, n));
    printf("前五项 %d，加权 %d\n", 累计到(scores, n, 5), 加权总分(scores, n));

    return 0;
}
