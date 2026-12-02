/*
--------------------------------
@Create 2026/12/02 15:50
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 15:50
@Description slice2go 代码生成：类型声明
--------------------------------
本文件生成 enum、sequence、dictionary、struct、exception 与 Slice const 的 Go 声明。

映射规则（v1 固定）：
  - enum      → type Color int32 + const + String()
  - sequence  → type IntSeq []int32
  - dictionary→ type StringIntMap map[string]int32
  - struct    → type Point struct { X int32; Y int32 }
  - exception → type GreetError struct { ice.UserExceptionBase; Reason string }
                并实现 Error/IceTypeID
  - class     → type Node interface { ice.Value; GetName() string; ... }
                + type NodeData struct + NewNode() + IceMarshalSlices/IceBase
  - const     → const MaxRetries int32 = 3

exception 的字段按 derived → base 顺序读写，保证与 Ice 1.0 编码一致。
class 通过结构体嵌入表达继承，对象图由运行时按实例 ID 重建。
*/

package gen

import (
	"strings"

	"github.com/Geassgo/icego/internal/slice"
)

// emitConsts 生成 Slice const 声明。
func (g *Generator) emitConsts() {
	if len(g.mod.Consts) == 0 {
		return
	}
	g.w.Line("// Slice 常量声明。")
	for _, c := range g.mod.Consts {
		g.w.Line("const %s %s = %s", Exported(c.Name), g.goType(c.Type), g.constValue(c))
	}
	g.w.Blank()
}

// constValue 返回 const 的 Go 字面量表达式。
func (g *Generator) constValue(c *slice.IRConst) string {
	if c.Type != nil && c.Type.Kind == slice.IRTypeNamed && c.Type.DeclKind == slice.IRDeclEnum {
		return TypeName(c.Type.Name) + Exported(c.Value)
	}
	if c.Type != nil && c.Type.Kind == slice.IRTypeBuiltin && c.Type.Name == "string" {
		return "\"" + c.Value + "\""
	}
	if c.Value == "" {
		return "0"
	}
	return c.Value
}

// emitEnums 生成所有枚举声明与编解码方法。
func (g *Generator) emitEnums() {
	for _, e := range g.mod.Enums {
		name := TypeName(e.Name)
		g.w.Line("// %s 是 Slice 枚举 %s。", name, e.Name)
		g.w.Line("type %s int32", name)
		g.w.Blank()
		g.w.Line("const (")
		g.w.In()
		for _, it := range e.Items {
			g.w.Line("%s %s = %d", EnumConstName(name, it.Name), name, it.Value)
		}
		g.w.Out()
		g.w.Line(")")
		g.w.Blank()

		g.w.Line("// String 返回枚举成员的 Slice 名称。")
		g.w.Line("func (v %s) String() string {", name)
		g.w.In()
		g.w.Line("switch v {")
		for _, it := range e.Items {
			g.w.Line("case %s:", EnumConstName(name, it.Name))
			g.w.In()
			g.w.Line("return %q", it.Name)
			g.w.Out()
		}
		g.w.Line("}")
		g.w.Line("return \"<unknown>\"")
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()

		g.w.Line("// IceMarshal 按枚举宽度 %d 字节写入。", e.Width)
		g.w.Line("func (v %s) IceMarshal(e *ice.Encoder) error {", name)
		g.w.In()
		g.w.Line("return e.WriteEnum(int32(v), %d)", e.Width)
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()

		g.w.Line("// IceUnmarshal 按枚举宽度 %d 字节读取。", e.Width)
		g.w.Line("func (v *%s) IceUnmarshal(d *ice.Decoder) error {", name)
		g.w.In()
		g.w.Line("raw, err := d.ReadEnum(%d)", e.Width)
		g.w.Line("if err != nil {")
		g.w.In()
		g.w.Line("return err")
		g.w.Out()
		g.w.Line("}")
		g.w.Line("*v = %s(raw)", name)
		g.w.Line("return nil")
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()
	}
}

