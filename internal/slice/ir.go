/*
--------------------------------
@Create 2026/12/02 11:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.1.0 2026/12/02 15:10
@Description Slice 3.4 中间表示（IR）
--------------------------------
IR 是 AST 经过解析+语义检查后的输出，供 codegen 使用。

IR 的目标：
  - 把 AST 中的 TypeRef 全部解析为 IRType（内建名、声明 ID、嵌套 sequence/dictionary）。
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
	// Sequences 顶层 sequence 声明。
	Sequences []*IRSequence
	// Dictionaries 顶层 dictionary 声明。
	Dictionaries []*IRDictionary
	// Consts 常量声明。
	Consts []*IRConst
}

// IRTypeKind 是 IRType 的种类。
type IRTypeKind int

const (
	// IRTypeBuiltin 内建类型（Name 为 bool/int/string 等）。
	IRTypeBuiltin IRTypeKind = iota
	// IRTypeNamed 具名类型（DeclID/DeclKind 指向声明）。
	IRTypeNamed
	// IRTypeSequence sequence<Elem>。
	IRTypeSequence
	// IRTypeDictionary dictionary<Key, Value>。
	IRTypeDictionary
)

// IRDeclKind 是具名类型所指声明的种类，codegen 据此决定 Go 类型形态。
type IRDeclKind int

const (
	// IRDeclUnknown 未知声明种类。
	IRDeclUnknown IRDeclKind = iota
	// IRDeclStruct struct 声明。
	IRDeclStruct
	// IRDeclEnum enum 声明。
	IRDeclEnum
	// IRDeclClass class 声明。
	IRDeclClass
	// IRDeclException exception 声明。
	IRDeclException
	// IRDeclInterface interface 声明。
	IRDeclInterface
	// IRDeclSequence 顶层 sequence 声明。
	IRDeclSequence
	// IRDeclDictionary 顶层 dictionary 声明。
	IRDeclDictionary
)

// IRType 是已解析的类型引用。
type IRType struct {
	// Kind 类型种类。
	Kind IRTypeKind
	// Name 内建类型名或具名类型的限定名（不含前导 "::"，形如 "Demo::Point"）。
	Name string
	// DeclID 仅 Kind==IRTypeNamed 时有效：声明的全局 ID。
	DeclID int
	// DeclKind 仅 Kind==IRTypeNamed 时有效：声明种类。
	DeclKind IRDeclKind
	// Elem 仅 Kind==IRTypeSequence 时有效：元素类型。
	Elem *IRType
	// Key 仅 Kind==IRTypeDictionary 时有效：键类型。
	Key *IRType
	// Value 仅 Kind==IRTypeDictionary 时有效：值类型。
	Value *IRType
}

// IREnum 是枚举的 IR。
type IREnum struct {
	// ID 全局类型 ID。
	ID int
	// Name 限定名。
	Name string
	// Width 编码宽度（字节）。
	Width int
	// Items 成员名与显式值（Value 为 -1 表示未显式赋值）。
	Items []IREnumItem
}

// IREnumItem 是枚举成员。
type IREnumItem struct {
	// Name 成员名。
	Name string
	// Value 成员值。
	Value int
}

// IRStruct 是结构体的 IR。
type IRStruct struct {
	ID     int
	Name   string
	Fields []*IRField
}

// IRField 是字段/参数的 IR。
type IRField struct {
	// ID 字段在所属类型内的序号。
	ID int
	// Name 字段名。
	Name string
	// Type 已解析的字段类型。
	Type *IRType
}

// IRClass 是类的 IR。
type IRClass struct {
	ID       int
	Name     string
	Abstract bool
	// Extends 父类全局类型 ID，-1 表示无继承。
	Extends int
	Fields  []*IRField
}

// IRException 是异常的 IR。
type IRException struct {
	ID   int
	Name string
	// Extends 父异常全局类型 ID，-1 表示直接继承 Ice::UserException。
	Extends int
	Fields  []*IRField
}

// IRSequence 是顶层 sequence 声明的 IR。
type IRSequence struct {
	ID   int
	Name string
	Elem *IRType
}

// IRDictionary 是顶层 dictionary 声明的 IR。
type IRDictionary struct {
	ID    int
	Name  string
	Key   *IRType
	Value *IRType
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
	Name string
	// ReturnType 返回类型；nil 表示 void。
	ReturnType *IRType
	InParams   []*IRField
	OutParams  []*IRField
	Throws     []int // 异常类型全局 ID
	Oneway     bool
	Idempotent bool
}

// IRConst 是常量的 IR。
type IRConst struct {
	Name  string
	Type  *IRType
	Value string
}

// BuildIR 从 AST + SemanticAnalyzer 构建 IR。
//
// 分三遍完成，保证前向引用可用：
//  1. 分配全局 ID，建立限定名 → ID 的索引；
//  2. 解析所有字段/参数/返回/元素类型为 IRType；
//  3. 解析 class/exception 的 extends 与 interface 的 bases。
//
// 示例：
//
//	ir := slice.BuildIR(ast.Module, sema)
//	for _, m := range ir.Modules { ... }
func BuildIR(mod *Module, sema *SemanticAnalyzer) *IR {
	ir := &IR{DeclTable: []string{}}
	if mod == nil {
		return ir
	}

	// Pass 1：分配 ID 并建立索引。
	ids := map[string]int{}
	kinds := map[string]IRDeclKind{}
	m := &IRModule{Name: mod.Name}

	for _, def := range mod.Definitions {
		switch d := def.(type) {
		case *Enum:
			fqn := qualify(mod.Name, d.Name)
			id := nextDeclID(ir, fqn)
			ids[fqn], kinds[fqn] = id, IRDeclEnum
			m.Enums = append(m.Enums, &IREnum{ID: id, Name: fqn})
		case *Struct:
			fqn := qualify(mod.Name, d.Name)
			id := nextDeclID(ir, fqn)
			ids[fqn], kinds[fqn] = id, IRDeclStruct
			m.Structs = append(m.Structs, &IRStruct{ID: id, Name: fqn})
		case *Class:
			fqn := qualify(mod.Name, d.Name)
			id := nextDeclID(ir, fqn)
			ids[fqn], kinds[fqn] = id, IRDeclClass
			m.Classes = append(m.Classes, &IRClass{ID: id, Name: fqn, Abstract: d.IsAbstract, Extends: -1})
		case *Exception:
			fqn := qualify(mod.Name, d.Name)
			id := nextDeclID(ir, fqn)
			ids[fqn], kinds[fqn] = id, IRDeclException
			m.Exceptions = append(m.Exceptions, &IRException{ID: id, Name: fqn, Extends: -1})
		case *Interface:
			fqn := qualify(mod.Name, d.Name)
			id := nextDeclID(ir, fqn)
			ids[fqn], kinds[fqn] = id, IRDeclInterface
			m.Interfaces = append(m.Interfaces, &IRInterface{ID: id, Name: fqn})
		case *Sequence:
			fqn := qualify(mod.Name, d.Name)
			id := nextDeclID(ir, fqn)
			ids[fqn], kinds[fqn] = id, IRDeclSequence
			m.Sequences = append(m.Sequences, &IRSequence{ID: id, Name: fqn})
		case *Dictionary:
			fqn := qualify(mod.Name, d.Name)
			id := nextDeclID(ir, fqn)
			ids[fqn], kinds[fqn] = id, IRDeclDictionary
			m.Dictionaries = append(m.Dictionaries, &IRDictionary{ID: id, Name: fqn})
		case *Const:
			m.Consts = append(m.Consts, &IRConst{Name: d.Name})
		}
	}
	ir.Modules = append(ir.Modules, m)

	// Pass 2：填充类型引用。
	r := &irResolver{module: mod.Name, ids: ids, kinds: kinds}

	var nEnum, nStruct, nClass, nException, nInterface, nSequence, nDictionary int
	for _, def := range mod.Definitions {
		switch d := def.(type) {
		case *Enum:
			fillEnum(m.Enums[nEnum], d)
			nEnum++
		case *Struct:
			m.Structs[nStruct].Fields = irFields(d.Fields, r)
			nStruct++
		case *Class:
			c := m.Classes[nClass]
			c.Fields = irFields(d.Fields, r)
			if d.Extends != nil {
				c.Extends = r.resolveExtends(d.Extends)
			}
			nClass++
		case *Exception:
			e := m.Exceptions[nException]
			e.Fields = irFields(d.Fields, r)
			if d.Extends != nil {
				e.Extends = r.resolveExtends(d.Extends)
			}
			nException++
		case *Interface:
			iface := m.Interfaces[nInterface]
			for _, b := range d.Bases {
				if bid := r.resolveExtends(b); bid >= 0 {
					iface.Bases = append(iface.Bases, bid)
				}
			}
			for _, op := range d.Operations {
				io := &IROperation{Name: op.Name, Oneway: op.Oneway, Idempotent: op.Idempotent}
				if op.ReturnType != nil {
					io.ReturnType = r.resolve(op.ReturnType)
				}
				io.InParams = irParams(op.InParams, r)
				io.OutParams = irParams(op.OutParams, r)
				for _, t := range op.Throws {
					if tid := r.resolveExtends(t); tid >= 0 {
						io.Throws = append(io.Throws, tid)
					}
				}
				iface.Operations = append(iface.Operations, io)
			}
			nInterface++
		case *Sequence:
			m.Sequences[nSequence].Elem = r.resolve(d.Elem)
			nSequence++
		case *Dictionary:
			dd := m.Dictionaries[nDictionary]
			dd.Key = r.resolve(d.Key)
			dd.Value = r.resolve(d.Value)
			nDictionary++
		case *Const:
			for _, c := range m.Consts {
				if c.Name == d.Name {
					c.Type = r.resolve(d.Type)
					c.Value = d.Value
					break
				}
			}
		}
	}
	return ir
}

// qualify 返回 "Module::Name" 形式的限定名。
func qualify(module, name string) string {
	if len(name) >= 2 && name[:2] == "::" {
		return name[2:]
	}
	if module == "" {
		return name
	}
	return module + "::" + name
}

// nextDeclID 为声明分配全局整数 ID。
func nextDeclID(ir *IR, name string) int {
	ir.DeclTable = append(ir.DeclTable, name)
	return len(ir.DeclTable) - 1
}

// fillEnum 填充枚举成员（显式值与隐式递增）。
func fillEnum(item *IREnum, e *Enum) {
	maxVal := 0
	next := 0
	for _, it := range e.Items {
		v := next
		if it.Value != nil {
			v = *it.Value
		}
		item.Items = append(item.Items, IREnumItem{Name: it.Name, Value: v})
		next = v + 1
		if v > maxVal {
			maxVal = v
		}
	}
	item.Width = EnumWidth(maxVal)
}

// irFields 把 AST 字段列表转换为 IR 字段列表。
func irFields(fields []*Field, r *irResolver) []*IRField {
	out := make([]*IRField, 0, len(fields))
	for i, f := range fields {
		out = append(out, &IRField{ID: i, Name: f.Name, Type: r.resolve(f.Type)})
	}
	return out
}

// irParams 把 AST 参数列表转换为 IR 字段列表。
func irParams(params []*Param, r *irResolver) []*IRField {
	out := make([]*IRField, 0, len(params))
	for i, p := range params {
		out = append(out, &IRField{ID: i, Name: p.Name, Type: r.resolve(p.Type)})
	}
	return out
}

// irResolver 负责把 TypeRef 解析为 IRType。
type irResolver struct {
	module string
	ids    map[string]int
	kinds  map[string]IRDeclKind
}

// resolve 把 TypeRef 解析为 IRType；未解析的具名类型返回 IRDeclUnknown。
func (r *irResolver) resolve(t *TypeRef) *IRType {
	if t == nil {
		return nil
	}
	switch t.Kind {
	case KindBuiltin:
		return &IRType{Kind: IRTypeBuiltin, Name: t.Name, DeclID: -1}
	case KindNamed:
		fqn := NormalizeTypeName(t.Name, r.module)
		id, ok := r.ids[fqn]
		if !ok {
			return &IRType{Kind: IRTypeNamed, Name: fqn, DeclID: -1, DeclKind: IRDeclUnknown}
		}
		return &IRType{Kind: IRTypeNamed, Name: fqn, DeclID: id, DeclKind: r.kinds[fqn]}
	case KindSequence:
		var elem *IRType
		if len(t.Params) > 0 {
			elem = r.resolve(t.Params[0])
		}
		return &IRType{Kind: IRTypeSequence, Elem: elem, DeclID: -1}
	case KindDictionary:
		var key, val *IRType
		if len(t.Params) > 0 {
			key = r.resolve(t.Params[0])
		}
		if len(t.Params) > 1 {
			val = r.resolve(t.Params[1])
		}
		return &IRType{Kind: IRTypeDictionary, Key: key, Value: val, DeclID: -1}
	case KindProxy:
		return &IRType{Kind: IRTypeBuiltin, Name: "Object", DeclID: -1}
	}
	return &IRType{Kind: IRTypeBuiltin, Name: t.Name, DeclID: -1}
}

// resolveExtends 解析继承/基接口/throws 的限定名到声明 ID；无法解析返回 -1。
func (r *irResolver) resolveExtends(t *TypeRef) int {
	if t == nil || t.Kind != KindNamed {
		return -1
	}
	fqn := NormalizeTypeName(t.Name, r.module)
	if id, ok := r.ids[fqn]; ok {
		return id
	}
	return -1
}
