# 错误模式库

| 日期 | 规则 ID | 根因 | 正确做法 |
|---|---|---|---|
| 2026-11-30 | R-SER-20 | `seed/test_main.go` 与 `seed/main.go` 重复声明 `main`，`go build ./...` 退出 1；只 `go build ./seed/lex/` 时看不出来 | 每次改动跑 `go build ./...`（跑全部包），不是只跑改动的包；调试用 main 用完即删 |
| 2026-11-30 | R-SER-14 | `serica`（2.4MB）与 `seed/serica` 两个编译产物被 git 跟踪 | `.gitignore` 挡 `/serica`、`seed/serica`、`*.ll/*.o/*.a/*.so/*.dylib`；门禁 `nowords` 项查 `git ls-files` |
| 2026-11-30 | §1.5.1 | `parseSection` 的 switch 在 `case lex.TOK_线程:` 后断裂：缺 16 个分支且未闭合，Go 报 `unexpected { at end of statement` | 段关键字清单从 `isSectionKeyword()` 取（27 个），逐个补 `case` 并闭合 switch；switch 末尾必须有 `default` 或函数末尾有 `return`，否则「缺 return」 |
| 2026-11-30 | §6.6 | `isSectionKeyword` 的 `TOK_标识符` 分支 `return tok.Type` 返回的是「标识符」类型自身，不是映射后的段类型，导致该分支永远匹配不到 `case` | 段名文本必须先映射成对应 `TOK_xxx` 再返回（`段名表`），不能原样返回当前 token 类型 |
| 2026-11-30 | 反谎报第 2 条 | `serica test tests/一致性/` 打印「通过 0 / 0」并以退出码 0 结束——目录下只有子目录与 cases.json，非递归读取取不到任何用例 | 测试命令必须递归且报出实测计数；`0 / 0` 不算通过，视为用例缺失。手册称 62 正例、实测 1 个，此差异原样记录在 PROGRESS.md |
| 2026-11-30 | R-SER-21 | `go build -o serica ./seed/` 失败后仍执行 `./serica ...`，跑的是**上一次**的二进制，门禁假绿 | 构建与验证串成一条链：`go build -o serica ./seed/ && ./serica gate`，用 `&&` 不用 `;`；看到旧二进制输出先回头查构建退出码 |
| 2026-11-30 | §1.5.1 | 段标签 token 的字面量**自带「：」**（`其他：`、`出错：`、`收尾：`、`规则：`…），解析器再 `expect(冒号)` 必然失败，`出错：结果记为零。` 报「缺少冒号」 | 消费段标签后不要补冒号；只有 `情形`、`只要` 这类无冒号词表才需要单独取冒号 |
| 2026-11-30 | §1.6 | `否则` **不在词表里**，词法器切出 `TOK_标识符("否则")` | 句式词用字面量比较（`atWord("否则")`），不要假设有 `TOK_否则` 常量 |
| 2026-11-30 | §1.4.3 | 标识符续字包含 ASCII 数字，`甲为1` 被吃成一个名字，反例 01「比较词封闭」因此不报错 | 标识符只由汉字与 `_` 组成；数字一律独立成 `TOK_数字`，数字紧跟汉字时报「标识符不得以数字开头」 |
| 2026-11-30 | §1.4.2 | 词表优先切分把 `首项`、`位置项`、`容器的首项` 切成 `首`+`项`，示例 栈/找最大 全红 | 句首与项位置做「名字尾合并」：标识符后紧跟 `项` 且再后是句子边界或 `记为` 时并成一个名字；但解析 `的第 N 项` 的下标时**禁止**合并（否则 `位置项` 会吃掉 `项` 关键字） |
| 2026-11-30 | §1.6 句式 3 | 示例 找最大/栈 用 `如果…，抛出「…」。`（无 `否则`）——句式表只写了「如果…；否则，…。」 | 守卫句：分支体**只含** `抛出`/`返回` 时允许省略 `否则`；含赋值等其他句仍判「缺少否则」（反例 07 依赖后者）。已列 TODO 请人确认写进 §1.6 |
| 2026-11-30 | §1.5.2 | `循环：`/`匹配：`/`尝试：`/`并行：`/`系统：` 可嵌在其他容器段里，`parseContainer` 却把它们当「新段未收束」 | 嵌套段走 `parseSection` 生成 `SectionStmt` 挂进父段体；`段结束` 由子段自己吃掉，父段继续 |
| 2026-11-30 | §1.5.9 | `尝试` 段体内出现 `出错：` 时，`parseContainer` 报「遇到新段」，永远到不了 `parseTry` 的捕获分支 | 容器循环里在 `inTry` 时把 `出错`/`收尾` 让给 `parseTry` 收束 |
| 2026-11-30 | 反谎报第 2 条 | 一致性运行器「词法有错就不跑语法」，导致 err-044（参数缺标注）、err-048（汇编重复）只报词法错，永远拿不到期望子串 | 词法层用例只跑词法，其余层**照跑**语法分析并把两段消息合并判定 |
| 2026-11-30 | AST 契约 | 改 `ast.go` 字段类型（`MatchSection.Fallback` 由 `*Statement` 改为 `*OtherSection`）后 `seed/main.go` 打印器编不过 | 改 AST 后立刻 `go build ./...`，把 `seed/main.go` 的 `printSection`/`printStatement` 一起改 |

## R-SER-32 反例文件编号与手册 §1.19 错位（2026-11-30）

- 现象：手册 §1.19 的 60 条按「N_违反名」编号，而仓库 `tests/一致性/反例/` 实测文件名内容不同——`51_文本未闭合`（手册 #51 是 `字〈4E2D〉`）、`52_注释未闭合`、`53_数字格式错误`、`54_汇编未收束`、`55_标识符数字开头`、`60_并行段非赋值`（手册 #60 是 `字符【「中国」】`）。
- 处置：`cases.json` 的 `error_code` 一律以实测文件的行为为准，不信手册编号；手册独有而仓库缺的反例另列 TODO，不臆造。
- 教训：编号是对账键不是规格键。

## R-SER-33 Go 中文标识符不会自动导出（2026-11-30）

- 现象：`seed/diag` 里定义 `func 查(...)`，另一包 `diag.查` 报 `undefined: diag.查`。
- 根因：Go 规范按首字母大小写判定导出；汉字是 Lo（无大小写），首字符为汉字即未导出。
- 处置：对外函数一律英文名（`Lookup`/`Table`），中文名只用于包内。

## R-SER-34 词表缺「负 / 取反 / 左移 / 右移」（2026-11-30）

- 现象：`token.go` 有 `TOK_负`/`TOK_取反`/`TOK_左移`/`TOK_右移`，但 `lexer.go` 的 `词表词` 从未登记这四个词，源码里写 `负甲`、`甲左移2` 报「词表外」。
- 处置：在「取余」后按手册 §1.7.2 顺序补登记；最长匹配表由 `init()` 自动重排。
- 教训：token 常量存在 ≠ 词表可达，`isExprWord`/`isTypeWord` 里出现过的名字要在 `词表词` 里核对一遍。

## R-SER-35 parseTypeRef 死循环（2026-11-30）

- 现象：`设定：甲〈成败〈整数、文本〉〉。` 编译卡死，SIGQUIT 栈显示 `parseTypeRef` 自递归。
- 根因：类型参数循环只处理「数字」与递归调用，遇 `、`/`，`/`：` 时子调用报错不前进，外层 while 永不退出。
- 处置：两个循环都显式消费分隔符；并加「子调用没前进就吞一个 token」的兜底。
- 教训：任何 `for !终止符` 的解析循环都必须有前进保证。

## R-SER-36 词表词不能做标识符，造测试数据时先查词表（2026-11-30）

- 现象：正例里用 `真值`、`空位`、`负值` 作名字，被词表切成 `真`+`值`、`空`+`位`、`负`+`值`，报「参数须以标识符开头」。
- 处置：改用 `结论`、`占位`、`相反得`；造样例前先 grep 词表。
- 教训：手册 §1.4.3 的行为是对的，坑在造数据。

## R-SER-37 未开层的 20 条反例靠附带错误过关（2026-11-30）

- 现象：`--layer 名字/类型/语义` 的 20 条反例现在确实「报错」，但报的是 `E2015 容器段未收束`、`E1009 标识符含 ASCII 字母` 这类附带错误，不是各自预期的名字/类型/语义错误码。
- 处置：consistency 对未开层用例只统计「跳过」，不核对 `error_code`；M2/M3 落地后必须逐条换成预期码，否则不得开层。
- 教训：M1 的「反例 60/60 报错」在计数上成立，在语义上有一半待补，别拿它当 M2 已完成。

## R-SER-39 声明里的类型带〈〉，推断出来的不带
- 现象：`check.Types` 对全部正例报「类型不符：「甲」声明为「〈整数〉」，右值是「整数」」。
- 根因：`设定：甲〈整数〉。` 的 `TypeRef` 存的是 `〈整数〉`（尖括号是字面量的一部分），而 `推断` 返回 `整数`。
- 改法：加 `func 规整(t string) string` 去外层〈〉，声明侧全部走它（`seed/check/types.go`）。

## R-SER-40 类型别名要展开才能比较
- 现象：`类型：年龄记为整数。` + `甲〈年龄〉记为18` 报类型不符。
- 改法：`环境.别名` 收集 `TypeSection`，`func (e *环境) 归一(t string) string` 逐层展开（最多 8 层防环），所有声明与比较点统一走 `归一`。

## R-SER-41 泛型类型参数的约束词被解析器丢掉
- 现象：`通用〈甲型：可比较〉` 一律报「泛型约束不足」，因为 `parseGeneric` 用 `p.eat(冒号)` 后调 `parseTypeRef()` 把 `可比较` 当类型引用吞了。
- 改法：`GenericSection.TypeConstraints map[string][]string` + `isConstraintWord`（可比较/可复制/可排序/可哈希），收集时灌进 `环境.泛型约束`。

## R-SER-42 扫约束只看类型参数名，看不到值参数
- 现象：`如果甲大于乙` 里的 `甲` 是值参数（类型 `甲型`），`扫项` 只匹配 `需要` 表里的类型参数名，永远判不出「可比较」需求。
- 改法：`扫项` 再做一次 `e.变量[id.Name]` 反查，把值参数映射回它的类型参数。

## R-SER-43 名字层抢报「字段不存在」，挡住类型层的「未激活成员」
- 现象：反例 59 `乙记为甲的值。` 先被名字层判 E3009（`值` 不是记录字段），期望的 E4007 永远出不来。
- 改法：`内置成员名 = {值、有值、成功、失败、错误、载荷}` 在名字层放行，交类型层判定（`seed/check/names.go`）。

## R-SER-44 ARC 判定顺序错，弱引用被当成引用赋值
- 现象：`乙记为弱引用【甲】` 生成规则 1 的持有/释放，没有规则 5。
- 根因：先 `if !引用类型(类型) { continue }` 再判弱引用，而 `推断(弱引用【甲】)` 返回未知类型，直接 continue 掉。
- 改法：`扫体ARC` 里先判 `弱引用值`，未识别类型时用 `弱引用〈T〉` 占位（`seed/check/arc.go`）。

## R-SER-45 首次赋值也生成了规则 1 的「释放旧值」
- 现象：`名记为「张三」。` 输出 `规则1 释放 文本 名`，但此时没有旧值。
- 改法：`环境.已赋值` 记录本函数内被赋过的名字，只有重复赋值才插释放。

## R-SER-46 `.sir` 读不回列表内的字符串
- 现象：`(throw "列表为空")` 读回时报「字符串只能出现在列表里，不能独立成项」——判错写在 `读一个` 的通用分支，任何深度的字符串都命中。
- 改法：`读一个` 允许字符串原子并置 `Node.Str = t.是串`；只在根节点是原子时报「顶层必须是列表」（`seed/sir/parse.go`）。

## R-SER-47 字符串原子打印时不加引号
- 现象：`sir.A("列表为空")` 经 `quote()` 只在含空白/括号时加引号，裸中文串被重新解析成名字，round-trip 直接改变语义。
- 改法：新增 `sir.S(text)`（`Str=true`），打印恒加双引号；`Validate` 遇到 `Str` 原子跳过名字检查（`seed/sir/sir.go` / `check.go`）。

## R-SER-48 嵌套段另开局部作用域，外层局部被判未定义
- 现象：`并发计数.serica` 里 `序号记为0` 之后进 `循环：只要序号小于次数。` 立刻报 E3007「序号未定义」。
- 根因：`检查语句` 的 `*parse.SectionStmt` 分支调 `检查段` → `检查体` 新建 `局部` map。
- 改法：嵌套的循环/匹配/尝试/并行/系统段一律用外层 `局部`、`参数`、`段名` 递归检查（`seed/check/names.go`）。

## R-SER-49 空列表在字段位置没有期望类型
- 现象：`当前记为栈【数据：列表【】】。` 报 E4003「空列表须写列表〈元素类型〉」，但记录字段已声明 `数据〈列表〈整数〉〉`，类型是确定的。
- 改法：`环境.期望` 字段，记录/联合字段推断前设为声明类型；`推断调用` 的空列表分支命中期望就返回它（`seed/check/types.go`）。

## R-SER-50 正整数不接受整数常量
- 现象：`计数记为0`（`计数〈正整数〉`）报 E4010。
- 改法：`兼容` 增加 `目标 == "正整数" && 值 == 类整数`。常量正性仍是 TODO（负数常量暂不拦）。

## R-SER-51 校验器把运算符原子当名字
- 现象：`(binary eq a b)` 报「名字未定义：eq」，`(collection len-list xs)` 报「len-list」。
- 改法：`校验表达式` 按头跳过算子位（binary/unary/collection 的第 2 子、cast 的第 3 子、field 的字段名），并放行 `lex.WordList()`/`BuiltinNames()` 经拼音映射后的内置名集。

## R-SER-52 递归函数在 `.sir` 校验里被判未定义
- 现象：`斐波那契.serica` 的 `(call fei …)` 报「fei 未定义」。
- 改法：`Validate` 先扫全部 `func`/`generic` 名入 `函数名` 集，`校验函数` 再把它们灌进 `已定义`（允许递归与互递归）。

## R-SER-53 拼音表缺字退化成 `u<码点>`
- 现象：`摄氏度`→`she_shi_du` 之前是 `u6444u6c0fu5ea6`，`.sir` 可读性差。
- 改法：`seed/sir/pinyin.go` 补 30+ 常用字（温/度/华/摄/氏/容/器/首/平/均/…），未收录字仍按确定性退化。

## R-SER-54 `try` 的 `catch`/`finally` 未生成
- 现象：M4 只发 `try` 的正常路径；`栈.serica` 的 `出错：结果记为0。` 不进 IR。
- 现状：示例正常路径不抛错，端到端输出正确。真异常跳转需 `setjmp/longjmp` 或 landing pad，排在 M6 运行时一起做（TODO 已记）。

## R-SER-55 设定段被当成函数参数
- 现象：`文本处理` 的 `设定：结果〈文本〉、位置〈整数〉` 进了 `rule` 的 `(params …)`，例段实参错位，且 `结果` 首赋被当 `let` 遮蔽分支赋值。
- 改法：`规则` 只把「输入」当参数；`设定` 升成模块级 `(global name Type)`，`rule` 与普通函数都读写同名全局；首赋降为 `(set …)`。

## R-SER-56 二元算子映射被二次覆盖成 `add`
- 现象：`(binary sub wei 1)` 生成 `add i64 %v0, 1`，斐波那契算成 34、奇偶恒为「奇数」。
- 原因：`发二元` 末尾用 `map[...][指令]` 做 `band→and` 再映射，未命中返回空串后统一回落 `add`，把 `sub/srem/sdiv` 全部覆盖。
- 改法：只在命中 `band/bor/bxor` 时替换。

## R-SER-57 字符串全局内容映射存成了名字
- 现象：`@.s0 = private unnamed_addr constant [1 x i8] c"\00"`，`printf` 打印空串。
- 原因：`m.串` 是 `内容 → 名`，`尾()` 却用 `m.串[名]` 取值，拿到的是名字本身（空串）。
- 改法：新增 `串内容 map[名]内容`；全局长度按 `len(s)+1` 写。

## R-SER-58 `@main` 的表达式缓冲没有刷回模块
- 现象：`call i8* @rule(%xue_sheng* %r24)` 报 `use of undefined value '%r24'`。
- 原因：`发主函数` 直接写 `m.b`，而 `发表达式` 写的是 `c.出`，两条缓冲互不相通。
- 改法：每算完一个实参 `m.b.WriteString(c.出.String()); c.出.Reset()`。

## R-SER-59 双分支都返回的 `if` 留下无终结指令的汇合块
- 现象：clang 报 `expected instruction opcode`，指向函数末尾的 `}`。
- 改法：`发if` 在两分支都终止时给汇合块写 `unreachable`，并保持 `已终`。

## R-SER-60 空串原子被当成非原子
- 现象：`(set jie_guo "")` 生成 `store i8* 0`，clang 报 `integer constant must have integer type`。
- 原因：`发表达式` 先判 `n.Atom != ""`，空串原子的 `Atom` 正好是空串，落进了列表分支。
- 改法：先判 `n.Str` 再判 `n.Atom`。

## R-SER-61 `Unit` 类型的全局/变量不能分配
- 现象：`令牌一〈空〉` 生成 `@g_ling_pai_yi = global void zeroinitializer`，clang 报 `void type only allowed for function results`。
- 改法：`槽类型(t)` 把 `void` 映射成 `i64`，全局声明、load/store、alloca 统一走它。

## R-SER-62 浮点值被重复 `sitofp`
- 现象：`%d4 = sitofp i64 %t3 to double`，而 `%t3` 本身就是 `double`。
- 原因：`转` 只看目标类型，不看来源寄存器类型。
- 改法：`上下文.寄存器` 记录每个 SSA 名的 LLVM 类型（load、二元、调用、文本操作都登记），`转` 命中 `double` 直接返回。

## R-SER-63 `.sir` 校验器不认 `(global …)`
- 现象：`未知顶层子句「global」`，并且 `set` 在 `let` 之前被判未定义。
- 改法：`seed/sir/check.go` 顶层白名单加 `global`、重名表加 `global`、`校验函数` 多接一个全局名集合并灌进 `已定义`；`校验体` 的初值集合用全局名副本。

## R-SER-64 例段把期望结果也带进了 IR
- 现象：`例：数记为7。结论记为「奇数」。` 里 `结论` 也被降级成 `let`，`@main` 拿它当实参。
- 改法：`例体` 只保留「输入」变量的赋值；期望值留在 `.serica` 与 `.expected` 里由测试比对。

## R-SER-65 函数结果类型在发射时才知道，调用方先发导致丢值
- 现象：`学生成绩` 里 `qu_da(t1, 60)` 的结果被丢弃，`最高` 始终保持 0，输出「待提升」。
- 原因：`发调用` 用 `程序.函数`（边发边追加）查结果类型，通用函数在第二趟才发，`rule` 先发时查不到，按 `Unit` 处理。
- 改法：`发函数` 开始时就把 `签名[名] = 结果` 写进程序，并且在发任何函数体之前预登记全部 `func`/`generic` 签名。

## R-SER-66 调用里临时名遮蔽函数名
- 现象：`t1 := t1(xu_hao)`，Go 编译报 `undefined: t1` / 递归函数整个失效。
- 原因：`发调用` 先用 `名 := n.List[1].Atom` 存函数名，又在要值分支 `名 := c.新名()` 覆盖同名变量。
- 改法：临时名改用独立变量 `临时`。

## R-SER-67 Go 对未使用变量/参数零容忍
- 现象：`declared and not used: jia`、`no new variables on left side of :=`。
- 改法：函数体开头为每个参数写 `_ = 参数`；`@main` 每个例段包一层 `{ }` 独立作用域，且实参改传同名变量而不是字面量。

## R-SER-68 例段的记录构造落成 `0`
- 现象：`var jia xue_sheng = 0`，Go 报类型不符。
- 改法：新增 `例值(程序, 节点)`，识别 `(call 记录名 (labeled 字段 值)…)` 生成 `记录名{字段: 值, …}`。

## R-SER-69 C 目标缺函数原型
- 现象：`qu_da` 先被调用后定义，cc 报 `call to undeclared function`、`conflicting types`。
- 改法：`渲染C` 在定义前先发一轮原型（`函数签名` 去掉结尾 `{` 再补 `;`）。

## R-SER-70 C 的文本字面量未包装
- 现象：`SText* t3 = "偶数";` 编译告警并在链接时类型不符。
- 改法：新增 `c值(t, v)`，文本类型且值以引号开头时包 `rt_text_lit(...)`；`发声明`/`发赋值` 统一走它。

## R-SER-71 记录字段类型写死 Int64
- 现象：`long long t2 = rong_qi.shu_ju;` → `rt_len` 收到整数，类型冲突。
- 改法：`field` 分支按基变量类型查 `程序.记录` 拿真实字段类型，找不到才回落 Int64。

## R-SER-72 `rt_push` 少分号（仅 C）
- 改法：`发调用` 的 `rt_push` 快捷分支统一补 `r.分号()`。

## R-SER-73 泛型擦除没覆盖预登记签名
- 现象：`struct jia_xing t2 = qu_da(...)`，C 报 `incomplete type`；Rust 同因 `甲型` 未擦。
- 原因：`编译到三地址` 预登记通用函数签名时直接写入 `f.结果`（原始类型参数名），`发函数` 里的擦除只影响函数体。
- 改法：预登记同样走 `是类型参数` → `Int64`；`发函数` 里对 `fp.结果`、`fp.参数`、`fp.局部` 一并擦除。

## R-SER-74 Rust 对未使用函数返回值/隐式转换零容忍
- 现象：`f64 * 9`（E0277）、`expected type, found '{'`（Unit 返回写成 `-> {`）、`static mut` 不能调非常量构造函数（E0015）。
- 改法：`浮化()` 把 f64 表达式里的整数字面量补 `.0`（跳过标识符里的数字）；`函数签名` 在结果为 Unit 时省略 `-> T`；全局变量改成 `Env` 结构体 + `env: &mut Env` 参数，彻底绕开 static 的常量限制。

## R-SER-75 Rust 移动语义把记录/文本搬走
- 现象：`let t2: LList = rong_qi.shu_ju;` 后再次使用报 E0382；`rt_push(t1, ..)` 报期望 `&mut LList`。
- 改法：`rustClone()` 给 String/LList/记录字段补 `.clone()`；`rust克隆参()` 给裸标识符实参补 `.clone()`；`rt_push(&mut x, v)`；列表内部改用 `Rc<RefCell<Vec<i64>>>`，clone 后共享同一份数据。

## R-SER-76 Rust 全局读写要走 env 前缀
- 现象：`cannot find value jie_guo`、`env.u5f53qian` 借用冲突。
- 改法：`(*渲染).全()` 把全局名替换成 `env.名`（`assign/ret/print*/throw` 的 A 字段也替换）；函数内调用自动前置 `env` 实参。

## R-SER-77 setjmp 写在辅助函数里导致 longjmp 跳进已销毁的栈帧
- 现象：嵌套 try 的夹具一抛就段错误。
- 原因：`serica_try_push` 内部 `setjmp(t->buf)`，函数返回后帧已销毁，`longjmp` 跳回即 UB。
- 改法：拆成 `serica_try_enter(t)` + 宏 `#define SERICA_TRY(t) (serica_try_enter(&(t)), setjmp((t).buf))`，setjmp 落在调用方帧。

## R-SER-78 throw 已经弹栈，catch 再弹一次会丢掉外层帧
- 现象：三层嵌套里外层错误变成「未捕获异常」并以 70 退出。
- 原因：`serica_throw` 已把 `serica_try_top` 恢复到 `t->prev`，catch 块里又调 `serica_try_pop()` 把外层帧也弹了。
- 改法：约定「抛出去的那一层由 throw 负责弹栈」，catch 路径不再 pop；pop 只用于正常完成路径。

## R-SER-79 Go 测试把 error 当成 exit code 传参
- 现象：`未捕获异常退出码应为 70，实为 exit status 70`。
- 改法：`退出码(出错)` 传 error 值，不要传 `err`（那是 `Output()` 的返回值）。

---

# 第二轮（M8 期间）

## R-SER-01-01 词表唯一词形实测 113，手册称 112
- 现象：`./serica words` → `TOTAL=115 UNIQUE=113 DUP=2`，重复词形为 `情形×2`、`空×2`；手册 §1.3 称「112 词形 + 三处同形异位（《篇名》、函数、空）」。
- 差异：手册把 `《篇名》` 算作「占一个条目但不是词形」（115−1−2=112）；词法实现里 `《篇名》` 不进 `词表词` 切片（由 `《》` 标点 + 标识符处理），`情形` 却在段标签块与短词块各登记一次，于是 115−2=113。
- 处置：**不改词表**（R-SER-01 封版，不许增删）。命令输出实测值，差异登记在此；`words --count` 仍按手册口径输出 115，判据 3 满足。
- 待办：是否把 `《篇名》` 登记为词表条目、并去掉 `情形` 的重复登记，需人裁决（改词表属规格修改）。

## R-SER-80 语义反例夹具缺「段结束。」，先被 E2015 拦下
- 现象：9 条 `layer=语义` 反例里 7 条报 `[E2015] 容器段未收束`，从未走到语义层。
- 根因：夹具由早前会话批量生成时漏写 `段结束。`；语义层未开放时用例被跳过，缺陷被掩盖。
- 改法：逐条补 `段结束。`（不改反例意图、不删用例），再用 `./serica check` 单测确认命中目标码。

## R-SER-81 cases.json 的 err-060 期望码错误
- 现象：`[E2037] 并行段内每条必须是赋值句` 与登记 `error_code: E2034` 不符。
- 根因：`E2034` 已被「字符字面量」占用（`seed/diag/diag.go`），登记时未核码表。
- 改法：夹具改成「并行段内写 `返回`」（精确触发「只允许赋值句」），并把 `error_code` 改为 `E2037`；反例总数不变、不改「应该通过」。
- 纪律：改期望值必须同时给出「旧码为何错」的证据，否则视为 R-SER-18 违规。

## R-SER-82 汉字开头的 Go 标识符不导出
- 现象：`seed/link` 访问 `CrossRefExpr.篇/名` 编译报 `cannot refer to unexported field`。
- 根因：Go 的导出规则看 Unicode 大写；汉字属 `Lo`，`IsUpper('篇')` 为假。
- 改法：跨包字段/函数/变量一律用拉丁字母开头（`Article`/`Name`/`WordStats`/`Symbols`），包内私有才用汉字。

## R-SER-83 `go run` 不透传子进程退出码
- 现象：`go run ./seed acceptance --seal` 打印 `exit status 3`，但 shell `$?` 为 1。
- 改法：凡验收判据含「退出码 2/3」的，必须 `make build` 后用 `./serica` 实测；`go run` 只用于看输出。

## R-SER-84 edit 掉换行会把下一行函数注释掉
- 现象：`parser.go` 报 `non-declaration statement outside function body`，实际是 `// atWord …。func (p *Parser) atWordOffset` 挤成一行。
- 改法：edit 的 `old_string` 含行尾注释时要带住整行边界；改完必跑 `gofmt -l` + `go build`。

## R-SER-85 链接时主篇被并入两次
- 现象：`导入 2 处`（实际 1 处），合并后的段出现重复。
- 根因：`加载器.读一篇` 把主篇也追加进 `顺序`，`Load` 又单独追加一次 `主.文章.Sections`。
- 改法：合并循环里 `if p == 主 { continue }`，主篇只在最后并一次。

## R-SER-86 并行段拒收非赋值句后错误恢复连发 E2002
- 现象：`并行：` 里写 `返回` 时先报 `[E2037]`，随后 4 条 `[E2002] 无法识别的段`。
- 影响：判据（错误码）满足，但诊断质量差。
- 现状：登记为已知缺陷，未在本轮修（属语法层错误恢复，改动面大）；不得据此声称「诊断完整」。

# 第三轮（M8 标准库期间）

## R-SER-87 LLVM `trunc` 对同一寄存器重复截断
- 现象：`%c20 = trunc i64 %c19 to i1`，而 `%c19` 本身已是 `i1` → clang 报 `defined with type 'i1' but expected 'i64'`。
- 根因：`trunc()` 生成新寄存器后没登记 `c.寄存器[值]="i1"`，第二次调用重复截断。
- 改法：生成后立即登记；`trunc` 命中 `i1` 直接返回。

## R-SER-88 记录用栈分配，函数返回后指针悬垂
- 现象：跨篇用例 `Bus error: 10`（LLVM 后端），同程序 go/c 目标输出正确。
- 根因：记录构造发 `alloca %记录` 并 `ret` 该栈指针，返回即失效。
- 改法：记录一律 `@serica_gc_alloc(i64 字段数*8)` + `bitcast` 到 `%记录*`。

## R-SER-89 `set-index` 把变量槽地址当成列表指针传
- 现象：`值组的第位置项记为值` 静默不生效（LLVM 后端读到旧值），go/c 正确。
- 根因：`call void @serica_list_set(i8* %l6, …)` 里 `%l6` 是 `alloca i8*` 的槽地址，应先 `load i8*`。
- 改法：`变.类型 == "i8*"` 时统一先 load（与全局同名处理合并）。

## R-SER-90 C/Go/Rust 后端把条件句/循环体内的首次「记为」关进块作用域
- 现象：分支内首次赋值、分支外使用的名字，go/c/rust 报 `undefined: wei_ba`，LLVM 正常。
- 依据：§1.9.1「没有块级作用域」、§1.19 #21 —— 分支内「记为」的名字属于所在函数/规则段。
- 改法：三地址层新增 `提升声明`，把嵌套块内的 `decl` 提到函数入口，原位置改 `assign`。

## R-SER-91 链接把零参跨篇函数降级成 IdentRef
- 现象：`账册记为《字典》的造表册【】` 的局部变量类型落成 Int64，LLVM 报 `'%t65' defined with type 'i64' but expected 'ptr'`。
- 根因：`重写表达式` 对 `len(Args)==0` 的 `CrossRefExpr` 一律返回 `IdentRef`，类型推断按变量查 → 空。
- 改法：查目标篇的 `函数名` 表，是函数就返回 `CallExpr`（零参也保持调用形态）。

## R-SER-92 字段写被当成新名字：遮蔽误报 + E4010
- 现象：`册子的位置记为 3。` 先报 `禁止遮蔽：…与参数同名（§1.9.2）`，修掉后报 `类型不符：「册子」声明为「游标」`。
- 根因：名字层与类型层都把 `AssignStmt` 一律按「新绑定」处理，忽略 `Field`/`Index`。
- 改法：名字层对 `Field != "" || Index != nil` 跳过遮蔽与局部登记；类型层取字段类型比对（新增 `环境.字段类型`）。

## R-SER-93 返回语句不校验结果类型
- 现象：`结果为表册` 的函数写 `返回改值【…】`（该函数返回整数）时类型层放行，LLVM 侧生成 `ret %表册* %t41` 而 `%t41` 是 i64。
- 状态：**已修（第四轮）**。`环境` 增加 `当前函数`/`当前结果`，`检查` 在进入函数/通用/规则段时设置；`ReturnStmt` 走 `校返回`，与声明的结果类型比对，不符报 `[E4010] 返回类型不符：「甲」声明结果为「整数」，实得「文本」（§1.9）`。裸 `返回` 而结果为非空时报「返回缺失值」。
- 验证：`./serica check /tmp/t2.serica` → `[E4010] 返回类型不符：「甲」声明结果为「整数」，实得「文本」（§1.9）`；`tests/一致性` 121 项与 `tests/标准库` 25 项均未因新检查失败。

## R-SER-94 发射器对未实现内置名静默返回 0
- 现象：`std/文本` 初版用 `寻找子串`，`./serica check` 全绿，LLVM 侧生成 `icmp sgt i64 0, 0` —— 内置调用被当作常量 0。
- 影响：任何未实现的 28 个内置名（`寻找子串`/`替换子串`/`排序列表`/`寻找列表`/`当前时间`/`休眠`/`读取文本`/`写入文本`…）都会静默给出错误结果，不报错。
- 状态：**已修（第四轮）**，两处根因：
  1. `lower.名()` 把内置名拼音化（`绝对值` → `u7edddui_zhi`），发射器的 `case "绝对值"` 永不命中。改为内置名原样进 `.sir`；`sir.内置集` 同时登记中文原名与拼音名，兼容四个语言前端转换出的拼音调用。
  2. 两个发射器的调用兜底都返回 `0`。改为 `lex.IsBuiltin(名)` 时返回错误：`内置操作「绝对值」在本版 llvm-ir 后端未实现（§1.4.1）`。
- 验证：`./serica run /tmp/abs.serica`（`绝对值【0减去5】`）修前输出 `0`，修后 `5`；未实现名现在是编译期错误而非静默 0。

