/*
--------------------------------
@Create 2026/12/02 19:55
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 19:55
@Description 解码器 fuzz 测试
--------------------------------
对任意字节输入调用各类读取方法，要求只返回错误、不 panic。

运行方式：

	go test ./ice -run=^$ -fuzz=FuzzDecoder -fuzztime=30m
*/

package ice

import "testing"

// FuzzDecoder 验证解码器面对任意输入不会 panic。
func FuzzDecoder(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0x00})
	f.Add([]byte{0x01, 0x00, 0x00, 0x00})
	f.Add([]byte{0x06, 0x00, 0x00, 0x00, 0x01, 0x00})
	f.Add([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF})

	f.Fuzz(func(t *testing.T, data []byte) {
		d := NewDecoder(data, Encoding10)

		_, _ = d.ReadBool()
		_, _ = d.ReadByte()
		_, _ = d.ReadShort()
		_, _ = d.ReadInt()
		_, _ = d.ReadLong()
		_, _ = d.ReadFloat()
		_, _ = d.ReadDouble()
		_, _ = d.ReadSize()
		_, _ = d.ReadSequenceSize()
		_, _ = d.ReadString()
		_, _ = d.ReadRaw(8)
		_ = d.Skip(4)

		if _, err := d.StartEncapsulation(); err == nil {
			_, _ = d.ReadString()
			_ = d.EndEncapsulation()
		}

		d2 := NewDecoder(data, Encoding10)
		if _, err := d2.StartEncapsulation(); err == nil {
			var v Value
			_ = d2.ReadClass(&v, "")
			_ = d2.EndEncapsulation()
		}

		d3 := NewDecoder(data, Encoding10)
		if _, err := d3.StartEncapsulation(); err == nil {
			_, _ = d3.ReadProxy()
			_ = d3.EndEncapsulation()
		}
	})
}
