# PROGRESS

## 状态
- phase: M0（已完成）→ M1
- completed: [T-M0-01, T-M0-02, T-M0-03, T-M0-04]
- open_blockers: []
- current_card: T-M1-01（语法层 16 句式与 §1.5 段规则已落地，下一步 M1-04 `serica ast`）
- evidence:
  - `go build ./...` → 退出 0
  - `go vet ./seed/...` → 退出 0
  - `./serica gate` → 末行 `gate: ALL PASS`（6 项：build/vet/test/consistency/version/nowords）
  - `./serica test tests/一致性/ --layer 词法` → `通过 12 / 运行 12（跳过 78，失败 0）`
  - `./serica test tests/一致性/ --layer 语法` → `通过 58 / 运行 58（跳过 32，失败 0）`
  - `git ls-files | grep -E '^(src/|serica$|seed/serica$)'` → 无输出

## 断点
- 上一条命令：`./serica gate`
- 下一条命令：`./serica test tests/一致性/ --layer 名字`
- 成功判据：词法 12 + 语法 58 仍全绿；名字层 4 条给出实测差距清单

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

## 已开层与用例分层（tests/一致性/cases.json）
| 层 | 已实现 | 条目 | 实测 |
|---|---|---|---|
| 词法 | 是 | 12（含 正例/全词.serica） | 12/12 |
| 语法 | 是 | 58（9 示例 × parse/check 双份 + 40 反例） | 58/58 |
| 名字 | 否 | 4 | 跳过 |
| 类型 | 否 | 6 | 跳过 |
| 语义 | 否 | 9 | 跳过 |

- `err-029`（注释无句号）挂起：§1.4.5 未要求注释以句号收，§1.19 #29 要求，示例 全词.serica:41,44 的注释无句号 → 交人决（见 TODO）
- `正例/全词.serica` 的 `规则`/`循环` 段没有 `段结束。`，不能作语法正例 → 已标 `layer=词法` + `note`（见 ERRORS.md）

## 实测基线（与手册 §0.8 的差异，原样记录，不修正）
| 项 | 手册称 | 实测 | 结论 |
|---|---|---|---|
| 一致性正例 | 62 个 | **1 个**（`tests/一致性/正例/全词.serica`） | 缺口 61，需在 M1 补齐 |
| 一致性反例 | 60 个 | 60 个 | 一致 |
| 示例 | 9 个 | 9 个 | 一致 |
| VERSION 文件 | 存在 | **不存在** | 已补建，内容 `0.0.1` |
| `serica version` / `gate` 入口 | 已注册 | **未注册** | 已补（T-M0-04） |
| `serica test <dir>` | 能跑套件 | 非递归，返回「通过 0 / 0」（假绿） | 已重写为 JSON 驱动 + 分层 + 0 条即失败 |
| `seed/test_main.go` | 未提及 | 存在，重复 `main`，阻塞构建 | 已删 |
| 手册命令 `go build -o serica ./seed/main.go` | 可直接用 | 只编单文件，漏同包兄弟文件 | 实际用 `go build -o serica ./seed/` |
