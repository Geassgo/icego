/*
--------------------------------
@Create 2026/12/01 21:26
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:26
@Description 实现 Ice Encoding 1.0 的编码器
--------------------------------
Encoder 负责把 Slice 数据写为 Ice 1.0 字节流，支持：

- 基础类型：bool、byte、short、int、long、float、double、string；
- size 紧凑长度；
- Encapsulation 头预留与长度回填；
- Exception/Class 的 slice 长度回填；
- enum 的 1.0 宽度编码。

典型用法：

	e := ice.NewEncoder(ice.Encoding10)
	if err := e.WriteString("hello"); err != nil {
	    return err
	}
	data := e.Bytes()

生成的代码只依赖这些公开方法；协议与连接逻辑不在此文件内。
*/

package ice

import (
	"math"

	"github.com/Geassgo/icego/internal/wire"
)

// Encoder 是 Ice 1.0 编码器。
//
// 字段说明：
//   - w：底层小端写缓冲；
//   - version：本次编码使用的版本；
//   - encapStart/encapActive：当前 Encapsulation 的起始偏移与状态；
//   - sliceStart/sliceActive：当前 slice 的长度字段偏移与状态；
//   - classStarted/classIDs/classPending/classNextID：当前 Encapsulation 内的 class 实例表。
type Encoder struct {
	w *wire.Writer

	version EncodingVersion

	encapStart  int
	encapActive bool

	sliceStart  int
	sliceActive bool

	// classStarted 表示本 Encapsulation 内出现过 class 引用（含空引用）。
	classStarted bool
	// classIDs 实例 → 实例 ID。
	classIDs map[Value]int32
	// classPending 本轮回次待写出的实例。
	classPending []Value
	// classNextID 下一个可用实例 ID，从 1 开始。
	classNextID int32
}

// NewEncoder 创建一个使用指定编码版本的 Encoder。
//
// 参数：
//   - version：编码版本；v1 仅完整支持 ice.Encoding10。
//
// 示例：
//
//	e := ice.NewEncoder(ice.Encoding10)
func NewEncoder(version EncodingVersion) *Encoder {
	return &Encoder{
		w:       wire.NewWriter(),
		version: version,
	}
}

// Version 返回当前编码版本。
func (e *Encoder) Version() EncodingVersion {
	return e.version
}

// Len 返回当前已写入的字节数。
func (e *Encoder) Len() int {
	return e.w.Len()
}

// Bytes 返回编码结果。
//
// 返回的切片与 Encoder 共享内存；继续写入可能使旧切片失效。
func (e *Encoder) Bytes() []byte {
	return e.w.Bytes()
}

// Reset 清空编码结果与内部状态，便于复用 Encoder。
func (e *Encoder) Reset() {
	e.w.Reset()
	e.encapStart = 0
	e.encapActive = false
	e.sliceStart = 0
	e.sliceActive = false
	e.resetClassState()
}

// resetClassState 清空当前 Encapsulation 的 class 实例表。
func (e *Encoder) resetClassState() {
	e.classStarted = false
	e.classIDs = make(map[Value]int32)
	e.classPending = nil
	e.classNextID = 0
}

// WriteBool 写入一个 bool（0 或 1）。
func (e *Encoder) WriteBool(v bool) error {
	if v {
		e.w.WriteByte(1)
	} else {
		e.w.WriteByte(0)
	}
	return nil
}

// WriteByte 写入一个未解释字节。
func (e *Encoder) WriteByte(v byte) error {
	e.w.WriteByte(v)
	return nil
}

// WriteShort 写入一个小端 int16。
func (e *Encoder) WriteShort(v int16) error {
	e.w.WriteInt16(v)
	return nil
}

// WriteInt 写入一个小端 int32。
func (e *Encoder) WriteInt(v int32) error {
	e.w.WriteInt32(v)
	return nil
}

// WriteLong 写入一个小端 int64。
func (e *Encoder) WriteLong(v int64) error {
	e.w.WriteInt64(v)
	return nil
}

// WriteFloat 写入 IEEE 754 小端 float32。
func (e *Encoder) WriteFloat(v float32) error {
	e.w.WriteFloat32(v)
	return nil
}

// WriteDouble 写入 IEEE 754 小端 float64。
func (e *Encoder) WriteDouble(v float64) error {
	e.w.WriteFloat64(v)
	return nil
}

// WriteSize 写入一个 Ice size。
//
// 示例：
//
//	_ = e.WriteSize(300)
func (e *Encoder) WriteSize(v int) error {
	if err := wire.WriteSize(e.w, v); err != nil {
		return marshalWrap("write size", err)
	}
	return nil
}

// WriteString 写入 UTF-8 字符串。
//
// 编码格式为 size(字节数) + UTF-8 字节。
// 字符串长度超过 int32 上限时返回 MarshalException。
func (e *Encoder) WriteString(v string) error {
	if len(v) > math.MaxInt32 {
		return marshalf("string too long: %d bytes", len(v))
	}
	if err := e.WriteSize(len(v)); err != nil {
		return err
	}
	e.w.WriteRaw([]byte(v))
	return nil
}

