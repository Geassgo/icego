/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description 定义 Ice Protocol 1.0 的消息类型、回复状态与常量
--------------------------------
本文件只包含协议常量与版本号，不依赖 ice 运行时，避免包循环依赖。

主要常量：
  - 14 字节消息头与 IceP magic；
  - Request/BatchRequest/Reply/ValidateConnection/CloseConnection；
  - ReplyStatus 0..11；
  - 压缩状态 0/1/2。
*/

package protocol

import "errors"

// HeaderSize 是 Ice 协议消息头固定长度。
const HeaderSize = 14

// IceP magic 的四个字节：'I'、'c'、'e'、'P'。
const (
	Magic0 byte = 0x49 // 'I'
	Magic1 byte = 0x63 // 'c'
	Magic2 byte = 0x65 // 'e'
	Magic3 byte = 0x50 // 'P'
)

// Ice Protocol 版本。v1 只支持 1.0。
const (
	ProtocolMajor byte = 1
	ProtocolMinor byte = 0
)

// Ice Encoding 版本。v1 只支持 1.0。
const (
	EncodingMajor byte = 1
	EncodingMinor byte = 0
)

// 消息类型。
const (
	// MsgRequest 是客户端发往服务端的请求。
	MsgRequest byte = 0
	// MsgBatchRequest 是批量 oneway 请求。
	MsgBatchRequest byte = 1
	// MsgReply 是服务端返回的回复。
	MsgReply byte = 2
	// MsgValidateConnection 用于握手与心跳。
	MsgValidateConnection byte = 3
	// MsgCloseConnection 用于优雅关闭连接。
	MsgCloseConnection byte = 4
)

// 压缩状态。
const (
	// CompressionNone 表示消息体未压缩，且不希望收到压缩回复。
	CompressionNone byte = 0
	// CompressionAccept 表示消息体未压缩，但接受压缩回复。
	CompressionAccept byte = 1
	// CompressionCompressed 表示消息体已压缩。
	CompressionCompressed byte = 2
)

// 回复状态。
const (
	// ReplyOk 表示调用成功，payload 是结果 Encapsulation。
	ReplyOk byte = 0
	// ReplyUserException 表示用户异常，payload 是异常 Encapsulation。
	ReplyUserException byte = 1
	// ReplyObjectNotExist 表示对象不存在。
	ReplyObjectNotExist byte = 2
	// ReplyFacetNotExist 表示 facet 不存在。
	ReplyFacetNotExist byte = 3
	// ReplyOperationNotExist 表示操作不存在。
	ReplyOperationNotExist byte = 4
	// ReplyUnknownLocalException 表示服务端抛出未知本地异常。
	ReplyUnknownLocalException byte = 5
	// ReplyUnknownUserException 表示服务端抛出未知用户异常。
	ReplyUnknownUserException byte = 6
	// ReplyUnknownException 表示服务端抛出其他未知异常。
	ReplyUnknownException byte = 7
	// ReplyInvalidData 表示请求数据无法解码。
	ReplyInvalidData byte = 8
	// ReplyUnauthorized 表示调用未授权（3.4 不产生）。
	ReplyUnauthorized byte = 9
	// ReplyNotSupported 表示服务端不支持该特性。
	ReplyNotSupported byte = 10
)

// 协议解析错误。
var (
	// ErrBadMagic 表示消息头 magic 不是 IceP。
	ErrBadMagic = errors.New("protocol: bad magic number")
	// ErrBadMessageSize 表示 messageSize 小于头长度。
	ErrBadMessageSize = errors.New("protocol: invalid message size")
	// ErrUnsupportedProtocol 表示协议版本不是 1.0。
	ErrUnsupportedProtocol = errors.New("protocol: unsupported protocol version")
	// ErrUnsupportedEncoding 表示编码主版本不是 1。
	ErrUnsupportedEncoding = errors.New("protocol: unsupported encoding version")
)
