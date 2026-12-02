/*
--------------------------------
@Create 2026/12/02 15:55
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 15:55
@Description slice2go 代码生成：类型化 Proxy
--------------------------------
本文件为每个 Slice interface 生成：

  - type GreeterPrx struct { ice.Proxy }
  - NewGreeterPrx(p ice.Proxy) *GreeterPrx
  - 每个操作的方法（含参数编解码闭包）
  - CheckGreeterPrx(ctx, p) 用于向下转型

返回值映射（v1 固定）：

	void op()                 → error
	T op()                    → (T, error)
	void op(out T x)          → (T, error)
	T op(out U u)             → (*OpResult, error)
	void op(out T x, out U y) → (*OpResult, error)

示例：

	greeter := demo.NewGreeterPrx(p)
	msg, err := greeter.Greet(ctx, "world")
*/

package gen

import (
	"github.com/Geassgo/icego/internal/slice"
)

// emitProxies 生成所有 interface 对应的 Prx 与 Check 函数。
func (g *Generator) emitProxies() {
	for _, iface := range g.mod.Interfaces {
		g.emitProxy(iface)
	}
}

// emitProxy 生成单个接口的 Proxy 类型与方法。
func (g *Generator) emitProxy(iface *slice.IRInterface) {
	typeName := TypeName(iface.Name)
	prx := PrxName(typeName)

	g.w.Line("// %s 是 Slice 接口 %s 的客户端代理。", prx, iface.Name)
	g.w.Line("type %s struct {", prx)
	g.w.In()
	g.w.Line("ice.Proxy")
	g.w.Out()
	g.w.Line("}")
	g.w.Blank()

	g.w.Line("// New%s 包装 ice.Proxy 为 %s。", prx, prx)
	g.w.Line("func New%s(p ice.Proxy) *%s {", prx, prx)
	g.w.In()
	g.w.Line("return &%s{Proxy: p}", prx)
	g.w.Out()
	g.w.Line("}")
	g.w.Blank()

	for _, op := range iface.Operations {
		g.emitOperation(prx, op)
	}

	g.w.Line("// Check%s 校验 p 是否实现了 %s，成功时返回包装后的代理。", prx, iface.Name)
	g.w.Line("func Check%s(ctx context.Context, p ice.Proxy) (*%s, bool, error) {", prx, prx)
	g.w.In()
	g.w.Line("ok, err := p.IceIsA(ctx, %s)", TypeIDConstName(typeName))
	g.w.Line("if err != nil || !ok {")
	g.w.In()
	g.w.Line("return nil, false, err")
	g.w.Out()
	g.w.Line("}")
	g.w.Line("return New%s(p), true, nil", prx)
	g.w.Out()
	g.w.Line("}")
	g.w.Blank()
}

// operationOutput 描述一个操作输出值在 Go 方法中的位置。
type operationOutput struct {
	// varName 局部变量名。
	varName string
	// fieldName 结果结构体字段名（仅多输出时使用）。
	fieldName string
	// typ 输出类型。
	typ *slice.IRType
}

// operationOutputs 收集操作的输出（返回值在前，out 参数在后）。
func operationOutputs(op *slice.IROperation) []operationOutput {
	var outs []operationOutput
	if op.ReturnType != nil {
		outs = append(outs, operationOutput{varName: "ret", fieldName: "Return", typ: op.ReturnType})
	}
	for _, p := range op.OutParams {
		outs = append(outs, operationOutput{
			varName:   Unexported(p.Name),
			fieldName: Exported(p.Name),
			typ:       p.Type,
		})
	}
	return outs
}

// emitOperation 生成单个操作方法。
func (g *Generator) emitOperation(prx string, op *slice.IROperation) {
	method := Exported(op.Name)
	outs := operationOutputs(op)
	resultType := method + "Result"

	// 多输出时先生成结果结构体。
	if len(outs) > 1 {
		g.w.Line("// %s 是操作 %s 的多返回值结果。", resultType, op.Name)
		g.w.Line("type %s struct {", resultType)
		g.w.In()
		for _, o := range outs {
			g.w.Line("// %s 是输出值。", o.fieldName)
			g.w.Line("%s %s", o.fieldName, g.goType(o.typ))
		}
		g.w.Out()
		g.w.Line("}")
		g.w.Blank()
	}

	// 方法签名。
	params := "ctx context.Context"
	for _, p := range op.InParams {
		params += ", " + Unexported(p.Name) + " " + g.goType(p.Type)
	}
	var retSig string
	switch len(outs) {
	case 0:
		retSig = "error"
	case 1:
		retSig = "(" + g.goType(outs[0].typ) + ", error)"
	default:
		retSig = "(*" + resultType + ", error)"
	}

	g.w.Line("// %s 调用远端操作 %q。", method, op.Name)
	if op.Oneway {
		g.w.Line("// 该操作为 oneway：仅表示发送是否成功。")
	}
	g.w.Line("func (p *%s) %s(%s) %s {", prx, method, params, retSig)
	g.w.In()

	// 输出变量声明。
	for _, o := range outs {
		if len(outs) == 1 {
			g.w.Line("var %s %s", o.varName, g.goType(o.typ))
		}
	}
	if len(outs) > 1 {
		g.w.Line("var res %s", resultType)
	}

	// 编码回调。
	encArg := "nil"
	if len(op.InParams) > 0 {
		encArg = "func(e *ice.Encoder) error {"
		g.w.Line("encode := %s", encArg)
		g.w.In()
		for _, p := range op.InParams {
			g.emitWriteValue(p.Type, Unexported(p.Name))
		}
		g.w.Line("return nil")
		g.w.Out()
		g.w.Line("}")
		encArg = "encode"
	}

	// 解码回调。
	decArg := "nil"
	if len(outs) > 0 {
		decArg = "func(d *ice.Decoder) error {"
		g.w.Line("decode := %s", decArg)
		g.w.In()
		g.w.Line("var err error")
		g.w.Line("_ = err")
		for _, o := range outs {
			target := o.varName
			if len(outs) > 1 {
				target = "res." + o.fieldName
			}
			g.emitReadValue(o.typ, target)
		}
		g.w.Line("return nil")
		g.w.Out()
		g.w.Line("}")
		decArg = "decode"
	}

	mode := "ice.ModeNormal"
	if op.Idempotent {
		mode = "ice.ModeIdempotent"
	}

	switch len(outs) {
	case 0:
		g.w.Line("return p.Proxy.Invoke(ctx, %q, %s, %s, %s)", op.Name, mode, encArg, decArg)
	case 1:
		g.w.Line("err := p.Proxy.Invoke(ctx, %q, %s, %s, %s)", op.Name, mode, encArg, decArg)
		g.w.Line("return %s, err", outs[0].varName)
	default:
		g.w.Line("err := p.Proxy.Invoke(ctx, %q, %s, %s, %s)", op.Name, mode, encArg, decArg)
		g.w.Line("return &res, err")
	}
	g.w.Out()
	g.w.Line("}")
	g.w.Blank()
}
