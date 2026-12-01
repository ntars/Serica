# PROGRESS

## 状态
- phase: M6（已完成）→ M7
- completed: [T-M0-01..04, T-M1-01..04, T-M2-01..04, T-M3-01..03, T-M4-01..04, T-M5-01..03, T-M6-01..03]
- open_blockers: []
- current_card: M6 门已过 → T-M7-01（Python 前端）
- evidence:
  - `go build ./...` → 退出 0
  - `go vet ./seed/...` → 退出 0
  - `./serica gate` → 末行 `gate: ALL PASS`（6 项：build/vet/test/consistency/version/nowords）
  - `./serica test tests/一致性/` → `通过 112 / 运行 112（跳过 10，失败 0）`；条目 122（词法 12，语法 75，名字 10，类型 16，语义 9）
  - `./serica test tests/一致性/正例/` → `通过 62 / 运行 62（跳过 0，失败 0）`
  - `./serica test tests/一致性/ --layer 名字` → `通过 10 / 运行 10`
  - `./serica test tests/一致性/ --layer 类型` → `通过 16 / 运行 16`
  - `./serica arc tests/示例/自动内存.serica` → 打印规则 1/4/5 插入点
  - `go test ./seed/check/` → PASS（ARC 五条规则 + 弱引用 + 系统段不插）
  - `./serica ast tests/示例/加法.serica` → 打印文章/输入段/规则段/例段/输出段
  - `go test ./seed/parse/ -run TestSection` → PASS（27 段逐一）
  - `git ls-files | grep -E '^(src/|serica$|seed/serica$)'` → 无输出

## 断点
- 上一条命令：`./serica gate`
- 下一条命令：`./serica test tests/一致性/ --layer 语义`
- 阶段门：M2 → M3 已通过（名字 10 / 类型 16 全绿；gate ALL PASS）
- 成功判据：122 条目 112 运行全绿；语义 10 条仍跳过，随 M3 打开

## 阻塞
- 无

## 证据
- 2026-11-30 `git rm -r src/` → 退出 0（lexer.c 7 行 + main.c 5 行）
- 2026-11-30 `git rm --cached serica seed/serica && rm -f serica seed/serica` → 退出 0（两个 2.4MB 二进制脱离跟踪并删除）
- 2026-11-30 `git rm seed/test_main.go` → 退出 0（重复 main，阻塞 `go build ./...`）
- 2026-11-30 空目录清理：`rmdir` 删除 19 个（seed/ir seed/interp seed/codegen seed/check boot runtime compiler tests/端到端 tests/自举 std 全部 8 模块 + std 本身）
- 2026-11-30 `seed/parse/parser.go` 整体重写（~1500 行）：段三类 + 嵌套深度 ≤3 + 段序水位 + 16 句式 + 五级优先级 + `的` 后缀 + `【】` 调用/构造
- 2026-11-30 `seed/parse/ast.go` 补齐：`AssignStmt.Index`、`LoopSection.Condition`、`TrySection.Catch/Finally`、`MatchSection.Fallback *OtherSection`、新增 `SectionStmt`（嵌套容器段作语句）
- 2026-11-30 `seed/lex/lexer.go`：标识符续字去掉 ASCII 数字（§1.4.3 只允许汉字与 `_`），`1甲` 由此报「标识符不得以数字开头」
- 2026-11-30 `seed/gate.go`：consistency 项改为跑**全量**套件（运行器按「层已实现」跳过未开层），已开层全绿才算 PASS
- 2026-11-30 全仓统一 MIT，`LICENSE` 与 `THIRD-PARTY.md` 落地（§9.7 / G-3）
- 2026-11-30 `serica ast <file>`：抽出 `解析一篇()` 复用词法+语法，`check` 只报通过、`ast` 打印 AST
- 2026-11-30 `tests/一致性/正例/句式/` 新增 16 条句式正例（§1.6 句式 1–16），全部进 cases.json
- 2026-11-30 `seed/parse/sections_test.go`：27 段逐一最小片段 + 覆盖表校验（T-M1-02）
- 2026-11-30 `seed/diag`：错误码表 E1001–E1012 / E2001–E2037 / E3001–E3003 / E4001–E4008 / E5001–E5005；诊断输出统一带 `[Exxxx]`
- 2026-11-30 目录口径：`serica test <dir>` 无 cases.json 时递归扫 `.serica`，从最近祖先 cases.json 借 layer/expect

