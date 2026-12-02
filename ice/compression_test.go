/*
--------------------------------
@Create 2026/12/02 19:25
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 19:25
@Description 压缩请求/回复的线级测试
--------------------------------
覆盖 M4 压缩验收：

  - Proxy 带 -z 且超过阈值时请求体压缩（状态 2）；
  - 客户端能解压服务端压缩回复（状态 2）；
  - 未带 -z 时请求体不压缩，但声明可接收压缩（状态 1）。
*/

package ice_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"testing"

	"github.com/Geassgo/icego/ice"
	"github.com/Geassgo/icego/internal/protocol"
	"github.com/Geassgo/icego/internal/wire"
)

// writeRawMessage 发送一条可指定压缩状态的消息。
func writeRawMessage(w io.Writer, msgType, compression byte, body []byte) error {
	h := protocol.Header{
		ProtocolMajor: protocol.ProtocolMajor,
		ProtocolMinor: protocol.ProtocolMinor,
		EncodingMajor: protocol.EncodingMajor,
		EncodingMinor: protocol.EncodingMinor,
		MessageType:   msgType,
		Compression:   compression,
		MessageSize:   int32(protocol.HeaderSize + len(body)),
	}
	buf := h.AppendTo(nil)
	buf = append(buf, body...)
	for len(buf) > 0 {
		n, err := w.Write(buf)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		buf = buf[n:]
	}
	return nil
}

// TestCompressedRequestAndReply 验证请求压缩与回复解压。
func TestCompressedRequestAndReply(t *testing.T) {
	const message = "compressed payload from IceGo"

	srv := startFakeServer(t, func(conn net.Conn) error {
		if err := writeMessage(conn, protocol.MsgValidateConnection, nil); err != nil {
			return err
		}
		h, body, err := readMessage(conn)
		if err != nil {
			return err
		}
		if h.Compression != protocol.CompressionCompressed {
			return fmt.Errorf("request compression = %d, want %d", h.Compression, protocol.CompressionCompressed)
		}
		plain, err := wire.Decompress(body, 1<<20)
		if err != nil {
			return err
		}
		req, d, err := readRequest(plain)
		if err != nil {
			return err
		}
		if err := d.EndEncapsulation(); err != nil {
			return err
		}

		e := ice.NewEncoder(ice.Encoding10)
		_ = e.WriteInt(req.id)
		_ = e.WriteByte(protocol.ReplyOk)
		_ = e.StartEncapsulation(ice.Encoding10)
		_ = e.WriteString(message)
		_ = e.EndEncapsulation()

		compressed, err := wire.Compress(e.Bytes())
		if err != nil {
			return err
		}
		return writeRawMessage(conn, protocol.MsgReply, protocol.CompressionCompressed, compressed)
	})

	comm, err := ice.NewCommunicator(
		ice.WithProperty("Ice.ConnectTimeout", "2000"),
		ice.WithProperty("Ice.Compress.Threshold", "1"),
	)
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	p, err := comm.StringToProxy(srv.proxyString("obj") + " -z")
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}

	var got string
	err = p.Invoke(context.Background(), "echo", ice.ModeNormal,
		func(e *ice.Encoder) error { return e.WriteString(message) },
		func(d *ice.Decoder) error {
			var err error
			got, err = d.ReadString()
			return err
		},
	)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if got != message {
		t.Fatalf("reply = %q", got)
	}
	srv.wait(t)
}

// TestUncompressedRequestHeader 验证未启用压缩时状态为 1（接受压缩回复）。
func TestUncompressedRequestHeader(t *testing.T) {
	srv := startFakeServer(t, func(conn net.Conn) error {
		if err := writeMessage(conn, protocol.MsgValidateConnection, nil); err != nil {
			return err
		}
		h, body, err := readMessage(conn)
		if err != nil {
			return err
		}
		if h.Compression != protocol.CompressionAccept {
			return fmt.Errorf("request compression = %d, want %d", h.Compression, protocol.CompressionAccept)
		}
		req, d, err := readRequest(body)
		if err != nil {
			return err
		}
		if err := d.EndEncapsulation(); err != nil {
			return err
		}
		return writeOkReply(conn, req.id)
	})

	comm, err := ice.NewCommunicator(ice.WithProperty("Ice.ConnectTimeout", "2000"))
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	p, err := comm.StringToProxy(srv.proxyString("obj"))
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	if err := p.IcePing(context.Background()); err != nil {
		t.Fatalf("IcePing: %v", err)
	}
	srv.wait(t)
}
