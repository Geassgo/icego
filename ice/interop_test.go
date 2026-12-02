/*
--------------------------------
@Create 2026/12/01 22:10
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 22:40
@Description 与官方 ZeroC Ice 服务端的互操作集成测试
--------------------------------
该测试默认跳过，只有设置 ICE_INTEROP_ADDR 时才运行，避免普通 go test 依赖外部服务端。

运行方式：

	$env:ICE_INTEROP_ADDR = "127.0.0.1:21000"
	go test ./ice -run TestInterop -v

服务端见 testdata/interop/server_py/server.py，或用 scripts/interop.ps1 一键启动。

覆盖内容：
  - TCP 建连并等待 ValidateConnection；
  - ice_ping / ice_isA / ice_id / ice_ids；
  - 按生成的调用形式（Proxy.Invoke）调用自定义操作：string、int、oneway；
  - ice_invoke 对 Blobject servant 的泛化调用与 Encapsulation 往返；
  - oneway 之后连接仍然可用（无脏回复、无连接关闭）；
  - 用户异常：单层 GreetError 与多级 FatalError 的 1.0 线格式；
  - class 对象图：Node 参数/返回值往返，含共享子对象引用；
  - Proxy 返回值：服务端返回自身 Proxy，客户端解码后仍可调用。
*/

package ice_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"

	"github.com/Geassgo/icego/ice"
)

// TestInterop 验证与官方 Ice 服务端的线级互通。
func TestInterop(t *testing.T) {
	addr := os.Getenv("ICE_INTEROP_ADDR")
	if addr == "" {
		t.Skip("ICE_INTEROP_ADDR not set; skipping interop test")
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("invalid ICE_INTEROP_ADDR %q: %v", addr, err)
	}

	comm, err := ice.NewCommunicator(ice.WithLogger(nil))
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	p, err := comm.StringToProxy("greeter:tcp -h " + host + " -p " + port)
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}

	if err := p.IcePing(ctx); err != nil {
		t.Fatalf("ice_ping: %v", err)
	}
	t.Log("ice_ping ok")

	ok, err := p.IceIsA(ctx, "::Demo::Greeter")
	if err != nil {
		t.Fatalf("ice_isA: %v", err)
	}
	if !ok {
		t.Fatal("ice_isA(::Demo::Greeter) = false")
	}
	t.Log("ice_isA ok")

	id, err := p.IceID(ctx)
	if err != nil {
		t.Fatalf("ice_id: %v", err)
	}
	if id != "::Demo::Greeter" {
		t.Fatalf("ice_id = %q, want ::Demo::Greeter", id)
	}
	t.Logf("ice_id ok: %s", id)

	ids, err := p.IceIDs(ctx)
	if err != nil {
		t.Fatalf("ice_ids: %v", err)
	}
	if !containsString(ids, "::Demo::Greeter") || !containsString(ids, "::Ice::Object") {
		t.Fatalf("ice_ids = %v", ids)
	}
	t.Logf("ice_ids ok: %v", ids)

	greeting, err := invokeGreet(ctx, p, "IceGo")
	if err != nil {
		t.Fatalf("greet: %v", err)
	}
	if greeting != "Hello, IceGo!" {
		t.Fatalf("greet = %q", greeting)
	}
	t.Logf("greet ok: %s", greeting)

	sum, err := invokeAdd(ctx, p, 19, 23)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if sum != 42 {
		t.Fatalf("add = %d, want 42", sum)
	}
	t.Logf("add ok: %d", sum)

	oneway := p.IceOneway()
	if err := oneway.Invoke(ctx, "notify", ice.ModeNormal,
		func(e *ice.Encoder) error {
			return e.WriteString("oneway from IceGo")
		}, nil); err != nil {
		t.Fatalf("oneway notify: %v", err)
	}
	t.Log("oneway notify ok")

	// oneway 之后必须仍可正常收发，确保没有脏回复或连接关闭。
	if err := p.IcePing(ctx); err != nil {
		t.Fatalf("ice_ping after oneway: %v", err)
	}
	t.Log("ice_ping after oneway ok")

	if err := testIceInvoke(ctx, comm, host, port); err != nil {
		t.Fatalf("ice_invoke: %v", err)
	}
	t.Log("ice_invoke on Blobject ok")
}

// invokeGreet 按生成的调用形式调用 Demo::Greeter::greet。
func invokeGreet(ctx context.Context, p ice.Proxy, name string) (string, error) {
	var result string
	err := p.Invoke(ctx, "greet", ice.ModeNormal,
		func(e *ice.Encoder) error {
			return e.WriteString(name)
		},
		func(d *ice.Decoder) error {
			var err error
			result, err = d.ReadString()
			return err
		})
	return result, err
}