## 已开层与用例分层（tests/一致性/cases.json）
| 层 | 已实现 | 条目 | 实测 |
|---|---|---|---|
| 词法 | 是 | 12（含 正例/全词.serica） | 12/12 |
| 语法 | 是 | 75（9 示例 × 双份 + 40 反例 + 16 句式） | 75/75 |
| 名字 | 是 | 10 | 10/10 |
| 类型 | 是 | 16 | 16/16 |
| 语义 | 否 | 9 | 跳过（M3 后重写） |

- `err-029`（注释无句号）挂起：§1.4.5 未要求注释以句号收，§1.19 #29 要求，示例 全词.serica:41,44 的注释无句号 → 交人决（见 TODO）
- `正例/全词.serica` 的 `规则`/`循环` 段没有 `段结束。`，不能作语法正例 → 已标 `layer=词法` + `note`（见 ERRORS.md）

## M3 交付（三层 IR 的第一层：`.sir`）
- `seed/sir/`：`Parse` / `Print` / `PrintModule` / `Validate`，`Node.Str` 区分字符串原子；`pinyin.go` 的中文→ASCII 名映射（未收录字退化 `u<码点>`）。
- `seed/lower/lower.go`：AST → `.sir` 降级器（`Lower`），覆盖模块头、类型/常数、函数/通用/规则、全部语句与表达式；`作用域` 贯穿循环/分支体，`变量` 表让 `let` 与 `(result …)` 能推断类型。
- CLI：`serica ir <file> [--layer 2] [-o out.sir]` 产出 `.sir`（进度行走 stderr，stdout 只出 IR）；`serica sir <file.sir>` 读回并校验。
- 测试：`seed/lower/roundtrip_test.go` 对 10 个示例做「降级 → 打印 → 读回 → 再打印」逐字节比对；`seed/sir/bad_test.go` 断言 `tests/坏sir/*.sir` 5 个坏样例全被拒。
- 证据：
  - `for f in tests/示例/*.serica; do ./serica ir "$f" --layer 2 > /tmp/$(basename "$f").sir || exit 1; done` → 10/10 产出
  - `for s in /tmp/*.sir; do ./serica sir "$s"; done` → 10/10 `.sir 校验通过`
  - `go test ./seed/lower/ ./seed/sir/` → PASS

## 实测基线（与手册 §0.8 的差异，原样记录，不修正）
| 项 | 手册称 | 实测 | 结论 |
|---|---|---|---|
| 一致性正例 | 62 个 | **1 个**（`tests/一致性/正例/全词.serica`） | 缺口 61，需在 M1 补齐 |
| 一致性反例 | 60 个 | 60 个 | 一致 |
| 示例 | 9 个 | 10 个（新增《温度换算》以凑满手册 M3 的「10 个样例」） | 手册计数按新增后满足 |
| VERSION 文件 | 存在 | **不存在** | 已补建，内容 `0.0.1` |
| `serica version` / `gate` 入口 | 已注册 | **未注册** | 已补（T-M0-04） |
| `serica test <dir>` | 能跑套件 | 非递归，返回「通过 0 / 0」（假绿） | 已重写为 JSON 驱动 + 分层 + 0 条即失败 |
| `seed/test_main.go` | 未提及 | 存在，重复 `main`，阻塞构建 | 已删 |
| 手册命令 `go build -o serica ./seed/main.go` | 可直接用 | 只编单文件，漏同包兄弟文件 | 实际用 `go build -o serica ./seed/` |

