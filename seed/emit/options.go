package emit

// 检查泄漏 是 `--检查泄漏` 开关（手册 §1.10.3）：打开时入口函数在退出前
// 调用运行时报告未释放块。默认关闭，关闭时生成的代码与之前逐字节一致。
var 检查泄漏 bool

// SetLeakCheck 设置 `--检查泄漏` 开关（main 在发射前调用，发射后复位）。
func SetLeakCheck(开 bool) { 检查泄漏 = 开 }

// LeakCheckOn 报告开关状态（渲染器与 LLVM 发射器用）。
func LeakCheckOn() bool { return 检查泄漏 }
