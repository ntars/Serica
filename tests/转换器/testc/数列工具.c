/*
 * 数列工具（C 版）
 *
 * 覆盖：for / while / do-while、取余、整数除法、函数互调、
 *       数组做备忘、printf 的整数与字面段。
 *
 * 编译：cc -O2 -o 数列工具 数列工具.c
 */

#include <stdio.h>

/* 判断偶数：1 是偶数，0 不是。 */
int 是偶数(int n) {
    return n % 2 == 0;
}

/* 判断素数。 */
int 是素数(int n) {
    if (n < 2) {
        return 0;
    }
    int d = 2;
    while (d * d <= n) {
        if (n % d == 0) {
            return 0;
        }
        d = d + 1;
    }
    return 1;
}

/* 因子个数。 */
int 因子个数(int n) {
    int count = 0;
    for (int d = 1; d <= n; d++) {
        if (n % d == 0) {
            count = count + 1;
        }
    }
    return count;
}

/* 因子和。 */
int 因子和(int n) {
    int total = 0;
    for (int d = 1; d <= n; d++) {
        if (n % d == 0) {
            total = total + d;
        }
    }
    return total;
}

/* 扣除自身和（不含自身）。 */
int 扣除自身和(int n) {
    return 因子和(n) - n;
}

/* 阶乘。 */
int 阶乘(int n) {
    int r = 1;
    for (int i = 2; i <= n; i++) {
        r = r * i;
    }
    return r;
}

/* 平方和 1^2 + 2^2 + ... + n^2。 */
int 平方和(int n) {
    int total = 0;
    for (int i = 1; i <= n; i++) {
        total = total + i * i;
    }
    return total;
}

/* 立方和。 */
int 立方和(int n) {
    int total = 0;
    for (int i = 1; i <= n; i++) {
        total = total + i * i * i;
    }
    return total;
}

/* 斐波那契第 n 项（从 1 开始）。 */
int 斐波那契(int n) {
    int a = 1;
    int b = 1;
    for (int i = 3; i <= n; i++) {
        int c = a + b;
        a = b;
        b = c;
    }
    return b;
}

/* 最大公约数（辗转相除）。 */
int 最大公约数(int a, int b) {
    while (b > 0) {
        int t = a % b;
        a = b;
        b = t;
    }
    return a;
}

/* 最小公倍数。 */
int 最小公倍数(int a, int b) {
    int g = 最大公约数(a, b);
    if (g == 0) {
        return 0;
    }
    return a / g * b;
}

/* 位数（十进制）。 */
int 位数(int n) {
    if (n == 0) {
        return 1;
    }
    int count = 0;
    int x = n;
    while (x > 0) {
        count = count + 1;
        x = x / 10;
    }
    return count;
}

/* 数位和。 */
int 数位和(int n) {
    int total = 0;
    int x = n;
    while (x > 0) {
        total = total + x % 10;
        x = x / 10;
    }
    return total;
}

/* 数位反转。 */
int 数位反转(int n) {
    int r = 0;
    int x = n;
    while (x > 0) {
        r = r * 10 + x % 10;
        x = x / 10;
    }
    return r;
}

/* 回文数：反转后与原数相等。 */
int 是回文数(int n) {
    return 数位反转(n) == n;
}

/* 完全数：扣除自身和等于自身。 */
int 是完数(int n) {
    return 扣除自身和(n) == n;
}

/* 素数计数（不超过 limit）。 */
int 素数计数(int limit) {
    int count = 0;
    for (int i = 2; i <= limit; i++) {
        if (是素数(i)) {
            count = count + 1;
        }
    }
    return count;
}

/* 不超过 limit 的最大完全数。 */
int 最大完数(int limit) {
    int best = 0;
    for (int i = 2; i <= limit; i++) {
        if (是完数(i)) {
            best = i;
        }
    }
    return best;
}

/* 阶梯和：1 + (1+2) + ... + (1+..+n)。 */
int 阶梯和(int n) {
    int total = 0;
    int i = 1;
    do {
        total = total + i * (i + 1) / 2;
        i = i + 1;
    } while (i <= n);
    return total;
}

/* 二倍累积。 */
int 二倍累积(int k) {
    int r = 1;
    for (int i = 0; i < k; i++) {
        r = r * 2;
    }
    return r;
}

int main(void) {
    printf("%d\n", 阶乘(10));
    printf("%d\n", 斐波那契(20));
    printf("%d\n", 最大公约数(84, 36));
    printf("%d\n", 最小公倍数(21, 6));
    printf("%d\n", 因子个数(36));
    printf("%d\n", 因子和(36));
    printf("%d\n", 平方和(30));
    printf("%d\n", 立方和(10));
    printf("%d\n", 素数计数(100));
    printf("%d\n", 最大完数(1000));
    printf("%d\n", 位数(123456));
    printf("%d\n", 数位和(123456));
    printf("%d\n", 数位反转(12345));
    printf("%d\n", 是回文数(12321));
    printf("%d\n", 是回文数(12345));
    printf("%d\n", 阶梯和(10));
    printf("%d\n", 二倍累积(10));
    printf("%d\n", 是偶数(50));
    printf("%d\n", 是偶数(51));
    printf("%d\n", 是素数(97));
    printf("%d\n", 是素数(91));

    printf("阶乘 %d，斐波那契 %d\n", 阶乘(10), 斐波那契(20));
    printf("素数 %d 个，最大完全数 %d\n", 素数计数(100), 最大完数(1000));
    printf("数位和 %d，反转 %d\n", 数位和(123456), 数位反转(12345));

    return 0;
}
