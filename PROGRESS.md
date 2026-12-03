# PROGRESS — 阶段状态（手册 §0A.3 四段格式）

> 本文件是外部状态，不是对话记忆。所有结论必须能在「证据」段用命令复现。
> 编写规则：`completed` 只写**有命令退出码支撑**的卡；没有证据的一律写进 `open_blockers`。

## 状态

- phase: M8（第四轮：内置补齐 + 标准库补齐 + 类型层收紧）
- completed:
  - T-M0-01 空目录清理（src/、serica 二进制不入库）
  - T-M0-02 Go 骨架 `seed/`（module serica，Go 1.27.4）
  - T-M0-03 命令骨架（lex/check/ast/arc/ir/sir/build/run/test/gate/version…）
  - T-M0-04 五项门禁 `serica gate`
  - **T-M0-05** 验收哈希台账 `acceptance --seal/--verify`（命令已实现；封存待人工确认，见 open_blockers）
  - **T-M0-06** Makefile 对齐 v3（只走 go 工具链，不再引用已删的 `src/main.c`）
  - T-M1-01 词法自检（62 正例 token 化 + 70 反例报错）
  - T-M1-02 段解析 27 分支
  - T-M1-03 16 句式
  - T-M1-04 `ast` 命令
  - **T-M1-05** 词表/符号表计数命令 `words --count`=115、`symbols --count`=13
  - T-M2-01 符号表与作用域
  - T-M2-02 类型系统与约束
  - T-M2-03 泛型单态化
  - T-M2-04 ARC 插入点
  - T-M3-01 Serica AST → `.sir`
  - T-M3-02 `.sir` 可读回（round-trip）
  - T-M3-03 坏 `.sir` 检测（tests/坏sir 5 条）
  - **T-M3-04** 语义层 9 条反例（E5001/E5002/E5003/E5004/E5005 全部落地，语义层已开放）
  - T-M4-01 LLVM IR 发射器
  - T-M4-02 运行时接口
  - T-M4-03 最小程序端到端
  - T-M4-04 `build --target llvm-ir`
  - **T-M4-05** `run` 命令（10 个示例输出与 `.expected` 逐字节一致）
  - T-M5-01 Rust 后端
  - T-M5-02 C 后端
  - T-M5-03 Go 后端
  - T-M6-01 ARC 运行时（GC 等价物）
  - T-M6-02 协程/线程运行时
  - T-M6-03 异常运行时
  - ~~T-M7-01 Python 前端~~（原为占位，第 10 轮真落地，见 completed 末尾）
  - ~~T-M7-02 C 前端~~（第 11 轮真落地，见 completed 末尾）
  - ~~T-M7-03 JS 前端~~（第 10 轮真落地，见 completed 末尾）
  - ~~T-M7-04 Go 前端~~（第 10 轮真落地，见 completed 末尾）
  - **T-M8-00** 跨篇导入与链接（`导入：`/`《篇名》的 名`/导出校验；四目标均可编译跨篇程序）
  - **T-M8-01** 标准库核心类型：`std/` 8 个纯 Serica 模块（数学/文本/列表/核心/字典/集合/迭代器/时间），`tests/标准库/` 9 个用例带 `.expected`
  - **T-M8-02** 外围映射一致性：9 个标准库用例 × 4 目标（llvm-ir/go/c/rust）= 36 次构建+运行，输出与 `.expected` 逐字节一致
  - **T-M8-03** 双 profile（`--profile std` 编译通过；`--profile bare` 退出码 2 + 三行 stderr）
  - **T-M8-04** §1.4.1 内置名表 28 个全部落地四目标（数学 6 / 文本与位模式 6 / 系统 9 / 列表 2 / 转换与文本化 5 已有）；未实现的内置名改为**编译期报错**（R-SER-94 闭环）
  - **T-M8-05** `std/输入输出`、`std/平台`、`std/数组` 三模块落地（数组用列表模拟定长，R-SER-97 声明语言级数组未实现）
  - **T-M8-06** `tests/标准库/` 由 9 个用例扩到 25 个，全部 25 × 4 目标（100 次构建+运行）输出与 `.expected` 逐字节一致
  - **T-M8-07** 类型层收紧：`返回` 结果类型对账（R-SER-93 闭环）、真假参与算术拦截（R-SER-98）
  - **T-M8-08** 三层赋值目标（记录.字段的第N项 记为）打通四目标（R-SER-96 闭环）
  - **T-M8-09** 验收入口脚本化：`scripts/acceptance/{four-targets,examples,all}.sh` + `make stdlib/four-targets/examples/accept`
  - **T-M8-10** `tests/端到端/` 落地 2 个用例（文件读写 + 跨篇导入），四目标 8/8 一致
  - **G-01 定长数组四目标落地（R-SER-108/110/111）**：`数组〈整数〉【90、85、77】`、定量零填充、第 N 项读写、`项数` 常量折叠、作参数（值拷贝）、作返回值；小数元素四目标一致；E4010/E4011/E5009 三条诊断 + 三条反例；`数组_定长原生`=10027034、`数组_传参值语义`=9088、`数组_返回`=789、`数组_小数元素`=9.5
  - **G-05 并行段与 try 四目标一致（R-SER-112）**：并行段明确为按序串行（四目标 200000）；`尝试/收尾` 真正发射 finally，四目标均 32；`并行_串行化`=3
  - **G-04 泛型边界收口（R-SER-113）**：整数实例仍可用（学生成绩四目标 `优`）；非整数实例四目标统一 E4020 编译期拒绝，杜绝 c 静默输出 3 / 另三目标编译失败的组合
  - **判据 9 诊断三行（R-SER-114）**：AST 带位置（15 语句 + 28 段内嵌 `Span`），check 三层报错带行列；
    `diag.ThreeLines` 输出「路径:行:列: 码 消息 / 源码行 / 插入符 / 建议」，73 条反例全过
  - **判据 5 三层 IR 导出（R-SER-115）**：`ir --layer 1` 出 AST、`--layer 2` 出 `.sir`、`--layer 3 --target X` 出目标源码，
    10 个示例 10/10；`--layer 4` 退出 2
  - **判据 1 真覆盖（R-SER-116）**：39 个特性正例此前未登记进 `cases.json`（套件只跑了 23 个），已补登记，
    一致性 164 条 → 通过 163 / 跳过 1 / 失败 0
  - **泛型真单态化 + 文本比较修复（R-SER-145）**：G-04 关闭；`qu_da__Text` 四目标一致，
    文本大小比较在 C/LLVM 改走字典序运行时；一致性 163→165
  - **手册 §3.1 开关落地两个（R-SER-143/144）**：`--检查泄漏` 四目标入口尾部报告
    （`leakcheck.sh` 9/9）、`--无异常` 把抛出降成终止、尝试段只留 body（`noexception.sh` 5/5）
  - **CLI 命令补齐（R-SER-141/142）**：`serica fmt <file> [--check]` 与
    `serica doc <file> [-o out.md]` 从占位变成可用；新增 `seed/format` / `seed/docgen` 两包，
    `fmt.sh` 3/3、`doc.sh` 5/5；枚举/联合成员在 `match` 里不再被误判为可选标签（四目标一致）
  - **发射阶段缺口清零（R-SER-131…140）**：布尔打印与赋值、`不是` 优先级、常数段内联、
    类型别名、`匹配` 骨架恒跳出、枚举与联合表示、可选/成败类型、线程与通道串行化、
    常数名接受词表词、Rust 数组赋值 `env.` 前缀 —— 十个真缺陷修复；
    `docs/manual-gaps.md` §2.1 的 12 个特性文件 × 四目标全部 OK（`全词` 除外，样本自身缺 `段结束。`）
  - **正例四目标扫描（R-SER-126/127/128/129/130）**：多项输出返回类型、`字符【n】` 降成调用、
    真假字面量进 bool、字符码点进文本位（五处）、`取反` 与 `不是` 混用 —— 五个真缺陷修复；
    `go test ./seed/convert/`（C/Go/JS/Python 前端 × 四目标）从全挂到全过
  - **正例四目标扫描（R-SER-122/123/124/125）**：Go 未使用变量、Rust E0507 move、发射器一元运算 panic、
    设定段无长度数组四后端全崩 —— 四个真缺陷修复，新增 `数组_设定无长度.serica`，四目标 148 → 152
  - **G-06 关闭（R-SER-119/120/121）**：字符字面量改码点、多项输出不再丢项、Rust 语句补分号；
    新增 3 条标准库用例，四目标 136 → 148
  - **R-SER-08/12 语义与内置名登记（R-SER-117）**：`spec/semantics/` 28 份规则文件 + `spec/builtins/BUILTINS.md` 28 项
  - **T-M8-15** 内置名逐名实测（R-SER-106）：`scripts/acceptance/builtins.sh` 28 名 × 4 目标 = **112/112 OK**；补 `转换整数/小数/字符`（四目标）、`断言` 的 Bool 转换（go/rust）
  - **T-M8-13** 记录值语义四目标一致（R-SER-95 闭环）：LLVM 在传参与返回处插入 `serica_record_clone`；用例 `记录_值语义`=19、`记录_跨函数字段`=10 钉住（引用语义会得 99 / 15）
  - **T-M8-14** 输出段泛化为任意表达式（R-SER-104）：`输出：甲的值。` 不再静默不输出；rust 记录参数补 `mut`（R-SER-105）
  - **T-M8-12** 类型层再收紧两处：带类型赋值保留声明类型（R-SER-101）、无返回值调用校验形参（R-SER-102）
  - **T-M8-11** 文档对齐：`docs/semantic-gaps.md`（R-SER-07 强制项）、`docs/平台差异.md`、README 状态段与局限表按实测重写、`usage` 校准（未实现的开关明示）
  - **T-M7-01 Python 前端（第 10 轮，真落地）**：`tools/convert_py.py`（标准库 `ast` 做 L1，映射 §8.4 构造表，产物是 `.serica` 源码 + 转换报告）。
    覆盖：赋值/增强赋值、算术（`加上/减去/乘以/除以/取余`，`//`→`取整【a除以b】`、`**`→`幂【a、b】`）、比较、逻辑、`if/elif/else`、
    `while`、`for range`、函数定义与 `return`、`print`（→ 篇级 `输出：` 段的多输出名）、`len`（文本→`字数`、列表→`项数`）、
    `abs/min/max/int/str/float`、列表字面量与下标（`+1` 改写并登记）、`str.find`→`寻找子串`、`str.replace`→`替换子串`、`break/continue/raise`。
    三处硬改写：参数复制成局部副本（Serica 参数不可再赋值，§1.9.2）；无 `else` 的分支补语义等价恒等分支（句式 3 只认守卫句）；
    名字含词表词时退到编号名（§8.5 策略 3）。
    证据：`bash scripts/acceptance/converter.sh` → `converter：3/3 OK`；样例行数 112 / 106 / 128，均 ≥100（§4.8 判据）。
  - **T-M7-04 Go 前端（第 10 轮，真落地）**：`tools/convertgo/main.go`（宿主 `go/parser`+`go/ast` 做 L1，与 Python 前端用 `ast` 同一定位）。
    `main` 体就是规则段；`fmt.Println` 每个实参落成一个篇级输出名；`fmt.Printf` 格式串丢弃、实参逐个输出并登记；
    Go 的整数 `/` 落到 `取整【a除以b】`（Serica 的 `除以` 出小数），`%`→`取余`，`+=`/`++`/`--` 展开成 `记为…加上…`。
    证据：`bash scripts/acceptance/converter-go.sh` → `converter-go：3/3 OK`；
    样例行数 138 / 144 / 136（`tests/转换器/testdata/`），输出与 `go run` 原程序逐字节一致。
  - **`serica run --target` 修好：四目标验收从假通过变成真通过（第 15 轮）**：
    `cmdRun` 原来没有 `--target` 分支，标志与值双双落进「程序参数」，后端永远是默认的
    `llvm-ir`。于是**所有**验收脚本里的「四目标」检查（`rust.sh`/`dart.sh`/`converter*.sh`/
    `builtins.sh`）都是同一个后端跑四遍——R-SER-159 能潜伏就是这个原因。
    修完 `cmdRun` 立刻暴露两个真缺陷并修掉：
    ①**R-SER-164**：三地址层 `case "cast"` 用 `c.类型(v)`（只认变量名，SSA 临时名一律回
    `Int64`）推源类型，导致 `转换〈整数〉【小数式】` 被判同类型、整条 cast 省掉，
    go/c 生成 `var t7 int64 = t6 / 2`（t6 是 float64）。改按实参节点 `c.言类型(n.List[1])`。
    ②R-SER-157 的收尾：`取整【整数】` 直接返回实参（`rt_trunc_i` 只收 f64），
    `文本化【小数式】` 不再错选 `rt_text_from_i64`。
    证据：`bash scripts/acceptance/all.sh` → `acceptance：ALL PASS`（28 步，含 `dart：8/8 OK`、`run-target：5/5 OK`、
    `rust：9/9 OK`、`builtins：140/140 OK`）；`go test -count=1 ./...` → 9 个包全 `ok`。
  - **Dart 前端（第 15 轮，真落地）**：手册 §8.2 的语言优先级最后一级是 **P3「Dart 等小众，最后做」**，
    Rust（P2）落地后这一级成了最后一个未做的前端。本轮补上：
    `seed/convert/dart.go`（自写 Dart 词法 + 语法）+ `seed/convert/dartemit.go`（发射 Serica），
    `serica convert dart <文件>` 可用，`serica convert` 的用法串同步为
    `<python|js|c|go|rust|dart>`。
    覆盖 `void main()`/普通函数/`const`/`final`/`late`、`int`/`double`/`num`/`bool`/`String`/`List<int>`、
    `var` 与显式类型声明、赋值与复合赋值、`if/else if/else`、`while`、`do…while`、
    `for (init; cond; step)`、`for (var x in …)`、`return`/`break`/`continue`、算术与 `~/` 整除、`%`、
    比较、`&& || !`、位运算 `& | ^ << >> ~`、三元 `? :`、函数调用、列表字面量与 `.add()`/`.length`/下标、
    `'…'`/`"…"`/`r'…'` 与 `$名`/`${表达式}` 插值、`0x`/`1_000`/`1.5e3` 字面量、`print`。
    三个落地要点沿用 Rust 那一套（无括号 → 优先级冲突落临时变量；0 基 → 1 基下标补 1；
    函数体不得写篇级名），外加本轮新踩的两个坑：
    ①**Dart 的标识符只能是 ASCII**（`int 阶乘(…)` 直接编译不过），所以样本用英文名，
    中文只在字符串与注释里，转换器按 §8.5 策略 2 转汉字名；
    ②Serica 的 `连接【a、b】` 是二元的，传三个实参只连前两个并静默丢尾巴，
    所以多段插值一律左折叠成嵌套二元式。
    边界（报 `UNSUPPORTED` 带行号）：`class`/`mixin`/`enum`/`extension`/`abstract`、闭包与函数字面量、
    三引号字符串、`substring`/`split`/`trim` 等文本方法、函数内 `print`、分支内嵌控制语句、带参 `main`。
    文档：`docs/converter-dart.md`。
    证据：`bash scripts/acceptance/dart.sh` → `dart：8/8 OK，失败 0`（3 个程序 × 四后端与原 `dart run`
    逐字节一致 + 5 个 UNSUPPORTED 边界）；`go test ./seed/convert/ -run TestDart` → `ok`。
    样本行数 148 / 166 / 181（`tests/转换器/dart/`）。
  - **Dart 前端顺手修掉的三条语言缺陷（第 15 轮）**：
    ①**R-SER-158**：条件句分支里写不了 `追加`/`删除`/`插入`——它们是词表词，`parseSimpleStatement`
    只放行了 `TOK_标识符` 等五种，集合操作落 default 被判「不是简单句」。这与 §1.6 句式 3
    「分支允许调用」直接冲突（列表操作语义上就是调用），已放行。
    ②**R-SER-159**：LLVM 后端把 `band`/`bor`/`bxor` 落到 default 当 `add`——`6按位与3` 得 9。
    go/c/rust 三后端映射表里有这三个名字，所以只有 LLVM 错；而现有「四目标一致」用例里没有按位
    运算样本，**四个后端一起错会被「一致」掩盖**。这暴露的是缺语义基准，不是缺一致检查。
    ③**R-SER-160**：`输出：文本化【甲】连接「尾巴」。` 生成 `define i64` + `ret i8*`——
    规则段结果类型在发射 body 之前就写死了，等到 `return` 才发现值是文本已经晚了；
    改为 `发函数` 开头先扫 `(return X)` 把 `f.结果` 定下来。
  - **Rust 前端（第 14 轮，真落地）**：手册 §8.2 的语言优先级里 Rust 是 **P2（「M7 后」）**，
    此前只有 P0（Python/C）与 P1（JS/Go）四个前端。这一轮补上第五个：
    `seed/convert/rust.go`（自写 Rust 词法 + 语法，不调 `rustc` 做语法分析）+
    `seed/convert/rustemit.go`（发射 Serica），`serica convert rust <文件>` 可用。
    覆盖 `fn`/`const`/`use`/属性、九类整数与 `f32`/`f64`、`let`/赋值/复合赋值/`if-else`/`while`/
    `loop`/`for..in`/`return`/`break`/`continue`、全套算术比较逻辑位运算、`as` 转换、
    `println!`/`print!` 的 `{}` 占位符、`.len()`。
    三个落地要点：①无括号语言（§1.7.3）里凡是 Rust 与 Serica 优先级不一致的子式都先落临时变量；
    ②Rust 0 基 → Serica 1 基（§8.4），下标先落临时再补 1；③§1.20 反例 19 禁止函数体写篇级名，
    所以函数内变量不进「设定：」段、单边 `if` 补「否则」用函数局部布尔占位、函数体内 `println!` 明确划界。
    边界（报 `UNSUPPORTED` 带行号，不静默降级）：`struct`/`enum`/闭包/`if let`/`match`/`Vec`/数组/
    其他宏/函数内打印/分支内嵌条件句。文档：`docs/converter-rust.md`。
    证据：`bash scripts/acceptance/rust.sh` → `rust：8/8 OK，失败 0`（4 个程序 × 四后端与原程序逐字节
    一致 + 4 个 UNSUPPORTED 边界）；`go test ./seed/convert/ -run TestRust` → `ok`。
    样本行数 16 / 127 / 134 / 132（`tests/转换器/rust/`）。
  - **pack 与 lsp（第 13 轮，真落地）**：手册 §7.3 把「包管理器（`pack`）的完整实现」与
    「LSP 的完整实现」排在「M7 之后」，M7 已完成 → 两项兑现。
    `pack`：`seed/packer`（JSON 文本包 `.spkg`，schema `serica-pack/1`，每文件 sha256+字节数），
    `serica pack <目录> [-o 包]` / `--检查`（篡改与路径越界必报，退出 1）/ `--解包 包 目录`；
    文件按路径排序、不写时间戳 → **两次打包逐字节相同**（可复现）。
    `lsp`：`seed/lsp`（stdio + `Content-Length` 帧），支持 initialize / didOpen / didChange /
    didSave / didClose / shutdown / exit，诊断走与 `serica check` 同一条五层管线，
    1 起行列转 LSP 0 起 range。范围明确不含补全（半截代码在零空格词法下不可猜）。
    验收：新增 `scripts/acceptance/tools.sh`（pack 6 项 + lsp 5 项）→ `tools：11/11 OK`。
  - **spec/semantics 扩到 80 条（第 13 轮）**：原 28 条（§1.16 冻结规则）→ 80 条，
    新增 S-029..S-080 一码一条，每条都指向 `tests/一致性/反例/` 里**实测会报该码**的用例。
    `scripts/acceptance/semantics.sh` 改为动态核对（文件数 ≥ 28 且与 README 声明一致、编号连续）。
    31 个暂无声明的码与「试过但被更早诊断拦住」的过程写进 `spec/semantics/README.md`，不拿空壳凑数。
  - **T-M8-02 外围映射之一：进程与环境（第 12 轮，真落地）**：按 §1.21 / R-SER-12
    「内置名表可以增长，不需签字，只需登记并跑一致性套件」，新增三个内置名
    `读取环境`（读环境变量，缺失返回空文本）/ `启动程序`（按空白切分命令与参数，返回句柄）/
    `等待程序`（等句柄，返回退出码；无效句柄 -1）。
    四目标落地点：`seed/rt/runtime_c.txt`（LLVM 后端链接的 C 运行时，popen/pclose）、
    `seed/emit/go_runtime.go`（os/exec + 句柄表）、`seed/emit/render_c.go`、
    `seed/emit/render_rust.go`（Mutex<Vec<Option<Child>>>）+ `emit.go` 的 declare 与内置分发。
    登记与实测：`spec/builtins/BUILTINS.md` 28 → 31 项；`bash scripts/acceptance/builtins.sh`
    → `builtins：124/124 OK`；`semantics` 的登记核对同步改 31。
    用例：`tests/标准库/平台_环境变量.serica`（缺失变量 → 0 字数，位数 64）、
    `tests/标准库/平台_子进程.serica`（`true`→0、`false`→1、坏句柄→-1），
    四目标逐字节一致（`four-targets：160/160 OK`）。全量 `acceptance：ALL PASS`。
  - **T-M8-02 外围映射之二：网络（第 12 轮，真落地）**：再补四个内置名
    `打开连接`（`主机:端口` → 句柄，失败 -1）/ `发送文本`（返回字节数）/
    `接收文本`（读一行、去行尾）/ `关闭连接`。四目标：`runtime_c.txt`（BSD socket +
    getaddrinfo）、`go_runtime.go`（net.Dial + bufio 行缓冲）、`render_c.go`、`render_rust.go`
    （`Mutex<Vec<Option<BufReader<TcpStream>>>>`）。`std/网络.serica` 包装成
    `连到`/`发出`/`收到`/`断开`/`能连`（导出名不能含词表词，`连接`、`地址` 都被占用，
    按 E9xxx 改名为 `连到`、`端点`）。
    验收：新增 `scripts/acceptance/net.sh`（起本机回显服务器，2→3 个用例 × 4 目标）
    → `net：12/12 OK`；`builtins` 31 → 35 项 → `builtins：140/140 OK`。
    **T-M8-02 的六项外围映射（文件/网络/线程/时间/进程/环境变量）至此全部落地。**
  - **T-M7-02 C 前端（第 11 轮，真落地）**：`tools/convert_c.py`（预处理剥离 + 词法 + 递归下降）。
    预处理剥 `#include`、展开对象式 `#define`、丢弃条件编译块；`int*`/`int[]` → 列表、
    `char*` → 文本；`main` 体进规则段且 `return` 丢弃。
    三处 C 特有改写：**无括号规则**（§1.7.3，`a*(n-i)` 拆句成 `中间一记为n减去i`）、
    **整数当条件**（`if(是素数(i))` → `如果X不等于0`）、**布尔 return 折守卫句+常量**。
    证据：`bash scripts/acceptance/converter-c.sh` → `converter-c：3/3 OK`；
    样例行数 270 / 233 / 255（`tests/转换器/testc/`），输出与 `cc -O2` 原程序逐字节一致。
    **M7 四张前端卡至此全部关闭**：`acceptance` 22 步 ALL PASS，四个转换器各 3/3。
  - **T-M7-03 JS 前端（第 10 轮，真落地）**：`tools/convert_js.py`（自写词法 + 递归下降，§8.3「各自前端」）。
    `function main(){…}` 体就是规则段、末尾 `main();` 跳过；`console.log` 每个实参落一个篇级输出名；
    `String(x)`→`文本化【x】`、`Math.floor/abs/max/min/sqrt/pow`→内置名、`.length`→`字数`/`项数`、下标 `+1` 改写并登记。
    **形参类型三源推断**（JS 无注解）：调用点字面量证据 > 形参在体内的用法（`x[i]`→列表、与字符串相邻的 `+`→文本、`if (x)`→真假）> 整数。
    证据：`bash scripts/acceptance/converter-js.sh` → `converter-js：3/3 OK`；
    样例行数 133 / 125 / 131（`tests/转换器/testjs/`），输出与 `node` 原程序逐字节一致。
  - **R-SER-146 跨函数同名不同型误报已修**：`seed/check/types.go` 收集阶段不再把形参写进全局变量表，
    进函数时按 `篇级变量`/`篇级已赋` 快照重建作用域。`go test ./...` 全绿，一致性 165/165（跳过 1）。