// emitSequences 生成顶层 sequence 声明与编解码方法。
func (g *Generator) emitSequences() {
	for _, s := range g.mod.Sequences {
		name := TypeName(s.Name)
		g.w.Line("// %s 是 Slice sequence %s。", name, s.Name)
		g.w.Line("type %s %s", name, g.goType(&slice.IRType{Kind: slice.IRTypeSequence, Elem: s.Elem}))
		g.w.Blank()
		g.w.Line("// IceMarshal 写入长度前缀与全部元素。")
		g.w.Line("func (v *%s) IceMarshal(e *ice.Encoder) error {", name)
		g.w.In()
		g.w.Line("if err := e.WriteSize(len(*v)); err != nil {")
		g.w.In()
		g.w.Line("return err")
		g.w.Out()
		g.w.Line("}")
		g.w.Line("for i := 0; i < len(*v); i++ {")
		g.w.In()
		g.emitWriteValue(s.Elem, "(*v)[i]")
		g.w.Out()
		g.w.Line("}")
		g.w.Line("return nil")
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()
		g.w.Line("// IceUnmarshal 读取长度前缀与全部元素。")
		g.w.Line("func (v *%s) IceUnmarshal(d *ice.Decoder) error {", name)
		g.w.In()
		g.w.Line("var err error")
		g.w.Line("_ = err")
		g.w.Line("var n int")
		g.emitAssignGuard("n", "d.ReadSequenceSize()")
		g.w.Line("*v = make(%s, n)", name)
		g.w.Line("for i := 0; i < n; i++ {")
		g.w.In()
		g.emitReadValue(s.Elem, "(*v)[i]")
		g.w.Out()
		g.w.Line("}")
		g.w.Line("return nil")
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()
	}
}

// emitDictionaries 生成顶层 dictionary 声明与编解码方法。
func (g *Generator) emitDictionaries() {
	for _, d := range g.mod.Dictionaries {
		name := TypeName(d.Name)
		g.w.Line("// %s 是 Slice dictionary %s。", name, d.Name)
		g.w.Line("type %s %s", name, g.goType(&slice.IRType{Kind: slice.IRTypeDictionary, Key: d.Key, Value: d.Value}))
		g.w.Blank()
		g.w.Line("// IceMarshal 写入长度前缀与全部键值对。")
		g.w.Line("func (v *%s) IceMarshal(e *ice.Encoder) error {", name)
		g.w.In()
		g.w.Line("if err := e.WriteSize(len(*v)); err != nil {")
		g.w.In()
		g.w.Line("return err")
		g.w.Out()
		g.w.Line("}")
		g.w.Line("for k, val := range *v {")
		g.w.In()
		g.emitWriteValue(d.Key, "k")
		g.emitWriteValue(d.Value, "val")
		g.w.Out()
		g.w.Line("}")
		g.w.Line("return nil")
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()
		g.w.Line("// IceUnmarshal 读取长度前缀与全部键值对。")
		g.w.Line("func (v *%s) IceUnmarshal(d *ice.Decoder) error {", name)
		g.w.In()
		g.w.Line("var err error")
		g.w.Line("_ = err")
		g.w.Line("var n int")
		g.emitAssignGuard("n", "d.ReadSequenceSize()")
		g.w.Line("*v = make(%s, n)", name)
		g.w.Line("for i := 0; i < n; i++ {")
		g.w.In()
		g.w.Line("var k %s", g.goType(d.Key))
		g.emitReadValue(d.Key, "k")
		g.w.Line("var val %s", g.goType(d.Value))
		g.emitReadValue(d.Value, "val")
		g.w.Line("(*v)[k] = val")
		g.w.Out()
		g.w.Line("}")
		g.w.Line("return nil")
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()
	}
}

// emitStructs 生成 struct 声明与编解码方法。
func (g *Generator) emitStructs() {
	for _, s := range g.mod.Structs {
		name := TypeName(s.Name)
		g.w.Line("// %s 是 Slice struct %s。", name, s.Name)
		g.w.Line("type %s struct {", name)
		g.w.In()
		for _, f := range s.Fields {
			g.w.Line("// %s 对应 Slice 字段 %s。", Exported(f.Name), f.Name)
			g.w.Line("%s %s", Exported(f.Name), g.goType(f.Type))
		}
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()
		g.emitMarshalMethod(name, s.Fields)
		g.emitUnmarshalMethod(name, s.Fields)
	}
}

