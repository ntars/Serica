# §1.4.1 内置名登记（R-SER-12）

> 内置名表 35 项，每项必须在四个目标上有实现，并由 `scripts/acceptance/builtins.sh` 实测。
> 本文件由脚本核对：名字出现在 `seed/lex/lexer.go` 的内置名表里，且 `builtins.sh` 有对应 `check`。

| # | 内置名 | 类别 | 最小程序（规则段） | 期望输出 | 四目标实现 |
|---|---|---|---|---|---|
| 1 | `绝对值` | 数学 | `甲记为绝对值【0减去5】。 ` | `5` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 2 | `最大值` | 数学 | `甲记为最大值【9、4】。 ` | `9` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 3 | `最小值` | 数学 | `甲记为最小值【9、4】。 ` | `4` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 4 | `平方根` | 数学 | `甲记为平方根【16.0】。 ` | `4` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 5 | `幂` | 数学 | `甲记为幂【2、10】。 ` | `1024` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 6 | `取整` | 数学 | `甲记为取整【3.7】。 ` | `3` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 7 | `寻找子串` | 文本与位模式 | `甲记为寻找子串【「甲乙丙」、「乙」】。 ` | `2` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 8 | `替换子串` | 文本与位模式 | `甲记为替换子串【「甲甲甲」、「甲」、「乙」】。 ` | `3` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 9 | `比较文本` | 文本与位模式 | `甲记为比较文本【「甲」、「乙」】。 乙记为0。 如果甲大于0，乙记为1；否则，乙记为0。 ` | `1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 10 | `位模式` | 文本与位模式 | `甲记为位模式【「FF」】。 ` | `255` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 11 | `十六进制` | 文本与位模式 | `甲记为十六进制【255】。 ` | `2` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 12 | `二进制` | 文本与位模式 | `甲记为二进制【5】。 ` | `3` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 13 | `读取文本` | 系统 | `写入文本【「/tmp/serica_b28.txt」、「甲乙」】。 甲记为读取文本【「/tmp/serica_b28.txt」】。 ` | `2` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 14 | `写入文本` | 系统 | `写入文本【「/tmp/serica_b28b.txt」、「甲」】。 甲记为读取文本【「/tmp/serica_b28b.txt」】。 ` | `1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 15 | `读取参数` | 系统 | `甲记为读取参数【1】。 ` | `0` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 16 | `写入错误` | 系统 | `写入错误【「提示」】。 ` | `1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 17 | `随机整数` | 系统 | `甲记为随机整数【1、10】。 乙记为0。 如果甲不小于1，乙记为1；否则，乙记为0。 ` | `1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 18 | `当前时间` | 系统 | `甲记为当前时间【】。 乙记为0。 如果甲大于1000000000，乙记为1；否则，乙记为0。 ` | `1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 19 | `休眠` | 系统 | `休眠【1】。 ` | `1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 20 | `断言` | 系统 | `断言【真】。 ` | `1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 21 | `终止` | 系统 | `终止【3】。` | `''` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 22 | `排序列表` | 列表 | `原记为列表【3、1、2】。 排记为排序列表【原】。 ` | `1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 23 | `寻找列表` | 列表 | `原记为列表【3、1、2】。 甲记为寻找列表【原、1】。 ` | `2` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 24 | `文本化` | 转换与文本化 | `甲记为文本化【5】。 ` | `5` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 25 | `转换整数` | 转换与文本化 | `甲记为转换整数【「42」】。 ` | `42` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 26 | `转换小数` | 转换与文本化 | `甲记为转换小数【「2.5」】。 乙记为转换整数【甲】。 ` | `2` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 27 | `转换文本` | 转换与文本化 | `甲记为转换文本【12345】。 ` | `5` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 28 | `转换字符` | 转换与文本化 | `甲记为转换字符【65】。 ` | `1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 29 | `读取环境` | 系统 | `甲记为读取环境【「SERICA_NOT_SET_77」】。 ` | `0` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 30 | `启动程序` | 系统 | `句柄记为启动程序【「true」】。 码记为等待程序【句柄】。 ` | `0` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 31 | `等待程序` | 系统 | `码记为等待程序【9999】。 ` | `-1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 32 | `打开连接` | 网络 | `句柄记为打开连接【「127.0.0.1:39499」】。 ` | `-1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 33 | `发送文本` | 网络 | `句柄记为打开连接【「127.0.0.1:39499」】。 码记为发送文本【句柄、「x」】。 ` | `-1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 34 | `接收文本` | 网络 | `句柄记为打开连接【「127.0.0.1:39499」】。 音记为接收文本【句柄】。 ` | `0` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |
| 35 | `关闭连接` | 网络 | `关闭连接【0】。 ` | `1` | runtime_c.txt / go_runtime.go / render_c.go / render_rust.go + emit.go |

## 核对方式

- 名字表来源：`seed/lex/lexer.go` 的 `内置名表`（35 项；29–35 是 T-M8-02 的外围映射（进程/环境/网络），按 §1.21 / R-SER-12 登记）。
- 四目标实测：`bash scripts/acceptance/builtins.sh` → `builtins：140/140 OK`（35 项 × 4 目标）。
- 登记核对：`bash scripts/acceptance/semantics.sh` 同时检查本文件 35 行与名字表一致。
