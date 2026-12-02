/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description endpoint 与字符串化 Proxy 解析测试
--------------------------------
覆盖：
  - 单个 endpoint 的默认值与选项；
  - 多 endpoint 分隔；
  - IPv6 地址不被误切分；
  - category/name、facet、adapter ID；
  - -e 1.1 被拒绝。
*/

package ice_test

import (
	"context"
	"testing"
	"time"

	"github.com/Geassgo/icego/ice"
)

// TestParseEndpointOptions 验证 endpoint 选项解析。
func TestParseEndpointOptions(t *testing.T) {
	ep, err := ice.ParseEndpoint("tcp -h 127.0.0.1 -p 12345 -t 1500 -z")
	if err != nil {
		t.Fatalf("ParseEndpoint: %v", err)
	}
	if ep.Transport != "tcp" || ep.Host != "127.0.0.1" || ep.Port != 12345 {
		t.Fatalf("endpoint = %+v", ep)
	}
	if ep.Timeout != 1500*time.Millisecond {
		t.Fatalf("timeout = %v", ep.Timeout)
	}
	if !ep.Compress {
		t.Fatal("compress = false, want true")
	}
}

// TestParseEndpointDefaults 验证 host/port 默认值。
func TestParseEndpointDefaults(t *testing.T) {
	ep, err := ice.ParseEndpoint("tcp")
	if err != nil {
		t.Fatalf("ParseEndpoint: %v", err)
	}
	if ep.Host != "localhost" || ep.Port != 10000 {
		t.Fatalf("endpoint = %+v", ep)
	}
}

// TestParseEndpointList 验证多 endpoint 与 IPv6。
func TestParseEndpointList(t *testing.T) {
	eps, err := ice.ParseEndpointList(
		"tcp -h 127.0.0.1 -p 10000:tcp -h 127.0.0.2 -p 10001",
	)
	if err != nil {
		t.Fatalf("ParseEndpointList: %v", err)
	}
	if len(eps) != 2 {
		t.Fatalf("len = %d, want 2", len(eps))
	}
	if eps[0].Port != 10000 || eps[1].Port != 10001 {
		t.Fatalf("ports = %d, %d", eps[0].Port, eps[1].Port)
	}

	ipv6, err := ice.ParseEndpoint("tcp -h ::1 -p 10000")
	if err != nil {
		t.Fatalf("IPv6 ParseEndpoint: %v", err)
	}
	if ipv6.Host != "::1" {
		t.Fatalf("IPv6 host = %q", ipv6.Host)
	}
}

// TestStringToProxy 验证 category/name、facet 与 timeout。
func TestStringToProxy(t *testing.T) {
	comm, err := ice.NewCommunicator(ice.WithLogger(nil))
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	p, err := comm.StringToProxy("demo/greeter -f facet -t 2500:tcp -h 127.0.0.1 -p 10000")
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	id := p.IceIdentity()
	if id.Name != "greeter" || id.Category != "demo" {
		t.Fatalf("identity = %+v", id)
	}
	if p.IceFacet() != "facet" {
		t.Fatalf("facet = %q", p.IceFacet())
	}
	if p.IceTimeout() != 2500*time.Millisecond {
		t.Fatalf("timeout = %v", p.IceTimeout())
	}
	if p.IceEncoding() != ice.Encoding10 {
		t.Fatalf("encoding = %s", p.IceEncoding())
	}
}

// TestStringToProxyDefaultEndpoint 验证 Ice.Default.Host/Port/Protocol 生效。
func TestStringToProxyDefaultEndpoint(t *testing.T) {
	comm, err := ice.NewCommunicator(
		ice.WithLogger(nil),
		ice.WithProperty("Ice.Default.Host", "10.0.0.1"),
		ice.WithProperty("Ice.Default.Port", "12345"),
		ice.WithProperty("Ice.Default.Protocol", "ssl"),
	)
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	p, err := comm.StringToProxy("greeter:-p 4321")
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	if got := p.IceToString(); got != "greeter:ssl -h 10.0.0.1 -p 4321" {
		t.Fatalf("proxy = %q", got)
	}

	p2, err := comm.StringToProxy("greeter:tcp")
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	if got := p2.IceToString(); got != "greeter:tcp -h 10.0.0.1 -p 12345" {
		t.Fatalf("proxy = %q", got)
	}
}

// TestStringToProxyAdapter 验证间接代理解析。
func TestStringToProxyAdapter(t *testing.T) {
	comm, err := ice.NewCommunicator(ice.WithLogger(nil))
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	p, err := comm.StringToProxy("greeter@Adapter")
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	if p.IceAdapterID() != "Adapter" {
		t.Fatalf("adapter = %q", p.IceAdapterID())
	}

	if err := p.IcePing(context.Background()); err == nil {
		t.Fatal("expected NoEndpointException")
	}
}

// TestStringToProxyEncoding11Rejected 验证 v1 拒绝 encoding 1.1。
func TestStringToProxyEncoding11Rejected(t *testing.T) {
	comm, err := ice.NewCommunicator(ice.WithLogger(nil))
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	if _, err := comm.StringToProxy("greeter -e 1.1:tcp -h 127.0.0.1 -p 10000"); err == nil {
		t.Fatal("expected error for encoding 1.1")
	}
}
