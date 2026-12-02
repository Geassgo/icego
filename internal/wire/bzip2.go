/*
--------------------------------
@Create 2026/12/02 19:05
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 19:05
@Description Ice 1.0 消息体 bzip2 压缩与解压
--------------------------------
Ice 1.0 的压缩只作用于消息体（不含 14 字节消息头），格式为：

	int32 uncompressedSize（小端）
	bzip2 压缩数据

压缩实现使用 github.com/dsnet/compress/bzip2（标准库只提供解压）。
解压前必须校验声明的原始长度，避免解压炸弹导致大内存分配。

示例：

	data, err := wire.Compress(body)
	plain, err := wire.Decompress(data, maxMessageSize)
*/

package wire

import (
	"bytes"
	stdbzip2 "compress/bzip2"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/dsnet/compress/bzip2"
)

// Compress 把 p 压缩为 Ice 1.0 消息体压缩格式。
//
// 参数：
//   - p：未压缩的消息体。
//
// 返回值：
//   - int32 原始长度 + bzip2 数据；
//   - 压缩失败时返回 error。
//
// 示例：
//
//	compressed, err := wire.Compress(body)
func Compress(p []byte) ([]byte, error) {
	if len(p) > 1<<30 {
		return nil, fmt.Errorf("wire: message too large to compress: %d bytes", len(p))
	}

	var buf bytes.Buffer
	var head [4]byte
	binary.LittleEndian.PutUint32(head[:], uint32(len(p)))
	buf.Write(head[:])

	w, err := bzip2.NewWriter(&buf, &bzip2.WriterConfig{Level: bzip2.DefaultCompression})
	if err != nil {
		return nil, fmt.Errorf("wire: create bzip2 writer: %w", err)
	}
	if _, err := w.Write(p); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("wire: bzip2 write: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("wire: bzip2 close: %w", err)
	}
	return buf.Bytes(), nil
}

// Decompress 解压 Ice 1.0 消息体压缩格式。
//
// 参数：
//   - b：int32 原始长度 + bzip2 数据；
//   - maxSize：允许的最大解压长度（字节），<=0 表示不限制。
//
// 返回值：
//   - 解压后的消息体；
//   - 长度非法、超出上限或 bzip2 数据损坏时返回 error。
//
// 示例：
//
//	plain, err := wire.Decompress(compressed, 4<<20)
func Decompress(b []byte, maxSize int) ([]byte, error) {
	if len(b) < 4 {
		return nil, fmt.Errorf("wire: compressed body too short: %d", len(b))
	}
	rawSize := int32(binary.LittleEndian.Uint32(b[:4]))
	if rawSize < 0 {
		return nil, fmt.Errorf("wire: negative uncompressed size: %d", rawSize)
	}
	size := int(rawSize)
	if maxSize > 0 && size > maxSize {
		return nil, fmt.Errorf("wire: uncompressed size %d exceeds limit %d", size, maxSize)
	}

	out := make([]byte, size)
	if size == 0 {
		return out, nil
	}
	r := stdbzip2.NewReader(bytes.NewReader(b[4:]))
	if _, err := io.ReadFull(r, out); err != nil {
		return nil, fmt.Errorf("wire: bzip2 read: %w", err)
	}
	return out, nil
}
