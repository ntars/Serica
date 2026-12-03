fn 分类(x: i64) -> i64 {
    let 档: i64 = match x {
        0 => 100,
        1 => {
            let 倍: i64 = 7;
            倍 * 2
        }
        _ => 0,
    };
    档
}

fn main() {
    let mut 合计: i64 = 0;
    let mut i: i64 = 0;
    while i <= 2 {
        合计 = 合计 + 分类(i);
        i = i + 1;
    }
    println!("{}", 合计);
}
