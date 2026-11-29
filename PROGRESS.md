# PROGRESS

## 状态
- phase: M3（已完成）→ M4
- completed: [T-M0-01..04, T-M1-01..04, T-M2-01..04, T-M3-01, T-M3-02, T-M3-03]
- open_blockers: []
- current_card: M3 门已过 → T-M4-01（LLVM IR 发射）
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
