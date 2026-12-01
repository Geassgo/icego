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
  - oneway 之后连接仍然可用（无脏回复、无连接关闭）。
*/

package ice_test

import (
	"bytes"
	"context"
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
