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
