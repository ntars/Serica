// 数论工具箱：最大公约数、最小公倍数、快速幂取模、数字反转、回文判定、考拉兹步数。
//
// 这是 Rust 前端的第二个验收程序，覆盖：
//   - 多参数函数与递归调用
//   - while / for..in 两种循环
//   - if..else 与单边 if
//   - 复合赋值（+= -= *= /= %=）
//   - 比较、逻辑、取余与整数除法
//
// 明确不使用（不在 Rust 子集内）：struct / enum / Vec / String / 闭包 / 迭代器。

fn 最大公约数(a: i64, b: i64) -> i64 {
    let mut x: i64 = a;
    let mut y: i64 = b;
    while y != 0 {
        let t: i64 = y;
        y = x % y;
        x = t;
    }
    if x < 0 {
        return -x;
    }
    return x;
}

fn 最小公倍数(a: i64, b: i64) -> i64 {
    let g: i64 = 最大公约数(a, b);
    if g == 0 {
        return 0;
    }
    return a / g * b;
}

fn 快速幂取模(base: i64, exp: i64, m: i64) -> i64 {
    let mut r: i64 = 1;
    let mut b: i64 = base % m;
    let mut e: i64 = exp;
    while e > 0 {
        if e % 2 == 1 {
            r = r * b % m;
        }
        b = b * b % m;
        e /= 2;
    }
    return r % m;
}

fn 反转数字(n: i64) -> i64 {
    let mut r: i64 = 0;
    let mut x: i64 = n;
    if x < 0 {
        x = -x;
    }
    while x > 0 {
        r = r * 10 + x % 10;
        x /= 10;
    }
    return r;
}

fn 是回文数(n: i64) -> bool {
    if n < 0 {
        return false;
    }
    return 反转数字(n) == n;
}

fn 考拉兹步数(n: i64) -> i64 {
    let mut c: i64 = 0;
    let mut x: i64 = n;
    while x != 1 {
        if x % 2 == 0 {
            x /= 2;
        } else {
            x = 3 * x + 1;
        }
        c += 1;
        if c > 10000 {
            return -1;
        }
    }
    return c;
}

fn 各位数字和(n: i64) -> i64 {
    let mut s: i64 = 0;
    let mut x: i64 = n;
    if x < 0 {
        x = -x;
    }
    while x > 0 {
        s += x % 10;
        x /= 10;
    }
    return s;
}

fn 阶乘(n: i64) -> i64 {
    let mut r: i64 = 1;
    for i in 1..n + 1 {
        r *= i;
        if r < 0 {
            return -1;
        }
    }
    return r;
}

fn main() {
    println!("最大公约数 462 与 1071：{}", 最大公约数(462, 1071));
    println!("最小公倍数 21 与 6：{}", 最小公倍数(21, 6));
    println!("2 的 100 次方模 1000000007：{}", 快速幂取模(2, 100, 1000000007));
    println!("反转 12345：{}", 反转数字(12345));
    println!("12321 是回文：{}", 是回文数(12321));
    println!("12345 是回文：{}", 是回文数(12345));
    println!("27 的考拉兹步数：{}", 考拉兹步数(27));
    println!("987654321 的各位数字和：{}", 各位数字和(987654321));
    println!("10 的阶乘：{}", 阶乘(10));
    println!("20 的阶乘：{}", 阶乘(20));

    let mut 和: i64 = 0;
    for i in 1..1001 {
        和 += i * i;
    }
    println!("1 到 1000 的平方和：{}", 和);

    let mut 计数: i64 = 0;
    for i in 1..1000 {
        if 是回文数(i) {
            计数 += 1;
        }
    }
    println!("1000 以内回文数个数：{}", 计数);
}
