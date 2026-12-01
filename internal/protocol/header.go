/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description 实现 Ice Protocol 1.0 的 14 字节消息头读写
--------------------------------
消息头布局（全部小端）：

	magic[4] | protocolMajor | protocolMinor | encodingMajor |
	encodingMinor | messageType | compressionStatus | messageSize(int32)

messageSize 包含 14 字节头自身。
ValidateConnection 与 CloseConnection 只有头，没有消息体。
*/

package protocol

import (
	"encoding/binary"
	"fmt"
	"io"
)

// Header 是 Ice 协议消息头。
//
// 字段说明：
//   - ProtocolMajor/ProtocolMinor：协议版本，v1 固定 1.0；
//   - EncodingMajor/EncodingMinor：消息体编码版本；
//   - MessageType：请求/回复/校验/关闭；
//   - Compression：压缩状态 0/1/2；
//   - MessageSize：整条消息长度，含 14 字节头。
type Header struct {
	ProtocolMajor byte
	ProtocolMinor byte
	EncodingMajor byte
	EncodingMinor byte
	MessageType   byte
	Compression   byte
	MessageSize   int32
}

// ReadHeader 从 r 读取并校验一个 14 字节消息头。
//
// 校验规则：
//   - magic 必须是 IceP；
//   - messageSize 必须大于等于 14；
//   - 协议版本必须是 1.0；
//   - 编码主版本必须是 1（次版本允许 1.1，因为 Validate 头可能携带对端默认版本）。
//
// 示例：
//
//	h, err := protocol.ReadHeader(conn)
//	if err != nil {
//	    return err
//	}
//	body := make([]byte, h.MessageSize-protocol.HeaderSize)
func ReadHeader(r io.Reader) (Header, error) {
	var b [HeaderSize]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return Header{}, err
	}
	if b[0] != Magic0 || b[1] != Magic1 || b[2] != Magic2 || b[3] != Magic3 {
		return Header{}, ErrBadMagic
	}

	h := Header{
		ProtocolMajor: b[4],
		ProtocolMinor: b[5],
		EncodingMajor: b[6],
		EncodingMinor: b[7],
		MessageType:   b[8],
		Compression:   b[9],
		MessageSize:   int32(binary.LittleEndian.Uint32(b[10:14])),
	}

	if h.MessageSize < HeaderSize {
		return Header{}, ErrBadMessageSize
	}
	if h.ProtocolMajor != ProtocolMajor || h.ProtocolMinor != ProtocolMinor {
		return Header{}, fmt.Errorf(
			"%w: got %d.%d, want %d.%d",
			ErrUnsupportedProtocol,
			h.ProtocolMajor, h.ProtocolMinor,
			ProtocolMajor, ProtocolMinor,
		)
	}
	if h.EncodingMajor != EncodingMajor {
		return Header{}, fmt.Errorf(
			"%w: got %d.%d",
			ErrUnsupportedEncoding,
			h.EncodingMajor, h.EncodingMinor,
		)
	}
	return h, nil
}

// AppendTo 把消息头追加到 dst，并返回新的切片。
//
// 该方法是零分配友好的写法，连接层可在同一个缓冲中拼接头与消息体。
func (h Header) AppendTo(dst []byte) []byte {
	start := len(dst)
	dst = append(dst,
		Magic0, Magic1, Magic2, Magic3,
		h.ProtocolMajor, h.ProtocolMinor,
		h.EncodingMajor, h.EncodingMinor,
		h.MessageType, h.Compression,
		0, 0, 0, 0,
	)
	binary.LittleEndian.PutUint32(dst[start+10:start+14], uint32(h.MessageSize))
	return dst
}

// WriteTo 把消息头写入 w，满足 io.WriterTo 接口。
//
// 注意：w 可能是 net.Conn，单次 Write 不保证写满；
// 连接层应使用 AppendTo + writeAll，或自行处理短写。
func (h Header) WriteTo(w io.Writer) (int64, error) {
	b := h.AppendTo(nil)
	n, err := w.Write(b)
	return int64(n), err
}

// String 返回便于日志输出的描述。
func (h Header) String() string {
	return fmt.Sprintf(
		"ice-header{type=%d, proto=%d.%d, encoding=%d.%d, compression=%d, size=%d}",
		h.MessageType, h.ProtocolMajor, h.ProtocolMinor,
		h.EncodingMajor, h.EncodingMinor,
		h.Compression, h.MessageSize,
	)
}
