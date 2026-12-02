/*
--------------------------------
@Create 2026/12/02 18:35
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 18:35
@Description Slice class 对象图与 Proxy 值编解码测试
--------------------------------
覆盖 M3 验收点：

  - 共享引用与环的对象图往返；
  - 前向/后向引用通过 patch 表回填；
  - 未知派生类型切片到已知基类；
  - Proxy 作为参数/返回值往返（含 facet、mode、endpoint、adapter ID）。

测试使用手写 Value 实现，不依赖 slice2go 生成的代码。
*/

package ice

import (
	"testing"
	"time"
)

// testNodeData 是测试用根 class 实现。
type testNodeData struct {
	// Name 节点名。
	Name string
	// Next 下一个节点，可为 nil。
	Next Value
}

// IceTypeID 返回根 class 类型 ID。
func (n *testNodeData) IceTypeID() string { return "::Test::Node" }

// IceMarshalSlices 写入根 class 的 slice。
func (n *testNodeData) IceMarshalSlices(e *Encoder) error {
	if err := e.WriteBool(false); err != nil {
		return err
	}
	if err := e.StartSlice(n.IceTypeID()); err != nil {
		return err
	}
	if err := e.WriteString(n.Name); err != nil {
		return err
	}
	if err := e.WriteClass(n.Next); err != nil {
		return err
	}
	return e.EndSlice()
}

// IceBase 返回对应类型 ID 的嵌入基类值。
func (n *testNodeData) IceBase(typeID string) Value {
	if typeID == n.IceTypeID() {
		return n
	}
	return nil
}

// testWeightedData 是测试用派生 class 实现。
type testWeightedData struct {
	// testNodeData 嵌入根 class 字段与方法。
	testNodeData
	// Weight 派生字段。
	Weight int32
}

// IceTypeID 返回派生 class 类型 ID。
func (n *testWeightedData) IceTypeID() string { return "::Test::Weighted" }

// IceMarshalSlices 写入派生 slice 后继续写入基类 slice。
func (n *testWeightedData) IceMarshalSlices(e *Encoder) error {
	if err := e.WriteBool(false); err != nil {
		return err
	}
	if err := e.StartSlice(n.IceTypeID()); err != nil {
		return err
	}
	if err := e.WriteInt(n.Weight); err != nil {
		return err
	}
	if err := e.EndSlice(); err != nil {
		return err
	}
	return n.testNodeData.IceMarshalSlices(e)
}

// IceBase 返回对应类型 ID 的嵌入基类值。
func (n *testWeightedData) IceBase(typeID string) Value {
	if typeID == n.IceTypeID() {
		return n
	}
	return n.testNodeData.IceBase(typeID)
}

// newTestCommunicator 创建注册了测试 class 元数据的 Communicator。
//
// 参数 withDerived 为 false 时只注册基类，用于验证未知派生切片。
func newTestCommunicator(t *testing.T, withDerived bool) *Communicator {
	t.Helper()
	comm, err := NewCommunicator(WithLogger(nil))
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	comm.RegisterClass(ClassMeta{
		TypeID: "::Test::Node",
		New:    func() Value { return &testNodeData{} },
		ReadFields: func(v Value, d *Decoder) error {
			n := v.(*testNodeData)
			name, err := d.ReadString()
			if err != nil {
				return err
			}
			n.Name = name
			return d.ReadClass(&n.Next, "::Test::Node")
		},
		BaseTypeID: "",
	})
	if withDerived {
		comm.RegisterClass(ClassMeta{
			TypeID: "::Test::Weighted",
			New:    func() Value { return &testWeightedData{} },
			ReadFields: func(v Value, d *Decoder) error {
				n := v.(*testWeightedData)
				weight, err := d.ReadInt()
				if err != nil {
					return err
				}
				n.Weight = weight
				return nil
			},
			BaseTypeID: "::Test::Node",
		})
	}
	return comm
}