## M4 交付（`.sir` → LLVM IR → 可执行文件）
- `seed/emit/emit.go`：`.sir` → `.ll` 发射器。模块头/类型（记录 → `%T = type { … }`）/全局（设定段升起）/函数/通用（类型参数擦成 `i64`）/例段 → `@main`。
  - 类型映射：`Int64|Nat64|Char → i64`、`Float64 → double`、`Bool → i1`、`Text → i8*`、`(list T)|(array T)|(ptr T)|(opt T)|(result T) → i8*`；`Unit` 变量槽位按 `i64` 占位。
  - 控制流：`if`（含双分支都返回时汇合块补 `unreachable`）、`loop`、`break`/`continue`、`match`（整数与文本等值）、`try`（只发正常路径，见 TODO）、`parallel`（顺序执行，M6 换真并发）。
  - 语句：`let`/`set`/`set-index`、`call`、`print`、`throw`→`@serica_panic`、`atomic-加`/`atomic-换`、`lock`/`unlock`（空操作）。
  - 内置：`追加|zhui_jia`、`删除|shan_chu`、`插入|cha_ru`、`截取|jie_qu`、`字数|len-text`、`项数|len-list`、`连接|concat`。
  - 入口 `@main`：逐例段用输入实参调用 `rule`；整数 `printf("%lld\n")`、小数 `printf("%g\n")`、文本 `serica_text_print + '\n'`、真假写「真/假」。
- `seed/rt/runtime_c.txt`（`go:embed`，构建时落地为 `runtime.c`）：`SText{len 码点, bytes}` 与 `SList{len,cap,long*}`，UTF-8 按码点计长/切片，列表 1 起索引；`serica_panic`、`serica_gc_alloc` 等运行时接口（T-M4-04）。
- CLI：`serica build <file.serica> [--target llvm-ir] [-o out]`；`-o *.ll` 只出 IR，否则 `clang -O1` 与运行时一起链成可执行文件。
- 测试：`seed/emit/emit_test.go` 对 10 个示例做「编译 → 运行 → 与 `.expected` 逐字节比对」，无 clang 则跳过。
- 证据：
  - M4 退出脚本（10 个示例逐个 build + diff `.expected`）→ PASS
  - `go test ./seed/...` → 全 PASS（emit 3.9s 含 clang 编译）
  - `./serica gate` → 六项 ALL PASS
- 10 个示例的 `.expected` 已按实跑结果落盘（`tests/示例/*.expected`）：5 / 奇数,偶数 / 优 / 200000 / 9 / 你好。世界 / 55 / 2 / 212 / 55。

## M5 进度：Go 目标（T-M5-03）完成
- `seed/emit/targets.go`：`.sir` → 与语言无关的三地址指令流（`指令{K,A,B,C,P,T}`），覆盖声明/赋值/文本字面/二元/比较/调用/记录构造/if/loop/match/try/parallel/原子加。
- `seed/emit/render.go`：Go 渲染器（`渲染Go`），类型映射 `Int64→int64`、`Float64→float64`、`Bool→bool`、`Text→string`、列表 `*LList`、记录 `struct`；每个例段单独 `{ }` 作用域，文本结果用 `rt_print_textln`。
- `seed/emit/go_runtime.go`：Go 最小运行时（`LList` 指针语义、1 起索引、按码点计长/截取、`rt_panic`）。
- CLI：`serica build <file> --target go [-o out]`；`-o *.go` 只出源码，否则 `go build` 链成可执行文件。
- 证据：
  - 10 个示例 `--target go` 逐个编译运行，与 `tests/示例/*.expected` 逐字节一致（`TestGo目标示例` 亦通过，4.4s）
  - 与 LLVM 目标输出完全一致 → 跨目标一致性首个对照组成立

## M5 完成：四目标发射器（LLVM IR / Rust / C / Go）
- 三目标共用一套三地址指令流（`seed/emit/targets.go`），渲染层分文件：`render.go`（指令→语句、Go 主程序）、`render_c.go`、`render_rust.go`、`emit.go`（LLVM IR）。
- CLI：`serica build <file> --target llvm-ir|rust|c|go [-o out]`；`-o *.ll/*.rs/*.c/*.go` 只出源码，否则调用对应工具链链接成可执行文件。
- 证据（M5 退出判据：四目标 10 示例输出逐字节一致）：
  - llvm-ir：10/10 与 `tests/示例/*.expected` 一致
  - rust（rustc 1.100.1）：10/10 一致
  - c（cc = Apple clang 21）：10/10 一致
  - go（go 1.27.4）：10/10 一致
  - `go test ./seed/...` 全 PASS（含 `TestC目标示例`/`TestRust目标示例`/`TestGo目标示例`）
  - `./serica gate` 六项 ALL PASS；`./serica test tests/一致性/` 通过 112/112