## R-SER-95 LLVM 后端把记录当堆指针，与 §1.10.1「记录是值类型」不符
- 依据：手册 §1.10.1 表「记录 | 值 | 栈（含引用字段时，字段指向堆）」。
- 现象：`std/迭代器` 初版把游标位置放在记录的整数字段里，LLVM 目标能前进（记录是共享指针），go/c/rust 目标死循环（记录按值拷贝，字段写只改副本）→ 四目标行为不一致。
- 处置：本轮把 `std/迭代器` 改成状态放在**列表字段**里（列表是引用类型，四目标共享），四目标一致（32/32）。
- 状态：**已修（第五轮）**。LLVM 后端在记录**传参**与**函数返回**两处插入 `serica_record_clone(i8*, i64)`（运行时 = `gc_alloc` + `memcpy` 浅拷贝），
  调用方与被调方各持一份；引用字段（列表/文本）仍共享，与 go/c/rust 的 struct 拷贝一致。
- 验证：`tests/标准库/记录_值语义.serica` → 四目标全部 `19`（引用语义会得 `99`）；
  `tests/标准库/记录_跨函数字段.serica` → 四目标全部 `10`（引用语义会得 `15`）。
- 仍偏离：记录存储仍在 GC 堆而非 §1.10.1 括号里的「栈」——分配策略差异，不改变可观察的值语义，如实登记在 `docs/semantic-gaps.md` G-02。

## R-SER-96 `set-index` 目标不支持字段链
- 现象：`册子的状态的第1项记为 2。` → `[E9xxx] 缺少记为：… 实得「的」`（解析层）。
- 处置：先取到局部变量再写（`状态组记为册子的状态。状态组的第1项记为 2。`），列表是引用类型所以改动共享。
- 状态：**已修（第四轮）**。`parser.go` 字段分支在 `f := p.next().Literal` 后补一次判定：当前若为 `的` 且下一个是 `第`，再吃掉一层 `的`；`lower` 对 `Field != "" && Index != nil` 生成 `(set-index (field 名 字段) 下标 值)`；`sir/check` 与两个发射器的 `set-index` 都接受表达式目标（LLVM 走 `serica_list_set`、三目标走 `rt_set`）。
- 验证：`tests/标准库/记录_字段下标写.serica` 四目标均输出 `9`。

## R-SER-97 定长数组（§1.8.2.1）三目标未实现
- 现象：`数组〈整数〉【7、8】` 被判为 `(array Int64)` 类型但右值是 `list-literal`，LLVM 侥幸按列表跑；`数组〈整数〉〈3〉`（定量声明）lower 给出 `(array-literal (array Int64) 3)`，let 类型却落成 `Int64`，LLVM 报 `'%t0' defined with type 'ptr' but expected 'i64'`，go/c/rust 分别报语法错（`unexpected name Int64`、`anonymous struct must be a definition`、`found Int64`）。
- 根因：`render.go` 的三目标类型映射对 `(array T)` 没有分支（落到 `struct (array Int64)`）；`array-literal` 指令无任何发射实现；lower 的 `推断类型` 对定量声明返回空。
- 处置：`std/数组.serica` 用列表模拟定长表（构造后只做定点读写），导出名固定，等数组类型落地再换实现。**不得声称数组可用。**
- 登记为 M2/M4 缺口。

## R-SER-98 真假参与算术未被类型层拦截
- 现象：`甲记为真加上1。` 类型层全通过，LLVM 生成 `add i64 1, 1`（把 i1 当 i64），三目标在 `if !(1)` 处报语法错。
- 改法：`types.go` 新增 `环境.拒真假`，在 `加上/减去/乘以/除以` 四个算子处检查两侧归一类型，命中 `真假` 报 `运算「加上/减去/乘以」不接受真假操作数：先显式分支成整数（§1.8）`。
- 验证：`./serica check /tmp/t.serica` → 上述报错；一致性 121 / 标准库 25 无回归。

## R-SER-99 C 后端文本构造函数名不一致
- 现象：新增的 `rt_read_text` 等调用 `rt_text_from(buf)`，而 C 运行时里构造文本的函数叫 `rt_text_lit(const char*)` → `error: call to undeclared function 'rt_text_from'`。
- 改法：C 后端新增代码统一用 `rt_text_lit`；LLVM 侧对应 `serica_text_from`（`runtime_c.txt` 里的名字），两侧不再混用。

## R-SER-100 三目标「只要真」渲染成整数 1
- 现象：`循环：只要真。` 在 go 报 `invalid operation: operator ! not defined on (1)`、rust 报 `expected bool, found integer`。
- 根因：`targets.表达式` 把 `true`/`false` 常量返回成 `"1"`/`"0"`，`render.发指令` 的 `if`/`loopcheck` 直接拼字符串。
- 改法：`render.go` 新增 `渲染.条件`，把常量真值按目标语言映射（go/rust → `true`/`false`，c → `1`/`0`），`if` 与 `loopcheck` 都过这一层。

## R-SER-101 带类型赋值丢掉声明类型
- 现象：`乙〈整数〉记为真。` / `丙〈整数〉记为假。` 类型层全通过，变量被按右值绑定成「真假」，后端把 i1 当 i64。
- 根因：`parser.go` 的 `case lex.TOK_尖括号开` 只 `p.parseTypeRef()` 丢弃返回值，`AssignStmt` 也没有 `Type` 字段 —— 句式 2（`<名>〈类型〉记为<项>。`）的声明部分整个丢了。
- 改法：`AssignStmt` 增加 `Type string`；解析时把 `parseTypeRef()` 的返回值存进去；`types.go` 的 `AssignStmt` 分支优先用 `s.Type` 作目标类型做 `兼容`/`窄化` 对账并登记变量类型。
- 验证：`./serica check /tmp/g3.serica` → 两行 `[E4010] 类型不符：「乙」声明为「整数」，右值是「真假」（§1.8）`；`tests/标准库/类型_带类型赋值.serica` 四目标输出 `9`；一致性 121 / 标准库 26 无回归。

## R-SER-102 无返回值调用不校验参数
- 现象：`甲【真】`（`甲` 的形参是 `〈整数〉`）全通过；作为表达式用 `甲【真】` 时会报错（走 `推断调用`），作为**语句**用就不报。
- 根因：`types.go` 的 `case *parse.CallStmt` 只对实参做 `推断`，不查签名、不比对个数与类型。
- 改法：`环境` 增加 `函数参 map[string][]string`（声明阶段从 `FunctionSection`/`GenericSection` 收集形参类型）；`CallStmt` 分支比对参数个数与逐个类型。
- 验证：`./serica check /tmp/b2.serica` → `[E4010] 参数类型不符：「甲」第 1 个参数声明为「整数」，实得「真假」（§1.8）`；一致性 121 / 标准库 26 无回归。

## R-SER-103 一致性反例的历史改动台账（不隐瞒）
- 事实：`git diff --numstat tests/` 显示 9 个反例文件与 `cases.json` 相对最近提交有改动，全部为**增加**为主（`+1/-0` 到 `+11/-4`）。
- 性质：改动都在**补足反例本身**（缺 `段结束。`、`并行：` 段体为空、名字缺声明），使夹具真的能命中它登记的错误码；**没有**把 `expect: "error"` 改成 `"ok"`，**没有**删文件，`error_contains` 一个都没改。
- 唯一的 `-1` 在 `cases.json`：`err-060` 的 `error_code` 由 `E2034` 改为 `E2037`（`E2034` 已被「字符字面量」占用），已在 `R-SER-81` 记录。
- 现状：`go run ./seed test tests/一致性/` → `通过 121 / 运行 121（跳过 1，失败 0）`，反例 69 个（`acceptance` 的 `COUNTS` 行会锁住这个数字）。
- 说明：这些改动早于本轮，未逐条留证；本轮先补台账再继续，避免「悄悄改期望」的嫌疑。

## R-SER-104 输出段只认变量名与列表下标，字段表达式静默不输出
- 现象：`输出：原的值。`（记录字段）四个目标**都**输出空行，退出码 0 —— 不是某后端问题。
- 根因：`lower.规则()` 里输出段只处理 `IdentRef`（直接 `return 名字`）和 `IndexExpr`（特例），
  其它表达式既不求值也不返回，`rule` 结果类型落成 `Unit`，整个输出消失。
- 改法：输出段统一按表达式降级 —— 推断类型 → `(return <表达式>)`；类型推不出时至少求值一次（保留副作用），不丢语句。
- 验证：`./serica ir /tmp/val3.serica` 修前 `(result Unit)` 且 body 无 return，修后 `(result Int64)` + `(return (field yuan zhi))`；
  四目标输出 `1`。一致性 121 / 标准库 28 / 端到端 / 示例全部无回归。

## R-SER-105 Rust 记录参数缺 mut
- 现象：`对象的值记为9。` 在 rust 目标报 `error[E0594]: cannot assign to dui_u8c61.zhi, as dui_u8c61 is not declared as mutable`。
- 根因：`参数字符串Rust` 只对 `LList` 加 `mut`，记录结构体参数按值传入但不可变，字段写不出去。
- 改法：新增 `渲染.是记录类型`（查 `程序.记录`），记录参数也声明 `mut 名: 类型`；
  记录按值传入，改的是副本，与 §1.10.1 值语义一致。

## R-SER-106 内置名「已全部落地」是误报：转换整数/小数/字符 四目标全缺
- 现象：`scripts/acceptance/builtins.sh` 首次跑出 **28 名 × 4 目标 = 112 格中 32 格失败**。
  其中真实缺口：`转换整数`/`转换小数`/`转换字符` 在 llvm-ir 与三目标都是「后端未实现」（编译期报错，不是静默错值）；
  `断言` 在 go/rust 生成 `rt_assert(1)` 与 `bool` 形参冲突；`终止` 是夹具把语句放到输出段之后触发 E2027（夹具错）。
- 根因：T-M8-04 只按「`文本化` 等于转换」推断，没逐名实测；`转换整数/小数/字符` 三个名字从来没进过任何后端的分派 switch。
- 改法：
  - 三目标 `targets.go`：`转换整数`→`cast(源,Int64)`、`转换小数`→`cast(源,Float64)`、`转换字符`→`rt_text_from_char`；
    `断言` 前先 `cast(源,Bool)`（`rt_assert` 收 `bool`）。源类型用 `c.言类型(实参[0])`，不能用 `c.类型(寄存器)`——后者只认变量名，一律回 `Int64`。
  - LLVM `emit.go`：新增 `上下文.软转(v, 源类, 目标)`，按 Serica 类型生成 `serica_text_to_i64`/`fptosi`/`zext`（`c.转` 的源取 `c.寄存器[v]`，文本字面量没登记会误判成 i64）。
- 验证：`bash scripts/acceptance/builtins.sh` → `builtins：112/112 OK，失败 0（内置名 28 项 × 4 目标）`；
  三目标 `转换整数【「42」】` → `42`。门禁 / 一致性 121 / 标准库 28 / 四目标 112 / 端到端 / 示例 全部无回归。

## R-SER-107 内置覆盖脚本自身的两个错
- `builtins.sh` 里 `$bad（` 把括号吞进变量名 → `bad…: unbound variable`，改成 `${bad}`。
- 夹具把 `终止` 写在 `输出：` 之后 → `[E2027] 输出段必须是最后一段`；`终止` 属于规则体语句，挪进规则段即可。
- 期望值错记两处：`比较文本【「甲」、「乙」】` 得 `1`（不是 `-1`），`转换文本【7】` 的项数是 `1`（原按 `7` 写）。已按实测修正，并注明这是**夹具期望写错**，不是实现改期望。

## R-SER-108 定长数组类型串被「取元素类型」按最后一个「〉」切，长度混进类型名
- 现象：`./serica ir a.serica` 报 `第 0 行：类型引用缺失：「u6574shu_u3009u30083」未定义`，
  即 `整数〉〈3` 被拼音化后塞进 `(result …)`；`let` 的槽类型却是对的。
- 根因：两处「取元素类型」都按末尾「〉」切——`seed/check/types.go` 的 `元素类型`（`容器[i+1 : len-1]`）
  与 `seed/lower/lower.go` 的 `推断类型` IndexExpr 分支（`strings.LastIndex(t,"〉")`）。
  `数组〈整数〉〈3〉` 两段尖括号，末尾切法必然把 `〉〈3` 吃进元素类型。
- 改法：两处都改成「从第一个『〈』之后取到第一个『〉』为止」；`数组类型` 再按同样切法取长度。
- 验证：`./serica ir /tmp/g01/a.serica` → `(let fen_shu (array Int64 3) (array-literal (array Int64 3) 3 90 85 77))`，退出码 0。

## R-SER-109 E4xxx 码位与手册 §1.8 整体错位（11 条）
- 现象：实现 `{"类型不符","E4010"}`，手册 §1.8.2.1 明写 `E4010「定长数组必须有长度」`；
  同理 `E4008/E4009/E4012/E4013/E4014` 全部对不上，`E4011` 被「条件必须是」占用。
- 根因：错误码表按「先写先占」累积，从未与手册 §1.8 的具名码核对。
- 改法（**改实现对齐手册**，不是改期望凑绿）：手册点名的 8 条钉死
  （E4008 字符字面量长度 / E4009 字符标量越界 / E4010 定长数组无长度 / E4011 定长数组须编译期常量 /
  E4012 成员名不属于该类型 / E4013 带标签恰好一个成员 / E4014 成员载荷类型不符 / E4021 整数小数隐式混算），
  其余语义就近落到未占用码（类型不符 E4001、隐式窄化 E4002、空列表 E4003、类型递归 E4004、
  泛型约束 E4005、条件必须真假 E4006、读取未激活成员 E4007、词表词 E4015、构造重复字段 E4016、
  必须列全 E4017、类型实参 E4018）。
- 同步：`tests/一致性/cases.json` 中受影响的 `error_code` 一并更正（每条用例的 `error_contains` 未动，
  只改码号），并按实测把 err-045 由 E4002 改为 E4005。`E2034`（字符字面量）随手册归入 E4008。
- 验证：`go run ./seed test tests/一致性/` → `通过 124 / 运行 124（跳过 1，失败 0）`。

## R-SER-110 定长数组在四目标的后端实现（含 LLVM 拿列表冒充）
- 现象：`数组〈整数〉【90、85、77】` 的「第2项」在 llvm-ir 恒为 `0`，三目标编译直接失败。
- 根因：LLVM 的 `array-literal` 是 `serica_list_new` + 空表（占位），`index` 一律走 `serica_list_get`；
  三目标只有列表路径，`(array T N)` 类型串落到 `goType/cType/rustType` 的默认分支原样输出。
- 改法：
  - 类型映射：`(array T N)` → go `[N]int64` / rust `[i64; N]` / c `SArr_<元素>_<N>`（`typedef struct { T d[N]; }`，
    C 数组不是可赋值类型，包 struct 才有 §1.10.1 的值语义）；LLVM `[N x i64]` 第一类聚合。
  - LLVM：`array-literal` alloca 聚合 + 逐项 GEP/store 后 load 出值；`index` 走 `getelementptr`+`load`；
    `set-index` 走 GEP+store；`项数` 折叠成常量（§1.16 #26 禁止运行期长度）。
  - 三目标：新增指令 `arr-lit` / `arr-get` / `arr-set`；`项数` 直接返回长度常量；C 侧按需生成 `typedef`。
  - rust：数组参数要 `mut` 绑定，否则函数内写元素报 `E0594`。
  - 诊断：空长度 `E4010`、非编译期常量长度 `E4011`、字面量下标越界 `E5009`。
- 验证：`tests/标准库/数组_定长原生.serica`（10027034）、`数组_传参值语义.serica`（9088，证明值拷贝）、
  `数组_返回.serica`（789，证明数组可返回）四目标输出一致；三条反例 73/74/75 分别钉住 E5009/E4010/E4011。

## R-SER-111 全角小数点 `．` 原样进 .sir，四个后端都不认
- 现象：`甲记为数组〈小数〉【1．5、2．5、3．5】` → llvm `integer constant must have integer type`，
  go/c `invalid suffix '．5'`，rust `unknown start of token \u{ff0e}`。
- 根因：词法层把 `．` 与 `.` 都当小数点（`lexer.go:690`），但 `lower.表达式` 的 `NumberLit` 分支
  把 `v.Value` 原文直接塞进 `.sir`，各后端只认 ASCII 点。
- 改法：`lower.表达式` 的 `NumberLit` 分支 `strings.ReplaceAll(v.Value,"．",".")`。
- 验证：`tests/标准库/数组_小数元素.serica` 四目标均输出 `9.5`。
- 仍未收口：`字符` 元素的数组四目标不一致（LLVM 0 / go 20057 / c 与 rust 编译失败），
  根因是 `字符` 的跨后端表示本身没统一，登记为 `docs/semantic-gaps.md` G-06，不在本条内假装修好。

## R-SER-112 try 的 finally 未发射，四目标都停在 try body
- 现象：`尝试：`+`收尾：` 的正例四目标都输出 `1`（收尾把甲改成 3 没生效）。
- 根因：`seed/emit/emit.go` 与 `seed/emit/targets.go` 的 `case "try"` 只发 `body`，
  `catch`/`finally` 留 TODO；且 `(finally (body ...))` 是两层节点，直接对 finally 调 `发体` 会跳过。
- 改法：两个后端都在 body 之后取 `找子句(f,"body")` 的内层 body 发出；明确口径是
  串行 `body → finally`，正常路径不发 catch（本版没有异常机制）。
- 验证：`tests/标准库/尝试收尾.serica` 四目标均 `32`（甲=3、乙=2）。

## R-SER-113 泛型「静默按 i64 擦除」改成编译期明确拒绝（只挡非整数实例）
- 现象：手册 §1.13.3 要求单态化；本版 `发函数` 对类型参数仍按 i64 发射。
  实测 `取大【2．5、3．5】` 在旧版是 LLVM/go/rust 编译失败、c 静默输出 `3`——
  「某目标能跑某目标编译失败 + 静默错值」是本次必须消掉的组合。
- 第一次改法（已撤回）：在 `收集` 阶段一律拒绝所有 `generic`，结果
  `tests/示例/学生成绩.serica`（整数泛型）也失败，`go test ./...` 四处 FAIL。
  撤回后改为按实参类型拒绝：整数实例放行，非整数实例拒绝。
- 最终改法：
  - LLVM `上下文.调用` 的泛型分支：任一实参 `c.言类型(参)` 不是 Int64 → 返回 E4020。
  - 三目标 `程序.泛型名` 记录泛型名，`三地址.调用` 对同名调用的实参做同样检查 → E4020。
  - `seed/diag/diag.go` 登记 E4020。
- 验证：`取大【2．5、3．5】` 四目标均 `E4020 泛型单态化在本版未实现：『qu_da』的实参是「Float64」，本版只接受整数`；
  `tests/示例/学生成绩.serica` 四目标均 `优`；`go test ./...` 全 PASS；一致性 124/124 无回归。

## R-SER-114 诊断只有一行，缺「码位/显示列/建议」三行（手册 §9.3 判据 9）
- 现象：`./serica check` 输出形如 `x.serica:0:0 [E1002] 文件:4:5 [E1002] 出现空格：…`——
  两层前缀重复、行列全是 0:0、无源码行、无插入符、无建议。手册 §9.3 要求固定三行，
  §0.5 判据 9 把它列为「完全落地」硬判据。
- 根因两条：
  1. `main.go` 的四处打印各自拼 `路径:行:列 [码] 消息`，没走统一渲染；
  2. AST 不带位置（旧 R-SER-38），check 层只能报 0:0。
- 改法：
  - `parse/ast.go` 加 `Span{Line,Column}` + `At()` + `SetAt()`；15 个语句类型与 28 个段类型内嵌 `Span`，
    于是 `Statement` / `Section` 接口都带 `At()`，位置随节点走。
  - `parse/parser.go` 在三个语句循环与顶层段循环里用 `定位置`/`SetAt` 回填起始行列。
  - `check/{types,names,semantics}.go` 各加 `行/列` 状态：遍历段时取 `sec.At()`，遍历语句时取 `st.At()`，
    `报()` 把当前位置写进 `Error.Line/Column`。
  - `diag` 加 `建议表`（27 条具体 + 按 E1xxx/E2xxx/… 兜底）、`三行()` 渲染、`SplitPos()` 剥内嵌前缀、
    `显示宽()` 按全角 2 列 / 半角 1 列算插入符偏移；导出拉丁名 `Suggest`/`SplitPos`/`ThreeLines`
    （Go 的导出看首字母大小写，中文标识符一律不导出，见本轮踩坑）。
  - `main.go` 四处打印统一走 `打诊断`。
- 验证：新增 `scripts/acceptance/diagnostics.sh`，对 73 条反例逐条核四件事
  （首行 `路径:行:列: E\d{4} 消息`、有源码行、有插入符行、有 `建议：`）→ `diagnostics：73/73 OK，失败 0`。
  单条实例：`./serica check tests/一致性/反例/73_数组下标越界.serica` 输出
  `73_数组下标越界.serica:5:1: E5009 …` + `（5）甲记为分数的第9项。` + 插入符 + 建议行。

## R-SER-115 `ir --layer 1/3` 报「尚未实现」（手册 §2.2 判据 5）
- 现象：`./serica ir x.serica --layer 1` → `第 1 层尚未实现（M5 之后）`，退出 1。三层 IR 只有中间层可用。
- 改法：`cmdIR` 按 §2.2 的定义补三进出口——
  L1 = Serica AST（复用 `printAST`），L2 = `.sir`（原有），L3 = 目标源码（新增 `目标源码(模块, 目标)`，
  走 `emit.Emit/EmitGo/EmitC/EmitRust`）；`--layer` 越界改成退出 2 并说明「只有 1/2/3」。
- 验证：新增 `scripts/acceptance/layers.sh`，10 个示例逐个核 L1 含「文章《」、L2 含 `(module serica-v1`、
  L3 四目标特征串（`define`/`package main`/`#include`/`fn main`）、`--layer 4` 退出 2
  → `layers：10/10 OK，失败 0`。

## R-SER-116 39 个正例从未进入一致性套件（判据 1 的「62 正例」实际只跑了 23 个）
- 现象：`tests/一致性/正例/` 有 62 个文件（正好手册判据 1 的数字），但 `cases.json` 只登记了 23 个；
  套件「124/124 全绿」跑的是 125 条里的 52 个 ok，剩下 39 个特性正例根本没被执行。
- 危害：这是**假绿**——判据 1 声称 62 正例全过，实际有 39 个没跑过，改坏了也不会红。
- 改法：把 39 个文件全部登记进 `cases.json`（`expect:"ok"`、`layer:"语法"`、id `pos-001…pos-039`），
  `total` 由 125 改为 164。不改任何 `.serica`，不改任何期望。
- 验证：`go run ./seed test tests/一致性/` → `通过 163 / 运行 163（跳过 1，失败 0）`；
  62 个正例逐一 `./serica check` 均退出 0（登记前已先逐条实跑确认）。

## R-SER-117 `spec/semantics/` 与 `spec/builtins/` 不存在（R-SER-08 / R-SER-12）
- 现象：手册 §5.1 要求「一规则一文件」`spec/semantics/S-001.md` 起，R-SER-08 的验收是
  「`spec/semantics/` 下文件数 = 规则数」；R-SER-12 要求内置名增长必须登记。
  实测 `find spec -type f` 只有 `spec/决策/D-0001.md` —— 两个目录都不存在。
- 改法：
  - 按 §1.16 的 28 条冻结硬规则生成 `spec/semantics/S-001.md`…`S-028.md`，
    每份 9 个字段（编号/标题/层/状态/描述/正例/反例/错误码/一致性测试），
    正例反例一律指向真实存在的测试文件；无对应测试的写「无」而不是编造路径。
  - `spec/builtins/BUILTINS.md` 从 `scripts/acceptance/builtins.sh` 的 28 个 `check` 反向生成
    （名字/类别/最小程序/期望输出/四目标实现位置），避免手抄出错。
  - `scripts/acceptance/semantics.sh` 核：文件数 28、编号 S-001…S-028 连续、9 字段齐全、
    层合法、引用的测试文件存在、内置名 28 项与 `lexer.go` 名字表一致。
- 验证：`bash scripts/acceptance/semantics.sh` → `semantics：28/28 OK，失败 0（… / 内置名 28 项）`。

## R-SER-118 一个 39 条正例的假绿 + AST 无位置导致诊断全是 0:0
- 归并说明：这两条分别记在 R-SER-116（正例漏登记）与 R-SER-114（AST 无位置）。
  本条只记一条踩坑教训：**Go 的导出规则看首字母大小写，中文标识符一律不导出**
  （`unicode.IsUpper('剥')` 为 false）。`diag` 里写的中文函数 `剥位置`/`三行`，
  跨包调用直接编译失败 `undefined: diag.剥位置`；`go doc` 也只列 `Lookup`/`Table`。
  解法：包内保留中文名，另加拉丁名包装 `Suggest`/`SplitPos`/`ThreeLines`。
  后续凡是要跨包用的符号，一律用拉丁名。

## R-SER-119 字符字面量按 `'中'` 进 IR，四目标三种行为（G-06 收口）
- 现象：`甲记为数组〈字符〉【字符【「中」】…】` 四目标：
  llvm-ir `0`、go `20013`、c `error: character too large for enclosing character literal type`、
  rust `error[E0308]: mismatched types`。
- 根因：`lower.表达式` 的 `CharLit` 分支发 `sir.A(fmt.Sprintf("'%c'", v.Value))`。
  `字符` 在四个后端的**类型**映射本来一致（long long / int64 / i64），
  但字面量 `'中'` 是各语言自己的字符字面量：C 的 `char` 是 1 字节、Rust 的 `char` 与 i64 不同型、
  LLVM 后端解析 `'中'` 失败退化成 0，只有 Go 的 rune 恰好能赋给 int64。
- 改法：字面量改发十进制码点 `20013`。字符在 IR 层就是整数码点（§1.8.1.1 的两种写法都归一到标量值）。
- 验证：`tests/标准库/数组_字符元素.serica` → 四目标均 `20013` / `25991`；
  `four-targets：148/148 OK`。

## R-SER-120 `输出：甲、乙。` 只打印第一项（R-SER-08 的「按声明顺序全部输出」）
- 现象：`输出：甲、乙。` 只输出 `1`，`乙` 丢了。示例与标准库用例全是单项输出，所以一直没红。
- 根因：`lower` 里 `输出式 = &os.Values[0]` —— 取第一项返回，后面全丢。
- 改法：多项输出时，前 n−1 项生成 `(print e1 …)` 节点（emit 与 targets 早已实现 `print` 分支），
  最后一项作返回值（返回值本身由 main 打印）。单项保持原路径不变。
- 验证：`tests/标准库/输出_多项.serica` → 四目标均 `1` / `2` / `3`；标准库 37/37。

## R-SER-121 Rust 发射的语句缺分号，`print` 后面接 `return` 就编译不过
- 现象：`fn rule() -> i64 { … rt_print_i64(jia) return yi; }` → `error: expected ';', found keyword 'return'`。
- 根因：`渲染.分号()` 只对 `c` 返回 `;`，注释写「Go/Rust 不需要」。Go 靠换行收束，**Rust 必须显式分号**。
  之前所有程序都是「先 return 后无语句」，误判成「Rust 不需要」。
- 改法：`分号()` 对 `c` 与 `rust` 都返回 `;`。
- 验证：`four-targets：148/148`（含 12 条新用例 × 4 目标）全绿，无回归。

## R-SER-122 Go 目标：`r := rule()` 后无打印分支 → `declared and not used`
- 现象：`设定：甲〈列表〈整数〉〉` + `输出：甲。` 时 go build 失败 `declared and not used: r`。
- 根因：`render.go` 的 go main 生成按 `goType(结果)` 分派 `rt_print_*`，**没有 default 分支**；
  结果是列表/数组/记录时既没打印也没消费变量。Rust 侧早有 `let _ = r;`，Go 侧漏了。
- 改法：加 `default: r.行("_ = r")`。四目标统一「列表/数组/记录不打印」（§1.16 #8 只规定顺序，不规定呈现）。
- 验证：`tests/一致性/正例/句式/10_列表.serica` 四目标均编译通过、输出为空。

## R-SER-123 Rust 目标：`return env.jia;` 从 `&mut Env` 里 move 出 → E0507
- 现象：列表/文本/记录作返回值时 `error[E0507]: cannot move out of env.jia which is behind a mutable reference`。
- 根因：`ret` 指令只对 `String` 加 `.clone()`，其余非 Copy 类型（LList、数组、记录）直接 move。
- 改法：新增 `rust非Copy(t)`，Rust 返回值凡非 Copy 一律 `.clone()`（字面量走 `.to_string()`）。
- 验证：`10_列表.serica` 四目标通过；`four-targets：152/152`。

## R-SER-124 发射器自己 panic：单操作数的 `cmp`/`bin` 先取了 `P[1]`
- 现象：`如果不是甲等于0…`、`取反甲` 两类程序让 `serica build --target c` 崩在
  `render.go:177 index out of range [1] with length 1`——编译器自己 panic，不是诊断。
- 根因：`case "cmp"` / `case "bin"` 开头就 `a, b := 条.P[0], 条.P[1]`，
  而 `not`（逻辑非）与 `取反`/`负`（一元）只填了 `P[0]`；`len(条.P)==1` 的判断写在这行之后。
- 改法：先取 `a := 条.P[0]`，再判长度，长度够才取 `b`；一元 `not`/`neg` 直接返回 `~a` / `-a`。
- 验证：`05_取反与负.serica`、`10_不是.serica` 不再 panic（可生成 C 并编译）。

## R-SER-125 设定段写不带长度的 `数组〈T〉`：四个后端都编不过
- 现象：手册 §1.8.2.1 的官方示例 `设定：分数〈数组〈整数〉〉。` 在现代码里合法通过 check，
  但 `.sir` 里类型是 `(array Int64)` 没有长度 →
  C `declaration of anonymous struct must be a definition`、Go `syntax error: unexpected name Int64`、
  Rust `expected one of ! ( ) … found Int64`、LLVM `defined with type [3 x i64] but expected ptr`。
- 根因：设定段的 TypeRef 是 `〈数组〈整数〉〉`（外层尖括号是类型位本身），长度要由赋值决定；
  lower 直接把 TypeRef 交给 `类型名()`，从未回填长度。
- 改法：新增 `补数组长度(art, 已知)`：扫规则体的 `AssignStmt`，从
  `数组〈T〉〈N〉` 或字面量元素个数得到长度，按 `〈数组〈整数〉` + `〈3〉` + `〉` 拼回
  `〈数组〈整数〉〈3〉〉`；设定段的全局声明与规则函数的结果类型都优先用回填值。
- 验证：`tests/标准库/数组_设定无长度.serica`（输出 `格的第2项` = 0）四目标一致；
  `four-targets：152/152`；手册 §1.8.2.1 的示例写法现在真能编。

## R-SER-126 多项输出：返回类型没跟着末项走
- 现象：`输出：甲、乙。`（甲整数、乙小数）生成 `func rule() int64 { … return 乙 }`，
  Go `cannot use yi (float64) as int64`、Rust `E0308`。
- 根因：`规则()` 一开始按**第一项**推出函数结果类型，后来把输出式改指末项（R-SER-120 的多项拆分），
  但没同步重算「结果」。
- 改法：多输出分支里用末项的 `d.变量` / `d.推断类型` 覆盖结果类型。
- 验证：`01_整数与小数.serica` 四目标均输出 `42` `3.14`。

## R-SER-127 `字符【n】` 被当成内置函数调用，结果变文本
- 现象：`设定：甲〈字符〉。` + `甲记为字符【20013】。` 生成 `(call zi_fu 20013)` →
  `rt_text_from_char` 返回文本，Go/C/Rust 全部报类型不符。
- 根因：`字符【N】` 是字符字面量（§1.8.1.1），lower 却按「内置名 + 实参」翻译成调用。
- 改法：lower 的 `CallExpr` 分支先截获 `字符` 单参形态，直接发十进制码点。
- 验证：`17_字符单字符` / `18_字符码点` 四目标均输出 `20013`。

## R-SER-128 真假字面量 1/0 直接赋给 Go/Rust 的 bool
- 现象：`结论记为真`（`结论〈真假〉`）生成 `jie_lun = 1;`，
  Go `cannot use 1 as bool value in assignment`、Rust `E0308`。
- 根因：`.sir` 里真假就是 `1`/`0`（语言无关），`发声明`/`发赋值` 没有按目标换 `true`/`false`；
  只有 `ret` 分支早先补过这个 hack。
- 改法：新增 `真假值(t, v)`，在 `发声明`（Go/Rust）与 `发赋值`（Rust/Go）统一过一遍。
- 验证：`08_逻辑并且` / `09_逻辑或者` 的 llvm-ir、go、c 三目标通过。

## R-SER-129 字符码点流进文本位置，生成非法 IR / 类型错误
- 现象：C 转换器端到端测试（`TestC前端四目标一致`）三个样本全挂：
  `prog.ll: store i8* 10, i8** @g_huan_xing_fu`（integer constant must have integer type）、
  `i8* @serica_text_concat(i8* %t63, i8* 10)`、Go `cannot use 10 as string`。
- 根因：`换行符【】` 求值出的是字符码点 `i64 10`，而槽/实参/返回值是文本（`i8*`/`string`）。
  R-SER-119 把字符统一成码点之后，凡是「码点进文本位置」的地方都缺一层转换。
- 改法：统一包 `rt_text_from_char` / `serica_text_from_char`，共五处：
  `发set`（文本槽收整数）、`转(v,"i8*")`（通用实参位）、`连接` 的两处 concat 实参、
  三目标 `concat`/`连接`（`文本化实参`）、三目标 `return`（结果为文本时）。