// encodeClasses 把若干 class 引用写入一个 Encapsulation。
func encodeClasses(t *testing.T, values ...Value) []byte {
	t.Helper()
	e := NewEncoder(Encoding10)
	if err := e.StartEncapsulation(Encoding10); err != nil {
		t.Fatalf("StartEncapsulation: %v", err)
	}
	for _, v := range values {
		if err := e.WriteClass(v); err != nil {
			t.Fatalf("WriteClass: %v", err)
		}
	}
	if err := e.EndEncapsulation(); err != nil {
		t.Fatalf("EndEncapsulation: %v", err)
	}
	return e.Bytes()
}

// TestClassGraphRoundTrip 验证共享引用与环能原样恢复。
func TestClassGraphRoundTrip(t *testing.T) {
	comm := newTestCommunicator(t, true)
	defer comm.Destroy()

	a := &testNodeData{Name: "a"}
	b := &testNodeData{Name: "b"}
	a.Next = b
	b.Next = a

	buf := encodeClasses(t, a, b, a)

	d := NewDecoder(buf, Encoding10)
	d.SetCommunicator(comm)
	if _, err := d.StartEncapsulation(); err != nil {
		t.Fatalf("StartEncapsulation: %v", err)
	}
	var v1, v2, v3 Value
	if err := d.ReadClass(&v1, "::Test::Node"); err != nil {
		t.Fatalf("ReadClass v1: %v", err)
	}
	if err := d.ReadClass(&v2, "::Test::Node"); err != nil {
		t.Fatalf("ReadClass v2: %v", err)
	}
	if err := d.ReadClass(&v3, "::Test::Node"); err != nil {
		t.Fatalf("ReadClass v3: %v", err)
	}
	if err := d.EndEncapsulation(); err != nil {
		t.Fatalf("EndEncapsulation: %v", err)
	}

	n1, ok := v1.(*testNodeData)
	if !ok {
		t.Fatalf("v1 type = %T, want *testNodeData", v1)
	}
	n2, ok := v2.(*testNodeData)
	if !ok {
		t.Fatalf("v2 type = %T, want *testNodeData", v2)
	}
	if v1 != v3 {
		t.Fatal("v1 and v3 should reference the same instance")
	}
	if n1 == n2 {
		t.Fatal("v1 and v2 should be different instances")
	}
	if n1.Name != "a" || n2.Name != "b" {
		t.Fatalf("names = %q, %q", n1.Name, n2.Name)
	}
	if n1.Next != Value(n2) {
		t.Fatal("n1.Next should reference n2")
	}
	if n2.Next != Value(n1) {
		t.Fatal("n2.Next should reference n1 (cycle)")
	}
}

// TestClassNullReference 验证空引用编码为 0 并解码为 nil。
func TestClassNullReference(t *testing.T) {
	comm := newTestCommunicator(t, true)
	defer comm.Destroy()

	buf := encodeClasses(t, nil)

	d := NewDecoder(buf, Encoding10)
	d.SetCommunicator(comm)
	if _, err := d.StartEncapsulation(); err != nil {
		t.Fatalf("StartEncapsulation: %v", err)
	}
	var v Value
	if err := d.ReadClass(&v, "::Test::Node"); err != nil {
		t.Fatalf("ReadClass: %v", err)
	}
	if err := d.EndEncapsulation(); err != nil {
		t.Fatalf("EndEncapsulation: %v", err)
	}
	if v != nil {
		t.Fatalf("v = %T, want nil", v)
	}
}

// TestUnknownDerivedSlicedToBase 验证未知派生类型切片到已知基类。
func TestUnknownDerivedSlicedToBase(t *testing.T) {
	comm := newTestCommunicator(t, false)
	defer comm.Destroy()

	root := &testWeightedData{Weight: 7}
	root.Name = "w"

	buf := encodeClasses(t, root)

	d := NewDecoder(buf, Encoding10)
	d.SetCommunicator(comm)
	if _, err := d.StartEncapsulation(); err != nil {
		t.Fatalf("StartEncapsulation: %v", err)
	}
	var v Value
	if err := d.ReadClass(&v, "::Test::Node"); err != nil {
		t.Fatalf("ReadClass: %v", err)
	}
	if err := d.EndEncapsulation(); err != nil {
		t.Fatalf("EndEncapsulation: %v", err)
	}

	if _, ok := v.(*testWeightedData); ok {
		t.Fatal("unknown derived type should be sliced")
	}
	n, ok := v.(*testNodeData)
	if !ok {
		t.Fatalf("v type = %T, want *testNodeData", v)
	}
	if n.Name != "w" {
		t.Fatalf("Name = %q, want w", n.Name)
	}
	if n.Next != nil {
		t.Fatalf("Next = %T, want nil", n.Next)
	}
}

