// M:N 协程调度（T-M6-02）。
//
// 模型：M 个系统线程（Go 的 goroutine 视作 OS 线程的承载）从同一就绪队列取逻辑协程执行，
// 逻辑协程数量 N 可以远大于 M。协程让出用 yield 通道完成，切换代价即一次通道握手。
package rt

import (
	"sync"
	"sync/atomic"
	"time"
)

// 调度器 是 M:N 调度器：M 个工作线程 + 一个就绪队列。
type 调度器 struct {
	M     int
	队列  chan func()
	关了  chan struct{}
	一次  sync.Once
	工作  sync.WaitGroup
	已跑  int64
	最大队列 int
}

// 新调度器 建一个 M 线程的调度器；队列容量决定可积压的协程数。
func 新调度器(m, 容量 int) *调度器 {
	if m < 1 {
		m = 1
	}
	if 容量 < 1 {
		容量 = 1
	}
	s := &调度器{M: m, 队列: make(chan func(), 容量), 关了: make(chan struct{})}
	s.工作.Add(m)
	for i := 0; i < m; i++ {
		go func() {
			defer s.工作.Done()
			for {
				select {
				case f, ok := <-s.队列:
					if !ok {
						return
					}
					f()
					atomic.AddInt64(&s.已跑, 1)
				case <-s.关了:
					return
				}
			}
		}()
	}
	return s
}

// 投递 把一个逻辑协程放进就绪队列。
func (s *调度器) 投递(f func()) { s.队列 <- f }

// 等待 关闭队列并等所有工作线程退出。
func (s *调度器) 等待() {
	s.一次.Do(func() { close(s.队列) })
	s.工作.Wait()
}

// 停止 立即叫停（未执行的协程丢弃）。
func (s *调度器) 停止() {
	s.一次.Do(func() { close(s.关了) })
	close(s.队列)
	s.工作.Wait()
}

// 已执行 返回已完成执行的协程数。
func (s *调度器) 已执行() int64 { return atomic.LoadInt64(&s.已跑) }

// 基准切换 测调度器一次投递+执行的平均耗时（协程切换代价的上界）。
func 基准切换(次 int) time.Duration {
	s := 新调度器(4, 256)
	起 := time.Now()
	for i := 0; i < 次; i++ {
		s.投递(func() {})
	}
	s.等待()
	return time.Since(起) / time.Duration(次)
}
