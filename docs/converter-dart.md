# Dart 前端（`serica convert dart`）

手册 §8.2 把语言优先级排成 P0 Python / P0 C / P1 JS·TS / P1 Go / P2 Rust（「M7 后」）/
**P3 Dart 等小众（「最后做」）**。这份文档说的是 P3：Dart → Serica 的转换器，
落在 `seed/convert/dart.go`（词法 + 语法）与 `seed/convert/dartemit.go`（发射）。

## 用法

```bash
./serica convert dart 程序.dart -o 程序.serica
./serica run 程序.serica --target go|c|rust|llvm-ir
```

## 一个绕不开的前提：Dart 的标识符只能是 ASCII

```text
error: The non-ASCII character '阶' (U+9636) can't be used in identifiers
```

Dart 语言规范只允许 ASCII 字母、数字、`_`、`$` 组成标识符。所以 Dart 程序里用英文名，
中文只能出现在字符串与注释里。转换器会把这些英文名按 §8.5 策略 2 转成汉字名
（`fact` → `负阿次特`），并保证落进词表时自动避让。

## 支持的子集

转换器是自写解析器，不调用 `dart` 做语法分析（`dart` 只用于验收时取基准输出）。

| 类别 | 支持 | 说明 |
| --- | --- | --- |
| 顶层项 | `void main()`、普通函数、`const`、`final`、`import`/`export`/`part`/`library`、`@注解` | 导入与注解直接跳过 |
| 类型 | `int` → 整数；`double`/`num` → 小数；`bool` → 真假；`String` → 文本；`List<int>`/`Iterable<int>` → 列表〈整数〉 | 泛型写法只取外层名 |
| 声明 | `var x = …`、`int x = …`、`final x = …`、`const x = …`、`late x = …` | 无标注时按右值推断（函数调用取被调函数的返回类型） |
| 语句 | 赋值、`+= -= *= /= %=`、`if/else`、`if/else if/else`、`while`、`do…while`、`for (init; cond; step)`、`for (var x in …)`、`return`、`break`、`continue`、`++`/`--` | `for` 的步进只支持对单个变量的更新 |
| 表达式 | 算术、`~/` 整除、`%`、比较、`&& \|\| !`、位运算 `& \| ^ << >> ~`、三元 `? :`、函数调用、列表字面量、`xs[i]`、`.length`、`.add()`、`.toString()`/`.toInt()`/`.toDouble()`/`.abs()` | 前缀、后缀、优先级均按 Dart 处理 |
| 字符串 | `'…'`、`"…"`、`\$` 转义、`r'…'` 原始串、`$名` 与 `${表达式}` 插值 | 插值映射成 Serica 的 `连接` |
| 数字字面量 | 十进制、小数、`0x` 十六进制、`1_000` 下划线、`1.5e3` | — |
| 打印 | `print(...)` / `debugPrint(...)`（只写在 `main` 里） | 真假值映射成 `true`/`false` |

无括号的语言（§1.7.3）里，凡是 Dart 与 Serica 优先级不一致的子式，都先落一个临时
变量再参与外层运算，保证「去掉括号后语义不变」。

Dart 的 `xs[i]` 是 0 基、Serica 是 1 基（§8.4），转换时下标会补 1，并且先把下标落成
临时变量，避免「第 N 项」里出现复合表达式。

Serica 的 `连接【a、b】` 是二元的（传三个实参只会连前两个、静默丢尾巴），所以多段
插值一律左折叠成嵌套二元式。

## 明确不支持（报 `UNSUPPORTED`，带行号，不静默降级）

手册 §8.8 只允许四类构造是 UNSUPPORTED（跨函数 `goto`、`setjmp/longjmp`、复杂宏、
`__builtin_*`）。Dart 侧的实际边界比这更宽，因为 Serica 没有对应的语言构件：

