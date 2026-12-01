/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description 定义 Ice 运行时的日志接口与默认实现
--------------------------------
日志分类：
  - Network：连接建立、关闭、读写错误；
  - Protocol：消息头、requestId、操作名与字节数。

默认实现写入 stderr；只有对应 Trace 属性开启时 Communicator 才会调用。
*/

package ice

import (
	"fmt"
	"os"
	"sync"
)

// Logger 是 Ice 运行时的日志接口。
//
// 实现方应保证并发安全；默认实现已加锁。
type Logger interface {
	// Trace 输出特定分类的调试信息。
	Trace(category, message string)
	// Warning 输出警告信息。
	Warning(message string)
	// Error 输出错误信息。
	Error(message string)
}

// stderrLogger 是默认 Logger，写入标准错误。
type stderrLogger struct {
	mu sync.Mutex
}

// Trace 输出分类调试信息。
func (l *stderrLogger) Trace(category, message string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[Ice %s] %s\n", category, message)
}

// Warning 输出警告信息。
func (l *stderrLogger) Warning(message string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[Ice warning] %s\n", message)
}

// Error 输出错误信息。
func (l *stderrLogger) Error(message string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[Ice error] %s\n", message)
}
