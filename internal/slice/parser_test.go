/*
--------------------------------
@Create 2026/12/02 11:50
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 11:50
@Description Slice 3.4 解析器端到端测试
--------------------------------
使用 testdata/slice/*.ice 样例文件，运行 lexer → parser → sema → IR 全流程，
验证关键节点是否被正确创建、元数据是否正确解析。
*/

package slice

import (
	"os"
	"testing"

	"github.com/Geassgo/icego/internal/diag"
)

// TestParseTestdemo 解析 testdata/slice/testdemo.ice 并验证结构。
func TestParseTestdemo(t *testing.T) {
	src, err := os.ReadFile("../../testdata/slice/testdemo.ice")
	if err != nil {
		t.Fatal(err)
	}

	p := NewParser("testdemo.ice", src)
	ast := p.Parse()

	if p.Diag().HasErrors() {
		t.Fatalf("parse errors: %s", p.Diag())
	}

	if ast.Module == nil {
		t.Fatal("expected module")
	}
	if ast.Module.Name != "TestDemo" {
		t.Fatalf("module name = %q", ast.Module.Name)
	}

	counts := map[string]int{}
	for _, def := range ast.Module.Definitions {
		switch def.(type) {
		case *Enum:
			counts["enum"]++
		case *Struct:
			counts["struct"]++
		case *Exception:
			counts["exception"]++
		case *Interface:
			counts["interface"]++
		case *Const:
			counts["const"]++
		case *Class:
			counts["class"]++
		}
	}
	want := map[string]int{"enum": 1, "struct": 2, "exception": 2, "interface": 1, "const": 1, "class": 1}
	for k, w := range want {
		if counts[k] != w {
			t.Fatalf("%s: got %d want %d", k, counts[k], w)
		}
	}

	// 验证 Greeter 接口细节
	iface := findInterface(ast.Module, "Greeter")
	if iface == nil {
		t.Fatal("Greeter not found")
	}
	if len(iface.Operations) != 4 {
		t.Fatalf("Greeter ops = %d want 4", len(iface.Operations))
	}

	// 验证 Point struct
	st := findStruct(ast.Module, "Point")
	if st == nil {
		t.Fatal("Point not found")
	}
	if len(st.Fields) != 2 {
		t.Fatalf("Point fields = %d want 2", len(st.Fields))
	}

	// 验证 Color enum 有 3 个项
	en := findEnum(ast.Module, "Color")
	if en == nil {
		t.Fatal("Color not found")
	}
	if len(en.Items) != 3 {
		t.Fatalf("Color items = %d want 3", len(en.Items))
	}
	// 验证 Green 显式赋值 2
	if en.Items[1].Name != "Green" || *en.Items[1].Value != 2 {
		t.Fatalf("Green value = %v", en.Items[1].Value)
	}

	// 验证 ItemNotFoundException 继承 NotFoundException
	ex := findException(ast.Module, "ItemNotFoundException")
	if ex == nil {
		t.Fatal("ItemNotFoundException not found")
	}
	if ex.Extends == nil || ex.Extends.Name != "NotFoundException" {
		t.Fatalf("extends = %v", ex.Extends)
	}

	// 验证 const MAX_RETRIES = 3
	c := findConst(ast.Module, "MAX_RETRIES")
	if c == nil {
		t.Fatal("MAX_RETRIES not found")
	}
	if c.Value != "3" {
		t.Fatalf("const value = %q", c.Value)
	}

	t.Logf("parsed %s: %d defs", ast.Module.Name, len(ast.Module.Definitions))
}

// TestSemanticCheck 在 parser 之后运行语义检查。
func TestSemanticCheck(t *testing.T) {
	src, err := os.ReadFile("../../testdata/slice/testdemo.ice")
	if err != nil {
		t.Fatal(err)
	}

	p := NewParser("t", src)
	ast := p.Parse()

	sema := NewSemanticAnalyzer(p.Diag())
	sema.Check(ast)

	if sema.Diag().HasErrors() {
		t.Fatalf("sema errors: %s", sema.Diag())
	}
}

// TestBuildIR 验证 IR 构建。
func TestBuildIR(t *testing.T) {
	src, err := os.ReadFile("../../testdata/slice/testdemo.ice")
	if err != nil {
		t.Fatal(err)
	}

	p := NewParser("t", src)
	ast := p.Parse()
	sema := NewSemanticAnalyzer(p.Diag())
	sema.Check(ast)
	ir := BuildIR(ast.Module, sema)

	if len(ir.Modules) != 1 {
		t.Fatalf("modules = %d", len(ir.Modules))
	}
	m := ir.Modules[0]
	if m.Name != "TestDemo" {
		t.Fatalf("IR module name = %q", m.Name)
	}
	if len(m.Enums) != 1 || m.Enums[0].Width != 1 {
		t.Fatalf("enum width = %d", m.Enums[0].Width)
	}
	t.Logf("IR: %d decls in %s", len(ir.DeclTable), m.Name)
}