| 构造 | 原因 |
| --- | --- |
| `class` / `mixin` / `enum` / `extension` / `abstract` | Serica 的记录/联合自动映射尚未实现 |
| 闭包、函数字面量 `(int x) => x + 1` | Serica 没有匿名函数 |
| `switch` / `try` / `catch` / `throw`（Dart 侧） | 未覆盖（`抛出` 在 Serica 侧存在，但映射未做） |
| 三引号字符串 `'''…'''` | 未覆盖 |
| `.substring()` / `.split()` / `.trim()` / `.toUpperCase()` / `.contains()` / `.indexOf()` | 文本方法映射未做 |
| 函数体内的 `print(...)` | §1.20 反例 19 禁止函数体写篇级名（E5005），输出缓冲是篇级的 |
| 条件句分支里再嵌条件句或循环 | §1.6：分支只允许简单句 |
| 带参数的 `main(List<String> args)` | 未实现 `args` 映射 |
| `List<int>.filled()` / `<int>[]` 类型实参字面量 | 只支持 `List<int> x = [];` 与 `var x = [];` |

## 三个已知的语义差异

1. **`double` 的默认打印格式**：Dart 的 `print(3.0)` 给 `3.0`，Serica 的 `文本化` 给 `3`。
   同一数值，不同字符串。要逐字节一致就避免打印小数，或用整数域表达。
2. **`~/` 与 `/` 的区别**：Dart 的 `/` 永远返回 `double`，`~/` 才是整除。Serica 的
   `除以` 对整数是整除，所以 `/` 一律映射成 `除以` 会在整数域上得到整除语义——本转换器
   只把 `~/` 映射成 `取整【a除以b】`，`/` 映射成 `除以`，两者在整数操作数上结果相同。
3. **`num` 类型的提升**：Dart 里 `int + double` 得 `double`，Serica 侧按操作数类型标注
   决定；混合运算请显式写成 `double` 变量。

## 验收

```bash
bash scripts/acceptance/dart.sh          # 3 个样本 × 4 目标 + 5 个边界
go test ./seed/convert/ -run TestDart    # 同一套断言，走 Go 测试
```

`dart.sh` 的判据与 Rust 前端一致：`dart run` 原程序的输出、`serica convert dart` 产物
在 `go`/`c`/`rust`/`llvm-ir` 四个后端上的输出，四者逐字节一致。

| 样本 | 行数 | 覆盖点 |
| --- | --- | --- |
| `01_阶乘与斐波那契.dart` | 148 | 递归、早返回、`for`/`while`、整除、插值、三元 |
| `02_素数筛与列表.dart` | 166 | 列表字面量、`.add()`、`.length`、下标、`for-in`、布尔函数 |
| `03_字符串与位运算.dart` | 181 | 字符串拼接与 `.length`、`do…while`、位运算、`~/`、`final` |

## 验收脚本本身的一个坑（R-SER-163）

`./serica run 文件 --target go` 在本轮之前是**假**的：`cmdRun` 没有 `--target` 分支，
两个词都落进「程序参数」，后端始终是默认 `llvm-ir`。所以所有「四目标一致」检查
其实只有一个后端在跑。修好 `cmdRun` 之后，`dart.sh` 才真的在比对四个后端。

## 本轮为 Dart 前端修掉的语言缺陷

| 编号 | 症状 |
| --- | --- |
| R-SER-158 | 条件句分支里写 `追加【表、5】` 被判「分支内只允许简单句」——集合操作是词表词，`parseSimpleStatement` 没放行 |
| R-SER-159 | LLVM 后端把 `band`/`bor`/`bxor` 落到 default 分支当 `add`，`6 按位与 3` 得 9（Go/C/Rust 后端正确，所以四目标一致测试察觉不到） |
| R-SER-160 | `输出：文本化【甲】连接「尾巴」。` 生成 `define i64` + `ret i8*`，clang 报 `defined with type 'ptr' but expected 'i64'` |
| R-SER-163 | `serica run --target go` 的 `--target` 被当程序参数，四目标验收全是假通过 |
| R-SER-164 | 三地址层用变量表推 cast 源类型，`转换〈整数〉【小数式】` 整条被省掉 |
