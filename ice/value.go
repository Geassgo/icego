/*
--------------------------------
@Create 2026/12/02 15:20
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 15:20
@Description Slice class 值接口与用户异常注册表
--------------------------------
本文件提供代码生成产物依赖的运行时契约：

  - Value：Slice class 实例的公共接口（M2 先提供接口与注册表，对象图在 M3 完善）。
  - UserException：Slice exception 实例的公共接口。
  - UserExceptionBase：生成异常结构体嵌入的空基类。
  - ExceptionMeta / ValueMeta：解码时按 type ID 构造具体 Go 类型的元数据。
  - Communicator.RegisterException / RegisterValue：注册元数据。

生成代码只依赖本文件的导出符号，不导入 internal/*。

示例：

	comm, _ := ice.NewCommunicator()
	demo.RegisterTypes(comm)
	// 之后收到 ::Demo::GreetError 时会解码为 *demo.GreetError
*/

package ice

// Value 是所有 Slice class 实例的公共接口。
//
// 生成代码为每个 class 产生一个实现该接口的结构体。
type Value interface {
	// IceTypeID 返回 Slice 类型 ID，例如 "::Demo::Node"。
	IceTypeID() string
	// IceMarshal 把实例字段写入编码器。
	IceMarshal(e *Encoder) error
	// IceUnmarshal 从解码器读取实例字段。
	IceUnmarshal(d *Decoder) error
}

// UserException 是所有 Slice 用户异常的公共接口。
//
// 生成代码为每个 exception 产生一个实现该接口的结构体；
// 由于要求可被 errors.As 匹配，接口必须实现 error。
type UserException interface {
	error
	// IceTypeID 返回 Slice 类型 ID，例如 "::Demo::GreetError"。
	IceTypeID() string
}

// UserExceptionBase 是生成异常结构体嵌入的空基类。
//
// 嵌入它只是为了满足 IceTypeID 的默认实现；
// 生成类型会定义自己的 IceTypeID 与 Error 方法，从而覆盖默认实现。
type UserExceptionBase struct{}

// IceTypeID 返回空字符串；生成类型会覆盖为具体类型 ID。
func (UserExceptionBase) IceTypeID() string { return "" }

// ExceptionMeta 描述一个用户异常的运行时元数据。
type ExceptionMeta struct {
	// TypeID Slice 类型 ID，例如 "::Demo::GreetError"。
	TypeID string
	// New 构造该异常的空实例。
	New func() UserException
	// ReadFields 从解码器读取该异常自身字段（不含基类字段）。
	ReadFields func(v UserException, d *Decoder) error
}

// ValueMeta 描述一个 Slice class 的运行时元数据。
type ValueMeta struct {
	// TypeID Slice 类型 ID，例如 "::Demo::Node"。
	TypeID string
	// New 构造该 class 的空实例。
	New func() Value
	// ReadFields 从解码器读取该 class 自身字段（不含基类字段）。
	ReadFields func(v Value, d *Decoder) error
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

// RegisterValue 注册 Slice class 元数据。
//
// M2 仅保存元数据，对象图解码在 M3 启用。
func (c *Communicator) RegisterValue(meta ValueMeta) {
	if c == nil || meta.TypeID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.values == nil {
		c.values = make(map[string]ValueMeta)
	}
	c.values[meta.TypeID] = meta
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

// lookupValue 按类型 ID 查找 class 元数据。
func (c *Communicator) lookupValue(typeID string) (ValueMeta, bool) {
	if c == nil {
		return ValueMeta{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	meta, ok := c.values[typeID]
	return meta, ok
}