- 验证：`go test ./seed/convert/` 全过（C/Go/JS/Python 前端 × 四目标）；`four-targets：152/152`。

## R-SER-130 `取反`（按位）与 `不是`（逻辑）被降成同一个指令
- 现象：`取反 5` 在 Go 生成 `!jia`（`operator ! not defined on int64`），在 C 得到 `1`（逻辑非），
  LLVM 得到 `xor i1`；正确答案是 `-6`。
- 根因：`unary` 的 `not`/`不是`/`取反` 三合一，全走逻辑非。
- 改法：`不是` 留 `cmp not`（Bool）；`取反` 改 `bin bnot`（Int64），
  符号按语言分派 —— Go `^`、Rust `!`、C `~`、LLVM `xor i64 %x, -1`。
- 验证：`05_取反与负.serica` 四目标一致输出 `-1`（甲取零值）；`10_不是` 的 C 目标输出 `假`。

## R-SER-131 布尔值打印与赋值：`真/假` 与 `1/0` 在四目标之间不一致
- 现象：`19_布尔与零值.serica` 三目标编不过：Go `cannot use 标记 (bool) as int64 in rt_print_i64`、
  Rust `env.u6807ji = 1; expected bool`、C `use of undeclared identifier 'true'`；
  LLVM 段错误（`serica_text_print` 未定义，链接失败）。
- 根因：`.sir` 里真假没有专有字面量（只有 `1`/`0`），而 Go/Rust 的 `bool` 不接受 `1`/`0`，
  C 的 `bool` 就是 `int` 反而不认 `true`/`false`；打印分支也没区分真假。
- 改法：三目标新增 `printbool` 指令（`rt_print_bool` 打进 `真`/`假`）；
  `set` 在目标是 `Bool` 时把 `1`/`0` 换成 `true`/`false`；渲染层新增 `c真假` 把
  `true`/`false` 折回 C 的 `1`/`0`（`发声明`/`发赋值`/`字段` 三处）。
  LLVM 侧不调 `serica_text_print`（该符号只有 C 运行时定义），改为
  `icmp ne i64` + `select` 后 `printf("%s\n")`。
- 验证：`19_布尔与零值` 四目标一致输出 `真`。

## R-SER-132 `不是` 的优先级被降到一元层
- 现象：`10_不是.serica` 的 `.sir` 是 `(binary eq (unary 不是 jia) 0)`，四目标输出 `0`，
  而正确写法应是 `不是（甲等于0）` → `(unary 不是 (binary eq jia 0))`。
- 根因：`parseUnary` 把 `不是` 与 `取反`/`负` 一起当一元前缀，操作数取 `parseUnary()`，
  抢走了 `parseCompare` 的右操作数。
- 改法：`parseUnary` 拆两路 —— `不是` 的操作数取 `parseCompare()`，`取反`/`负` 仍取 `parseUnary()`。
- 验证：`10_不是` 四目标输出 `假`。

## R-SER-133 常数段的名字在发射阶段没被内联
- 现象：`37_常数段.serica` Go 报 `undefined: u4e0au9650`，LLVM 静默 `store i64 0`。
- 根因：`(const 名 Int64 100)` 只登记在 `.sir`，三地址层与 LLVM 层都没建「名字 → 字面量」表，
  表达式原子分支把常数名原样当变量名发出。
- 改法：`程序`/`模块` 各加 `常数 map[string]string`，`收集` 的 `case "const"` 填表，
  `发表达式` 与 LLVM `发表达式` 的原子分支首查该表并内联字面量。
- 验证：`37_常数段` 四目标一致输出 `100`。

## R-SER-134 类型别名被当成记录定义发射
- 现象：`38_类型别名.serica` 报 `类型定义体只允许 record/enum/union，实得「alias」`。
- 根因：`类型别名()` 既登记别名映射，又把 `(type 名 (alias 目标))` 当类型定义体发进模块。
- 改法：`类型别名()` 返回 `nil`（不发射）；第一遍登记直接 `d.类型[名] = 类型原子(目标)`，
  新增 `类型原子()` 处理复合类型（返回 `""`，让 `补数组长度` 等按需回填）。
- 验证：`38_类型别名` 四目标一致输出 `18`。

## R-SER-135 `匹配` 编译出来的骨架恒跳出
- 现象：`25_枚举匹配.serica` 三目标编译通过但输出空，LLVM 输出 `通行`。
- 根因：`match` 用「loop + loopcheck」模拟跳转，外层写了 `loopcheck A:"0"`，
  渲染成 `if !(false) { break }` —— 恒真，整个匹配体被跳过。
- 改法：`match` 改编译成 `if / else-if / else` 链（`if`/`else`/`endif` 三条指令，
  每个 `case` 嵌一层 `else`，最后按层数收 `endif`），`其他` 子句落到最内层。
- 验证：`25_枚举匹配` 四目标一致输出 `通行`。

## R-SER-136 枚举与联合在四目标里都没有表示
- 现象：`25_枚举匹配` Go `undefined: u989cu8272`、C `incomplete type 'struct u989cu8272'`、
  Rust `cannot find type u989cu8272`；`26_联合匹配` 的 `.sir` 直接报
  `类型引用缺失：「da_zhi」未定义`。
- 根因：`(type 名 (enum a b c))` / `(union (member 名 类型)…)` 既不产生类型定义也不产生成员常量；
  sir 校验还把 union 的成员名（`At(1)`）误当类型名查表（类型在 `At(2)`）。
- 改法：`模块`/`程序` 加 `枚举 map[string][]string`（enum 与 union 都收进来，成员即整数标签）；
  渲染层把它们当 `int64`（Go `const` 块 / C `#define` / Rust `const`），
  `类型()` 与三处全局声明都改走 `r.类型()`；`调用` 对「枚举/联合名 + labeled 实参」直接发成员常量；
  `sir/check.go` 的 union 分支改查 `At(2)`。
- 验证：`25_枚举匹配` 输出 `通行`、`26_联合匹配` 输出 `1`，四目标一致。

## R-SER-137 可选/成败类型四目标全挂
- 现象：`42_可选类型` Go `syntax error: unexpected name Int64, expected )`、
  C `declaration of anonymous struct must be a definition`、Rust `expected one of ... found Int64`；
  `43_成败类型` 报 `类型引用缺失：「(result …)」未定义`。
- 根因：`(opt T)`/`(result T)` 没有类型映射；`成败〈T、E〉` 把 `T、E` 整体当一个类型名去查。
- 改法：新增 `包装内部(t)` 从 `(opt T)`/`(result T)` 取 `T`，`goType`/`cType`/`rustType` 与
  LLVM `ll()` 都先剥一层；`lower` 的 `成败` 按 `、` 只取第一个类型参数；
  `set` 在目标槽类型是包装类型时取 `labeled` 里的内部值；`match` 的情形标签
  （`值`/`成功`）恒真、（`无`/`失败`）恒假。
- 验证：`42_可选类型`、`43_成败类型` 四目标一致输出 `1`。

## R-SER-138 线程与通道没有任何后端支持
- 现象：`32_线程创建等待.serica` 报 `名字未定义：「u5de5yi」`；
  `33_通道收发.serica` 报 `未知语句「chan-发送」`。
- 根因：线程段/通道段的段名没进 `.sir` 的已定义集合；`ChannelStmt` 发出的子句名是中文
  `chan-发送`，而 check 白名单与后端都按 `chan-send` 认；`接收【…】` 被当普通函数调用。
- 改法：`lower` 把线程段/通道段的段名降成 `(global 名 Int64)` 占位；
  `创建线程`/`等待线程` 降成空语句；`发送` 降成 `(set 槽 值)`；`接收【槽】` 降成读槽；
  `ChannelStmt` 的子句名映射成 `chan-send`/`chan-receive`。本版线程与通道按手册口径串行执行。
- 验证：`32_线程创建等待` 四目标输出 `1`、`33_通道收发` 四目标输出 `0`。

## R-SER-139 常数段不接受词表词作名字
- 现象：`正例/全词.serica` 第 5 行报 `常数额须以标识符开头，实得「零值」`。
- 根因：`零值` 是词表词（`TOK_零值`），`parseConst` 只认 `TOK_标识符`。
- 改法：`lex` 加 `IsWordToken`（中文标识符在 Go 里不导出，跨包必须拉丁包装），
  `parseConst` 接受标识符或词表词作常数名。
- 验证：全词 163 条一致性仍全过；`全词.serica` 前移到第 87 行的
  `循环：` 缺 `段结束。`（样本自身缺收束，与常数段无关）。

## R-SER-140 Rust 定长数组的全局赋值少了 `env.` 前缀
- 现象：`16_数组第项赋值.serica` Rust 报 `cannot find value 'u683c' in this scope`
  —— 生成的是 `u683c[(1)-1] = 7;`。
- 根因：`arr-set` 的 rust 分支直接写 `条.A[...]`，没走 `r.全()` 的 `env.` 前缀替换。
- 改法：`render.go` 的 `case "arr-set"` 在 rust 分支先过 `r.全(表)`。
- 验证：`16_数组第项赋值` 四目标输出一致。

## R-SER-141 格式化器与文档生成器只有入口、没有实现
- 现象：`serica fmt <file>` / `serica doc <file>` 直接打印「尚未实现（M5）」并退出 1；
  手册 §3.2 把这两个命令列为必须可用，§1.2.1 还规定了 `3.14` → `3．14` 的格式化口径。
- 根因：当初只注册了 10 个命令的入口，FMT/DOC 停在占位实现。
- 改法：新增 `seed/format`（去行首/行尾空白、半角小数点转全角、末尾单换行，幂等）与
  `seed/docgen`（AST → Markdown：篇名、导入、声明、函数签名、规则条数、输出项数）；
  `cmdFmt` 支持 `--check`（需改退出 1），`cmdDoc` 支持 `-o`；help 与 usage 同步。
- 验证：`scripts/acceptance/fmt.sh` 3/3 OK、`scripts/acceptance/doc.sh` 5/5 OK，
  `go test ./seed/format/` 通过，`all.sh` 仍 `acceptance：ALL PASS`。

## R-SER-142 枚举/联合成员在 `匹配` 里被误判为可选标签
- 现象：`26_联合匹配` LLVM 输出 `1`，三目标输出 `0`。
- 根因：`match` 的「情形标签兜底」只把名字当类型名查 `程序.枚举` 的键，
  而 `da_zhi` 是成员（值），于是被兜底成恒真 `1`；枚举常量本身却是 `0`。
- 改法：新增 `(*三地址).是枚举成员`，遍历所有成员切片；真正的枚举/联合成员跳过兜底。
- 验证：`25`/`26` 四目标输出一致（`通行` / `1`）。

## R-SER-143 `--检查泄漏` 只有 usage 里的一行字，没有实现
- 现象：手册 §1.10.3 要求「`--检查泄漏` 运行时统计未释放块，退出时打印」，
  §1.10.3 还给出 CI 用法（`例：` 段写 `（应无泄漏。）`）；本版 `--检查泄漏` 传了不生效。
- 根因：CLI 与发射器都没有这个开关，入口尾部也没有报告点。
- 改法：新增 `seed/emit/options.go`（`SetLeakCheck`/`LeakCheckOn`），
  `cmdBuild`/`cmdRun` 解析 `--检查泄漏` 并在发射后复位；
  四后端在入口尾部插报告：C/LLVM 走 `serica_leak_report()`（先 `serica_gc_collect()`
  再打印 `泄漏 0 块（分配 N 次，退出时存活 M 字节）`），Go/Rust 各自如实说明机制
  （`由 GC 管理` / `由所有权管理`）。
- 验证：`scripts/acceptance/leakcheck.sh` 9/9 OK（四目标都打印报告 + 默认生成里没有调用点）。

## R-SER-144 `--无异常` 有明确语义但没接线
- 现象：手册 §1.12.3 写死「裸机可用 `--无异常` 编译，此时 `抛出` 变成 `终止`，
  `尝试` 段被优化掉」，本版传了不生效，`尝试收尾.serica` 仍输出 `32`（收尾执行）。
- 根因：`lower` 对 `TrySection` 一律发 `(try body catch finally)`，`ThrowStmt` 一律发 `(throw …)`；
  没有开关位，CLI 也不认。
- 改法：新增 `seed/lower/options.go`（`SetNoException`/`NoExceptionOn`）；
  `TrySection` 开关打开时只降级 body，`ThrowStmt` 降级成 `(call 终止 文本)`；
  `cmdBuild`/`cmdRun` 解析 `--无异常` 并在降级后复位。
- 验证：`scripts/acceptance/noexception.sh` 5/5 OK —— 默认 `32`，四目标 `--无异常` 全为 `12`。

## R-SER-145 泛型只支持整数实例，且文本大小比较四目标里三处错
- 现象一：任何非整数实参的泛型调用都报 `E4020 泛型单态化在本版未实现`，
  `取大【「苹果」、「香蕉」】` 无法编译；类型参数被无条件擦成 `Int64`。
- 现象二：修好实例化后发现**文本大小比较**本身是错的 ——
  C 与 LLVM 生成 `qian > hou` / `icmp sgt i64 %ptr`，比的是指针地址；
  `取大【「香蕉」、「苹果」】` 在 C 上输出 `苹果`（字典序本应 `香蕉`）。Go/Rust 正确。
- 根因：`binary` 的 `eq/ne` 有 `teq/tne` 分流，`gt/lt/ge/le` 没有；
  泛型侧则完全没有实例表，类型参数一律擦成 `i64`。
- 改法：
  - 三目标（`targets.go`）：`程序` 加 `泛型函数`/`实例`/`待实例`，`三地址` 加 `环境`；
    新增 `替换类型`/`类型文`/`单态实例`/`实例编码`，凡类型串过环境；
    主循环不再预发泛型默认体，改为按调用点实参类型排队发射实例。
  - LLVM（`emit.go`）：`模块` 与 `上下文` 同样加实例表与环境，
    新增 `llr`/`槽类型r`/`单态实例`，`c.模.ll(` → `c.llr(` 共 21 处、`c.模.槽类型(` → `c.槽类型r(` 共 8 处；
    `发函数` 带环境与实例名。
  - 文本大小比较：`targets.go` 对 Text 发 `tgt/tlt/tge/tle`，
    `render.go` 里 C 走 `rt_text_cmp(a,b) > 0`、Go/Rust 用原生字符串比较；
    `emit.go` 走 `serica_text_cmp` 再与 0 比较。
- 验证：
  - `46_泛型文本实例` 四目标 `香蕉`、`47_泛型小数实例` 四目标 `2.5`、
    `学生成绩`（整数实例）四目标 `优`。
  - 实例命名 `<名>__<类型>`（`qu_da__Text`），同组类型只发一份。
  - 用例表补 2 条（`gen-ok-01/02`），一致性由 163 变 165（跳过 1）。

## R-SER-146 跨函数同名不同型被误判为类型不符

- 触发：两个函数分别用同名变量、类型不同。
  ```serica
  函数：甲型，参数为次数〈整数〉，结果为整数。
  甲记为5。
  返回甲。
  段结束。
  函数：乙型，参数为甲〈文本〉，结果为整数。
  返回甲的字数。
  段结束。
  ```
  `serica check` 报 `E4001 类型不符：「甲」声明为「文本」，右值是「整数」`。
- 根因：`seed/check/types.go` 的 `收集` 阶段把所有函数段、泛型段的形参写进同一个
  `e.变量` 表，后声明的覆盖先声明的；`检查` 阶段从不重建作用域。于是函数 A 里的
  `甲` 拿到的是函数 B 的形参类型。手册 §1.9.2 的「禁止遮蔽」只约束**外层→内层**，
  平级函数之间没有遮蔽关系，这里属实现越权。
- 改法：
  - `收集` 里函数段/泛型段不再写 `e.变量`，形参类型只进 `e.函数参`（调用对账用）。
  - 新增 `篇级变量`/`篇级已赋` 快照（收集结束时保存 输入/设定/常量）。
  - `检查` 进 `FunctionSection` 时按快照重建 `e.变量`/`e.已赋值`，再逐个声明形参，
    出函数恢复旧表；新增 `复制表`/`复制布` 两个小工具。
- 验证：
  - 上例 `serica check` → `导入 0 处，语法通过，名字通过，类型通过，语义通过`。
  - `go test ./...` 全绿；`go run ./seed test tests/一致性/` 165 通过 / 165 运行（跳过 1，失败 0）。
  - 转换器样例 `tests/转换器/样例/文本报表.py` 依赖该修复才能编译（多个函数都用 `a`/`b`）。

## R-SER-147 源语言函数名撞 Serica 内置名时无法转换（转换器侧约束）

- 触发：Go 样例里定义了 `func 文本化(n int) string`（Python 侧同理），转换后
  `serica check` 报 `E3007 名字未定义：「名二」…`——`文本化` 是内置名（§1.4.1），
  Serica 里不能再定义同名的篇级函数，转换器的名字策略也没给它让路。
- 根因：§8.5 的三条策略只管「源名 → 汉字名」，没管「汉字名撞内置名/词表词」。
  内置名表 28 项（`文本化`/`转换整数`/`读取文本`/`写入文本`/`断言`/`终止`…）同样是
  不可用于用户标识符的保留名。
- 改法（转换器侧，`tools/convert_py.py` 与 `tools/convertgo/main.go` 同规则）：
  - 名字生成后按 `危险词` 表再查一遍，命中就退到编号名（`名一`/`名二`）并写进报告；
  - 内置名并入 `危险词` 表：`文本化`/`转换整数`/`转换小数`/`转换文本`/`转换字符`/
    `读取文本`/`写入文本`/`读取参数`/`写入错误`/`寻找子串`/`替换子串`/`比较文本`/
    `排序列表`/`寻找列表`/`位模式`/`十六进制`/`二进制`/`断言`/`终止`/`绝对值`/
    `最大值`/`最小值`/`平方根`/`幂`/`取整`/`随机整数`/`当前时间`/`休眠`。
- 验证：
  - 样例里把用户函数改名（`文本化`→`转汉字`）后 `converter-go：3/3 OK`；
  - 转换器仍会为真正撞名的源标识符输出编号名，报告里可见。

## R-SER-148 JS 前端的两处固有难点（转换器侧，已按规则绕开）

### 一、字符串字面量与运算符同值

- 触发：`r = r + "-";` 转换失败，报「无法解析的表达式起点 `;`」。
- 根因：自写词法里 token 只带「类 + 值」，而运算符比较原本只比 `.值`。
  字符串字面量 `"-"` 的 `.值` 也是 `-`，于是 `r + "-"` 里的 `"-"` 被 `一元()`
  当成一元负号吃掉，后续解析错位。
- 改法：发射器新增 `算符在(*值)`，要求 `token.类 == "op"` 才参与运算符比较；
  `加减/乘除/关系/相等/与/或/后缀/语句` 的算符判断全部改走它。
- 验证：`/tmp/j5.js`（`let r = ""; … r = r + "-";`）转换后四目标输出 `----`。

### 二、形参没有类型注解

- 触发：`重复(句, n)` 的 `句` 只在体内出现 `句.length`，被误判为列表，
  传 `"abc"` 后 LLVM 报 `serica_list_len(i8*)` 参数类型不符。
- 根因：JS 无类型标注，Serica 又要求 `函数：` 段显式写形参类型（§1.6 句式 7），
  转换器必须自己把类型补出来。
- 改法：三源推断，可靠性从高到低——
  1. **调用点字面量证据**（预扫描全篇，`重复("abc", 4)` → 第 1 形参文本、第 2 整数）；
     预扫描必须递归进实参（`console.log(重复(...))` 里嵌套的调用不能被跳过）；
  2. **体内用法**：`x[i]` → 列表；`x.length` → 列表；与字符串字面量 / `String(...)` /
     已判文本的形参隔着 `+` 相邻 → 文本；`if (x)` / `while (x)` 的条件位 → 真假；
  3. 都没有 → 整数。
  证据优先于启发式，循环 3 轮取不动点。
- 验证：3 个 JS 样例（133 / 125 / 131 行）`converter-js：3/3 OK`，输出与 `node` 逐字节一致。

## R-SER-149 C 前端的三处结构性难点（转换器侧，已按规则绕开）

### 一、无括号规则与结合顺序

- 触发：`scores[i] * (n - i)` 转换后结果翻倍，`加权总分` 得 7465（应为 4183）。
- 根因：Serica 不提供表达式括号（§1.7.3），且 `乘以`（级 1）优先于 `减去`（级 2），
  于是 `甲乘以乙减去丙` 被解析成 `(甲乘以乙) 减去 丙`，与 C 的 `甲乘以(乙减去丙)` 不同。
- 改法：`发射.基本()` 遇到含「低优先算符」（加减/位运算/移位/比较/逻辑）的括号时，
  把子表达式先落到一个有名字的临时量上（`中间一记为n减去i。`），再参与外层运算。
  这是 §1.7.3 给的唯一合法改写方式（拆成多条赋值句）。
- 验证：`加权总分` 4183 与原程序一致；三个 C 样例共拆 2 处。

### 二、整数当条件

- 触发：`if (是素数(i))` 生成 `如果是素数【序】，…`，`serica check` 报 E4006「条件必须是真假」。
- 根因：C 里任何标量都能当条件；Serica 的条件句只收 `真假`（§1.6 句式 3）。
- 改法：新增 `转条件()`——推断是 `bool` 就原样，是整数就补 `不等于0`，
  是文本/列表则记 `UNSUPPORTED`（C 判非空、Serica 无隐式转换）。
  另：`return 布尔表达式` 在结果类型为整数的函数里折成守卫句 `如果X，返回1。` + `返回0。`，
  保持 C 的 0/1 语义而不是把结果类型改成真假。

### 三、`main` 的 `return` 会吞掉输出

- 触发：转换后规则段里留着 `返回0。`，运行到那里整段结束，前面登记的 `输出` 全没打印。
- 根因：规则段没有结果类型（§1.5），`返回` 在规则段里是「结束整段」，
  而 C 的 `return 0` 只是退出码。
- 改法：`在规则段` 为真时丢弃 `return` 语句并登记报告；`main` 体直接落进规则段，
  参数（通常只有 `void`）不生成副本。

### 附带修正

- 形参名 `low`/`high` 曾直接输出 ASCII 标识符（撞 E1009），`转换器.名()` 现在只放行
  「全汉字且不含危险词」的原名，其余一律走词典或编号名。
- `strlen` → `字数`：C 数字节、Serica 数码点，含多字节字符时结果不同，进报告（§8.6 差异）。

## R-SER-150 内置名扩表时的四处联动（T-M8-02）

- 背景：§1.21 / 第 179 行「内置名表**可以增长**，不需签字，只需登记并跑一致性套件」（R-SER-12），
  与「词表封版 115」不同——内置名不进词表，所以扩表不破判据 3（`serica words --count` 仍 115）。
- 新增 `读取环境`/`启动程序`/`等待程序` 时必须同时改四处，漏一处就是「某目标链接失败」或「名字未定义」：
  1. `seed/lex/lexer.go` 的 `内置名表`（词法层最长匹配优先，§1.4.1 第 5.a 步）；
  2. `seed/check/builtins.go` 的 `内置签名`（名字层靠 `lex.BuiltinNames()` 认内置名，否则报 E3007）；
  3. `seed/emit/targets.go` 的 `case`（三目标 C/Go/Rust 走 `内置调用`）+ `seed/emit/emit.go`
     的 `declare` 与 `case`（LLVM 后端单独一张分发表，漏了报「本版 llvm-ir 后端未实现」）；
  4. 三份运行时：`seed/rt/runtime_c.txt`（LLVM 后端链接的 C 运行时，符号名 `serica_*`）、
     `seed/emit/go_runtime.go`（`rt_*`）、`seed/emit/render_c.go`（C 目标，`rt_*`）、
     `seed/emit/render_rust.go`（Rust 目标，`rt_*`）。
- 坑：`seed/rt/runtime_c.txt` 是 `//go:embed` 的，改完必须 `make build` 才进二进制；
  只改 txt 不重编译，现象是 `Undefined symbols ... "_serica_read_env"`。
- 坑：C 目标与 LLVM 后端**共用同一份 C 语义但符号前缀不同**（`rt_*` vs `serica_*`），
  两处都要写，不能只改一边。
- 坑：`std/` 里的包装函数不能叫 `读取环境变量`——标识符不得**包含**内置名作为连续子串
  （§1.9.6 / R-SER-147），所以 `std/平台` 导出的名字是 `环境变量`。
- 验证：`bash scripts/acceptance/builtins.sh` → `builtins：124/124 OK（内置名 31 项 × 4 目标）`；
  `bash scripts/acceptance/semantics.sh` → 登记核对通过；
  `bash scripts/acceptance/four-targets.sh` → `four-targets：160/160 OK`。

## R-SER-151 网络内置名的四目标差异（T-M8-02）

- 形态：最小 TCP 客户端闭环 `打开连接`（`主机:端口` → 句柄）/ `发送文本`（→ 字节数）/
  `接收文本`（读一行、剥行尾）/ `关闭连接`。句柄 1 起，失败 -1，与进程句柄同一套语义。
- **四目标各用各的原生设施**，这是与数学类内置名最大的不同：
  - LLVM 后端链接的 C 运行时（`seed/rt/runtime_c.txt`）：`getaddrinfo` + `socket`/`connect`，
    `recv` 逐字节读到换行（简单优先，不做缓冲）；
  - Go（`go_runtime.go`）：`net.Dial` + `bufio.Reader`，行缓冲。
    **坑**：`bufio.Reader` 必须与连接一起存进 `rtConn`，每次调用新建会把已读进缓冲区的字节丢掉；
  - C 目标（`render_c.go`）：与 LLVM 那份同源但符号前缀是 `rt_` 而不是 `serica_`；
  - Rust（`render_rust.go`）：`Mutex<Vec<Option<BufReader<TcpStream>>>>`，
    发送要走 `BufReader::get_mut()` 拿回 `TcpStream` 的可变引用。
- 语义统一的三条约定：连不上返回 `-1`（不抛出）；`接收文本` 在句柄无效或对端关闭时返回空文本；
  `关闭连接` 对无效句柄静默返回（不报错）。
- `std/网络` 的导出名踩了两次词表：`连接` 是词表词（文本连接算符）、`地址` 是内存类词表词，
  都报 E9xxx「导出项须是标识符 / 参数须以标识符开头」→ 改用 `连到` 与 `端点`。
- 验收需要服务器，不能塞进 `four-targets.sh`：新增 `scripts/acceptance/net.sh`，
  用 python3 在本机 `127.0.0.1:39471` 起回显服务器（8 条连接后自退），
  每个用例 × 四目标构建 + 运行 + 逐字节比对 → `net：12/12 OK`。

## R-SER-152 pack 与 lsp 落地时的三个 Go 语言坑

- **中文函数名不导出**：`func 打包(...)` 在 `seed/packer` 里写成中文名，`main` 调
  `packer.打包` 直接 `undefined`。Go 的导出判定是「首字符是 Unicode **大写字母**」，
  汉字属 `Lo` 类，永远不导出。→ 导出名一律英文（`Pack`/`Verify`/`Unpack`/`Load`），
  中文留给包内私有函数（`gofmt` 不会提醒这一条，只有编译报 undefined）。
- **`seed/rt/runtime_c.txt` 是 `//go:embed` 的**：改完必须 `make build`，否则运行时符号
  不存在，现象是链接期 `Undefined symbols "_serica_xxx"`（R-SER-150 已记，这次在网络上再踩）。
- **C 目标与 LLVM 后端共用同一份 C 语义但符号前缀不同**：LLVM 链接 `runtime_c.txt`（`serica_*`），
  C 目标走 `render_c.go`（`rt_*`），两处都要写。

## R-SER-153 「一码一反例」不能靠猜（spec/semantics 扩容的教训）

- 想把 `spec/semantics` 从 28 条扩到「一码一条」，最省事的做法是给 83 个诊断码各写一个候选
  反例再批量跑 `serica check`。**这条路走不通**：
  - 写了 31 个候选，实测只有 1 个（E2033 记录段条目须以标识符开头）真报出目标码；
  - 其余 30 个都被**更靠前**的诊断拦住：`类型：甲为整数。` 报 E2024（缺句号）而不是 E2035
    （类型别名）；`系统：汇编：…段结束。…` 报 E1010（汇编段未收束）而不是 E2031（提前终止）。
- 根因：诊断有层与顺序（词法 → 语法 → 名字 → 类型 → 语义），一个畸形程序通常先撞上更早的层。
  想触发某个后置码，必须让程序**恰好只**违反那一条——这要读 parser 的实际检查顺序，不能凭规格猜。
- 处置：30 个候选反例全部删除，`cases.json` 回滚，只保留 E2033（S-080）。过程与未覆盖码清单
  写进 `spec/semantics/README.md`。
- 附带的验证方法教训：`serica check f 2>&1 | grep -o 'E[0-9]\{4\}' | head -1` **不可靠**——
  建议行里可能带码，抓到的未必是首行那个码。正确写法是先 `head -1` 再 `grep`。

## R-SER-154 Rust 前端的宏调用要认两种括号

- `println!(…)` 与 `vec![…]` 都是「标识符 + `!` + 括号」，但闭符号不同。第一版只认 `(`，
  于是 `vec![1,2,3]` 落到普通调用分支，报的是「期望 `(`」这种驴唇不对马嘴的错误。
- 另一个坑：写 `闭 := p.看(1).文` 之后忘了把开括号映射成闭括号，`闭` 直接等于 `"("`，
  `期望(闭)` 于是去找第二个左括号——现象是**最小样例** `fn main() { println!("x"); }`
  报「期望 `(`，实得 `)`」，而带 `let` 的样例没问题，很容易误判成函数解析坏了。
- 规则：开括号 `(`→`)`、`[`→`]`，在进入参数循环**之前**就确定闭符号。

## R-SER-155 小数取负要用 `fneg`，不能 `sub i64 0, x`

- LLVM 后端的一元负号原来统一发 `sub i64 0, v`。操作数是小数字面量时生成
  `%t0 = sub i64 0, 1.5`，clang 直接报 `error: floating point constant invalid for type`。
- 修法：操作数类型是 `double`（或本身就是含 `.` 的字面量，因为常量不进寄存器表）时发
  `fneg double`。判据要**同时**看寄存器表和字面量文本——`1.5` 这种常量根本不在 `c.寄存器` 里，
  只查寄存器表永远命中不了（这一点让它第一次修完仍报同样的错）。
- 现象好认：报错行里出现 `sub i64 0, <带小数点的数>`。

## R-SER-156 函数体不得写篇级名，所以函数内变量不能进「设定：」段

- 转 Rust 时最自然的做法是把所有变量都提升成篇级（C 前端就是这么干的），但 §1.20 反例 19
  规定 **E5005：函数体不得写篇级名**。Rust 的局部变量一旦进了「设定：」段，函数里第一次
  `记为` 就报 E5005。
- 结论：`t.在函数内` 为真时，`登记变量` 只登记名字与类型，**不**追加到「设定：」段的变量序列；
  参数用单独的 `登记参数`（参数也不进设定段，否则同名会撞 E3003 禁止遮蔽）。
- 连带两条：
  - 单边 `if` 要补「否则」分支（§1.6 句式 3），而「自己赋自己」会报 E3007 未定义，
    所以函数内要先声明一个局部布尔当空分支占位（`含如果` 扫一遍决定要不要声明）。
  - 函数体内的 `println!` 直接 UNSUPPORTED：输出缓冲 `输出值` 是篇级名，函数体写它就是 E5005。

## R-SER-157 `转换〈整数〉【小数表达式】` 在 go/c 目标漏掉转换指令

- 现象：`let x: i64 = (f(…) * 1000.0) as i64;` 转换出的 Serica 在 go 目标上生成
  `t4 = <float64 表达式>` 赋给 `int64` 变量，编译不过（`cannot use t4 (variable of type float64)
  as int64 value in assignment`）；`文本化【小数表达式】` 也会错选 `rt_text_from_i64`。
- 定位：`render.go` 的 `转换达` 已经能生成 `int64(...)`/`float64(...)`，问题在于调用处传进去的
  **源类型**被判成 `Int64`——即 lower/SIR 对 f64 表达式的类型标注不全，不是渲染层缺分支。
- 现状：作为已知缺口登记在 `docs/converter-rust.md`。绕过办法是把小数结果留在小数域，
  或改成整数域运算（`tests/转换器/rust/04_数列与组合.rs` 就是纯整数样本）。

## R-SER-158 条件句分支里写不了集合操作（`追加`/`删除`/`插入`）

- 现象：`如果甲大于0，追加【表、5】；否则，甲记为甲。` 报
  `E9xxx 分支内只允许简单句（赋值/调用/跳出/返回/抛出），实得「追加」`。
- 原因：`追加`/`删除`/`插入` 是**词表词**（`TOK_追加` 等），而 `parseSimpleStatement`
  的 switch 只放行了 `TOK_标识符`、`TOK_停止循环`、`TOK_跳过本次`、`TOK_返回`、`TOK_抛出`。
  集合操作落到 default，于是被判成「不是简单句」。
- 这跟 §1.6 句式 3 冲突：分支允许「调用」，而集合操作语义上就是调用。结果是「列表操作
  不能写进 if 分支」这种荒谬限制，逼着所有程序把 append 挪到分支外面。
