// 斐波那契数列：前 20 项
fn fib(n: i64) -> i64 {
    if n < 2 {
        return n;
    }
    return fib(n - 1) + fib(n - 2);
}

fn main() {
    let mut i: i64 = 0;
    while i < 20 {
        println!("{}", fib(i));
        i += 1;
    }
}
