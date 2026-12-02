/*
--------------------------------
@Create 2026/12/01 21:26
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:26
@Description 实现 Ice Encoding 1.0 的解码器
--------------------------------
Decoder 负责从 Ice 1.0 字节流中读取数据，支持：

- 基础类型：bool、byte、short、int、long、float、double、string；
- size 紧凑长度；
- Encapsulation 头读取与边界校验；
- Exception/Class 的 slice 头读取与跳过；
- enum 的 1.0 宽度解码；
- 字符串与序列数量上限，避免恶意输入导致大内存分配。

解码器只做数据解析，不发起网络请求；所有错误都包装为 UnmarshalException。
*/

package ice

import (
	"reflect"

	"github.com/Geassgo/icego/internal/wire"
)

// 解码安全上限。生成代码与运行时可通过 NewDecoderWithLimits 覆盖。
const (
	// DefaultMaxStringSize 是单个字符串的默认最大字节数（4 MiB）。
	DefaultMaxStringSize = 4 << 20
	// DefaultMaxSequenceSize 是单个序列/字典的默认最大元素数。
	DefaultMaxSequenceSize = 1 << 20
)

// Decoder 是 Ice 1.0 解码器。
//
// 字段说明：
//   - r：底层只前进读缓冲；
//   - version：本次解码使用的版本；
//   - maxStringSize：字符串最大字节数；
//   - maxSequenceSize：序列/字典最大元素数；
//   - encapEnd/encapActive：当前 Encapsulation 的结束位置与状态；
//   - sliceEnd/sliceActive：当前 slice 的结束位置与状态；
//   - comm：用于查找 class 元数据的 Communicator，可为 nil；
//   - classExpected/classInstances/classPatches/classTypeIDs：当前 Encapsulation 的 class 解码状态。
type Decoder struct {
	r *wire.Reader

	version         EncodingVersion
	maxStringSize   int
	maxSequenceSize int

	encapEnd    int
	encapActive bool

	sliceEnd    int
	sliceActive bool

	// comm 提供 class 元数据查找；为 nil 时所有 class 类型都视为未知。
	comm *Communicator
	// classExpected 表示本 Encapsulation 内出现过 ReadClass（含空引用）。
	classExpected bool
	// classInstances 已实例化的对象：实例 ID → 值。
	classInstances map[int32]Value
	// classPatches 待回填的引用：实例 ID → 目标接口字段。
	classPatches map[int32][]reflect.Value
	// classTypeIDs 本 Encapsulation 的类型 ID 压缩表（1-based）。
	classTypeIDs []string
}

// NewDecoder 使用默认安全上限创建解码器。
//
// 参数：
//   - buf：待解码字节；
//   - version：编码版本；v1 仅完整支持 ice.Encoding10。
//
// 示例：
//
//	d := ice.NewDecoder(data, ice.Encoding10)
//	v, err := d.ReadInt()
func NewDecoder(buf []byte, version EncodingVersion) *Decoder {
	return NewDecoderWithLimits(buf, version, DefaultMaxStringSize, DefaultMaxSequenceSize)
}

// NewDecoderWithLimits 创建带自定义上限的解码器。
//
// 参数：
//   - maxStringSize：字符串最大字节数，<=0 时使用默认值；
//   - maxSequenceSize：序列/字典最大元素数，<=0 时使用默认值。
func NewDecoderWithLimits(
	buf []byte,
	version EncodingVersion,
	maxStringSize int,
	maxSequenceSize int,
) *Decoder {
	if maxStringSize <= 0 {
		maxStringSize = DefaultMaxStringSize
	}
	if maxSequenceSize <= 0 {
		maxSequenceSize = DefaultMaxSequenceSize
	}
	return &Decoder{
		r:               wire.NewReader(buf),
		version:         version,
		maxStringSize:   maxStringSize,
		maxSequenceSize: maxSequenceSize,
	}
}

// SetCommunicator 绑定 Communicator，用于查找 class/异常元数据。
//
// 直接解码 class 数据（不经过 Proxy 调用）时需要调用本方法；
// Proxy 回复解码会自动绑定其 Communicator。
func (d *Decoder) SetCommunicator(c *Communicator) {
	d.comm = c
}

// resetClassState 清空当前 Encapsulation 的 class 解码状态。
func (d *Decoder) resetClassState() {
	d.classExpected = false
	d.classInstances = make(map[int32]Value)
	d.classPatches = make(map[int32][]reflect.Value)
	d.classTypeIDs = nil
}

