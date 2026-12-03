fn 除(甲: i64, 乙: i64) -> Result<i64, i64> {
    if 乙 == 0 {
        Err(-1)
    } else {
        Ok(甲 / 乙)
    }
}

fn main() {
    let mut 结果: i64 = 0;
    let 尝试: Result<i64, i64> = 除(84, 7);
    结果 = match 尝试 {
        Ok(v) => v,
        Err(e) => e,
    };
    println!("{}", 结果);
}