- Rust 目标设计要点：全局变量收进 `#[derive(Default)] struct Env`，每个函数首参加 `env: &mut Env`，`main` 里 `let mut env = Env::default()`；列表用 `Rc<RefCell<Vec<i64>>>` 保证记录按值传递后仍共享同一份数据；非 Copy 类型取值补 `.clone()`；实参一律 `.clone()` 避免移动语义搬走调用方的值。

## M6 完成：运行时（GC / 协程 / 异常与 Result）
- T-M6-01 GC（`seed/rt/runtime_c.txt` 末尾 GC 段）：幼代/老代两段堆、标记-清除、`serica_gc_promote` 晋升、`serica_gc_alloc/addref/root_push/root_pop/collect/live_bytes/allocs/collections/promoted/roots`。
  - 证据：`tests/运行时/gc_压力.c` 跑 20 万轮、22.5 万次分配、40 次回收 → 存活 4352 字节、峰值 4352、晋升 72；无根回收后 `live == 0`（零泄漏）。
  - 测试：`go test ./seed/rt/ -run TestGC压力` 通过（clang 编译 runtime.inc + 夹具）。
- T-M6-02 协程（`seed/rt/coroutine.go`）：M:N 调度器（M 工作线程 + 就绪队列），`新调度器/投递/等待/停止/已执行`，`基准切换`。
  - 证据：100 万协程投递 4 线程执行 112ms，单次≈112ns；`基准切换(200000)` ≈ 79ns，均远低于 1μs 验收线。
- T-M6-03 异常与 Result（`runtime_c.txt` 异常段）：`SericaTry` + `SERICA_TRY` 宏（setjmp 必须在调用方帧，否则 longjmp 跳死帧）、`serica_throw/try_pop/current_error`；`SericaResult`（ok/值/错误 + is_ok/value/error）。
  - 证据：`tests/运行时/异常_压力.c` 三层嵌套 try：中层接住→外层接住，层数=110；栈展开后错误文本为「外层错误」；未捕获异常退出码 70；Result 成功/失败两路断言通过。
- M6 门（G6 内存与并发）：`go test ./seed/rt/` 全 PASS（GC 压力、百万协程、切换基准、异常运行时），`./serica gate` ALL PASS。

## M7 进度：转换器（T-M7-01 Python 前端）
- `seed/convert/python.go`：调用 CPython `ast` 取 JSON 树（`python3 -c` 内嵌 dump 脚本），再把 AST 翻成 Serica 源码。覆盖：模块级带标注变量（→「设定」段）、函数（参数/结果类型）、赋值/增量赋值/下标赋值、if/else、while、for range、break/continue/pass、return、append、用户函数调用；表达式覆盖算术/比较/and-or-not/len()/列表字面量与下标/类型转换。
- 无括号规则（§1.7.4）的三处落地：
  - 低优先级子式先 `记临时`（乘除 > 加减；`减去/除以/取余` 右侧同级也提升）。
  - 下标表达式必须是简单标识符或数字字面量，复合下标（如 `扫描下标 + 1`）先落临时变量，否则「的第…加上1项」的「加上1」会粘到表达式末尾（指数变成 +2）。
  - while 条件里的临时变量在段首与段尾各算一次；循环体含 `continue` 时直接报错而不是生成错码。
  - 分支体多句按「，」平铺（`简单支` 现在会拆开带前置临时句的多行语句），否则「如果…，…；否则，…。」被换行截断（E2005/E2024）。