- open_blockers:
  - `ACCEPTANCE.sha256` / `ACCEPTANCE.log` 尚未生成：`--seal` 需人工确认（§0A.6），模型不自行封存
  - `err-029`（注释无句号）规格冲突：§1.4.5 与 §1.19 #29 互相矛盾，已有正例依赖「注释不要求句号」→ 交人裁决
  - M9 自举三张卡（T-M9-01..03）手册指定「谁做：人」→ 不计入模型完成项
  - M7 四张前端卡（Python / C / JS / Go）已全部关闭；剩余未做项见下方「下一步优先级」
  - ~~`std` 网络/进程模块缺宿主内置名~~（第 12 轮：按 §1.21「内置名表可以增长，不需签字」加了 `读取环境`/`启动程序`/`等待程序`，表 28 → 31；网络仍未做）
  - `正例/全词.serica` 第 87 行 `循环：` 缺 `段结束。`，样本自身不可执行（与编译器无关，见 R-SER-139）
  - LLVM 后端记录**存储**仍在 GC 堆（语义已按值，四目标一致）；§1.10.1 括号里的「栈」未字面遵守，见 `docs/semantic-gaps.md` G-02
- current_card: T-M8-04 / 05 / 06 / 07 / 08 已交证据；T-M8-01 的标准库模块补齐（输入输出/平台/数组）已完成；T-M8-02 的进程与环境两项已完成
- 剩余（未做，不声称）：泛型真单态化（G-04）、并行真并发与 catch 真异常（G-05）、手册 §1.11.1 说线程已删除但正例 32/33 仍用 `线程：`/`创建线程：`（规格冲突，需人裁决）、~~`std` 网络原语~~（第 12 轮已补：`读取环境`/`启动程序`/`等待程序`/`打开连接`/`发送文本`/`接收文本`/`关闭连接`）、`pack`/`lsp`（手册 §7.3：M7 后）、M7 C 前端、`ACCEPTANCE.sha256` 封存（需人签字）
- evidence: 见下方「证据」段（全部为本机实跑）

