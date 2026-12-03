# 并行：`并行：` 段的真并发落地情况

> 状态：**Go 目标已真并发**（第 18 轮，2026-12-03）。C / Rust / llvm-ir 三个目标仍按序执行。
> 对应手册 §1.6.5（并行段）、§1.11.7（共享可变状态必须加锁）。

## 一、语言侧语义（手册 §1.6.5）

```serica
并行：
甲记为慢算【一百万】。
乙记为慢算【二百万】。
段结束。          // 这里隐式 join，两个结果都已写入
```

- 段内**每条必须是赋值句**（句式 1），左侧名类型与右侧返回类型一致。
- `段结束。` 处自动等待全部任务完成（隐式 join）。
- 段内不得写 `循环：`/`匹配：` 等容器段，不得写 `返回`/`抛出`，不得嵌套 `并行：`。
- **段数上限 16**，超过报 `E2006`（已实现，见 `tests/一致性/反例/113_并行段超上限.serica`）。
- 同一段内两个以上任务写同一个篇级名、且不在加锁/原子语句内 → `E5004`。

## 二、四个后端各做到哪一步

| 目标 | 执行方式 | 证据 |
|---|---|---|
| **go** | **真并发**：每个任务一个 goroutine，段尾用带缓冲 channel 收束（不用 `sync` 包） | 两个 `休眠【400】` 任务：`0.708s`（串行应 `1.08s`） |
| **c** | **真并发**：每个任务一个 `pthread`，段尾 `pthread_join` | 同上用例 `0.674s` |
| llvm-ir | 按序执行 | 同上用例 `1.084s` |
| **rust** | **真并发**：`std::thread::scope` + `SendPtr(*mut Env)`，任务闭包拿裸指针副本；锁是 `AtomicBool` 自旋 | `1.30s`（两个 1s 休眠） |

C 侧实现要点（第 20 轮）：任务体先渲染到临时缓冲（`r.重定向`），`par_end` 时拼成
`void *par_tN_M(void *arg) { ... return NULL; }` 追加到文件末尾；调用点用块内函数声明
`void *par_t1_1(void *);`（C 允许在函数体内声明函数），这样不必把函数定义提前。
任务体里的异常检查发 `if (rt_err_peek() != 0) { return NULL; }`——不是 `return 零值`，
因为它现在是个无返回值的 pthread 入口。

### llvm-ir：环其实解得开，卡的是「还没实现」

**第 33 轮更正**：早先记的结论是「declare+define 同名被 clang 拒绝，环解不开」。
`declare` 这一步确实是死路（实测 `declare void @f(i64)` + `define void @f(i64 %x)`
在这台 Apple clang 上直接 `invalid redefinition of function 'f'`），但环有一条更朴素的路：

**用定义顺序代替声明**。pthread 入口要调用用户函数（用户函数在前），
main 要调用入口函数（入口函数排在 main 前）。顺序写成

```
用户函数定义 → 任务入口定义 → main
```

就同时满足两边，一个 `declare` 都不需要。实测最小样例（`f` → `g` → `main`）编译运行正常。
模块侧已按这个顺序改造完成（`emit.go` 里 main 先渲染到临时缓冲，再拼成
「函数 → 任务定义 → main」，`four-targets` 180/180 不变）。

**第 34 轮已实装**：`发并行` 现在为每条任务语句发一个
`define i8* @par_<fn>_<seg>_<idx>(i8* %arg)`，`par_begin` 处发
`pthread_create`，`par_end` 处发 `pthread_join`。实测两个 1 秒休眠
**`llvm-ir 1.30s`**（此前串行 2.31s），四个目标全部真并发。

一个必须注意的点：LLVM IR 里**没有 `void*` 这个类型**，函数指针的 bitcast 要写
`bitcast i8* (i8*)* @par_x to i8*`；写成 `void* (i8*)*` 会报
`pointers to void are invalid - use i8* instead`。

## 原来的记录：declare+define 的实测（保留作为证据）

试过两遍生成（先收集任务体、再统一发 define），卡在一条 LLVM IR 的硬约束上：

```llvm
declare void @f()
define void @f() { ret void }
```

本机 clang（Apple clang，arm64-apple-macosx）对上面这两行直接报
`error: invalid redefinition of function 'f'`；而**没有 declare、define 写在调用之后**
是可以编译的（调用点被隐式声明）。项目里现有的 IR 之所以能编译，正是因为它从不给用户
函数发 `declare`，全靠「定义在 main 之前」的顺序。

于是任务函数陷入一个环：

- 任务体要调用用户函数（`休眠` 编译成 `call void @u7761`），所以任务函数必须在用户函数**之后**定义；
- 调用点（`规则` 函数里的 `pthread_create`）要引用任务函数，所以任务函数必须在用户函数**之前**可见。