// WriteRaw 写入一段原始字节，不做任何长度前缀。
//
// 典型用途是写入已经编码好的 Encapsulation 载荷或 sequence<byte> 内容。
func (e *Encoder) WriteRaw(p []byte) error {
	if len(p) > math.MaxInt32 {
		return marshalf("raw data too long: %d bytes", len(p))
	}
	e.w.WriteRaw(p)
	return nil
}

// WriteEnum 按 Ice 1.0 规则写入枚举值。
//
// 参数：
//   - v：枚举的 Slice 值，必须非负；
//   - width：编码宽度，只能是 1、2 或 4 字节。
//
// 宽度由生成器在编译期根据枚举最大值计算：
//   - 最大值 <= 126：1；
//   - 127..32766：2；
//   - > 32766：4。
//
// 示例：
//
//	_ = e.WriteEnum(2, 1) // 写入单字节 0x02
func (e *Encoder) WriteEnum(v int32, width int) error {
	if v < 0 {
		return marshalf("negative enum value: %d", v)
	}
	switch width {
	case 1:
		if v > math.MaxUint8 {
			return marshalf("enum value %d does not fit in 1 byte", v)
		}
		e.w.WriteByte(byte(v))
	case 2:
		if v > math.MaxUint16 {
			return marshalf("enum value %d does not fit in 2 bytes", v)
		}
		e.w.WriteInt16(int16(v))
	case 4:
		e.w.WriteInt32(v)
	default:
		return marshalf("invalid enum width: %d", width)
	}
	return nil
}

// StartEncapsulation 预留一个 Encapsulation 头。
//
// 参数：
//   - version：载荷使用的编码版本。
//
// 不允许嵌套 Encapsulation；重复调用会返回 MarshalException。
//
// 示例：
//
//	if err := e.StartEncapsulation(ice.Encoding10); err != nil {
//	    return err
//	}
//	_ = e.WriteInt(42)
//	_ = e.EndEncapsulation()
func (e *Encoder) StartEncapsulation(version EncodingVersion) error {
	if e.encapActive {
		return marshalf("nested encapsulation is not supported")
	}
	e.encapStart = wire.StartEncapsulation(e.w, version.Major, version.Minor)
	e.encapActive = true
	e.resetClassState()
	return nil
}

// EndEncapsulation 回填当前 Encapsulation 的 size 字段。
//
// 若本 Encapsulation 内出现过 class 引用，会先写出对象表（按轮次），
// 再回填 size。没有活动的 Encapsulation 时返回 MarshalException。
func (e *Encoder) EndEncapsulation() error {
	if !e.encapActive {
		return marshalf("no active encapsulation")
	}
	if e.classStarted {
		if err := e.writeClassTable(); err != nil {
			e.encapActive = false
			return err
		}
	}
	err := wire.EndEncapsulation(e.w, e.encapStart)
	e.encapActive = false
	if err != nil {
		return marshalWrap("end encapsulation", err)
	}
	return nil
}

// StartSlice 开始一个 Ice 1.0 slice。
//
// 编码顺序为：typeId(string) + 长度(int32)。长度在 EndSlice 时回填，
// 包含长度字段自身的 4 字节。
//
// 参数：
//   - typeID：类型 ID，例如 "::Demo::GreetError"。
//
// 只支持 encoding 1.0；其他版本返回 MarshalException。
//
// 示例：
//
//	if err := e.StartSlice("::Demo::Node"); err != nil {
//	    return err
//	}
//	_ = e.WriteInt(1)
//	_ = e.EndSlice()
func (e *Encoder) StartSlice(typeID string) error {
	if e.version != Encoding10 {
		return marshalf("slice encoding is only implemented for encoding 1.0, got %s", e.version)
	}
	if e.sliceActive {
		return marshalf("nested slice is not supported")
	}
	if err := e.WriteString(typeID); err != nil {
		return err
	}
	e.sliceStart = e.w.Len()
	e.w.WriteInt32(0)
	e.sliceActive = true
	return nil
}

// EndSlice 回填当前 slice 的长度。
//
// slice 长度包含 4 字节长度字段自身；没有活动的 slice 时返回 MarshalException。
func (e *Encoder) EndSlice() error {
	if !e.sliceActive {
		return marshalf("no active slice")
	}
	size := e.w.Len() - e.sliceStart
	if size < 4 || size > math.MaxInt32 {
		e.sliceActive = false
		return marshalf("invalid slice size: %d", size)
	}
	err := e.w.PatchInt32(e.sliceStart, int32(size))
	e.sliceActive = false
	if err != nil {
		return marshalWrap("patch slice size", err)
	}
	return nil
}