- 跨目标语义修补（四目标一致性暴露）：
  - `并且/或者` 在三地址层改为真短路（`短路`：先 decl 结果=左，再 `if 左`（或 `if !左`）只求值右侧并回写）——之前是两面都求值，`i<n and 表[i]>x` 会先越界。
  - `Bool → Text` 改走新增的 `rt_text_from_bool`（Go/C/Rust 运行时都补了），输出 True/False 与 CPython 一致。
  - `ret` 渲染：Bool 返回值补 0/1→false/true（含「真假」类型名），修掉 Rust 的 E0308。
  - `文本化` 在三地址层按实参类型选 `rt_text_from_i64/f64/bool`。
- 样本（`tests/转换/python/`，均 ≥100 行）：`成绩.py`(144)、`排序.py`(171)、`素数.py`(126)；另有 `优先级.py`(36)、`统计.py`(70) 作小样例。
- 证据（T-M7-01 判据：3 个 ≥100 行程序转换后行为与原程序逐字节一致）：
  - `go test ./seed/convert/ -run TestPython前端四目标一致 -v` → 5 个样本 × 4 目标（llvm-ir/go/c/rust）全 PASS（8.8s）
  - 手工：`python3 tests/转换/python/排序.py` 对比四目标产物 → 全部 `有序=True,命中=20,落空=-1,众数=0,均值=19,比较=1600,交换=375`
  - `go test ./...` → 全 PASS

## M7 进度：转换器（T-M7-02 C 前端）
- `seed/convert/c.go`（词法 + 递归下降语法 → C AST）、`seed/convert/cemit.go`（语句/声明/名字与程序骨架）、`seed/convert/cexpr.go`（表达式、printf、函数发射）。**全自写解析器，不调用任何外部 C 编译器做语法分析**；`seed/main.go` 的 `cmdConvert` `case "c"` 接上 `convert.ConvertC`。
- `seed/convert/common.go`：把 T-M7-01 里的纯命名辅助抽出来共享（`字母表`/`序号词`/`安全名`/`含词表词`/`词表词集`/`汉字化`/`加一`/`isLiteralNumber`/`是简单标识符`），`py转换.安全名` 改成薄包装，Python 行为不变（回归测试通过）。
- 支持子集（覆盖三份样本的全部构造）：
  - 类型：`int/long/short/unsigned/signed/char/float/double/_Bool/void`，`const/static/extern/register` 修饰忽略；`char*` 与文本字面量 → `文本`，`char` 标量 → `整数`（C 的 char 本就是整型）。
  - 声明：全局与函数局部标量、一维/多维整型数组（多维按行展平成一维 `列表〈整数〉`，下标用临时变量算成 `i*n+j` 再 `的第…加上1项`）；`= {…}` 初值表、`= 0`/无初值（统一先「清空」再追加零）。
  - 语句：复合语句、声明、表达式语句、`if/else`（含 else-if 链）、`while`、`for`（脱糖成初始化 + `循环：只要`）、`do-while`（脱糖成 `循环：只要真` + 尾部 `如果…，停止循环`）、`break/continue`、`return`。
  - 表达式：整/小数/字符/文本字面量、标识符、数组下标、函数调用（值位置与语句位置）、赋值与复合赋值、`++/--`、算术 `+ - * / %`、比较、`&& || !`、`<< >>`、三目、强制转换 `(int)/(double)/(char)`。
  - `printf`：`%d %i %u %s %c %f %%`，支持 `-`/`0` 标志、宽度、`%.Nf` 精度；`puts`、`putchar` 也支持。
