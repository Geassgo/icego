/*
--------------------------------
@Create 2026/12/02 16:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 16:40
@Description 用户异常注册与解码测试
--------------------------------
验证 M2 验收点：服务端返回的用户异常能映射为生成的具体异常类型。

流程：
  - 注册 ExceptionMeta；
  - 手工构造 ReplyUserException 的 encapsulation；
  - 调用 Proxy.decodeUserException；
  - 用 errors.As 匹配具体类型并检查字段。
*/

package ice

import (
	"errors"
	"testing"
)

// testGreetError 是测试用的用户异常。
type testGreetError struct {
	UserExceptionBase
	Reason string
}

func (e *testGreetError) Error() string     { return "Demo.GreetError: " + e.Reason }
func (e *testGreetError) IceTypeID() string { return "::Demo::GreetError" }

// TestDecodeRegisteredUserException 校验已注册异常被解码为具体类型。
func TestDecodeRegisteredUserException(t *testing.T) {
	comm, err := NewCommunicator()
	if err != nil {
		t.Fatal(err)
	}
	comm.RegisterException(ExceptionMeta{
		TypeID: "::Demo::GreetError",
		New:    func() UserException { return &testGreetError{} },
		ReadFields: func(v UserException, d *Decoder) error {
			e := v.(*testGreetError)
			var err error
			e.Reason, err = d.ReadString()
			return err
		},
	})

	enc := NewEncoder(Encoding10)
	if err := enc.StartEncapsulation(Encoding10); err != nil {
		t.Fatal(err)
	}
	if err := enc.WriteBool(false); err != nil {
		t.Fatal(err)
	}
	if err := enc.StartSlice("::Demo::GreetError"); err != nil {
		t.Fatal(err)
	}
	if err := enc.WriteString("boom"); err != nil {
		t.Fatal(err)
	}
	if err := enc.EndSlice(); err != nil {
		t.Fatal(err)
	}
	if err := enc.EndEncapsulation(); err != nil {
		t.Fatal(err)
	}

	p := Proxy{comm: comm, encoding: Encoding10}
	err = p.decodeUserException(enc.Bytes())

	var target *testGreetError
	if !errors.As(err, &target) {
		t.Fatalf("expected *testGreetError, got %T: %v", err, err)
	}
	if target.Reason != "boom" {
		t.Fatalf("Reason = %q, want boom", target.Reason)
	}
}

// TestDecodeUnknownUserException 校验未注册异常返回 UnknownUserException。
func TestDecodeUnknownUserException(t *testing.T) {
	comm, err := NewCommunicator()
	if err != nil {
		t.Fatal(err)
	}

	enc := NewEncoder(Encoding10)
	if err := enc.StartEncapsulation(Encoding10); err != nil {
		t.Fatal(err)
	}
	if err := enc.WriteBool(false); err != nil {
		t.Fatal(err)
	}
	if err := enc.StartSlice("::Demo::Other"); err != nil {
		t.Fatal(err)
	}
	if err := enc.EndSlice(); err != nil {
		t.Fatal(err)
	}
	if err := enc.EndEncapsulation(); err != nil {
		t.Fatal(err)
	}

	p := Proxy{comm: comm, encoding: Encoding10}
	err = p.decodeUserException(enc.Bytes())

	var unknown *UnknownUserException
	if !errors.As(err, &unknown) {
		t.Fatalf("expected UnknownUserException, got %T: %v", err, err)
	}
	if unknown.Reason != "::Demo::Other" {
		t.Fatalf("Reason = %q", unknown.Reason)
	}
}
