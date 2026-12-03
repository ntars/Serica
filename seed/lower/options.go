package lower

// 无异常 是 `--无异常` 开关（手册 §1.12.3）：裸机编译时 `抛出` 变成 `终止`，
// `尝试` 段被优化掉（只留 body）。默认关闭，关闭时降级结果与之前逐字节一致。
var 无异常 bool

// SetNoException 设置 `--无异常` 开关（main 在降级前调用，降级后复位）。
func SetNoException(开 bool) { 无异常 = 开 }

// NoExceptionOn 报告开关状态。
func NoExceptionOn() bool { return 无异常 }