// TestParseAbstractAndLocal 验证 abstract class 与 local class/interface 的解析。
func TestParseAbstractAndLocal(t *testing.T) {
	src := []byte(`
module M {
    abstract class Base { int id; };
    class Impl extends Base { string name; };
    local class LocalValue { int v; };
    local interface LocalSvc { void ping(); };
    interface Remote extends LocalSvc { LocalSvc* peer(LocalSvc* p); void run(); };
};`)

	p := NewParser("mod.ice", src)
	ast := p.Parse()
	if p.Diag().HasErrors() {
		t.Fatalf("parse errors: %s", p.Diag())
	}

	base := findClass(ast.Module, "Base")
	if base == nil || !base.IsAbstract {
		t.Fatalf("Base abstract = %v, want true", base)
	}
	if base.Pos.Line == 0 {
		t.Fatal("Base position was not recorded")
	}
	impl := findClass(ast.Module, "Impl")
	if impl == nil || impl.IsAbstract {
		t.Fatalf("Impl abstract = %v, want false", impl)
	}
	localValue := findClass(ast.Module, "LocalValue")
	if localValue == nil || !localValue.IsLocal {
		t.Fatalf("LocalValue local = %v, want true", localValue)
	}
	localSvc := findInterface(ast.Module, "LocalSvc")
	if localSvc == nil || !localSvc.IsLocal {
		t.Fatalf("LocalSvc local = %v, want true", localSvc)
	}

	// local 只产生警告，不阻断编译。
	sema := NewSemanticAnalyzer(p.Diag())
	sema.Check(ast)
	if sema.Diag().HasErrors() {
		t.Fatalf("sema errors: %s", sema.Diag())
	}
	if !containsWarning(p.Diag().Sorted()) {
		t.Fatal("expected warning for local class/interface")
	}
}

// containsWarning 判断诊断中是否包含 warning。
func containsWarning(ds []diag.Diagnostic) bool {
	for _, d := range ds {
		if d.Severity == diag.SeverityWarning {
			return true
		}
	}
	return false
}

// TestParseErrors 验证错误处理：v1 不支持 optional。
func TestParseErrors(t *testing.T) {
	src := []byte(`module M { struct S { optional int x; }; };`)
	p := NewParser("err.ice", src)
	p.Parse()
	if !p.Diag().HasErrors() {
		t.Fatal("expected error for optional")
	}
}

// TestEnumWidth 验证枚举宽度规则。
func TestEnumWidth(t *testing.T) {
	cases := []struct {
		max  int
		want int
	}{
		{0, 1}, {1, 1}, {126, 1},
		{127, 2}, {32766, 2},
		{32767, 4}, {100000, 4},
	}
	for _, c := range cases {
		got := EnumWidth(c.max)
		if got != c.want {
			t.Fatalf("EnumWidth(%d) = %d want %d", c.max, got, c.want)
		}
	}
}

// TestPreprocessInclude 测试 #include 展开（内联，不需要文件）。
func TestPreprocessInclude(t *testing.T) {
	// 简单的没有 #include 的情况
	src := []byte("module M { const int X = 1; };")
	p := NewParser("inline.ice", src)
	ast := p.Parse()
	if ast.Module == nil || ast.Module.Name != "M" {
		t.Fatal("inline parse failed")
	}
}

// —— 辅助 ——

func findInterface(m *Module, name string) *Interface {
	for _, d := range m.Definitions {
		if i, ok := d.(*Interface); ok && i.Name == name {
			return i
		}
	}
	return nil
}
func findStruct(m *Module, name string) *Struct {
	for _, d := range m.Definitions {
		if s, ok := d.(*Struct); ok && s.Name == name {
			return s
		}
	}
	return nil
}
func findEnum(m *Module, name string) *Enum {
	for _, d := range m.Definitions {
		if e, ok := d.(*Enum); ok && e.Name == name {
			return e
		}
	}
	return nil
}
func findClass(m *Module, name string) *Class {
	for _, d := range m.Definitions {
		if c, ok := d.(*Class); ok && c.Name == name {
			return c
		}
	}
	return nil
}
func findException(m *Module, name string) *Exception {
	for _, d := range m.Definitions {
		if e, ok := d.(*Exception); ok && e.Name == name {
			return e
		}
	}
	return nil
}
func findConst(m *Module, name string) *Const {
	for _, d := range m.Definitions {
		if c, ok := d.(*Const); ok && c.Name == name {
			return c
		}
	}
	return nil
}
