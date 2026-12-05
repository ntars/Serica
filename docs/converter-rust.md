# Rust 前端（`serica convert rust`）

手册 §8.2 把语言优先级排成 P0 Python / P0 C / P1 JS·TS / P1 Go / **P2 Rust（「M7 后」）** /
P3 Dart。这份文档说的是 P2：Rust → Serica 的转换器，落在 `seed/convert/rust.go`
（词法 + 语法）与 `seed/convert/rustemit.go`（发射）。

## 用法

```bash
./serica convert rust 程序.rs -o 程序.serica
./serica run 程序.serica --target go|c|rust|llvm-ir
```

## 支持的子集

转换器是自写解析器，不调用 `rustc` 做语法分析（`rustc` 只用于验收时取基准输出）。

| 类别 | 支持 | 说明 |
| --- | --- | --- |
| 顶层项 | `fn`、`const`、`struct`、`enum`、`use`、`pub`、`#[...]` 属性 | `use` 与属性直接跳过；`struct`→`记录：`、`enum`→`联合：` |
| 类型 | `i8..i128`、`u8..u128`、`isize`、`usize` → 整数；`f32`/`f64` → 小数；`bool` → 真假；`String`/`str` → 文本 | 其余类型不映射 |
| 语句 | `let`（含 `mut` 与类型标注）、赋值、`+= -= *= /= %=`、`if/else`、`while`、`loop`、`for i in 起..止`、`return`、`break`、`continue`、表达式语句 | `for` 只支持左闭右开区间 |
| 表达式 | 算术、取余、比较、`&& || !`、位运算、`as` 转换、函数调用、宏 `println!`/`print!`、字段取、`.len()`、`.to_string()`/`.clone()`/`.as_str()` | 前缀、后缀、优先级均按 Rust 处理 |
| 标识符 | ASCII 与 Unicode（中文名原样保留） | Serica 侧再按 §8.5 做防词表词处理 |
| 打印 | `println!` / `print!` 的 `{}` 占位符（只写在 `main` 里） | 真假值映射成 `true`/`false` |

无括号的语言（§1.7.3）里，凡是 Rust 与 Serica 优先级不一致的子式，都先落一个临时
变量再参与外层运算，保证「去掉括号后语义不变」。

Rust 的 `a[i]` 是 0 基、Serica 是 1 基（§8.4），转换时下标会补 1，并且先把下标落成
临时变量，避免「第 N 项」里出现复合表达式。

## 明确不支持（报 `UNSUPPORTED`，带行号，不静默降级）

手册 §8.8 只允许四类构造是 UNSUPPORTED（跨函数 `goto`、`setjmp/longjmp`、复杂宏、
`__builtin_*`）。Rust 侧的实际边界比这更窄，因为 Serica 没有对应的语言构件：

| 构造 | 原因 |
| --- | --- |
| 闭包 `\|x\| …` | Serica 没有匿名函数 |
| `if let`、`match` 表达式 | Serica 用 `匹配：` 段表达，不是表达式（`match` 报带行号的 UNSUPPORTED） |
| 切片 `&v[..]`、`v.push` 之外的方法 | `Vec` 本身与 `vec![…]` 字面量已支持（第 83 轮）：`Vec<T>` → `列表〈T〉`，`vec![a,b]` → `列表【a、b】`（R-SER-213） |
| tuple struct `struct S(i64)` | 不是花括号体，无记录字段可映射 |
| 多载荷元组变体 `enum E { A(i64, i64) }` | Serica 联合成员只有一个载荷槽，静默取第一个即静默降级 |
| 除 `println!`/`print!`/`vec!` 之外的宏（含 `assert!`） | 宏展开不在转换器范围；`vec!` 特判成列表字面量 |
| 函数体内的 `println!` | §1.20 反例 19 禁止函数体写篇级名（E5005），输出缓冲是篇级的 |
| 条件句分支里再嵌条件句或循环 | §1.6：分支只允许简单句 |
| 带参数的 `main`（`args`） | 未实现 `std::env::args` 映射 |

## 三个已知的语义差异

1. **`f64` 的默认打印格式**：Rust 的 `{}` 给的是「最短可往返」表示（`5.187377517639621`），
   Serica 的 `文本化` 给 17 位（`5.1873775176396206`）。同一数值，不同字符串。
   要逐字节一致就避免直接打印小数，或用整数域表达（乘 1000 再取整）。
2. ~~**`as i64` 在 go/c 目标的类型标注**~~：**已修**（R-SER-157 关闭）。
   `转换〈整数〉【小数表达式】` 原先在 go/c 目标漏掉转换指令、生成 `int64` 变量接
   `float64` 值的代码；根因是调用处把源类型一律判成 `Int64`，现改为按实参表达式推断
   （`c.言类型(实参[0])`），`取整` 也补了「实参已是整数就直接返回」的分支。
   回归样本：`05_小数与取整.rs`。
3. **溢出**：Serica 整数是有符号 64 位，与 Rust 的 `i64` 在 debug 下的 panic 行为不同
   （release 下 `rustc -O` 也是回绕，所以验收用 `-O`）。
4. **函数内的小数中间值写不出来**（R-SER-161，**未修，属语言限制**）：
   §1.20 反例 19 让函数内变量不进「设定：」段，Serica 又没有局部类型标注语法，于是
   函数内的小数变量拿不到类型槽。凡是 `(a / b) * c` 这种形状，都要重排成 `a * c / b`
   （乘除同级左结合，免掉括号）。转换器对「需要落临时变量的小数子式 + 处在函数内」
   直接报 `UNSUPPORTED`（带行号），不生成坏代码。

## 验收

```bash
bash scripts/acceptance/rust.sh             # CLI 层：与原程序逐字节一致 + 四目标 + UNSUPPORTED 边界
go test ./seed/convert/ -run TestRust -v    # 库层：同上，另加「零基转一基」
bash scripts/acceptance/all.sh              # 全量（含这一步）
```

样本在 `tests/转换器/rust/`：

| 程序 | 行数 | 覆盖点 |
| --- | --- | --- |
| `01_斐波那契.rs` | 16 | 递归、`while`、宏占位符 |
| `02_素数统计.rs` | 127 | 布尔函数、嵌套循环、`&&` 合并条件、多函数调用 |
| `03_数论工具箱.rs` | 134 | 多参数、三种循环、复合赋值、真假返回值 |
| `04_数列与组合.rs` | 132 | 二重循环、取模、二项式递推、欧拉函数 |
| `05_小数与取整.rs` | 93 | `f64` 变量、`as f64`/`as i64`、小数除法、复利（R-SER-157 回归） |

五个程序用 `rustc -O` 编译后的输出，与转换产物在 `go`/`c`/`rust`/`llvm-ir` 四个后端上
的输出逐字节一致（`rust：14/14 OK`）。
