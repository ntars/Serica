package emit

import "fmt"

// 内存内置 是手册 §1.9/§1.10（L1054、L1504）的四个系统层内置操作，键是 lower 生成的编码名。
//
// 手册 L1504（ARC 表）写得很清楚：
//
//	系统层（`系统：` 内）| 手动：`申请内存`/`释放内存`；不插 ARC | 语法已冻结，实现随 `bare` 推迟
//
// 也就是语法与语义都合法，代码生成留到 bare profile。在那之前**必须明确报错**——
// 静默返回 0 会让 §1.15.1 那样的裸机样例假装「申请失败」，用户完全看不出真相。
var 内存内置 = map[string]string{
	"shen_qing_nei_cun": "申请内存",
	"shi_fang_nei_cun":  "释放内存",
	"fu_zhi_nei_cun":    "复制内存",
	"bi_jiao_nei_cun":   "比较内存",
}

// emit内存内置 同 内存内置，供 targets.go（三语言后端）使用。
// 中文标识符在 Go 里不导出，跨文件同名即可，跨包才需要拉丁包装。
var emit内存内置 = 内存内置

// 未实现内存内置 造一条统一的报错，四个后端措辞一致。
func 未实现内存内置(中文 string) error {
	return fmt.Errorf("「%s」是系统层内存内置（手册 §1.10，L1504「实现随 bare 推迟」），当前 std 目标不生成代码；须待 bare profile 的前置能力落地", 中文)
}