// TestProxyValueRoundTrip 验证 Proxy 作为参数/返回值往返。
func TestProxyValueRoundTrip(t *testing.T) {
	want := Proxy{
		identity: Identity{Name: "greeter", Category: "demo"},
		facet:    "facet",
		mode:     ProxyOneway,
		secure:   true,
		endpoints: []Endpoint{{
			Transport: "tcp",
			Host:      "127.0.0.1",
			Port:      10000,
			Timeout:   2 * time.Second,
			Compress:  true,
		}},
		encoding: Encoding10,
	}

	e := NewEncoder(Encoding10)
	if err := e.StartEncapsulation(Encoding10); err != nil {
		t.Fatalf("StartEncapsulation: %v", err)
	}
	if err := e.WriteProxy(want); err != nil {
		t.Fatalf("WriteProxy: %v", err)
	}
	if err := e.EndEncapsulation(); err != nil {
		t.Fatalf("EndEncapsulation: %v", err)
	}

	d := NewDecoder(e.Bytes(), Encoding10)
	if _, err := d.StartEncapsulation(); err != nil {
		t.Fatalf("StartEncapsulation: %v", err)
	}
	got, err := d.ReadProxy()
	if err != nil {
		t.Fatalf("ReadProxy: %v", err)
	}
	if err := d.EndEncapsulation(); err != nil {
		t.Fatalf("EndEncapsulation: %v", err)
	}

	if got.identity != want.identity || got.facet != want.facet {
		t.Fatalf("identity/facet = %+v/%q", got.identity, got.facet)
	}
	if got.mode != want.mode || got.secure != want.secure {
		t.Fatalf("mode/secure = %d/%v", got.mode, got.secure)
	}
	if len(got.endpoints) != 1 {
		t.Fatalf("endpoints = %d, want 1", len(got.endpoints))
	}
	ep := got.endpoints[0]
	if ep.Transport != "tcp" || ep.Host != "127.0.0.1" || ep.Port != 10000 {
		t.Fatalf("endpoint = %+v", ep)
	}
	if ep.Timeout != 2*time.Second || !ep.Compress {
		t.Fatalf("endpoint timeout/compress = %v/%v", ep.Timeout, ep.Compress)
	}
}

// TestProxyAdapterRoundTrip 验证间接 Proxy（adapter ID）与空 Proxy 往返。
func TestProxyAdapterRoundTrip(t *testing.T) {
	cases := []Proxy{
		{identity: Identity{Name: "greeter"}, adapterID: "Adapter", encoding: Encoding10},
		{},
	}
	for _, want := range cases {
		e := NewEncoder(Encoding10)
		if err := e.StartEncapsulation(Encoding10); err != nil {
			t.Fatalf("StartEncapsulation: %v", err)
		}
		if err := e.WriteProxy(want); err != nil {
			t.Fatalf("WriteProxy: %v", err)
		}
		if err := e.EndEncapsulation(); err != nil {
			t.Fatalf("EndEncapsulation: %v", err)
		}

		d := NewDecoder(e.Bytes(), Encoding10)
		if _, err := d.StartEncapsulation(); err != nil {
			t.Fatalf("StartEncapsulation: %v", err)
		}
		got, err := d.ReadProxy()
		if err != nil {
			t.Fatalf("ReadProxy: %v", err)
		}
		if err := d.EndEncapsulation(); err != nil {
			t.Fatalf("EndEncapsulation: %v", err)
		}
		if got.identity != want.identity || got.adapterID != want.adapterID {
			t.Fatalf("got identity/adapter = %+v/%q, want %+v/%q",
				got.identity, got.adapterID, want.identity, want.adapterID)
		}
	}
}
