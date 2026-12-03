// if let 的落点：Serica 的可选只能靠匹配判别（§1.8.2.2）
fn 取正(x: i64) -> Option<i64> {
    if x > 0 {
        return Some(x);
    }
    None
}

fn 主计算(甲: i64) -> i64 {
    let 候选: Option<i64> = 取正(甲);
    let mut 结果: i64 = 0;
    if let Some(v) = 候选 {
        结果 = v * 2;
    } else {
        结果 = -1;
    }
    结果
}

fn main() {
    let mut 合计: i64 = 0;
    let mut i: i64 = -3;
    while i <= 3 {
        合计 = 合计 + 主计算(i);
        i = i + 1;
    }
    println!("{}", 合计);
}
