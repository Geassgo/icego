/*
--------------------------------
@Create 2026/12/02 16:00
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.1.0 2026/12/02 18:30
@Description slice2go 代码生成：类型注册
--------------------------------
本文件生成 RegisterTypes(c *ice.Communicator)，把本包所有用户异常与 class 登记到运行时。

登记后，服务端返回的用户异常会解码为生成的具体 Go 类型，
可用 errors.As 匹配：

	err := prx.Greet(ctx, "x")
	var ge *GreetError
	if errors.As(err, &ge) { ... }

class 登记包含 TypeID、构造函数、自身字段读取函数与直接基类 TypeID，
运行时据此构造对象图并处理未知派生类型的切片。
*/

package gen

// emitRegistry 生成 RegisterTypes 函数。
func (g *Generator) emitRegistry() {
	g.w.Line("// RegisterTypes 注册本包所有 Slice 用户异常与 class 元数据。")
	g.w.Line("func RegisterTypes(c *ice.Communicator) {")
	g.w.In()
	for _, e := range g.mod.Exceptions {
		name := TypeName(e.Name)
		baseTypeID := ""
		if parent := g.exceptionByID(e.Extends); parent != nil {
			baseTypeID = TypeIDConstName(TypeName(parent.Name))
		}
		g.w.Line("c.RegisterException(ice.ExceptionMeta{")
		g.w.In()
		g.w.Line("TypeID: %s,", TypeIDConstName(name))
		g.w.Line("New:    func() ice.UserException { return &%s{} },", name)
		g.w.Line("ReadFields: func(v ice.UserException, d *ice.Decoder) error {")
		g.w.In()
		if len(e.Fields) > 0 {
			g.w.Line("e := v.(*%s)", name)
			g.w.Line("var err error")
			g.w.Line("_ = err")
			for _, f := range e.Fields {
				g.emitReadValue(f.Type, "e."+Exported(f.Name))
			}
		}
		g.w.Line("return nil")
		g.w.Out()
		g.w.Line("},")
		if baseTypeID == "" {
			g.w.Line("BaseTypeID: \"\",")
		} else {
			g.w.Line("BaseTypeID: %s,", baseTypeID)
		}
		g.w.Out()
		g.w.Line("})")
	}

	for _, c := range g.mod.Classes {
		name := TypeName(c.Name)
		data := ClassDataName(name)
		baseTypeID := ""
		if parent := g.classByID(c.Extends); parent != nil {
			baseTypeID = TypeIDConstName(TypeName(parent.Name))
		}
		g.w.Line("c.RegisterClass(ice.ClassMeta{")
		g.w.In()
		g.w.Line("TypeID: %s,", TypeIDConstName(name))
		g.w.Line("New:    func() ice.Value { return &%s{} },", data)
		g.w.Line("ReadFields: func(v ice.Value, d *ice.Decoder) error {")
		g.w.In()
		if len(c.Fields) > 0 {
			g.w.Line("obj := v.(*%s)", data)
			g.w.Line("var err error")
			g.w.Line("_ = err")
			for _, f := range c.Fields {
				g.emitReadValue(f.Type, "obj."+Exported(f.Name))
			}
		}
		g.w.Line("return nil")
		g.w.Out()
		g.w.Line("},")
		if baseTypeID == "" {
			g.w.Line("BaseTypeID: \"\",")
		} else {
			g.w.Line("BaseTypeID: %s,", baseTypeID)
		}
		g.w.Out()
		g.w.Line("})")
	}
	g.w.Out()
	g.w.Line("}")
}
