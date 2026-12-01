/*
--------------------------------
@Create 2026/12/01 21:26
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:26
@Description Ice 1.0 编码器/解码器的 golden 与边界测试
--------------------------------
覆盖内容：

- 规范中的 exception 1.0 字节向量（解码与编码双向）；
- size 的 1/5 字节边界；
- Encapsulation 长度与版本；
- 字符串与原始字节；
- 截断输入的错误处理；
- 序列数量上限；
- enum 1.0 宽度。

测试只依赖公开包 ice，生成代码的使用方式与这里一致。
*/

package ice_test

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Geassgo/icego/ice"
)

// loadGoldenHex 读取 testdata 中的十六进制字节向量。
//
// 文件允许任意空白与换行；非十六进制字符会导致测试失败。
func loadGoldenHex(t *testing.T, name string) []byte {
	t.Helper()

	path := filepath.Join("..", "testdata", "golden", "encoding1", name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden file %s: %v", path, err)
	}

	compact := strings.Join(strings.Fields(string(raw)), "")
	buf, err := hex.DecodeString(compact)
	if err != nil {
		t.Fatalf("decode golden hex %s: %v", path, err)
	}
	return buf
}

// mustNoErr 在 err 非空时立即终止测试。
func mustNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestException10GoldenDecode 使用规范示例验证 1.0 异常解码。
func TestException10GoldenDecode(t *testing.T) {
	buf := loadGoldenHex(t, "exception_derived_10.hex")

	d := ice.NewDecoder(buf, ice.Encoding10)

	usesClasses, err := d.ReadBool()
	mustNoErr(t, err)
	if usesClasses {
		t.Fatalf("usesClasses = true, want false")
	}

	derivedTypeID, err := d.StartSlice()
	mustNoErr(t, err)
	if derivedTypeID != "::Derived" {
		t.Fatalf("derived type id = %q, want %q", derivedTypeID, "::Derived")
	}

	derivedBool, err := d.ReadBool()
	mustNoErr(t, err)
	derivedString, err := d.ReadString()
	mustNoErr(t, err)
	derivedDouble, err := d.ReadDouble()
	mustNoErr(t, err)
	mustNoErr(t, d.EndSlice())

	baseTypeID, err := d.StartSlice()
	mustNoErr(t, err)
	if baseTypeID != "::Base" {
		t.Fatalf("base type id = %q, want %q", baseTypeID, "::Base")
	}

	baseInt, err := d.ReadInt()
	mustNoErr(t, err)
	baseString, err := d.ReadString()
	mustNoErr(t, err)
	mustNoErr(t, d.EndSlice())

	if d.Remaining() != 0 {
		t.Fatalf("remaining bytes = %d, want 0", d.Remaining())
	}
	if !derivedBool {
		t.Fatalf("derivedBool = false, want true")
	}
	if derivedString != "World!" {
		t.Fatalf("derivedString = %q, want %q", derivedString, "World!")
	}
	if derivedDouble != 3.14 {
		t.Fatalf("derivedDouble = %v, want 3.14", derivedDouble)
	}
	if baseInt != 99 {
		t.Fatalf("baseInt = %d, want 99", baseInt)
	}
	if baseString != "Hello" {
		t.Fatalf("baseString = %q, want %q", baseString, "Hello")
	}
}

// TestException10GoldenEncode 验证编码结果与规范字节向量逐字节一致。
func TestException10GoldenEncode(t *testing.T) {
	want := loadGoldenHex(t, "exception_derived_10.hex")

	e := ice.NewEncoder(ice.Encoding10)
	mustNoErr(t, e.WriteBool(false))
	mustNoErr(t, e.StartSlice("::Derived"))
	mustNoErr(t, e.WriteBool(true))
	mustNoErr(t, e.WriteString("World!"))
	mustNoErr(t, e.WriteDouble(3.14))
	mustNoErr(t, e.EndSlice())
	mustNoErr(t, e.StartSlice("::Base"))
	mustNoErr(t, e.WriteInt(99))
	mustNoErr(t, e.WriteString("Hello"))
	mustNoErr(t, e.EndSlice())

	if !bytes.Equal(e.Bytes(), want) {
		t.Fatalf("encoded bytes mismatch:\n got % X\nwant % X", e.Bytes(), want)
	}
}

// TestSizeEncodingBoundary 覆盖 size 的 1 字节与 5 字节边界。
func TestSizeEncodingBoundary(t *testing.T) {
	cases := []struct {
		name string
		in   int
		want []byte
	}{
		{name: "zero", in: 0, want: []byte{0x00}},
		{name: "max one byte", in: 254, want: []byte{0xFE}},
		{name: "marker boundary", in: 255, want: []byte{0xFF, 0xFF, 0x00, 0x00, 0x00}},
		{name: "two byte value", in: 256, want: []byte{0xFF, 0x00, 0x01, 0x00, 0x00}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := ice.NewEncoder(ice.Encoding10)
			mustNoErr(t, e.WriteSize(tc.in))
			if !bytes.Equal(e.Bytes(), tc.want) {
				t.Fatalf("encode %d = % X, want % X", tc.in, e.Bytes(), tc.want)
			}

			d := ice.NewDecoder(tc.want, ice.Encoding10)
			got, err := d.ReadSize()
			mustNoErr(t, err)
			if got != tc.in {
				t.Fatalf("decode = %d, want %d", got, tc.in)
			}
			if d.Remaining() != 0 {
				t.Fatalf("remaining = %d, want 0", d.Remaining())
			}
		})
	}
}

