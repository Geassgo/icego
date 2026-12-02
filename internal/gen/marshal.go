/*
--------------------------------
@Create 2026/12/02 15:45
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 15:45
@Description slice2go 代码生成：编解码方法
--------------------------------
本文件把 IR 类型递归展开为 ice.Encoder / ice.Decoder 调用：

  - emitWriteValue 生成写入语句（参数 e 指 *ice.Encoder）。
  - emitReadValue 生成读取语句（参数 d 指 *ice.Decoder）。
  - emitMarshalMethod / emitUnmarshalMethod 为具体类型生成方法骨架。

递归规则：
  - 内建类型 → e.WriteXxx / d.ReadXxx；
  - enum → WriteEnum(宽度) / ReadEnum(宽度) + 类型转换；
  - struct、顶层 sequence/dictionary → 调用其 IceMarshal/IceUnmarshal；
  - exception → 指针类型，先分配再读；
  - 匿名 sequence/dictionary → 内联长度前缀与循环；
  - class → WriteClass / ReadClass（接口字段，保留动态类型）；
  - interface/Object → WriteProxy / ReadProxy。
*/

package gen

import (
	"fmt"

	"github.com/Geassgo/icego/internal/diag"
	"github.com/Geassgo/icego/internal/slice"
)

// emitMarshalMethod 生成 func (v *T) IceMarshal(e *ice.Encoder) error。
//
// 参数：
//   - recvType：接收者类型名；
//   - fields：按编码顺序排列的字段列表（含继承链）。
func (g *Generator) emitMarshalMethod(recvType string, fields []*slice.IRField) {
	g.w.Line("// IceMarshal 按 Ice 1.0 编码写入字段。")
	g.w.Line("func (v *%s) IceMarshal(e *ice.Encoder) error {", recvType)
	g.w.In()
	for _, f := range fields {
		g.emitWriteValue(f.Type, "v."+Exported(f.Name))
	}
	g.w.Line("return nil")
	g.w.Out()
	g.w.Line("}")
	g.w.Blank()
}

// emitUnmarshalMethod 生成 func (v *T) IceUnmarshal(d *ice.Decoder) error。
//
// 参数：
//   - recvType：接收者类型名；
//   - fields：按编码顺序排列的字段列表（含继承链）。
func (g *Generator) emitUnmarshalMethod(recvType string, fields []*slice.IRField) {
	g.w.Line("// IceUnmarshal 按 Ice 1.0 编码读取字段。")
	g.w.Line("func (v *%s) IceUnmarshal(d *ice.Decoder) error {", recvType)
	g.w.In()
	g.w.Line("var err error")
	g.w.Line("_ = err")
	for _, f := range fields {
		g.emitReadValue(f.Type, "v."+Exported(f.Name))
	}
	g.w.Line("return nil")
	g.w.Out()
	g.w.Line("}")
	g.w.Blank()
}

// emitWriteValue 生成把 expr 写入编码器的语句。
//
// 参数：
//   - t：值的 IR 类型；
//   - expr：可读的 Go 表达式。
func (g *Generator) emitWriteValue(t *slice.IRType, expr string) {
	if t == nil {
		return
	}
	switch t.Kind {
	case slice.IRTypeBuiltin:
		if t.Name == "Object" {
			g.emitErrGuard("e.WriteProxy(" + expr + ")")
			return
		}
		if m := builtinWriter(t.Name); m != "" {
			g.emitErrGuard("e." + m + "(" + expr + ")")
			return
		}
		g.diag.Errorf(diag.Position{}, "cannot marshal builtin type %q", t.Name)
	case slice.IRTypeNamed:
		switch t.DeclKind {
		case slice.IRDeclEnum:
			g.emitErrGuard(fmt.Sprintf("e.WriteEnum(int32(%s), %d)", expr, g.enumWidth(t.DeclID)))
		case slice.IRDeclStruct, slice.IRDeclException, slice.IRDeclSequence, slice.IRDeclDictionary:
			g.emitErrGuard(expr + ".IceMarshal(e)")
		case slice.IRDeclClass:
			g.emitErrGuard("e.WriteClass(" + expr + ")")
		case slice.IRDeclInterface:
			g.emitErrGuard("e.WriteProxy(" + expr + ")")
		default:
			g.diag.Errorf(diag.Position{}, "unresolved type %s", t.Name)
		}
	case slice.IRTypeSequence:
		g.emitErrGuard("e.WriteSize(len(" + expr + "))")
		g.w.Line("for i := 0; i < len(%s); i++ {", expr)
		g.w.In()
		g.emitWriteValue(t.Elem, expr+"[i]")
		g.w.Out()
		g.w.Line("}")
	case slice.IRTypeDictionary:
		g.emitErrGuard("e.WriteSize(len(" + expr + "))")
		g.w.Line("for k, val := range %s {", expr)
		g.w.In()
		g.emitWriteValue(t.Key, "k")
		g.emitWriteValue(t.Value, "val")
		g.w.Out()
		g.w.Line("}")
	}
}

