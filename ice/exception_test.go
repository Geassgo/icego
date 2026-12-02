/*
--------------------------------
@Create 2026/12/02 21:05
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 21:05
@Description 用户异常 1.0 线格式端到端测试
--------------------------------
使用规范 golden 字节向量（exception_derived_10.hex）作为服务端回复载荷，
验证 decodeUserException 按 derived → base 逐层 slice 解码：

	bool usesClasses
	(typeID, int32 字节数, 字段) * N

同时验证未注册类型返回 UnknownUserException。
*/

package ice_test

import (
	"context"
	"errors"
	"math"
	"net"
	"testing"

	"github.com/Geassgo/icego/ice"
	"github.com/Geassgo/icego/internal/protocol"
)

// testBaseException 对应 golden 中的 ::Base。
type testBaseException struct {
	ice.UserExceptionBase
	// BaseInt 对应 baseInt 字段。
	BaseInt int32
	// BaseString 对应 baseString 字段。
	BaseString string
}

// Error 实现 error。
func (e *testBaseException) Error() string { return "::Base" }

// IceTypeID 返回类型 ID。
func (e *testBaseException) IceTypeID() string { return "::Base" }

// IceBase 返回对应类型 ID 的嵌入基类异常。
func (e *testBaseException) IceBase(typeID string) ice.UserException {
	if typeID == "::Base" {
		return e
	}
	return nil
}

// testDerivedException 对应 golden 中的 ::Derived。
type testDerivedException struct {
	testBaseException
	// Flag 对应 derivedBool 字段。
	Flag bool
	// Text 对应 derivedString 字段。
	Text string
	// Value 对应 derivedDouble 字段。
	Value float64
}

// Error 实现 error。
func (e *testDerivedException) Error() string { return "::Derived" }

// IceTypeID 返回类型 ID。
func (e *testDerivedException) IceTypeID() string { return "::Derived" }

// IceBase 返回对应类型 ID 的嵌入基类异常。
func (e *testDerivedException) IceBase(typeID string) ice.UserException {
	if typeID == "::Derived" {
		return e
	}
	return e.testBaseException.IceBase(typeID)
}

// registerExceptionMetas 注册 golden 对应的异常元数据。
//
// withDerived 为 false 时只注册基类，用于验证未知类型。
func registerExceptionMetas(c *ice.Communicator, withDerived bool) {
	c.RegisterException(ice.ExceptionMeta{
		TypeID: "::Base",
		New:    func() ice.UserException { return &testBaseException{} },
		ReadFields: func(v ice.UserException, d *ice.Decoder) error {
			e := v.(*testBaseException)
			var err error
			if e.BaseInt, err = d.ReadInt(); err != nil {
				return err
			}
			e.BaseString, err = d.ReadString()
			return err
		},
		BaseTypeID: "",
	})
	if !withDerived {
		return
	}
	c.RegisterException(ice.ExceptionMeta{
		TypeID: "::Derived",
		New:    func() ice.UserException { return &testDerivedException{} },
		ReadFields: func(v ice.UserException, d *ice.Decoder) error {
			e := v.(*testDerivedException)
			var err error
			if e.Flag, err = d.ReadBool(); err != nil {
				return err
			}
			if e.Text, err = d.ReadString(); err != nil {
				return err
			}
			e.Value, err = d.ReadDouble()
			return err
		},
		BaseTypeID: "::Base",
	})
}

// writeUserExceptionReply 发送一个 UserException 回复。
func writeUserExceptionReply(conn net.Conn, requestID int32, payload []byte) error {
	e := ice.NewEncoder(ice.Encoding10)
	_ = e.WriteInt(requestID)
	_ = e.WriteByte(protocol.ReplyUserException)
	_ = e.StartEncapsulation(ice.Encoding10)
	_ = e.WriteRaw(payload)
	_ = e.EndEncapsulation()
	return writeMessage(conn, protocol.MsgReply, e.Bytes())
}

// TestDecodeMultiLevelUserException 用规范字节验证多级用户异常解码。
func TestDecodeMultiLevelUserException(t *testing.T) {
	golden := loadGoldenHex(t, "exception_derived_10.hex")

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
		return writeUserExceptionReply(conn, req.id, golden)
	})

	comm, err := ice.NewCommunicator(ice.WithProperty("Ice.ConnectTimeout", "2000"))
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()
	registerExceptionMetas(comm, true)

	p, err := comm.StringToProxy(srv.proxyString("obj"))
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	err = p.Invoke(context.Background(), "fail", ice.ModeNormal, nil, nil)

	var target *testDerivedException
	if !errors.As(err, &target) {
		t.Fatalf("err = %T: %v, want *testDerivedException", err, err)
	}
	if !target.Flag || target.Text != "World!" || math.Abs(target.Value-3.14) > 1e-9 {
		t.Fatalf("derived fields = %v/%q/%v", target.Flag, target.Text, target.Value)
	}
	if target.BaseInt != 99 || target.BaseString != "Hello" {
		t.Fatalf("base fields = %d/%q", target.BaseInt, target.BaseString)
	}
	srv.wait(t)
}

// TestDecodeUnknownUserExceptionType 验证未注册类型返回 UnknownUserException。
func TestDecodeUnknownUserExceptionType(t *testing.T) {
	golden := loadGoldenHex(t, "exception_derived_10.hex")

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
		return writeUserExceptionReply(conn, req.id, golden)
	})

	comm, err := ice.NewCommunicator(ice.WithProperty("Ice.ConnectTimeout", "2000"))
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()
	registerExceptionMetas(comm, false)

	p, err := comm.StringToProxy(srv.proxyString("obj"))
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	err = p.Invoke(context.Background(), "fail", ice.ModeNormal, nil, nil)

	var target *ice.UnknownUserException
	if !errors.As(err, &target) {
		t.Fatalf("err = %T: %v, want UnknownUserException", err, err)
	}
	if target.Reason != "::Derived" {
		t.Fatalf("Reason = %q, want ::Derived", target.Reason)
	}
	srv.wait(t)
}
