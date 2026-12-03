// 结构体与枚举：验证 struct→记录、enum→联合 的自动映射（§8.8 / R-SER-198 之后的新增能力）
struct Point {
    x: i64,
    y: i64,
}

enum Direction {
    North,
    South,
}

fn manhattan(p: Point) -> i64 {
    let mut ax = p.x;
    if ax < 0 {
        ax = -ax;
    }
    let mut ay = p.y;
    if ay < 0 {
        ay = -ay;
    }
    return ax + ay;
}

fn main() {
    let a = Point { x: 3, y: 4 };
    let b = Point { x: -5, y: 6 };
    let d = Direction::North;

    println!("{}", a.x + a.y);
    println!("{}", manhattan(b));
    println!("{}", a.x * a.y);
    if a.x < a.y {
        println!("{}", 1);
    } else {
        println!("{}", 0);
    }
    println!("{}", 2);
}