// emitReadValue 生成从解码器读取并赋值给 expr 的语句。
//
// 参数：
//   - t：值的 IR 类型；
//   - expr：可赋值的 Go 表达式（字段、索引元素或局部变量）。
func (g *Generator) emitReadValue(t *slice.IRType, expr string) {
	if t == nil {
		return
	}
	switch t.Kind {
	case slice.IRTypeBuiltin:
		if t.Name == "Object" {
			g.emitAssignGuard(expr, "d.ReadProxy()")
			return
		}
		if m := builtinReader(t.Name); m != "" {
			g.emitAssignGuard(expr, "d."+m+"()")
			return
		}
		g.diag.Errorf(diag.Position{}, "cannot unmarshal builtin type %q", t.Name)
	case slice.IRTypeNamed:
		switch t.DeclKind {
		case slice.IRDeclEnum:
			g.w.Line("{")
			g.w.In()
			g.w.Line("var raw int32")
			g.emitAssignGuard("raw", fmt.Sprintf("d.ReadEnum(%d)", g.enumWidth(t.DeclID)))
			g.w.Line("%s = %s(raw)", expr, TypeName(t.Name))
			g.w.Out()
			g.w.Line("}")
		case slice.IRDeclStruct, slice.IRDeclSequence, slice.IRDeclDictionary:
			g.emitErrGuard(expr + ".IceUnmarshal(d)")
		case slice.IRDeclException:
			name := TypeName(t.Name)
			g.w.Line("%s = &%s{}", expr, name)
			g.emitErrGuard(expr + ".IceUnmarshal(d)")
		case slice.IRDeclClass:
			// 直接传字段/元素地址：负数引用的回填发生在 EndEncapsulation，
			// 只有指向真实存储位置才能在稍后正确回填（支持前向引用与环）。
			g.emitErrGuard(fmt.Sprintf("d.ReadClass(&%s, %s)", expr, TypeIDConstName(TypeName(t.Name))))
		case slice.IRDeclInterface:
			g.emitAssignGuard(expr, "d.ReadProxy()")
		default:
			g.diag.Errorf(diag.Position{}, "unresolved type %s", t.Name)
		}
	case slice.IRTypeSequence:
		g.w.Line("{")
		g.w.In()
		g.w.Line("var n int")
		g.emitAssignGuard("n", "d.ReadSequenceSize()")
		g.w.Line("%s = make(%s, n)", expr, g.goType(t))
		g.w.Line("for i := 0; i < n; i++ {")
		g.w.In()
		g.emitReadValue(t.Elem, expr+"[i]")
		g.w.Out()
		g.w.Line("}")
		g.w.Out()
		g.w.Line("}")
	case slice.IRTypeDictionary:
		g.w.Line("{")
		g.w.In()
		g.w.Line("var n int")
		g.emitAssignGuard("n", "d.ReadSequenceSize()")
		g.w.Line("%s = make(%s, n)", expr, g.goType(t))
		g.w.Line("for i := 0; i < n; i++ {")
		g.w.In()
		g.w.Line("var k %s", g.goType(t.Key))
		g.emitReadValue(t.Key, "k")
		g.w.Line("var val %s", g.goType(t.Value))
		g.emitReadValue(t.Value, "val")
		g.w.Line("%s[k] = val", expr)
		g.w.Out()
		g.w.Line("}")
		g.w.Out()
		g.w.Line("}")
	}
}

// emitErrGuard 生成 `if err := <call>; err != nil { return err }`。
func (g *Generator) emitErrGuard(call string) {
	g.w.Line("if err := %s; err != nil {", call)
	g.w.In()
	g.w.Line("return err")
	g.w.Out()
	g.w.Line("}")
}

// emitAssignGuard 生成 `if <lhs>, err = <call>; err != nil { return err }`。
func (g *Generator) emitAssignGuard(lhs, call string) {
	g.w.Line("if %s, err = %s; err != nil {", lhs, call)
	g.w.In()
	g.w.Line("return err")
	g.w.Out()
	g.w.Line("}")
}