// invokeAdd 按生成的调用形式调用 Demo::Greeter::add。
func invokeAdd(ctx context.Context, p ice.Proxy, a, b int32) (int32, error) {
	var result int32
	err := p.Invoke(ctx, "add", ice.ModeNormal,
		func(e *ice.Encoder) error {
			if err := e.WriteInt(a); err != nil {
				return err
			}
			return e.WriteInt(b)
		},
		func(d *ice.Decoder) error {
			var err error
			result, err = d.ReadInt()
			return err
		})
	return result, err
}

// testIceInvoke 验证 ice_invoke 对官方 Blobject servant 的调用。
func testIceInvoke(
	ctx context.Context,
	comm *ice.Communicator,
	host string,
	port string,
) error {
	blob, err := comm.StringToProxy("blob:tcp -h " + host + " -p " + port)
	if err != nil {
		return err
	}

	e := ice.NewEncoder(ice.Encoding10)
	if err := e.StartEncapsulation(ice.Encoding10); err != nil {
		return err
	}
	if err := e.EndEncapsulation(); err != nil {
		return err
	}

	out, ok, err := blob.IceInvoke(ctx, "echo", ice.ModeNormal, e.Bytes())
	if err != nil {
		return err
	}
	if !ok {
		return errOperationMissing("echo")
	}

	// 服务端返回的 outParams 应是一个 encoding 1.0 的空 Encapsulation。
	want := []byte{0x06, 0x00, 0x00, 0x00, 0x01, 0x00}
	if !bytes.Equal(out, want) {
		return errOperationMissing("unexpected out params")
	}
	return nil
}

// demoNodeTypeID 是互操作 Slice 中 Demo::Node 的类型 ID。
const demoNodeTypeID = "::Demo::Node"

// interopNode 是 Demo::Node 的最小 Value 实现，仅用于互操作测试。
type interopNode struct {
	// Name 对应 Slice 字段 name。
	Name string
	// Left 对应 Slice 字段 left。
	Left ice.Value
	// Right 对应 Slice 字段 right。
	Right ice.Value
}

// IceTypeID 返回 Slice 类型 ID。
func (n *interopNode) IceTypeID() string { return demoNodeTypeID }

// IceMarshalSlices 按 Ice 1.0 写入 Node 的 slice。
func (n *interopNode) IceMarshalSlices(e *ice.Encoder) error {
	if err := e.WriteBool(false); err != nil {
		return err
	}
	if err := e.StartSlice(demoNodeTypeID); err != nil {
		return err
	}
	if err := e.WriteString(n.Name); err != nil {
		return err
	}
	if err := e.WriteClass(n.Left); err != nil {
		return err
	}
	if err := e.WriteClass(n.Right); err != nil {
		return err
	}
	return e.EndSlice()
}

// IceBase 返回类型 ID 对应的嵌入基类值。
func (n *interopNode) IceBase(typeID string) ice.Value {
	if typeID == demoNodeTypeID {
		return n
	}
	return nil
}

// interopGreetError 是 Demo::GreetError 的测试实现。
type interopGreetError struct {
	ice.UserExceptionBase
	// Reason 对应 Slice 字段 reason。
	Reason string
}

// Error 实现 error 接口。
func (e *interopGreetError) Error() string { return "Demo.GreetError: " + e.Reason }

// IceTypeID 返回 Slice 类型 ID。
func (e *interopGreetError) IceTypeID() string { return "::Demo::GreetError" }

// IceBase 返回类型 ID 对应的嵌入基类异常。
func (e *interopGreetError) IceBase(typeID string) ice.UserException {
	if typeID == "::Demo::GreetError" {
		return e
	}
	return nil
}

// interopFatalError 是 Demo::FatalError 的测试实现（继承 GreetError）。
type interopFatalError struct {
	interopGreetError
	// Code 对应 Slice 字段 code。
	Code int32
}

// IceTypeID 返回 Slice 类型 ID。
func (e *interopFatalError) IceTypeID() string { return "::Demo::FatalError" }

// IceBase 返回类型 ID 对应的嵌入基类异常。
func (e *interopFatalError) IceBase(typeID string) ice.UserException {
	if typeID == "::Demo::FatalError" {
		return e
	}
	return e.interopGreetError.IceBase(typeID)
}

