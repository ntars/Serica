# 转换器样例（T-M7-01 Python / T-M7-02 C / T-M7-03 JS / T-M7-04 Go）

每个 `.py` 是一份**真实可跑**的 Python 程序（≥100 行），用标准库 `ast` 转换后交给
Serica 编译运行，输出必须与 `python3` 原程序**逐字节一致**（手册 §4.8 M7 退出标准）。

| 样例 | 行数 | 覆盖的构造 |
|---|---|---|
| `成绩统计.py` | 112 | 函数多分支判断、while 累加、列表参数与下标、`len`/`//`、10 行 `print` |
| `数列工具.py` | 106 | 素数/因子/阶乘/斐波那契/最大公约数、函数互调、守卫句、`int(bool)` |
| `文本报表.py` | 128 | 文本拼接（`连接`）、空文本、`字数`、`替换子串`、`文本化`、递归式调用、嵌套调用 |

## Go 前端（T-M7-04）

`testdata/` 下是同名的 Go 版本（≥100 行，`go run` 可直接跑），转换器在
`tools/convertgo/`（用宿主标准库 `go/parser` + `go/ast` 做 L1，与 Python 前端用 `ast` 同一定位）。

| 样例 | 行数 | 覆盖的构造 |
|---|---|---|
| `testdata/成绩统计.go` | 138 | `for i:=0; i<n; i++` 三形式、切片参数与下标、`len`、整数除法、多分支守卫句 |
| `testdata/数列工具.go` | 144 | `for` 双形式（`for d*d <= n`）、`%`、函数互调、布尔转整数 |
| `testdata/文本报表.go` | 136 | 字符串拼接（`连接`）、`len`（文本→字数）、嵌套调用、循环生成分隔线 |

```bash
bash scripts/acceptance/converter-go.sh   # → converter-go：3/3 OK
go run ./tools/convertgo tests/转换器/testdata/成绩统计.go -o /tmp/a.serica -报告 /tmp/a.rpt
```

Go 前端额外两处改写：`fmt.Println` 的每个实参落成一个篇级输出名；
`fmt.Printf` 的格式串丢弃、实参逐个输出（报告里登记，§8.6 差异）。

## JS 前端（T-M7-03）

`testjs/` 下是同名 JS 版本（≥100 行，`node` 可直接跑）。JS 没有可复用的解析器，
`tools/convert_js.py` 自写词法 + 递归下降语法，只认 §8.4 映射表里有的构造。

| 样例 | 行数 | 覆盖的构造 |
|---|---|---|
| `testjs/成绩统计.js` | 133 | `for(let i=0;i<n;i++)`、数组参数与下标、`.length`、`Math.floor`、多分支守卫句 |
| `testjs/数列工具.js` | 125 | `while`、`%`、布尔返回、函数互调、`if (b)` 条件位 |
| `testjs/文本报表.js` | 131 | 字符串拼接（`连接`）、`String(x)`→`文本化`、嵌套调用、循环生成分隔线 |

```bash
bash scripts/acceptance/converter-js.sh   # → converter-js：3/3 OK
python3 tools/convert_js.py tests/转换器/testjs/成绩统计.js -o /tmp/a.serica --报告 /tmp/a.rpt
```

**形参类型**：JS 没有类型注解，转换器按三个来源推断，可靠性从高到低——
调用点字面量证据（`重复("abc", 4)` → 第一个形参是文本）、形参在体内的用法
（`x[i]` → 列表、与字符串相邻的 `+` → 文本、`if (x)` → 真假）、否则整数。

`function main(){...}` 的函数体直接就是规则段；末尾的 `main();` 是入口调用，跳过。
三目运算、闭包、`for...of`、对象字面量都不在支持集内，会以 `UNSUPPORTED` 进报告。

## C 前端（T-M7-02）

`testc/` 下是同名 C 版本（≥200 行，`cc -O2` 可直接跑）。C 没有可复用的解析器，
`tools/convert_c.py` 自己做**预处理剥离 + 词法 + 递归下降**。