// Version 返回当前解码版本。
func (d *Decoder) Version() EncodingVersion {
	return d.version
}

// Position 返回当前读取位置。
func (d *Decoder) Position() int {
	return d.r.Position()
}

// Remaining 返回剩余可读字节数。
func (d *Decoder) Remaining() int {
	return d.r.Remaining()
}

// ReadBool 读取一个 bool。
//
// 非 0 字节视为 true，与 Ice 实现对旧数据的宽容行为一致。
func (d *Decoder) ReadBool() (bool, error) {
	b, err := d.r.ReadByte()
	if err != nil {
		return false, unmarshalWrap("read bool", err)
	}
	return b != 0, nil
}

// ReadByte 读取一个未解释字节。
func (d *Decoder) ReadByte() (byte, error) {
	b, err := d.r.ReadByte()
	if err != nil {
		return 0, unmarshalWrap("read byte", err)
	}
	return b, nil
}

// ReadShort 读取一个小端 int16。
func (d *Decoder) ReadShort() (int16, error) {
	v, err := d.r.ReadInt16()
	if err != nil {
		return 0, unmarshalWrap("read short", err)
	}
	return v, nil
}

// ReadInt 读取一个小端 int32。
func (d *Decoder) ReadInt() (int32, error) {
	v, err := d.r.ReadInt32()
	if err != nil {
		return 0, unmarshalWrap("read int", err)
	}
	return v, nil
}

// ReadLong 读取一个小端 int64。
func (d *Decoder) ReadLong() (int64, error) {
	v, err := d.r.ReadInt64()
	if err != nil {
		return 0, unmarshalWrap("read long", err)
	}
	return v, nil
}

// ReadFloat 读取 IEEE 754 小端 float32。
func (d *Decoder) ReadFloat() (float32, error) {
	v, err := d.r.ReadFloat32()
	if err != nil {
		return 0, unmarshalWrap("read float", err)
	}
	return v, nil
}

// ReadDouble 读取 IEEE 754 小端 float64。
func (d *Decoder) ReadDouble() (float64, error) {
	v, err := d.r.ReadFloat64()
	if err != nil {
		return 0, unmarshalWrap("read double", err)
	}
	return v, nil
}

// ReadSize 读取一个 Ice size。
func (d *Decoder) ReadSize() (int, error) {
	v, err := wire.ReadSize(d.r)
	if err != nil {
		return 0, unmarshalWrap("read size", err)
	}
	return v, nil
}

// ReadSequenceSize 读取序列/字典元素数量，并执行上限检查。
//
// 生成的 sequence/dictionary 解码代码应优先使用本方法，
// 防止恶意输入构造超大 slice/map。
func (d *Decoder) ReadSequenceSize() (int, error) {
	v, err := d.ReadSize()
	if err != nil {
		return 0, err
	}
	if v > d.maxSequenceSize {
		return 0, unmarshalf("sequence size %d exceeds limit %d", v, d.maxSequenceSize)
	}
	return v, nil
}

// ReadString 读取 UTF-8 字符串。
//
// 长度超过 maxStringSize 或剩余字节不足时返回 UnmarshalException。
func (d *Decoder) ReadString() (string, error) {
	size, err := d.ReadSize()
	if err != nil {
		return "", err
	}
	if size > d.maxStringSize {
		return "", unmarshalf("string size %d exceeds limit %d", size, d.maxStringSize)
	}
	p, err := d.r.ReadRaw(size)
	if err != nil {
		return "", unmarshalWrap("read string bytes", err)
	}
	return string(p), nil
}

// ReadRaw 读取 n 个原始字节。
//
// 返回的切片引用解码器底层缓冲，不应被修改。
func (d *Decoder) ReadRaw(n int) ([]byte, error) {
	if n < 0 {
		return nil, unmarshalf("negative raw length: %d", n)
	}
	p, err := d.r.ReadRaw(n)
	if err != nil {
		return nil, unmarshalWrap("read raw bytes", err)
	}
	return p, nil
}

// Skip 跳过 n 个字节。
func (d *Decoder) Skip(n int) error {
	if n < 0 {
		return unmarshalf("negative skip length: %d", n)
	}
	if err := d.r.Skip(n); err != nil {
		return unmarshalWrap("skip bytes", err)
	}
	return nil
}

