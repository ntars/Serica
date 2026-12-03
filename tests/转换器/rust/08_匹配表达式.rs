fn 取正(x: i64) -> Option<i64> {
    if x > 0 { Some(x) } else { None }
}

fn 主计算(甲: i64) -> i64 {
    let 候选: Option<i64> = 取正(甲);
    let 结果: i64 = match 候选 {
        Some(v) => v * 2,
        None => -1,
    };
    结果
}

fn main() {
    let mut 合计: i64 = 0;
    let mut i: i64 = -3;
    while i <= 3 {
        合计 += 主计算(i);
        i += 1;
    }
    println!("{}", 合计);
}