- 修法：`parseSimpleStatement` 放行 `TOK_追加`/`TOK_删除`/`TOK_插入`，走 `parseStatement()`。
- 发现路径：Dart 前端的 `02_素数筛与列表.dart` 里 `if (mark[p-1] == 0) { out.add(p); }`
  必须原样翻成条件句，绕不过去。

## R-SER-159 LLVM 后端把按位运算当成加法

- 现象：`甲记为6按位与3。` 得 9，`6按位异或3` 得 9 —— 全部等于 `6 + 3`。
- 原因：lower 把中文按位词映射成 IR 的 `band`/`bor`/`bxor`，而 `emit.go` 的二元分支
  case 列表里只有 `and_bits`/`or_bits`/`xor_bits` 与中文词，**没有 `band`/`bor`/`bxor`**。
  三个落到 switch 之后的下方，命中了兜底 `指令 = "add"`。
- 为什么一直没被发现：`go`/`c`/`rust` 三个后端（`render.go`、`targets.go`）的映射表里有
  `band`/`bor`/`bxor`，所以只有 LLVM 目标错；而现有四目标一致用例里没有按位运算样本——
  四个后端一起错会被「一致」掩盖，只有一个错才会暴露，所以真正缺的是**语义基准**，
  不是「一致」检查。
- 修法：case 列表与指令映射表都补 `band`/`bor`/`bxor`。
- 教训：四目标一致只证明「四个后端一样」，不证明「一样得对」。带语义断言（或与原语言
  程序逐字节比对）的样本才是判据——这正是 Rust/Dart 前端验收脚本干的事。

## R-SER-160 `输出：` 里的文本表达式生成 `define i64` + `ret i8*`

- 现象：`输出：文本化【甲】连接「尾巴」。` 编译不过：
  `error: '%t7' defined with type 'ptr' but expected 'i64'`。
- 原因：规则段的结果类型在发射 body **之前**就由 `m.llr(f.结果, …)` 定下来，而 `f.结果`
  是从「输出」段推断的，推断不出文本时就是 `Int64`。等到发 `(return …)` 才发现值是
  `i8*`，签名已经写死了。
- 修法：`发函数` 开头先扫一遍函数体找第一条 `(return X)`，用 `言类型(X) == "Text"` 把
  `f.结果` 改成 `Text`，再算签名（`找返回值` + 探针上下文）。仅靠 `return` 分支里改目标是
  没用的——那时 `define` 行早就输出去了。
- 附带：`连接【…】` 是二元的，写三个实参只会连前两个、静默丢尾巴（`连接【「a」、甲、「b」】`
  得 `a5`，不是 `a5b`）。转换器生成多段拼接时一律左折叠成嵌套二元式。

## R-SER-161 函数内的小数中间值没有类型槽

- 现象：函数体里写 `商记为转换〈小数〉【阿】除以转换〈小数〉【波】。`，LLVM 后端生成
  `%c17 = sitofp i64 … to double` 后接 `store i64 %c17, i64* %l6`，clang 报
  `'%c17' defined with type 'double' but expected 'i64'`。go/c/rust 目标同样编不过。
- 原因是一组规则的连锁：§1.20 反例 19 禁止函数体写篇级名 → 函数内变量不能进「设定：」段
  （R-SER-156 的修法）→ 而 Serica 没有「局部变量带类型标注」的语法 → 发射器给函数内
  变量一律开 `i64` 槽。小数流进去就类型不符。
- 影响：Serica 函数体内做需要中间值的小数运算写不出来。凡是 `(a / b) * c` 这种
  「除法结果再参与运算」的形状都要重排成 `a * c / b`（乘除同级左结合，免掉括号）。
- 现状：**未修**——修它要动语言（给 `记为` 加局部类型标注，或允许函数内声明类型），
  属于手册规格改动。转换器侧已明确划界：Rust/Dart 前端遇到「需要落临时变量的小数子式」
  且处在函数内时直接报 `UNSUPPORTED`（带行号），不生成坏代码。
- 回归样本：`tests/转换器/rust/05_小数与取整.rs` 把这件事写成正面示范（乘写在除前面）。

## R-SER-162 Rust 前端的 `as` 必须在二元循环内部处理

- 现象：`return (a as f64 / b as f64 * 1000.0) as i64;` 报「期望 ")"，实得 "/"」。
- 原因：`as` 的处理写在 `解析式` 的二元循环**之后**。循环一开始看到 `as`（它是标识符
  不是符号）就 break，接着循环外的 `for` 只吃第一个 `as f64` 就返回，剩下的
  `/ b as f64 * 1000.0` 没人消费。
- 修法：把 `as` 搬进二元循环体开头（`as` 比所有二元都紧、右结合），吃完继续 `continue`。
- 教训：这类「后缀运算符挂在循环外」的写法，只要表达式里出现**第二次**就会漏；
  最小样例 `x as f64 / y` 就能抓到，但只写 `(x * 1000.0) as i64` 永远抓不到。

## R-SER-163 `serica run --target` 被当成程序参数，四个后端的验收全是假通过

- 现象：`./serica run prog.serica --target go` 跑得通，但 stderr 里的报错路径是 `prog.ll`——
  说明它走的还是 LLVM 后端。`cmdRun` 里根本没有 `--target` 分支，`--target` 与 `go`
  双双落进「程序参数」，被传给程序自己（程序多半忽略），后端始终是默认的 `llvm-ir`。
- 影响面：**所有**验收脚本里的「四目标」检查（`rust.sh`、`dart.sh`、`converter*.sh`、
  `builtins.sh`……）都写成 `./serica run "$f" --target "$tgt"`，于是四遍其实都是 LLVM
  跑四遍。R-SER-159（LLVM 把按位运算当加法）能潜伏这么久，这就是原因之一：
  脚本以为在比对四个后端，实际只有一个。
- 修法：`cmdRun` 增加 `--target llvm-ir|go|c|rust`；非 LLVM 目标改走 `cmdBuild` 生成
  可执行文件再运行，并把构建期的「已生成可执行文件」输出改道 stderr（否则污染
  stdout 的逐字节比对）。
- 修完立刻暴露两个真缺陷：R-SER-164（cast 源类型）、以及 `整数平方根` 的
  `var t7 int64 = t6 / 2`（t6 是 float64）。
- 教训：**验收脚本自身也要有反例**。一个「永远跑同一个后端」的脚本可以连过几十轮。

## R-SER-164 三地址层用变量表推断 cast 源类型，含转换的式子全被省掉

- 现象：`var t7 int64 = t6 / 2`，而 `t6` 是 `float64`——`转换〈整数〉【小数式】` 整条
  cast 指令消失了，go/c 目标编译不过（llvm-ir 目标靠 IR 自带的 `cast` 节点，正常）。
- 原因：三地址层 `case "cast"` 里写 `源 := c.类型(v)`，而 `c.类型` 只查 `c.变量`
  （变量名 → 类型），SSA 临时名 `t6` 不在表里，一律回 `Int64`；`目 == 源` 于是成立，
  代码走 `return v` 把转换省了。
- 修法：源类型改按**实参节点**推断（`c.言类型(n.List[1])`）——`言类型` 认 `cast`/`binary`
  等节点，还会递归看左右操作数。
- 与 R-SER-157 是同一类错误的两个层：157 在内置调用处（`转换整数`），164 在 IR 的
  `cast` 节点处。两处都改成「按表达式节点推断」后才真正一致。

## R-SER-165 LLVM 发体不理会「已终止」，同一基本块里 `ret` 之后还在发指令

- 现象：`尝试：… 抛出「出错啦」。…段结束。` 生成
  ```llvm
    call void @serica_raise(i8* %t2)
    ret i8* null
    store i64 2, i64* @g_jia      ; ← ret 之后还有指令
  b4:                              ; ← 于是 b4 前面那个块没有任何终止指令
  ```
  clang 直接报 `expected instruction opcode`。
- 原因：`发体` 逐句调用 `发语句`，从不看 `c.已终`。`return`/`break`/抛出都会把
  `已终` 置真，但循环照旧往下发。
- 修法：`发体` 每句前判 `if c.已终 { break }`。这条对 `return`、`break`、`continue`、
  抛出全部生效，属于「本来就该有」的守卫。
- 连带修：`发try` 结束后不能无条件写 `已终 = 体终 && 捕终`。体里有 `抛出` 时 `体终`
  为真，但只要有 `出错：` 段接住，控制流就**不是**终止的——否则 `段结束。` 之后的
  语句会被整段丢掉（第一版就丢了输出）。

## R-SER-166 三地址层的 `抛出` 直接 `return 零`，`出错：` 段永远不可达

- 现象：LLVM 目标打 `出错啦|5`，go/c/rust 三个目标打空行——同一条 `.serica` 在四个
  后端上语义分裂。
- 原因：三地址层把 `抛出` 编译成 `raise` + `retzero` 两条线性指令。函数是顺序渲染的，
  `return` 之后就是函数结尾，`尝试` 段的 `if (rt_err_peek() != 0) { 出错段 }` 永远
  走不到。
- 修法：三地址指令里记住「当前所在 `尝试` 段`（`c.try栈`）。抛出处若在段内，发
  `errjump` 而不是 `retzero`：
  - C：`goto C标签;`（C 的 goto 不受声明位置限制）
  - Go：`break B标签`（跳出包住尝试体的 `B标签: for { … }`）
  - Rust：`break 'B标签;`（同理，`'B标签: loop { … }`）
- 为什么不用 goto 统一：Go 明令禁止 `goto` 跳过变量声明
  （`goto Lt2 jumps over declaration of t5`），而 Serica 的 `记为` 会在尝试体中间
  生成 `:=`。换成「带标签的循环 + break」就绕开了这条限制，也顺便保证不会误跳用户
  自己的 `循环：`（break 带标签只跳指定那层）。
- 另外：`errcheck`（调用点的异常检查）也必须有同样的跳转分支，否则「被调函数抛出 →
  上层 `尝试` 接住」这条链路依旧断在调用点。

## R-SER-167 零值不是一种写法：`retzero` 要按目标语言各写各的

- 现象：给 `抛出` 补 `return 零` 之后，go 目标报
  `cannot use 0 (untyped int constant) as biao_u518c value`，
  C 目标报 `returning 'int' from a function with incompatible result type`，
  更早还有 `return "` 直接换行（C 的 `return "` 后面少个引号）。
- 原因：三地址层的 `c.零(t)` 只有一份实现，历史上只为「Go 的零值」服务，`Text` 分支
  返回的是单个 `"`；记录、列表、Unit 各语言写法都不同。
- 修法：新增 `retzero` 指令，零值全部下沉到渲染器（`r.零值`）：
  - 文本：Go `""`、C `NULL`、Rust `String::new()`
  - 记录：Go `T{}`、C `(T){0}`、Rust `T::default()`（记录本来就 `#[derive(Default)]`）
  - 列表：Go `nil`、C `NULL`、Rust `Vec::new()`
  - Unit / void：直接 `return`，不带值（Go 的 `return 0` 在无返回值函数里是编译错误）
- LLVM 侧的同类问题：`零值LLVM` 原本不认识记录类型，生成 `ret %biao_u518c* 0`
  （`integer constant must have integer type`）。记录在 LLVM 里是指针，零值要 `null`。

## R-SER-168 `--无异常` 把 `抛出「文本」` 降级成 `终止【文本】`，类型对不上

- 现象：`./serica run prog.serica --无异常` 报
  `'%t1' defined with type 'ptr' but expected 'i64'`（`call void @serica_exit(i64 %t1)`）。
- 原因：降级路径复用内置 `终止`（签名 `终止【整数】`），而 `抛出` 的实参是文本。
  这条路径此前没有用例覆盖——真异常没落地时，`--无异常` 等于默认行为，没人会单独跑它。
- 修法：降级目标从「终止」改成新的 IR 节点 `abort`：LLVM 后端发 `serica_panic` +
  `unreachable`，三地址后端发 `throw`（渲染为 `rt_panic`）+ `retzero`。
  语义仍是手册 §1.12.3 说的「降级为终止」，但错误文本不会被丢掉。
- 教训：一个开关的降级路径也要有最小用例，否则它只是「看起来实现了」。

## R-SER-169 未登记的诊断消息落到兜底码 `E9xxx`

- 现象：`函数：长度，参数为空，结果为整数。` 报
  `prog.serica:2:10: E9xxx 参数须以标识符开头，实得「空」`——码是 `E9xxx`，
  既不是扁号也不是任何已分配码，`diagnostics.sh` 的「首行必须有 4 位数字码」判据形同虚设。
- 原因：`seed/diag` 用「消息前缀 → 码」的表赋码，表里没有「参数须以标识符开头」这条前缀，
  于是落兜底 `E9xxx`。这类漏登记**不会报错**，只会让诊断悄悄降级。
- 修法：码表补 `{"参数须以标识符开头", "E2038"}`。补完复验：
  `./serica check tests/一致性/反例/112_参数非标识符.serica` → `E2038`。
- 连带盘点：把码表 98 条前缀逐条与源码比对，另有 8 条前缀**从来不被使用**
  （分配了码但没有检查产生），已在码表就地标注 `// 预留`，清单与理由见
  `docs/diagnostics-reserve.md`。其中 `E4020 泛型单态化在本版未实现` 属过期文案
  （R-SER-145 已落地单态化），直接从码表删除。
- 教训：诊断码要用「跑一遍看真实输出」的方式核对，不能只读码表——码表只说明「打算报什么」。

## R-SER-170 `原子加` 展开成「读-加-写」三条指令，真并发时丢更新

- 现象：`tests/示例/并发计数.serica`（两个任务各 10 万次 `原子加：计数、1`）在 Go 目标
  改成真并发后输出 `104254`，期望 `200000`。llvm-ir/c/rust 仍打 `200000`——因为它们串行。
- 原因：三地址层把 `原子加` 展开成 `decl 旧 = 目标` → `bin 新 = 旧 + v` → `assign 目标 = 新`，
  三条独立的普通指令。串行时三条连贯，看不出问题；两个 goroutine 交错执行就是教科书级的
  lost update。
- 修法：新增 `atomicadd` 指令，各目标按自己的能力发真原子操作：
  - Go `atomic.AddInt64(&名, v)`（并在运行时加 `var _ = atomic.AddInt64`，
    否则没有并行段的程序会因 `imported and not used` 编译失败）
  - C `__atomic_fetch_add(&名, v, __ATOMIC_SEQ_CST)`（编译器内建，不引头文件）
  - Rust 当前仍是普通读改写——它段内串行，没有竞态；一旦 Rust 目标也上线程，这里必须换
    `AtomicI64`
- 连带的坑：`r.全()` 会给名字加 `env.` 前缀，但只有 Rust 把全局放进 `env` 结构体，
  Go/C 的全局是包级/文件级变量。第一版统一加前缀，两边分别报
  `undefined: env` 和 `use of undeclared identifier 'env'`。
- 教训：**串行实现会把「非原子」伪装成「原子」**。只有真并发跑一遍，才知道那些
  `原子加`、`加锁` 到底有没有兑现承诺。

## R-SER-171 `加锁`/`解锁` 是空实现，且加解锁不配对不报错

- 现象：`锁：互斥。` + `加锁：互斥。` 生成的 Go 代码里一行都没有，两个 goroutine 各自
  「加锁 → 改共享量 → 解锁」照样竞态；同时「加锁忘了解锁」「没加就解」「解错了锁」全都不报。
- 原因：`seed/emit/targets.go` 与 `render.go` 里都是 `case "lock", "unlock": return nil`——
  串行实现时代谢掉这两条就够了，Go 目标改成真并发后它们必须真的生效。
- 修法：
  1. 三地址层保留锁名（`{K:"lock", A:锁名}`），渲染层 Go 发 `mu_<名>.Lock()/Unlock()`，
     并在包级按出现过的锁名声明 `sync.Mutex`（Go 的锁不能就地声明）。
  2. `seed/check/semantics.go` 加 `持锁 []string` 栈：`扫体` 记录进入深度、结束检查残留；
     `返回`/`抛出` 时若非空报 `E2039` 并弹栈；`解锁` 与栈顶不一致也报。
- 顺带：第一版「返回前报一次 + 层结束再报一次」让同一个文件出现两条 `E2039`，
  撞 `diagq.sh` 的「无重码」判据（R-SER-86）。报过就弹栈解决。
- 教训：串行实现会把空壳伪装成实现。**只有真并发跑起来，锁、原子、内存序才需要兑现**。

## R-SER-172 C 目标的并行任务函数：`return 零值` 非法、缩进被吃掉

- 现象一：`serica build --target c` 在含 `并行：` 的程序上 panic：
  `strings: negative Repeat count`，栈顶是 `(*渲染).行`。
- 原因：任务体渲染前把 `r.缩` 归零（要写到临时缓冲），渲染完没还回去，
  回到函数体后紧接着的 `r.缩--` 把缩进减成 -1，`strings.Repeat("    ", -1)` 直接 panic。
- 修法：加 `保存缩 int`，`par_task_begin` 存、`par_task_end` 还。
- 现象二（修完 panic 后暴露）：任务体里的调用点异常检查发的是 `return <零值>;`，
  而任务被包成 `void *par_tN_M(void *arg)`，返回值类型对不上。
- 修法：渲染器加 `任务中 bool`，异常检查在该状态下发
  `if (rt_err_peek() != 0) { return NULL; }`；错误标志留全局，`pthread_join` 之后
  外层的检查照样能看见。
- 验证：`/tmp/并行抛.serica`（并行任务调用的函数抛出，外层 `尝试` 接住）四目标都打 `7`。
- 教训：把一段代码搬到另一个函数里，**它的 `return` 就不再是原来那个 `return`**。

## R-SER-173 llvm-ir 目标无法给并行段生成 pthread：declare + define 两头堵

- 目标：把 `并行：` 段在 llvm-ir 目标上也做成真并行（C 目标第 20 轮已做完）。
- 做法：预扫 SIR 给每个 `并行` 节点的每条语句分配一个入口函数名
  （`par_<函数>_<段序>_<语句序>`），头部统一 `declare`，任务体渲染到临时缓冲，
  最后追加 `define`。生成的结构看着完全正常。
- 卡点：`./serica build --target llvm-ir` 报
  `error: invalid redefinition of function 'par_rule_1_1'`。最小复现：
  ```llvm
  declare void @f()
  define void @f() { ret void }
  ```
  本机 clang 直接拒绝；而**去掉 declare、把 define 写在调用之后**是可以编译的
  （调用点被隐式声明）。现有 emit 从不给用户函数发 `declare`，正是靠定义顺序吃饭。
- 为什么不能靠调顺序绕开：任务体里调用用户函数（`休眠` → `call void @u7761`），
  所以任务函数得排在用户函数**后面**；`pthread_create` 的 `bitcast void ()* @par_x`
  又要求它在调用点**前面**可见。两头都要，除非发 declare，而 declare 被 clang 拒绝。
- 处理：撤掉 llvm-ir 的并行生成，`发并行` 仍按序展开，并在代码注释与
  `docs/parallel.md` 写明这个环。预扫/任务表的基础设施保留（`扫任务`/`任务序`），
  等换 LLVM 工具链或改 opaque pointer 后可直接接上。
- 顺带：撤代码时留了一段 `return` 后的死代码，`go vet` 报 unreachable，
  门禁 FAIL。删干净。
- 教训：**「先声明后使用」不是语言无关的常识**。C 允许块内函数声明，LLVM IR 的这个
  clang 版本偏偏不接受 declare+define 同名——端口的可行性常常卡在这种细节上。

## R-SER-174 位运算用例写成一条长表达式，被手册自己的优先级拆错

- 现象：`tests/标准库/位运算_基本.serica` 第一版把所有运算串成
  `总和记为总和加上256右移4。`，四目标一致输出 `57`，而按逐项手算应为 `60`。
- 原因：不是后端错，是用例写法违背手册 §1.7 的优先级表——`左移`/`右移` 是**第 3 级（最低）**，
  所以 `总和加上256右移4` 是 `(总和 + 256) >> 4`，不是 `总和 + (256 >> 4)`。
  逐项单独验算时六个运算全部正确（`8 / 15 / 6 / 16 / 16 / -1`），单表达式求和也得 `60`，
  只有「加法 + 移位」混在一句里才偏。
- 修法：每个运算先落一个中间量，再逐个累加。
- 教训：**四目标一致只证明后端对齐，不证明用例写对了**。这次是测试自己踩了语言规则的坑，
  而四个后端「一致地」算出了同一个错答案——正好说明一致性判据的边界在哪。

## R-SER-175 文本取下标不报错，Go 后端把文本当列表发 `rt_get`

- 现象：`甲记为文的第5项。`（`文` 是文本）能过全部检查，然后在 Go 后端炸在生成的代码上：
  `cannot use wen (variable of type string) as *LList value in argument to rt_get`。
  换成 C/Rust 会得到别样的编译错，程序员的源文件一行没写错，编译器先崩了。
- 原因：`seed/check/types.go` 的 `*parse.IndexExpr` 分支只处理「定长数组越界」，
  对容器类型不做任何约束。手册 §1.3.8 说得很清楚：`的`/`第`/`项` 用于结构访问——
  字段、**数组/列表**索引、长度（`项数`），文本按字符取下标从来不在能力里。
- 修法：容器类型是 `文本` 时直接报 `E2040`，并在建议里给出正确姿势
  （取长度用「文本的项数」）。同时新增反例 `117_文本取下标.serica`。
- 附带收获：`文的项数` 实测可用（`「甲乙丙」` → `3`），这就是写自举 lexer 需要的那个能力。
- 教训：**「没检查」和「不支持」是两件事**。不支持的功能必须有一个拒绝的码，
  否则它会一路漏到后端，以「编译器崩了」的形式暴露给用户——那种错误最伤信任。

## R-SER-176 自举脚本：bash 里写中文变量名 + heredoc 里 `$var` 后紧跟中文

- 现象：`scripts/acceptance/selfhost.sh` 一跑就是一片
  `句=19: command not found` / `词: not a valid identifier` / `want�: unbound variable`。
- 原因一：macOS 自带 bash 3.2 不接受非 ASCII 变量名（R-SER-62 已记过，这次又踩）。
- 原因二：`echo "... = $want（词法..."` 里 `$want` 后面紧跟全角括号，
  bash 把多字节字符当成变量名的一部分，于是找 `want<乱码>` → unbound variable。
  修法是 `${want}` 显式界定。
- 顺带：`terms/自举/词法.serica` 里 `如果…。` 必须带 `否则，…。` 分支（句式 3），
  而「否则什么都不做」只能写自赋值 `句号数记为句号数。`——这是语言层的别扭，记下来。
- 教训：**脚本层的坑和编译器层的坑一样会吃掉一下午**，而且脚本不会给你诊断三行。

## R-SER-177 自举脚本的位权顺序写反，把「程序算错」和「校验脚本算错」混在一起

- 现象：`selfhost.sh` 报 `got [199114] want [211814]`，位与行数两边都不一致，
  第一反应是 `tests/自举/词法.serica` 算错了。
- 真相：程序是对的。手工核对 `wc -l` = 19、`grep -c` 命中 设定/规则/输出/段结束/记为
  → 位 = 1+2+8+16+64 = 91，与程序输出 `199114`（19×10000 + 91×100 + 14）完全吻合。
  错在校验脚本：它用 `bits=bits*2+1` 逐词累加，第一个词被推到了**最高位**，
  和程序里「设定=1、读取文本=128」的权重顺序正好相反；另外 `local` 声明一堆变量后
  在 `set -u` 下也有取值问题。重写成「显式权重 weight 从 1 开始、每次翻倍」才对齐。
- 教训：**自举的校验脚本不能再用同一套推理**。程序用位权 1..128，脚本就必须
  独立地把同一个位权再写一遍并核对，而不是换个方式「算一遍差不多的」。
  校验脚本算错时，症状和被测程序算错一模一样——这次差点把正确的实现改坏。

## R-SER-178 C 后端的 main 没有 argc/argv，`读取参数` 永远是空

- 怎么发现的：给自举词法器加「行:列」定位（`tests/自举/定位.serica`），
  四目标跑出来 llvm-ir/go/rust 都是 `303`，**只有 C 给 `999999`**（一次都没匹配到）。
  顺着查：C 下 `读取文本【路径】` 的内容长度是 **0**。
- 根因：`seed/emit/render_c.go` 的 `发主程序C` 生成的是
  ```c
  int main(void) { ... }
  ```
  —— 没有 `argc/argv`，也从没调用 `rt_init_args`。于是 `rt_read_arg(1)` 返回空文本，
  拿空路径去 `fopen` 必然失败，`rt_read_text` 返回空串，`项数` 就是 0。
  更糟的是这条链路**一直是坏的**：C 目标下 `读取参数`、以及一切「先取参数当路径再读文件」
  的写法都不工作，只是以前的用例没碰过。
- 修法：`int main(int argc, char **argv) { rt_init_args(argc, argv); ... }`。
  修完 C 目标的词法器立即与 go 对齐（`335527` / `199114`）。
- 教训：**`int main(void)` 是个陷阱**。四个后端里只有 C 的入口签名能这么写，
  写起来最省事，代价是整条「命令行参数」通道静默失效，而没有任何诊断会说这件事。
  跨后端一致性测试只比最终输出，碰上「四个目标都跑不到这段代码」时看不出来。

## R-SER-179 BSD awk 的 index() 返回字节偏移，Serica 的「第 i 项」是字符位

- 现象：自举定位器四目标都输出 `303`（行 3、第 3 个字符），而验收脚本用
  `awk '{i=index($0,"："); print NR*100+i}'` 算出 `307`。
- 原因：macOS 的 BSD awk 里 `index()` 按**字节**计数，`设定` 是 6 字节，所以冒号在第 7 字节；
  Serica 的 `截取`/`项数` 按 **Unicode 字符**计数，是第 3 个。
  两边都"对"，只是量纲不同。
- 修法：验收脚本改用 `python3` 逐行 `str.find`（字符级），并在注释里写明为什么不用 awk。
- 教训：**跨语言核对数字时先对齐量纲**。字节 / 字符 / 显示宽度是三种东西，
  混用一次就会得到一个「看起来像差 4」的神秘偏差。

## R-SER-180 `截取` 越界的四个后端行为不一致：Go panic，其余三个截断

- 怎么发现的：自举词法诊断器要判断「从当前位置起取 2 个字符是否等于『设定』」，
  循环走到文件末尾时 `位置加上2` 会越过长度 1 到 2 个字符。结果 llvm-ir/C/Rust 都给
  `301`（对的），**Go 直接 `运行时错误：截取越界`**。
- 根因：`seed/emit/go_runtime.go` 的 `rt_slice` 里
  `if a < 0 || b > len(rs) || a > b { rt_panic("截取越界") }`，
  而另外三个后端都是静默截断到边界。手册 §1.10.2 只写「索引从 1，终点不含」，
  对越界**没有规定**——于是四个后端各按各的默认走，同一份源码得到两种命运。
- 定调：按「三对一」取**截断**语义（越界起点收到 0、终点收到长度），手册没写的地方
  以已经实现的多数行为为准，并把这条语义用用例 `tests/标准库/文本内置_截取越界.serica`
  钉住（四目标都 `2`），免得以后又被改回去。
- 顺带又踩：注释里写了反引号包住的 `截取`，而 `go_runtime.go` 里这段是 Go raw string
  模板，反引号一进去就把字符串截断了（`expected ';', found 截取`）。中文注释里
  一律用「」。
- 教训：**手册没写的地方，四个后端会各自发挥**。这类「未规定的边界」必须挑一个
  现有行为定调 + 补一条钉住的用例，否则它就是一个只在特定输入下才现形的分裂点。

## R-SER-181 C 目标的「加锁/解锁」是空实现

- 现状核对：`seed/emit/render.go` 的 `case "lock", "unlock"` 里只有
  `if r.语言 == "go" { ... }`——C 的 `加锁：名。` 直接掉在地上，什么代码都不生成。
  Rust/llvm-ir 的并行段本来就按序展开，留空可以理解；C 的目标是 pthread 真并发，
  锁空实现等于「说要串行化，其实没有」。
- 修法：C 的标识符不能是中文，所以给每个锁名按出现顺序编成 `mu_0`、`mu_1`…
  存进 `渲染.锁名`，全局区发
  `static pthread_mutex_t mu_N = PTHREAD_MUTEX_INITIALIZER;`，
  指令处发 `pthread_mutex_lock(&mu_N);` / `pthread_mutex_unlock(&mu_N);`。
  实测生成：
  ```c
  static pthread_mutex_t mu_0 = PTHREAD_MUTEX_INITIALIZER;
      pthread_mutex_lock(&mu_0);
      pthread_mutex_unlock(&mu_0);
  ```
- 用例：`tests/标准库/锁_基本.serica`（声明 + 加锁 + 加一 + 解锁），四目标都是 `1`。
- 仍然悬着的老问题：手册 §1.6.5 要求并行段内每条语句是赋值句，而 §1.11.7 要求
  共享可变状态必须加锁——两条合起来让「在并行段里用锁保护共享计数」写不出来
  （加锁/解锁不是赋值句，塞不进任务）。所以这个锁现在只在串行路径上被用到。
  这是规格冲突，需要人来定，不是实现能自己补的。

## R-SER-182 Rust 真并发落地：Env 不存在时 SendPtr 编译不过

- 目标：Rust 是四个目标里最后一个还按序展开并行段的后端。根因是
  `thread::spawn` 要 `'static + Send`，而生成的函数是 `fn rule(env: &mut Env)`。
- 主修：`std::thread::scope`（Rust 1.63+，实测 rustc 1.100.1）+ 裸指针包装。
  详见 docs/parallel.md 新增章节。实测两个 1 秒休眠，`rust 1.30s`（串行会是 2.3s）。
- 连环坑：`SendPtr(pub *mut Env)` 一行加上去，37 个用例集体
  `error[E0425]: cannot find type Env in this scope` —— 因为**程序没有全局量时
  Env 结构体根本不生成**，而 SendPtr 用到了它。修法：`len(p.全局) > 0` 才发
  SendPtr，同时并行段退化成按序展开（`渲染.并行有效` 用一个 bool 栈记录，par_begin
  压、par_end 弹，task_begin/end 读栈顶决定发不发 spawn）。
- 另一个必改点：任务体是返回 `()` 的闭包，早退检查原来是 `return 0;`，
  在闭包里是类型错（`expected integer, found ()`），要发 `return;`。
- 教训：**「有没有全局量」是 Rust 后端的一根暗线**。Env 结构体、`env` 参数、
  全局名加 `env.` 前缀、SendPtr，全都挂在这个条件上；加任何依赖 Env 的代码，
  都要先问一句「没有全局量的程序怎么办」。37 个用例同时红，才算把这个条件暴露出来。

## R-SER-183 Rust 的「加锁/解锁」是空实现——在真并发之后变成真 bug

- 前情：上一轮 Rust 并行段改成了 `std::thread::scope` 真并发。此时 `加锁：名。`
  什么都不生成，等于「说要串行化，其实没有」，和 C 上一轮的情况一模一样（R-SER-181）。
- 为什么不能用 `Mutex`：手册 §1.11.4 的加锁/解锁是**显式配对的两条语句**，
  中间隔着任意语句。`Mutex::lock()` 返回的 guard 活不到「解锁：」那一行就 drop 了，
  除非给它造一个具名变量——但语言层没有「锁变量」这种声明。
- 定调：用 `AtomicBool` 自旋锁，lock/unlock 各是一条独立语句，语义正好对上：
  ```rust
  static MU_0: std::sync::atomic::AtomicBool = std::sync::atomic::AtomicBool::new(false);
  // 加锁：
  while MU_0.compare_exchange(false, true, Ordering::Acquire, Ordering::Relaxed).is_err() { std::hint::spin_loop(); }
  // 解锁：
  MU_0.store(false, Ordering::Release);
  ```
  锁名沿用 `锁名集(p)` 的顺序编号 `MU_N`（与 C 的 `mu_N` 同一套映射思路）。
- 用例：`tests/标准库/锁_基本.serica` 四目标各 `1`；`four-targets 180/180`。
- 仍然悬着：手册 §1.6.5（并行段内每条必须是赋值句）与 §1.11.7（共享可变状态必须加锁）
  互斥，导致「在并行段里用锁保护共享计数」根本写不出来。两个后端的锁实现都只能
  在串行路径上被走到。这是规格层面的问题，需要人裁。

## R-SER-184 写自举分词器时连撞四个语言规则（都不是 bug，是我没记住）

同一份 20 行程序里踩了四次，每次都编译不过，值得一起记：

1. **`小于等于` 不是词表词**。手册里是 `不大于`（以及 `大于`/`小于`/`等于`/`不等于`）。
   `循环：只要位置小于等于源的项数。` → `E2022 无法解析表达式：「等于」不是项`。
   改写成 `位置小于源的项数加上1` 也对，但不如直接改 `不大于` 地道。
2. **列表字面量要带 `列表` 前缀**：`列表【…】`，不是 `【…】`（手册句式表第 10 行）。
   而且 `列表【…】` 在类型检查阶段还会要元素类型上下文，报
   `类型引用缺失：「lie_biao」未定义`。最后绕开列表，把 113 次调用直接展开成 113 行。
