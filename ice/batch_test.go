/*
--------------------------------
@Create 2026/12/02 19:45
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 19:45
@Description batch oneway 请求聚合测试
--------------------------------
验证 3 次 batch oneway 调用在 flush 时合并为一条 BatchRequest：

	int32 请求数量
	若干个不含 requestId 的请求体
*/

package ice_test

import (
	"context"
	"fmt"
	"net"
	"testing"

	"github.com/Geassgo/icego/ice"
	"github.com/Geassgo/icego/internal/protocol"
)

// readBatchEntry 读取一条不含 requestId 的批请求条目。
func readBatchEntry(d *ice.Decoder) error {
	if _, err := d.ReadString(); err != nil { // identity name
		return err
	}
	if _, err := d.ReadString(); err != nil { // identity category
		return err
	}
	facets, err := d.ReadSequenceSize()
	if err != nil {
		return err
	}
	for i := 0; i < facets; i++ {
		if _, err := d.ReadString(); err != nil {
			return err
		}
	}
	if _, err := d.ReadString(); err != nil { // operation
		return err
	}
	if _, err := d.ReadByte(); err != nil { // operation mode
		return err
	}
	contexts, err := d.ReadSequenceSize()
	if err != nil {
		return err
	}
	for i := 0; i < contexts; i++ {
		if _, err := d.ReadString(); err != nil {
			return err
		}
		if _, err := d.ReadString(); err != nil {
			return err
		}
	}
	if _, err := d.StartEncapsulation(); err != nil {
		return err
	}
	return d.EndEncapsulation()
}

// TestBatchRequest 验证 3 条 batch oneway 合并为一条 BatchRequest。
func TestBatchRequest(t *testing.T) {
	srv := startFakeServer(t, func(conn net.Conn) error {
		if err := writeMessage(conn, protocol.MsgValidateConnection, nil); err != nil {
			return err
		}
		h, body, err := readMessage(conn)
		if err != nil {
			return err
		}
		if h.MessageType != protocol.MsgBatchRequest {
			return fmt.Errorf("message type = %d, want batch request", h.MessageType)
		}

		d := ice.NewDecoder(body, ice.Encoding10)
		count, err := d.ReadInt()
		if err != nil {
			return err
		}
		if count != 3 {
			return fmt.Errorf("batch count = %d, want 3", count)
		}
		for i := int32(0); i < count; i++ {
			if err := readBatchEntry(d); err != nil {
				return fmt.Errorf("batch entry %d: %w", i, err)
			}
		}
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
	batch := p.IceBatchOneway()
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if err := batch.IcePing(ctx); err != nil {
			t.Fatalf("batch IcePing %d: %v", i, err)
		}
	}
	if err := batch.IceFlushBatchRequests(ctx); err != nil {
		t.Fatalf("IceFlushBatchRequests: %v", err)
	}
	srv.wait(t)
}
