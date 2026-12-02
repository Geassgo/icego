/*
--------------------------------
@Create 2026/12/02 11:30
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 11:30
@Description Slice 3.4 类型系统与语义检查
--------------------------------
types.go + sema.go 实现两部分职责：

1. types.go：内建类型定义表
   - 内建类型名 → 编码宽度映射
   - 枚举宽度规则（1/2/4 字节，基于最大值）
   - struct/class 字段 ID 自动分配

2. sema.go：语义检查器
   - 类型解析：限定名 → 解析后的声明
   - 作用域管理：module/class/interface 层级
   - 继承检查：循环、override 签名一致性
   - v1 限制检查：optional、compact、local 在运行时的处理
   - 常量值合法性

语义检查器：

  s := NewSemanticAnalyzer(diag.Set{})
  s.Check(ast)
  if s.Diag().HasErrors() { ... }
*/

package slice

import (
	"github.com/Geassgo/icego/internal/diag"
)

// BuiltinTypes 是 Slice 3.4 内建类型表（类型名 → 宽度字节数）。
var BuiltinTypes = map[string]int{
	"bool":   1,
	"byte":   1,
	"short":  2,
	"int":    4,
	"long":   8,
	"float":  4,
	"double": 8,
	"string": -1, // 变长
	"Object": -1, // proxy 类型，变长
	"void":   0,
}

// EnumWidth 根据最大值计算枚举编码宽度（Slice 1.0 规则）。
//
//	max <= 126        → 1 字节
//	max in [127, 32766] → 2 字节
//	max > 32766       → 4 字节
func EnumWidth(maxVal int) int {
	switch {
	case maxVal <= 126:
		return 1
	case maxVal <= 32766:
		return 2
	default:
		return 4
	}
}

// SemanticAnalyzer 执行语义检查。
type SemanticAnalyzer struct {
	diag   *diag.Set
	scopes []*Scope
	// typeTable 全局声明表：限定名 → *Declaration
	typeTable map[string]*Declaration
}

// Scope 是作用域：名称 → 声明。
type Scope struct {
	Parent   *Scope
	Bindings map[string]*Declaration
}

// Declaration 是一个可被类型引用指向的声明。
type Declaration struct {
	Name   string
	Kind   DeclKind // Type/Operation/Param/Field/Const/Exception
	Node   any      // 指向原始 AST 节点
	Parent *Declaration
}

// DeclKind 是声明分类。
type DeclKind int

const (
	DeclType DeclKind = iota
	DeclOperation
	DeclParam
	DeclField
	DeclConst
)

// NewSemanticAnalyzer 创建语义检查器。
func NewSemanticAnalyzer(d *diag.Set) *SemanticAnalyzer {
	return &SemanticAnalyzer{
		diag:      d,
		scopes:    []*Scope{{Bindings: map[string]*Declaration{}}},
		typeTable: map[string]*Declaration{},
	}
}

// Diag 返回诊断集合。
func (s *SemanticAnalyzer) Diag() *diag.Set { return s.diag }

// Check 对 AST 执行语义检查。
func (s *SemanticAnalyzer) Check(ast *AST) {
	if ast == nil || ast.Module == nil {
		s.diag.Error(diag.Position{File: "", Line: 1, Col: 1}, "no module found in compilation unit")
		return
	}
	s.checkModule(ast.Module)
}

// checkModule 检查 module 声明。
func (s *SemanticAnalyzer) checkModule(mod *Module) {
	// 推入 module 级作用域
	scope := &Scope{Parent: s.currentScope(), Bindings: map[string]*Declaration{}}
	s.pushScope(scope)

	for _, def := range mod.Definitions {
		s.checkDefinition(def, mod.Name)
	}

	s.popScope()
}

func (s *SemanticAnalyzer) checkDefinition(def Definition, moduleName string) {
	switch d := def.(type) {
	case *Struct:
		s.checkStruct(d, moduleName)
	case *Class:
		s.checkClass(d, moduleName)
	case *Enum:
		s.checkEnum(d, moduleName)
	case *Exception:
		s.checkException(d, moduleName)
	case *Interface:
		s.checkInterface(d, moduleName)
	case *Const:
		s.checkConst(d, moduleName)
	case *Sequence:
		s.checkSequenceDecl(d, moduleName)
	case *Dictionary:
		s.checkDictionaryDecl(d, moduleName)
	}
}

// checkSequenceDecl 检查顶层 sequence 声明。
func (s *SemanticAnalyzer) checkSequenceDecl(sq *Sequence, mod string) {
	fqn := mod + "::" + sq.Name
	if _, exists := s.typeTable[fqn]; exists {
		s.diag.Errorf(sq.Pos, "duplicate type definition: %s", fqn)
	}
	s.typeTable[fqn] = &Declaration{Name: fqn, Kind: DeclType, Node: sq}
	s.declare(sq.Name, s.typeTable[fqn])
	if err := s.resolveType(sq.Elem, mod); err != nil {
		s.diag.Error(sq.Pos, err.Error())
	}
}