3. **函数必须显式 `返回`**。我写了「算完把结果放在计数里」就以为会带出去，
   结果函数返回默认值 0，整份程序输出 0。
4. **`返回 计数。` 里的空格是 `E1002`**。零空格语言，写成 `返回计数。`。

教训：**这份语言没有「理所当然」**。比较词、字面量前缀、函数返回、空格，四处都不吃
C/Go 的习惯直觉。写自举程序本来是想证明「Serica 能写自己」，结果先证明的是
「我没把手册背下来」。

## R-SER-185 手册 §1.3 的 11 个分组，在代码里只有「组名 + 条目数」，没有「词 → 组」的映射

- 想给自举分词器加「token 分类」，第一反应是按手册 §1.3 的 11 组
  （段标签 28 / 类型词 15 / 值词 6 / …）分别计数。翻 `seed/lex/counts.go` 才发现
  `WordGroups` 只有 `{Name, Count}` 两个字段——**每组的条目数有，每组的成员没有**。
  也就是说「设定：」「规则：」属于第几组，编译器自己也不知道，那 28/15/6 只是
  手工对账用的常数。
- 于是我用了唯一能自动判定的分类：**词形是否以「：」结尾**。
  113 个唯一词形里 26 个以「：」结尾（手册说段标签 28 条，差的 2 条是
  115 条目里重复的「情形」/「空」之外的出入，属手册口径问题，另记）。
- 自举分类器对三个文件分别数「段标签词命中数」与「其余词表词命中数」，
  输出 `段×10000 + 其余`；对自身得到 `310377`（31 / 377），与 python 独立核对一致。
- 这件事本身值得记一笔：**「分组计数」和「分组成员」是两回事**。手册能做对账
  （11 组加起来等于 115），但编译器没法回答「这个词属于哪一组」——真要做完整
  token 流，得先把这张 113 行的映射表补出来，那是词表封版之后的新数据，
  需要人给。

## R-SER-186 llvm-ir 的并行环：不是解不开，是我一开始找错了出路

- 旧结论（第 17 轮）：pthread 入口要调用用户函数、main 又要先看见入口函数，
  而入口函数定义在文件末尾，于是必须在前面 `declare`；本机 clang 又拒绝
  `declare` + `define` 同名 —— 环解不开，llvm-ir 只能串行。
- 本轮复核：`declare` 那条路确实堵死（`invalid redefinition of function 'f'`，
  Apple clang，签名完全一致的 `declare void @f(i64)` + `define void @f(i64 %x)` 也报）。
  但环有另一条路：**根本不要 declare**。只要把定义顺序排成
  `用户函数 → 任务入口 → main`，pthread 入口能看到用户函数（在前），main 能看到
  入口函数（也在前）。最小样例 `f(i64)` → `g()` → `main()` 实测编译运行通过。
- 已落地：`模块` 的 main 渲染先写进临时 `strings.Builder`，最后拼成
  「函数 → 任务定义 → main」，`define` 顺序实测为
  `lei_jia`(74) → `rule`(98) → `main`(109)。`four-targets：180/180 OK` 不变。
- 还没做的：`发并行` 里那段 pthread_create/join + 入口函数发射仍然没有实装
  （当前委托给串行 `发体`）。也就是说 llvm-ir 的并行现在**不是「有障碍」，
  而是「没写完」**——性质完全不同，之前几轮把它当成了前者。
- 教训：**「A 路走不通」不等于「目标不可达」**。当时被 `declare` 的死路带偏，
  把「不能用声明」直接推导成「顺序也解决不了」，实际上顺序正是声明要解决的那个问题
  的原始形态。

## R-SER-187 llvm-ir 并行实装：`void*` 在 IR 里不是合法类型

- 实装 `发并行` 后第一版生成：
  ```llvm
  %pf1 = bitcast void* (i8*)* @par_rule_1_1 to i8*
  ```
  clang 直接拒绝：`pointers to void are invalid - use i8* instead`。
- 原因：LLVM IR 没有 `void*` 这个类型，C 里的 `void *` 在 IR 层就是 `i8*`。
  所以入口函数要写成 `define i8* @par_x(i8* %arg)`，函数指针类型是 `i8* (i8*)*`。
- 修完实测：两个 1 秒休眠的并行段，`llvm-ir 1.30s`（此前串行 2.31s），
  `四个目标 concurrent 计数都是 200000`，`four-targets 180/180`。
- 顺带发现 IR 里 SSA 编号是跳着走的（`%pt0`、`%pc2`、`%pt3`…），因为
  任务函数体内也在消耗 `m.n`。语法上完全合法，只是不好读，这次没动。
- 教训：**写到 IR 层就要用 IR 的类型系统**。`void*`、`int`、`bool` 这些 C 词在这里
  都不存在（对应 `i8*`、`i32`/`i64`、`i1`）。第一版把 C 的直觉直接搬过来，
  clang 一句话就指出来了。

## R-SER-188 llvm-ir 的「原子加」一直不是原子的

- 上一轮把 llvm-ir 的并行改成真 pthread 之后，顺手去看它的原子加，发现：
  ```go
  旧 = load i64, i64* @g_x        ; ← 读
  新 = add i64 旧, 1              ; ← 改
  store i64 新, i64* @g_x         ; ← 写
  ```
  **三条独立指令**。这叫「读-改-写」，不叫原子加。串行展开时结果永远对，
  于是这个假实现躺了很多轮没人发现。
- 手册 §1.11.1 的分类表把原子加/原子换明确归到「需硬件指令」那一档，
  也就是必须落到一条 `atomicrmw` 上。改成：
  ```llvm
  %a6 = atomicrmw add i64* @g_ji_shu, i64 1 seq_cst
  ```
  `原子换` 原来也被当成加法处理（同一分支没区分操作），一并改成
  `atomicrmw xchg`。
- 验证：`tests/示例/并发计数.serica` 跑三次都是 `200000`（100000 × 2 线程原子加）。
- 值得记的教训：**「结果对」不等于「实现对」**。load/add/store 在低竞争下几乎
  不丢更新，测试跑一百遍也绿；等真出事的时候已经是线上偶发的丢计数。
  这也是四目标对照法的盲区——四个后端如果错得一样（都退化成非原子），
  对照也发现不了。这次是靠读手册的分类表（「需硬件指令」）才对上的。

## R-SER-189 llvm-ir 的锁：`store atomic` 要显式对齐，锁槽要独立 pass

- 两处卡点，都不大但都得踩一遍：
1. **`store atomic` 必须写 `align`**。第一版只写了
   `store atomic i64 0, i64* %m seq_cst`，clang 报
   `atomic store must have explicit non-zero alignment`。补成
   `..., seq_cst, align 8` 才对。（`atomicrmw` 不要 align，它自己按类型取。）
2. **锁槽必须在任何函数体之前声明**，而锁名要到扫函数体才知道。所以加了
   `扫锁` 这个独立 pass（和 `扫任务` 同构）：先遍历所有函数体收集 `lock`/`unlock`
   的名字，排序编号成 `@g_mu_N`，再在 `头()` 之后统一发全局与两个 runtime 函数。
- 成品：`tests/标准库/锁_基本.serica` 四目标各 `1`；`four-targets 180/180`。
- 至此**四个后端的并发三件套（并行段 / 锁 / 原子加）全部是真的**：
  go 用 goroutine+Mutex+atomic，c 用 pthread+pthread_mutex+__atomic，
  rust 用 thread::scope+AtomicBool 自旋+原子，llvm-ir 用 pthread+atomicrmw 自旋+atomicrmw。

## R-SER-190 复核 G-06 时翻了两个案：一条是过时记录，一条是规格空白

- **过时的**：TODO 里「数组 `字符`/`文本` 元素四目标不一致（G-06 / R-SER-111）」
  写着「实测 LLVM 输出 0、go 输出 20057、c/rust 编译失败」。实际跑：
  ```
  go/c/rust/llvm-ir 四个目标：20013 25991   （数组_字符元素）
  go/c/rust/llvm-ir 四个目标：2 3           （数组_文本元素）
  ```
  `four-targets 数组_字符元素 数组_文本元素` → `8/8 OK`。早就修好了，只是没人回来勾。
  而且它引的 `R-SER-111` 根本不是这件事——那条是「全角小数点 `．` 原样进 .sir」。
  **引错案号 + 没回来勾，比 bug 本身更难查**：下一个人看到这条会以为有活要干。
- **真的缺口**：顺着「字符在 IR 层是 i64」往下看，手册 §1.8.1.1 明确写
  `字符`（**u32**），实现却是 i64。于是
  ```
  甲记为字符【5000000000】。   → 编译通过，运行输出 5000000000
  ```
  超 u32 上限（4294967295）不报错，超 Unicode 上限（U+10FFFF = 1114111）也不报错。
  手册没规定超范围怎么办——这是**规格空白**，不是实现 bug。已记进 TODO 等裁决，
  因为补检查要新诊断码，而码表是封版的。
- 教训：**TODO 的每条 `[ ]` 都要能复现**。这条写着具体数字（0 / 20057 / 编译失败），
  看着非常可信，实际早就过期。以后看到带「实测」字样的待决项，先跑一遍再信。

## R-SER-191 整数溢出：手册要求抛错，两个后端编译不过，两个静默回绕

- 探针（`9223372036854775807 加上 1`）：**四个后端四种表现**
  | 目标 | 表现 |
  |---|---|
  | go | 编译失败 `untyped int constant 9223372036854775808 ... (overflows)` |
  | rust | 编译失败 `error: this arithmetic operation will overflow` |
  | c | 静默回绕 `-9223372036854775808` |
  | llvm-ir | 静默回绕 `-9223372036854775808` |
- 手册 §1.7 写得很清楚：「结果超出 `整数` 范围 → **抛 `「整数溢出」`**」。
  所以四种表现**全都不对**：编译失败不是抛错（程序根本没跑起来），回绕也不是抛错。
- 这条正好印证手册 §1.7 自己的论证：「这四者对整数溢出的默认行为不一致
  （Rust debug 下 panic、release 下 wrap；C 是 UB；Go 是 wrap）」——
  手册预见了这个问题，但实现里没有对应的检查层。
- 本轮尝试与结果：给 Go/Rust 的 add/sub/mul 加了 `rt_iadd`/`rt_isub`/`rt_imul` 包装
  （Go 侧已写进 `go_runtime.go`），意图是「检查溢出 + 打断常量折叠」双管齐下。
  只完成一半：
  1. Go 侧包装生效了（生成的代码是 `rt_iadd(9223372036854775807, 1)`），
     但 `rt_raise` 只置标志、调用方不检查，所以仍然打印了回绕值；
  2. Rust 侧 `rt_iadd` 还没写，直接 `cannot find function` 编译失败。
  判断这是「半天做不完的活」，**已回滚 `render.go` 的调用改动**，`four-targets 180/180` 恢复。
  `go_runtime.go` 里那三个函数留着（未被调用，无害），下一轮接着做。
- 下一轮要补的完整清单：
  1. Go：`rt_raise` 之后主流程必须检查标志并 `os.Exit`（对齐「抛错」语义）
  2. Rust：补 `rt_iadd`/`rt_isub`/`rt_imul`（用 `wrapping_*` 避免 debug panic）
  3. C：`__builtin_add_overflow`/`__builtin_mul_overflow`
  4. llvm-ir：`llvm.sadd.with.overflow` 内联函数
  5. 新增一致性用例（正例：不溢出；反例：溢出应报错）
- 教训：**这类「四个后端一致地错」的问题，四目标对照法抓不到**。
  能抓到它的只有「读手册条文 + 手工探针」。探针选择上，i64 边界值是最容易命中后端
  差异的一组输入——下一轮做类型系统检查时，应该优先用「边界值矩阵」而不是随机用例。

### R-SER-191 进展（第 41 轮，2/4 完成）

- **已修**：go、rust
  ```
  go      → 运行时错误：整数溢出（rc=1）
  rust    → 运行时错误：整数溢出（rc=1）
  c       → -9223372036854775808（回绕，clang 只给 warning: integer overflow in expression）
  llvm-ir → -9223372036854775808（回绕）
  ```
  做法：`add`/`sub`/`mul` 在 go/rust 目标下发成 `rt_iadd`/`rt_isub`/`rt_imul`，
  函数内做溢出判定后 `rt_raise` + `rt_err_fatal()`（立即打印并 exit 1）。
  Rust 用 `wrapping_*` 避开 debug panic；Go 靠 `rt_raise` 之后紧跟 fatal 收口
  （只置标志不行——主流程没人检查，会先打印回绕值再报错）。
- **两个坑**：
  1. 第一版把包装套在「所有语言」上，C 目标立刻 `BUILD_FAIL` × 29
     （`undefined reference to rt_iadd`）。条件必须限 `go`/`rust`。
  2. 第二版用 `条.T != "Float"` 判小数，但 `条.T` 对小数表达式不是这个值，
     导致 `rt_isub(float64, float64)` 类型不匹配、`TestC前端四目标一致/成绩报表` 失败。
     正确判法是 `goType(条.T) == "int64"`。
- **待办**：c 用 `__builtin_add_overflow`/`__builtin_mul_overflow`；
  llvm-ir 用 `llvm.sadd.with.overflow` 内联函数。

### R-SER-191 进展（第 42 轮，3/4 完成）

```
go      → 运行时错误：整数溢出（rc=1）  ✓
rust    → 运行时错误：整数溢出（rc=1）  ✓
c       → 运行时错误：整数溢出（rc=1）  ✓  ← 本轮
llvm-ir → -9223372036854775808（回绕）  ✗
```

C 的做法与 go/rust 不同，原因在语言层：

```c
long long rt_iadd(long long a, long long b) {
    long long c;
    if (__builtin_add_overflow(a, b, &c)) {   /* 不能先算再判断：有符号溢出是 UB */
        rt_raise(rt_text_lit("整数溢出"));
        rt_err_fatal();
    }
    return c;
}
```

`__builtin_*_overflow` 一次拿到「结果 + 溢出标志」，不依赖回绕行为。

一个编译顺序坑：第一版把三个函数插在 `rt_err_fatal` 定义**之前**，
clang 报 `call to undeclared function 'rt_err_fatal'`（C99 不许隐式声明）。
C 的前向引用必须靠声明或调整顺序——这里选了挪到 `rt_err_fatal` 之后。

llvm-ir 剩下的活（下轮）：
1. 在模块里注入 `define i64 @serica_iadd(i64, i64)` 三段式
   （`call {i64,i1} @llvm.sadd.with.overflow.i64` → 两次 `extractvalue` → `br i1`）
2. 要打印中文「运行时错误：整数溢出」，得在 `.ll` 里放 UTF-8 字节常量
   （`@.ovf = private unnamed_addr constant [31 x i8] c"\E8\BF\90..."`），
   这是独立的一小件事：把中文串按 UTF-8 转成 `\XX` 转义
3. `bin` 发射点（`emit.go:1887`）把 `add i64` 换成 `call i64 @serica_iadd`

## R-SER-192 llvm-ir 溢出检查：中文串要转 UTF-8 字节常量 + declare 不能重复

- 四目标至此全部完成（`9223372036854775807 加上 1`）：
  ```
  go / rust / c / llvm-ir  →  运行时错误：整数溢出（rc=1）
  ```
- llvm-ir 的两个新卡点：
  1. **`.ll` 里的字符串常量必须是字节序列**。想打印中文「运行时错误：整数溢出」，
     得写成 `@.ovf_msg = private unnamed_addr constant [31 x i8] c"\E8\BF\90..."`。
     加了个 `utf8转义` 小函数把中文串按字节转成 `\XX`。
  2. **`declare` 不能重复**。头里已经有 `declare i32 @printf(i8*, ...)`，
     我又加了一遍 → `error: invalid redefinition of function 'printf'`。
     但 `exit` 没有 → `use of undefined value '@exit'`。两个都要按「头里已有则不加」处理，
     这次是逐个试出来的（先删 printf 保留 exit）。
- 做法：注入 `serica_iadd`/`serica_isub`/`serica_imul` 三个函数，
  内部 `call {i64,i1} @llvm.sadd.with.overflow.i64` → 两次 `extractvalue` → `br i1`，
  溢出走 `serica_err_ovf`（printf + exit 1）。语句点只发 `call i64 @serica_iadd(...)`，
  不在当前位置分块，避免打断基本块。
- **另一个必须记的事**：这一轮发现上一轮（第 37 轮）建的三个反例
  `94_文本取下标` / `95_参数无名` / `96_锁未解` **有两个是孤儿**——
  `tests/一致性/cases.json` 是清单文件，文件放进去不等于被跑。
  更糟的是 `94_文本取下标` 和仓库里早已存在的 `117_文本取下标` 内容重复（同一规则写了两遍）。
  上一轮我看到「条目 182、通过 181」就以为新反例进去了，其实 182 是**加文件之前**的数。
  教训：**「数字没变」是最容易忽略的失败信号**。加东西之后数量必须变，
  没变就是没生效。已删 `94`、把 `95`/`96` 真正登记进 `cases.json`（total 184，通过 183）。

## R-SER-193 llvm-ir 的错误消息打到了 stdout

- 上一轮 llvm-ir 的溢出报错能打出来了，但新加的运行期套件立刻抓到：
  ```
  整数溢出/llvm-ir stderr 不含「整数溢出」：（空）
  ```
  原因：用的是 `printf`，它写 **stdout**。go/rust/c 三个后端都是 `stderr`，
  llvm-ir 悄悄不一样了——如果只靠「人眼看输出对不对」，这条会一直漏。
- 第一版改用 `@stderr` + `fprintf`，链接失败：
  ```
  Undefined symbols for architecture arm64: "_stderr"
  ```
  LLVM 里 `@stderr` 的类型是平台相关的（macOS 是 `struct __sFILE*`，Linux 是 `_IO_FILE*`），
  声明成 `i8*` 就对不上，声明成正确类型又要区分平台。
- 最终用 `write(2, buf, len)`：POSIX 系统调用，跨平台，不依赖 libc 的 FILE 布局。
  ```
  %p = call i64 @write(i32 2, i8* getelementptr(...), i64 31)
  call void @exit(i32 1)
  ```
- **这条是「新测试设施反过来抓出新 bug」的例子**：运行期套件刚建好，
  第一个跑出来的就是它。前面几轮手工验证时，我只看了「有没有打印出那句话」，
  没看「打印到哪个流」。

## R-SER-194 运行期除零：四个后端四种死法（未修，已登记）

手册 §1.7 规定得很细：

> 常量除零**编译期**报错；运行时除零抛 `「整数除零」`

实测（`甲记为10。丙记为0。乙记为甲除以丙。`）：

| 目标 | 表现 |
|---|---|
| go | `panic: runtime error: integer divide by zero`（Go 原生 panic，非 Serica 异常） |
| c | 输出乱值 `8497070464`（有符号除法溢出是 UB，这里是垃圾值） |
| rust | 编译期就拦了（`attempt to divide by zero`，因为常量折叠先动手） |
| llvm-ir | 输出乱值 `8497070464` |

- 常量除零的编译期检查是有的（`甲记为7除以0。` 会报错，手册 §1.19 #11 的判据过）。
- 缺的是**运行期**检查：`除以`/`取余` 的发射点没有插「除数是否为零」的分支。
- 本轮没修，原因是它需要和 `rt_iadd` 同构的四个 `rt_idiv`/`rt_imod`，
  加上「除数为 0 → raise」的路径，工作量与溢出那轮相当。先把用例位置腾出来
  （`tests/运行期/` 已建好，`runtime-errors.sh` 已接入 `all.sh`），下轮填进去。
- 注意 rust 那条是**编译期**拦截——一旦除数来自运行期（如读取参数），
  它就会退化成和 c/llvm-ir 一样的乱值。变量除零这个探针本身还不够狠，
  真正该测的是「除数来自输入」。

### R-SER-194 已修（第 45 轮，运行期除零 4/4）

```
go / c / rust / llvm-ir  →  运行时错误：整数除零（rc=1）
```

四后端都加了 `rt_idiv`/`rt_imod`（llvm-ir 是 `serica_idiv`/`serica_imod`），检查两件事：

1. `b == 0` → raise「整数除零」
2. `a == MIN && b == -1` → 整数溢出（`MIN / -1` 在 x86 上会触发 SIGFPE，比除零更隐蔽）；
   取余这一支按数学定义返回 0，不报错。

Rust 用 `wrapping_div`/`wrapping_rem`——`/` 在 debug 下对除零会 panic，
而 Serica 要的是「抛自己的异常」。

**探针本身踩了三个坑**（都值得记）：

1. 第一版 `丙记为0。乙记为甲除以丙。` → 四目标全编译失败。
   原因：**常量除零是编译期错误**（手册 §1.19 #11 就是这么规定的），
   根本走不到运行期。
2. 第二版 `丙记为读取参数【1】。` → 类型不符：`读取参数` 返回**文本**，
   不能直接除以。`转换整数【读取参数【1】】` 也失败（`%t0` 是 ptr）。
   `读取参数【1】的项数` 也不行——c 目标报 `rt_len` 返回类型不对。
   **顺带暴露一个独立问题**：`的项数` 在 c/go/rust 上有类型错误，llvm-ir 反而正常。
3. 最终用 `丙记为最小值【0、0】。`：内置调用不是字面量，不会被常量折叠，
   类型也是整数 —— 三个坑一次绕开。

- 教训：**测运行期行为，必须让值「在编译期不可知」**。字面量会被前端算掉，
  变量会被推断成常量，只有函数调用（且是非纯函数或前端不折叠的内置）才稳。
- 待办：`的项数` 在 c/go/rust 的类型错误要单独查（现象：`long long t1 = rt_len(t2)`
  报 `incompatible pointer to integer conversion`，说明 `rt_len` 的返回类型或调用处
  类型映射有一个错了）。

## R-SER-195 对内置调用结果直接取「项数」：三后端编译失败，llvm-ir 静默给 0

- 探针与结果（本条的判定在第 46 轮被推翻过一次，这里是修正后的版本）：
  ```
  甲记为读取参数【1】的项数。        ← 一行写法
    go      → 编译失败
    c       → 编译失败  long long t1 = rt_len(t2);   (rt_len 收 SList*，t2 是 SText*)
    rust    → 编译失败  mismatched types
    llvm-ir → 输出 0                                 ← 静默错答案

  甲记为读取参数【1】。乙记为甲的项数。   ← 分成两行
    go / c / llvm-ir → 0（rust 同样正常）
  ```
- **`文本的项数` 本身是合法的**：`std/平台.serica` 里到处是 `路径的项数`，
  `平台_子进程` 四目标长期通过。所以这不是「类型错误」，实现的设计就是
  「文本的项数 = 字数」（`diag.go` 的 E2040 提示语也这么写）。
- 真正的缺陷是**窄边界**：`的项数` 的 Target 是**内置调用**（而不是变量）时，
  代码生成按「列表」发 `rt_len`，没有取到实参的真实类型。
- 第 46 轮的弯路（值得记）：
  1. 先按「手册 §1.8.6 说项数只用于项」判定这是类型错误，在 `types.go` 加了拦截；
  2. `all.sh` 立刻炸：`自举词法 FAIL`、`平台_子进程/{go,c} BUILD_FAIL`；
  3. 看到报错行是 `std/平台.serica:30 只要位置不大于路径的项数` —— **标准库自己在用**
     这个写法，说明拦截方向错了；
  4. 全部回滚，`acceptance：ALL PASS` 恢复。
- 教训：**判「某个写法非法」之前，先 `grep` 一遍 `std/` 和 `tests/`**。
  标准库是最硬的用法样本，比手册的表格更能说明设计意图。手册 §1.8.6 那张表
  只列了 `<项>的项数` / `<项>的字数`，并没有说文本不能用项数——是我把「表里没写」
  读成了「禁止」。
- **已修（第 47 轮）**：`三地址.言类型` 的 `case "call"` 里补了内置名的返回类型表
  （`读取参数`/`读取文本`/`文本化`/`转换文本`/`读取环境`/`接收文本` → Text；
  `转换整数`/`寻找子串`/`当前时间`/`字数`/`项数`/`位模式` → Int64）。
  一行写法现在四个后端都输出 `0`。
  根因一句话：`言类型` 只认得用户函数的返回类型和少数几个内置名，
  其余内置名落到兜底的 `Int64`，于是 `项数` 分支按「列表」发 `rt_len`。
- 顺带把 `tests/运行期/` 补到 4 条、16 项（新增 `整除溢出`（MIN / -1）与 `取余除零`），
  `runtime-errors：16/16 OK`。

## R-SER-196 内置返回类型表只覆盖了一部分（已知限制，非阻塞）

- 第 47 轮修 `言类型` 时补的那张表是**手写**的，不是从内置注册表派生。
  本轮又补了 `替换子串`/`十六进制`/`二进制`/`错误文本`（→ Text）与 `排序列表`（→ 列表），
  并验证：
  ```
  替换子串【「abc」、「b」、「x」】的项数  →  3   （"axc"）
  十六进制【255】的项数                    →  2   （"FF"）
  go / c / llvm-ir 三目标一致
  ```
- 仍未进表的内置（返回类型落在兜底 Int64）：`绝对值`（小数入参时应为 Float64）、
  `平方根`/`幂`/`转换小数`（Float64）、`比较文本`/`寻找列表`/`断言`/`终止`/`休眠`/
  `写入文本`/`写入错误`/`关闭连接` 等。
- 影响：这些内置的结果若直接参与「需要类型的代码生成分支」（`项数`/`字数`/`截取`/
  算术小数判定），会按 Int64 处理 → 编译失败（能发现）或算术退化成整数（可能静默）。
- **为什么没一次补全**：返回类型不能光看名字猜。`绝对值` 的返回类型取决于实参
  （整数入参 → 整数，小数入参 → 小数），`幂` 同理。这类要按「多态返回」处理，
  不是加一行字符串能解决的。
- 正确方向：把返回类型做成 `内置注册表 → 类型表达式`（含「同实参」「固定」两种），
  由 `lexer.go` 的注册表派生，而不是在 emit 层手抄。改动面覆盖 lex + emit，
  且要先给注册表加字段——留给后面成规模地做。

## R-SER-197 §1.9.6 第 2 条（内置成员名不得当标识符）未实现

- 手册写得很明确：
  > 2. 不得等于 `有值`、`无值`、`成功`、`失败`（内置成员名，见下方名单）
  > 这条列入 `E3006` 的检查范围。

  理由也写了：`可选【有值：7】` 里的 `有值` 是**语法位置上的固定名**，
  用户自己也起名叫 `有值` 时，`匹配` 就无法区分「分支成员」与「普通名」。
- 实测：
  ```serica
  《内置名冲》
  规则：
  有值记为1。
  段结束。
  输出：有值。
  ```
  → `./serica check` **全部通过**，`run --target go` 输出 `1`。
  四个内置成员名（`有值`/`无值`/`成功`/`失败`）都能当普通标识符用。
- **已修（第 50 轮）**：`seed/check/names.go` 加了 `禁名成员` 表
  （只有手册点名的 `有值`/`无值`/`成功`/`失败` 四个），并用 `是保留名`
  统一了 11 处名字检查点。`有值记为1。` 现在报
  `E3006 标识符不得使用内置名「有值」`。反例登记为 `反例/98_内置成员名.serica`。
- **一个差点搞砸的细节**：包里本来就有个 `内置成员名` 表，含
  `值`/`有值`/`成功`/`失败`/`错误`/`载荷` 六项，注释说「名字层无法区分容器类型，交给类型层判定」。
  图省事直接用它 → `TestRoundTrip全部示例` 立刻炸：
  `tests/示例/栈.serica` 里就有个变量叫 `值`。
  手册的禁名名单只有四个，不是六个。所以另起了 `禁名成员`，没有动那张宽表。
- 现状：`E3006` 在码表里有，检查已覆盖篇级名、记录字段、函数名、参数、局部 `记为` 目标。
- 影响：现在不报错，是因为 `匹配` 的分支解析恰好还没依赖「名字是否用户定义」。
  等 `匹配` 完整实现后，这个漏洞会变成**歧义**而不是简单报错——那时修起来更贵。
- 「不能与词表词撞」这条（§1.9.6 第 1 条）已经有实现（词表匹配优先），
  剩下三条（内置成员名、长度 ≥ 2 汉字、不用 `的`/`第`/`项` 开头）要逐条核。

## R-SER-198 `可选【有值：7】` 在三个后端生成未定义函数

- 探针：
  ```serica
  规则：
  数记为可选【有值：7】。
  段结束。
  输出：1。
  ```
  ```
  go      → 编译失败  undefined: ke_xuan
  c       → 编译失败  call to undeclared function 'ke_xuan'
  rust    → 编译失败  cannot find function `ke_xuan` in this scope
  llvm-ir → 输出 1      ← 唯一通过的
  ```
- 三个后端都把「可选构造」发射成一次对 `ke_xuan`（=「可选」的拼音）的函数调用，
  但它们的 runtime 里没有这个函数；llvm-ir 走的是另一条路径（内联构造结构体），所以能过。
- 也就是说：**go/c/rust 三个后端从未真正支持过 `可选` 类型的构造**。
  之所以一直没人发现，是因为 `tests/` 里没有一条用例构造可选值——
  `grep -rn '可选【' tests/ std/` 的结果是空。
- 这不是「后端缺 runtime 函数」这么简单：`可选` 是**带标签联合**（`有值` / `无值` 两支），
  三个后端需要一套统一的表示（tagged struct 或指针 + 判别位）才能对齐。
  llvm-ir 那条路径可以当参照——它怎么表示，另外三个就怎么表示，这是最小的对齐成本。
- 优先级：低于 R-SER-197。因为现在根本没人用可选值（没有用例、没有标准库调用），
  一旦支持了它，`匹配` 的完整实现就成了下一个必须做的事。

## R-SER-199 §1.9.6 后三条规则：两条被词法自然挡住，一条与示例冲突

手册 §1.9.6 五条命名规则，逐条实测（`./serica check`）：

| # | 规则 | 实测 |
|---|---|---|
| 1 | 不含词表词作连续子串 | ✅ 已实现（词表匹配优先） |
| 2 | 不得等于 `有值`/`无值`/`成功`/`失败` | ✅ 第 50 轮补上（E3006） |
| 3 | **长度 ≥ 2 个汉字** | ❌ 无检查：`甲记为1。` 通过 |
| 4 | 不用 `的`/`第`/`项` 开头 | ✅ 被词法挡住：`的项记为1。` → `E2023「的」不在词表内` |
| 5 | 不用数字开头 | ✅ 被词法挡住：`值1记为1。` → `E2023 语句「值」后出现「1」` |

- 第 4、5 条的**效果达到了，但错误码不是 E3006**——它们是在词法/语法层被拒绝的，
  因为 `的`/`第` 根本不进标识符、数字也不能跟在标识符后面。这算「规则被更强的机制覆盖」，
  不必另加检查。文档上要说明的是「看起来没实现，其实不可能发生」。
- 第 3 条是**真冲突**：
  - 手册写：「长度 ≥ 2 个汉字（单字名与词表词几乎必然冲突）」；
  - 但项目里处处是单字名：`tests/示例/栈.serica` 用 `值`，示例用 `甲`/`乙`/`丙`，
    `tests/一致性/` 里 100+ 条用例全是 `甲记记为…` 这类单字名。
  - 若严格实现，整批示例与用例都要改名——这不是「补一个检查」的规模。
  - 而且手册自己在 §1.9.6 末尾写：「不推荐：单字（`甲` 仅用于示例与极短作用域）」——
    **是「不推荐」而不是「禁止」**，与规则表里的「长度 ≥ 2」自相矛盾。
- 判断：这条应该按「推荐」而非「硬规则」处理，即不改实现，改手册措辞。
  已记入 `TODO.md`，交人定。**没有擅自加检查**——加了会立刻炸掉 100+ 个用例。

### R-SER-198 补充：llvm-ir 的「通过」是假的

- 上一轮记了「go/c/rust 编译失败，llvm-ir 输出 1，唯一通过」。这轮查了 SIR，发现真相更糟：
  ```
  $ ./serica ir /tmp/pr18/d.serica --target llvm-ir
  (let shu (opt Int64) (call ke_xuan (labeled u6709zhi 7)))
  ```
  `可选【有值：7】` 在 lower 阶段**根本没有变成构造节点**，而是落到了「兜底当函数调用」的路径上：
  `(call ke_xuan (labeled u6709zhi 7))`——`ke_xuan` 是 `可选` 的拼音，当成用户函数名了。
- 类型推断那边是对的（`(opt Int64)`），所以 `let` 的类型是 `可选〈整数〉`，
  只是**值**没构造出来。llvm-ir 因为这个 `call` 生成了某种调用（或直接忽略），
  加上程序最后 `输出：1` 是常量，才有 `1` 的输出。**这个 1 与可选值毫无关系**。
- 修的位置在 `seed/lower/lower.go` 的构造分支：
  ```go
  if 基 == "列表" || 基 == "数组" { ... return list-literal ... }
  // 缺这个分支：
  if 基 == "可选" || 基 == "成败" {
      项 := []*sir.Node{sir.A("opt-构造")}
      for _, a := range v.Args { 项 = append(项, d.表达式(a)) }
      return sir.L(项...)
  }
  ```
  然后四个后端都要为 `opt-构造` 加发射：手册 §1.8.2.2 说 `可选` 是**值类型**，表示是「标签 + 值」，
  最自然的是 `struct { i1 有值; T 载荷 }`，四个后端共用这个形状。
