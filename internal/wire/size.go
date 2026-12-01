/*
--------------------------------
@Create 2026/12/01 21:26
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:26
@Description 实现 Ice 1.0 的 size 紧凑整数编码
--------------------------------
Ice 的 size 用于表示字符串字节数、序列/字典元素数和 class 数量等。

编码规则：
  - 0..254：单字节；
  - 255..2^31-1：单字节 255，后跟 int32。

读取时接受用 5 字节形式表示的 0..254，以兼容不同实现对“最短编码”的宽松处理。
*/

package wire

import (
	"fmt"
	"math"
)

// SizeMarker 是 5 字节 size 形式的标志字节。
const SizeMarker byte = 255

// WriteSize 把非负整数 v 按 Ice size 规则写入 w。
//
// 参数：
//   - w：目标写缓冲；
//   - v：待写入的长度，必须位于 [0, math.MaxInt32]。
//
// 返回值：
//   - 成功返回 nil；
//   - v 为负数或超过 int32 范围时返回包装了 ErrBadSize 的错误。
//
// 示例：
//
//	w := wire.NewWriter()
//	_ = wire.WriteSize(w, 300) // 输出 FF 2C 01 00 00
func WriteSize(w *Writer, v int) error {
	if v < 0 || v > math.MaxInt32 {
		return fmt.Errorf("%w: %d", ErrBadSize, v)
	}
	if v < 255 {
		w.WriteByte(byte(v))
		return nil
	}
	w.WriteByte(SizeMarker)
	w.WriteInt32(int32(v))
	return nil
}

// ReadSize 从 r 读取一个 Ice size。
//
// 返回值：
//   - 成功返回非负长度；
//   - 字节不足返回 ErrShortBuffer；
//   - 5 字节形式携带负数时返回包装了 ErrBadSize 的错误。
func ReadSize(r *Reader) (int, error) {
	b, err := r.ReadByte()
	if err != nil {
		return 0, err
	}
	if b != SizeMarker {
		return int(b), nil
	}
	v, err := r.ReadInt32()
	if err != nil {
		return 0, err
	}
	if v < 0 {
		return 0, fmt.Errorf("%w: %d", ErrBadSize, v)
	}
	return int(v), nil
}
