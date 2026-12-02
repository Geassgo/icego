/*
--------------------------------
@Create 2026/12/02 20:00
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 20:00
@Description 调用超时、上下文取消、迟到 Reply 与超限消息测试
--------------------------------
覆盖 M4 验收：

  - InvocationTimeout 后迟到 Reply 被丢弃，连接可继续使用；
  - context 取消返回 ctx.Err()；
  - 服务端声明超过 MessageSizeMax 的消息触发 ProtocolException。
*/

package ice_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/Geassgo/icego/ice"
	"github.com/Geassgo/icego/internal/protocol"
)

// TestLateReplyDiscarded 验证超时后的迟到 Reply 不会串到下一次调用。
func TestLateReplyDiscarded(t *testing.T) {
	srv := startFakeServer(t, func(conn net.Conn) error {
		if err := writeMessage(conn, protocol.MsgValidateConnection, nil); err != nil {
			return err
		}

		_, body, err := readMessage(conn)
		if err != nil {
			return err
		}
		first, d, err := readRequest(body)
		if err != nil {
			return err
		}
		if err := d.EndEncapsulation(); err != nil {
			return err
		}

		time.Sleep(120 * time.Millisecond)
		if err := writeOkReply(conn, first.id); err != nil {
			return err
		}

		_, body, err = readMessage(conn)
		if err != nil {
			return err
		}
		second, d, err := readRequest(body)
		if err != nil {
			return err
		}
		if err := d.EndEncapsulation(); err != nil {
			return err
		}
		return writeOkReply(conn, second.id)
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

	ctx := context.Background()
	err = p.IceTimeoutWith(30 * time.Millisecond).IcePing(ctx)
	var timeout *ice.InvocationTimeoutException
	if !errors.As(err, &timeout) {
		t.Fatalf("err = %v, want InvocationTimeoutException", err)
	}

	// 等迟到回复到达并被丢弃。
	time.Sleep(150 * time.Millisecond)
	if err := p.IcePing(ctx); err != nil {
		t.Fatalf("IcePing after late reply: %v", err)
	}
	srv.wait(t)
}

// TestContextCancel 验证 context 取消返回 ctx.Err()。
func TestContextCancel(t *testing.T) {
	srv := startFakeServer(t, func(conn net.Conn) error {
		if err := writeMessage(conn, protocol.MsgValidateConnection, nil); err != nil {
			return err
		}
		_, body, err := readMessage(conn)
		if err != nil {
			return err
		}
		if _, d, err := readRequest(body); err == nil {
			_ = d.EndEncapsulation()
		}
		time.Sleep(120 * time.Millisecond)
		return nil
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

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	err = p.IcePing(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	srv.wait(t)
}

// TestOversizeMessage 验证服务端超限消息被拒绝。
func TestOversizeMessage(t *testing.T) {
	srv := startFakeServer(t, func(conn net.Conn) error {
		if err := writeMessage(conn, protocol.MsgValidateConnection, nil); err != nil {
			return err
		}
		_, body, err := readMessage(conn)
		if err != nil {
			return err
		}
		if _, d, err := readRequest(body); err == nil {
			_ = d.EndEncapsulation()
		}

		// 只发送一个声明超大长度的头，不发送消息体。
		h := protocol.Header{
			ProtocolMajor: protocol.ProtocolMajor,
			ProtocolMinor: protocol.ProtocolMinor,
			EncodingMajor: protocol.EncodingMajor,
			EncodingMinor: protocol.EncodingMinor,
			MessageType:   protocol.MsgReply,
			Compression:   protocol.CompressionNone,
			MessageSize:   2 << 20,
		}
		buf := h.AppendTo(nil)
		for len(buf) > 0 {
			n, err := conn.Write(buf)
			if err != nil {
				return err
			}
			buf = buf[n:]
		}
		return nil
	})

	comm, err := ice.NewCommunicator(
		ice.WithProperty("Ice.ConnectTimeout", "2000"),
		ice.WithProperty("Ice.MessageSizeMax", "64"),
	)
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	p, err := comm.StringToProxy(srv.proxyString("obj"))
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	err = p.IcePing(context.Background())
	var target *ice.ProtocolException
	if !errors.As(err, &target) {
		t.Fatalf("err = %v, want ProtocolException", err)
	}
	srv.wait(t)
}