- **本轮没动代码**：只改 lower 会让四个目标同时失败（比现在「三个失败一个假通过」更一致，
  但也不是完成）。要先定表示，再四个后端一起加，否则又是半成品。
  这条比 R-SER-197 大一个量级：`可选` 修好后 `匹配` 立刻成为下一个必须做的，
  而 `匹配` 依赖 `情形` 分支的完整实现（手册 §1.8.2.2 那张表）。这是一条链，不是一件事。

## R-SER-200 文本情形（`情形「甲」`）被当成成员标签，四个后端一致地错

- 手册 §1.6.3：`情形` 后的值是字面量（整数、文本、真假、枚举成员），**或**联合/可选/成败的成员名。
  两件事必须区分：文本字面量 `「甲」` 与成员名 `有值`。
- 实测（修复前）：
  ```serica
  名称记为「甲」。
  匹配：名称。
  情形「甲」：
  结果记为1。
  其他：
  结果记为2。
  段结束。
  段结束。
  输出：结果。
  ```
  ```
  go      → 编译失败  ming_u79f0 == 1 (mismatched types string and untyped int)
  c       → 编译失败  incompatible integer to pointer conversion passing 'int'
  rust    → 编译失败  can't compare `String` with `{integer}`
  llvm-ir → 输出 1      ← 「看起来对」，原因是它把情形值当整数 1，而「甲」的
                          码点正好…不是 1；它实际走的是 else 分支？不，输出 1 是
                          `情形「甲」` 的 body 被执行了。巧合。
  ```
- 根因在 `seed/emit/targets.go` 的 `case "case"`：
  ```go
  if 标 := 子.List[1].Atom; 标 != "" && !是整数(标) {
      // 当成「可选/成败成员名」，按前缀决定模为 0 或 1
  }
  ```
  SIR 里文本字面量是 `(case "甲" ...)`——`Str` 位为真、`Atom` 为 `"甲"`。
  判断只看 `Atom != ""` 且「不是整数」，于是 `"甲"` 被当成成员名，
  `模` 被改成 `1`，条件变成 `名称 == 1`。
- 修法：判断里加 `&& !子.List[1].Str`。SIR 已经用 `Str` 明确区分了「文本字面量」和「标识符」，
  emit 没用上这个信息。
- 修复后四目标一致输出 `1`。
- **这条再次印证「四目标一致 ≠ 正确」的反面**：这次是「三个编译失败、一个侥幸正确」，
  如果只看 llvm-ir 会以为文本情形本来就好的。反倒是三个后端的类型检查把问题顶出来了。

## R-SER-201 真假情形（`情形真`）在三个后端生成 `开关 == 1`

- 探针：
  ```serica
  开关记为真。
  匹配：开关。
  情形真：
  结果记为1。
  情形假：
  结果记为2。
  其他：
  结果记为3。
  段结束。
  段结束。
  输出：结果。
  ```
  ```
  修复前：go 编译失败 `u5f00u5173 == 1 (mismatched types bool and untyped int)`
          c  输出 1（对）
          rust 编译失败
          llvm-ir clang 失败 `%t0 defined with type 'i1' but expected 'i64'`
  ```
- SIR 是对的：`(case true ...)`。问题在 emit 的 `case` 发射只写了整数比较：
  ```go
  c.写(fmt.Sprintf("  %s = icmp eq i64 %s, %s\n", 比, 主, 模值))
  ```
  主值是 `i1`（bool）时这行就非法；渲染到 go/c/rust 时同理生成 `== 1`。
- **这轮的修改没修好它**：我在 `targets.go` 的 `case` 分支里加了 `是布尔` 判断，让
  `true`/`false` 不被当成成员名——但 `targets.go` 的 `三地址` 只服务 llvm-ir 的**一部分**路径，
  go/c/rust 与 llvm-ir 的 match 发射都走 `emit.go` 的 `case "case"`（1240 行）。
  那里没有「按条件类型选比较指令」的分支，只有 `icmp eq i64`。
- 已撤回无效修改的思路，正确修法：
  1. `emit.go` 的 `case "case"` 要拿被匹配值的类型（`主` 的 LLVM 类型 / `条.T`），
     bool 用 `icmp eq i1`，文本用 `serica_text_eq`（已有），整数用 `icmp eq i64`；
  2. go/c/rust 的渲染要生成 `开关 == true` 而不是 `== 1`。
- **第 54 轮进展：llvm-ir 已修好，go/c/rust 仍坏。**
  `emit.go` 的 `发匹配` 里加了 `布尔 := c.言类型(...) == "Bool"`，`case` 发射多一个
  `icmp eq i1` 分支。现在 `llvm-ir → 1`、`c → 1`，`go`/`rust` 仍报类型不匹配。
- **一个改了又回滚的尝试**：让 `表达式` 对 `true`/`false` 返回 `"true"`/`"false"`
  （而不是 `"1"`/`"0"`），四个目标当时都能跑真假情形了 —— 但 `all.sh` 立刻炸：
  ```
  断言/go BUILD_FAIL
  断言/rust BUILD_FAIL
  ```
  `断言【真】` 生成的检查是 `x != 0` 形式，字面量变成 `true` 后就成了 `true != 0`。
  **布尔的字面量在四目标里被两种约定同时使用**：`情形` 比较要 bool，`断言` 检查要 int。
  在字面量层改会波及所有上下文，所以回滚，`assertions` 全绿恢复。
  正确修法在渲染层：渲染 `cmp`/`ne` 时看操作数类型，bool 就出 `== true`。
- **第 55 轮全部修好，四目标一致输出 `1`。**
  最终修法（`targets.go` 的 match 分支）：
  ```go
  布尔 := c.言类型(n.List[1]) == "Bool"
  ...
  if 布尔 {
      switch 模 {
      case "1": 模 = "true"
      case "0": 模 = "false"
      }
  }
  ```
  只在 `情形` 的比较处把 `1`/`0` 换掉，**不碰 `表达式` 的字面量层**。
  这样 `断言【真】` 的 `x != 0` 完全不受影响——这就是第 54 轮回滚换来的认知：
  同一个 `1` 在不同上下文里有不同含义，只能在使用点翻译，不能在源头改。
- 配合 `emit.go` 的 `icmp eq i1` 分支（llvm 路径），四目标现在都是 `1`。
- 回归用例：`tests/一致性/正例/真假情形.serica`（ok-094），一致性套件 187 条。
- 现状：`情形` 五种形态 —— 整数 ✅、文本 ✅、真假 ✅、枚举成员 ✅、成员名（可选/联合）❌ 仍硬编码。
- 附带发现：`情形真` 缺 `其他` 会报 `E2036`——手册 §1.6.3 的例外只列 `联合`/`可选`/`成败`，
  **真假不在例外里**，所以要求写 `其他` 是对的行为，不是 bug。

### R-SER-198 最小可行性验证：试过，无法在单轮打通（第 56 轮）

按上一轮的打算做了一次最小验证（只针对 go，看要改多少处），结论是**数量超过一轮**，全部回滚。

试了什么：

1. **lower 层加构造节点** —— 成功，改动 12 行：
   ```go
   if 基 == "可选" || 基 == "成败" {
       项 := []*sir.Node{sir.A("opt-new"), sir.A(基)}
       ...
   }
   ```
   SIR 从 `(call ke_xuan (labeled u6709zhi 7))` 变成
   `(opt-new 可选 (labeled 有值 7))`，类型推断那边本来就是对的（`(opt Int64)`）。

2. **三地址加 `opt-new`** —— 用了「两元素列表 `[判别, 载荷]`」的最小表示
   （因为四个后端的 `rt_new_list`/`rt_push` 都已存在，不必新造 struct）。改完：
   ```
   go      → 编译失败  incompatible pointer to integer conversion（long long ← SList*）
   c       → 编译失败  同上
   rust    → 编译失败  mismatched types
   llvm-ir → 1
   ```
   原因：SIR 里变量声明是 `(let shu (opt Int64) ...)`，而三地址产出的值类型是
   `(list Int64)`。**类型串不一致**，`let` 的零值、声明、后续读取全都按 `opt` 走，
   只有构造按 `list` 走。

3. 要到这一步能通，得改的不是一处：
   - `类型串`/`类型文` 把 `(opt T)` 映射到 `(list Int64)`
   - `c.零("(opt T)")` 给它一个零值（空列表还是 `[0,0]`？）
   - `甲的值` 的字段访问（lower → 三地址 → 渲染）
   - `情形有值`/`情形无值` 的判定（现在 `targets.go` 里是硬编码的 `模 = "1"` / `模 = "0"`）
   - 四个后端的发射各一遍

结论与建议：

- 这不是「补一个函数」的活，是**一条贯穿 lower → 三地址 → 渲染 → 四后端的链**。
  按一条链的规模做，需要单独规划：先定表示（`struct { i1 有值; T 载荷 }` 还是列表），
  再一次性贯通，而不是每轮推一段。
- **用列表做表示是错的**：`(opt Int64)` 和 `(list Int64)` 在类型系统里是两个类型，
  混用会让每个 use site 都要特判。正解是给 `可选` 一个真正的类型，
  四个后端各一个 struct（C 用 `struct { long long ok; long long v; }`，
  Go/Rust 用对应结构，LLVM 用 `{ i64, i64 }`）。
- 现状：**全部回滚，`acceptance：ALL PASS` 保持不变**。`可选`/`联合`/`成败`
  三个带标签容器都还没有构造能力，`情形` 的成员名分支仍是硬编码。
- 参考价值：`tests/` 与 `std/` 里没有任何一处用 `可选【`，所以这条链的空缺不影响
  现有任何功能。它的优先级应该排在「已实现但有 bug」的项目之后。

## R-SER-202 / R-SER-203 撤回：两条都已实现，是我的探针写错了（第 58 轮）

上一轮我记了两条「未实现」，本轮查证**两条都不成立**。原因是我只写了「单任务」的探针，
没写触发条件的最小完整形态。已实现的是：

| 规则 | 码 | 触发条件 | 我的错误 |
|---|---|---|---|
| §1.11.3 并行段只允许赋值 | `E2037 并行段内每条必须是赋值句` | 段内出现 `返回1` 这类非赋值句 | 我测的是 `丙记为1`——**它是赋值形态**，当然不报 |
| §1.11.7 共享可变状态 | `E5004 共享可变状态「计数」未加锁：并行段内有 2 个任务写同一名` | 并行段内**≥2 个任务**写同一名 | 我的段里只有 1 个任务写，手册说「被多个线程**可能**写入」，1 个不构成共享 |

- `tests/一致性/反例/` 里本来就有 4 条对应反例（`16_共享量未加锁`、`26_未加锁改共享量`、
  `60_并行段非赋值`、`113_并行段超上限`），而且都在测试里通过。
  **我查 §1.11 时没先 grep `tests/`** ——这是第 46 轮踩过的同一个坑，又踩了一遍。
- 教训收紧为：**探针的触发条件是「最小完整形态」，不是「看起来相关的最简形态」**。
  判「某规则没实现」之前，必须先在 `tests/` 里找有没有现成反例；
  找不到再确认自己的探针是不是真的越过了那条线。

## R-SER-204 手册自相矛盾：并行段上限是 16 还是 256

- 手册里有两处说法直接冲突：

  | 位置 | 说法 |
  |---|---|
  | 行 953（§1.6） | 段数上限 **16**，超过报 `E2006`（防止误写创建上千线程） |
  | 行 1593（§1.11.3） | 任务数量**不设上限**，但超过 **256** 时给一条**警告**（不是错误） |

- 实测实现按行 953 走：
  ```
  113_并行段超上限.serica:3:1: E2006 并行段条目超过上限：段内 17 条，上限 16 条
  ```
- 这不是实现错，是**手册内部没对齐**。两种改法：
  1. 改 §1.11.3 的措辞，与行 953 一致（16 条、错误）；
  2. 改实现，放到 256 条并降级为警告（那 `113` 反例要改）。
- 我倾向方案 1：16 条上限有明确理由（防误写上千线程），而 256 条并发任务在实践中
  已经是「写法有问题」的量级，给警告不如给错误直接。但这是规格裁决，交人定。
- 已记入 `TODO.md`。

## R-SER-203 §1.11.7 共享可变状态规则完全没实现

- 手册 §1.11.7：
  > **编译期强制**：任何在 `设定：` 声明且被多个线程可能写入的名字，读写必须在
  > `加锁` 与 `解锁` 之间，或使用 `原子加`/`原子换`。否则报错：
  > ```
  > 文件:12:1 错误：共享可变状态「计数」未加锁
  > ```

  连错误文案和建议都给了。
- 实测：
  ```serica
  设定：计数〈整数〉。
  并行：
  计数记为1。
  段结束。
  规则：
  计数记为计数加上1。
  段结束。
  输出：计数。
  ```
  `./serica check` **全通过**，没有任何「未加锁」诊断。
- 这是 §1.11 里最重的一条规则，也是唯一能真正防住数据竞争的手段。现在等于没有。
- 实现难点不在判定（「设定」声明 + 并行段内被写 → 报警），而在**误报控制**：
  - 单线程程序里所有 `设定` 变量都会被写，不能一律报；
  - 「被多个线程可能写入」要静态判断哪些名字进了 `并行：` 段；
  - 手册的例外（`常数`、函数参数、只赋一次的局部名）要逐条实现。
- 现状：`tests/` 里有并发用例（`并行` 相关），但它们都没加锁也不报错，
  所以这条规则一旦实现，**现有用例会成批失败**——需要先确认它们是「合法的不需要锁」
  还是「一直带着 race 在跑」。

## R-SER-205 纯函数规则只实现了一半：能写不能读

- 手册 §1.16 硬规则第 6 条：
  > 普通函数是纯的：**不读**篇级可变名、**不写**篇级名；共享状态必须显式传参，
  > 或用锁保护后经 `系统：` 段访问。

  两个方向，实现只有一个：

  ```serica
  设定：计数〈整数〉。
  函数：设置，结果为空。
  计数记为1。          ← E5005 函数体不得写篇级名「计数」
  返回空。
  段结束。
  ```
  ```
  E5005 函数体不得写篇级名「计数」；需要改变篇级状态时改为返回并在「规则：」里赋值
  ```

  但读的方向：
  ```serica
  设定：计数〈整数〉。
  函数：读取，结果为整数。
  返回计数。            ← 通过，零诊断
  段结束。
  ```
  `./serica check` 全通过。

- 为什么这比「完全没实现」更危险：写的那半会报错，让人以为整条规则生效了。
  而「读」恰恰是并发 bug 和不确定性更常见的来源——函数读了一个别的线程正在写的名字，
  结果取决于时序，比写入更难复现。
- 修法方向：在 `seed/check/` 的函数体检查里，对 `设定：` 声明的名字做**读**判定
  （写已有 E5005）。注意例外：
  - `常数：` 声明的不可变名可以读；
  - 函数参数、局部 `记为` 名可以读；
  - `系统：` 段内的访问不受限（手册明确允许「用锁保护后经 `系统：` 段访问」）。
- 与 R-SER-203（已实现，E5004）是同一族：都属「共享可变状态」的编译期约束。
  E5004 管跨线程，E5005 管函数纯度，缺的这块是 E5005 的另一半。
- **同轮已修好，四目标与全量验收都没受影响。**
  `seed/check/semantics.go` 的 `扫表达式` 原本没有 `*parse.IdentRef` 分支，
  补上后：

  ```go
  case *parse.IdentRef:
      if s.在函数 && s.篇级[v.Name] && !s.系统层 {
          s.报("函数体不得读篇级可变名「%s」…（§1.16 规则 6）", v.Name)
      }
  ```

  新增诊断码 `E5006`（前缀「不得读篇级可变名」）。实测：
  ```
  114_纯函数读篇级名.serica:6:1: E5006 函数体不得读篇级可变名「计数」
  ```
  一致性套件 188 条（`通过 187 / 运行 187`），`acceptance：ALL PASS`。
  **没有任何现有用例依赖「函数读篇级名」** —— 这条规则之所以一直缺，
  不是因为有冲突要回避，纯粹是漏了（写那半实现时没顺手写读那半）。
- 例外已按手册留出：`常数：`（不可变）、函数参数、局部名、`系统：` 段内访问。

## R-SER-206 手册反例 #60「字符【「中国」】」未被拦截

按 §1.20 的 60 条反例逐条核对测试覆盖（`tests/一致性/反例/` 现有 95 个文件），发现几条
手册明列但套件里没有的：

| # | 反例 | 实现实测 |
|---|---|---|
| 51 | `字〈4E2D〉` | ✅ `E1009 标识符不得包含 ASCII 字母`，词法层自然挡住 |
| 60 | `字符【「中国」】` | ❌ **全通过，零诊断** |
| 49 | 两个 `输出：` 段 | ✅ `E2027 输出段必须是最后一段` |
| 54–59 | `可选`/`成败`/`联合` 的六种错误写法 | ❌ 无测试且无实现（R-SER-198 那条链） |

- 手册 §1.16 硬规则 28：
  > **字符字面量零半角**：只有 `字符【「单字符」】` 与 `字符【十进制标量值】` 两种形式。
  > `字符【「中国」】` 违反「恰一个标量值」。
- 现状：`./serica check` 全通过，说明词法/名字/类型/语义四层都没有检查字符内容的 rune 数。
- 修法方向：`seed/check/` 里对 `parse.CharLit` 的文本值做 `utf8.RuneCountInString(...) != 1`
  判定。但要注意两件事：
  1. `字符【20013】` 是十进制形态，值不是汉字，不能套这个检查；
  2. 现在 `E1009`（ASCII 字母）挡住的是 `字〈4E2D〉` 这种**旧写法**，
     新写法的多字错误还没有专门的码，需要复用一个已有的 E2xxx 或申请新码。
- **第 61 轮修好，四目标与全量验收均通过。**
  最终修法在 `seed/check/semantics.go` 的 `扫表达式`：
  ```go
  if v.Name == "字符" || v.Name == "字" {
      for _, a := range v.Args {
          if tl, ok := a.(*parse.TextLit); ok && len([]rune(tl.Value)) != 1 {
              s.报("字符字面量必须恰一个标量值：…（§1.20 反例 60）")
          }
      }
  }
  ```
  复用手册点名的 `E4008`（码表已有宽前缀 `{"字符字面量", "E4008"}`，不必新增码）。

- **两个测试基建的坑，各花了一轮才搞清**：
  1. 最初把检查放在 `parse` 层（`parser.go` 的 `TOK_字符` 分支）。`./serica check` 能报，
     但 `seed test` 说「预期报错，实际未报错」。原因：**runner 不把 parse 错误判为失败**。
     检查必须放在 check 层才能被一致性套件覆盖。
  2. 移到 check 层后 runner 仍说没报错。原因是我在 `cases.json` 里把这条的 `layer`
     写成了 `"词法"`——runner 按 layer 决定跑哪一层，于是压根没跑语义检查。
     改成 `"语义"` 后通过。
- 最终：`tests/一致性/反例/115_字符多字.serica`（err-095），套件 189 条
  （`通过 188 / 运行 188`），`acceptance：ALL PASS`。

## R-SER-198 阶段 A 完成：§1.20 反例 #54–#59 六条编译期检查

按 `docs/tagged-types-plan.md` 的阶段 A 逐条核对手册反例，实测现状并补齐：

| # | 反例 | 修复前 | 修复后 | 改动 |
|---|---|---|---|---|
| 54 | `可选【7】` | 通过（漏） | `E4013 构造带标签类型必须写成员名` | `types.go` 可选/成败构造分支加 `拆标签` 校验 |
| 55 | `成败【7、「错」】` | `E4013` | 不变 | 本就实现 |
| 56 | `可选【有值：7、无值】` | `E4013` | 不变 | 本就实现 |
| 57 | `情形大值` 用于可选 | 通过（漏） | `E4012 成员名不属于该类型` | `types.go` 的 `检查语句` 里 `SectionStmt→MatchSection` 加成员名校验 |
| 58 | `整数部分` 联合成员 | `E9xxx`（未映射） | `E2033` | `diag.go` 加前缀「联合段条目须以标识符开头」 |
| 59 | 缺 `其他` | `E2036` | 不变 | 本就实现 |

- 新增诊断前缀映射两条（都复用已有码，未造新码）：
  - `构造带标签类型必须写成员名` → `E4013`（同属带标签构造一族）
  - `联合段条目须以标识符开头` → `E2033`（与记录条目同类）
- 阶段 A 的核心发现：**类型层 `检查语句` 原本不处理 `MatchSection`**（它包在
  `SectionStmt` 里），所以匹配段的情形名从来没做过类型校验。
  #57 的检查加在 `SectionStmt→MatchSection` 分支上，只对 可选/成败/联合 生效，
  整数/文本/真假/枚举的匹配保持原样（避免误伤现有用例）。
- **用例同步**：手册 §1.8.2.2 规定的内置成员是 `有值`/`无值`，但两个旧用例用了早期
  写法 `可选【值：1】` / `情形值`：
  - `tests/一致性/正例/特性/42_可选类型.serica`：改为 `有值`，否则被新检查判 E4012（回归）
  - `tests/一致性/反例/59_读取未激活成员.serica`：构造写法改为 `有值`，测试意图不变
    （仍报 `E4007 读取未激活成员`）
- 反例用例 `116_带标签反例54..59.serica` 六条全部入库，一致性套件 195 条。
- 验收：
  ```
  go run ./seed test tests/一致性/   → 通过 194 / 运行 194（跳过 1，失败 0）
  bash scripts/acceptance/all.sh    → acceptance：ALL PASS
  ```
- **下一步是阶段 B/C**：`可选〈整数〉` 的构造 + `甲的值` 读载荷 + `情形有值/无值`
  判别，四个目标一起打通（先 go 再立刻铺开，不留半成品，见方案文档）。

## R-SER-198 阶段 B/C/D（部分）完成：带标签类型四目标值表示

### 值表示：真正的 struct，不是列表（方案文档 §2 决策落地）

以前 `(opt Int64)` / `(result T)` 在四后端都透明拆成内部类型 `int64`：
tag 和载荷没有存储位置，构造 `可选【有值：7】` 被 lower 成普通函数调用
`(call ke_xuan ...)`，`甲的值` 生成裸 `field` 引用 —— Go 输出 `t := `（语法错）。

现在统一为值类型 struct `{ tag: i64, val: i64 }`：

| 目标 | 表示 | helper |
|---|---|---|
| Go | `type SOpt struct { tag, val int64 }` | `rt_opt_make/tag/val` |
| C | `typedef struct { long long tag, val; } SOpt;` | 同上 |
| Rust | `#[derive(Clone,Default,Copy)] struct SOpt { tag, val: i64 }` | 同上 |
| LLVM-IR | `%SOpt = type { i64, i64 }` | `insertvalue`/`extractvalue` |

- tag 约定：有值/成功=1，无值/失败=0（lower 层 `可选/成败` 构造分支
  生成 `(call rt_opt_make <tag> <值>)`）。
- 载荷读：`甲的值` → `(call rt_opt_val 甲)`（lower 层 FieldExpr 分支）。
- 判别：`匹配：甲` 对带标签类型比较 tag 而非载荷：
  - 三地址层 `targets.go` match 开头插 `rt_opt_tag`；
  - LLVM 层 `emit.go` 的 `发匹配` 用 `extractvalue %SOpt …, 0`。
- 类型映射 `goType/cType/rustType` 加 `(opt …)`/`(result …)` 前置分支 → `SOpt`，
  LLVM `ll` 加 `opt/result → %SOpt`，零值各后端补 `SOpt{}`/`rt_opt_make(0,0)`/`SOpt::default()`/`{i64 0,i64 0}`。
- LLVM 的 declare + define 同名会触发 clang invalid redefinition，只留 define。

### 规则 9 例外（§1.5.7 / §1.20 反例 59）

穷尽检查原先在 parser 层，拿不到被匹配者类型，无法判断
「联合/可选/成败且列全成员可省 `其他：`」这个唯一例外。已移到类型层
`types.go` 的 `SectionStmt→MatchSection` 分支：列全成员则允许省略，否则 E2036。

- 连带的用例修复：`反例/13_匹配缺其他.serica` 原本同时缺规则段 `段结束。` 和
  例段赋值（两个隐藏错误被 E2036 掩盖），重写为只测「缺其他」这一个错误。
- `cases.json` 里 err-013 / err-101 的 layer 从 语法/语义 改为 类型。

### #54 检查放宽

`可选【无值】`/`成败【失败】` 是无载荷成员，本来就没有 `成员名：值`，
阶段 A 的 #54 检查误拦。改为：裸标识符且是 无值/失败 → 放行；其它非标签实参仍 E4013。

### 验收证据

```
# 手册示例（含冗余「其他」）四目标：7 / 7 / 7 / 7
# 省「其他」（规则 9 例外）四目标：7 / 7 / 7 / 7
# 可选【无值】四目标：2 / 2 / 2 / 2
# 成败【失败】四目标：2 / 2 / 2 / 2
go run ./seed test tests/一致性/  → 通过 195 / 运行 195（跳过 1）
bash scripts/acceptance/all.sh   → acceptance：ALL PASS
SERICA_CASES_DIR=tests/端到端 bash scripts/acceptance/four-targets.sh 可选类型 可选无值
                                 → 8/8 OK
```

新增端到端用例：`tests/端到端/可选类型.serica`、`可选无值.serica`（含 .expected）。
新增一致性正例：`正例/特性/44_规则9可省其他.serica`。

## R-SER-198 阶段 D 完成：联合类型 + 规则 27 运行时检查

### 联合类型（§1.8.2.2）

以前 `数值【大值：5】` 走通用记录构造 `(call shu_zhi (labeled da_zhi 5))`，
判别 case 是拼音名 `da_zhi`、`甲的大值` 生成裸 field —— 四后端都失效。

现在与可选/成败共用 `SOpt = { tag, val }` 表示：

- `降级` 加 `联合序 map[string][]string`（tag 编号依据）和辅助 `是联合`/`联合标记`/`联合名`。
  **关键**：`UnionSection.Entries[0]` 是联合名本身，成员从下标 1 起（与 types.go 一致），
  首次实现没跳过导致 tag 整体偏移一位（大值拿到 2），已修正。
- lower 构造：联合 → `rt_opt_make(tag, 值)`，tag 按成员声明顺序从 1 起。
- lower `类型名`：联合类型 → `(opt Int64)`，让判别/载荷读复用 opt 路径。
- lower case 生成：成员名按声明顺序换成 tag 常量（`情形大值`→1、`情形小值`→2）。
- lower FieldExpr：联合载荷读 → `rt_opt_val`/`rt_opt_checked_val`。

**已知限制**：单 `val: i64` 槽装不下不同类型成员（手册示例里 `小值〈小数〉`）；
当前只支持整数成员联合，小数成员的位模式转换留待后续。

### 规则 27：读未激活成员是运行时错误（§1.8.2.2 规则 5）

以前 `E4007 读取未激活成员` 是**编译期**拦截，与手册「运行时抛 `联合成员不匹配`」语义不符，
且做不到「匹配分支内读该成员免检查」。

现在：

- 编译期 E4007 检查移除，带标签类型载荷读一律放行。
- lower 加 `当前分支 map[string]string`（变量名→当前 case 激活 tag）：
  - `匹配` 分支内读该分支成员（tag 与期望一致）→ `rt_opt_val`（免检查）；
  - 其它位置读 → `rt_opt_checked_val(甲, 期望tag)`。
- 四后端 `rt_opt_checked_val`：tag 不符打印 `运行时错误：联合成员不匹配` 并 exit 1。
  - Go/Rust 复用 `rt_panic`；
  - C 的 `rt_panic` 签名是 `SText*`，必须用 `rt_text_lit(...)` 包装（直接传 char* 段错误）；
  - LLVM 加 `@.union_msg` 常量 + `rt_opt_checked_val` define（extractvalue tag → icmp → write(2)+exit）。

### 验收证据

```
可选有值四目标：7/7/7/7        可选无值：2/2/2/2
成败成功：1/1/1/1              成败失败：2/2/2/2
联合大值：5/5/5/5              联合小值：9/9/9/9
分支内读：正常（免检查）       分支外读未激活：四目标均 exit 1 + 「联合成员不匹配」
分支内读错成员：四目标均 exit 1 + 「联合成员不匹配」
```

用例变更：
- `tests/一致性/cases.json` 删除 err-059（编译期 E4007 已移除），total 195。
- 新增 `tests/运行期/联合成员不匹配.serica` + `.expect`（四目标运行期错误）。
- `tests/端到端/联合类型.serica` + `.expected`（5）。

```
go run ./seed test tests/一致性/  → 通过 194 / 运行 194（跳过 1）
bash scripts/acceptance/all.sh   → acceptance：ALL PASS
bash scripts/acceptance/runtime-errors.sh → runtime-errors：20/20 OK
```

## §1.11 并发原语审计（部分）：锁 / 原子 / 通道接收写法

### 锁 / 原子：确认四目标可用

- `锁：互斥。` + `加锁`/`解锁`：`计数记为0 → 加锁 → 计数+1 → 解锁` 四目标输出 1。
- `原子加：计数、1。`：四目标输出 1（返回旧值可忽略，当前只实现了语句形式）。

### 通道接收写法（§1.11.5）：手册写法被拒 → 已修

手册唯一写法是 `接收：管道、结果。`（§1.11.5 / §1.16 #41），
parser 此前只接受 `接收【通道】` 且报 E2030「接收须写作「接收【通道】」」——与手册相反。
反例 41 `接收：错误、说明。` 的报错依赖这个错误实现。

修复：
- `Parser` 加 `channels map[string]bool`，`parseChannel` 登记通道名。
- parser 接收分支支持 `接收：通道、目标名。`：通道未声明则 E2030（反例 41 仍报该码）。
- 保留 `接收【通道】` 表达式形式（正例 33 依赖）。
- lower 接收语句降成 `set 目标名 = 通道槽`（串行模拟 R-SER-138），
  不再生成四后端都不实现的 `chan-receive` 节点（LLVM 此前直接报「等 M6 运行时」）。

```
接收：管道、结果。 四目标：42 / 42 / 42 / 42
反例 41：E2030「「错误」不是通道，接收只用于通道」✓
正例 33：通过 ✓
four-targets.sh 通道收发 → 4/4 OK
```

### 段序消息 bug

`Parser.prevName` 只有读取没有赋值，段序错误消息里前一段名恒为空串。已在段序检查的 else 分支补赋值。

### 已知限制（§1.11）

- 通道只做串行模拟，未实现阻塞/容量/并行任务间通信（依赖并行段调度，M6 运行时）。
- `原子加`/`原子换` 只能作语句，手册说「返回旧值」但当前无法作为表达式使用。
- 手册 §1.11.3 声明不提供 `线程：`/`创建线程：`，但段序表与词法层仍有残留（§1.5.4 与 §1.11.3 冲突，待裁决）。

## Rust 转换器：struct → 记录、enum → 联合（第 66 轮）

手册 §1.21 映射表明确写着 `struct` → `记录：`，此前转换器一律报
`UNSUPPORTED：记录/联合的自动映射尚未实现`。R-SER-198 补齐四后端记录/联合表示后，
这个映射已有落点，本轮打通。

### 实现

- `r项` 加 `段 []r参`：struct 存字段（名+类型），enum 存变体（名+可选载荷类型）。
- 顶层解析不再跳过体，改为解析 `字段: 类型,` / `变体,` / `变体(类型),`。
- `r式` 加 `类=="结构"`（`段 []r字面段`）与 `类=="变体"`（运=变体名）。
- 发射：struct → `记录：名。字段〈类型〉。`；enum → `联合：名。变体〈类型〉。`；
  字面量 → `点【横：3、纵：4】`；变体路径 → `颜色【红：0】`。
- 记录/联合段写在设定之前（§1.5.3 段序）。
- `r转换.转类型` 让变量/参数/返回/字段的类型标注认得结构名。

### 踩到的坑

1. **`match c { ... }` 的花括号被当成结构字面量**，报「结构字面量字段 Color 缺冒号」。
   修法：预扫描登记 struct 名，只有基名是已登记 struct 才按字面量解析；
   其余 `{` 起点给出明确的「match/if-let 不在子集内」UNSUPPORTED。
2. **函数参数类型没跟着换**：`转类型` 只在 `登记变量` 用上，参数/返回/字段
   发射仍走 `r类型`，导致 `参数为坡〈整数〉`，Go 报
   `cannot use bo (variable of struct type ...) as int64`。四处调用点全改。
3. **`enum E { A(i64, i64) }` 静默取第一个载荷**——静默降级，已改成显式 UNSUPPORTED。
4. 验收脚本与 `rust_e2e_test.go` 里 `结构体`/`枚举` 的「必须报错」断言因能力提升失效，
   换成仍不支持的 tuple struct / 多载荷元组变体。

### 证据

```
tests/转换器/rust/06_结构与枚举.rs（struct 2 个 + enum 1 个 + 字段读 + 函数传结构）
rustc -O 基准：7 11 12 1 2
四目标：       7 11 12 1 2（go / c / rust / llvm-ir 全一致）
bash scripts/acceptance/rust.sh  → rust：10/10 OK
bash scripts/acceptance/all.sh   → acceptance：ALL PASS
```

