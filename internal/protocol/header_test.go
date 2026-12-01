/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description Ice 协议头读写测试
--------------------------------
覆盖：
  - 14 字节头往返；
  - 错误 magic；
  - messageSize 小于头长度；
  - 不支持的协议版本；
  - 接受编码次版本 1.1（ValidateConnection 可能携带对端默认版本）。
*/

package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// TestHeaderRoundTrip 验证消息头往返一致。
func TestHeaderRoundTrip(t *testing.T) {
	h := Header{
		ProtocolMajor: 1,
		ProtocolMinor: 0,
		EncodingMajor: 1,
		EncodingMinor: 0,
		MessageType:   MsgRequest,
		Compression:   CompressionNone,
		MessageSize:   HeaderSize,
	}

	got, err := ReadHeader(bytes.NewReader(h.AppendTo(nil)))
	if err != nil {
		t.Fatalf("ReadHeader: %v", err)
	}
	if got != h {
		t.Fatalf("header = %+v, want %+v", got, h)
	}
}

// TestHeaderRejectsBadMagic 验证错误 magic 被拒绝。
func TestHeaderRejectsBadMagic(t *testing.T) {
	buf := Header{
		ProtocolMajor: 1,
		EncodingMajor: 1,
		MessageSize:   HeaderSize,
	}.AppendTo(nil)
	buf[0] = 0

	if _, err := ReadHeader(bytes.NewReader(buf)); !errors.Is(err, ErrBadMagic) {
		t.Fatalf("err = %v, want ErrBadMagic", err)
	}
}

// TestHeaderRejectsBadSize 验证过小的 messageSize 被拒绝。
func TestHeaderRejectsBadSize(t *testing.T) {
	buf := Header{
		ProtocolMajor: 1,
		EncodingMajor: 1,
		MessageSize:   HeaderSize,
	}.AppendTo(nil)
	binary.LittleEndian.PutUint32(buf[10:14], HeaderSize-1)

	if _, err := ReadHeader(bytes.NewReader(buf)); !errors.Is(err, ErrBadMessageSize) {
		t.Fatalf("err = %v, want ErrBadMessageSize", err)
	}
}

// TestHeaderRejectsUnsupportedProtocol 验证非 1.0 协议被拒绝。
func TestHeaderRejectsUnsupportedProtocol(t *testing.T) {
	buf := Header{
		ProtocolMajor: 2,
		EncodingMajor: 1,
		MessageSize:   HeaderSize,
	}.AppendTo(nil)

	if _, err := ReadHeader(bytes.NewReader(buf)); !errors.Is(err, ErrUnsupportedProtocol) {
		t.Fatalf("err = %v, want ErrUnsupportedProtocol", err)
	}
}

// TestHeaderAcceptsEncoding11 验证编码 1.1 的头合法。
//
// ValidateConnection 没有消息体，对端可能使用其默认编码 1.1；
// 客户端不能因此拒绝握手。
func TestHeaderAcceptsEncoding11(t *testing.T) {
	buf := Header{
		ProtocolMajor: 1,
		ProtocolMinor: 0,
		EncodingMajor: 1,
		EncodingMinor: 1,
		MessageType:   MsgValidateConnection,
		MessageSize:   HeaderSize,
	}.AppendTo(nil)

	if _, err := ReadHeader(bytes.NewReader(buf)); err != nil {
		t.Fatalf("ReadHeader: %v", err)
	}
}
