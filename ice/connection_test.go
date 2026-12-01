/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description 使用进程内假服务端验证 TCP 握手、ice_ping、ice_invoke 与错误映射
--------------------------------
假服务端只实现 M1 需要的最小子集：

  1. 接受连接后发送 ValidateConnection；
  2. 读取一个 Request；
  3. 按测试要求返回 Ok、ObjectNotExist 或不返回。

这样可以不依赖 Python/C++ 官方运行时，验证客户端协议实现与状态机。
*/

package ice_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/Geassgo/icego/ice"
	"github.com/Geassgo/icego/internal/protocol"
)

// fakeServer 是只接受一个连接的测试服务端。
type fakeServer struct {
	addr string
	ln   net.Listener
	done chan error
}

// startFakeServer 启动假服务端并返回句柄。
func startFakeServer(t *testing.T, handler func(net.Conn) error) *fakeServer {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	s := &fakeServer{
		addr: ln.Addr().String(),
		ln:   ln,
		done: make(chan error, 1),
	}

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			s.done <- err
			return
		}
		defer conn.Close()
		s.done <- handler(conn)
	}()

	t.Cleanup(func() {
		_ = ln.Close()
	})
	return s
}

// wait 等待服务端处理完成。
func (s *fakeServer) wait(t *testing.T) {
	t.Helper()
	select {
	case err := <-s.done:
		if err != nil {
			t.Fatalf("fake server: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("fake server did not finish")
	}
}

// proxyString 返回指向假服务端的 Proxy 字符串。
func (s *fakeServer) proxyString(name string) string {
	host, port, err := net.SplitHostPort(s.addr)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%s:tcp -h %s -p %s", name, host, port)
}

// requestInfo 是从请求体中提取的关键信息。
type requestInfo struct {
	id        int32
	name      string
	category  string
	facet     string
	operation string
	mode      byte
}

// readRequest 解析请求体，并把 Decoder 停在 params 载荷起点。
//
// 调用方需要自行读取 params 并调用 EndEncapsulation。
func readRequest(body []byte) (requestInfo, *ice.Decoder, error) {
	var info requestInfo

	d := ice.NewDecoder(body, ice.Encoding10)
	id, err := d.ReadInt()
	if err != nil {
		return info, nil, err
	}
	info.id = id
	if info.name, err = d.ReadString(); err != nil {
		return info, nil, err
	}
	if info.category, err = d.ReadString(); err != nil {
		return info, nil, err
	}
	facetN, err := d.ReadSequenceSize()
	if err != nil {
		return info, nil, err
	}
	if facetN > 0 {
		if info.facet, err = d.ReadString(); err != nil {
			return info, nil, err
		}
	}
	if info.operation, err = d.ReadString(); err != nil {
		return info, nil, err
	}
	info.mode, err = d.ReadByte()
	if err != nil {
		return info, nil, err
	}
	if _, err = d.ReadSize(); err != nil { // context 数量
		return info, nil, err
	}
	if _, err = d.StartEncapsulation(); err != nil {
		return info, nil, err
	}
	return info, d, nil
}

// writeMessage 发送一条协议消息。
func writeMessage(w io.Writer, msgType byte, body []byte) error {
	h := protocol.Header{
		ProtocolMajor: protocol.ProtocolMajor,
		ProtocolMinor: protocol.ProtocolMinor,
		EncodingMajor: protocol.EncodingMajor,
		EncodingMinor: protocol.EncodingMinor,
		MessageType:   msgType,
		Compression:   protocol.CompressionNone,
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

// readMessage 读取一条协议消息。
func readMessage(r io.Reader) (protocol.Header, []byte, error) {
	h, err := protocol.ReadHeader(r)
	if err != nil {
		return protocol.Header{}, nil, err
	}
	body := make([]byte, int(h.MessageSize)-protocol.HeaderSize)
	if _, err := io.ReadFull(r, body); err != nil {
		return protocol.Header{}, nil, err
	}
	return h, body, nil
}

// writeOkReply 发送一个成功回复，结果为空 Encapsulation。
func writeOkReply(w io.Writer, requestID int32) error {
	e := ice.NewEncoder(ice.Encoding10)
	_ = e.WriteInt(requestID)
	_ = e.WriteByte(protocol.ReplyOk)
	_ = e.StartEncapsulation(ice.Encoding10)
	_ = e.EndEncapsulation()
	return writeMessage(w, protocol.MsgReply, e.Bytes())
}

// TestIcePing 验证 ValidateConnection → Request → Ok Reply 全流程。
func TestIcePing(t *testing.T) {
	srv := startFakeServer(t, func(conn net.Conn) error {
		if err := writeMessage(conn, protocol.MsgValidateConnection, nil); err != nil {
			return err
		}
		h, body, err := readMessage(conn)
		if err != nil {
			return err
		}
		if h.MessageType != protocol.MsgRequest {
			return fmt.Errorf("message type = %d, want request", h.MessageType)
		}
		req, d, err := readRequest(body)
		if err != nil {
			return err
		}
		if err := d.EndEncapsulation(); err != nil {
			return err
		}
		if req.id == 0 {
			return fmt.Errorf("requestId = 0 for twoway call")
		}
		if req.operation != "ice_ping" {
			return fmt.Errorf("operation = %q", req.operation)
		}
		if req.name != "obj" || req.category != "" || req.facet != "" {
			return fmt.Errorf("request target = %+v", req)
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

// TestValidateConnectionBeforeRequest 验证客户端在 Validate 之前不发请求。
func TestValidateConnectionBeforeRequest(t *testing.T) {
	srv := startFakeServer(t, func(conn net.Conn) error {
		time.Sleep(60 * time.Millisecond)

		if err := conn.SetReadDeadline(time.Now().Add(25 * time.Millisecond)); err != nil {
			return err
		}
		var one [1]byte
		if _, err := conn.Read(one[:]); err == nil {
			return fmt.Errorf("client sent data before ValidateConnection")
		}
		_ = conn.SetReadDeadline(time.Time{})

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

// TestObjectNotExist 验证 ReplyStatus 2 映射为 ObjectNotExistException。
func TestObjectNotExist(t *testing.T) {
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

		e := ice.NewEncoder(ice.Encoding10)
		_ = e.WriteInt(req.id)
		_ = e.WriteByte(protocol.ReplyObjectNotExist)
		_ = e.WriteString(req.name)
		_ = e.WriteString(req.category)
		_ = e.WriteSize(0)
		_ = e.WriteString(req.operation)
		return writeMessage(conn, protocol.MsgReply, e.Bytes())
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

	err = p.IcePing(context.Background())
	var target *ice.ObjectNotExistException
	if !errors.As(err, &target) {
		t.Fatalf("err = %v, want ObjectNotExistException", err)
	}
	if target.ID.Name != "obj" || target.Operation != "ice_ping" {
		t.Fatalf("exception = %+v", target)
	}
	srv.wait(t)
}

// TestOneway 验证 oneway 请求 requestId 为 0 且不等待回复。
func TestOneway(t *testing.T) {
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
		if req.id != 0 {
			return fmt.Errorf("oneway requestId = %d, want 0", req.id)
		}
		if req.operation != "ice_ping" {
			return fmt.Errorf("operation = %q", req.operation)
		}
		return nil // 不回复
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
	if err := p.IceOneway().IcePing(context.Background()); err != nil {
		t.Fatalf("oneway IcePing: %v", err)
	}
	srv.wait(t)
}

// TestInvocationTimeout 验证调用超时映射。
func TestInvocationTimeout(t *testing.T) {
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
		time.Sleep(200 * time.Millisecond)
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

	err = p.IceTimeoutWith(30 * time.Millisecond).IcePing(context.Background())
	var target *ice.InvocationTimeoutException
	if !errors.As(err, &target) {
		t.Fatalf("err = %v, want InvocationTimeoutException", err)
	}
	srv.wait(t)
}

// TestIceInvoke 验证 ice_invoke 的参数与返回值编码。
func TestIceInvoke(t *testing.T) {
	var innerParams []byte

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
		if req.operation != "ice_invoke" {
			return fmt.Errorf("operation = %q, want ice_invoke", req.operation)
		}

		innerOp, err := d.ReadString()
		if err != nil {
			return err
		}
		if innerOp != "ice_id" {
			return fmt.Errorf("inner operation = %q", innerOp)
		}
		n, err := d.ReadSequenceSize()
		if err != nil {
			return err
		}
		innerParams, err = d.ReadRaw(n)
		if err != nil {
			return err
		}
		if err := d.EndEncapsulation(); err != nil {
			return err
		}

		out := []byte("reply")
		e := ice.NewEncoder(ice.Encoding10)
		_ = e.WriteInt(req.id)
		_ = e.WriteByte(protocol.ReplyOk)
		_ = e.StartEncapsulation(ice.Encoding10)
		_ = e.WriteSize(len(out))
		_ = e.WriteRaw(out)
		_ = e.WriteBool(true)
		_ = e.EndEncapsulation()
		return writeMessage(conn, protocol.MsgReply, e.Bytes())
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

	empty := ice.NewEncoder(ice.Encoding10)
	if err := empty.StartEncapsulation(ice.Encoding10); err != nil {
		t.Fatalf("StartEncapsulation: %v", err)
	}
	if err := empty.EndEncapsulation(); err != nil {
		t.Fatalf("EndEncapsulation: %v", err)
	}

	out, ok, err := p.IceInvoke(context.Background(), "ice_id", ice.ModeNormal, empty.Bytes())
	if err != nil {
		t.Fatalf("IceInvoke: %v", err)
	}
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if !bytes.Equal(out, []byte("reply")) {
		t.Fatalf("out = % X", out)
	}
	if !bytes.Equal(innerParams, empty.Bytes()) {
		t.Fatalf("inner params = % X, want % X", innerParams, empty.Bytes())
	}
	srv.wait(t)
}