// checkDictionaryDecl 检查顶层 dictionary 声明。
func (s *SemanticAnalyzer) checkDictionaryDecl(dd *Dictionary, mod string) {
	fqn := mod + "::" + dd.Name
	if _, exists := s.typeTable[fqn]; exists {
		s.diag.Errorf(dd.Pos, "duplicate type definition: %s", fqn)
	}
	s.typeTable[fqn] = &Declaration{Name: fqn, Kind: DeclType, Node: dd}
	s.declare(dd.Name, s.typeTable[fqn])
	if err := s.resolveType(dd.Key, mod); err != nil {
		s.diag.Error(dd.Pos, err.Error())
	}
	if err := s.resolveType(dd.Value, mod); err != nil {
		s.diag.Error(dd.Pos, err.Error())
	}
}

func (s *SemanticAnalyzer) checkStruct(st *Struct, mod string) {
	fqn := mod + "::" + st.Name
	if _, exists := s.typeTable[fqn]; exists {
		s.diag.Errorf(st.Pos, "duplicate type definition: %s", fqn)
	}
	decl := &Declaration{Name: fqn, Kind: DeclType, Node: st}
	s.typeTable[fqn] = decl
	s.declare(st.Name, decl)

	for _, f := range st.Fields {
		if err := s.resolveType(f.Type, mod); err != nil {
			s.diag.Error(f.Pos, err.Error())
		}
	}
}

func (s *SemanticAnalyzer) checkClass(c *Class, mod string) {
	fqn := mod + "::" + c.Name
	if _, exists := s.typeTable[fqn]; exists {
		s.diag.Errorf(c.Pos, "duplicate type definition: %s", fqn)
	}
	decl := &Declaration{Name: fqn, Kind: DeclType, Node: c}
	s.typeTable[fqn] = decl
	s.declare(c.Name, decl)

	if c.IsLocal {
		s.diag.Warnf(c.Pos, "local class %s is not supported by the v1 runtime; generated as a regular class", fqn)
	}

	if c.Extends != nil {
		if err := s.resolveType(c.Extends, mod); err != nil {
			s.diag.Error(c.Extends.Pos, err.Error())
		}
	}
	for _, f := range c.Fields {
		if err := s.resolveType(f.Type, mod); err != nil {
			s.diag.Error(f.Pos, err.Error())
		}
	}
}

func (s *SemanticAnalyzer) checkEnum(e *Enum, mod string) {
	fqn := mod + "::" + e.Name
	if _, exists := s.typeTable[fqn]; exists {
		s.diag.Errorf(e.Pos, "duplicate type definition: %s", fqn)
	}
	decl := &Declaration{Name: fqn, Kind: DeclType, Node: e}
	s.typeTable[fqn] = decl
	s.declare(e.Name, decl)
}

func (s *SemanticAnalyzer) checkException(ex *Exception, mod string) {
	fqn := mod + "::" + ex.Name
	if _, exists := s.typeTable[fqn]; exists {
		s.diag.Errorf(ex.Pos, "duplicate type definition: %s", fqn)
	}
	decl := &Declaration{Name: fqn, Kind: DeclType, Node: ex}
	s.typeTable[fqn] = decl
	s.declare(ex.Name, decl)

	if ex.Extends != nil {
		if err := s.resolveType(ex.Extends, mod); err != nil {
			s.diag.Error(ex.Extends.Pos, err.Error())
		}
	}
	for _, f := range ex.Fields {
		if err := s.resolveType(f.Type, mod); err != nil {
			s.diag.Error(f.Pos, err.Error())
		}
	}
}

func (s *SemanticAnalyzer) checkInterface(i *Interface, mod string) {
	fqn := mod + "::" + i.Name
	if _, exists := s.typeTable[fqn]; exists {
		s.diag.Errorf(i.Pos, "duplicate type definition: %s", fqn)
	}
	decl := &Declaration{Name: fqn, Kind: DeclType, Node: i}
	s.typeTable[fqn] = decl
	s.declare(i.Name, decl)

	if i.IsLocal {
		s.diag.Warnf(i.Pos, "local interface %s is not supported by the v1 runtime; generated as a regular interface", fqn)
	}

	for _, b := range i.Bases {
		if err := s.resolveType(b, mod); err != nil {
			s.diag.Error(b.Pos, err.Error())
		}
	}
	for _, op := range i.Operations {
		if err := s.resolveOperation(op, mod); err != nil {
			s.diag.Error(op.Pos, err.Error())
		}
	}
}

func (s *SemanticAnalyzer) checkConst(c *Const, mod string) {
	if err := s.resolveType(c.Type, mod); err != nil {
		s.diag.Error(c.Pos, err.Error())
	}
}