按下葫芦浮起瓢：要么 declare（clang 拒绝），要么调整顺序（两头都要）。所以 llvm-ir 目标
暂时保持按序执行，等 LLVM 目标改用 opaque pointer / 新版 clang 允许 declare+define 时再动。

**为什么先只做 Go**：Go 的 goroutine 是语言运行时自带的，发射端只需包一层闭包；
C/Rust/llvm-ir 要自己生成任务函数、传参结构、`pthread_create`/`thread::spawn` 配对，
其中 Rust 还要求 `'static + Send`——而 Serica 的全局状态在 `env` 结构体里，改造成本高。
Go 是本项目 P1 目标（§8.2），先在一个后端把语义跑通，再决定其余三个是否值得。

**语义等价性**：并行段是「隐式 join」语义，串行执行同样满足（任务全做完才往下走），
只是没有加速。四目标的**输出**仍然逐字节一致——`tests/示例/并发计数.serica` 四目标都是
`200000`。所以 `four-targets.sh` 的一致性判据不受影响。

## 三、Go 目标的实现细节

生成的代码形态：

```go
var wg1 = make(chan struct{}, 2)
go func() {
    defer func() { wg1 <- struct{}{} }()
    ...任务 1...
}()
go func() {
    defer func() { wg1 <- struct{}{} }()
    ...任务 2...
}()
for i := 0; i < 2; i++ { <-wg1 }
```

三个坑，都是踩过之后才改的：

1. **不用 `sync.WaitGroup`**。生成程序的 `import` 块是固定的，某个程序若没有并行段，
   `import "sync"` 就变成 `imported and not used`，Go 直接编译失败。
   带缓冲 channel 不需要任何 import。
2. **闭包里的异常检查只能裸 `return`**。任务体被包进无返回值的 `func()`，如果照搬
   函数里的 `if rt_err_peek() != 0 { return 零值 }`，会报 `too many return values`。
   改成裸 `return`，错误标志留在全局，段尾 join 之后外层的检查照样能看见它。
3. **`原子加` 必须真原子**。见 R-SER-170。

## 四、Rust / C 的原子与锁现状

- **原子**：`原子加：` 在 Go 目标发 `atomic.AddInt64`，C 目标发
  `__atomic_fetch_add(..., __ATOMIC_SEQ_CST)`（编译器内建，不需要头文件），
  Rust 目标仍是普通读改写——因为它串行，没有竞态。
- **锁**：`锁：` 段与 `加锁`/`解锁` 目前是**空实现**（`case "lock", "unlock": return nil`）。
  Go 目标真并发之后，这变成一个真实缺口：两个任务若各自「加锁 → 改共享量 → 解锁」，
  现在照样会竞态。`E5004` 只能拦住「没写加锁语句」的情况，拦不住「写了但不生效」。
  这件事留给下一轮，记录在 `docs/manual-gaps.md`。

## 五、验

```bash
# 1 真并发：两个 400ms 的休眠任务
./serica build /tmp/睡.serica --target go  -o /tmp/sl_go       && time /tmp/sl_go       # ~0.70s
./serica build /tmp/睡.serica --target llvm-ir -o /tmp/sl_llvm && time /tmp/sl_llvm     # ~1.08s

# 2 原子性：两个任务各 10 万次 `原子加`
./serica run tests/示例/并发计数.serica --target go            # 200000（不是 104254）

# 3 四目标一致
SERICA_CASES_DIR=tests/示例 bash scripts/acceptance/four-targets.sh
```

## 六、锁（第 19 轮补）：Go 目标真生效 + 编译期配对检查

### 6.1 生成形态

```go
var (
    mu_u4e92u65a5 sync.Mutex
)
...
mu_u4e92u65a5.Lock()
计数 = 计数 + 1
mu_u4e92u65a5.Unlock()
```

- Go 目标为每个出现过的锁名在包级声明一个 `sync.Mutex`（锁必须在包级，不能就地声明），
  `加锁：X。` → `mu_X.Lock()`，`解锁：X。` → `mu_X.Unlock()`。
- C / Rust / llvm-ir 三个目标当前段内串行，`加锁`/`解锁` 仍是空实现。
- `import "sync"` 用 `var _ = sync.Mutex{}` 兜住，避免没有锁的程序报 `imported and not used`
  （和 `sync/atomic` 同一处理）。

### 6.2 编译期配对检查（`E2039`，手册 §1.11.4 明确要求）

| 情形 | 报什么 |
|---|---|
| 加锁后本层结束前没解锁 | `加锁后未解锁：「互斥」在本层结束前没有配「解锁：互斥。」` |
| 加锁后 `返回` | `加锁后提前返回未解锁：…或用「尝试：…收尾：解锁：互斥。」兜住` |
| 加锁后 `抛出` | `加锁后抛出未解锁：…` |
| 解的不是最后加的那把 | `解锁的互斥量与最后加锁的不一致` |
| 没加就解 | `解锁了没有加锁的互斥量「互斥」` |