- 关键设计：
  - **无括号**（§1.7.4）：低优先级子式与复合下标一律 `记临时`；三目落成「如果…，临记为A；否则，临记为B。」。
  - **下标 1 基**（§8.4/§8.6）：`a[i]` → `表的第i加上1项`；下标不是简单标识符/字面量时先落临时，否则「加上1」会粘到表达式末尾。
  - **printf → 输出值累积**：所有 printf 翻成 `输出值记为输出值连接「…」连接文本化【…】…。`，整个程序只有一个 `输出：输出值。`；`\n` 靠新补的 `字符【10】`；末尾再按「最后一个字符是不是换行」决定是否 `截取【输出值、1、长】` 掐掉一个，抵消 `输出：` 自动补的那个换行。
  - **`%f` 定点格式化**：四目标的 `文本化【小数】` 结果不一致（llvm 给 `1.0`、其他给 `1`；C 运行时是 `%g` 只有 6 位有效数字），所以完全不用它——改在生成的程序里内联 `定点(值, 位数)` 辅助函数：符号 + 绝对值 + 乘 10 的幂取整 + 逐位补零，全程整数运算，四目标逐字节一致。
  - **变量一律提升为篇级全局**（沿用 T-M7-01 的理由）：分支里含容器段时整块会提升成独立函数，只有全局能跨段；所以 C 函数形参在函数首行拷进 `函数名_形参` 全局副本（Serica 禁止给参数重新赋值 §1.9.2）。
  - **容器段 3 层上限**（§1.5.2，「函数/规则」段本身算一层）：`循环深度` 从 1 起算，超过就把整个循环提升成 `函数：轮X`；分支体含嵌套控制流时提升成 `函数：块X`（块里有 `break/continue/return` 就明确报错，提升后语义会变）。
  - **守卫句摊平**：`if (c) return x; else …` 这种形态不提升，直接落成 Serica 的守卫句 `如果c，返回x。`（§1.6 句式 3 允许省略「否则」），else-if 链于是变成一串顺序守卫句——`gradeOf/gradeLetter` 这类教科书写法因此不用提升函数。
  - **逻辑取反结构化**：`!x` 在 `if/while` 里不发射 `不是`/`等于假`（两个后端都会生成非法比较），而是把条件与分支对调（`取反` 只处理 `!`/比较符互换/德摩根）；取反用在值位置时明确报错。
  - **混合数值类型**：整数与小数混算/比较时，整型一侧先 `转换〈小数〉【…】`（Rust 不做隐式提升）。
  - **明确报错的构造**：`switch/goto/struct/union/typedef/枚举`、指针运算与非 `char*` 指针、数组形参、`scanf/gets/getchar/fgets`、`sizeof`、`& | ^ ~`（llvm-ir 把按位与/或当加减，四目标不一致）、浮点数组与字符数组（Serica 列表元素是 64 位整数、文本不可变）、带参宏与 `#if/#ifdef`、非字面量格式串、`%x/%e/%g` 等格式、递归函数（局部变量是全局，各层调用互相覆盖）。错误一律带行号。
- 顺带修掉的编译器 bug（都是四目标一致性挡出来的）：
  1. `字符` 内建（§1.8.1.1）四后端全线未实现：补 `serica_text_from_char`/`rt_text_from_char` 运行时（C 侧手写 UTF-8 编码）、`targets.go` 与 `emit.go` 的调用与类型推断、LLVM 声明。
  2. `cast` 的结果名没登记类型、`言类型` 的 `cast` 分支读错了元素（读被转换值而不是目标类型）→ `(double)a / (double)b` 在 Go/Rust/LLVM 侧退化成整数除法。
  3. Rust `浮化` 把 `0.5` 变成 `0.5.0`（小数点后又浮点化小数部分），并把 `u96f6dian` 这类标识符里的数字串当字面量插 `.0`（`u96.0f6dian`）。
  4. `全()` 遇到 `)`/`]` 这类字符原地打转（Rust 目标整程序卡死）：加「不前进就前进一字节」兜底 + 全局名查表（原来每个记号线性扫一遍全局，大局 O(n²)）。
  5. `汉字化` 把名字里的数字换成全角数字，而词法 E1004 不允许标识符含全角数字 → 改成汉字数字（`det3` → `德俄特三`）。
