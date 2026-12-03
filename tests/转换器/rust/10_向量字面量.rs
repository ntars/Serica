fn main() {
    let v = vec![4, 8, 15, 16, 23, 42];
    let mut 和: i64 = 0;
    let mut i: i64 = 0;
    while i < 6 {
        和 += v[i as usize];
        i += 1;
    }
    println!("{}", 和);
    println!("{}", v[0] + v[5]);
}
