/*
--------------------------------
@Create 2026/12/02 16:20
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 16:20
@Description slice2go 代码生成测试
--------------------------------
覆盖：
  - greeter.ice / types.ice 的生成结果关键片段；
  - 生成源码必须通过 go/format 语法检查；
  - 生成代码放入临时 Go module 后 go build 通过（验证不依赖 internal/*）。
*/

package gen

import (
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Geassgo/icego/internal/diag"
	"github.com/Geassgo/icego/internal/slice"
)

// buildIR 读取 .ice 文件并执行 parse → sema → IR。
func buildIR(t *testing.T, path string) *slice.IR {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	p := slice.NewParser(filepath.Base(path), src)
	ast := p.Parse()
	if p.Diag().HasErrors() {
		t.Fatalf("parse %s: %s", path, p.Diag())
	}
	sema := slice.NewSemanticAnalyzer(p.Diag())
	sema.Check(ast)
	if p.Diag().HasErrors() {
		t.Fatalf("sema %s: %s", path, p.Diag())
	}
	return slice.BuildIR(ast.Module, sema)
}

// generate 生成并格式化代码。
func generate(t *testing.T, icePath string) (string, *diag.Set) {
	t.Helper()
	ir := buildIR(t, icePath)
	d := diag.NewSet()
	data, err := Generate(ir, Options{
		SourceFile: filepath.Base(icePath),
		Package:    PackageName(ir.Modules[0].Name),
		Diag:       d,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	formatted, err := format.Source(data)
	if err != nil {
		t.Fatalf("generated source is not valid Go: %v\n%s", err, data)
	}
	return string(formatted), d
}

// TestGenerateGreeter 校验 greeter.ice 的关键生成片段。
func TestGenerateGreeter(t *testing.T) {
	code, d := generate(t, "../../testdata/slice/greeter.ice")
	if d.HasErrors() {
		t.Fatalf("gen diagnostics: %s", d)
	}
	wants := []string{
		"package demo",
		"PointTypeID",
		"type Point struct",
		"func (v *Point) IceMarshal(e *ice.Encoder) error",
		"func (v *Point) IceUnmarshal(d *ice.Decoder) error",
		"type Color int32",
		"ColorRed",
		"ColorGreen",
		"type GreetError struct",
		"ice.UserExceptionBase",
		"func (e *GreetError) IceTypeID() string",
		"type GreeterPrx struct",
		"func NewGreeterPrx(p ice.Proxy) *GreeterPrx",
		"func (p *GreeterPrx) Greet(ctx context.Context, name string) (string, error)",
		"func (p *GreeterPrx) Ping(ctx context.Context) error",
		"func CheckGreeterPrx(ctx context.Context, p ice.Proxy) (*GreeterPrx, bool, error)",
		"func RegisterTypes(c *ice.Communicator)",
	}
	for _, w := range wants {
		if !strings.Contains(code, w) {
			t.Fatalf("generated code missing %q\n----\n%s", w, code)
		}
	}
}

// TestGenerateTypes 校验 types.ice 的 sequence/dictionary/out 参数生成。
func TestGenerateTypes(t *testing.T) {
	code, d := generate(t, "../../testdata/slice/types.ice")
	if d.HasErrors() {
		t.Fatalf("gen diagnostics: %s", d)
	}
	wants := []string{
		"package typesdemo",
		"type IntSeq []int32",
		"type StringIntMap map[string]int32",
		"type Status int32",
		"StatusInactive",
		"type Timeout struct",
		"RetryCount int32",
		"type StorePrx struct",
		"func (p *StorePrx) Put(ctx context.Context, key string, value Point) error",
		"func (p *StorePrx) Get(ctx context.Context, key string) (Point, error)",
		"type SplitResult struct",
		"Left IntSeq",
		"func (p *StorePrx) Split(ctx context.Context, input IntSeq) (*SplitResult, error)",
		"ice.ModeIdempotent",
	}
	for _, w := range wants {
		if !strings.Contains(code, w) {
			t.Fatalf("generated code missing %q\n----\n%s", w, code)
		}
	}
}

// TestGenerateTree 校验 tree.ice 的 class 对象图与 Proxy 参数生成。
func TestGenerateTree(t *testing.T) {
	code, d := generate(t, "../../testdata/slice/tree.ice")
	if d.HasErrors() {
		t.Fatalf("gen diagnostics: %s", d)
	}
	wants := []string{
		"package tree",
		"type Node interface",
		"ice.Value",
		"GetLeft() Node",
		"type NodeData struct",
		"func NewNode() *NodeData",
		"func (v *NodeData) IceMarshalSlices(e *ice.Encoder) error",
		"func (v *NodeData) IceBase(typeID string) ice.Value",
		"e.WriteClass(v.Left)",
		"d.ReadClass(&obj.Left, NodeTypeID)",
		"d.ReadClass(&ret, NodeTypeID)",
		"type WeightedNode interface",
		"type WeightedNodeData struct",
		"NodeData",
		"func NewWeightedNode() *WeightedNodeData",
		"v.NodeData.IceMarshalSlices(e)",
		"v.NodeData.IceBase(typeID)",
		"type WalkerPrx struct",
		"func (p *WalkerPrx) SetPeer(ctx context.Context, peer ice.Proxy) error",
		"func (p *WalkerPrx) Peer(ctx context.Context) (ice.Proxy, error)",
		"e.WriteProxy(peer)",
		"d.ReadProxy()",
		"c.RegisterClass(ice.ClassMeta{",
		"BaseTypeID: NodeTypeID",
	}
	for _, w := range wants {
		if !strings.Contains(code, w) {
			t.Fatalf("generated code missing %q\n----\n%s", w, code)
		}
	}
}

// TestGenerateIceSubset 校验官方 Ice.ice 子集的生成结果可格式化。
//
// 该子集覆盖 abstract class、local class/interface、Proxy 类型后缀 `*`。
func TestGenerateIceSubset(t *testing.T) {
	code, d := generate(t, "../../testdata/slice/ice_subset.ice")
	if d.HasErrors() {
		t.Fatalf("gen diagnostics: %s", d)
	}
	wants := []string{
		"package ice",
		"type ByteSeq []byte",
		"type Context map[string]string",
		"type LocalException struct",
		"type UnknownLocalException struct",
		"type LoggerPrx struct",
		"type CommunicatorPrx struct",
		"type ObjectPrx struct",
		"type RouterPrx struct",
		"func (p *RouterPrx) GetClientProxy(ctx context.Context) (ice.Proxy, error)",
	}
	for _, w := range wants {
		if !strings.Contains(code, w) {
			t.Fatalf("generated code missing %q\n----\n%s", w, code)
		}
	}
}

// TestGenerateExceptionUsesClasses 验证异常含 class 字段时 usesClasses=true。
func TestGenerateExceptionUsesClasses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "exc.ice")
	src := []byte(`module E {
    class Node { int id; };
    exception WithNode { Node node; };
    interface S { void f() throws WithNode; };
};`)
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}

	code, d := generate(t, path)
	if d.HasErrors() {
		t.Fatalf("gen diagnostics: %s", d)
	}
	if !strings.Contains(code, "e.WriteBool(true)") {
		t.Fatalf("exception with class field must set usesClasses=true\n----\n%s", code)
	}
}

