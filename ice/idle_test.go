/*
--------------------------------
@Create 2026/12/02 19:35
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 19:35
@Description 连接空闲超时关闭测试
--------------------------------
验证 Ice.IdleTimeout 在没有 pending 请求时关闭连接，
且关闭后对端能观察到 EOF（连接缓存同步清理）。
*/

package ice_test

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/Geassgo/icego/ice"
	"github.com/Geassgo/icego/internal/protocol"
)

// TestIdleTimeoutClosesConnection 验证空闲超时会关闭连接。
func TestIdleTimeoutClosesConnection(t *testing.T) {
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
		if err := d.EndEncapsulation(); err != nil {
			return err
		}
		if err := writeOkReply(conn, req.id); err != nil {
			return err
		}

		// 等待客户端因空闲而关闭连接。
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		var one [1]byte
		if _, err := conn.Read(one[:]); err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return fmt.Errorf("connection was not closed by idle timeout")
			}
			return nil
		}
		return fmt.Errorf("unexpected data instead of connection close")
	})

	comm, err := ice.NewCommunicator(
		ice.WithProperty("Ice.ConnectTimeout", "2000"),
		ice.WithProperty("Ice.IdleTimeout", "100"),
	)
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
