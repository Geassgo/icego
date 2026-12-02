/*
--------------------------------
@Create 2026/12/02 16:00
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 16:00
@Description slice2go 代码生成：类型注册
--------------------------------
本文件生成 RegisterTypes(c *ice.Communicator)，把本包所有用户异常登记到运行时。

登记后，服务端返回的用户异常会解码为生成的具体 Go 类型，
可用 errors.As 匹配：

	err := prx.Greet(ctx, "x")
	var ge *GreetError
	if errors.As(err, &ge) { ... }

M2 仅注册 exception；class（Value）注册随 M3 的对象图一起启用。
*/

package gen

// emitRegistry 生成 RegisterTypes 函数。
func (g *Generator) emitRegistry() {
	g.w.Line("// RegisterTypes 注册本包所有 Slice 用户异常元数据。")
	g.w.Line("func RegisterTypes(c *ice.Communicator) {")
	g.w.In()
	for _, e := range g.mod.Exceptions {
		name := TypeName(e.Name)
		g.w.Line("c.RegisterException(ice.ExceptionMeta{")
		g.w.In()
		g.w.Line("TypeID: %s,", TypeIDConstName(name))
		g.w.Line("New:    func() ice.UserException { return &%s{} },", name)
		g.w.Line("ReadFields: func(v ice.UserException, d *ice.Decoder) error {")
		g.w.In()
		g.w.Line("e := v.(*%s)", name)
		g.w.Line("var err error")
		g.w.Line("_ = err")
		for _, f := range g.exceptionFieldChain(e) {
			g.emitReadValue(f.Type, "e."+Exported(f.Name))
		}
		g.w.Line("return nil")
		g.w.Out()
		g.w.Line("},")
		g.w.Out()
		g.w.Line("})")
	}
	g.w.Out()
	g.w.Line("}")
}