| 样例 | 行数 | 覆盖的构造 |
|---|---|---|
| `testc/成绩统计.c` | 270 | 数组、数组形参、`for(int i=…)`、多级 if、printf 多说明符 |
| `testc/数列工具.c` | 233 | `while`、`do-while`、`%`、整数除法、函数互调 |
| `testc/文本报表.c` | 255 | `const char*`、`strlen`、字符串字面量、`do-while` |

```bash
bash scripts/acceptance/converter-c.sh   # → converter-c：3/3 OK
python3 tools/convert_c.py tests/转换器/testc/成绩统计.c -o /tmp/a.serica --报告 /tmp/a.rpt
```

**预处理**：剥掉 `#include`（库函数按名字映射，不需要头文件）、展开对象式 `#define`、
丢弃 `#if/#ifdef` 块（进报告）。宏函数、多文件、`#include` 用户头文件不支持。

**类型映射**：`int/long/short/unsigned` → 整数；`double/float` → 小数；
`char *` / `const char *` → 文本；`int *x` / `int x[]` → 列表〈整数〉（C 传数组的写法）；
`void` → 空。

**三处 C 特有的改写**（都进报告）：

1. **无括号规则**（手册 §1.7.3）：Serica 不提供表达式括号，`a * (n - i)` 这类必须拆句成
   `中间一记为n减去i。合计记为…乘以中间一。`——`基本()` 遇到含低优先算符的括号时自动拆。
2. **整数当条件**：C 里任何整数都能当条件，Serica 条件句只收真假 → `if (是素数(i))`
   生成 `如果X不等于0，…`；`return 布尔表达式` 生成守卫句 + 常量返回（结果类型仍是整数）。
3. **`main` 的 `return` 丢弃**：规则段无结果类型，`返回` 会立刻结束整段、吞掉后续输出。

**已知语义差异**：`strlen` → `字数`，C 数字节、Serica 数码点，字符串含多字节字符时结果不同
（样例统一用 ASCII 字符串保证可比）；C 的 `unsigned` 溢出语义不模拟；位运算
（`& | ^ << >>`）与 `switch`、结构体、指针算术、`goto` 一律 `UNSUPPORTED`。

## 跑法

```bash
bash scripts/acceptance/converter.sh      # → converter：3/3 OK
```

单独转一份：

```bash
python3 tools/convert_py.py tests/转换器/样例/成绩统计.py -o /tmp/a.serica --报告 /tmp/a.report.txt
./serica run /tmp/a.serica
python3 tests/转换器/样例/成绩统计.py       # 基准
```

## 转换器的三处硬改写（不是可选优化）

1. **参数复制成局部副本**：Serica 的参数不可再赋值（§1.9.2 禁止遮蔽），
   所以 `def f(a): a = a + 1` 必须改写成 `a值记为a。a值记为a值加上1。`。
2. **无 `else` 的分支补恒等分支**：句式 3 只有「如果…，…；否则，…。」，
   省略「否则」只允许守卫句（分支里全是 `抛出`/`返回`）。
3. **名字含词表词时退到编号名**：`文本`、`幂`、`项数` 这类词不能出现在标识符里
   （会被词法切开），命中就换成 `名一`、`名二` 并写进报告。

## 语义差异（手册 §8.6，报告里会列）

- 索引基数：Python 0 起、Serica 1 起，每个下标 `+1` 并逐处登记。
- `str.find` 返回 `-1`/位置（0 起），Serica `寻找子串` 返回 `0`/位置（1 起）——
  存在性判断改用「替换成空后字数是否变化」，不要直接比 `>= 0`。
- 文本下标在 Serica 取的是字符**码点**（整数），不是单字符串。
- 函数体内的 `print` 无法映射（输出段只在篇级），报 `UNSUPPORTED` 并跳过。
- `//` 与 `**` 没有中缀算符，分别落到 `取整【a除以b】` 与 `幂【a、b】`。