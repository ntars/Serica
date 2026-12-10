# 第三方组件与商标声明

Serica
Copyright © 2026 行简（Serica）贡献者

除下列第三方工具与名称外，本仓库全部内容统一适用根目录 `LICENSE`（MIT），不按目录区分，不存在第二套许可。

「Serica」「行简」名称与标识不随代码授权。MIT 只给代码权利，不给商标权。

---

## 一、第三方源代码依赖

无。

本仓库的编译器、运行时、标准库与工具链均为自研实现，不包含任何第三方源代码。

## 二、发射目标与产物形态（v3 口径）

v3 起，「不依赖 LLVM、不经过 C」这两条 v2 红线已取消（见 README §5.1）。当前设计与实现方向是**发射到现成后端**：

| 发射目标 | 产物 | 下游工具 | 是否随本项目分发 |
| --- | --- | --- | --- |
| Go | `.go` 源码 | `go build` | 否，使用者自备 |
| C | `.c` 源码（含 `seed/rt/runtime_c.txt` 运行时模板） | `cc` / `clang` | 否，使用者自备 |
| Rust | `.rs` 源码 | `rustc` | 否，使用者自备 |
| LLVM IR | `.ll` 文本 | `llc` | 否，使用者自备 |

**因此构建产物中会出现 `.c` 中间文件，这是 v3 的预期行为，不是违规。** 仍然成立的约束只有一条：本仓库不自带、不分发 `libLLVM`、`libpython`、`libnode` 等第三方运行时库；下游工具链一律由使用者自行安装。

### 2.1 当前实现状态（截至本版）

| 层 | 状态 |
| --- | --- |
| ① 词法 | 已实现（`seed/lex`，1131 行） |
| ② 语法 | 已实现（`seed/parse`，2444 行），语法层 75/75 |
| ③ 名字解析 | 已实现（`seed/check/names.go`，450 行） |
| ④ 类型检查 | 已实现（`seed/check/types.go`，595 行）+ ARC 分析 |
| ⑤ 单态化 | 部分（泛型在 `check` 层实例化，未独立成遍） |
| ⑥ 降级到 `.sir` | 已实现（`seed/lower`，837 行） |
| ⑦ 四发射器 | Go 与 LLVM IR 已通；C 与 Rust 渲染器已写但未接入 `build`（`seed/emit`，3161 行） |
| ⑧ 目标编译 | `build` 调用下游工具链产出可执行文件 |

## 三、构建期工具链

| 工具 | 版本约束 | 是否随本项目分发 | 许可证 | 说明 |
| --- | --- | --- | --- | --- |
| Go 工具链 | `>=1.23` | 否 | BSD-3-Clause | 用于构建种子编译器。种子编译器在自举完成后整体删除，届时 Go 工具链不再是构建依赖。 |

Go 工具链由使用者自行安装，不随本项目分发，其许可证不构成本项目的分发义务。

## 四、链接期组件

Serica 当前不自行完成机器码生成，最终产物由下游工具链（`go` / `cc` / `rustc` / `llc`）产出并链接。这些工具均不随本项目分发，不构成本项目的分发义务。

| 平台 | 下游工具 | 是否随本项目分发 |
| --- | --- | --- |
| macOS | `cc`、`rustc`、`go`、`llc` | 否，使用者自备 |
| Linux | `cc`、`rustc`、`go`、`llc` | 否，使用者自备 |
| Windows | MSVC `cl`、`rustc`、`go`、`llc` | 否，使用者自备 |

## 五、文档中引用的第三方名称

规格文档与首页为说明设计差异，提及了若干第三方语言与项目的名称，包括但不限于：C、C++、Rust、Go、Zig、Python、JavaScript、易语言、文言语（wenyan-lang）、段言（duan）、LLVM、WebAssembly。

上述名称仅用于对比说明。本仓库不包含这些项目的任何源代码、二进制文件、文档内容或其衍生作品。相关名称与商标归各自所有者。

## 六、字体与图像素材

本仓库不含图像与字体文件。首页徽章由 shields.io 动态生成，不存储在本仓库内，其可用性由该服务提供方负责。

---

## English Summary

Apart from the third-party toolchains and names listed below, everything in this repository is licensed under the MIT License; the full text is in `LICENSE` at the repository root. The names "Serica" and "行简" are not granted by the code licence.

**Third-party source dependencies: none.** The compiler, runtime, standard library, and toolchain are all original implementations.

**Emission targets and artifact forms (v3).** Since v3, the two v2 red lines "no LLVM dependency" and "must not go through C" are withdrawn (see README §5.1). The current design emits to existing back-ends — Go (`.go`), C (`.c`, using `seed/rt/runtime_c.txt` as the runtime template), Rust (`.rs`), and LLVM IR (`.ll`). **C intermediate files therefore appear in build output by design; that is not a violation.** The remaining constraint is narrower: this repository does not ship or redistribute third-party runtime libraries such as `libLLVM`, `libpython`, or `libnode`; downstream toolchains are installed by the user.

**Build-time toolchain:** the Go toolchain (`>=1.23`, BSD-3-Clause) is required only to build the seed compiler. It is not distributed with this project, and it ceases to be a build dependency once self-hosting is complete and the seed compiler is removed.

**Link-time components:** Serica does not currently generate machine code itself; final artifacts are produced and linked by downstream toolchains (`go` / `cc` / `rustc` / `llc`). None of them is distributed with this project.

**Third-party names in documentation:** names such as C, C++, Rust, Go, Zig, Python, JavaScript, LLVM, and WebAssembly appear in the specification and README solely for design comparison. No source code, binaries, or documentation from those projects are included. All such names and trademarks belong to their respective owners.

**Fonts and images:** this repository contains no image or font assets. README badges are rendered dynamically by shields.io and are not stored in this repository.