// registerInteropTypes 注册互操作测试使用的 class 与异常元数据。
func registerInteropTypes(comm *ice.Communicator) {
	comm.RegisterClass(ice.ClassMeta{
		TypeID: demoNodeTypeID,
		New:    func() ice.Value { return &interopNode{} },
		ReadFields: func(v ice.Value, d *ice.Decoder) error {
			n := v.(*interopNode)
			var err error
			if n.Name, err = d.ReadString(); err != nil {
				return err
			}
			if err = d.ReadClass(&n.Left, demoNodeTypeID); err != nil {
				return err
			}
			return d.ReadClass(&n.Right, demoNodeTypeID)
		},
	})
	comm.RegisterException(ice.ExceptionMeta{
		TypeID: "::Demo::GreetError",
		New:    func() ice.UserException { return &interopGreetError{} },
		ReadFields: func(v ice.UserException, d *ice.Decoder) error {
			e := v.(*interopGreetError)
			var err error
			e.Reason, err = d.ReadString()
			return err
		},
	})
	comm.RegisterException(ice.ExceptionMeta{
		TypeID:     "::Demo::FatalError",
		BaseTypeID: "::Demo::GreetError",
		New:        func() ice.UserException { return &interopFatalError{} },
		ReadFields: func(v ice.UserException, d *ice.Decoder) error {
			e := v.(*interopFatalError)
			var err error
			e.Code, err = d.ReadInt()
			return err
		},
	})
}

// TestInteropClassExceptionProxy 验证 class、用户异常与 Proxy 返回值的线级互通。
func TestInteropClassExceptionProxy(t *testing.T) {
	addr := os.Getenv("ICE_INTEROP_ADDR")
	if addr == "" {
		t.Skip("ICE_INTEROP_ADDR not set; skipping interop test")
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("invalid ICE_INTEROP_ADDR %q: %v", addr, err)
	}

	comm, err := ice.NewCommunicator(ice.WithLogger(nil))
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()
	registerInteropTypes(comm)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	p, err := comm.StringToProxy("greeter:tcp -h " + host + " -p " + port)
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}

	// 单层用户异常。
	err = p.Invoke(ctx, "fail", ice.ModeNormal, func(e *ice.Encoder) error {
		return e.WriteString("single")
	}, nil)
	var greetErr *interopGreetError
	if !errors.As(err, &greetErr) {
		t.Fatalf("fail returned %v, want *interopGreetError", err)
	}
	if greetErr.Reason != "single" {
		t.Fatalf("GreetError.Reason = %q, want %q", greetErr.Reason, "single")
	}
	t.Logf("single-level user exception ok: %s", greetErr)

	// 多级用户异常：FatalError extends GreetError。
	err = p.Invoke(ctx, "fatal", ice.ModeNormal, func(e *ice.Encoder) error {
		if err := e.WriteString("multi"); err != nil {
			return err
		}
		return e.WriteInt(7)
	}, nil)
	var fatalErr *interopFatalError
	if !errors.As(err, &fatalErr) {
		t.Fatalf("fatal returned %v, want *interopFatalError", err)
	}
	if fatalErr.Code != 7 || fatalErr.Reason != "multi" {
		t.Fatalf("FatalError = {Code:%d Reason:%q}, want {7 multi}", fatalErr.Code, fatalErr.Reason)
	}
	t.Logf("multi-level user exception ok: %s", fatalErr)

	// class 对象图往返：root 的左右子节点是同一个实例，验证重复引用。
	child := &interopNode{Name: "child"}
	root := &interopNode{Name: "root", Left: child, Right: child}
	var got ice.Value
	err = p.Invoke(ctx, "echoNode", ice.ModeNormal,
		func(e *ice.Encoder) error { return e.WriteClass(root) },
		func(d *ice.Decoder) error { return d.ReadClass(&got, demoNodeTypeID) })
	if err != nil {
		t.Fatalf("echoNode: %v", err)
	}
	node, ok := got.(*interopNode)
	if !ok {
		t.Fatalf("echoNode returned %T, want *interopNode", got)
	}
	if node.Name != "root" {
		t.Fatalf("root.Name = %q, want root", node.Name)
	}
	left, ok := node.Left.(*interopNode)
	if !ok || left.Name != "child" {
		t.Fatalf("root.Left = %#v, want child", node.Left)
	}
	if node.Left != node.Right {
		t.Fatalf("shared child reference was not preserved: left=%p right=%p", node.Left, node.Right)
	}
	t.Logf("class object graph ok: root -> %s (shared)", left.Name)

	// Proxy 返回值：服务端返回自身，客户端解码后仍能调用。
	var self ice.Proxy
	err = p.Invoke(ctx, "self", ice.ModeNormal, nil, func(d *ice.Decoder) error {
		var derr error
		self, derr = d.ReadProxy()
		return derr
	})
	if err != nil {
		t.Fatalf("self: %v", err)
	}
	if self.IceIdentity().Name != "greeter" {
		t.Fatalf("self identity = %+v, want greeter", self.IceIdentity())
	}
	if err := self.IcePing(ctx); err != nil {
		t.Fatalf("ping returned proxy: %v", err)
	}
	t.Logf("proxy return ok: %s", self.IceToString())
}

// containsString 判断字符串切片是否包含目标值。
func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

// errOperationMissing 表示 ice_invoke 返回 ok=false 或结果不符合预期。
type errOperationMissing string

// Error 实现 error。
func (e errOperationMissing) Error() string {
	return "ice: operation not found or unexpected result: " + string(e)
}
