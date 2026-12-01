/*
--------------------------------
@Create 2026/12/01 21:26
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:26
@Description 实现 Ice Encapsulation（封装）的头部读写与长度回填
--------------------------------
Encapsulation 是 Ice 请求参数、回复结果和异常载荷的容器：

	struct Encapsulation
	{
	    int size;   // 含 6 字节头
	    byte major;
	    byte minor;
	    // size - 6 字节数据
	}

写侧先预留 6 字节，内容写完后回填 size；
读侧先读头，计算载荷结束位置，供上层校验与跳过。
*/

package wire

import (
	"math"
)

// EncapsulationHeaderSize 是 Encapsulation 固定头长度。
const EncapsulationHeaderSize = 6

// StartEncapsulation 在 w 当前位置预留一个 Encapsulation 头。
//
// 参数：
//   - w：目标写缓冲；
//   - major/minor：编码版本号。
//
// 返回值：
//   - 头部起始偏移，供 EndEncapsulation 回填长度。
//
// 示例：
//
//	off := wire.StartEncapsulation(w, 1, 0)
//	// ... 写入载荷 ...
//	_ = wire.EndEncapsulation(w, off)
func StartEncapsulation(w *Writer, major, minor byte) int {
	offset := w.Len()
	w.WriteInt32(0)
	w.WriteByte(major)
	w.WriteByte(minor)
	return offset
}

// EndEncapsulation 回填 Encapsulation 的 size 字段。
//
// size 包含 6 字节头自身；空载荷的 size 为 6。
func EndEncapsulation(w *Writer, offset int) error {
	size := w.Len() - offset
	if size < EncapsulationHeaderSize || size > math.MaxInt32 {
		return ErrBadSize
	}
	return w.PatchInt32(offset, int32(size))
}

// ReadEncapsulationHeader 读取 Encapsulation 头并计算载荷结束位置。
//
// 返回值：
//   - major/minor：载荷使用的编码版本；
//   - payloadEnd：载荷结束的绝对偏移（等于当前位置 + size - 6）；
//   - err：头不完整、size 小于 6 或载荷长度超过剩余字节时返回错误。
//
// 示例：
//
//	major, minor, end, err := wire.ReadEncapsulationHeader(r)
//	if err == nil {
//	    // 读取 end - r.Position() 字节载荷
//	}
func ReadEncapsulationHeader(r *Reader) (major, minor byte, payloadEnd int, err error) {
	size, err := r.ReadInt32()
	if err != nil {
		return 0, 0, 0, err
	}
	if size < EncapsulationHeaderSize {
		return 0, 0, 0, ErrBadSize
	}
	major, err = r.ReadByte()
	if err != nil {
		return 0, 0, 0, err
	}
	minor, err = r.ReadByte()
	if err != nil {
		return 0, 0, 0, err
	}
	payloadSize := int(size) - EncapsulationHeaderSize
	if payloadSize > r.Remaining() {
		return 0, 0, 0, ErrShortBuffer
	}
	return major, minor, r.Position() + payloadSize, nil
}