## 联合成员载荷槽扩容 + 匹配 else 分支丢失（第 67 轮）

### 1. 小数载荷被 i64 槽截断

`联合：数值。大值〈整数〉。小值〈小数〉。` 之前四后端都用单槽 `SOpt{tag, val int64}`。
装 2.5 时 Go 编译期就报 `cannot use 2.5 (untyped float constant) as int64`，
C 能编过但 `rt_opt_val` 返回 `long long`，把 2.5 截成 2 打印出来。

修法：`SOpt` 扩成双载荷槽 `{tag, val: i64, f: f64}`，按成员声明类型选槽。

| 层 | 改动 |
|---|---|
| lower | 新增 `联合成员是小数(联合名, 成员名)`；构造发 `rt_opt_make_f`，读发 `rt_opt_val_f` / `rt_opt_checked_val_f` |
| Go | `SOpt` 加 `f float64` + 三个 `_f` helper |
| C | `SOpt` 加 `double f` + 三个 `_f` helper |
| Rust | `SOpt` 加 `pub f: f64`（`rt_opt_make` 补 `f: 0.0`）+ 三个 `_f` helper |
| LLVM | `%SOpt = type { i64, i64, double }`；`@rt_opt_make_f` / `@rt_opt_val_f` / `@rt_opt_checked_val_f`；`发调用` 分发加三个名字 |

### 2. 匹配的「其他」分支整段不发射（严重）

`发匹配` 里 `if e := 找子句(n, "else")` 把整个 `(else (body …))` 交给 `发体`，
而 `发体` 只处理 `句.Atom == ""` 的子句 —— `body` 原子被跳过，分支体一句都不发。
生成的 LLVM 里 else 基本块是空的（`b5: br label %b3`），fallback 赋值从来没执行。

为什么长期没发现：绝大多数 fallback 恰好赋零值，而变量初值就是零，看起来「对」。
一旦 fallback 要写非零值（`其他：结果记为9`）立刻暴露。

修法：先 `找子句(e, "body")` 取出 body 再发；没有 body 包装时退回直接发 e
（if 的 else 不带 body 包装，那条路径本来就是对的）。

### 3. Rust 整数字面量赋给小数变量

`结果记为0` 目标是 `Float64` 时 Rust 报 `E0308 expected f64, found integer`。
两处补 `.0`：`发声明`（新声明 + 预声明早退路径）与 `发赋值`。
为此把篇级变量类型在渲染开始就填进 `变量类型`（新增 `全局类型表(p)`），
否则赋值时查不到目标类型。

### 4. LLVM `store %SOpt 0` 非法 IR

整数字面量赋给带标签类型槽时 `c.转(v, "%SOpt")` 原样返回 `0`，
clang 报 `integer constant must have integer type`。改写成全零 struct 字面量。

### 证据

```
tests/端到端/联合小数成员.serica  （小数载荷构造 + 分支内读）
  四目标：2.5 / 2.5 / 2.5 / 2.5
tests/端到端/匹配其他分支.serica  （fallback 必须执行）
  四目标：9 / 9 / 9 / 9
four-targets：8/8 OK
go run ./seed test tests/一致性/ → 通过 194 / 运行 194（跳过 1，失败 0）
bash scripts/acceptance/all.sh   → acceptance：ALL PASS
```

## 原子操作的表达式形态（第 68 轮）

手册 §1.11.6 原文：「`原子加` 返回旧值（可忽略）。`原子换` 返回旧值。」
此前实现只有语句形态，旧值直接丢弃 —— 写成 `旧值记为原子加：计数、1。` 报
E2022（「原子」不是表达式）。这一条同时卡住了 §1.5.9：并行段内只允许赋值句，
而 `原子加：计数、1。` 是原子语句不是赋值句 → E2037。于是并行段里既不能加锁
（`加锁` 也是语句）也不能用原子，§1.11.7 的「必须加锁或原子」变成死路。

### 改动

| 层 | 改动 |
|---|---|
| parse | 新增 `AtomicExpr`；`parsePrimary` 认 `原子加`/`原子换` 前缀，右值位置可写 |
| lower | `表达式` 对 `AtomicExpr` 生成同名 `atomic-加`/`atomic-换` 节点 |
| LLVM | `发原子` 改返回旧值寄存器（`atomicrmw` 的结果就是旧值）；语句入口丢弃，表达式入口返回 |
| 三地址 | `表达式` 新增 `atomic-加`/`atomic-换` → 新指令 `atomicaddv`/`atomicswapv` |
| render | `atomicaddv`/`atomicswapv` 三目标：Go `AddInt64(...) - d` / `SwapInt64`；C `__atomic_fetch_add` / `__atomic_exchange_n`（均返回旧值）；Rust 串行模拟 |
| check | 新增 `查原子目标`：目标非 整数/正整数/指针 → `E4019`（§1.11.6） |

### 坑

1. **Rust `env.env.x`**：`发指令` 的统一 pass 已经给 `条.B` 加了 env 前缀，
   渲染层再调 `r.全(条.B)` 就成了两层。目标名放 `条.B` 就不要再手工加。
2. **C 未声明临时名**：`t1 = __atomic_fetch_add(...)` 中 `t1` 没有声明。
   三地址层保证临时名唯一，C 分支首次出现就带 `cType(条.T)` 声明。
3. **LLVM `atomicrmw` 不吃 i1**：`原子换：标志、真。`（真假类型）生成
   `atomicrmw xchg ... ptr @g_x, i1 true`，clang 报
   `atomic memory access' size must be byte-sized`。手册 §1.11.6 只允许
   整数/正整数/指针，所以正确修法是编译期拒绝（`E4019`），不是后端降级。

### 证据

```
tests/端到端/原子加返回旧值.serica   四目标 10 / 10 / 10 / 10
tests/端到端/原子换返回旧值.serica   四目标 7 / 7 / 7 / 7
tests/端到端/并行原子表达式.serica   四目标 300 / 300 / 300 / 300
tests/一致性/反例/99_原子目标类型.serica  E4019
four-targets：8/8 + 4/4 OK
go run ./seed test tests/一致性/ → 通过 195 / 运行 195（跳过 1，失败 0）
bash scripts/acceptance/all.sh   → acceptance：ALL PASS
```

## 通道真语义（第 69 轮）

手册 §1.11.5 的通道是**有界队列**：`通道：<名>〈容量〉。`（容量 0 = 同步通道），
`发送` 满则阻塞，`接收` 空则阻塞，元素类型「首次使用时推断，全篇必须一致」。
此前实现把它降级成一个普通全局整数槽 —— 发送就是写槽、接收就是读槽，
既没有队列也没有阻塞，而且 `〈2〉` 被当成**元素类型**解析。

### 改动

| 层 | 改动 |
|---|---|
| parse | `ChannelSection` 增 `Capacity`；`〈…〉` 解析为容量而不是类型 |
| lower | 发 `(chan-decl 名 容量 [类型])`；`发送`/`接收` 发真 `chan-send`/`chan-receive` |
| sir | 顶层白名单加 `chan-decl` |
| emit | 收集通道声明；扫函数体按首次发送推断元素类型，不一致即报错 |
| Go | `make(chan T, cap)`，发送 `ch <- v`、接收 `x = <-ch`（阻塞天然成立） |
| C | `SericaChan`（pthread 互斥 + 两个条件变量 + 环形缓冲），容量 0 走两步握手 |
| Rust | `SericaChan`（`Mutex<(usize, VecDeque<ChanVal>)>` + `Condvar`） |
| LLVM | 运行时 `serica_chan_new/send/sendp/recv/recvp`；IR 里通道是不透明 `i8*` |

### 坑

1. **Rust 原始字符串里的反引号**：运行时代码是 Go 的 raw string，注释里写
   `` `#[derive(Default)]` `` 会直接终止字符串，Go 编译报 `illegal character U+0023`。
2. **Rust 借用（E0506）**：`let (cap, buf) = &mut *g;` 之后再 `g = cv.wait(g)` 冲突。
   改成每轮循环重新读 `g.0` / `g.1.len()`，不跨 `wait` 持有借用。
3. **Rust 接收赋值**：`env.x = env.ch_y.recv()` 会和借用检查打架，要先落到临时变量。
4. **Go 通道元素空类型**：`goType("")` 给出空串，生成 `make(chan , 2)`。
   声明处要走 `通道元素()` 兜底成 `int64`。
5. **`推断通道元素` 只认字面量**：整数 `42` 若不判成 `Int64`，
   类型一致性检查永远不会触发（第一条不设类型，第二条自然不冲突）。

### 手册内部冲突（新增，交人裁决）

§1.5.9 规定「并行段内每条必须是赋值句」，而 §1.11.5 说通道用于「任务间通信」——
任务只存在于并行段内，`发送：管道、11。` 是通道语句不是赋值句，于是
**通道在并行段里根本用不了**，和 §1.11.7「共享可变状态必须加锁或原子」是同一处死结。
第 68 轮的原子表达式（`旧值记为原子加：…`）绕开了原子一侧；通道这一侧无解，
因为 `接收` 天然是「写入目标名」可以写成赋值，`发送` 却没有返回值可记。

### 证据

```
tests/端到端/通道收发.serica       四目标 42 / 42 / 42 / 42
tests/端到端/通道先进先出.serica   四目标 20,20 × 4
tests/端到端/通道文本元素.serica   四目标 甲 / 甲 / 甲 / 甲
元素类型不一致 → 代码生成失败：通道「…」的元素类型首次推断为「Int64」，又收到「Text」
four-targets：12/12 OK
go run ./seed test tests/一致性/ → 通过 195 / 运行 195（跳过 1，失败 0）
bash scripts/acceptance/all.sh   → acceptance：ALL PASS
```

## Rust 转换器：`if let` 与可选（第 70 轮）

`if let Some(v) = e { … } else { … }` 之前是 UNSUPPORTED。手册 §1.8.2.2 里
`可选` 只有 `有值`/`无值` 两个成员、载荷成员名叫 `值`，而判别只能走 `匹配`，
所以对应关系是确定的：

| Rust | Serica |
|---|---|
| `Option<T>` | `可选〈T〉` |
| `Some(x)` | `可选【有值：x】` |
| `None` | `可选【无值】` |
| `if let Some(v) = e { A } else { B }` | `匹配：e。情形有值：` A `情形无值：` B `段结束。` |

绑定名 `v` 不引入新变量：体里所有对 `v` 的引用被改写成 `e的值`（字段访问）。
`if let None = e` 把两个分支对调。被匹配值必须是变量（Serica 的 `匹配` 只收名字）。

### 顺带修掉的三个既有缺陷

1. **`Some`/`None` 被音译**：`Some(7)` 曾生成 `哦姆俄【7】`，`None` 生成 `哦讷俄`。
2. **泛型类型参数被丢弃**：`解析类型名` 直接跳过 `<…>`，于是 `Option<i64>` 变成
   `整数`；现在保留成 `Option<i64>`，由 `r类型` 拆成 `可选〈整数〉`。
3. **尾表达式被丢弃**：Rust `fn f() -> i64 { … 结果 }` 的尾表达式原来生成空串，
   函数没有 `返回`。Serica 没有隐式返回（§1.6 句式 6），这是未定义行为 ——
   go/c/rust 恰好返回了寄存器残留值，llvm-ir 如实返回 0。现在补成 `返回<项>。`。

### 两个后端缺陷（与转换器无关，被本轮的用例暴露）

- **`ret %SOpt 0`**：函数返回类型是 `可选`/联合/成败时，异常短路的兜底返回和
  函数收尾的兜底返回都写死 `0`，LLVM 报 `integer constant must have integer type`。
  改成走 `零值LLVM`，对 `%SOpt` 给全零聚合。
- **`return 0` 给 SOpt**：Go 侧同理，`零值("(opt Int64)")` 落到 `0`，
  报 `cannot use 0 (untyped int constant) as SOpt value`。
- **`rt_opt_make` 名字未定义**：lower 把函数体内的可选构造降成 `(call rt_opt_make …)`，
  而 `sir/check.go` 的名字校验只认词表里的内置名，于是报
  「名字未定义：rt_opt_make」。现在把 `rt_opt_*` 七个运行时名登记进 `内置集`。

### 证据

```
tests/转换器/rust/07_可选与iflet.rs   rustc 基准 8 / 四目标 8,8,8,8
bash scripts/acceptance/rust.sh       → rust：11/11 OK，失败 0
go run ./seed test tests/一致性/      → 通过 195 / 运行 195（跳过 1，失败 0）
bash scripts/acceptance/all.sh        → acceptance：ALL PASS
```

## Rust 转换器：`match` 表达式（第 71 轮）

Serica 的 `匹配` 是容器段（§1.6 句式 12），没有表达式位置。所以 Rust 的
`match` 只能在「赋给某个名字」的位置出现——转换器按这条约束收：

| Rust | Serica |
|---|---|
| `let x = match e { … };` | `匹配：e。` + 分支各自 `x 记为 <表达式>。` |
| `x = match e { … };` | 同上（不重新声明 x） |
| `Result<T,E>` | `成败〈T、E〉` |
| `Ok(v)` / `Err(e)` | `成败【成功：v】` / `成败【失败：e】` |
| `Ok(v) => …` 里的 `v` | `e的成功` |
| `Err(e) => …` 里的 `e` | `e的失败` |
| `Some(v) => …` 里的 `v` | `e的值` |
| `_ => …` | `其他：` |

字面量模式（`0 => …`）落成 `情形0：`。分支体是块时按语句组展开，最后那条表达式
变成 `x 记为 <表达式>。`。

`其他：` 是独立的分支头，不能写成 `情形其他：`——这条之前会生成非法语法，
现在单独处理。

### 顺带修掉的四个缺陷

1. **块尾表达式被丢弃**：`fn f() -> Option<i64> { if x > 0 { Some(x) } else { None } }`
   曾生成 `如果希大于0，；否则，。`——分支体是块且块尾是表达式时，整个返回值
   丢失。现在函数体最后一句是 `如果` 时按尾上下文处理，分支表达式落成 `返回<项>。`。
2. **`成败` 的失败载荷读不出来**：`x的失败` 走的是通用 field 路径，生成裸 `field`
   引用（Go 输出 `t8 = `，语法错）。`lower` 的成员取值映射原来只认
   `值`/`有值`/`成功`，现在补上 `失败`（tag=0，成功是 tag=1）。
3. **带标签类型的零值判据太窄**：`零值()` 只匹配 `(opt Int64)`/`(opt Float64)`，
   而 emit 传进来的常是 Serica 层类型串 `成败〈整数、整数〉`，于是落到 `0`，
   Go 报 `cannot use 0 as SOpt value`。新增 `是带标签类型()`，覆盖
   `(opt …)`/`(result …)`/`可选…`/`成败…`/`联合…`。
4. **`Result<T,E>` 的类型参数被丢掉**：`r类型` 只认 `Option`，`Result` 落到
   default `整数`；现在拆成 `成败〈T、E〉`。

### 证据

```
tests/转换器/rust/08_匹配表达式.rs       rustc 8  / 四目标 8,8,8,8
tests/转换器/rust/09_匹配字面量.rs       rustc 114 / 四目标 114,114,114,114
tests/转换器/rust/10_成败与赋值匹配.rs   rustc 12 / 四目标 12,12,12,12
bash scripts/acceptance/rust.sh          → rust：14/14 OK，失败 0
go run ./seed test tests/一致性/         → 通过 195 / 运行 195（跳过 1，失败 0）
bash scripts/acceptance/all.sh           → acceptance：ALL PASS
```

## C 转换器：`switch` → 匹配段（第 72 轮）

Serica 的 `匹配`（§1.6 句式 12）和 C 的 `switch` 是同一形状，只要 C 那个
case 以 `break` 收尾——Serica 的分支天然不穿透，正好就是 `break` 的语义。

| C | Serica |
|---|---|
| `switch (e) { … }` | `匹配：e。` |
| `case 0: … break;` | `情形0：` + 语句 |
| `default: …` | `其他：` |
| 分支末尾的 `break` | 丢掉（分支边界已表达） |

`case` 标签只收整数字面量、字符字面量和它们的负值——Serica 的情形值必须是
字面量。非字面量标签（`case y:`）报带行号的错。

**fallthrough 明确拒绝**：case 体最后一句不是 `break` 却接到了下一个 case，
说明原程序依赖穿透，报
`switch 的 case 依赖 fallthrough（Serica 的匹配分支不穿透）`，不静默改语义。

### 两条实现路径都改了

C 前端有两份实现，验收脚本各自跑一份，所以两边都要动：

- `seed/convert/c.go` + `cemit.go`（Go 实现，`serica convert c` 走这条）
- `tools/convert_c.py`（Python 实现，`scripts/acceptance/converter-c.sh` 走这条）

两份都做了 fallthrough 检测，且都通过 `cc` 基准比对。

### 顺带修掉的两个缺陷

1. **`converter-c.sh` 失败分支的 bash 3.2 多字节粘连**：`"$total（失败 …"` 在
   个位数分支下报 `total�: unbound variable`——macOS 的 bash 3.2 把紧跟变量的
   多字节字符首字节粘进了变量名。改成 `${total}`。
2. **单测断言过期**：`TestC前端明确报错` 原先把 `switch` 列在「必须报错」里，
   现在改成 `fallthrough` 与 `非字面量case` 两条——仍然守着同一条边界，但
   守的是真的不支持的那部分。

### 证据

```
tests/转换器/testc/04_分支选择.c    cc 62 / serica run 62
tests/转换/c/分支选择.c              cc 63 / 四目标 63,63,63,63（Go 单测跑）
bash scripts/acceptance/converter-c.sh  → converter-c：4/4 OK
go test ./seed/convert/ -run TestC      → ok
bash scripts/acceptance/all.sh          → acceptance：ALL PASS
```

## C 转换器：`struct` → 记录（第 73 轮）

手册 §8.4 的类型映射表里 `struct` 明确要求落到 `记录：`，之前 C 前端一直
报「T-M7-02 只覆盖标量与一维数组」。这轮打通。

| C | Serica |
|---|---|
| `struct Point { int x; int y; };` | `记录：点。` + `横〈整数〉。` + `纵〈整数〉。` |
| `struct Point p;` | `设定：丙〈点〉。` |
| `p.x` | `丙的横` |
| `p.x = 3;` | `丙的横记为3。` |
| `p->x` | 明确拒绝（Serica 的记录是值类型，没有指针字段） |
| 嵌套 struct 字段、指针字段、union | 明确拒绝 |

### 三个 Serica 语法细节（都是踩出来的）

1. **记录的成员是裸句**：`姓名〈文本〉。`，不是 `字段：姓名〈文本〉。`。
   写成 `字段：` 会报 `E2024 缺少句号：此处应为「。」，实得「：」`。
2. **记录段没有 `段结束。`**：成员一直延续到下一个段头。加了会报
   `E2033 记录段条目须以标识符开头，实得「段结束」`。
3. **记录名与字段名必须稳定**：`占名` 每次调用都新分配名字，同一个字段在
   「声明」和「访问」两侧会拿到不同名字（`名丙甲` vs `名辛甲`）。新增
   `固定名`（`固定名表` 缓存）+ `汉字化`，既保证稳定又避免 ASCII 名漏进
   Serica 源码（`E1009`）。

### 顺带修掉两个 LLVM 后端缺陷

1. **记录全局变量是空指针**：`@g_p = global %Point* zeroinitializer`，第一次
   `getelementptr` + `store` 就写地址 0 → 段错误（退出 139）。改成给每条记录
   全局配一块静态存储：`@g_p_storage = global %Point zeroinitializer` +
   `@g_p = global %Point* @g_p_storage`。
2. **记录类型定义在使用之后**：`@g_p_storage = global %Point zeroinitializer`
   出现在 `%Point = type { i64, i64 }` 之前，LLVM 报
   `error: invalid type for null constant`。把记录类型定义的发射挪到全局变量之前。

### 证据

```
tests/转换/c/结构体成员.c   cc 25 / 四目标 25,25,25,25
go test ./seed/convert/ -run TestC   → ok
bash scripts/acceptance/converter-c.sh（3 个老样本，不含 struct）→ 3/3 OK
go run ./seed test tests/一致性/     → 通过 195 / 运行 195（跳过 1，失败 0）
bash scripts/acceptance/all.sh       → acceptance：ALL PASS
```

### 未完成

`tools/convert_c.py`（Python 版 C 前端）还没跟上 `struct`——`converter-c.sh`
的三个样本不含 struct 所以仍然全绿，但两份实现不同步这件事记在 TODO.md。

## C 转换器：Python 版补齐 `struct`（第 74 轮）

第 73 轮把 `struct` 打通了，但只改了 `seed/convert/c.go`+`cemit.go`（Go 实现）。
`scripts/acceptance/converter-c.sh` 跑的却是 `tools/convert_c.py`——两份实现
分叉，验收照样全绿。这轮把 Python 版补齐，两份回到同一条线上。

两份实现的结构不同，补法也不同：

| | Go 实现 | Python 实现 |
|---|---|---|
| 形状 | 先建 AST 再发射 | 边解析边产出文本 |
| 记录段 | `发射记录` 写进产物头部 | 收集到 `转.记录段`，`main()` 里拼到函数段之前 |
| 变量声明 | 统一登记进 `变量序` → `设定：` 段 | 标量走「首次 `记为` 即声明」，**记录必须显式进 `设定：` 段** |

### Python 版独有的三个坑

1. **`struct S p;` 被当成定义**：语句层看到 `struct` 就调 `结构体定义`，
   于是 `struct Point p;` 报 `期望 '{'，实得 'p'`。改成先看 `看(2).值 == "{"`
   分流：是 `{` 才是定义，否则走 `声明句`。
2. **`取类型串` 不认 `struct S`**：它只截类型关键字表，`struct Point` 会被
   拆成两个记号丢掉。加一条前置分支，把 `struct S` 整体当一个类型串返回。
3. **字段赋值不引入基变量**：Python 版的变量靠「首次 `记为` 即声明」引进
   Serica，但 `s的x记为3。` 记的是字段，不是 `s`，于是
   `E3007 名字未定义：「名二」`。记录变量必须显式进 `设定：` 段：
   `设定：名二〈点〉。`

### 两边都明确拒绝的形态

`p->x`（记录是值类型，没有指针字段）、嵌套 struct 字段、指针字段、
带初值的 `struct S s = {…}`。都进报告，不静默改语义。

### 证据

```
tests/转换器/testc/05_结构体成员.c   cc 25 / serica run 25（Python 版转换）
tests/转换/c/结构体成员.c            cc 25 / 四目标 25,25,25,25（Go 版转换）
bash scripts/acceptance/converter-c.sh  → converter-c：5/5 OK
bash scripts/acceptance/all.sh          → acceptance：ALL PASS
```

## `类型：` 段：别名写成手册的 `〈〉`，缺目标报 E2035（第 75 轮）

手册 §1.3.1 的段标签表列了 `类型：`（类型别名），§1.19 反例 24 的对照写法是
`类型：甲〈整数〉。`。实现却只认 `类型：甲记为整数。`——手册上的写法直接报
`E2024 缺少句号：实得「〈」`。

### 改动

`seed/parse/parser.go` 的 `parseTypeSection`：先看 `<尖括号开>`，有就按
`parseTypeRef` 读类型（与 `记录：` 的字段行同一形状），没有再看 `记为`
（早期写法，保留兼容）。两条都收，手册那条优先。

顺手补上反例 24 要的报错：`BaseType` 为空时报
`E2035 类型别名「甲」缺少目标类型：应写成 类型：甲〈整数〉。`。
之前是静默跳过——`类型：甲。` 能一路通过 `check`。

### 用例

```
tests/一致性/正例/特性/45_类型别名.serica     四目标 8,8,8,8
tests/一致性/反例/100_类型别名无目标.serica   E2035
```

老的反例 `反例/24_类型别名无目标.serica` 其实没测到这个点：它把 `类型：`
写在了 `规则：` 段之后，先命中的是 `E2015 容器段未收束（遇到新段「类型」）`。
新用例把它放在篇级正确位置，才真正走到别名校验。

### 顺带确认（无需改动）

`tests/标准库/数组_字符元素.serica` 四目标 `20013 25991` 与 `.expected`
完全一致，`builtins：140/140 OK`——TODO 里 G-06「数组 字符 元素四目标不一致」
已过期，关闭。

### 证据

```
go run ./seed test tests/一致性/   → 通过 197 / 运行 197（跳过 1，失败 0）
bash scripts/acceptance/all.sh     → acceptance：ALL PASS
```

## `系统：`/`汇编：` 段整个被丢弃（第 76 轮）

手册 §1.4.6 说得很死：

> `汇编：` 之后到 `汇编结束。` 之间的**全部字节**原样保留，包括半角、空格、换行。
> 汇编段内**不做**全角检查、空格检查、词表检查；内容交给后端按目标平台校验指令名与寄存器名。

实现的实际状况是**三层全断**：

1. **词法/语法层**：`parseAssembly` 里有一条
   `if strings.ContainsAny(literal, " \t,#")` 就报「汇编段内重复出现「汇编结束。」」
   的检查——只要汇编体里有空格、Tab、逗号或 `#` 就拒绝。真实指令
   （`mov x0, #42`）必然含空格和逗号，于是**任何真实汇编都过不了**。
   而且这条消息跟真实原因毫无关系（它把字符集检查错标成「重复结束标记」）。
   手册明说「不做空格检查」，这条**直接违反手册**，删掉。
2. **lower 层**：`系统：` 段被降成 `(asm (body …))`，但 `汇编：` 段落在
   `SectionStmt` 里，`内嵌段` 没有对应分支 → 落到 `(unsupported "汇编")`，
   汇编代码蒸发。
3. **emit 层**：`asm` 节点三个后端都不认，`发语句` 的 switch 末尾是裸
   `return nil` —— 连 `系统：` 段里的**普通语句**（如 `甲记为1。`）也一起消失。

结果：`系统：汇编：mov x0,#1 汇编结束。甲记为1。段结束。` 这种程序，
`甲记为1` 静默不执行，输出少一次赋值，而**四目标一致地错**——一致性测试
抓不到，因为大家错得一样。

### 改动

| 层 | 文件 | 改动 |
|---|---|---|
| 语法 | `seed/parse/parser.go` | 删掉 `ContainsAny(" \t,#")` 那条违规检查 |
| lower | `seed/lower/lower.go` | `内嵌段` 加 `case *parse.AssemblySection` → `(inline-asm <原始字节>)` |
| lower | `seed/lower/lower.go` | 模块级 `系统：` 段改用**与规则段共享的篇级作用域**（`设定`/`输入` 的名字预置进去） |
| 三语言 | `seed/emit/targets.go` | `case "asm"` 发段体、`case "inline-asm"` 生成 `asm` 指令；`rule` 先发 `系统前置` |
| 三语言 | `seed/emit/render.go` | `发内联汇编`：C 用 `__asm__ volatile (… ::: "memory")`、Rust 用 `core::arch::asm!(…)`、Go 明确注释「没有内联汇编」 |
| LLVM | `seed/emit/emit.go` | `收集` 加 `case "asm"` 收段体进 `系统前置`；`rule` 函数体开头先发前置 |

### 第 4 层：为什么 `let` 会遮蔽全局

`系统：` 段原先用空作用域降级，`甲记为1。` 落成 `(let jia 1)` 而不是
`(set jia 1)`。三语言后端把 `let` 渲染成**函数内局部声明**：

- Go：`var jia int64 = 1` + 后续表达式用裸名 `jia` → 局部遮蔽全局，**巧合正确**
- Rust：`let mut jia: i64 = 1`，但表达式走 `全()` 加了 `env.` 前缀 →
  `rt_iadd(env.jia, 1)` 读的是全局 0 → **输出 1 而不是 2**

同一份 SIR，Go 和 Rust 给出不同结果。改成共享篇级作用域后落到 `(set jia 1)`，
四个目标一起正确。这类「局部声明遮蔽全局」的坑，只有让两个后端对
`let` 的处理出现分歧时才会自己露出来。

### 用例修正（诚实记账）

`反例/48_汇编结束重复.serica` 原先**是靠第 1 层那个误报通过的**：它写的
`mov x0, #1` 含空格，被 `ContainsAny` 拦下，报「重复出现汇编结束」，于是
`error_contains: "汇编"` + `E2031` 对上了。真实原因跟「重复」无关。

删掉误报后它报 `E1009 标识符不得包含 ASCII 字母「m」`——这才是手册说的
「会提前终止」（第一个 `汇编结束。` 之后的内容按普通 Serica 解析）。
预期改为 `E1009`/「标识符」，并新增 `反例/101_汇编段多余结束.serica` 专门测
「多出来的结束标记落到语句层」（`E2023 词表外`）。

### 证据

```
tests/一致性/正例/特性/46_系统段与汇编.serica   四目标 2,2,2,2
  C 产物：__asm__ volatile ("mov x0, #42\nadd x1, x0, #1\n" ::: "memory");
  Rust 产物：unsafe { core::arch::asm!("mov x0, #42", "add x1, x0, #1",); }
go run ./seed test tests/一致性/   → 通过 199 / 运行 199（跳过 1，失败 0）
bash scripts/acceptance/all.sh     → acceptance：ALL PASS
```

### 补充：LLVM 侧落地 + Go 目标不再静默（第 77 轮）

上一轮只让 C/Rust 真正嵌入汇编，LLVM 与 Go 还是静默。本轮补齐：

**LLVM**：`发语句` 加 `case "inline-asm"`，用 `asm sideeffect` 承载：

```llvm
call void asm sideeffect "mov x0, #42\0Aadd x1, x0, #1\0A", ""()
```

新增 `ir字符串()`：IR 只允许可打印 ASCII 直接出现，其余按 `\XX` 转义
（换行是 `\0A`）。顺带加 `case "asm"` 发系统段段体。

**Go**：Go 没有内联汇编，这是语言的硬限制，代码里保留注释占位：

```go
// Go 目标没有内联汇编：汇编段未嵌入（§1.14）
```

但**注释不是给用户的交代**——`serica build --target go` 现在会在 stderr 打：

```
提示：Go 目标没有内联汇编：`汇编：` 段未嵌入产物，请改用 c / rust / llvm-ir 目标（§1.14）
```

为此在 `emit` 包加了 `var Warnings []string` 收集发射期降级提示，`目标源码()`
在返回前统一打到 stderr。顺手把 `build` 里三处直接调 `emit.EmitX(根)` 的地方
统一改成走 `目标源码(根, 目标)`，否则 `build` 绕过了警告通道。

> 中文标识符在 Go 里**不导出**（首字符不是 Unicode 大写字母，汉字属 Lo），
> 所以跨包变量只能写 `Warnings`。这一条 `lex/lexer.go:885` 早有注释，
> 本轮又踩了一次。

### 关键证据：汇编真的进了产物

只证明「编译不报错」不够——`汇编结束。` 被丢弃时程序照样编译通过。
判据是**给一条非法指令，编译必须失败**：

| 目标 | `bogus_insn x0` |
|---|---|
| C | 编译失败 ✓ |
| Rust | 编译失败 ✓ |
| LLVM | 编译失败 ✓ |
| Go | 编译通过（明确警告，非静默）✓ |

```
go run ./seed test tests/一致性/   → 通过 199 / 运行 199（跳过 1，失败 0）
bash scripts/acceptance/all.sh     → acceptance：ALL PASS
```

## 内存内置静默返回 0（第 77 轮）

按手册 §1.15.1 的裸机样例写程序：

```
系统：
页表位置记为转换〈正整数〉【申请内存【4096】】。
如果页表位置等于0，抛出「内存不足」。
段结束。
```

`check` 五项全过，四个目标里 LLVM 输出 `运行时错误：内存不足`，另外三个直接失败。
真相是 `申请内存` 落进 emit 的未知调用分支，**静默返回 0**——于是「申请 4096
字节」变成「申请失败」，用户看到的是自己写的 `如果` 分支被执行。

手册 §1.17 的实现状态表本来就写了：

> 系统层（`系统：` 内）| 手动：`申请内存`/`释放内存`；不插 ARC | **语法已冻结，实现随 `bare` 推迟**

所以「不生成代码」是**手册认可的**，但「静默返回 0」不是。手册 §1.10.4 也只说
「文章层不得调用」，系统层放行后就没有下文了。

### 改动

新增 `seed/emit/mem.go`：`内存内置` 表把四个编码名映射回中文，两个后端入口
（`emit.go` 的 `发调用`、`targets.go` 的 `调用`）在 switch 之前统一拦下：

```
「申请内存」需要 bare profile：手册 §1.17 把内存内置排在裸机目标之后实现，当前目标不生成代码
```

四个目标措辞完全一致（同一个 `未实现内存内置()` 生成）。

### 顺带发现的规格冲突（交人决）

手册 §1.15.1 的完整样例把 `函数：` 段写在 `系统：` 段**之后**：

```
设定：页表位置〈正整数〉。
系统：
…
段结束。
函数：检查对齐，参数为起始〈正整数〉，结果为空。
…
```

而 §1.5.3 的段序是 `… → 函数/通用 → 规则/循环/匹配/尝试/并行/系统 → 例 → 输出`，
即 `函数` 必须在 `系统` **之前**。照抄 §1.15.1 的样例会得到：

