/*
--------------------------------
@Create 2026/12/02 09:30
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 09:30
@Description Slice 前端统一诊断系统
--------------------------------
本文件实现 internal/diag 包，为 Slice 前端各阶段（词法/语法/语义）提供统一的
错误、警告与信息诊断结构和输出格式。

核心类型：

  - Severity：诊断严重级别（Error/Warning/Info）
  - Diagnostic：单条诊断，含文件路径、行列号、消息、可选的源码片段
  - Set：诊断集合，按文件/行/列排序后输出

输出格式遵循编译器惯例：

  Greeter.ice:12:5: error: unknown type 'Foo'
  Greeter.ice:3:1: warning: metadata 'cpp:...' ignored for Ice 3.4

所有阶段共享同一个 Set；最终调用 diagnostics.Sorted() 输出。
*/

package diag

import (
	"fmt"
	"sort"
	"strings"
)

// Severity 表示诊断的严重级别。
type Severity int

const (
	// SeverityError 表示会阻断编译的错误。
	SeverityError Severity = iota
	// SeverityWarning 表示不阻断但值得关注的警告。
	SeverityWarning
	// SeverityInfo 表示提示性信息。
	SeverityInfo
)

// String 返回严重级别的英文标签（error/warning/note）。
func (s Severity) String() string {
	switch s {
	case SeverityError:
		return "error"
	case SeverityWarning:
		return "warning"
	default:
		return "note"
	}
}

// IsError 判断是否为 Error。
func (s Severity) IsError() bool { return s == SeverityError }

// Position 表示源码中的位置。
type Position struct {
	// File 是源文件路径（可为空字符串表示 stdin 或未知）。
	File string
	// Line 从 1 开始的行号。
	Line int
	// Col 从 1 开始的列号。
	Col int
}

// Diagnostic 是单条诊断消息。
type Diagnostic struct {
	// Severity 严重级别。
	Severity Severity
	// Pos 源码位置。
	Pos Position
	// Message 诊断描述（英文，便于检索）。
	Message string
	// Hint 可选的修复建议。
	Hint string
}

// String 格式化输出为 "file:line:col: severity: message"。
func (d Diagnostic) String() string {
	file := d.Pos.File
	if file == "" {
		file = "<input>"
	}
	if d.Pos.Line > 0 && d.Pos.Col > 0 {
		return fmt.Sprintf("%s:%d:%d: %s: %s",
			file, d.Pos.Line, d.Pos.Col, d.Severity, d.Message)
	}
	if d.Pos.Line > 0 {
		return fmt.Sprintf("%s:%d: %s: %s",
			file, d.Pos.Line, d.Severity, d.Message)
	}
	return fmt.Sprintf("%s: %s: %s", file, d.Severity, d.Message)
}

// Set 是诊断集合。
type Set struct {
	items []Diagnostic
}

// NewSet 创建空的诊断集合。
func NewSet() *Set {
	return &Set{}
}

// Add 添加一条诊断。
func (s *Set) Add(d Diagnostic) {
	s.items = append(s.items, d)
}

// Error 添加一条 error 级诊断。
func (s *Set) Error(pos Position, msg string) {
	s.items = append(s.items, Diagnostic{
		Severity: SeverityError,
		Pos:      pos,
		Message:  msg,
	})
}

// Errorf 添加一条格式化的 error。
func (s *Set) Errorf(pos Position, format string, args ...any) {
	s.items = append(s.items, Diagnostic{
		Severity: SeverityError,
		Pos:      pos,
		Message:  fmt.Sprintf(format, args...),
	})
}

// Warn 添加一条 warning 级诊断。
func (s *Set) Warn(pos Position, msg string) {
	s.items = append(s.items, Diagnostic{
		Severity: SeverityWarning,
		Pos:      pos,
		Message:  msg,
	})
}

// Warnf 添加一条格式化的 warning。
func (s *Set) Warnf(pos Position, format string, args ...any) {
	s.items = append(s.items, Diagnostic{
		Severity: SeverityWarning,
		Pos:      pos,
		Message:  fmt.Sprintf(format, args...),
	})
}

// Info 添加一条 info 级诊断。
func (s *Set) Info(pos Position, msg string) {
	s.items = append(s.items, Diagnostic{
		Severity: SeverityInfo,
		Pos:      pos,
		Message:  msg,
	})
}

// Len 返回诊断总数。
func (s *Set) Len() int { return len(s.items) }

// Errors 返回 error 级别条数。
func (s *Set) Errors() int {
	n := 0
	for _, d := range s.items {
		if d.Severity == SeverityError {
			n++
		}
	}
	return n
}

// HasErrors 判断是否存在错误。
func (s *Set) HasErrors() bool { return s.Errors() > 0 }

// Sorted 按 (file, line, col, severity, message) 排序返回副本。
// Error 优先级低于 Warning/Info（Error 在前），便于编译器惯例。
func (s *Set) Sorted() []Diagnostic {
	out := make([]Diagnostic, len(s.items))
	copy(out, s.items)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Pos.File != b.Pos.File {
			return a.Pos.File < b.Pos.File
		}
		if a.Pos.Line != b.Pos.Line {
			return a.Pos.Line < b.Pos.Line
		}
		if a.Pos.Col != b.Pos.Col {
			return a.Pos.Col < b.Pos.Col
		}
		if a.Severity != b.Severity {
			return a.Severity < b.Severity
		}
		return strings.Compare(a.Message, b.Message) < 0
	})
	return out
}

// String 将全部诊断拼接成多行字符串（按 Sorted 顺序）。
func (s *Set) String() string {
	d := s.Sorted()
	lines := make([]string, len(d))
	for i, x := range d {
		lines[i] = x.String()
	}
	return strings.Join(lines, "\n")
}