// TestGeneratedCodeCompiles 在临时 module 中编译生成代码，确认不导入 internal/*。
func TestGeneratedCodeCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping go build in short mode")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	gomod := "module gencheck\n\ngo 1.22\n\nrequire github.com/Geassgo/icego v0.0.0\n\nreplace github.com/Geassgo/icego => " + filepath.ToSlash(root) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}
	// 复制父模块的 go.sum，保证 replace 后的传递依赖可解析。
	if sum, err := os.ReadFile(filepath.Join(root, "go.sum")); err == nil {
		if err := os.WriteFile(filepath.Join(dir, "go.sum"), sum, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cases := map[string]string{
		"demo":      "../../testdata/slice/greeter.ice",
		"typesdemo": "../../testdata/slice/types.ice",
		"tree":      "../../testdata/slice/tree.ice",
		"icesubset": "../../testdata/slice/ice_subset.ice",
	}
	for pkg, icePath := range cases {
		code, d := generate(t, icePath)
		if d.HasErrors() {
			t.Fatalf("gen diagnostics for %s: %s", pkg, d)
		}
		if strings.Contains(code, "internal/") {
			t.Fatalf("generated code imports internal package: %s", code)
		}
		sub := filepath.Join(dir, pkg)
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, "gen.go"), []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cmd := exec.Command("go", "build", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build generated code: %v\n%s", err, out)
	}
}
