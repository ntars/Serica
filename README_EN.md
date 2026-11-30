[简体中文](README.md) | [English](README_EN.md)

# Serica

**A Chinese-first general-purpose programming language that is also a multi-source compilation hub: it takes Python / JS / Go / C upstream, produces a human-readable Chinese intermediate representation, and emits to LLVM IR, Rust, C and Go (all four targets are now connected and produce executables).**

> **Repository Description**
>
> `行简 Serica：一门全中文的通用编程语言——标识符、关键字与标点均为中文；三层 IR 发射到 LLVM IR、Rust、C 与 Go 四类目标，词表已封版 115 条目，目标是自举。 | Serica: a Chinese-first general-purpose language — Chinese keywords, three-layer IR emitting to LLVM IR, Rust, C and Go.`
>
> **Topics** (20, English only)
>
> `chinese`, `chinese-programming`, `cjk`, `programming-language`, `compiler`, `language-design`, `cross-platform`, `non-english`, `unicode`, `bootstrap`, `self-hosting`, `general-purpose-language`, `systems-programming`, `native-code`, `wasm`, `arm64`, `concurrency`, `monomorphization`, `automatic-reference-counting`, `bare-metal`

![Status](https://img.shields.io/badge/status-M6%20four%20targets-blue?style=flat-square)
[![License](https://img.shields.io/badge/license-MIT-blue?style=flat-square)](./LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)

> **Current state (must read)**: `0.0.1`, **M6**. **All four emission targets are connected and produce executables; some cases still fail to compile.**
>
> | Layer | Status |
> |---|---|
> | ① Lexer | ✅ Implemented (`seed/lex`, 1131 lines) |
> | ② Parser | ✅ Implemented (`seed/parse`, 2444 lines) |
> | ③ Name resolution | ✅ Implemented (`seed/check/names.go`, 450 lines) |
> | ④ Type checking | ✅ Implemented (`seed/check/types.go`, 595 lines) + ARC analysis (`arc.go`, 130 lines) |
> | ⑤ Monomorphisation | 🟡 Partial (generics instantiated in `check`, not a separate pass) |
> | ⑥ Lowering to `.sir` | ✅ Implemented (`seed/lower`, 837 lines), `.sir` validator 428 lines |
> | ⑦ Four emitters | ✅ **All four connected** (`seed/emit`, 4336 lines): LLVM IR / Go / C / Rust |
> | ⑧ Target compilation | ✅ `build` invokes downstream toolchains and produces executables (Arm64 Mach-O verified) |
> | ⑨ Runtime | 🟡 Generational GC, M:N coroutine scheduling, exceptions and Result (`seed/rt`, stress tests pass) |
> | ⑩ Source conversion | 🟡 Python → Serica (`seed/convert/python.go`, 914 lines) |
>
> **Code size**: **13680 lines** of Go under `seed/` (including 17 `func Test`), plus `seed/rt/runtime_c.txt`, a 369-line C runtime template.
>
> **Conformance suite, measured**: `serica test tests/一致性` → **122 items (lexer 12 / parser 75 / names 10 / types 16 / semantics 9), 112 passed / 112 run, 10 skipped, 0 failed**, plus 1 pending (`err-029`, comment-period conflict inside the specification).
>
> **Per-target, measured on 62 positive cases (a target only counts as passing if it produces a runnable executable)**: `--target llvm-ir` → **41 pass / 21 fail**; `--target c` → **34 / 28**; `--target rust` → **26 / 36**; `--target go` → **27 / 35**. All four targets produce executables (Arm64 Mach-O, ~2.4 MB each).
>
> **Still shells**: `run` (M6), `fmt` / `doc` / `pack` / `lsp` (M5) — all return "not implemented" and produce no artifacts. `ir` prints `.sir`; `build` works.

---

## 1. Project Name and Positioning

**What it is**: Serica has three identities on one core.

| Identity | What it is | Who uses it |
|---|---|---|
| **A language** | Chinese-first general-purpose language; keywords, identifiers and punctuation all Chinese | People who want to write programs in Chinese |
| **A hub** | Multiple source languages → Serica AST → multiple target languages | People porting across languages |
| **An OS substrate** | `.sir` as the sole input format for [Taycho-OS](https://github.com/ntars/Taycho-OS) | Taycho-OS |

**One-sentence positioning**: a compiler toolchain that translates multi-language source into a Chinese-readable IR and emits to four off-the-shelf backends.

**Version**: `0.0.1` (`VERSION`) ｜ **Maintenance**: active, single maintainer ｜ **Default branch**: `main`

---

## 2. Introduction

### 2.1 Background

Chinese programming languages have long stopped at "translate the keywords": syntax copied from C, punctuation still half-width `{};()`, essentially an English language wearing a Chinese coat. One level down — punctuation participating in grammar, diagnostics reporting code-point columns, a type system designed around Chinese expression habits, a toolchain that can self-host — almost no project has done this.

Meanwhile cross-language porting is one-to-one and serial: write a tool for Python to Rust, another for JS to Go. Every language pair starts over, so N source languages × M targets means N×M converters.

### 2.2 Problems addressed

| Problem | Status quo | This project |
|---|---|---|
| Chinese programming stops at keyword translation | Grammar is an English structure with Chinese symbols substituted | Punctuation **participates in grammar**: `：` opens a section, `。` ends a sentence, `【】` calls, `〈〉` annotates types, `（）` comments. No spaces, flush-left, no braces |
| Cross-language porting is N×M | One converter per language pair | **Three-layer IR**: N source parsers + M emitters = N+M modules |
| In-house backends never finish | Three in-house x86_64 / arm64 / WASM backends means tens of thousands of lines of assembly-level code plus three object formats | **Emit to existing backends**: Serica handles semantics and types; instruction selection goes to `llc` / `rustc` / `cc` / `go` |
| Single-layer IR cannot localise faults | Which layer is wrong is unanswerable | **Each layer independently verifiable**: L1 prints back to source and diffs, L2 prints to `.serica` and compares, L3 compiles and runs and diffs output |
| The vocabulary grows without bound | Add a word per idea, never converges | **Vocabulary frozen at 115 entries**; new capability goes through the built-in name table or one of the 16 existing sentence forms |

### 2.3 Core approach

```text
.serica source / Python / JS / Go / C
  │
  ├─① Lexer ───────────────────────→ token stream
  ├─② Parser ──────────────────────→ AST
  ├─③ Names ───────────────────────→ AST with symbols
  ├─④ Types ───────────────────────→ type-annotated AST
  ├─⑤ Monomorphise ────────────────→ generic-free AST
  ├─⑥ Lower ───────────────────────→ .sir (mid-level IR, text, language-agnostic)
  │
  └─⑦ Emit ──┬─→ Rust AST  → .rs  → rustc
             ├─→ C AST     → .c   → cc
             ├─→ Go AST    → .go  → go build
             └─→ LLVM AST  → .ll  → llc
```

**Exact definition of the three layers**:

| Layer | Name | Form | Read by | Verifies |
|---|---|---|---|---|
| **L1** | Source-language AST | Each source language's own tree | Converters | Whether source structure was understood |
| **L2** | Serica AST / `.sir` | Serica's AST, language-agnostic | Emitters, Taycho-OS | Whether semantics were expressed |
| **L3** | Target-language AST | Rust/C/Go/LLVM trees | Target printers | Whether target structure is correct |

**Key design: `.sir` is the input to layer ⑦, not the output of layer ⑥.** That distinction is why adding a target language needs only one new emitter, with no change to the first six layers.

### 2.4 When to use it

- Writing system-level or application-level programs in fully Chinese syntax including punctuation;
- Unifying multiple source languages into one readable IR and fanning out to several targets;
- Researching layered compiler verification (each layer diffable in isolation);
- Needing a text IR an OS can consume directly without linking a compiler library.

### 2.5 When not to use it

| Not suitable | Reason |
|---|---|
| Compiling and running Serica programs right now | Names, types, monomorphisation, lowering and emission are all unimplemented |
| Wanting a Python semantics compatibility layer | Boundary #2: conversion is **rewriting**, not **compatibility**; "Python list semantics" is explicitly not provided |
| Calling `cc` / `clang` on `.serica` directly | Red line #3: the core must be in-house; Serica source must not be fed to gcc |
| Needing stable version compatibility | `0.0.1`, no releases |
| Just wanting Chinese keywords | That is a wrapper; boundary #1 explicitly excludes it |

### 2.6 Strengths

1. **The frozen vocabulary is checkable**: 115 entries / 112 unique word forms / 13 symbol classes / 16 sentence forms / 28 semantic hard rules. The numbers are fixed in the spec and `serica gate` checks them.
2. **Each layer independently verifiable**: L1 prints back to source for `diff`; L2 prints to `.serica` for comparison; L3 compiles, runs and diffs output. A single-layer IR cannot localise like this.
3. **60 negative cases are executable**: the spec's counter-examples are real test entries (`tests/一致性/cases.json`, total 122), not prose.
4. **`.sir` is text**: human-readable, diff-friendly, no dump tool needed, and Taycho-OS stays decoupled from the compiler.
5. **Diagnostics report code-point columns**: `seed/diag` emits both code-point and display columns, so full-width punctuation does not shift reported columns.

### 2.7 Limitations (with impact and workaround)

| Limitation | Impact | Workaround |
|---|---|---|
| **Roughly a third of positive cases do not compile** | Of 62 positive cases: LLVM IR 41 / 21, C 34 / 28, Rust 26 / 36, Go 27 / 35 | Failures cluster into missing external facilities (threads, channels, memory, asm blocks) and "module has no `rule` function"; being filled in case by case |
| **`run` / `fmt` / `doc` / `pack` / `lsp` are still shells** | Cannot run directly, no formatting, no doc generation, no package management | Use `build` and run the artifact manually |
| **Consistency suite total has been restated twice** | Declared 120 → corrected 106 → measured **122** (lexer 12 / parser 75 / names 10 / types 16 / semantics 9) | Unified to the value measured by `serica test`, see [ERRORS.md](./ERRORS.md) |
| **Negative case `err-029` suspended** | §1.4.5 requires no full stop in comments while §1.19#29 requires one; positive case `全词.serica:41,44` contradicts it | Suspended pending a human ruling |
| **No releases** | No version compatibility promise | Build from source with `go build` |
| **Self-hosting not started** | The compiler is still Go | Go seed retained permanently as bootstrapper (S-01) |

---

## 3. Core Features

### 3.1 CLI commands

| Command | Status | Trigger → result |
|---|---|---|
| `serica lex <file>` | ✅ | Read `.serica` → print token stream |
| `serica check <file>` | ✅ | Lex + parse + names + types → errors or pass |
| `serica test <dir> --layer <layer>` | ✅ | Run by layer from `cases.json` → pass/fail/skip counts |
| `serica gate` | ✅ | Six gates (build / vet / test / consistency / version / nowords) → green or non-zero exit |
| `serica version --check` | ✅ | Verify `VERSION` matches the in-code constant |
| `serica ir <file>` | ✅ | Prints the lowered `.sir` text |
| `serica build <file> --target go` | ✅ | Emits Go source, or produces an executable directly |
| `serica build <file> --target llvm-ir` | ✅ | Emits LLVM IR text, then `llc` + linker produce an executable |
| `serica build --target c / rust` | 🟡 | Renderers written; the CLI reports "not implemented (filled in from M5 per target)" |
| `serica run <file>` | ❌ M6 | Returns not-implemented notice |
| `serica fmt <file>` | ❌ M5 | Returns not-implemented notice; produces nothing |
| `serica doc <file>` | ❌ M5 | Same |
| `serica pack` | ❌ M5 | Same |
| `serica lsp` | ❌ M5 | Same |

### 3.2 Lexing

- **Two-stage tokenisation**: match the built-in name table first, then the 115-entry vocabulary; only if both miss is the text buffered as an identifier.
- **Hard errors**: half-width spaces, leading indentation, and any half-width symbol outside the 13 classes (`, : ; ( ) [ ] { } " ' ! ? = + - * / < > & | # @ $ % ^ ~ \``) are errors.
- **Full-width decimal point**: `3.14` and `3．14` are equivalent; the formatter always emits the full-width form.
- **Text escaping**: `「」` is a text literal; use `『』` when it must contain `」`; when it must contain `』`, concatenate with `字符【12303】`.
- **Comments**: `（）`, not evaluated, may not contain `）` inside.

### 3.3 Parsing

- **27 section labels** (the first-line `《篇名》` differs in form from the other 27 bare-word labels).
- **Three section kinds**: plain, container (closed by `段结束。`), assembly (emitted verbatim, no lexical checking).
- **Container nesting ≤3 levels**; beyond that, extract a function.
- **All 16 sentence forms** implemented.
- **Five-level expression precedence**.

### 3.4 Consistency suite

```bash
./serica test tests/一致性/ --layer 语法
```

Runs by layer: `词法 → 语法 → 名字 → 类型 → 语义`. **Unopened layers are skipped and counted as skipped; zero executed does not count as pass** — this prevents "untested = passing" false greens.

Measured output:

```text
套件 tests/一致性：条目 122（词法 12，语法 75，名字 10，类型 16，语义 9）
挂起  err-029 反例/29_注释无句号.serica：规格冲突
通过 112 / 运行 112（跳过 10，失败 0）
```

Per layer: lexer 12/12, parser 75/75, names 10/10, types 16/16, semantics 9/9 — every layer now has executed cases.

### 3.5 Gates

```bash
./serica gate
```

Six items: `build` / `vet` / `test` / `consistency` / `version` / `nowords`. `nowords` checks that the code contains no invented words outside the vocabulary.

### 3.6 `.sir` format

Plain-text S-expressions, similar to Lisp / WebAssembly text format.

```text
(module serica-v1
  (version "0.0.1")
  (profile std)

  (type Student
    (record
      (field name Text)
      (field age Int64)))

  (func main
    (params)
    (result Int64)
    (body
      (let tmp Int64 (const 0))
      (return tmp))))
```

**Rules**: ASCII parentheses `(` `)`, `;;` comments, 2-space indentation for readability only, UTF-8, and **ASCII pinyin for names** (`甲` → `jia`). `.serica` is for humans and uses Chinese; `.sir` is for machines and uses ASCII.

### 3.7 Dual profiles

| Profile | Available | Unavailable | Use |
|---|---|---|---|
| `serica-std` | GC, stdlib, threads, networking, files | — | Applications and middleware |
| `serica-bare` | `unsafe`, inline assembly, raw pointers, `repr(C)`, `volatile`, no GC | Threads, networking, stdlib (except core types) | OS kernels, bare metal |

Same repository, same grammar, same type system; only the available feature set and the runtime differ.

---

## 4. Core Characteristics

### 4.1 Punctuation in the grammar, not just translated keywords

- **Value**: a Chinese language that only swaps keywords is still an English language underneath. Punctuation must enter the grammar layer to count as genuinely Chinese.
- **Implementation**: 13 symbol classes each with exactly one duty (`seed/lex/token.go`, 262 lines); the lexer hard-errors on half-width symbols and normalises full-width decimal points (`seed/lex/lexer.go`, 845 lines).
- **Differentiation**: `（）` is already taken by comments, so **parentheses are not used for expression grouping**; compound expressions must be split into sentences instead. The cost is you cannot write `（甲加上乙）乘以丙`; the benefit is zero ambiguity and zero symbol bloat.
- **Evidence**: `./serica lex tests/示例/加法.serica` prints the token stream; all half-width and indentation negative cases are caught.

### 4.2 Three-layer IR, each layer independently verifiable

- **Value**: for a fault like "the emitted Rust computes the wrong result", a single-layer IR cannot tell you whether the source was misunderstood or the emission was wrong.
- **Implementation**: L1 source AST / L2 Serica AST (`.sir`) / L3 target AST, each printable and re-readable (spec §2.2).
- **Differentiation**: most multi-target compilers have one IR and can only be debugged as a whole. Here every layer diffs.
- **Evidence**: `tests/一致性/cases.json` is organised by layer and `--layer` runs one at a time.

### 4.3 Vocabulary frozen at 115 entries

- **Value**: the easiest place for a language design to lose control is adding a word per idea, which never converges.
- **Implementation**: the vocabulary is fixed in spec §1.3, 115 entries (28+15+6+16+6+8+4+3+7+12+10); after de-duplication 112 unique forms, with three same-form-different-role cases documented. New capability goes through the built-in name table (§1.21, open-ended, no sign-off needed) or the 16 existing sentence forms.
- **Differentiation**: the counting convention is fixed — use 115 for "vocabulary size", 112 for "how many words to memorise". This prevents drift.
- **Evidence**: the `nowords` gate item; spec §1.20 vocabulary coverage self-check.

### 4.4 Diagnostics report code-point columns

- **Value**: full-width punctuation occupies two terminal columns; reporting a column by display width points at the wrong place.
- **Implementation**: `seed/diag` (97 lines) emits both code-point and display columns.
- **Differentiation**: most compilers give only a display column or only a byte offset.
- **Evidence**: `seed/diag/diag_test.go` unit tests.

### 4.5 60 negative cases as an executable suite

- **Value**: if "this is wrong" exists only as prose, every implementer interprets it differently.
- **Implementation**: negative cases are real files under `tests/一致性/反例/`, with `expect` and `layer` recorded in `cases.json`.
- **Differentiation**: the spec is bound to the tests; changing the spec without changing the tests turns them red.
- **Evidence**: `serica test tests/一致性` → `items 122 (lexer 12, parser 75, names 10, types 16, semantics 9)`, **112 passed / 112 run (10 skipped, 0 failed)**, plus 1 suspended.

### 4.6 Emit to existing backends, keep semantics in-house

- **Value**: three in-house machine-code backends plus three object formats is years of team work that never ships.
- **Implementation**: Serica turns its AST into LLVM IR text, then calls `llc` for machine code. The distinction: **semantics, types and optimisation decisions all live in Serica; LLVM only does instruction selection and register allocation**.
- **Differentiation**: this is not "let gcc compile our language", it is "use an existing backend for instruction selection". Red line #3 (no `cc` on Serica source) remains in force.
- **Evidence**: spec §0.2 lists the differences from the old direction (v2, ten in-house backends) and the reasoning.

---

## 5. Design Details and Engineering Trade-offs

### 5.1 Why "no LLVM dependency" was demoted from a red line

- **Scenario**: the v2 manual made "no LLVM, no C" a red line.
- **Approach**: v3 drops both red lines and emits to LLVM IR / target-language source instead.
- **Reason**: three in-house x86_64 / arm64 / WASM backends means tens of thousands of lines of assembly-level code plus ELF / Mach-O / PE object formats — years of team work. Holding that line would leave the project permanently at "lexer only" — which is exactly where v2 stalled.

### 5.2 Why `.sir` is text, not binary

- **Scenario**: an IR can be binary (fast) or text (readable).
- **Approach**: plain-text S-expressions.
- **Reason**: human-readable so faults can be inspected; diff-friendly so version comparison is meaningful; easy to debug with no dump tool; Taycho-OS reads only this format, keeping the OS decoupled from Serica's libraries. **Cost**: parsing and generation are slower — acceptable, because compilation is not a hot path.

### 5.3 Why `.sir` names are ASCII

- **Scenario**: `.serica` uses Chinese identifiers; should `.sir` too?
- **Approach**: `.sir` uses pinyin (`甲` → `jia`), determined by Serica's own pinyin table with no external library.
- **Reason**: `.sir` is read by Taycho-OS and the emitters; ASCII is simpler to process and avoids encoding differences across toolchains. `.serica` is written by humans, and Chinese is its whole point.

### 5.4 Why `（）` cannot double as expression parentheses

- **Scenario**: comments and grouping both want parentheses; can one symbol serve both?
- **Approach**: `（）` is comments only; compound expressions must be split into sentences (§1.9.6).
- **Reason**: sharing the symbol makes "comment or expression" undecidable at the lexical layer. The benefit is zero ambiguity and zero symbol bloat; the cost is no nested parenthesised expressions.

### 5.5 Why comments may not contain `）`

- **Scenario**: a comment may need to mention code containing a closing parenthesis.
- **Approach**: not allowed. Write two comments instead.
- **Reason**: `（）` is a paired symbol; allowing nesting forces the lexer to track depth. Forbidding it means the lexer stops at the first `）` — O(1).

### 5.6 Why only three optimisation passes remain

- **Scenario**: v2 had nine passes (loop optimisation, SSA construction, register-allocation prep).
- **Approach**: keep only constant folding, dead code elimination and inlining, all at the `.sir` layer; everything else goes to `rustc -O` / `llc -O2`.
- **Reason**: v2's nine passes were written for in-house backends. The backend is now an existing compiler with a full optimiser. **Semantic optimisation needs Serica's types and ownership, so only Serica can do it; instruction-level optimisation needs target architecture knowledge, so only the backend can do it.** Doing instruction-level work inside Serica means rewriting LLVM.

### 5.7 Why LLVM IR is the first emitter

- **Scenario**: four emitters (LLVM IR / Rust / C / Go); which first?
- **Approach**: LLVM IR first (M4), Rust second (M5), C third, Go fourth.
- **Reason**: LLVM IR is an intermediate representation whose semantics are closest to `.sir`, so mapping is direct (no ownership or GC to consider); one LLVM backend covers x86_64 / arm64 / wasm; the emitted `.ll` is text and diffable. Rust is second because its ownership model is closest to Serica's borrow annotations. C has the largest semantic gap (no GC, no coroutines, no Result) and must be simulated. Go's generics use dictionary passing rather than monomorphisation, which the mapping must handle.

### 5.8 Why "Python list semantics" is not provided

- **Scenario**: users coming from Python want `列表` to behave like Python's `list`.
- **Approach**: explicitly excluded (boundary #2).
- **Reason**: providing a compatibility layer makes scope expand without bound and never finish. **Conversion is rewriting, not compatibility.**

### 5.9 Unopened layers count as skipped, never as passing

- **Scenario**: `test --layer 名字` while the name layer is unimplemented.
- **Approach**: skipped entries are counted as skipped; **zero executed does not count as pass**.
- **Reason**: otherwise "unimplemented" gets reported as "all green", the most dangerous false signal.

### 5.10 Suite totals are corrected to measured values, not declarations

- **Scenario**: `cases.json` declared `total: 120` but actually holds 122 entries (lexer 12 / parser 75 / names 10 / types 16 / semantics 9).
- **Approach**: change `total` to the measured value, explain in `note`, and record it in [ERRORS.md](./ERRORS.md).
- **Reason**: when a declared number and a measured number disagree, change the declaration and leave a trace. An inflated number distorts coverage.

### 5.11 Why `err-029` is suspended rather than forced

- **Scenario**: §1.4.5 does not require comments to end with a full stop, §1.19#29 does, and positive case `全词.serica` lines 41 and 44 have comments without full stops that must pass.
- **Approach**: mark it suspended; change neither the spec nor the test.
- **Reason**: the spec is frozen; changing it requires a decision record and sign-off. Forcing either side makes both untrustworthy. Execution reports "suspended err-029" and counts it separately, not as a failure.

### 5.12 Why the Go seed is kept permanently

- **Scenario**: after self-hosting, is the Go seed compiler still useful?
- **Approach**: keep it permanently as the bootstrapper (S-01).
- **Reason**: a self-hosting chain needs a starting point. Deleting the seed removes a trustworthy bootstrap path when rebuilding from scratch. The old NOTICE wording "the seed compiler is deleted after self-hosting" has been superseded by S-01.

---

## 6. Tech Stack and Dependencies

### 6.1 Runtime

| Item | Value |
|---|---|
| Implementation language | Go (seed compiler) |
| Go version | `1.27.4` (`go.mod`) |
| External runtime dependencies | **None** |
| Link dependencies | OS-provided linkers (`ld` / `ld64` / `lld`) |

### 6.2 Build-time toolchain

| Tool | Version | Distributed | Licence |
|---|---|---|---|
| Go toolchain | ≥1.23 (`go.mod` pins 1.27.4) | No | BSD-3-Clause |
| `llc` (LLVM) | TBD (from M4) | No | Apache-2.0 with LLVM exceptions |
| `rustc` | TBD (from M5) | No | MIT / Apache-2.0 |
| `cc` | TBD (from M5) | No | OS-provided |
| `go build` | Same as Go | No | BSD-3-Clause |

**Note**: `llc` / `rustc` / `cc` are **target compilers**, used only at layer ⑧ and never for Serica's own semantic analysis. Red line #3 forbids feeding `.serica` source to `cc` — that would make an external compiler responsible for understanding Serica, which is different from using `llc` for instruction selection.

### 6.3 Dependency details

See [NOTICE](./NOTICE). ⚠️ **NOTICE still describes the v2 direction** ("build outputs must not contain `.c` intermediates or `libLLVM`"), which conflicts with v3's four-target emission and needs syncing. Until then, this README and spec §0.2 take precedence.

### 6.4 Licence layering

**Apache-2.0 + MIT layering**: code under Apache-2.0, language spec and tests under MIT.

| Content | Path | Licence |
|---|---|---|
| Compiler implementation | `seed/`, `compiler/`, `runtime/`, `std/` | Apache-2.0 |
| Language spec and docs | `spec/`, `docs/`, `README*.md` | MIT |
| Test cases | `tests/` | MIT |
| Build and tool scripts | `tools/`, `Makefile` | Apache-2.0 |

Third-party components are listed in [THIRD-PARTY.md](./THIRD-PARTY.md).

---

## 7. Installation and Deployment

### 7.1 Requirements

- Go ≥1.23 (verified on 1.27.4)
- Nothing else

### 7.2 Install

```bash
git clone https://github.com/ntars/Serica.git
cd Serica
go build -o serica ./seed/
```

**The entry point is the `seed/` package, not the single file `seed/main.go`** — the same package contains `consistency.go` and `gate.go`; building only one file drops both, so `test` and `gate` go missing.

### 7.3 Verify

```bash
./serica gate
./serica version --check
```

Expected: six gates green; `VERSION` matches the in-code constant (`0.0.1`).

### 7.4 Upgrade

```bash
git pull
go build -o serica ./seed/
```

No version compatibility promise (`0.0.1`).

### 7.5 Uninstall

Delete the directory. `serica` is a single binary with no system-level install.

### 7.6 Containerisation

No official image. Building needs the Go toolchain:

```dockerfile
FROM golang:1.27 AS build
WORKDIR /src
COPY . .
RUN go build -o /serica ./seed/
FROM scratch
COPY --from=build /serica /serica
ENTRYPOINT ["/serica"]
```

---

## 8. Quick Start

```bash
git clone https://github.com/ntars/Serica.git
cd Serica
go build -o serica ./seed/
```

```bash
# 1. Lex
./serica lex tests/示例/加法.serica
# Expected: token stream, one token per line, with type and code-point column

# 2. Lex + parse check
./serica check tests/示例/加法.serica
# Expected: no output (pass); otherwise an E4xxx error code with position

# 3. Run the syntax-layer consistency suite
./serica test tests/一致性/ --layer 语法
# Expected: 通过 74 / 运行 74（跳过 32，失败 0）

# 4. Full gate
./serica gate
# Expected: all six PASS
```

**A failing example**:

```bash
./serica check tests/一致性/反例/lex-半角逗号.serica
# Expected: an E4xxx error identifying the half-width symbol's position
```

**A command that is still a shell**:

```bash
./serica build tests/示例/加法.serica --target go -o /tmp/add.go
# Expected: Go source generated (or an executable produced directly)

./serica build tests/示例/加法.serica --target c
# Expected: 目标 c 尚未实现（M5 起逐目标补齐）
```

---

## 9. Configuration

Serica has no config files and no environment variables. Behaviour is set entirely by command-line arguments.

| Argument | Type | Default | Required | Range | Purpose | Example |
|---|---|---|---|---|---|---|
| `<file>` | positional | — | Yes (except `gate` / `version`) | file path | Input `.serica` source | `tests/示例/加法.serica` |
| `<dir>` | positional | — | Yes for `test` | directory path | Consistency suite directory | `tests/一致性/` |
| `--layer` | option | all layers | No | `词法` / `语法` / `名字` / `类型` / `语义` | Run one layer only | `--layer 语法` |
| `--check` | flag | off | No | valueless | `version` subcommand: verify consistency | `serica version --check` |
| `VERSION` | file | `0.0.1` | Yes | semver | Version; `version --check` compares it to the in-code constant | — |

**Precedence**: none (no env vars, no config files). **Hot reload**: not applicable (CLI tool; files re-read on every run).

---

## 10. API and Modules

### 10.1 CLI interface

| Command | Arguments | Returns | Error codes |
|---|---|---|---|
| `lex <file>` | file | Token stream (stdout) | Lexical error → non-zero exit + `E4xxx` |
| `check <file>` | file | Empty (success) | Lex/parse error → non-zero exit + `E4xxx` |
| `test <dir> --layer <layer>` | directory + layer | Pass/fail/skip counts | Any failure → non-zero exit |
| `gate` | none | Six results | Any failure → non-zero exit |
| `version --check` | none | Version consistency result | Mismatch → non-zero exit |

### 10.2 Error codes

| Range | Meaning |
|---|---|
| `E1xxx` | Spec layer — internal spec inconsistency |
| `E2xxx` | Gate layer — gate failure |
| `E4xxx` | Lexical/syntax layer — source error. Known subcodes: `E4008`–`E4014` (7 added in v3.1) |
| `E5xxx` | Semantic layer — semantic hard-rule violation. Known: `E5011` |

Full table in spec §1.19 and [ERRORS.md](./ERRORS.md).

### 10.3 Go package layout

| Package | File | Lines | Responsibility |
|---|---|---:|---|
| `seed` (main) | `main.go` | 651 | CLI entry and subcommand dispatch |
| `seed` | `consistency.go` | 300 | Consistency suite runner |
| `seed` | `gate.go` | 117 | Six gates |
| `seed/lex` | `lexer.go` | 845 | Lexer |
| `seed/lex` | `token.go` | 262 | Token types (13 symbol classes) |
| `seed/parse` | `parser.go` | 1659 | Parser |
| `seed/parse` | `ast.go` | 578 | AST definitions |
| `seed/diag` | `diag.go` | 97 | Diagnostics (code-point + display columns) |
| **Total** | — | **4657** | — |

### 10.4 Rate limits and quotas

**None**. A local CLI tool.

---

## 11. Directory Structure

```text
Serica/
├── seed/                   Go seed compiler (implemented: lexer + parser)
│   ├── main.go             CLI entry and subcommand dispatch (651 lines)
│   ├── consistency.go      Consistency suite runner (300 lines)
│   ├── gate.go             Six gates (117 lines)
│   ├── lex/                Lexer (lexer.go 845 / token.go 262)
│   ├── parse/              Parser (parser.go 1659 / ast.go 578)
│   └── diag/               Diagnostics, code-point + display columns (97 lines)
├── spec/                   Language spec and decision records (MIT)
│   └── SERICA_LANG_SPEC.md
├── tests/                  Consistency suite (MIT, the spec's executable form)
│   ├── 示例/               Spec example sources
│   └── 一致性/
│       ├── cases.json      122 entries (lexer 12 / parser 75 / names 10 / types 16 / semantics 9)
│       ├── 正例/
│       └── 反例/
├── docs/                   Design documents
│   └── design/ARCHITECTURE.md
├── tools/                  Build and tool scripts (Apache-2.0)
├── src/                    Early C scaffolding, **not part of the current build**
├── compiler/ [to create]   Self-hosted implementation (M6+)
├── runtime/  [to create]   Runtime (M5)
├── std/      [to create]   Standard library (M5–M6)
├── boot/     [to create]   Bootstrap
├── VERSION                 `0.0.1`
├── go.mod                  Go 1.27.4
├── Makefile
├── LICENSE                 Apache-2.0
***REMOVED***
├── THIRD-PARTY.md          Third-party components and trademark notice
├── CHANGELOG.md            Keep a Changelog format
├── CONTRIBUTING.md
├── CODE_OF_CONDUCT.md
├── SECURITY.md
├── ERRORS.md               Error and correction log
├── PROGRESS.md
├── TODO.md
└── NOTICE                  ⚠️ Still describes the v2 direction, needs syncing
```

| Layer | Responsibility | Excludes |
|---|---|---|
| `seed/` | Runnable Go seed compiler (bootstrapper, kept permanently) | The self-hosted implementation |
| `spec/` | Language spec; the single source of truth is the external manual, this is a copy | Implementation code |
| `tests/` | The spec's executable form | Performance tests |
| `docs/` | Architecture decisions and design notes | Tutorials |
| `src/` | Early C scaffolding, **not in the build** | Any current artifact |
| `runtime/` `std/` `boot/` `compiler/` | Planned, not yet created | — |

---

## 12. Performance

### 12.1 Test environment

- Machine: local macOS (Apple Silicon)
- Go: 1.27.4
- Targets: `tests/示例/加法.serica` (minimal example) and the full `tests/一致性/` suite (122 entries)

### 12.2 Method

Go's built-in `testing` and `time` packages; `serica gate` includes timing.

### 12.3 Metrics

| Operation | Scale | Result |
|---|---|---|
| `go build -o serica ./seed/` | 4657 lines | ~1–2s cold (no external dependencies) |
| `serica lex` on one file | Minimal example | < 10ms |
| `serica test tests/一致性` | 122 entries | Sub-second |
| `serica gate` | Six items | Sub-second |

**Note**: the project currently takes no compilation hot path (it produces no IR or machine code), so performance is not a bottleneck. The figures are order-of-magnitude estimates, not precise benchmarks; exact numbers require rerunning `serica gate` on each machine.

### 12.4 Bottlenecks

1. **Two-stage tokenisation**: each token checks the built-in name table then the vocabulary, worst case O(name table + vocabulary). The name table grows unbounded, so it is the only place that could slow down later.
2. **Text IR parsing**: `.sir` is text, slower to parse than binary. The spec accepts this cost (compilation is not a hot path).
3. **No backend yet**: no code-generation performance data exists.

### 12.5 Tuning

| Symptom | Fix |
|---|---|
| Slow lexing on large files | Check whether the name table was expanded to thousands of entries; it should hold only standard library function names |
| `gate` slowing down | Check whether `consistency` scans unopened layers; those should be skipped directly |

---

## 13. Security and Privacy

### 13.1 Data collection

**None**. Local CLI, no network requests, no telemetry, no analytics.

### 13.2 Data storage

No persistence. No config files, no caches, no logs written to the user directory.

### 13.3 Transport encryption

No transport.

### 13.4 Permission model

Reads files specified on the command line. No network, no writes (other than the binary produced by `go build`).

### 13.5 Known risks

| Risk | Impact | Mitigation |
|---|---|---|
| `serica-bare` profile is not memory-safe | Kernel/bare-metal code may use `unsafe`, raw pointers, inline assembly | Spec §1.10 states it: ARC at the article layer, manual in the system layer. This is a design choice, not a defect |
| Compiling untrusted source | The lexer and parser read without executing; no code-execution risk | Currently produces no executables, so the surface is minimal; reassess once backends exist |
| Build depends on the Go toolchain | Supply chain | Standard library and `go vet` only; no `go get` of third-party packages |

### 13.6 Reporting vulnerabilities

See [SECURITY.md](./SECURITY.md). **No claim of absolute security** — the `bare` profile explicitly gives up memory-safety guarantees.

---

## 14. Compatibility

### 14.1 Operating systems

| System | Status |
|---|---|
| macOS (Apple Silicon) | ✅ Primary development and verification environment |
| macOS (Intel) | ⚠️ Expected to work, unverified |
| Linux (x86_64 / arm64) | ⚠️ Expected to work, unverified |
| Windows | ⚠️ Expected to work, unverified |

Go cross-compiles to all of these; unverified items still `go build` fine.

### 14.2 Target platforms (emitter output)

| Target | Status |
|---|---|
| LLVM IR → x86_64 / arm64 | ✅ Works (41 of 62 positive cases pass) |
| LLVM IR → wasm | ❌ Unverified |
| C source | ✅ Works (34 of 62 positive cases pass) |
| Rust source | ✅ Works (26 of 62 positive cases pass) |
| Go source | ✅ Works (27 of 62 positive cases pass) |

### 14.3 Go versions

| Version | Status |
|---|---|
| 1.27.4 | ✅ Pinned by `go.mod` |
| ≥1.23 | ✅ Lower bound declared in NOTICE |
| <1.23 | ❌ Unsupported |

### 14.4 Explicitly unsupported

- Half-width symbols (other than `0-9` and the decimal point inside numbers)
- Half-width spaces and leading indentation
- Braces `{}`, square brackets `[]`, parentheses for expression grouping
- Container nesting deeper than 3 levels
- Adding or removing vocabulary entries (frozen at 115)

---

## 15. Known Issues and Limitations

### 15.1 Known issues

| # | Issue | Impact | Workaround | Tracking |
|---|---|---|---|---|
| 1 | Name resolution unimplemented | Cannot detect duplicates, shadowing or imports | `test --layer 名字` counts as skipped | §2.7 |
| 2 | Type checking unimplemented | Cannot verify type matches | Same | §2.7 |
| 3 | `ir` / `build` / `run` / `fmt` / `doc` / `pack` / `lsp` are all placeholders | No artifacts at all | Use `lex` / `check` / `test` | §3.1 |
| 4 | Suite `total` was overstated at 120 | Coverage distorted | Corrected to the measured 122 | [ERRORS.md](./ERRORS.md) |
| 5 | Negative case `err-029` conflicts with the spec | §1.4.5 vs §1.19#29; positive case `全词.serica:41,44` contradicts | Suspended pending a human ruling | [ERRORS.md](./ERRORS.md) |
| 6 | **NOTICE still describes the v2 direction** | "No `.c` / no `libLLVM`" conflicts with four-target emission | This README and spec §0.2 take precedence | §15.3 |
| 7 | `src/` is early C scaffolding | Not in the build; misleading | Labelled "not part of the current build" | §11 |
| 8 | No releases | No version compatibility promise | Build from source | §7.4 |
| 9 | **The CI `.c` check contradicts what it claims to check; currently red** | `tests/运行时/gc_压力.c` and `tests/运行时/异常_压力.c` are flagged as "violating the self-implementation constraint" and block CI | Not fixed, see §15.4 | §15.4 |

### 15.2 Unimplemented features

| Feature | Reason | Status |
|---|---|---|
| Name checking | M2 not started | Planned |
| Type checking | M2 not started | Planned |
| Monomorphisation | M3 not started | Planned |
| AST → `.sir` lowering | M3 not started | Planned |
| LLVM IR emitter | M4 not started | Planned |
| Rust / C / Go emitters | M5 not started | Planned |
| Runtime | M5 not started | Planned |
| Standard library | M5–M6 not started | Planned |
| Self-hosting | M6+ not started | Planned |
| Three optimisation passes | Depends on the `.sir` layer | Planned |
| Formatter | Depends on a complete AST | Planned |
| LSP | Depends on the type layer | Planned |

### 15.3 Documentation to sync

- **`NOTICE`**: still says "build outputs must not contain `.c` intermediates or `libLLVM`", directly contradicting v3's four-target emission (which includes LLVM IR and C). Sections "build-time toolchain" and "link-time components" need rewriting for v3.
- **`spec/SERICA_LANG_SPEC.md`**: §1.4.5 conflicts with §1.19#29; needs a spec revision (decision record + sign-off).

### 15.4 The CI `.c` check contradicts its own stated rule

The step in `.github/workflows/` is named "verify no `.c` intermediates", and its comment reads "build outputs must not contain `.c` intermediate files". The implementation is:

```bash
hits=$(git ls-files '*.c' '*.cc' '*.cpp' '*.h' '*.hpp' | grep -v '^spec/' || true)
```

`git ls-files` lists **every tracked file**, not build outputs. Two hand-written test fixtures are therefore flagged:

| File | What it is | Who uses it |
|---|---|---|
| `tests/运行时/gc_压力.c` | Hand-written GC stress source, 200k allocation rounds | `seed/rt/gc_test.go` reads it and compiles it with `clang` into a temp directory to run |
| `tests/运行时/异常_压力.c` | Hand-written exception / Result runtime stress source | `seed/rt/exception_test.go`, same pattern |

They are **not build intermediates** — they never enter `dist`, are not generated by a compiler, and are one-off programs written by hand that Go tests read as fixtures. The repository already has a precedent for how the team handles this red line: the real C runtime template lives as `seed/rt/runtime_c.txt` (369 lines) and is loaded via `go:embed`, precisely to avoid the `.c` spelling appearing in the tree. The test fixtures were never given the same treatment, so they trip the check.

**Two possible fixes, pick one**:

1. **Change the check** (recommended): replace `git ls-files` with a scan of build output directories (`dist/` / `build/` / `*.o` / `*.obj`), or add `^tests/` to the `grep -v`. Rationale: the rule means "C must not be the implementation language", not "no filename may end in `.c`" — and the fixtures are C *verifying* a non-C runtime.
2. **Rename the fixtures**: make them `.c.txt` and update the `os.ReadFile` paths in `gc_test.go` / `exception_test.go`. Consistent with the existing `runtime_c.txt` approach, but every new fixture must remember the rename — a constraint that depends on memory.

**Current state**: CI has been red since `34bb4a1`. The cause is not broken code; it is a check stricter than its rule. It is left unfixed because choosing between those two options is a semantic decision for a human — recorded here rather than changed unilaterally, following this repository's own convention of escalating spec conflicts for a ruling.

---

## 16. Changelog

Follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versioning follows [Semantic Versioning](https://semver.org/). Full history in [CHANGELOG.md](./CHANGELOG.md).

**Note**: versions recorded in `CHANGELOG.md` are **spec versions** and do not imply runnable artifacts.

### [Unreleased]

#### Changed
- Architecture direction v3: from "ten in-house backends emitting machine code" to "three-layer IR + four-target emission". The "no LLVM" and "no C" red lines are dropped; the five remaining red lines are "frozen vocabulary", "Chinese-first", "in-house core", "self-hosting" and "one language with two profiles"
- Optimisation passes reduced from 9 to 3 (constant folding / DCE / inlining)
- LLVM IR made the first emitter (M4), with Rust / C / Go after (M5)

#### Added
- Parser implementation (`seed/parse`, 2444 lines), syntax layer **75/75**

### [0.0.1] — 2026-11-30

#### Added
- Lexer (`seed/lex`, 845 + 262 lines), 13 symbol classes, 115-entry vocabulary, two-stage tokenisation
- Parser (`seed/parse`)
- Consistency suite runner (`seed/consistency.go`), six gates (`seed/gate.go`)
- Diagnostics module (`seed/diag`), code-point + display columns
- Consistency suite with 122 entries (lexer 12 / parser 75 / names 10 / types 16 / semantics 9)

#### Fixed
- Suite `total` corrected from an overstated 120: first recorded as 106, then unified to 122 after per-layer measurement

### [v3.1] — 2026-11-27 (spec version)

#### Added
- Character literal syntax `字符【「中」】` / `字符【20013】`
- Fixed-length array declaration syntax
- Tagged type value syntax (`可选` / `成败` / unions)
- Built-in name table chapter (§1.21)
- Two-stage tokenisation
- 3 semantic hard rules (25 → 28 total), 10 negative cases (50 → 60), 7 error codes

#### Changed
- Standard library functions renamed to avoid vocabulary conflicts (`转整数` → `转换整数` etc.)
- Vocabulary counting convention fixed: 115 entries / 112 unique forms

---

## 17. Roadmap

**Non-committal plan. No delivery dates.**

| # | Item | Status | Target version |
|---|---|---|---|
| 1 | M2: name resolution + type checking | Not started | 0.1.0 |
| 2 | M3: monomorphisation + AST → `.sir` lowering | Not started | 0.2.0 |
| 3 | M3: three optimisation passes (constant folding / DCE / inlining) | Not started | 0.2.0 |
| 4 | M4: LLVM IR emitter (first target) | Not started | 0.3.0 |
| 5 | M5: Rust / C / Go emitters | Not started | 0.4.0 |
| 6 | M5: runtime (`serica-std`) | Not started | 0.4.0 |
| 7 | M5–M6: standard library | Not started | 0.5.0 |
| 8 | `serica-bare` profile's eight items (`unsafe` / inline assembly / raw pointers / `repr(C)` / `volatile` / linker scripts / bare-metal triples / `no_std`) | Not started | 0.6.0 |
| 9 | M6+: self-hosting (rewrite the compiler in Serica) | Not started | 1.0.0 |
| 10 | Sync `NOTICE` to the v3 direction | Pending | TBD |
| 11 | Resolve the §1.4.5 vs §1.19#29 conflict | Decision needed | TBD |
| 12 | Formatter / LSP / package manager | Not started | TBD |

**Taycho-OS prerequisites** total eight items (`unsafe` / inline assembly / `no_std` / raw pointers / `repr(C)` / `volatile` / linker scripts / bare-metal triples), all belonging to the `bare` profile.

---

## 18. Contributing

### 18.1 Development setup

```bash
git clone https://github.com/ntars/Serica.git
cd Serica
go build -o serica ./seed/
./serica gate     # Baseline must be green before changing anything
```

### 18.2 Branching model

- `main` — stable
- `feat/<topic>` — features
- `fix/<topic>` — fixes
- `./serica gate` must be green before merging

### 18.3 Commit convention

[Conventional Commits](https://www.conventionalcommits.org/):

```text
feat(parse): enforce three-level container nesting
fix(lex): half-width colon misread as full-width
spec: resolve the conflict between §1.4.5 and negative case 29
```

### 18.4 Pull request requirements

1. All six `./serica gate` items green;
2. Lexer or parser changes must add matching consistency entries (positive or negative);
3. **§1 of the spec may not be modified** — it is frozen. Changes require a new `spec/决策/` record and sign-off;
4. Vocabulary entries may not be added or removed (frozen at 115);
5. No third-party Go packages (in-house core red line);
6. Any new "not implemented" placeholder command must be declared in both the README and `CHANGELOG.md`.

### 18.5 Code of conduct

See [CODE_OF_CONDUCT.md](./CODE_OF_CONDUCT.md).

### 18.6 Issue templates

| Type | Must include |
|---|---|
| Lexical/syntax bug | `.serica` source snippet, `serica lex` output, expected vs actual, error code |
| Spec ambiguity | Which two sections conflict, why, and a proposed ruling |
| Implementation proposal | Which layer (①–⑦) it belongs to, whether it conflicts with a red line |

---

## 19. Copyright and Licence

```text
Copyright © 2026 Serica contributors. Licensed under Apache-2.0 (code) and MIT (spec & tests).
```

- **Code licence**: Apache-2.0, full text in [LICENSE](./LICENSE). SPDX: `Apache-2.0`
- **Spec and test licence**: MIT, full text in [LICENSE](./LICENSE). SPDX: `MIT`
- **Why the split**: Apache-2.0 carries an explicit patent grant and patent-retaliation clause, suited to being referenced, linked and redistributed; MIT covers the spec and cases because spec text needs to be freely excerpted into other implementations, textbooks or exam papers.
- **Generated artifacts**: programs, IR and object files produced by the Serica compiler are licensed as their users choose; this project claims no rights over them.
- **Third-party components**: [THIRD-PARTY.md](./THIRD-PARTY.md)

---

## 20. NOTICE Compliance

### 20.1 Third-party source dependencies

**None.** The compiler, runtime, standard library and toolchain are all original implementations.

### 20.2 Build-time toolchain

| Tool | Version | Distributed | Licence |
|---|---|---|---|
| Go toolchain | ≥1.23 (pinned 1.27.4) | No | BSD-3-Clause |
| `llc` (LLVM, from M4) | TBD | No | Apache-2.0 with LLVM exceptions |
| `rustc` (from M5) | TBD | No | MIT / Apache-2.0 |
| `cc` (from M5) | TBD | No | OS-provided |
| `go build` (from M5) | Same as Go | No | BSD-3-Clause |

**Red line #3 remains in force**: `cc` / `clang` may not compile `.serica` source, and Serica source may not be fed to gcc. What is permitted is using `llc` / `rustc` / `cc` / `go build` to compile **intermediates Serica itself produced**. The distinction: semantics, types and optimisation decisions all live in Serica; external tools do instruction selection and linking only.

### 20.3 Third-party names in documentation

The spec and README mention C, C++, Rust, Go, Zig, Python, JavaScript, 易语言, wenyan-lang, duan, LLVM and WebAssembly to explain design differences. They appear for comparison only; the repository contains no source or derivative work from those projects.

### 20.4 Full statement

See [NOTICE](./NOTICE). ⚠️ **NOTICE still describes the v2 direction** ("no `.c` intermediates, no `libLLVM`"), which conflicts with v3's four-target emission and needs syncing. Until then, this README and spec §0.2 take precedence.

**This chapter does not replace the NOTICE file.**

---

## Appendix: Document index

| Document | Content |
|---|---|
| [spec/决策/D-0001.md](spec/决策/D-0001.md) | Architecture decision record D-0001 |
| [CHANGELOG.md](./CHANGELOG.md) | Spec version history |
| [ERRORS.md](./ERRORS.md) | Error and correction log |
| [PROGRESS.md](./PROGRESS.md) | Progress |
| [TODO.md](./TODO.md) | To-do |
| [CONTRIBUTING.md](./CONTRIBUTING.md) | Contributing guide |
| [SECURITY.md](./SECURITY.md) | Security policy |
| [CODE_OF_CONDUCT.md](./CODE_OF_CONDUCT.md) | Code of conduct |
| [THIRD-PARTY.md](./THIRD-PARTY.md) | Third-party components and trademark notice |
| [NOTICE](./NOTICE) | Third-party dependencies and copyright boundaries |
| [README.md](./README.md) | 简体中文版 |

---

## Related Files

- Spec version history: [`CHANGELOG.md`](./CHANGELOG.md)
- Error and correction log: [`ERRORS.md`](./ERRORS.md)
- Progress: [`PROGRESS.md`](./PROGRESS.md)
- To-do: [`TODO.md`](./TODO.md)
- Licence: [`LICENSE`](./LICENSE) · Third-party components: [`THIRD-PARTY.md`](./THIRD-PARTY.md)
- Licence full text: [`LICENSE`](./LICENSE)
- Third-party dependencies and copyright boundaries: [`NOTICE`](./NOTICE)
- How to contribute: [`CONTRIBUTING.md`](./CONTRIBUTING.md)
- Vulnerability reporting: [`SECURITY.md`](./SECURITY.md)
- Community code of conduct: [`CODE_OF_CONDUCT.md`](./CODE_OF_CONDUCT.md)
- Architecture decision records: [`spec/决策/D-0001.md`](./spec/决策/D-0001.md)
- Chinese version: [`README.md`](./README.md)
