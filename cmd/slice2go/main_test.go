/*
--------------------------------
@Create 2026/12/02 16:30
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 16:30
@Description slice2go CLI 测试
--------------------------------
覆盖退出码与一次完整生成：

  - --version 返回 0；
  - 无输入文件返回 2；
  - 不支持的 --encoding 返回 2；
  - 编译 greeter.ice 生成 <out>/greeter_ice.go 且内容包含 package demo。
*/

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRunVersion 校验 --version 退出码为 0。
func TestRunVersion(t *testing.T) {
	if code := run([]string{"--version"}); code != 0 {
		t.Fatalf("--version exit = %d, want 0", code)
	}
}

// TestRunNoArgs 校验缺少输入文件时返回用法错误 2。
func TestRunNoArgs(t *testing.T) {
	if code := run(nil); code != 2 {
		t.Fatalf("no args exit = %d, want 2", code)
	}
}

// TestRunUnsupportedEncoding 校验不支持的编码返回用法错误 2。
func TestRunUnsupportedEncoding(t *testing.T) {
	code := run([]string{"--encoding", "1.1", "../../testdata/slice/greeter.ice"})
	if code != 2 {
		t.Fatalf("encoding 1.1 exit = %d, want 2", code)
	}
}

// TestRunGenerates 校验一次完整生成。
func TestRunGenerates(t *testing.T) {
	dir := t.TempDir()
	code := run([]string{"--out", dir, "--package", "demo", "../../testdata/slice/greeter.ice"})
	if code != 0 {
		t.Fatalf("generate exit = %d, want 0", code)
	}
	data, err := os.ReadFile(filepath.Join(dir, "greeter_ice.go"))
	if err != nil {
		t.Fatalf("read generated file: %v", err)
	}
	if !strings.Contains(string(data), "package demo") {
		t.Fatalf("generated file missing package clause:\n%s", data)
	}
}