// ReadEnum 按 Ice 1.0 宽度读取枚举值。
//
// 参数 width 只能是 1、2 或 4。
func (d *Decoder) ReadEnum(width int) (int32, error) {
	switch width {
	case 1:
		v, err := d.r.ReadByte()
		if err != nil {
			return 0, unmarshalWrap("read enum", err)
		}
		return int32(v), nil
	case 2:
		v, err := d.r.ReadInt16()
		if err != nil {
			return 0, unmarshalWrap("read enum", err)
		}
		return int32(v), nil
	case 4:
		v, err := d.r.ReadInt32()
		if err != nil {
			return 0, unmarshalWrap("read enum", err)
		}
		return v, nil
	default:
		return 0, unmarshalf("invalid enum width: %d", width)
	}
}

// StartEncapsulation 读取 Encapsulation 头。
//
// 返回值：
//   - 载荷使用的编码版本；
//   - 错误：头不完整、size 非法或载荷超出剩余字节。
//
// 调用方应在读取载荷后调用 EndEncapsulation，确保边界一致。
func (d *Decoder) StartEncapsulation() (EncodingVersion, error) {
	if d.encapActive {
		return EncodingVersion{}, unmarshalf("nested encapsulation is not supported")
	}
	major, minor, end, err := wire.ReadEncapsulationHeader(d.r)
	if err != nil {
		return EncodingVersion{}, unmarshalWrap("read encapsulation header", err)
	}
	d.encapEnd = end
	d.encapActive = true
	d.resetClassState()
	return EncodingVersion{Major: major, Minor: minor}, nil
}

// EndEncapsulation 结束当前 Encapsulation。
//
// 若本次解码出现过 class 引用，会先读取对象表并回填引用；
// 若载荷尚未读完，会跳过剩余字节；若已越界则返回 UnmarshalException。
func (d *Decoder) EndEncapsulation() error {
	if !d.encapActive {
		return unmarshalf("no active encapsulation")
	}
	if err := d.readClassTable(); err != nil {
		d.encapActive = false
		return err
	}
	pos := d.r.Position()
	if pos > d.encapEnd {
		d.encapActive = false
		return unmarshalf("encapsulation overrun: read %d bytes past end", pos-d.encapEnd)
	}
	if pos < d.encapEnd {
		if err := d.r.Skip(d.encapEnd - pos); err != nil {
			d.encapActive = false
			return unmarshalWrap("skip encapsulation padding", err)
		}
	}
	d.encapActive = false
	return nil
}

// StartSlice 读取一个 Ice 1.0 slice 头。
//
// 返回该 slice 的类型 ID。调用方读取字段后必须调用 EndSlice。
// 只支持 encoding 1.0；其他版本返回 UnmarshalException。
//
// 示例：
//
//	typeID, err := d.StartSlice()
//	if err != nil {
//	    return err
//	}
//	// 根据 typeID 读取字段
//	_ = d.EndSlice()
func (d *Decoder) StartSlice() (string, error) {
	if d.version != Encoding10 {
		return "", unmarshalf("slice decoding is only implemented for encoding 1.0, got %s", d.version)
	}
	if d.sliceActive {
		return "", unmarshalf("nested slice is not supported")
	}
	typeID, err := d.ReadString()
	if err != nil {
		return "", err
	}
	size, err := d.ReadInt()
	if err != nil {
		return "", err
	}
	if size < 4 {
		return "", unmarshalf("invalid slice size: %d", size)
	}
	fieldSize := int(size) - 4
	if fieldSize > d.r.Remaining() {
		return "", unmarshalf("slice size %d exceeds remaining bytes %d", size, d.r.Remaining()+4)
	}
	d.sliceEnd = d.r.Position() + fieldSize
	d.sliceActive = true
	return typeID, nil
}

// EndSlice 结束当前 slice。
//
// 若字段未读满，会跳过剩余字节（用于忽略新增字段）；
// 若读取越界则返回 UnmarshalException。
func (d *Decoder) EndSlice() error {
	if !d.sliceActive {
		return unmarshalf("no active slice")
	}
	pos := d.r.Position()
	if pos > d.sliceEnd {
		d.sliceActive = false
		return unmarshalf("slice overrun: read %d bytes past end", pos-d.sliceEnd)
	}
	if pos < d.sliceEnd {
		if err := d.r.Skip(d.sliceEnd - pos); err != nil {
			d.sliceActive = false
			return unmarshalWrap("skip slice padding", err)
		}
	}
	d.sliceActive = false
	return nil
}