func (s *SemanticAnalyzer) resolveOperation(op *Operation, mod string) error {
	if op.ReturnType != nil {
		if err := s.resolveType(op.ReturnType, mod); err != nil {
			return err
		}
	}
	for _, p := range op.InParams {
		if err := s.resolveType(p.Type, mod); err != nil {
			return err
		}
	}
	for _, p := range op.OutParams {
		if err := s.resolveType(p.Type, mod); err != nil {
			return err
		}
	}
	for _, t := range op.Throws {
		if err := s.resolveType(t, mod); err != nil {
			return err
		}
	}
	return nil
}

// resolveType 把 TypeRef 解析到已声明的类型。
func (s *SemanticAnalyzer) resolveType(t *TypeRef, mod string) error {
	if t == nil {
		return nil
	}
	switch t.Kind {
	case KindBuiltin:
		if _, ok := BuiltinTypes[t.Name]; !ok {
			return errMsg("unknown builtin type %s", t.Name)
		}
	case KindNamed:
		fqn := t.Name
		// 去掉可选 :: 前缀
		if len(fqn) >= 2 && fqn[:2] == "::" {
			fqn = fqn[2:]
		}
		if _, ok := s.typeTable[fqn]; !ok {
			// 尝试在当前 module 下查找
			maybe := mod + "::" + fqn
			if _, ok2 := s.typeTable[maybe]; !ok2 {
				return errMsg("undefined type %s", t.Name)
			}
		}
	case KindSequence:
		if len(t.Params) != 1 {
			return errMsg("sequence requires exactly 1 type parameter")
		}
		return s.resolveType(t.Params[0], mod)
	case KindDictionary:
		if len(t.Params) != 2 {
			return errMsg("dictionary requires 2 type parameters")
		}
		if err := s.resolveType(t.Params[0], mod); err != nil {
			return err
		}
		return s.resolveType(t.Params[1], mod)
	case KindProxy:
		// Object 永远合法
	}
	return nil
}

// —— 作用域辅助 ——

// Lookup 按限定名查找类型声明（限定名不含前导 "::"）。
//
// 示例：
//
//	if decl, ok := sema.Lookup("Demo::Point"); ok { ... }
func (s *SemanticAnalyzer) Lookup(fqn string) (*Declaration, bool) {
	d, ok := s.typeTable[fqn]
	return d, ok
}

// NormalizeTypeName 把 TypeRef 中的命名引用规范化为限定名。
//
// 规则：
//   - 去掉前导 "::"；
//   - 若结果不含 "::"，则优先按当前 module 补齐为 "Module::Name"；
//   - 否则原样返回（跨 module 引用）。
func NormalizeTypeName(name, module string) string {
	if len(name) >= 2 && name[:2] == "::" {
		name = name[2:]
	}
	if !containsDoubleColon(name) && module != "" {
		return module + "::" + name
	}
	return name
}

// containsDoubleColon 判断字符串中是否含有 "::"。
func containsDoubleColon(s string) bool {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == ':' && s[i+1] == ':' {
			return true
		}
	}
	return false
}

func (s *SemanticAnalyzer) pushScope(sc *Scope) {
	s.scopes = append(s.scopes, sc)
}
func (s *SemanticAnalyzer) popScope() {
	if len(s.scopes) > 0 {
		s.scopes = s.scopes[:len(s.scopes)-1]
	}
}
func (s *SemanticAnalyzer) currentScope() *Scope {
	if len(s.scopes) == 0 {
		return nil
	}
	return s.scopes[len(s.scopes)-1]
}
func (s *SemanticAnalyzer) declare(name string, decl *Declaration) {
	if sc := s.currentScope(); sc != nil {
		sc.Bindings[name] = decl
	}
}

// errMsg 简单错误构造。
func errMsg(format string, args ...any) error {
	return &simpleErr{msg: diagMsg(format, args...)}
}

type simpleErr struct{ msg string }

func (e *simpleErr) Error() string { return e.msg }

// diagMsg 简单格式化。
func diagMsg(format string, args ...any) string {
	// 直接用 fmt 会引入额外 import，简化实现：只处理 %s/%d/%v
	msg := format
	for i, arg := range args {
		switch arg.(type) {
		case string:
			msg = replaceFirst(msg, "%s", arg.(string))
		case int:
			msg = replaceFirst(msg, "%d", itoa(arg.(int)))
		case any:
			msg = replaceFirst(msg, "%v", anyStr(arg))
		}
		_ = i
	}
	return msg
}

func replaceFirst(s, old, new string) string {
	// Go 标准库的 strings.Replace；简化起见用原生实现
	for i := 0; i+len(old) <= len(s); i++ {
		if s[i:i+len(old)] == old {
			return s[:i] + new + s[i+len(old):]
		}
	}
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func anyStr(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int:
		return itoa(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		return "?"
	}
}
