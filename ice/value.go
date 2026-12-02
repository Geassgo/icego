/*
--------------------------------
@Create 2026/12/02 15:20
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.1.0 2026/12/02 18:10
@Description Slice class 值接口与用户异常/类型注册表
--------------------------------
本文件提供代码生成产物依赖的运行时契约：

  - Value：Slice class 实例的公共接口，支持继承链切片读写与基类访问。
  - UserException：Slice exception 实例的公共接口。
  - UserExceptionBase：生成异常结构体嵌入的空基类。
  - ExceptionMeta / ClassMeta：解码时按 type ID 构造具体 Go 类型的元数据。
  - Communicator.RegisterException / RegisterClass：注册元数据。

生成代码只依赖本文件的导出符号，不导入 internal/*。

示例：

	comm, _ := ice.NewCommunicator()
	demo.RegisterTypes(comm)
	// 之后收到 ::Demo::Node 时会解码为 *demo.NodeData
*/

package ice

// Value 是所有 Slice class 实例的公共接口。
//
// 生成代码为每个 class 产生一个实现该接口的结构体（形如 XxxData），
// 并为该 class 生成一个嵌入本接口的 Go 接口（形如 Xxx）。
//
// 实现要求：Value 的具体类型必须是指针，且可作为 map 键（生成代码满足该要求）。
type Value interface {
	// IceTypeID 返回该实例最派生 Slice 类型 ID，例如 "::Demo::Node"。
	IceTypeID() string
	// IceMarshalSlices 按 derived → base 顺序写入本实例的全部 slice。
	//
	// 每个 slice 的写入顺序为：类型 ID 标记(bool) + StartSlice(typeID) + 字段 + EndSlice。
	// 运行时负责在实例末尾补写 ::Ice::Object 结束 slice 与对象表。
	IceMarshalSlices(e *Encoder) error
	// IceBase 返回本实例中类型 ID 为 typeID 的嵌入基类值；不存在时返回 nil。
	//
	// 运行时读取基类 slice 时需要拿到对应的嵌入结构体，
	// 因此每个生成类型都必须正确实现本方法（自身类型返回自身）。
	IceBase(typeID string) Value
}

// UserException 是所有 Slice 用户异常的公共接口。
//
// 生成代码为每个 exception 产生一个实现该接口的结构体；
// 由于要求可被 errors.As 匹配，接口必须实现 error。
type UserException interface {
	error
	// IceTypeID 返回 Slice 类型 ID，例如 "::Demo::GreetError"。
	IceTypeID() string
	// IceBase 返回本实例中类型 ID 为 typeID 的嵌入基类异常；不存在时返回 nil。
	//
	// 运行时读取多级异常 slice 时需要拿到对应的嵌入结构体。
	IceBase(typeID string) UserException
}

// UserExceptionBase 是生成异常结构体嵌入的空基类。
//
// 嵌入它只是为了满足 IceTypeID/IceBase 的默认实现；
// 生成类型会定义自己的 IceTypeID、IceBase 与 Error 方法，从而覆盖默认实现。
type UserExceptionBase struct{}

// IceTypeID 返回空字符串；生成类型会覆盖为具体类型 ID。
func (UserExceptionBase) IceTypeID() string { return "" }

// IceBase 返回 nil；生成类型会覆盖为具体基类查找。
func (UserExceptionBase) IceBase(string) UserException { return nil }

// ExceptionMeta 描述一个用户异常的运行时元数据。
type ExceptionMeta struct {
	// TypeID Slice 类型 ID，例如 "::Demo::GreetError"。
	TypeID string
	// New 构造该异常的空实例。
	New func() UserException
	// ReadFields 从解码器读取该异常自身字段（不含基类字段）。
	ReadFields func(v UserException, d *Decoder) error
	// BaseTypeID 直接基类异常类型 ID；没有基类时为空字符串。
	BaseTypeID string
}

// ClassMeta 描述一个 Slice class 的运行时元数据。
//
// 读取 class 实例时，运行时按 slice 中的类型 ID 查找本元数据：
//   - 首次遇到已知类型时用 New 构造实例；
//   - 每个已知 slice 用 ReadFields 填充该层字段；
//   - 未知 slice 按长度跳过，实现“切片到最近已知基类”。
type ClassMeta struct {
	// TypeID Slice 类型 ID，例如 "::Demo::Node"。
	TypeID string
	// New 构造该 class 的空实例。
	New func() Value
	// ReadFields 从解码器读取该 class 自身字段（不含基类字段）。
	ReadFields func(v Value, d *Decoder) error
	// BaseTypeID 直接基类类型 ID；没有基类时为空字符串。
	BaseTypeID string
}

// RegisterException 注册用户异常元数据。
//
// 参数：
//   - meta：异常类型 ID、构造函数与字段读取函数。
//
// 示例：
//
//	comm.RegisterException(ice.ExceptionMeta{
//	    TypeID: "::Demo::GreetError",
//	    New:    func() ice.UserException { return &GreetError{} },
//	    ReadFields: func(v ice.UserException, d *ice.Decoder) error {
//	        e := v.(*GreetError)
//	        var err error
//	        e.Reason, err = d.ReadString()
//	        return err
//	    },
//	})
func (c *Communicator) RegisterException(meta ExceptionMeta) {
	if c == nil || meta.TypeID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.exceptions == nil {
		c.exceptions = make(map[string]ExceptionMeta)
	}
	c.exceptions[meta.TypeID] = meta
}

// RegisterClass 注册 Slice class 元数据。
//
// 参数：
//   - meta：class 类型 ID、构造函数、字段读取函数与基类类型 ID。
//
// 生成代码的 RegisterTypes 会自动调用本方法。
func (c *Communicator) RegisterClass(meta ClassMeta) {
	if c == nil || meta.TypeID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.classes == nil {
		c.classes = make(map[string]ClassMeta)
	}
	c.classes[meta.TypeID] = meta
}

// lookupException 按类型 ID 查找异常元数据。
func (c *Communicator) lookupException(typeID string) (ExceptionMeta, bool) {
	if c == nil {
		return ExceptionMeta{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	meta, ok := c.exceptions[typeID]
	return meta, ok
}

// lookupClass 按类型 ID 查找 class 元数据。
func (c *Communicator) lookupClass(typeID string) (ClassMeta, bool) {
	if c == nil {
		return ClassMeta{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	meta, ok := c.classes[typeID]
	return meta, ok
}
