/*
--------------------------------
@Create 2026/12/02 19:50
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 19:50
@Description 大消息与并发调用稳定性测试
--------------------------------
覆盖 M4 验收中的：

  - 约 1 MB 消息往返；
  - 单连接上的并发 twoway 调用（requestId 复用与回复分发）。
*/

package ice_test

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Geassgo/icego/ice"
	"github.com/Geassgo/icego/internal/protocol"
)

// TestLargeMessage 验证 1 MB 参数往返。
func TestLargeMessage(t *testing.T) {
	payload := strings.Repeat("x", 1<<20)

	srv := startFakeServer(t, func(conn net.Conn) error {
		if err := writeMessage(conn, protocol.MsgValidateConnection, nil); err != nil {
			return err
		}
		_, body, err := readMessage(conn)
		if err != nil {
			return err
		}
		req, d, err := readRequest(body)
		if err != nil {
			return err
		}
		got, err := d.ReadString()
		if err != nil {
			return err
		}
		if len(got) != len(payload) {
			return fmt.Errorf("payload length = %d, want %d", len(got), len(payload))
		}
		if err := d.EndEncapsulation(); err != nil {
			return err
		}
		return writeOkReply(conn, req.id)
	})

	comm, err := ice.NewCommunicator(
		ice.WithProperty("Ice.ConnectTimeout", "3000"),
		ice.WithProperty("Ice.MessageSizeMax", "2048"),
	)
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	p, err := comm.StringToProxy(srv.proxyString("obj"))
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	err = p.Invoke(context.Background(), "echo", ice.ModeNormal,
		func(e *ice.Encoder) error { return e.WriteString(payload) },
		nil,
	)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	srv.wait(t)
}

// TestConcurrentInvocations 验证单连接上的并发调用。
func TestConcurrentInvocations(t *testing.T) {
	srv := startFakeServer(t, func(conn net.Conn) error {
		if err := writeMessage(conn, protocol.MsgValidateConnection, nil); err != nil {
			return err
		}
		for {
			h, body, err := readMessage(conn)
			if err != nil {
				return nil
			}
			switch h.MessageType {
			case protocol.MsgRequest:
				req, d, err := readRequest(body)
				if err != nil {
					return err
				}
				if err := d.EndEncapsulation(); err != nil {
					return err
				}
				if err := writeOkReply(conn, req.id); err != nil {
					return err
				}
			case protocol.MsgCloseConnection:
				return nil
			default:
				return fmt.Errorf("unexpected message type %d", h.MessageType)
			}
		}
	})

	comm, err := ice.NewCommunicator(ice.WithProperty("Ice.ConnectTimeout", "3000"))
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	p, err := comm.StringToProxy(srv.proxyString("obj"))
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}

	const workers = 1000
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := p.IcePing(ctx); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent IcePing: %v", err)
	}

	if err := comm.Destroy(); err != nil {
		t.Fatalf("Destroy: %v", err)
	}
	srv.wait(t)
}