## 断点

- 上一条命令：`bash scripts/acceptance/all.sh` → 退出 0，关键行 `acceptance：ALL PASS`；18 步：一致性 163/163、标准库 38/38、四目标 152/152 + 8/8、内置 112/112、诊断三行 73/73、三层 IR 10/10、语义 28/28、示例 10/10、格式化器 3/3、文档生成 5/5、检查泄漏 9/9、无异常 5/5（日志 `/tmp/h14.log`）
- 下一条命令：`bash scripts/acceptance/all.sh`（任何改动后先跑这条，再谈其他）
- 未做清单：`docs/manual-gaps.md`（手册逐条对照，含「机器可验但没做」7 项与「交人裁决」6 项）
- 成功判据：11 步全 PASS，台账校验 SKIP（未封存），最后一行 `acceptance：ALL PASS`，退出码 0

## 阻塞

- **台账封存**：`./serica acceptance --seal` 不带 `--确认` 时退出 3 并打印提示；人工核对后执行 `./serica acceptance --seal --确认` 才会写 `ACCEPTANCE.sha256` 与 `ACCEPTANCE.log`。
- **err-029**：规格冲突，用例 `挂起`（计入跳过），不影响其余 124 条。裁决方式见 `TODO.md`。
- **M9**：手册 §4.10 明确「谁做：人」，模型只做 M0–M8。
- **std 网络/进程**：`§1.4.1` 内置名表是封版 28 个，其中没有网络/进程/环境变量原语；扩表属于规格修改，需人签字（`spec/决策/`）。