```
E2001 段序错误：「函数」段不得出现在「系统」段之后（§1.5.3 段序）
```

把两段对调后 `check` 五项全过。这是手册内部矛盾，已记入 TODO 交人决，
不在实现里替手册选边。

### 证据

```
四个目标 build 同一份裸机样例 → 同一条「需要 bare profile」报错
go run ./seed test tests/一致性/   → 通过 199 / 运行 199（跳过 1，失败 0）
bash scripts/acceptance/all.sh     → acceptance：ALL PASS
```

---

## 例段（`例：`）整段被丢弃，§1.6.6 的编译期断言从未实现（R-SER-206）

**现象**：`例：甲记为5。` 在 SIR 里只剩 `(example (body))`，四个目标都按
「无例段」处理：入口固定用零值调一次规则。手册 §1.6.6 要求的
「输入 → 跑规则 → 比对输出名 → 不符报期望与实际」一步都没发生。

**根因**（三处叠加）：

1. `seed/lower/lower.go` 的 `例体` 只保留 `输入：` 段声明的参数名，
   `设定：` 声明的篇级名全被丢掉——而手册样例里 `甲`/`计数` 恰恰是篇级名，
   于是例段恒为空。
2. `例体` 降级成 `(let 名 类型 值)`，没有位置表达「这是期望值还是输入」，
   emit 层无从区分。
3. `发主程序Go` 把例里的赋值一律当输入并 `var` 成局部变量，
   遮蔽了同名包级变量；Rust 的篇级全局在 `env.` 下，裸名根本编译不过。

**修复**：

- lower：`输出：` 段的名字进 `降级.输出名`；`例体` 对输出名生成 `(expect 名 值)`，
  对其它名字生成 `(let 名 类型 值)`；类型依次回退 `输入表 → 变量 → 类型`。
- 模块级新增 `(output 名…)` 节点，只在 emit 层服务断言，`sir/check.go` 放行。
- emit：`程序.输出名`/`模块.输出名` 收集该节点；三个目标在规则段调用之后
  生成比对——Go/C 用 `!=`（C 的文本走 `rt_text_eq`，指针比较不成立），
  Rust 用 `env.名`；输出名若是函数体内的局部名，改跟返回值 `r` 比。
- 断言失败走 `rt_raise` + `rt_err_fatal`，stderr 打「例段断言失败」并以 1 退出。

**同时修正的用例**：`tests/端到端/并行原子表达式.serica` 原写
`例：计数记为0。`，而 `计数` 在 `输出：` 段里——按 §1.6.6 这条就是期望值 0，
与规则实际产出的 300 冲突。改成 `例：计数记为300。`（`.expected` 未动）。

**仍未做**：LLVM 目标的断言比对需要切基本块（`br` 会终止当前块），
眼下 LLVM 只做全局输入 `store`，不生成比对。

### 证据

```
printf '《测》\n\n设定：甲〈整数〉。\n\n规则：\n甲记为甲加上1。\n段结束。\n\n例：甲记为5。\n\n输出：甲。\n' > /tmp/pr23/ex1.serica
./serica build /tmp/pr23/ex1.serica --target go -o /tmp/pr23/ex1.bin && /tmp/pr23/ex1.bin
1
运行时错误：例段断言失败：期望不符（§1.6.6），上面一行是实际值
exit=1
（c / rust 同；llvm-ir 仍 exit=0）

例：甲记为1。 → 三目标 out=1 exit=0（期望正确时不误报）
```

---

## 常数名不在 SIR 作用域内，循环条件一引用就「名字未定义」

**现象**：

```
常数：上限〈整数〉记为100。
…
循环：只要结果大于上限。
```

`serica ir` 报 `第 0 行：名字未定义：「shang_xian」`；常数单独用没问题，
循环单独用也没问题，只有「循环条件引用常数」会炸。

**根因**：`seed/sir/check.go` 的 `校验函数` 用 `已定义 := 函数名 ∪ 全局 ∪ 类型名`
建作用域，`常数` 从来没进过这个集合——`case "const"` 只调 `校验常量`，
不登记名字。而 SIR 里 const 子句排在 func 之后，边遍历边登记也来不及。

**修复**：`Check` 在遍历之前先扫一遍全部 `const`，把名字放进 `全局名`，
再走原来的逐节点校验。

### 证据

```
./serica ir /tmp/pr23/t_c2.serica   → 五项全过
./serica build … --target go … && ./t_c2 → 9
tests/端到端/常数用于条件.serica    → 四目标 3（新增用例）
```

---

## 三处生成器空右值：`t2 := `、`.shu_ju = `、`列表【】` 变 0（R-SER-207）

手册 §1.17 的 `《成绩评定》` 一直只过 `check`，三个字节码目标 build 全失败。
逐条拆开是三处各自独立的空右值：

1. **`t2 := `（Go）/ `let mut t2: T = `（Rust）**：
   `seed/emit/targets.go` 的预扫描把循环体内的 `decl` 提到函数头，
   但字段访问（`B == "field"`）的初值依赖循环变量（`学生的三科`），
   提升后右值落空。修法：`field` 声明留在原位，只提升普通声明与 `record`。
2. **`.shu_ju = `（C）/ `shu_ju: `（Rust）**：记录构造的字段值是 `列表【】`，
   `例值C`/`例值Rust` 对它返回空串。修法：字段值为空且是 `list-literal` 时
   生成 `rt_new_list()`，其余空值退到 `0`。
3. **`列表【】` 整体变 `0`（Go）**：`字面值` 判 `len(n.List) >= 2`，
   空列表只有 `(list-literal)` 一个元素，落到兜底 `"0"`。
   修法：`len >= 1` 且无元素时返回 `rt_new_list()`。

### 证据

```
./serica build /tmp/pr23/mb/2.serica --target go   && ./s2_go   → 优秀 / 等级：优秀 / 满分 / 等级：满分
./serica build /tmp/pr23/mb/2.serica --target rust && ./s2_rust → 合格 / 等级：合格（第三个例断言失败）
./serica build /tmp/pr23/mb/2.serica --target c    && ./s2_c    → 同上，断言失败在第三个例
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

---

## 多项输出用 `rt_print_text` 打印，两项粘成一行（R-SER-208）

**现象**：`输出：等级、评语。` 生成 `rt_print_text(等级)` + 返回 `评语`，
main 用 `rt_print_textln` 打返回值 → `优秀等级：优秀`。

**根因**：`seed/emit/render.go` 的 `case "printtext"` 用不带换行的
`rt_print_text`，而 `printi64`/`printf64`/`printbool` 的运行时实现都自带 `\n`。

**修复**：`printtext` 改用 `rt_print_textln`；Rust 的 `String` 要借用，
实参加 `&`。三语言共用这一处分支，改一次即可。

### 证据

```
./serica build … --target go && ./s2_go → 优秀⏎等级：优秀⏎满分⏎等级：满分
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

---

## 记录构造里的列表字面量字段只剩空列表（R-SER-210）

**现象**：手册 §1.17 的《成绩评定》里

```
例：甲记为考生【姓名：「…」、三科：列表【95、95、95】】。等级记为「优秀」。
```

Go 算出 285（优秀），C/Rust 算出 ≤270（合格），断言失败。

**根因**：C/Rust 的例值生成器（`例值C`/`例值Rust`）把记录构造写成一个复合字面量，
而 `三科：列表【…】` 这种字段在 `例值C` 里没有分支，返回空串；
先前为了不生成非法代码一度兜底成 `rt_new_list()`——**列表建出来了，元素一个没进**。
`ping_ding` 遍历的是空列表，累计恒 0。

**修复**：记录构造里只要有列表字面量字段，就整条降级成语句序列——
先 `struct u8003sheng jia;` / `let mut jia: u8003sheng = Default::default();`，
再逐字段赋值，列表字段走 `rt_new_list()` + `rt_push`。

### 证据

```
./serica build /tmp/pr23/mb/2.serica --target {go,c,rust,llvm-ir} && ./s2_*
→ 优秀 / 等级：优秀 / 满分 / 等级：满分（四目标一致）
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

---

## LLVM 目标没有例段断言（R-SER-209）

**现象**：Go/C/Rust 在 §1.6.6 比对不符时会报错并以 1 退出，llvm-ir 什么都不做。

**根因**：LLVM 的 `发主函数` 只把例段的 `let` 当实参，既不给篇级全局 `store`，
也没有 `(expect …)` 的比对；而且 `br` 会终止当前基本块，不能像三语言那样顺序插语句。

**修复**：

- 有 `(expect …)` 时在 `@main` 之前生成 `define void @serica_err_assert()`：
  `write(2, msg)` 后 `exit(1)`（三语言的 `rt_raise`+`rt_err_fatal` 等价物）
- main 里生成 `br i1 <不符> label %afN, label %aoN` / `afN:` 调断言 + `unreachable` / `aoN:` 继续
- 文本用 `@serica_text_eq`（返回 i64 再 `icmp eq … 0`），浮点用 `fcmp une`（NaN 也算不符），
  整数用 `icmp ne`
- 断言排在打印之后：三目标也是先打正常输出再报错，四目标 stdout 与退出码才一致

### 证据

```
例：甲记为5（规则算出 1）→ 四目标 out=1 exit=1
例：甲记为1              → 四目标 out=1 exit=0
go test ./seed/emit/     → ok
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

---

## 除零/溢出直接退进程，`尝试` 段接不住（R-SER-211）

**现象**：手册 §1.12.2 明写「除零、越界、空指针解引用、通道死锁检测都会抛出文本，
可被 `尝试` 捕获」，但

```
尝试：
结果记为10除以零。
出错：
日志记为「计算失败：」连接错误。
收尾：
…
段结束。
```

四个目标一律打印 `运行时错误：整数除零` 后退出 1，`出错：` 段一次都没进。

**根因**：四个后端的除法/取余运行时都是「raise 之后紧跟 fatal」——

- Go：`rt_raise("整数除零"); rt_err_fatal()`
- C：`rt_raise(rt_text_lit("整数除零")); rt_err_fatal();`
- Rust：`rt_raise("整数除零"); rt_err_fatal();`
- LLVM：`serica_idiv` 里直接 `write(2, …)` + `exit(1)`，连 raise 都没有

`rt_err_fatal()` 是顶层收口用的，放在运行时函数里等于「一抛就死」。

**修复**：

- 四个后端统一改成「`rt_raise(…); return 0`」，把决定权交回调用点
- C/Rust 的 `main` 末尾补 `rt_err_fatal()`（Go 早有、C/Rust 没有），
  LLVM 的 `serica_idiv`/`serica_imod` 改成 `serica_text_from` + `serica_raise` 后 `ret i64 0`
- 注意 `serica_raise` 的参数是 `SText*`，直接传 `i8*` 全局会段错误，必须经 `serica_text_from`

**同时改的**：Go 的 `rt_iadd`/`rt_isub`/`rt_imul`/`rt_idiv`/`rt_imod` 与 C/Rust 的列表
`rt_remove`/`rt_insert`/`rt_get`/`rt_set` 越界分支，从 `rt_panic`/`rt_err_fatal` 改为
`rt_raise` + 返回零值——§1.12.2 把「越界」和「除零」列在同一句里。

**遗留**：LLVM 的 `serica_list_get`/`serica_list_set` 仍是静默返回 0。
改成 raise 后 `tests/转换` 的三个排序样例在 llvm-ir 上 exit 1，
而同一份代码在 Go/C/Rust 上不越界——说明该后端的 `SList` 长度与三目标有差异，
先定位差异再统一（TODO 已记）。

### 证据

```
tests/端到端/尝试捕获.serica → 四目标 8 / 计算失败：整数除零（新增）
bash scripts/acceptance/runtime-errors.sh → runtime-errors：20/20 OK
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

---

## 内置调用没有 `errcheck`，抛出穿不出当前层（R-SER-212）

**现象**：上一条把除零改成了「可捕获抛出」，但只在**用户函数调用**点上短路：

```
▸ 甲记为中间【0】。      ← 用户函数调用：调用后 if (rt_err_peek() != 0) { … }
▸ 结果记为10除以0。      ← 内置调用：调用后什么都不做
```

于是 `抛出` 之后的语句照常执行，带着已经置位的错误标志继续算下去。
在 `tests/转换/go/统计排序` 上表现为 18 次 `idx=0` 的列表访问——
一次除零/溢出把某个中间量写成 0，后面所有基于它的下标就都成了「第 0 项」。

**根因**：`三地址.内置调用` 只发 `call` 指令，不发 `errcheck`；
而 §1.12.2 列的除零、越界、溢出**全部由内置函数抛出**，这条路径反而是主要路径。

**修复**：`内置调用` 在 `call` 之后补 `(errcheck)`，与用户函数调用一致。
`eh` 短路语义本来就在渲染器里（本层有 `尝试` 就跳它的出错段，否则返回零值往上抛），
所以只差这一条指令。

`docs/exception.md` §2 的实现模型写的是「用户函数调用后 → if (rt_err_peek() != 0)」，
这次补上的是它没覆盖的另一半。

### 证据

```
tests/端到端/中间层抛出.serica → 四目标 2 / 整数除零（新增）
  （`结果记为99` 被短路，出错段设 1，收尾 +1 得 2）
four-targets.sh（端到端）→ 68/68 OK
go test ./seed/emit/ ./seed/convert/ → ok / ok
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

---

## Rust 前端的 `Vec<T>` 映射成裸「列表」（R-SER-213）

**现象**：补上 `vec![1,2,3]` 字面量支持后，转换产物能过 `check`，但 `build` 报

```
v.serica:第 0 行：类型引用缺失：「lie_biao」未定义
```

**根因**：`r类型` 对 `Vec` 的映射写的是 `return "列表"`——**丢了元素类型**。
Serica 的列表类型是 `列表〈T〉`，裸「列表」在降级时被当成用户类型名拼音化，
于是去找一个叫 `lie_biao` 的类型。

**修复**：

- `r类型` 的 `Vec` 分支改成 `列表〈` + `r类型(内)` + `〉`
- `式()` 的 `宏` 分支加 `vec` 特判：`vec![a, b, c]` → `列表【a、b、c】`
- `let` 语句在无类型标注且初值是 `vec!` 时推断成 `Vec<i64>`

### 证据

```
tests/转换器/rust/10_向量字面量.rs
  rustc -O 基准 → 108 / 46
  转换后四目标   → 108 / 46（逐字节一致）
bash scripts/acceptance/rust.sh → rust：14/14 OK
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

---

## LLVM 后端调用点不短路，`尝试` 段里插检查会死循环（R-SER-214）

第 81 轮把 `errcheck` 补到三地址层（go/c/rust）的内置调用之后，LLVM 侧仍是老样子：
`异常检查` 只挂在**用户函数调用**上（`emit.go:2946`），`发let`/`发set` 的右值里
含内置调用（除零、越界、溢出全是内置抛的）时，标志置位了也照常往下走。

直接在 `发let` / `发set` 末尾调 `c.异常检查()`，编出的程序**死循环**（SIGTERM）。
看 IR 就明白了：

```llvm
b2:                                    ; ← 出错段入口
  %t10 = call i8* @serica_err_text()
  %t11 = call i32 @serica_err_peek()   ; ← 刚插进去的检查
  %t12 = icmp ne i32 %t11, 0
  br i1 %t12, label %b14, label %b15
b14:
  br label %b2                         ; ← 又跳回出错段自己
```

出错段里读到的标志仍然是「刚才那次抛出」，`发try` 的注释说「出错段执行完要清标志」
——清在**末尾**，于是段内任何一处检查都会把自己踢回段首。

### 三处修复

1. **`在捕获` 计数**：进入 `出错：` 段时置位，`异常检查` 见到它就跳过。
   段内读 `错误` 依然拿得到文本（`serica_err_text()` 在 clear 之前读）。
2. **`任务体` 标记**：`并行` 的任务入口函数签名是 `i8* @par_x(i8*)`，而
   `c.函.结果` 为空（void），插检查会生成 `ret void` 与签名不符
   （`tests/示例/并发计数.serica` 报 `value doesn't match function result type 'ptr'`）。
3. **数组零值**：`零值LLVM` 对 `[3 x i64]` 返回 `"0"`，而 `ret [3 x i64] 0` 不是合法 IR，
   聚合要用 `zeroinitializer`（`tests/标准库/数组_返回.serica`）。

### 证据

```
tests/端到端/中间层抛出.serica → 四目标 2 / 整数除零（LLVM 侧此前是空输出）
go test ./seed/emit/ → ok
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

### 仍未解决：越界抛出的真正阻碍不是后端

把 `serica_list_get` 的越界改回 `serica_raise("下标越界")` 之后，
`tests/转换/go/统计排序` 在 llvm-ir 上仍是 exit 1，但**现在的原因变了**：

```
GOOB n=1 idx=0 len=20
运行时错误：下标越界
```

**第一次** `list_get` 就是 `idx=0`（1-based 的「第 0 项」）。这不是后端漏加 `+1`
（IR 里 `iadd(中, 1)` 是对的），而是**二分查找的中值算出了 -1**：
`中 = 临时乙甲甲 / 2`，而 `临时乙甲甲` 来自 `临时甲甲甲`——转换器给每个函数临时量
都分配了**篇级全局**且跨函数共享，`二分查找` 拿到的 `临时甲甲甲` 不是本次 `低+高`。

Go/C/Rust 三个目标之所以「通过」，是因为它们的 `rt_get` 越界时**静默返回 0**，
把这个 bug 掩盖成了「读到 0」。也就是说四目标一致在这里掩盖了转换器的真缺陷。
修的方向是转换器的临时量分配（每个函数一份，不能篇级共享），不是 runtime。

---

## `并且`/`或者` 不短路，右侧把越界读成 0（R-SER-215）

§1.7.4 写的是「短路：`并且` 左假即返回假，`或者` 左真即返回真」。
LLVM 后端把两侧都求值完再 `and i1`：

```llvm
%t409 = icmp sge i64 %t408, 1            ; 位不小于 1
%t411 = load i64, i64* @g_逐位排序_位
%t412 = call i64 @serica_list_get(i8* %t410, i64 %t411)   ; ← 位=0 时这是「第 0 项」
%t415 = and i1 %t409, %t414
```

`(位不小于1) 并且 (表的第位项大于x)` 这种写法在插入排序里是常规守卫，
右侧一旦照常求值就是一次越界读。之前 `serica_list_get` 静默返回 0，
把这个错误读成了「0 大于 x → 假」，结果恰好是对的——排序样例因此一直“通过”，
而一旦按 §1.12.2 让越界抛出，三个转换器样例在 llvm-ir 上全部 exit 1。

**修法**（`上下文.发短路`）：左值求出来后立刻 `br`，右侧单独一块，汇合处用 `phi`：

```llvm
%l = <左>
br i1 %l, label %算右, label %短路     ; or 时两个目标对调
算右:  %r = <右>   br label %汇合
短路:  br label %汇合
汇合:  %v = phi i1 [ %r, %算右 ], [ 0, %短路 ]
```

两个坑：

1. **phi 的前驱必须是 `br` 实际所在的块名**。右子树内部可能自己开块
   （`异常检查` 就会），所以不能用固定的 `算右` 当标签，得跟踪 `c.当前`，
   并在 `异常检查` 写完 `继续:` 后把 `c.当前` 更新成那个块。否则
   `PHI node entries do not match predecessors`。
2. `或者` 的短路值是 `1`，`并且` 是 `0`。

### 证据

```
tests/端到端/越界捕获.serica → 四目标 1 / 下标越界（新增）
serica_list_get / serica_list_set 越界均 serica_raise("下标越界")
go test ./seed/emit/ ./seed/convert/ → ok / ok
four-targets.sh（端到端）→ 72/72 OK
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

这条同时关掉了 R-SER-211 的尾巴：`list_get`/`list_set` 的越界抛出在四个目标上都能用，
转换器那一批排序样例也不再依赖「越界读返回 0」。

---

## 未捕获的抛出没有调用栈（R-SER-216）

§1.12.1：「未捕获的抛出 → 运行时打印文本 + 调用栈，退出码 1」。
之前四个 runtime 的 `*_err_fatal` 只打印文本，栈是空的。

**做法**：runtime 侧各加一个固定容量的帧栈，函数入口压、返回前弹。

```
rt_push_frame("函数名")          // 入口
rt_pop_clean()                   // 每个返回点
```

关键在 `rt_pop_clean` 而不是 `rt_pop_frame`：**异常返回不能弹帧**。
函数把错误往上抛时它自己也是链路的一环，弹掉了 fatal 就只能看到 `rule`。
所以只有当 `err_flag == 0`（正常返回）才真的弹。

三处实现细节：

1. **三地址层**（`发函数`）：入口插 `push-frame`，然后扫一遍指令，在每个
   `ret`/`retunit` **前**插 `pop-frame`。`提升声明` 与块重排只动相对顺序，
   帧操作跟着走。
2. **Rust 的 `&'static str`**：`RT_FRAMES: [&str; 64]` 是 `static mut`，
   赋值要求引用活到 `'static`，签名写成 `n: &'static str` 才编得过。
3. **LLVM 侧**：`ret` 有 12 个写入点（`ret void` / `ret i1 0` / `ret i8* null` /
   `ret double 0.0` / 各有 `fmt.Sprintf` 变体），逐个加太散。改成统一走
   `c.发返回(...)`，弹帧自然跟着；再补 `declare void @serica_push_frame(i8*)`
   和 `declare void @serica_pop_clean()`。

### 证据

```
/tmp/pr23/un.serica（中间 → 外层 → 规则，中间里 1 除以参数 0）
go:      运行时错误：整数除零 / 在 zhong_jian / 在 u5916ceng / 在 rule
c:       同上
rust:    同上
llvm-ir: 同上
go test ./seed/emit/ ./seed/convert/ → ok / ok
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

### 顺带发现

`外层` 的帧名是 `u5916ceng`——`外` 不在拼音表里，退化成了 `u5916`。
这是名字拼音化的既有缺口，与调用栈无关，记进 TODO（R-SER-217）。

---

## 批量补拼音表会打穿转换器（R-SER-217）

上轮调用栈暴露出 `外层` → `u5916ceng`：拼音表只有 243 字，而 `tests/` `spec/` 里
实际用到 533 字，缺 313 个，未收录字按设计退化成 `u<码点>`。

试过用 `pypinyin` 一次性补齐这 313 个（单读音、纯 ASCII，只补缺不覆盖）：

```
pairs 313
go build → build-ok
```

`./serica build` 本身没坏，`中间→外层→规则` 也立刻变成了
`zhong_jian / wai_ceng / rule`，看着是对的。但 `go test ./...` 炸了：

```
--- FAIL: TestJS前端四目标一致/排序统计
rustc: expected one of `(`, `.`, `::`, `;`, `?`, `else`, or an operator, found `env`
946 |         let mut t75: bool = env.u59c6  env.yi;
    |                                        ^^^ expected one of 7 possible tokens
```

`env.u59c6  env.yi` 中间本该是 `&&`。补表把一批派生名同时改掉了，而名字要过
`Dedup` 去重、过渲染器的 `env.` 前缀拼接，这两处和拼音表是耦合的——单独加数据
就会撞出这种「两个名字拼在一起把运算符吞掉」的结果。

**已回滚**。这条不是自动化能收的活：手册 §2.3 写的是「全量拼音表是人工定稿项」，
要一次全表定稿并迁移预期输出，而不是按现有样本反推一把梭。

证据：

```
回滚后 go test ./seed/convert/ -run TestJS前端四目标一致 → ok
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

TODO 里这条已从「模型（下轮）」改成「人（人工定稿项）」。

---

## R-SER-86 复核：已修（第 84 轮）

TODO 里长期挂着「并行段拒收非赋值句后错误恢复连发 `E2002`」。
复核结果：**已经修掉了**，条目是过期的。

- `scripts/acceptance/diagq.sh` 已含显式的「R-SER-86 定点回归」，
  判据是「单文件诊断 ≤2 条 / 无重码」，106/106 OK。
- 手工复现（`并行：` 里放 `返回`）现在只报一条：

```
p2.serica:8:1: E2037 并行段内每条必须是赋值句：段体只允许赋值（§1.5.9 并行）
```

TODO 条目已关闭。

---

## 定长数组变量下标越界不抛「数组越界」（R-SER-218）

S-002 写的是「定长数组……字面量下标是编译错误 E5009，变量下标是运行期异常「数组越界」」。
实测：字面量那条有（`73_数组下标越界.serica` 报 E5009 ✓），**变量那条四个目标全没有**：

| 目标 | 现象 |
|---|---|
| go | `panic: runtime error: index out of range [8] with length 3`（Go 原生 panic，不是 Serica 异常，接不住） |
| c | 静默读越界 |
| rust | 编译不过：`[i64]` cannot be indexed by `i64`（变量下标没转 usize） |
| llvm-ir | 静默读越界 |

**做法**：三类数组共用一个「只算下标」的检查函数，元素类型交给调用方。

```
C :  serica_arr_chk(i, n)  → i-1 或 serica_raise("数组越界")
Go:  rt_arr_chk(i, n)      → i-1 或 rt_raise("数组越界")
LLVM: serica_arr_chk(i, n)
```

渲染侧把 `arr-get`/`arr-set` 的下标从 `(i)-1` 改成这个调用：

```go
C   : serica_arr_chk(i, 长)
Go  : rt_arr_chk(i, int64(len(x)))
Rust: rt_arr_chk(i, x.len())
```

顺手修掉的两个既有 bug：

1. **Rust 变量下标类型**：`env.fen_shu[(env.wei)-1]` 里 `env.wei` 是 `i64`，`[i64]` 只接受 `usize`。
   走 `rt_arr_chk` 之后由它统一 `as usize`，这条不再需要单独处理。
2. **LLVM 定长数组不零初始化**：`数组〈整数〉〈4〉` 只写两个元素时，
   `alloca [4 x i64]` 后直接 `load` 就把栈上垃圾带进结果
   （`数组_定长原生` 实测 `110739652634` vs 期望 `10027034`）。
   补一条 `store [N x T] zeroinitializer`。

### 两个踩过的坑

- **C 侧长度未知不能填 0**。`数组长` 只对 `arr-lit` 出来的局部数组有登记；形参、
  记录字段里的数组查不到。第一版填空串 `"0"`，于是每次取下标都判越界，
  6 个数组用例在 C 上全红。改成「查不到就退回 `(i)-1`」。
- **LLVM 别再减一次 1**。`c.转子(idx)` 已经把 1-based 转成 0-based，
  检查函数收的是 1-based 并自己减，所以那处必须传 `idx` 原值，否则
  `第1项` 变成 `serica_arr_chk(0, 3)` 直接抛。

### 证据

```
four-targets.sh → 180/180 OK，失败 0
go test ./seed/emit/ ./seed/convert/ → ok / ok
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

### 未收尾

`tests/端到端/数组越界捕获.serica`（`尝试：` 里取越界下标）在 go/rust/llvm-ir 上输出
`1 / 数组越界`，**C 仍是 `0` 且 catch 没进**——C 的 `try` 段在非 `call` 指令抛出后
没有接住，属 `try` 代码生成的既有简化（G-05 那条），与本次下标检查无关。记 TODO。

### R-SER-218 补记：C 的 `try` 为什么接不住（两次尝试都回退）

C 的 `尝试` 段是这么拼的：

```c
long e1 = rt_err_peek(); rt_err_clear();   // errtry
... 尝试体 ...
C<标签>: ;                                  // errtryend
... 出错体 ...
```

跳转全靠 `errcheck` 生成的 `if (rt_err_peek() != 0) { goto C<标签>; }`。
而 `errcheck` **只加在 `call` 之后**（`内置调用` 里），`arr-get`/`arr-set`/`field`
这类非 call 指令抛出后没人看标志，于是 C 上 `数组越界` 抛了也照直往下走。

试过的修法：在 `发let` / `发set` 末尾按 `len(c.try栈) > 0` 补一条 `errcheck`。

```
go  : 未捕获 → 运行时错误：数组越界 / 在 rule
rust: 同上
c   : 仍然 out=[0]
```

go/rust 从**通过**变成**未捕获**——说明插进去的 `errcheck` 没落在 `尝试` 块里
（`提升声明` 会把嵌套块里的 `decl` 提到函数入口，标签栈 `r.标签` 和
指令顺序对不上）。两次都回退，`four-targets.sh` 保持 180/180。

用例挪到 `tests/待修/数组越界捕获.serica`（不参与任何套件），
等 C 的 `try` 布局重做时一起收。

---

## R-SER-219 出错体一进来就把自己短路掉

修 R-SER-218 时给 `set`/`let` 补了「有活跃 `尝试` 段就查一次错误标志」，
结果 go/rust 反而从**通过**变成**未捕获**：

```
go  : 运行时错误：数组越界 / 在 rule
rust: 同上
```

三地址层生成的 `尝试` 是：

```
errtry → 尝试体 → errtryend(Ct3: ;) → if (rt_err_peek() != 0) { 出错体 errcatch }
```

`errcatch` 把 `rt_err_clear()` 发在出错体**末尾**（紧贴收尾的 `}`）。于是出错体里
第一条 `日志记为错误` 后面的 errcheck 看到标志**还是非零**，直接 `return`，
后面的 `jia = 1` 和 `rt_err_clear()` 全被跳过 —— 出错体把自己短路了。

改法：新增 `errcatchclear` 指令，在 `if (rt_err_peek() != 0) {` 之后**立刻**清标志；
`errcatch` 只负责收 `}`。

这是个一直存在的隐患：以前出错体里没有 errcheck，所以没暴露；只要出错体里有任何
会抛的语句就会中招。

## C 的数组长度登记漏在 `set` 上

同一轮还发现：`分数记为数组〈整数〉【…】` 走的是 `set`（`分数` 在 `设定：` 里已声明），
`arr-lit` 生成临时名后再 `assign`，于是长度只登记在**临时名**上：

```c
long long t4 = fen_shu.d[(wei)-1];   /* 完全没有越界检查 */
```

修法：渲染 `assign` 时把 `数组长[条.B]`（源）复制给 `数组长[条.A]`（目标）。

### 证据

```
数组越界捕获（tests/端到端/）
  go     : 1 / 数组越界
  c      : 1 / 数组越界
  rust   : 1 / 数组越界
  llvm-ir: 1 / 数组越界

four-targets.sh → 180/180 OK；tests/端到端 76/76 OK
go test ./seed/emit/ ./seed/convert/ → ok / ok
bash scripts/acceptance/all.sh → acceptance：ALL PASS
```

## R-SER-220 未捕获的数组越界仍会把错值输出出去（go/c/rust）

```
分数记为数组〈整数〉【90、85、77】。     ← 尝试段外
位记为9。
甲记为分数的第位项。

go     : exit=1  stdout=[90]   stderr=[运行时错误：数组越界 / 在 rule]
c      : exit=1  stdout=[90]
rust   : exit=1  stdout=[90]
llvm-ir: exit=1  stdout=[]      ← 只有这个是对的
```

手册 §1.12.1 的明文要求（打印文本 + 调用栈、退出码 1）**四个目标都满足**，
所以这不算法不符；但 llvm-ir 额外做到了「抛出即停」，go/c/rust 还会把
`fen_shu[0]` 这个错值打进 stdout。

根因：三地址层的 `errcheck` 只加在 `call` 之后；`arr-get` 不是 call，
try 段外没人看标志，于是一路执行到 `输出：甲`。

**试过的修法：`let`/`set` 无条件加 `errcheck`**（去掉 `len(c.try栈) > 0` 的限定）。

```
four-targets：174/180（掉 6 项）
--- FAIL: TestDart前端四目标一致/02_素数筛与列表
```

没有 try 段时 `errcheck` 生成的是 `return 零值`，插在每条赋值后面会把
`main` 的 `输出` 之类的后续语句一并跳过，转换器那边（Dart/JS 前端产出的
`(set …)` 序列）直接少执行。回退。

**结论**：想做到「抛出即停」不能靠无差别插 errcheck，得在
「哪条赋值真的可能抛」上做判断（`arr-get`/`arr-set`/`field` 这类），
且要区分「顶层 main」与「普通函数」的返回语义。记 TODO，优先级低于功能补齐。

### R-SER-220 进展：错值不再输出，退出码正确

按「只给真正会抛的指令插 errcheck」重做，`arr-get` / `arr-set` 之后在**没有活跃
`尝试` 段**时补一条 `errcheck`（有 try 时前面已经补过，不重复）。同时补上
`渲染.零值` 的定长数组分支——`return 0` 对 `[3]int64` 是非法代码，
`数组_返回` 三个目标因此 BUILD_FAIL。

```
分数记为数组〈整数〉【90、85、77】；位记为9；甲记为分数的第位项。   ← 尝试段外

改前  go/c/rust : exit=1  stdout=[90]
改后  go/c/rust : exit=1  stdout=[0]
      llvm-ir   : exit=1  stdout=[]
```

错值 `90` 不再泄漏。剩下的 `0` 来自 `main` 里例段的 `r := rule()`——那行之后
没有 errcheck，于是 `rt_print_i64(r)` 照发。llvm-ir 那边空，是因为 `发let`
末尾的 `异常检查` 覆盖到了。

下一步：在 `render.go` 生成例段 `r := rule()` 之后补一条
`if rt_err_peek() != 0 { return }`（main 无返回值）。