反例：`tests/一致性/反例/114_加锁后未解锁.serica`、`115_加锁后提前返回.serica`、
`116_解锁未加锁.serica`（`diagnostics：90/90 OK`）。

反例本身也抓出过一个自己的 bug：`115` 先报「提前返回未解锁」、层结束时又报一次「未解锁」，
同一码两遍触发了 `diagq.sh` 的「无重码」判据（R-SER-86）。修法是报过就弹栈，不再重复。

### 6.3 一个规格冲突：并行段里根本没法改共享状态

把三段规格放在一起看：

1. §1.6.5：`并行：` 段体内**每条必须是赋值句**；
2. §1.20 反例 19 / `E5005`：**函数体不得写篇级名**；
3. §1.11.7：并行任务的共享可变状态**必须加锁**。

于是并行段里能写的东西只剩「`名字记为函数【…】`」。而函数不能碰篇级名，
任务的结果只能写进自己的左侧名——**每个任务写的是各自的名字，没有共享状态**。
反过来说，想在并行段里累加一个共享计数（`计数记为计数加上1`）：
它是赋值句 ✓，但它写篇级名，被判「共享可变状态未加锁」（`E5004`）；
而想加锁就得写 `加锁：互斥。`，那又不是赋值句 ✗。

**三条同时成立 → §1.11.7 描述的「加锁保护共享计数」在并行段内无表达式。**
目前能跑的只有 `原子加`（它是独立语句，不受「必须是赋值句」约束），
`tests/示例/并发计数.serica` 就是这条路。

这是规格层缺口，不是实现 bug，需要人定：要么允许并行段内直接写 `加锁`/`解锁` 与篇级赋值，
要么放宽「函数体不得写篇级名」让任务函数能改共享量。已记入 `docs/manual-gaps.md`。

## Rust 真并发是怎么过去的（R-SER-182）

Rust 一直卡在 `thread::spawn` 要 `'static + Send`，而生成的函数签名是
`fn rule(env: &mut Env)` —— 环境是个借来的引用，跨不了线程。绕法：

1. 用 **`std::thread::scope`**（Rust 1.63+）代替 `thread::spawn`，它允许闭包借用
   非 `'static` 数据，且保证作用域结束时全部 join；
2. 裸指针不能直接跨线程，加一个 `#[derive(Clone, Copy)] pub struct SendPtr(pub *mut Env)`
   加 `unsafe impl Send for SendPtr {}`，每个任务闭包各自拷一份；
3. 任务体开头 `let e = unsafe { &mut *p1.0 };`，渲染时把环境名从 `env` 换成 `e`
   （`渲染.env名` 控制，`全()` 与函数调用实参都读它）；
4. 任务体是返回 `()` 的闭包，所以早退检查要发 `if rt_err_peek() != 0 { return; }`
   而不是 `return 0;`（`渲染.任务中` 已有这个分支给 C 用，Rust 复用）；
5. `SendPtr` 引用 `Env` 类型，而**程序没有全局量时 Env 结构体根本不生成**，
   于是 `cannot find type Env in this scope`。修法：按 `len(p.全局) > 0` 决定发不发
   `SendPtr`，并行段也跟着退化成正序展开（`渲染.并行有效` 栈）。

实测：两个 1 秒休眠，`go 1.31s`、`rust 1.30s`、`c 1.29s`、`llvm-ir 2.31s`
—— 前三个是真并发，llvm-ir 仍是串行（工具链的 declare+define 死锁，R-SER-173）。

## llvm-ir 的锁（第 36 轮）

`加锁：`/`解锁：` 在 IR 层没法内联成一条指令——自旋要基本块。做法是往模块里
注入两个 runtime 函数，指令点只发 `call`：

```llvm
@g_mu_0 = global i64 0

define void @serica_lock(i64* %m) {
entry:  br label %spin
spin:   %old = atomicrmw xchg i64* %m, i64 1 seq_cst
        %free = icmp eq i64 %old, 0
        br i1 %free, label %done, label %spin
done:   ret void
}

define void @serica_unlock(i64* %m) {
entry:  store atomic i64 0, i64* %m seq_cst, align 8
        ret void
}
```

锁名→槽位是个独立 pass（`扫锁`，与 `扫任务` 同构）：先把所有 `lock`/`unlock`
节点的名字收集起来排序编号成 `@g_mu_N`，因为全局槽必须声明在任何函数体之前。

一个坑：`store atomic` **必须带显式对齐**，否则 clang 报
`atomic store must have explicit non-zero alignment`，写成 `store atomic i64 0, i64* %m seq_cst, align 8`。