## 证据

| 命令 | 退出码 | 关键输出（原文） |
|---|---|---|
| `go build ./...` | 0 | （无输出） |
| `go vet ./seed/...` | 0 | （无输出） |
| `go test ./...` | 0 | `ok serica/seed/check` … `ok serica/seed/diag` … `ok serica/seed/emit` … |
| `go run ./seed gate` | 0 | `gate: ALL PASS`（build/vet/test/consistency/version/nowords 六项 PASS） |
| `go run ./seed test tests/一致性/` | 0 | `通过 121 / 运行 121（跳过 1，失败 0）` |
| `go run ./seed test tests/一致性/正例/` | 0 | `通过 62 / 运行 62（跳过 0，失败 0）` |
| `go run ./seed test tests/一致性/反例/` | 0 | `通过 69 / 运行 69（跳过 1，失败 0）` |
| `./serica words --count` | 0 | `115` |
| `./serica symbols --count` | 0 | `13` |
| `./serica words` | 0 | `词表：TOTAL=115 UNIQUE=113 DUP=2`（差异见 ERRORS R-SER-01-01） |
| `./serica run tests/示例/加法.serica` | 0 | `5`（与 `tests/示例/加法.expected` diff 为空） |
| 10 示例批量 `run` + diff | 0 | `FAIL=0`（加法/奇偶/学生成绩/并发计数/找最大/文本处理/斐波那契/栈/温度换算/累加） |
| `./serica build --profile bare` | 2 | `错误：profile 'bare' 在本版未实现。` |
| `./serica build --profile std tests/示例/加法.serica -o /tmp/std_app` | 0 | `/tmp/std_app: 已生成可执行文件` |
| `./serica check /tmp/std/主篇3.serica`（导入《数学》） | 0 | `导入 1 处，语法通过，名字通过，类型通过，语义通过` |
| `./serica build … --target go/c/rust/llvm-ir`（跨篇） | 0 | 四目标全部 `已生成可执行文件` |
| `/tmp/std/主篇三`（跨篇调用 `《数学》的平方【3】`） | 0 | `9` |
| `./serica check /tmp/std/主篇4.serica`（引用未导出名） | 1 | `[E3005] 《数学》的「立方」未在导出段列出，跨篇访问判错（§1.9.4）` |
| `./serica check /tmp/std/主篇5.serica`（未导入） | 1 | `[E3004] 跨篇引用《数学》未在「导入：」段列出（§1.9.3）` |
| `./serica acceptance --verify` | 3 | `未封存：读不到 ACCEPTANCE.sha256` |
| `make build` | 0 | `go build -o ./serica ./seed` |
| `./serica check std/*.serica`（8 个模块） | 0 | 每个模块末段 `语法通过，名字通过，类型通过，语义通过` |
| `./serica run tests/标准库/数学_阶乘.serica` | 0 | `120` |
| `./serica run tests/标准库/数学_最大公约数.serica` | 0 | `6` |
| `./serica run tests/标准库/列表_求和.serica` | 0 | `21` |
| `./serica run tests/标准库/文本_倒排.serica` | 0 | `界世好你` |
| `./serica run tests/标准库/迭代器_遍历.serica` | 0 | `12` |
| `./serica run tests/标准库/字典_放置取出.serica` | 0 | `162` |
| `./serica run tests/标准库/集合_并集.serica` | 0 | `310` |
| `./serica run tests/标准库/时间_时分秒.serica` | 0 | `01:02:05` |
| 9 用例 × 4 目标 build+run+diff | 0 | `36/36 OK`（每项形如 `字典_放置取出/rust OK [162]`） |
| `go run ./seed test tests/标准库/` | 0 | `通过 9 / 运行 9（跳过 0，失败 0）` |
| `./serica run tests/标准库/核心_区间.serica` | 0 | `610` |
| `./serica build /tmp/proto.serica` 后运行 | 0 | `0`（记录+列表+函数局部变量端到端） |
| `./serica run /tmp/abs.serica`（`绝对值【0减去5】`） | 0 | `5`（修 R-SER-94 前为 `0`） |
| `./serica run /tmp/sq.serica`（`平方根【16.0】`） | 0 | `4` |
| `./serica run /tmp/trunc.serica`（取整 3.7 与 -3.7） | 0 | `27` |
| `./serica run tests/标准库/数学内置_整数.serica` | 0 | `7091324` |
| `./serica run tests/标准库/文本内置_寻找.serica` | 0 | `30` |
| `./serica run tests/标准库/文本内置_替换.serica` | 0 | `再见世界再见` |
| `./serica run tests/标准库/文本内置_位模式.serica` | 0 | `255` |
| `./serica run tests/标准库/文本内置_十六进制.serica` | 0 | `FF` |
| `./serica run tests/标准库/文本内置_二进制.serica` | 0 | `101` |
| `./serica run tests/标准库/文本内置_比较.serica` | 0 | `1`（UTF-8 字节序：`乙` < `甲`） |
| `./serica run tests/标准库/列表内置_排序.serica` | 0 | `132` |
| `./serica run tests/标准库/输入输出_写读.serica` | 0 | `3` |
| `./serica run tests/标准库/输入输出_取行.serica` | 0 | `322` |
| `./serica run tests/标准库/平台_路径.serica` | 0 | `74` |
| `./serica run tests/标准库/数组_定长读写.serica` | 0 | `45408` |
| `./serica run tests/标准库/系统内置_随机.serica` | 0 | `60` |
| `./serica run tests/标准库/系统内置_时间.serica` | 0 | `1` |
| `./serica run tests/标准库/系统内置_断言.serica` | 0 | `3` |
| `./serica run tests/标准库/记录_字段下标写.serica` | 0 | `9` |
| `./serica run /tmp/ex.serica`（`终止【3】`） | 3 | 退出码 3；go/c/rust 目标同样 3 |
| `./serica run /tmp/arg.serica --参数 甲乙丙` | 0 | `3`（`读取参数【1】` 的字符数） |
| 28 用例 × 4 目标 build+run+diff | 0 | `112/112 OK`（格式 `数组_定长读写/rust OK [45408]`） |
| `go run ./seed test tests/标准库/` | 0 | `通过 28 / 运行 28（跳过 0，失败 0）` |
| `./serica check /tmp/t.serica`（`真加上1`） | 1 | `[E9xxx] 运算「加上/减去/乘以」不接受真假操作数：先显式分支成整数（§1.8）` |
| `./serica check /tmp/t2.serica`（返回文本而声明整数） | 1 | `[E4010] 返回类型不符：「甲」声明结果为「整数」，实得「文本」（§1.9）` |
| `bash scripts/acceptance/four-targets.sh` | 0 | `four-targets：112/112 OK，失败 0` |
| `SERICA_CASES_DIR=tests/端到端 bash scripts/acceptance/four-targets.sh` | 0 | `four-targets：8/8 OK，失败 0` |
| `bash scripts/acceptance/examples.sh` | 0 | `examples：10/10 OK，失败 0` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS`（10 步：build/vet/test/gate/一致性/标准库/四目标/端到端/示例 PASS，台账校验 SKIP） |
| `./serica run tests/端到端/文件报表.serica` | 0 | `322` |
| `./serica run tests/端到端/跨篇数学.serica` | 0 | `2` |
| `./serica build tests/示例/加法.serica`（省略 `-o`） | 0 | `bin/加法: 已生成可执行文件`，`./bin/加法` → `5` |
| `./serica help` | 0 | usage 现在分「已实现的开关」与「手册 §3.1 规定但本版未实现」两段 |
| `./serica check /tmp/g3.serica`（`乙〈整数〉记为真`） | 1 | `[E4010] 类型不符：「乙」声明为「整数」，右值是「真假」（§1.8）` |
| `./serica check /tmp/b2.serica`（`甲【真】`，形参整数） | 1 | `[E4010] 参数类型不符：「甲」第 1 个参数声明为「整数」，实得「真假」（§1.8）` |
| `./serica run tests/标准库/类型_带类型赋值.serica` | 0 | `9` |
| `./serica run tests/标准库/记录_值语义.serica` | 0 | `19`（值语义；引用语义会得 `99`），四目标一致 |
| `./serica run tests/标准库/记录_跨函数字段.serica` | 0 | `10`（值语义；引用语义会得 `15`），四目标一致 |
| `./serica ir /tmp/val3.serica`（修前/修后） | 0 | 修前 `(result Unit)` 且 body 无 `return`；修后 `(result Int64)` + `(return (field yuan zhi))` |
| `./serica build /tmp/val3.serica --target {llvm-ir,go,c,rust}` + 运行 | 0 | 四个目标各输出 `1` |
| `bash scripts/acceptance/builtins.sh` | 0 | `builtins：140/140 OK，失败 0（内置名 35 项 × 4 目标）` |
| `./serica build /tmp/b28/a.serica --target {go,c,rust}` + 运行（`转换整数【「42」】`） | 0 | 三个目标各输出 `42` |
| `./serica build /tmp/b28/b.serica`（`平方根【16.0】`→`转换整数`） | 0 | 四目标各输出 `4` |
| `./serica build /tmp/b28/c.serica`（`断言【真】`） | 0 | 四目标各输出 `1`（go/rust 修前是 `cannot use 1 as bool`） |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS`（11 步，新增「内置覆盖」） |
| `./serica build tests/标准库/数组_定长原生.serica --target {llvm-ir,go,c,rust}` + 运行 | 0 | 四目标各 `10027034` |
| `./serica build tests/标准库/数组_传参值语义.serica --target {llvm-ir,go,c,rust}` + 运行 | 0 | 四目标各 `9088`（函数内改首项为 88，调用方仍是 90 → 值拷贝） |
| `./serica build tests/标准库/数组_返回.serica --target {llvm-ir,go,c,rust}` + 运行 | 0 | 四目标各 `789` |
| `./serica build tests/标准库/数组_小数元素.serica --target {llvm-ir,go,c,rust}` + 运行 | 0 | 四目标各 `9.5` |
| `./serica check tests/一致性/反例/{73_数组下标越界,74_定长数组无长度,75_定长数组运行期长度}.serica` | 1 | 依次 `[E5009]` / `[E4010]` / `[E4011]` |
| `go run ./seed test tests/标准库/` | 0 | `通过 32 / 运行 32（跳过 0，失败 0）` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS`（11 步；一致性 124 / 标准库 32 / 四目标 128 / 内置 112 / 示例 10） |
| `./serica build tests/标准库/{尝试收尾,并行_串行化}.serica --target {llvm-ir,go,c,rust}` + 运行 | 0 | 四目标各 `32` / `3` |
| `./serica build tests/示例/并发计数.serica --target {llvm-ir,go,c,rust}` + 运行 | 0 | 四目标各 `200000` |
| `./serica build /tmp/g04/fbig.serica`（`取大【2．5、3．5】`）`--target {llvm-ir,go,c,rust}` | 2 | 四目标各 `E4020 … 的实参是「Float64」，本版只接受整数` |
| `./serica build tests/示例/学生成绩.serica --target {llvm-ir,go,c,rust}` + 运行 | 0 | 四目标各 `优`（整数泛型实例不受影响） |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS`（11 步；一致性 124 / 标准库 34 / 四目标 136 / 内置 112 / 示例 10） |
| `bash scripts/acceptance/diagnostics.sh` | 0 | `diagnostics：73/73 OK，失败 0（首行格式坏 0 / 显示段坏 0 / 建议坏 0）` |
| `bash scripts/acceptance/layers.sh` | 0 | `layers：10/10 OK，失败 0` |
| `go run ./seed test tests/一致性/` | 0 | `通过 163 / 运行 163（跳过 1，失败 0）` |
| `./serica ir tests/示例/学生成绩.serica --layer 4` | 2 | `第 4 层不存在：三层 IR 只有 1（AST）/2（.sir）/3（目标源码）` |
| `go test ./seed/rt/ -run '百万协程|GC压力'` | 0 | `--- PASS: Test百万协程`、`--- PASS: TestGC压力` |
| `./serica build tests/示例/学生成绩.serica --profile bare` | 2 | `错误：profile \`bare\` 在本版未实现。` |
| `bash scripts/acceptance/semantics.sh` | 0 | `semantics：28/28 OK，失败 0（… / 内置名 35 项）` |
| `go run ./seed test tests/一致性/` | 0 | `通过 163 / 运行 163（跳过 1，失败 0）`（39 个漏登记正例已补） |
| `./serica run /tmp/dt/e2.serica`（同函数 `尝试/抛出/出错/收尾`）`--target {llvm-ir,go,c,rust}` | 0 | 四目标各 `出错啦\|5`（捕获 + 收尾 + 后续都执行） |
| `./serica run /tmp/dt/e3.serica`（被调函数抛出、上层捕获）`--target {llvm-ir,go,c,rust}` | 0 | 四目标各 `不能为负` |
| `./serica run /tmp/dt/e4.serica`（抛出后本层剩余语句必须短路）`--target {llvm-ir,go,c,rust}` | 0 | 四目标各 `0`（`标记记为1` 未执行） |
| `./serica run /tmp/dt/e5.serica`（无人接住） | 1 | stderr `运行时错误：没人接`，stdout 空 |
| `SERICA_CASES_DIR=tests/标准库 bash scripts/acceptance/four-targets.sh` | 0 | `抛出捕获/{llvm-ir,go,c,rust} OK [不能为负收尾]` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS`（28 步） |
| `go test -count=1 ./...` | 0 | 9 个包全 `ok` |
| `./serica run /tmp/dt/e2.serica --无异常 --target {llvm-ir,go,c,rust}` | 2 | 四目标各 `运行时错误：出错啦`（降级为终止，exit 2） |
| `bash scripts/acceptance/all.sh` + `./serica gate` | 0 | `acceptance：ALL PASS`（28 步）/ `gate: ALL PASS` |
| `bash scripts/acceptance/diagnostics.sh` | 0 | `diagnostics：86/86 OK，失败 0`（反例 73 → 86，覆盖码 53 → 65） |
| `./serica check tests/一致性/反例/112_参数非标识符.serica` | 1 | `E2038 参数须以标识符开头`（修前是兜底码 `E9xxx`） |
| 码表逐条比对（`seed/diag/diag.go` 98 条前缀 × `seed/**/*.go`） | 0 | 8 条前缀从不被使用 → 标注 `// 预留`；`E4020` 过期文案删除 |
| `./serica test tests/一致性/` | 0 | `通过 176 / 运行 176（跳过 1，失败 0）`（cases.json 登记 12 条新反例，total 165 → 177） |
| `./serica check tests/一致性/反例/113_并行段超上限.serica` | 1 | `E2006 并行段条目超过上限：段内 17 条，上限 16 条`（E2006 从预留转实现，§1.6.5） |
| `./serica build /tmp/睡.serica --target go` + `time` | 0 | `0.708s`（两个 400ms 休眠任务真并行） |
| `./serica build /tmp/睡.serica --target llvm-ir` + `time` | 0 | `1.084s`（串行，作对照） |
| `./serica run tests/示例/并发计数.serica --target {llvm-ir,go,c,rust}` | 0 | 四目标各 `200000`（修前 Go 是 `104254`，R-SER-170） |
| `./serica ir tests/标准库/并行_串行化.serica --layer 3 --target go` | 0 | 生成 `wg1 := make(chan struct{}, 2)` + 两个 `go func()` + `for i := 0; i < 2; i++ { <-wg1 }` |
| `bash scripts/acceptance/all.sh` + `go test -count=1 ./...` | 0 | `acceptance：ALL PASS` / 9 包全 `ok` |
| `./serica ir /tmp/锁2.serica --layer 3 --target go` | 0 | 生成 `var ( mu_u4e92u65a5 sync.Mutex )` + `.Lock()` / `.Unlock()`（修前是空实现，R-SER-171） |
| `./serica check tests/一致性/反例/11{4,5,6}_*.serica` | 1 | 三种锁错误各报 `E2039`（本层未解锁 / 提前返回未解锁 / 解锁未加锁） |
| `bash scripts/acceptance/diagq.sh` | 0 | `diagq：91/91 OK，失败 0`（115 号反例修掉重码） |
| `./serica test tests/一致性/` | 0 | `通过 180 / 运行 180（跳过 1，失败 0）` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `./serica build /tmp/睡.serica --target c` + `time` | 0 | `0.674s`（两个 400ms 任务 pthread 真并行，对照 llvm-ir `0.815s`） |
| `./serica run tests/示例/并发计数.serica --target c` | 0 | `200000`（真并行下 `__atomic_fetch_add` 仍正确） |
| `./serica run /tmp/并行抛.serica --target {llvm-ir,go,c,rust}` | 0 | 四目标各 `7`（任务内抛出被外层 `尝试` 接住） |
| `bash scripts/acceptance/all.sh` + `go test -count=1 ./...` | 0 | `acceptance：ALL PASS` / 9 包全 `ok` |
| `clang /tmp/mini3.ll`（declare void @f() + define void @f()） | 1 | `error: invalid redefinition of function 'f'`（llvm-ir 并行做不成的根因，R-SER-173） |
| `bash scripts/acceptance/all.sh` + `go vet ./seed/...` | 0 | `acceptance：ALL PASS`（撤死代码后 vet 通过） |
| `./serica run tests/标准库/位运算_基本.serica --target {llvm-ir,go,c,rust}` | 0 | 四目标各 `60`（六种位运算全覆盖，新增用例） |
| `./serica words` | 0 | `TOTAL=115 UNIQUE=113 DUP=2` + 去重口径说明（手册正文写 112，按其表应为 113） |
| `bash scripts/acceptance/four-targets.sh` | 0 | `four-targets：168/168 OK，失败 0`（用例数 164 → 168） |
| `./serica run /tmp/t4.serica --target go`（文本取下标） | 1 | `E2040 文本不能取下标`（修前是 Go 后端编译崩溃，R-SER-175） |
| `./serica run /tmp/t5.serica --target go`（`文的项数`） | 0 | `3` —— 自举 lexer 需要的长度能力可用 |
| `./serica version --check` / `./serica symbols --count` | 0 | `version: 0.0.1 一致` / `13`（手册 §0.5 判据 12、4） |
| `bash scripts/acceptance/diagnostics.sh` | 0 | `91/91 OK`（新增反例 117） |
| `bash scripts/acceptance/selfhost.sh` | 0 | `selfhost: 4/4 OK — lexer parses itself: bits 15 x 100 + periods 19 = 1519`（M9 判据 11 最小闭环） |
| `./serica run tests/自举/词法.serica --target {llvm-ir,go,c,rust}` | 0 | 四目标各 `1519`（逐字符 `截取` + `寻找子串` 词表匹配，扫自己的源文件） |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS`（新增「自举词法」步，共 29 步） |
| `bash scripts/acceptance/selfhost.sh` | 0 | `3/3 OK`：扫自己 `335527`、`位运算_基本` `199114`、`抛出捕获` `252315`，全部与 grep/wc 独立核对一致（参数化后能扫任意源文件） |
| `bash scripts/acceptance/selfhost.sh` | 0 | `3/3 OK`（词法）+ `4 目标 × 3 文件 OK`（定位：第一处「：」的行:列） |
| `./serica run tests/自举/定位.serica --target {llvm-ir,go,c,rust}` | 0 | 四目标各 `303`（修复 C 后，修前 C 为 `999999`） |
| `/tmp/lexc tests/自举/词法.serica`（C 目标） | 0 | `335527`（修 `int main(void)` 前是 `0`，R-SER-178） |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `./serica run tests/标准库/文本内置_截取越界.serica --target {llvm-ir,go,c,rust}` | 0 | 四目标各 `2`（钉住「越界截断」语义，修前 go 报「截取越界」panic） |
| `./serica run tests/标准库/系统内置_参数.serica --target {llvm-ir,go,c,rust}` | 0 | 四目标各 `1`（`读取参数【0】` 通道四后端都通） |
| `bash scripts/acceptance/selfhost.sh` | 0 | 三档全绿：词法 `3/3`、定位 `4×3`、诊断 `4×3` |
| `./serica run tests/标准库/锁_基本.serica --target {llvm-ir,go,c,rust}` | 0 | 四目标各 `1`（C 的加锁从空实现改为真 pthread_mutex，R-SER-181） |
| `bash scripts/acceptance/four-targets.sh` | 0 | `four-targets：180/180 OK，失败 0`（176 → 180） |
| `/tmp/zz_{go,rust,c,llvm-ir}`（两个 1s 休眠的并行段） | 0 | `go 1.31s`、`rust 1.30s`、`c 1.29s`、`llvm-ir 2.31s` —— Rust 首次真并发（R-SER-182） |
| `./serica run tests/示例/并发计数.serica --target rust` | 0 | `200000`（100000 × 2 原子加，串行也会对，配合上面的计时才是并发证据） |
| `bash scripts/acceptance/four-targets.sh` | 0 | `180/180 OK`（修 SendPtr 前 143/180） |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `go test -count=1 ./...` | 0 | 9 包全 `ok` |
| `./serica run tests/标准库/锁_基本.serica --target rust` | 0 | `1`（`static MU_0: AtomicBool` + CAS 自旋，R-SER-183） |
| `./serica ir tests/标准库/锁_基本.serica --layer 3 --target rust` | 0 | 364 行发 `static MU_0`、373 行发 `compare_exchange` 自旋、376 行发 `store(false, Release)` |
| `bash scripts/acceptance/selfhost.sh` | 0 | 四档全绿：词法 `3/3`、定位 `4×3`、诊断 `4×3`、**分词 `4×3`** |
| `/tmp/fc tests/自举/分词.serica`（go 目标） | 0 | `402` —— 113 个词表词在文件里的匹配总数，与 python 独立算的 `402` 一致 |
| `./serica build tests/自举/分词.serica --target {llvm-ir,go,c,rust}` | 0 | 四目标各 `402` |
| `/tmp/cl tests/自举/分类.serica`（go 目标） | 0 | `310377` = 段标签词 31 × 10000 + 其余 377，与 python 独立核对一致 |
| `./serica build tests/自举/分类.serica --target {llvm-ir,go,c,rust}` | 0 | 四目标各 `310377` |
| `bash scripts/acceptance/selfhost.sh` | 0 | 五档全绿（词法 `3/3`、定位/诊断/分词/分类 各 `4×3`） |
| `./serica ir tests/示例/并发计数.serica --layer 3 --target llvm-ir \| grep -c '^define'` | 0 | `3` 个 define，顺序 `lei_jia`(74) → `rule`(98) → `main`(109)，无 declare（R-SER-186） |
| `clang m2.ll`（`f`→`g`→`main` 三层定义，无声明） | 0 | 编译通过并运行 —— 证明并行环可靠定义顺序解开 |
| `bash scripts/acceptance/four-targets.sh` | 0 | `180/180 OK`（顺序改造后不变） |
| `/tmp/zz_new`（llvm-ir 目标的两个 1s 休眠并行段） | 0 | `1.30s`（修前串行 2.31s）—— llvm-ir 首次真并发（R-SER-187） |
| `./serica run tests/示例/并发计数.serica --target {go,c,rust,llvm-ir}` | 0 | 四目标各 `200000` |
| `bash scripts/acceptance/four-targets.sh` | 0 | `180/180 OK` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `./serica ir tests/示例/并发计数.serica --layer 3 --target llvm-ir \| grep atomicrmw` | 0 | `%a6 = atomicrmw add i64* @g_ji_shu, i64 1 seq_cst`（此前是 load/add/store 三条，R-SER-188） |
| `/tmp/pr17/cc`（llvm-ir 并发计数，连跑三轮） | 0 | `200000` / `200000` / `200000` |
| `./serica ir tests/标准库/锁_基本.serica --layer 3 --target llvm-ir` | 0 | 70 行 `@g_mu_0 = global i64 0`、72 行 `define void @serica_lock`、93/97 行两个 call（R-SER-189） |
| `./serica run tests/标准库/锁_基本.serica --target {llvm-ir,go,c,rust}` | 0 | 四目标各 `1` |
| `bash scripts/acceptance/four-targets.sh` | 0 | `180/180 OK` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `go run ./seed check /tmp/neg/{a,b,c}.serica` | 0 | 三码各自命中：`E2040 文本不能取下标`、`E2038 参数须以标识符开头`、`E2039 加锁后未解锁` |
| `go run ./seed test tests/一致性/` | 0 | `套件 182 条目（词法 12，语法 127，名字 10，类型 20，语义 13）`，`通过 181 / 运行 181（跳过 1，失败 0）` |
| `bash scripts/acceptance/semantics.sh` | 0 | `semantics：84/84 OK，失败 0`（补 S-082/083/084 前是 81 份、失效） |
| 覆盖率核对（85 码 vs 84 规则文件） | 0 | `未覆盖: 无` —— 诊断码 100% 有规则与反例 |
| `./serica run tests/标准库/数组_字符元素.serica --target {go,c,rust,llvm-ir}` | 0 | 四目标各 `20013 25991`（TODO 原记「llvm 输出 0、c/rust 编译失败」，已过时） |
| `bash scripts/acceptance/four-targets.sh 数组_字符元素 数组_文本元素` | 0 | `8/8 OK` |
| `./serica run /tmp/cp.serica --target go`（`字符【5000000000】`） | 0 | `5000000000` —— 超 u32 不报错，规格空白（R-SER-190） |
| `grep -n '内置名' seed/lex/lexer.go` | 0 | 311 行 `var 内置名表 = []string{` —— 硬编码，非手册 §1.21 规则 1 说的「从 `导出：` 段自动收集」 |
| `bash scripts/acceptance/builtins.sh` | 0 | `builtins：140/140 OK`（35 项 × 4 目标），覆盖手册表 28 项且超出 7 项 |
| `ls std/*.serica \| wc -l` | 0 | `12`（手册 §0.x 快照记 8 个，属初始状态非待办） |
| `/tmp/ov.serica`（`9223372036854775807 加上 1`）× 四目标 | 1/1/0/0 | go `untyped int constant ... overflows` 编译失败；rust `this arithmetic operation will overflow` 编译失败；c/llvm-ir 回绕 `-9223372036854775808`（R-SER-191） |
| `bash scripts/acceptance/four-targets.sh`（回滚后） | 0 | `180/180 OK`，仓库恢复可用 |
| `/tmp/ov2.serica`（溢出）go / rust | 1 / 1 | 均 `运行时错误：整数溢出`（R-SER-191 部分完成，2/4） |
| `bash scripts/acceptance/four-targets.sh` | 0 | `180/180 OK`（修掉 C 的 29 个 BUILD_FAIL 后） |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `go test -count=1 ./...` | 0 | FAIL 数 0 |
| `/tmp/ov2.serica --target c` | 1 | `运行时错误：整数溢出`（R-SER-191 3/4） |
| `bash scripts/acceptance/four-targets.sh` | 0 | `180/180 OK` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `/tmp/ov2.serica`（溢出）× 四目标 | 1/1/1/1 | go/rust/c/llvm-ir 均 `运行时错误：整数溢出`（R-SER-192，4/4 完成） |
| `go run ./seed test tests/一致性/` | 0 | `total 184`，`通过 183 / 运行 183（跳过 1，失败 0）`（登记 95/96 两条真反例后） |
| `bash scripts/acceptance/four-targets.sh` | 0 | `180/180 OK` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `bash scripts/acceptance/runtime-errors.sh`（新建） | 0 | `runtime-errors：4/4 OK，失败 0`（整数溢出 × 四目标；R-SER-193） |
| `./serica run tests/运行期/整数溢出.serica --target llvm-ir` | 1 | stderr `运行时错误：整数溢出`，stdout 空 |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS`（含新步骤「运行期错误」） |
| 变量除零探针 × 四目标 | 0/0/… | go panic、c/llvm-ir 乱值 `8497070464`、rust 编译期拦 —— R-SER-194 待修 |
| `bash scripts/acceptance/runtime-errors.sh` | 0 | `runtime-errors：8/8 OK，失败 0`（整数溢出 + 整数除零 × 四目标） |
| `./serica run tests/运行期/整数除零.serica --target {go,c,llvm-ir}` | 1 | 均 `运行时错误：整数除零`；rust build 后运行 rc=1 同消息 |
| `bash scripts/acceptance/four-targets.sh` | 0 | `180/180 OK` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `./serica run /tmp/xs.serica --target {go,c,rust}` | 1 | 编译失败（`rt_len` 收 SList* 收到 SText*）—— R-SER-195 |
| `./serica run /tmp/xs.serica --target llvm-ir` | 0 | 输出 `0`（静默错答案，比编译失败更糟） |
| `./serica run /tmp/xs2.serica --target {go,c,llvm-ir}`（分行写法） | 0 | 均输出 `0` —— 分两行正常，一行写法才炸（R-SER-195 收窄） |
| `bash scripts/acceptance/all.sh`（回滚类型拦截后） | 0 | `acceptance：ALL PASS` |
| `/tmp/xs.serica --target {go,c,llvm-ir}`（一行写法） | 0 | 均输出 `0`（R-SER-195 已修） |
| `bash scripts/acceptance/runtime-errors.sh` | 0 | `runtime-errors：16/16 OK，失败 0`（4 用例 × 4 目标） |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `/tmp/tp.serica`（`替换子串…的项数`/`十六进制…的项数`） | 0 | go/c/llvm-ir 均 `3 2`（R-SER-196 补表验证） |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `/tmp/pr18/c2.serica`（`有值` 当变量名） | 0 | 检查全通过、输出 `1` —— §1.9.6 第 2 条未实现（R-SER-197） |
| `/tmp/pr18/d.serica`（`可选【有值：7】`）× 四目标 | 1/1/1/0 | go/c/rust `ke_xuan` 未定义，llvm-ir 通过（R-SER-198） |
| `./serica check /tmp/pr18/c2.serica`（`有值记为1`） | 0 | `E3006 标识符不得使用内置名「有值」`（R-SER-197 已修） |
| `go run ./seed test tests/一致性/` | 0 | `total 185`，`通过 184 / 运行 184（跳过 1，失败 0）` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `./serica check /tmp/pr18/{e1..e4}.serica` | 0 | 单字名通过（未实现）；`的`/`第`/`数字` 开头被词法挡（E2023）—— R-SER-199 |
| `./serica ir /tmp/pr18/d.serica --target llvm-ir` | 0 | `(call ke_xuan (labeled u6709zhi 7))` —— 可选构造在 lower 层就没生成节点（R-SER-198 补充） |
| `/tmp/pr19/c.serica`（`情形「甲」`）× 四目标 | 1/1/1/0 → 0 | 修复前 go/c/rust 编译失败、llvm-ir 侥幸输出 1；修复后四目标均 `1`（R-SER-200） |
| `/tmp/pr19/b.serica`（缺 `其他`） | 1 | `E2036 匹配段缺少「其他」分支：必须穷尽` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `/tmp/pr19/d.serica`（`情形真`）× 四目标 | 1/0/1/1 | go/rust 编译失败、llvm-ir clang 失败、c 输出 1 —— R-SER-201 待修 |
| `/tmp/pr19/d.serica`（`情形真`）llvm-ir | 0 | 修复 `icmp eq i1` 后输出 `1`（R-SER-201 部分修复） |
| 同上 go/rust | 1 | 仍编译失败（字面量层改法已回滚，见 R-SER-201） |
| `bash scripts/acceptance/all.sh`（回滚后） | 0 | `acceptance：ALL PASS` |
| `/tmp/pr19/d.serica`（`情形真`）× 四目标 | 0 | 全部输出 `1`（R-SER-201 已修） |
| `go run ./seed test tests/一致性/` | 0 | `total 187`，`通过 186 / 运行 186` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `可选【有值：7】` 三目标（第 56 轮最小验证） | 1 | 三后端类型不匹配（`(opt Int64)` vs `(list Int64)`）；改动已全部回滚，见 R-SER-198 |
| `bash scripts/acceptance/all.sh`（回滚后） | 0 | `acceptance：ALL PASS` |
| `/tmp/pr20/a.serica`（并行段两条赋值）× 四目标 | 0 | 均输出 `3` |
| `反例/60_并行段非赋值.serica` | 1 | `E2037 并行段内每条必须是赋值句` —— R-SER-202 已实现（我的探针误判） |
| `反例/16_共享量未加锁.serica` | 1 | `E5004 共享可变状态「计数」未加锁：并行段内有 2 个任务写同一名` —— R-SER-203 已实现 |
| `反例/113_并行段超上限.serica` | 1 | `E2006 …段内 17 条，上限 16 条` —— 与手册 §1.11.3 的「256/警告」冲突（R-SER-204） |
| `/tmp/pr21/b.serica`（函数体内写篇级名） | 1 | `E5005 函数体不得写篇级名「计数」` ✓ |
| `/tmp/pr21/a.serica`（函数体内读篇级可变名） | 0 | 检查全通过 —— 规则 6 的「不读」那半未实现（R-SER-205） |
| `反例/114_纯函数读篇级名.serica` | 1 | `E5006 函数体不得读篇级可变名「计数」`（R-SER-205 已修） |
| `go run ./seed test tests/一致性/` | 0 | `total 188`，`通过 187 / 运行 187` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| `/tmp/pr21/d.serica`（`字符【「中国」】`） | 0 | 检查全通过 —— 手册反例 #60 未实现（R-SER-206） |
| `/tmp/pr21/e.serica`（两个输出段） | 1 | `E2027 输出段必须是最后一段` ✓ |
| `/tmp/pr21/c.serica`（`字〈4E2D〉`） | 1 | `E1009 标识符不得包含 ASCII 字母` ✓ |
| `反例/115_字符多字.serica` | 1 | `E4008 字符字面量必须恰一个标量值`（R-SER-206 已修） |
| `go run ./seed test tests/一致性/` | 0 | `total 189`，`通过 188 / 运行 188` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| 写 `docs/tagged-types-plan.md`（R-SER-198 执行方案） | 0 | 140 行，含四后端表示、五层改动点、五个阶段、六条反例、五个已知陷阱 |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS`（本轮无代码改动） |
| 阶段 A：`反例/116_带标签反例54..59`（6 条） | 1 | E4013×3 / E4012 / E2033 / E2036 全部符合手册 |
| `go run ./seed test tests/一致性/` | 0 | `total 195`，`通过 194 / 运行 194` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| R-SER-198 阶段 B/C：四目标带标签类型 struct 表示 | 0 | 可选有值/无值、成败成功/失败均四目标一致 |
| 规则 9 例外（列全成员省「其他」） | 0 | `check` 通过，四目标输出 7 |
| `go run ./seed test tests/一致性/` | 0 | `通过 195 / 运行 195（跳过 1）` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| 端到端四目标 `可选类型`/`可选无值` | 0 | `8/8 OK` |
| R-SER-198 阶段 D：联合类型四目标 | 0 | 大值 5 / 小值 9，四目标一致 |
| 规则 27：读未激活成员运行时错误 | 0 | 四目标 exit 1 + `联合成员不匹配`；分支内读免检查 |
| `bash scripts/acceptance/runtime-errors.sh` | 0 | `runtime-errors：20/20 OK` |
| `go run ./seed test tests/一致性/` | 0 | `通过 194 / 运行 194（跳过 1）` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| R-SER-198 阶段 E：清理 tag 拼音硬编码 | 0 | lower 统一数字 tag，`acceptance：ALL PASS` |
| §1.11.5 通道接收手册写法 `接收：管道、结果。` | 0 | 四目标 42；反例 41 与正例 33 均保持通过 |
| 段序错误消息 `prevName` 赋值 | 0 | 前一段名正确显示 |
| `four-targets.sh 通道收发` | 0 | `4/4 OK` |
| Rust 转换器 struct→记录 / enum→联合（第 66 轮） | 0 | `rust：10/10 OK`；样例四目标 `7,11,12,1,2` 与 rustc 一致 |
| 通道接收手册写法 `接收：管道、结果。`（第 65 轮） | 0 | 四目标 42；反例 41 / 正例 33 均通过 |
| 联合小数载荷双槽（第 67 轮） | 0 | 四目标 2.5；`SOpt{tag,val,f}` 五层同步 |
| 匹配 fallback 分支丢失修复（第 67 轮） | 0 | 四目标 9；此前 else 体从不发射 |
| 原子表达式返回旧值（第 68 轮） | 0 | 四目标 10/7；并行段内 300 |
| 原子目标类型检查 E4019（第 68 轮） | 0 | §1.11.6 只允许整数/正整数/指针 |
| 通道真语义：容量/阻塞/FIFO/元素类型推断（第 69 轮） | 0 | 四目标 42、20、甲；12/12 |
| 常数名进 SIR 作用域（R-SER-206 补充）：`Check` 预扫 `const` | 0 | 循环条件引用常数不再报「名字未定义」，`t_c2` 四目标 9 |
| §1.6.6 例段断言实现（R-SER-206）：lower `(expect)`/`(output)`、emit 比对 | 0 | `例：甲记为5` 三目标 out=1 exit=1；`例：甲记为1` exit=0 |
| 空列表字面量 / 记录字段空值 / field 声明误提升（R-SER-207） | 0 | §1.17《成绩评定》go 全对；`go test ./seed/emit` 通过 |
| 多项输出换行（R-SER-208）：`printtext` → `rt_print_textln` | 0 | `优秀 / 等级：优秀` 不再粘行 |
| `tests/端到端/并行原子表达式.serica` 例段改 300（合 §1.6.6） | 0 | `four-targets 52/52` |
| 新增 `tests/端到端/例段断言.serica`、`常数用于条件.serica` | 0 | `four-targets 60/60 OK` |
| `go run ./seed test tests/一致性/` | 0 | `通过 199 / 运行 199（跳过 1，失败 0）` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| 记录构造列表字段真 push（R-SER-210） | 0 | §1.17《成绩评定》四目标 `优秀/等级：优秀/满分/等级：满分` |
| LLVM 例段断言（R-SER-209） | 0 | 四目标 out=1 exit=1（期望不符）/ out=1 exit=0（相符） |
| 断言排在打印之后，四目标 stdout 统一 | 0 | 失败路径 stdout 均为程序自身输出 |
| `go test ./seed/emit/` | 0 | ok |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| 除零/溢出改可捕获抛出（R-SER-211） | 0 | 四目标 `尝试` 段接住 8 / 计算失败：整数除零 |
| C/Rust main 末尾补 `rt_err_fatal` 收口 | 0 | `runtime-errors 20/20 OK` |
| 新增 `tests/端到端/尝试捕获.serica` | 0 | `four-targets 64/64 OK` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| 内置调用补 `errcheck`（R-SER-212） | 0 | 四目标 `中间层抛出` 输出 2 / 整数除零 |
| 新增 `tests/端到端/中间层抛出.serica` | 0 | `four-targets 68/68 OK` |
| `go test ./seed/emit/ ./seed/convert/` | 0 | 均 ok |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| Rust 前端 `Vec`/`vec!` 支持（R-SER-213） | 0 | `10_向量字面量.rs` 四目标 108/46 = rustc 基准 |
| `rust.sh` 边界样本去掉 `宏vec` | 0 | `rust：14/14 OK` |
| `bash scripts/acceptance/all.sh` | 0 | `acceptance：ALL PASS` |
| LLVM 调用点短路（R-SER-214）在捕获/任务体/数组零值 | 0 | 四目标 `中间层抛出` 2/整数除零；`all.sh` ALL PASS |
| 定位转换器临时量篇级共享（越界 idx=0 真因） | 0 | `GOOB n=1 idx=0 len=20`，IR 里 `iadd(中,1)` 正确 |
| 证伪「转换器临时量跨函数同名」推断 | 0 | `新临时名` 全局递增 + 去重，名字唯一 |
| 定位可疑点：`for i < n` 发成 `icmp sle`（上界多一轮） | 0 | `dbg.ll:967` |
| `并且`/`或者` 短路求值（R-SER-215） | 0 | `发短路`：br + phi，phi 前驱跟踪 `c.当前` |
| `list_get`/`list_set` 越界抛出启用 | 0 | 四目标 `越界捕获` 1/下标越界；convert 测试 ok |
| 新增 `tests/端到端/越界捕获.serica` | 0 | `four-targets 72/72 OK` |
| 未捕获抛出的调用栈（R-SER-216） | 0 | 四目标 `中间→外层→规则` 链一致 |
| LLVM `ret` 统一走 `发返回` 弹帧 | 0 | 12 个 ret 写入点收敛成 1 个 helper |
| 登记拼音缺字 `外`→`u5916ceng` | 0 | 见 TODO R-SER-217 |
| 试补拼音表 313 字（pypinyin）→ 打穿 JS 转换器 → 回滚 | 0 | `env.u59c6  env.yi` 运算符被吞；回滚后 convert 测试 ok |
| 把拼音缺字标为人工定稿项（R-SER-217） | 0 | TODO 改「人（人工定稿项）」 |
| `Test调用栈打印`（§1.12.1 回归防线） | 0 | 断言退出码 1 + 文本 + 帧顺序；PASS |
| 手册诊断码覆盖审计 | 0 | 手册 16 个 E 码全部实现；`E0412` 是手册示例非要求 |
| 审计 §0.5 判据 1（62 正例） | 0 | `serica test tests/一致性/正例/` → 通过 69 / 运行 69 |
| 审计 §0.5 判据 2（60 反例） | 0 | `serica test tests/一致性/反例/` → 通过 104 / 运行 104（跳过 1） |
| 审计 §0.5 判据 3/4/12 | 0 | `words --count`=115、`symbols --count`=13、`version --check` 一致 |
| 审计 §0.5 判据 5（三层 IR） | 0 | `serica ir --layer 1/2/3` 均 exit 0 |
| 审计 §0.5 判据 10（std/bare） | 0 | `--profile std` exit 0；`--profile bare` exit 2 且打印「本版未实现」 |
| 关闭 R-SER-86 条目 | 0 | `diagq.sh` 已含定点回归，106/106 OK |
| 定长数组变量下标越界抛「数组越界」（R-SER-218） | 0 | four-targets 180/180；三目标 `serica_arr_chk`/`rt_arr_chk` |
| Rust 数组变量下标 `i64`→`usize` | 0 | 经 `rt_arr_chk` 统一转换，BUILD_FAIL 消失 |
| LLVM 定长数组 `zeroinitializer` | 0 | `数组_定长原生` 110739652634 → 10027034 |
| 试给 `let`/`set` 补 errcheck 修 C 的 try → 让 go/rust 变未捕获 → 回退 | 0 | four-targets 保持 180/180 |
| 新增 `tests/待修/`（不参与验收）+ README 说明 | 0 | 端到端 72/72、all.sh ALL PASS |
| 出错体开头清标志（R-SER-219） | 0 | `errcatchclear`；go/rust 从未捕获恢复为捕获 |
| C 的数组长度经 `assign` 传递 | 0 | `fen_shu.d[serica_arr_chk(wei, 3)]` |
| `tests/端到端/数组越界捕获.serica` 四目标一致 | 0 | 均为 `1 / 数组越界`；端到端 76/76 |
| 未捕获数组越界：exit 1 + 错误栈四目标一致 | 0 | 手册 §1.12.1 达标；llvm-ir 额外做到抛出即停 |
| 试无条件 errcheck → four-targets 掉 6 项 + Dart 测试红 → 回退 | 0 | four-targets 180/180、all.sh ALL PASS |
| `arr-get`/`arr-set` 在无 try 时补 errcheck（R-SER-220） | 0 | 未捕获越界的 stdout 从 `90` 变 `0` |
| `渲染.零值` 支持定长数组 | 0 | `数组_返回` 三目标 BUILD_FAIL 消失；four-targets 180/180 |
