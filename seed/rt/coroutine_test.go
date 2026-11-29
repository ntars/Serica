package rt

import (
	"sync/atomic"
	"testing"
	"time"
)

// Test百万协程 投递一百万个逻辑协程到 4 线程的 M:N 调度器，验证全部执行且切换代价低于 1μs（T-M6-02）。
func Test百万协程(t *testing.T) {
	const 总数 = 1_000_000
	var 计数 int64
	s := 新调度器(4, 4096)
	起 := time.Now()
	for i := 0; i < 总数; i++ {
		s.投递(func() { atomic.AddInt64(&计数, 1) })
	}
	s.等待()
	用 := time.Since(起)
	if 计数 != 总数 {
		t.Fatalf("执行协程数不对：%d", 计数)
	}
	if s.已执行() != 总数 {
		t.Fatalf("调度器计数不对：%d", s.已执行())
	}
	每次 := 用 / 总数
	t.Logf("协程=%d 用时=%v 每次≈%v", 总数, 用, 每次)
	if 每次 > time.Microsecond {
		t.Fatalf("单次调度 %v 超过 1μs", 每次)
	}
}

// Test切换基准 单独测投递/切换的平均耗时。
func Test切换基准(t *testing.T) {
	代价 := 基准切换(200_000)
	t.Logf("切换平均耗时 %v", 代价)
	if 代价 > time.Microsecond {
		t.Fatalf("切换 %v 超过 1μs", 代价)
	}
}