// emitClasses 生成 class 的 Go 接口、默认实现与对象图方法。
//
// 生成结构：
//
//	type Node interface { ice.Value; GetName() string; GetNext() Node }
//	type NodeData struct { Name string; Next Node }
//	func NewNode() *NodeData
//	func (v *NodeData) IceTypeID() string
//	func (v *NodeData) IceMarshalSlices(e *ice.Encoder) error
//	func (v *NodeData) IceBase(typeID string) ice.Value
//
// 派生类通过嵌入父类 Data 结构体复用字段与方法。
func (g *Generator) emitClasses() {
	for _, c := range g.mod.Classes {
		name := TypeName(c.Name)
		data := ClassDataName(name)
		parent := g.classByID(c.Extends)

		g.w.Line("// %s 是 Slice class %s 的接口。", name, c.Name)
		g.w.Line("type %s interface {", name)
		g.w.In()
		if parent == nil {
			g.w.Line("ice.Value")
		} else {
			g.w.Line("%s", TypeName(parent.Name))
		}
		for _, f := range c.Fields {
			g.w.Line("// Get%s 返回 Slice 字段 %s。", Exported(f.Name), f.Name)
			g.w.Line("Get%s() %s", Exported(f.Name), g.goType(f.Type))
		}
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()

		g.w.Line("// %s 是 Slice class %s 的默认实现。", data, c.Name)
		g.w.Line("type %s struct {", data)
		g.w.In()
		if parent != nil {
			g.w.Line("%s", ClassDataName(TypeName(parent.Name)))
		}
		for _, f := range c.Fields {
			g.w.Line("// %s 对应 Slice 字段 %s。", Exported(f.Name), f.Name)
			g.w.Line("%s %s", Exported(f.Name), g.goType(f.Type))
		}
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()

		g.w.Line("// New%s 创建 %s 的空实例。", name, c.Name)
		g.w.Line("func New%s() *%s { return &%s{} }", name, data, data)
		g.w.Blank()

		g.w.Line("// IceTypeID 返回 Slice 类型 ID。")
		g.w.Line("func (v *%s) IceTypeID() string { return %s }", data, TypeIDConstName(name))
		g.w.Blank()

		g.emitMarshalSlices(c, data, parent)
		g.emitIceBase(c, data, name, parent)

		for _, f := range c.Fields {
			g.w.Line("// Get%s 返回字段 %s。", Exported(f.Name), f.Name)
			g.w.Line("func (v *%s) Get%s() %s { return v.%s }",
				data, Exported(f.Name), g.goType(f.Type), Exported(f.Name))
			g.w.Blank()
		}
	}
}

// emitMarshalSlices 生成 class 的 IceMarshalSlices 方法。
//
// 顺序为：类型 ID 标记 + 本层 slice + 父类 slice 链。
func (g *Generator) emitMarshalSlices(c *slice.IRClass, data string, parent *slice.IRClass) {
	g.w.Line("// IceMarshalSlices 按 derived → base 顺序写入 slice。")
	g.w.Line("func (v *%s) IceMarshalSlices(e *ice.Encoder) error {", data)
	g.w.In()
	g.w.Line("if err := e.WriteBool(false); err != nil {")
	g.w.In()
	g.w.Line("return err")
	g.w.Out()
	g.w.Line("}")
	g.w.Line("if err := e.StartSlice(%s); err != nil {", TypeIDConstName(TypeName(c.Name)))
	g.w.In()
	g.w.Line("return err")
	g.w.Out()
	g.w.Line("}")
	for _, f := range c.Fields {
		g.emitWriteValue(f.Type, "v."+Exported(f.Name))
	}
	g.w.Line("if err := e.EndSlice(); err != nil {")
	g.w.In()
	g.w.Line("return err")
	g.w.Out()
	g.w.Line("}")
	if parent != nil {
		g.w.Line("return v.%s.IceMarshalSlices(e)", ClassDataName(TypeName(parent.Name)))
	} else {
		g.w.Line("return nil")
	}
	g.w.Out()
	g.w.Line("}")
	g.w.Blank()
}

// emitIceBase 生成 class 的 IceBase 方法，用于按类型 ID 定位嵌入基类。
func (g *Generator) emitIceBase(c *slice.IRClass, data, name string, parent *slice.IRClass) {
	g.w.Line("// IceBase 返回类型 ID 对应的嵌入基类值；不存在时返回 nil。")
	g.w.Line("func (v *%s) IceBase(typeID string) ice.Value {", data)
	g.w.In()
	g.w.Line("if typeID == %s {", TypeIDConstName(name))
	g.w.In()
	g.w.Line("return v")
	g.w.Out()
	g.w.Line("}")
	if parent != nil {
		g.w.Line("return v.%s.IceBase(typeID)", ClassDataName(TypeName(parent.Name)))
	} else {
		g.w.Line("return nil")
	}
	g.w.Out()
	g.w.Line("}")
	g.w.Blank()
}

