# 许可分层（Licensing）

Serica 采用 **Apache-2.0 + MIT 分层** 授权（开发手册 §9.7 / 门禁 G-3）。
一句话：**代码走 Apache-2.0，语言规格与测试走 MIT。**

## 分层表

| 内容 | 路径 | 许可 |
|---|---|---|
| 编译器实现 | `seed/`、`compiler/`、`runtime/`、`std/` | Apache-2.0（见 `LICENSE`） |
| 语言规格与文档 | `spec/`、`docs/`、`README.md`、`README_EN.md`、`开发手册` | MIT（见 `LICENSE-MIT`） |
| 测试用例 | `tests/` | MIT（作为规格的可执行部分） |
| 构建与工具脚本 | `tools/`、`Makefile` | Apache-2.0 |

## 为什么这样分

- **Apache-2.0 覆盖代码**：带显式专利授权与专利报复条款，适合被其他实现引用、链接、二次分发；
  同时也要求保留 `NOTICE` 与修改声明。
- **MIT 覆盖规格与测试**：规格文本和用例需要能被任何人自由摘抄进自己的实现、教材、试卷或
  另一门语言的对照实现，MIT 的最短义务（保留版权声明）比 Apache-2.0 更适合这种"被大量复制引用"
  的用途。测试用例是规格的可执行形式，跟随规格走 MIT。

## 边界情形

1. **用例与实现同仓**：`tests/` 下全部文件按 MIT；从 `tests/` 复制到 `seed/` 的代码片段视为代码，回到 Apache-2.0。
2. **生成的产物**：用 Serica 编译器编译出的程序、IR、目标文件，其许可由使用者自己决定，本项目不主张任何权利（§9.6）。
3. **文档里的代码块**：出现在 `spec/`、`docs/`、README 中的示例代码块随文档走 MIT；被复制进 `seed/` 后随代码走 Apache-2.0。
4. **第三方内容**：`NOTICE` 中列出的第三方组件各自沿用其原许可，本分层不覆盖它们。

## 提交者义务

- 新增文件时按上表选许可头，`tools/` 里的脚本头部写 `SPDX-License-Identifier: Apache-2.0`，
  `spec/`、`docs/` 里的文档写 `SPDX-License-Identifier: MIT`。
- 修改 Apache-2.0 覆盖的文件需在提交信息里体现（Apache-2.0 §4(b) 的修改声明）。
- 不得删除 `LICENSE`、`LICENSE-MIT`、`NOTICE` 三个文件。