- 样本（`tests/转换/c/`，均 ≥200 行）：`排序统计.c`(246)、`矩阵运算.c`(247)、`成绩报表.c`(251)。覆盖数组（含 2-D）、三层循环、函数与形参、if/else-if/else、整数与浮点、`%d %4d %2d %-8d %8.2f %.2f %.4f %c %s`、`break/continue`、`do-while`、`while` 合取条件。
- 证据（T-M7-02 判据：3 个 ≥200 行 C 程序转换后与 `cc -O0 -std=c11` 的原程序逐字节一致）：
  - `wc -l tests/转换/c/*.c` → 246 / 247 / 251
  - `go test ./seed/convert/ -run TestC前端四目标一致 -v` → `成绩报表`/`排序统计`/`矩阵运算` × 4 目标（llvm-ir/go/c/rust）全 PASS（7.6s）
  - `go test ./seed/convert/ -run TestC前端明确报错 -v` → 10 类不支持构造全部给出带行号的「转换失败」错误 PASS
  - `go test ./...` → 全 PASS（T-M7-01 的 Python 前端 5 样本 × 4 目标仍全绿）
  - `./serica gate` → 六项 ALL PASS；`./serica test tests/一致性/` → 通过 112/112
- 手工对照（可复核）：`cc -O0 -std=c11 -o /tmp/a tests/转换/c/排序统计.c && /tmp/a > want.txt`，再把 `./serica convert c tests/转换/c/排序统计.c -o p.serica` 的产物分别 `./serica build p.serica --target {llvm-ir,go,c,rust}` 运行后 `cmp want.txt got.txt` → 四份全部 0 差异。

### M7 进度：转换器（T-M7-03 JS 前端）

- 新增 `seed/convert/js.go`（词法 + 递归下降语法 + `ConvertJS`）、`jsemit.go`（变量提升/类型不动点推断/语句与容器段提升/辅助函数库）、`jsexpr.go`（表达式、输出缓冲、Math 与 parseInt）、`js_e2e_test.go`。只新建文件，未触碰 main.go / emit / rt。
- 支持：let/const/var（含无初值、多声明）、赋值与复合赋值、++/--、if/else-if/else、while、for(;;)、for...of、break/continue、非递归函数、return、console.log 多参、算术/比较/===/!== 与短路 && ||、三目、数组字面量与下标读写、push/pop/length、Math.floor/ceil/round/trunc/abs/max/min、Number.parseInt/isInteger、String()、字符串拼接与 .length。
- 明确报错（带行号，前缀「转换失败」）：class、箭头函数、try/catch、switch、对象字面量、new、正则、async/await、JSON、递归、模板字符串、for...in、do-while、浮点数组、文本数组、科学计数法、null/undefined、未定义函数、未支持方法、** 幂、展开运算符。
- 设计（沿用 T-M7-01/02）：变量全部提升篇级全局，形参拷进「函数名_形参本」；全程一条 `输出：`，console.log 进文本缓冲，末尾按末字符是否换行截一个；小数不用 文本化（llvm-ir 会打 2.0），自写 数转文 做「最短可还原位数 + 邻值取最近」；!x 结构化对调，值位置用 取非；容器段超 3 层把循环提升成 轮X（提升后按函数算一层重新脱糖，否则对循环会丢更新）。
- 绕开的后端坑（均在转换器侧规避）：`x记为真/假` 在 Go/Rust 生成 `=1` 编不过 → 用 `1等于1/1等于2`；裸布尔全局做条件在 Rust 缺 env. 前缀 → 过 `显隐【】`；`并且/或者` 用于值位置在 llvm-ir trunc i64→i1 编不过 → 改显式分支并保住短路；`返回列表` 在 Rust 是 LList move 错、改列表形参缺 mut → 样本改为数组只在规则段原地操作、函数只读数组。
- 限制：小数打印保证 ≤15 位有效数字可还原的值（100/7 这类长尾末位可能差 1；|x|≥1e15、<1e-6 不在范围内）；Go 目标对字面量做任意精度常量折叠，浮点表达式需经变量中转（样本已遵守）；数组按值语义。
- 样本（`tests/转换/js/`）：`成绩报表.js`(101)、`排序统计.js`(128)、`矩阵运算.js`(116)，覆盖函数/数组/三层循环提升/浮点均值/文本拼接/break-continue/二分查找/矩阵乘法。
- 证据：`go test ./seed/convert/ -run TestJS前端四目标一致 -v` → 3 样本 × 4 目标（llvm-ir/go/c/rust）全 PASS，node 输出 482/619/377 字节逐字节一致；`-run TestJS前端明确报错` → 22 类构造全给出带行号错误；`go vet ./seed/convert/` 退出 0；`./serica gate` 六项 ALL PASS；`go test ./...` 全绿。