// classByID 按全局声明 ID 查找 class IR。
func (g *Generator) classByID(id int) *slice.IRClass {
	for _, c := range g.mod.Classes {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// emitExceptions 生成 exception 声明与编解码方法。
func (g *Generator) emitExceptions() {
	for _, e := range g.mod.Exceptions {
		name := TypeName(e.Name)
		g.w.Line("// %s 是 Slice exception %s。", name, e.Name)
		g.w.Line("type %s struct {", name)
		g.w.In()
		if parent := g.exceptionByID(e.Extends); parent != nil {
			// 嵌入父异常，字段可通过提升字段访问。
			g.w.Line("%s", TypeName(parent.Name))
		} else {
			g.w.Line("ice.UserExceptionBase")
		}
		for _, f := range e.Fields {
			g.w.Line("// %s 对应 Slice 字段 %s。", Exported(f.Name), f.Name)
			g.w.Line("%s %s", Exported(f.Name), g.goType(f.Type))
		}
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()

		g.w.Line("// Error 实现 error 接口。")
		g.w.Line("func (e *%s) Error() string {", name)
		g.w.In()
		if reason := stringReasonField(e, g); reason != "" {
			g.w.Line("return %q + e.%s", sliceTypeName(e.Name)+": ", reason)
		} else {
			g.w.Line("return %q", sliceTypeName(e.Name))
		}
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()

		g.w.Line("// IceTypeID 返回 Slice 类型 ID。")
		g.w.Line("func (e *%s) IceTypeID() string { return %s }", name, TypeIDConstName(name))
		g.w.Blank()

		levels := g.exceptionLevels(e)
		g.emitExceptionMarshal(name, levels)
		g.emitExceptionUnmarshal(name, levels)
		g.emitExceptionIceBase(name, levels)
	}
}

// sliceTypeName 把 "Demo::GreetError" 转为 "Demo.GreetError"。
func sliceTypeName(fqn string) string {
	return strings.ReplaceAll(fqn, "::", ".")
}

// stringReasonField 返回名为 reason 的 string 字段的 Go 名；不存在返回空串。
func stringReasonField(e *slice.IRException, g *Generator) string {
	for _, f := range e.Fields {
		if f.Name == "reason" && f.Type != nil && f.Type.Kind == slice.IRTypeBuiltin && f.Type.Name == "string" {
			return Exported(f.Name)
		}
	}
	return ""
}

// exceptionLevels 返回异常层级（自身在前，基类在后）。
func (g *Generator) exceptionLevels(e *slice.IRException) []*slice.IRException {
	out := []*slice.IRException{e}
	visited := map[int]bool{e.ID: true}
	cur := e.Extends
	for cur >= 0 && !visited[cur] {
		visited[cur] = true
		parent := g.exceptionByID(cur)
		if parent == nil {
			break
		}
		out = append(out, parent)
		cur = parent.Extends
	}
	return out
}

// exceptionLevelPath 返回访问某一层字段的 Go 表达式前缀。
//
// 例如 Derived→Base→Root 的 Root 层前缀为 "x.Base.Root"（Derived 匿名嵌入 Base，
// Base 匿名嵌入 Root）。levels[0] 是异常自身，因此从下标 1 开始拼接。
func (g *Generator) exceptionLevelPath(levels []*slice.IRException, index int) string {
	path := "x"
	for i := 1; i <= index; i++ {
		path += "." + TypeName(levels[i].Name)
	}
	return path
}

// typeUsesClasses 判断类型是否包含 class（直接、sequence/dictionary 元素或 struct 字段）。
func (g *Generator) typeUsesClasses(t *slice.IRType) bool {
	return g.typeUsesClassesVisited(t, map[int]bool{})
}

// typeUsesClassesVisited 递归判断类型是否包含 class，seen 防止 struct 循环引用。
func (g *Generator) typeUsesClassesVisited(t *slice.IRType, seen map[int]bool) bool {
	if t == nil {
		return false
	}
	switch t.Kind {
	case slice.IRTypeSequence:
		return g.typeUsesClassesVisited(t.Elem, seen)
	case slice.IRTypeDictionary:
		return g.typeUsesClassesVisited(t.Key, seen) || g.typeUsesClassesVisited(t.Value, seen)
	case slice.IRTypeNamed:
		switch t.DeclKind {
		case slice.IRDeclClass:
			return true
		case slice.IRDeclStruct:
			if seen[t.DeclID] {
				return false
			}
			seen[t.DeclID] = true
			for _, s := range g.mod.Structs {
				if s.ID != t.DeclID {
					continue
				}
				for _, f := range s.Fields {
					if g.typeUsesClassesVisited(f.Type, seen) {
						return true
					}
				}
			}
		case slice.IRDeclSequence:
			for _, s := range g.mod.Sequences {
				if s.ID == t.DeclID {
					return g.typeUsesClassesVisited(s.Elem, seen)
				}
			}
		case slice.IRDeclDictionary:
			for _, d := range g.mod.Dictionaries {
				if d.ID == t.DeclID {
					return g.typeUsesClassesVisited(d.Key, seen) ||
						g.typeUsesClassesVisited(d.Value, seen)
				}
			}
		}
	}
	return false
}

// exceptionUsesClasses 判断异常层级中是否出现 class 字段。
func (g *Generator) exceptionUsesClasses(levels []*slice.IRException) bool {
	for _, level := range levels {
		for _, f := range level.Fields {
			if g.typeUsesClasses(f.Type) {
				return true
			}
		}
	}
	return false
}

// emitExceptionMarshal 生成按 derived → base 逐层 slice 的 IceMarshal。
//
// usesClasses 根据字段类型静态确定：包含 class 时为 true，
// 由 Encoder.EndEncapsulation 随后写出对象表。
func (g *Generator) emitExceptionMarshal(name string, levels []*slice.IRException) {
	usesClasses := g.exceptionUsesClasses(levels)
	g.w.Line("// IceMarshal 按 Ice 1.0 写入异常（usesClasses=%t）。", usesClasses)
	g.w.Line("func (x *%s) IceMarshal(e *ice.Encoder) error {", name)
	g.w.In()
	g.w.Line("if err := e.WriteBool(%t); err != nil {", usesClasses)
	g.w.In()
	g.w.Line("return err")
	g.w.Out()
	g.w.Line("}")
	for i, level := range levels {
		g.w.Line("if err := e.StartSlice(%s); err != nil {", TypeIDConstName(TypeName(level.Name)))
		g.w.In()
		g.w.Line("return err")
		g.w.Out()
		g.w.Line("}")
		path := g.exceptionLevelPath(levels, i)
		for _, f := range level.Fields {
			g.emitWriteValue(f.Type, path+"."+Exported(f.Name))
		}
		g.w.Line("if err := e.EndSlice(); err != nil {")
		g.w.In()
		g.w.Line("return err")
		g.w.Out()
		g.w.Line("}")
	}
	g.w.Line("return nil")
	g.w.Out()
	g.w.Line("}")
	g.w.Blank()
}

// emitExceptionUnmarshal 生成按 derived → base 逐层读取的 IceUnmarshal。
func (g *Generator) emitExceptionUnmarshal(name string, levels []*slice.IRException) {
	g.w.Line("// IceUnmarshal 按 Ice 1.0 读取异常层级。")
	g.w.Line("func (x *%s) IceUnmarshal(d *ice.Decoder) error {", name)
	g.w.In()
	g.w.Line("if _, err := d.ReadBool(); err != nil {")
	g.w.In()
	g.w.Line("return err")
	g.w.Out()
	g.w.Line("}")
	for i, level := range levels {
		if i == 0 {
			g.w.Line("typeID, err := d.StartSlice()")
		} else {
			g.w.Line("typeID, err = d.StartSlice()")
		}
		g.w.Line("if err != nil {")
		g.w.In()
		g.w.Line("return err")
		g.w.Out()
		g.w.Line("}")
		g.w.Line("if typeID == %s {", TypeIDConstName(TypeName(level.Name)))
		g.w.In()
		path := g.exceptionLevelPath(levels, i)
		for _, f := range level.Fields {
			g.emitReadValue(f.Type, path+"."+Exported(f.Name))
		}
		g.w.Out()
		g.w.Line("}")
		g.w.Line("if err := d.EndSlice(); err != nil {")
		g.w.In()
		g.w.Line("return err")
		g.w.Out()
		g.w.Line("}")
	}
	g.w.Line("return nil")
	g.w.Out()
	g.w.Line("}")
	g.w.Blank()
}

// emitExceptionIceBase 生成按类型 ID 返回嵌入基类异常的 IceBase。
func (g *Generator) emitExceptionIceBase(name string, levels []*slice.IRException) {
	g.w.Line("// IceBase 返回类型 ID 对应的嵌入基类异常；不存在时返回 nil。")
	g.w.Line("func (x *%s) IceBase(typeID string) ice.UserException {", name)
	g.w.In()
	g.w.Line("if typeID == %s {", TypeIDConstName(name))
	g.w.In()
	g.w.Line("return x")
	g.w.Out()
	g.w.Line("}")
	if len(levels) > 1 {
		g.w.Line("return x.%s.IceBase(typeID)", TypeName(levels[1].Name))
	} else {
		g.w.Line("return nil")
	}
	g.w.Out()
	g.w.Line("}")
	g.w.Blank()
}

// exceptionByID 按全局声明 ID 查找异常 IR。
func (g *Generator) exceptionByID(id int) *slice.IRException {
	for _, e := range g.mod.Exceptions {
		if e.ID == id {
			return e
		}
	}
	return nil
}
