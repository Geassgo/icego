/*
--------------------------------
@Create 2026/12/02 11:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 11:40
@Description Slice 3.4 中间表示（IR）
--------------------------------
IR 是 AST 经过解析+语义检查后的输出，供 codegen 使用。

IR 的目标：
  - 把 AST 中的 TypeRef 全部解析为具体的 DeclID（限定名整数 ID）。
  - 给 codegen 提供稳定的遍历顺序：按 module 分组，每个 module 内按类型声明顺序。
  - 给操作参数分配稳定的调用序号。

codegen 依赖 IR，不依赖 AST/sema 的内部结构，这样 AST 内部如何改都不影响下游。
*/

package slice

// IR 是编译的最终中间表示。
type IR struct {
	// Modules 全部 module 的 IR（v1 通常一个文件一个 module）。
	Modules []*IRModule
	// DeclTable 限定名 → 全局整数 ID。
	DeclTable []string // 索引即 ID
}

// IRModule 是单个 module 的 IR。
type IRModule struct {
	Name string
	// Enums 枚举类型。
	Enums []*IREnum
	// Structs 结构体类型。
	Structs []*IRStruct
	// Classes 类类型（Slice class，支持继承与实例 ID）。
	Classes []*IRClass
	// Exceptions 异常类型。
	Exceptions []*IRException
	// Interfaces 接口类型。
	Interfaces []*IRInterface
	// Consts 常量声明。
	Consts []*IRConst
}

// IREnum 是枚举的 IR。
type IREnum struct {
	ID    int    // 全局类型 ID
	Name  string // 限定名
	Width int    // 编码宽度（字节）
	Items []string
}

// IRStruct 是结构体的 IR。
type IRStruct struct {
	ID     int
	Name   string
	Fields []*IRField
}

// IRField 是字段的 IR。
type IRField struct {
	ID        int // 字段在所属类型内的序号
	Name      string
	TypeID    int  // 引用类型的全局 ID（内建类型用 BuiltinTypeID 表）
	IsBuiltin bool // TypeID 是否是内建类型
}

// IRClass 是类的 IR。
type IRClass struct {
	ID       int
	Name     string
	Abstract bool
	Extends  int // 父类全局类型 ID，-1 表示无继承
	Fields   []*IRField
}

// IRException 是异常的 IR。
type IRException struct {
	ID      int
	Name    string
	Extends int // 父异常全局类型 ID，-1 表示 Ice::UserException
	Fields  []*IRField
}

// IRInterface 是接口的 IR。
type IRInterface struct {
	ID         int
	Name       string
	Bases      []int // 基接口全局类型 ID
	Operations []*IROperation
}

// IROperation 是操作的 IR。
type IROperation struct {
	Name       string
	ReturnType int
	InParams   []*IRField
	OutParams  []*IRField
	Throws     []int // 异常类型全局 ID
	Oneway     bool
	Idempotent bool
}

// IRConst 是常量的 IR。
type IRConst struct {
	Name  string
	Type  int
	Value string
}

// BuildIR 从 AST + SemanticAnalyzer 构建 IR。
//
// SemanticAnalyzer 提供已解析好的类型表；
// BuildIR 按模块遍历，为每个声明分配全局 ID。
func BuildIR(mod *Module, sema *SemanticAnalyzer) *IR {
	ir := &IR{DeclTable: []string{}}
	m := &IRModule{Name: mod.Name}
	for _, def := range mod.Definitions {
		switch d := def.(type) {
		case *Enum:
			m.Enums = append(m.Enums, buildEnumIR(ir, mod.Name, d))
		case *Struct:
			m.Structs = append(m.Structs, buildStructIR(ir, mod.Name, d))
		case *Class:
			m.Classes = append(m.Classes, buildClassIR(ir, mod.Name, d))
		case *Exception:
			m.Exceptions = append(m.Exceptions, buildExceptionIR(ir, mod.Name, d))
		case *Interface:
			m.Interfaces = append(m.Interfaces, buildInterfaceIR(ir, mod.Name, d))
		case *Const:
			m.Consts = append(m.Consts, &IRConst{Name: d.Name, Value: d.Value})
		}
	}
	ir.Modules = append(ir.Modules, m)
	return ir
}

// nextID 为声明分配全局整数 ID。
func nextDeclID(ir *IR, name string) int {
	ir.DeclTable = append(ir.DeclTable, name)
	return len(ir.DeclTable) - 1
}

func buildEnumIR(ir *IR, mod string, e *Enum) *IREnum {
	id := nextDeclID(ir, mod+"::"+e.Name)
	maxVal := 0
	for _, it := range e.Items {
		if it.Value != nil && *it.Value > maxVal {
			maxVal = *it.Value
		}
	}
	items := make([]string, len(e.Items))
	for i, it := range e.Items {
		items[i] = it.Name
	}
	return &IREnum{ID: id, Name: mod + "::" + e.Name, Width: EnumWidth(maxVal), Items: items}
}

func buildStructIR(ir *IR, mod string, st *Struct) *IRStruct {
	id := nextDeclID(ir, mod+"::"+st.Name)
	fields := make([]*IRField, len(st.Fields))
	for i, f := range st.Fields {
		fields[i] = &IRField{ID: i, Name: f.Name}
	}
	return &IRStruct{ID: id, Name: mod + "::" + st.Name, Fields: fields}
}

func buildClassIR(ir *IR, mod string, c *Class) *IRClass {
	id := nextDeclID(ir, mod+"::"+c.Name)
	cls := &IRClass{ID: id, Name: mod + "::" + c.Name, Abstract: c.IsAbstract, Extends: -1}
	if c.Extends != nil {
		cls.Extends = -2 // 运行时解析
	}
	for i, f := range c.Fields {
		cls.Fields = append(cls.Fields, &IRField{ID: i, Name: f.Name})
	}
	return cls
}

func buildExceptionIR(ir *IR, mod string, ex *Exception) *IRException {
	id := nextDeclID(ir, mod+"::"+ex.Name)
	e := &IRException{ID: id, Name: mod + "::" + ex.Name, Extends: -1}
	if ex.Extends != nil {
		e.Extends = -2
	}
	for i, f := range ex.Fields {
		e.Fields = append(e.Fields, &IRField{ID: i, Name: f.Name})
	}
	return e
}

func buildInterfaceIR(ir *IR, mod string, i *Interface) *IRInterface {
	id := nextDeclID(ir, mod+"::"+i.Name)
	iface := &IRInterface{ID: id, Name: mod + "::" + i.Name}
	for _, op := range i.Operations {
		io := &IROperation{Name: op.Name, Oneway: op.Oneway, Idempotent: op.Idempotent}
		for j, p := range op.InParams {
			io.InParams = append(io.InParams, &IRField{ID: j, Name: p.Name})
		}
		for j, p := range op.OutParams {
			io.OutParams = append(io.OutParams, &IRField{ID: j, Name: p.Name})
		}
		if op.ReturnType != nil {
			io.ReturnType = -2
		}
		if op.Oneway {
			io.ReturnType = -1
		}
		iface.Operations = append(iface.Operations, io)
	}
	return iface
}
