/*
--------------------------------
@Create 2026/12/02 10:35
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 10:35
@Description Slice 3.4 AST 节点定义
--------------------------------
本文件定义 Slice 3.4 语法树的节点类型。

设计要点：
  - 所有节点嵌入 NodeBase，携带位置与元数据列表。
  - TypeRef 统一表示类型引用（内建、自定义、parameterized）。
  - metadata 解析后挂在 NodeBase.Attrs 上。
  - 本 AST 只表示语法结构，不做类型解析——那是 sema 包的职责。
*/

package slice

// NodeBase 是所有 AST 节点的公共基类。
type NodeBase struct {
	// Pos 源码位置。
	Pos Position
	// Attrs 元数据名称列表（来自 ["attr1", "attr2"] 语法）。
	Attrs []string
}

// AST 顶层节点。
type AST struct {
	// Pos 文件起始位置。
	Pos Position
	// Includes 预处理后的文件内容；#include 已在 preprocess 层展开。
	Includes []*Include
	// Module 顶层 module（v1 限制一个文件只能有一个顶层 module）。
	Module *Module
}

// Include 表示预处理后仍然保留的 #include 指令（用于诊断）。
type Include struct {
	NodeBase
	// Path 被包含的文件路径。
	Path string
}

// Module 表示 `module Foo { ... }`。
type Module struct {
	NodeBase
	// Name 模块名。
	Name string
	// Definitions 模块内的类型定义与 const 声明。
	Definitions []Definition
}

// Definition 是模块内定义的统一接口。
type Definition interface {
	defNode()
}

// Const 表示 `const T name = value;`。
type Const struct {
	NodeBase
	// Type 常量类型（必须是基本类型、string 或 enum）。
	Type *TypeRef
	// Name 常量名。
	Name string
	// Value 原始字面量字符串（sema 层做类型检查）。
	Value string
}

// Struct 表示 `struct Foo { ... }`。
type Struct struct {
	NodeBase
	Name   string
	Fields []*Field
}

// Field 表示 struct/class/exception 的字段。
type Field struct {
	NodeBase
	// Type 字段类型。
	Type *TypeRef
	// Name 字段名。
	Name string
	// Id 可选的显式字段 ID（Slice 3.4 不支持，v1 解析但报错）。
	ID *int
}

// Class 表示 `class Foo [extends Bar] { ... }`。
type Class struct {
	NodeBase
	Name       string
	IsAbstract bool
	IsLocal    bool
	Extends    *TypeRef
	Fields     []*Field
}

// Enum 表示 `enum Foo { A, B = 3, C }`。
type Enum struct {
	NodeBase
	Name  string
	Items []*EnumItem
}

// EnumItem 表示枚举的一个成员。
type EnumItem struct {
	NodeBase
	Name  string
	Value *int
}

// Exception 表示 `exception Foo [extends Ice::UserException] { ... }`。
type Exception struct {
	NodeBase
	Name    string
	Extends *TypeRef
	Fields  []*Field
}

// Interface 表示 `interface Foo [extends Bar] { ... }`。
type Interface struct {
	NodeBase
	Name       string
	Bases      []*TypeRef
	Operations []*Operation
	IsLocal    bool
}

// Operation 表示接口中的一个操作。
type Operation struct {
	NodeBase
	Name       string
	ReturnType *TypeRef
	InParams   []*Param
	OutParams  []*Param
	Throws     []*TypeRef
	Oneway     bool
	Idempotent bool
}

// Param 表示操作参数。
type Param struct {
	NodeBase
	Type *TypeRef
	Name string
	// IsOut 表示该参数由 `out` 修饰，属于输出参数。
	IsOut bool
}

// Sequence 表示顶层声明 `sequence<T> Name;`。
type Sequence struct {
	NodeBase
	// Name 序列类型名。
	Name string
	// Elem 元素类型。
	Elem *TypeRef
}

// Dictionary 表示顶层声明 `dictionary<K, V> Name;`。
type Dictionary struct {
	NodeBase
	// Name 字典类型名。
	Name string
	// Key 键类型。
	Key *TypeRef
	// Value 值类型。
	Value *TypeRef
}

// TypeRef 表示一个类型引用——可能是内建类型名、限定名、或 parameterized。
type TypeRef struct {
	NodeBase
	// Kind 决定如何解释 Name 和 Params：
	//   KindBuiltin   → Name 是内建类型名（bool/int/string/...）
	//   KindNamed     → Name 是限定名（可选 :: 前缀），Params 为空
	//   KindSequence  → Name == "sequence"，Params[0] 是元素类型
	//   KindDictionary→ Name == "dictionary"，Params[0] 是键，Params[1] 是值
	//   KindProxy     → Name == "Object"（Ice::Object 引用）
	Kind   TypeKind
	Name   string
	Params []*TypeRef
}

// TypeKind 是 TypeRef 的分类。
type TypeKind int

const (
	// KindBuiltin 内建基本类型。
	KindBuiltin TypeKind = iota
	// KindNamed 用户定义类型（struct/class/enum/exception/interface）。
	KindNamed
	// KindSequence sequence<T>。
	KindSequence
	// KindDictionary dictionary<K, V>。
	KindDictionary
	// KindProxy proxy<Object>。
	KindProxy
)

// —— 让 Definition 接口正确实现 ——

func (*Const) defNode()      {}
func (*Struct) defNode()     {}
func (*Class) defNode()      {}
func (*Enum) defNode()       {}
func (*Exception) defNode()  {}
func (*Interface) defNode()  {}
func (*Sequence) defNode()   {}
func (*Dictionary) defNode() {}

// NewTypeRefBuiltin 创建内建类型引用。
func NewTypeRefBuiltin(name string) *TypeRef {
	return &TypeRef{Kind: KindBuiltin, Name: name}
}

// NewTypeRefNamed 创建命名类型引用。
func NewTypeRefNamed(name string) *TypeRef {
	return &TypeRef{Kind: KindNamed, Name: name}
}

// NewTypeRefSequence 创建 sequence<T> 类型引用。
func NewTypeRefSequence(elem *TypeRef) *TypeRef {
	return &TypeRef{Kind: KindSequence, Name: "sequence", Params: []*TypeRef{elem}}
}

// NewTypeRefDictionary 创建 dictionary<K, V> 类型引用。
func NewTypeRefDictionary(key, val *TypeRef) *TypeRef {
	return &TypeRef{Kind: KindDictionary, Name: "dictionary", Params: []*TypeRef{key, val}}
}