### M7 进度：转换器（T-M7-04 Go 前端）

- 新增 `seed/convert/golang.go`（入口 `ConvertGo`、`go/parser`+`go/ast`+`go/types` 取树）、`golang_emit.go`（语句发射/容器段提升/辅助函数库）、`golang_expr.go`（表达式与优先级、fmt 输出缓冲与格式串解析）、`golang_e2e_test.go`。只新建文件，未触碰 main.go / emit / rt。
- 支持：package main/import（fmt/math/sort/strings 白名单）、顶层 var/const、func 声明（非递归）、:= 与 =、if/else if/else、for（三形式、for range 数组）、break/continue、return、切片字面量与下标读写、len、append、算术/比较/逻辑（&& || ! 短路）、%、int/int 整数除法、float64 运算、switch（表达式 switch，各 case 为常量）。
- 明确报错（带行号）：map、结构体/类型声明、goroutine/channel、指针/取地址、defer、闭包、多返回值、error、sort.Slice（带闭包 API）、递归函数、按位与/或/异或、浮点直接输出、非字面量格式串、空白导入、非白名单包、切片表达式 a[i:j]、方法（接收者）、文本/整型 range、定长数组、文本下标、%v 打小数、fallthrough、goto、没有 func main、切片整体赋值、程序没有输出、输出末尾没有换行、嵌套过深且块内含 return。
- 设计（沿用 T-M7-01/02）：变量全部提升篇级全局，形参首行拷进 `函数名_形参` 全局副本；全程一条 `输出：`，fmt.Println/Printf/Print 进文本缓冲，末尾按末字符是否换行截一个；小数不用 文本化（四后端不一致），用内联 `定点(值,位数)` 辅助函数；!x 结构化对调，值位置用 取非；容器段超 3 层把循环提升成 轮X、分支提升成 块X；`if c { return x }` 走守卫句 `如果c，返回x。`；for 的 continue 语义通过「循环续行」栈在 continue 处就地补一句再 `跳过本次。`。
- 绕开的后端坑（均在转换器侧规避）：`x 记为假。` 在 Go/Rust 生成 `x = 0` → 改发 `0大于1`/`1大于0`；Rust 对「如果<裸名>」不做 env. 前缀 → 裸真假条件改发 `转换〈整数〉【名】等于1`；llvm-ir 对「返回 <文本比较>」多套一次 trunc → 文本相等走 同文/异文 辅助函数，真假返回值先落临时变量。
- 限制：小数只能经 %.Nf 输出（文本化【小数】四后端不一致，Go 又是最短往返表示）；文本大小比较只支持等于/不等于；make 只能在 var/:= 初值位置；列表形参只读。
- 样本（`tests/转换/go/`，均 ≥100 行）：`统计排序.go`(216)、`矩阵运算.go`(219)、`成绩报表.go`(210)，覆盖冒泡/逐位排序、二分与线性查找、逆序、判有序、中位数、文本 switch、%.2f、sort.Ints、4×4 矩阵转置/相乘（三层循环→自动提升）/迹/判单位/判对称、%-6s %5d %7.2f 排版、strings.Repeat 条形图/星级、Contains/HasPrefix/HasSuffix、%t %v %c。
- 证据：`go test ./seed/convert/ -run TestGo前端四目标一致 -v` → 4 样本（冒烟 + 3 个 ≥100 行）× 4 目标（llvm-ir/go/c/rust）全 PASS（8.5s）；`-run TestGo前端明确报错` → 27 类构造全给出带行号错误 PASS；`go vet ./seed/convert/` 退出 0；`./serica gate` 六项 ALL PASS；`go test ./...` 全绿（含 T-M7-01/02/03 回归）。
