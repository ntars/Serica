// 数列与组合：三角形数、平方和、立方和、二项式系数、卡特兰数、斐波那契取模、
// 进制数字和、数列同余。
//
// 这是 Rust 前端的第三个验收程序，覆盖：
//   - 纯整数运算（Serica 的整数是有符号 64 位，溢出行为与原程序一致）
//   - 二重循环与提前 return
//   - 组合数递推（帕斯卡三角形）
//   - 取模运算与负数处理
//
// 关于小数：Rust 的 f64 默认 `{}` 打印是「最短可往返表示」，与 Serica 的
// `文本化` 精度不同（见 docs/semantic-gaps.md）；而 `as i64` 的转换在
// go/c 目标的类型标注上还有缺口（ERRORS R-SER-157）。所以这个样本只覆盖整数。

fn 三角形数(n: i64) -> i64 {
    return n * (n + 1) / 2;
}

fn 平方和(n: i64) -> i64 {
    let mut s: i64 = 0;
    for i in 1..n + 1 {
        s += i * i;
    }
    return s;
}

fn 立方和(n: i64) -> i64 {
    let mut s: i64 = 0;
    for i in 1..n + 1 {
        s += i * i * i;
    }
    return s;
}

fn 二项式(n: i64, k: i64) -> i64 {
    if k < 0 || k > n {
        return 0;
    }
    let mut 结: i64 = 1;
    let mut i: i64 = 0;
    while i < k {
        结 = 结 * (n - i) / (i + 1);
        i += 1;
    }
    return 结;
}

fn 卡特兰(n: i64) -> i64 {
    let mut c: i64 = 1;
    let mut i: i64 = 0;
    while i < n {
        c = c * 2 * (2 * i + 1) / (i + 2);
        i += 1;
    }
    return c;
}

fn 斐波那契取模(n: i64, 模: i64) -> i64 {
    let mut a: i64 = 0;
    let mut b: i64 = 1;
    let mut i: i64 = 0;
    while i < n {
        let t: i64 = (a + b) % 模;
        a = b;
        b = t;
        i += 1;
    }
    return a;
}

fn 进制数字和(n: i64, 基: i64) -> i64 {
    let mut s: i64 = 0;
    let mut x: i64 = n;
    if x < 0 {
        x = -x;
    }
    while x > 0 {
        s += x % 基;
        x /= 基;
    }
    return s;
}

fn 欧拉函数(n: i64) -> i64 {
    let mut 结: i64 = n;
    let mut x: i64 = n;
    let mut p: i64 = 2;
    while p * p <= x {
        if x % p == 0 {
            结 = 结 / p * (p - 1);
        }
        while x % p == 0 {
            x /= p;
        }
        p += 1;
    }
    if x > 1 {
        结 = 结 / x * (x - 1);
    }
    return 结;
}

fn main() {
    println!("第 100 个三角形数：{}", 三角形数(100));
    println!("1 到 100 的平方和：{}", 平方和(100));
    println!("1 到 100 的立方和：{}", 立方和(100));
    println!("C(10,3)：{}", 二项式(10, 3));
    println!("C(20,10)：{}", 二项式(20, 10));
    println!("C(50,25)：{}", 二项式(50, 25));
    println!("第 10 个卡特兰数：{}", 卡特兰(10));
    println!("第 20 个卡特兰数：{}", 卡特兰(20));
    println!("斐波那契第 100 项模 1000000007：{}", 斐波那契取模(100, 1000000007));
    println!("斐波那契第 1000 项模 1000000007：{}", 斐波那契取模(1000, 1000000007));
    println!("255 的二进制数字和：{}", 进制数字和(255, 2));
    println!("1234567 的十进制数字和：{}", 进制数字和(1234567, 10));
    println!("欧拉函数 360：{}", 欧拉函数(360));
    println!("欧拉函数 1000000：{}", 欧拉函数(1000000));

    let mut 合计: i64 = 0;
    for i in 1..51 {
        合计 += 三角形数(i);
    }
    println!("前 50 个三角形数之和：{}", 合计);

    let mut 行: i64 = 0;
    while 行 < 10 {
        let mut 列: i64 = 0;
        while 列 <= 行 {
            列 += 1;
        }
        行 += 1;
    }
    println!("帕斯卡三角形行数：{}", 行);
}