// TestEncapsulationRoundTrip 验证 encaps 长度回填与版本读取。
func TestEncapsulationRoundTrip(t *testing.T) {
	e := ice.NewEncoder(ice.Encoding10)
	mustNoErr(t, e.StartEncapsulation(ice.Encoding10))
	mustNoErr(t, e.WriteInt(42))
	mustNoErr(t, e.EndEncapsulation())

	want := []byte{0x0A, 0x00, 0x00, 0x00, 0x01, 0x00, 0x2A, 0x00, 0x00, 0x00}
	if !bytes.Equal(e.Bytes(), want) {
		t.Fatalf("encapsulation bytes = % X, want % X", e.Bytes(), want)
	}

	d := ice.NewDecoder(e.Bytes(), ice.Encoding10)
	ver, err := d.StartEncapsulation()
	mustNoErr(t, err)
	if ver != ice.Encoding10 {
		t.Fatalf("version = %s, want %s", ver, ice.Encoding10)
	}
	got, err := d.ReadInt()
	mustNoErr(t, err)
	if got != 42 {
		t.Fatalf("value = %d, want 42", got)
	}
	mustNoErr(t, d.EndEncapsulation())
	if d.Remaining() != 0 {
		t.Fatalf("remaining = %d, want 0", d.Remaining())
	}
}

// TestStringAndRawRoundTrip 验证字符串与原始字节往返。
func TestStringAndRawRoundTrip(t *testing.T) {
	e := ice.NewEncoder(ice.Encoding10)
	mustNoErr(t, e.WriteString("Hello"))
	mustNoErr(t, e.WriteRaw([]byte{0x01, 0x02, 0x03}))

	want := []byte{0x05, 'H', 'e', 'l', 'l', 'o', 0x01, 0x02, 0x03}
	if !bytes.Equal(e.Bytes(), want) {
		t.Fatalf("bytes = % X, want % X", e.Bytes(), want)
	}

	d := ice.NewDecoder(e.Bytes(), ice.Encoding10)
	s, err := d.ReadString()
	mustNoErr(t, err)
	if s != "Hello" {
		t.Fatalf("string = %q, want %q", s, "Hello")
	}
	raw, err := d.ReadRaw(3)
	mustNoErr(t, err)
	if !bytes.Equal(raw, []byte{0x01, 0x02, 0x03}) {
		t.Fatalf("raw = % X", raw)
	}
}

// TestTruncatedInput 验证截断输入返回 UnmarshalException 而不是 panic。
func TestTruncatedInput(t *testing.T) {
	t.Run("size", func(t *testing.T) {
		d := ice.NewDecoder([]byte{0xFF, 0x01}, ice.Encoding10)
		if _, err := d.ReadSize(); err == nil {
			t.Fatal("expected error for truncated size")
		}
	})

	t.Run("string", func(t *testing.T) {
		d := ice.NewDecoder([]byte{0x05, 'a'}, ice.Encoding10)
		if _, err := d.ReadString(); err == nil {
			t.Fatal("expected error for truncated string")
		}
	})

	t.Run("slice header", func(t *testing.T) {
		d := ice.NewDecoder([]byte{0x03, ':', ':', 'A'}, ice.Encoding10)
		if _, err := d.StartSlice(); err == nil {
			t.Fatal("expected error for truncated slice header")
		}
	})
}

// TestSequenceSizeLimit 验证序列数量上限。
func TestSequenceSizeLimit(t *testing.T) {
	d := ice.NewDecoderWithLimits([]byte{0x05}, ice.Encoding10, 16, 2)
	if _, err := d.ReadSequenceSize(); err == nil {
		t.Fatal("expected error for sequence size over limit")
	}
}

// TestEnumWidths 验证 enum 1.0 的 1/2/4 字节编码。
func TestEnumWidths(t *testing.T) {
	cases := []struct {
		name  string
		value int32
		width int
	}{
		{name: "one byte", value: 200, width: 1},
		{name: "two bytes", value: 300, width: 2},
		{name: "four bytes", value: 100000, width: 4},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := ice.NewEncoder(ice.Encoding10)
			mustNoErr(t, e.WriteEnum(tc.value, tc.width))

			d := ice.NewDecoder(e.Bytes(), ice.Encoding10)
			got, err := d.ReadEnum(tc.width)
			mustNoErr(t, err)
			if got != tc.value {
				t.Fatalf("enum = %d, want %d", got, tc.value)
			}
		})
	}
}

// TestEnumWidthOverflow 验证超出宽度范围的枚举值被拒绝。
func TestEnumWidthOverflow(t *testing.T) {
	e := ice.NewEncoder(ice.Encoding10)
	if err := e.WriteEnum(300, 1); err == nil {
		t.Fatal("expected error for enum value 300 with width 1")
	}
	if err := e.WriteEnum(-1, 1); err == nil {
		t.Fatal("expected error for negative enum value")
	}
}
