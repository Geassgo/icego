/*
--------------------------------
@Create 2026/12/02 19:20
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 19:20
@Description Ice 1.0 bzip2 消息体压缩/解压测试
--------------------------------
覆盖：

  - 不同长度数据往返；
  - 解压长度上限与负长度拒绝；
  - 损坏的 bzip2 数据报错。
*/

package wire

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

// TestCompressRoundTrip 验证压缩后能原样解压。
func TestCompressRoundTrip(t *testing.T) {
	cases := [][]byte{
		nil,
		[]byte("a"),
		bytes.Repeat([]byte("icego-"), 200),
	}
	for _, want := range cases {
		compressed, err := Compress(want)
		if err != nil {
			t.Fatalf("Compress(%d bytes): %v", len(want), err)
		}
		// 长度字段是“消息头 + 消息体”的总长度。
		if size := binary.LittleEndian.Uint32(compressed[:4]); int(size) != len(want)+14 {
			t.Fatalf("uncompressed size = %d, want %d", size, len(want)+14)
		}
		got, err := Decompress(compressed, 1<<20)
		if err != nil {
			t.Fatalf("Decompress(%d bytes): %v", len(want), err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("roundtrip mismatch: got %d bytes, want %d", len(got), len(want))
		}
	}
}

// TestDecompressLimit 验证解压上限生效。
func TestDecompressLimit(t *testing.T) {
	plain := []byte(strings.Repeat("x", 100))
	compressed, err := Compress(plain)
	if err != nil {
		t.Fatalf("Compress: %v", err)
	}
	if _, err := Decompress(compressed, 10); err == nil {
		t.Fatal("Decompress should reject size above limit")
	}
	if _, err := Decompress(compressed, 100); err != nil {
		t.Fatalf("Decompress at exact limit: %v", err)
	}
}

// TestDecompressInvalid 验证非法输入报错。
func TestDecompressInvalid(t *testing.T) {
	// 太短。
	if _, err := Decompress([]byte{1, 2}, 100); err == nil {
		t.Fatal("Decompress should reject short input")
	}
	// 负长度。
	if _, err := Decompress([]byte{0xFF, 0xFF, 0xFF, 0xFF}, 100); err == nil {
		t.Fatal("Decompress should reject negative size")
	}
	// 损坏的 bzip2 数据。
	bad := []byte{3, 0, 0, 0, 'b', 'a', 'd'}
	if _, err := Decompress(bad, 100); err == nil {
		t.Fatal("Decompress should reject corrupt bzip2 data")
	}
}
