/*
--------------------------------
@Create 2026/12/01 21:26
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:26
@Description 提供 Ice 编码所需的小端字节缓冲读写能力
--------------------------------
本文件实现 internal/wire 包的基础缓冲类型：

- Writer：只追加、可回填的写缓冲，用于构造 Encoder 的输出。
- Reader：只前进的读缓冲，用于 Decoder 的顺序解析。

两者都只处理字节与基础数值，不理解 Slice 类型、消息或连接语义。
出现越界、长度非法时返回哨兵错误，由上层转换为 Ice 的编解码异常。
*/

package wire

import (
	"encoding/binary"
	"errors"
	"math"
)

var (
	// ErrShortBuffer 表示读取时剩余字节不足。
	ErrShortBuffer = errors.New("wire: short buffer")
	// ErrBadSize 表示长度字段非法（负数或超出 int32 范围）。
	ErrBadSize = errors.New("wire: invalid size")
	// ErrBadOffset 表示回填偏移越界。
	ErrBadOffset = errors.New("wire: invalid offset")
)

// Writer 是可增长的只追加字节缓冲。
//
// 典型用法：
//
//	w := wire.NewWriter()
//	w.WriteInt32(7)
//	w.WriteRaw([]byte("ice"))
//	out := w.Bytes()
type Writer struct {
	// buf 保存已经写入的字节，容量按需增长。
	buf []byte
}

// NewWriter 创建一个空的 Writer。
func NewWriter() *Writer {
	return &Writer{buf: make([]byte, 0, 64)}
}

// Len 返回当前已写入的字节数。
func (w *Writer) Len() int {
	return len(w.buf)
}

// Bytes 返回底层字节切片。
//
// 返回的切片与 Writer 共享内存，调用方不应在继续写入后长期持有它。
func (w *Writer) Bytes() []byte {
	return w.buf
}

// Reset 清空缓冲，保留已分配的容量。
func (w *Writer) Reset() {
	w.buf = w.buf[:0]
}

// WriteByte 写入一个字节。
//
// 返回 nil 以兼容 io.ByteWriter 的签名约定。
func (w *Writer) WriteByte(v byte) error {
	w.buf = append(w.buf, v)
	return nil
}

// WriteRaw 追加一段原始字节。
func (w *Writer) WriteRaw(p []byte) {
	w.buf = append(w.buf, p...)
}

// WriteInt16 以小端写入 int16。
func (w *Writer) WriteInt16(v int16) {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], uint16(v))
	w.buf = append(w.buf, b[:]...)
}

// WriteInt32 以小端写入 int32。
func (w *Writer) WriteInt32(v int32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(v))
	w.buf = append(w.buf, b[:]...)
}

// WriteInt64 以小端写入 int64。
func (w *Writer) WriteInt64(v int64) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(v))
	w.buf = append(w.buf, b[:]...)
}

// WriteFloat32 按 IEEE 754 小端写入 float32。
func (w *Writer) WriteFloat32(v float32) {
	w.WriteInt32(int32(math.Float32bits(v)))
}

// WriteFloat64 按 IEEE 754 小端写入 float64。
func (w *Writer) WriteFloat64(v float64) {
	w.WriteInt64(int64(math.Float64bits(v)))
}

// PatchInt32 从 offset 处回填一个 int32。
//
// 常用于 Encapsulation 长度和 Slice 长度：先占位写入 0，内容写完后回填。
// offset 必须位于 [0, Len()-4] 区间，否则返回 ErrBadOffset。
func (w *Writer) PatchInt32(offset int, v int32) error {
	if offset < 0 || offset+4 > len(w.buf) {
		return ErrBadOffset
	}
	binary.LittleEndian.PutUint32(w.buf[offset:offset+4], uint32(v))
	return nil
}

// Reader 是只前进的字节读取器。
//
// 典型用法：
//
//	r := wire.NewReader(buf)
//	v, err := r.ReadInt32()
type Reader struct {
	// buf 是待读取的原始字节，不会被修改。
	buf []byte
	// pos 是下一次读取的位置。
	pos int
}

// NewReader 基于给定字节切片创建 Reader。
func NewReader(buf []byte) *Reader {
	return &Reader{buf: buf}
}

// Position 返回当前读取位置。
func (r *Reader) Position() int {
	return r.pos
}

// Remaining 返回剩余可读字节数。
func (r *Reader) Remaining() int {
	return len(r.buf) - r.pos
}

// ReadByte 读取一个字节。
func (r *Reader) ReadByte() (byte, error) {
	if r.pos >= len(r.buf) {
		return 0, ErrShortBuffer
	}
	v := r.buf[r.pos]
	r.pos++
	return v, nil
}

// ReadInt16 读取一个小端 int16。
func (r *Reader) ReadInt16() (int16, error) {
	p, err := r.readN(2)
	if err != nil {
		return 0, err
	}
	return int16(binary.LittleEndian.Uint16(p)), nil
}

// ReadInt32 读取一个小端 int32。
func (r *Reader) ReadInt32() (int32, error) {
	p, err := r.readN(4)
	if err != nil {
		return 0, err
	}
	return int32(binary.LittleEndian.Uint32(p)), nil
}

// ReadInt64 读取一个小端 int64。
func (r *Reader) ReadInt64() (int64, error) {
	p, err := r.readN(8)
	if err != nil {
		return 0, err
	}
	return int64(binary.LittleEndian.Uint64(p)), nil
}

// ReadFloat32 读取一个小端 float32。
func (r *Reader) ReadFloat32() (float32, error) {
	v, err := r.ReadInt32()
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(uint32(v)), nil
}

// ReadFloat64 读取一个小端 float64。
func (r *Reader) ReadFloat64() (float64, error) {
	v, err := r.ReadInt64()
	if err != nil {
		return 0, err
	}
	return math.Float64frombits(uint64(v)), nil
}

// ReadRaw 读取 n 个字节，返回的切片直接引用底层缓冲。
//
// 调用方不得修改返回值；如需长期保存请自行复制。
func (r *Reader) ReadRaw(n int) ([]byte, error) {
	return r.readN(n)
}

// Skip 跳过 n 个字节。
func (r *Reader) Skip(n int) error {
	_, err := r.readN(n)
	return err
}

// readN 是 ReadRaw 与 Skip 的公共实现，负责边界检查与位置推进。
func (r *Reader) readN(n int) ([]byte, error) {
	if n < 0 || n > r.Remaining() {
		return nil, ErrShortBuffer
	}
	p := r.buf[r.pos : r.pos+n]
	r.pos += n
	return p, nil
}
