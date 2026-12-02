/*
--------------------------------
@Create 2026/12/02 18:20
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 18:20
@Description Ice 1.0 class 对象图编码与解码
--------------------------------
本文件实现 Slice class 的引用语义与对象图：

  - Encoder.WriteClass：引用写入（0 空引用、-id 首次/重复引用），
    在 Encapsulation 结束时按轮次写出对象表。
  - Decoder.ReadClass：引用读取（负数写入 patch 表，稍后回填），
    在 Encapsulation 结束时读取对象表、实例化并回填。
  - 未知类型按 slice 长度跳过，可切片到最近已知基类。
  - 类型 ID 压缩表按 Encapsulation 隔离。

class 实例内容格式（1.0）：

	bool 标记（true 表示类型 ID 用索引，false 表示字符串）
	类型 ID
	int32 slice 字节数（含自身 4 字节）
	字段数据
	... 直到 ::Ice::Object 结束 slice ...

示例：

	e := ice.NewEncoder(ice.Encoding10)
	_ = e.StartEncapsulation(ice.Encoding10)
	_ = e.WriteClass(node)
	_ = e.EndEncapsulation() // 内部写出对象表
*/

package ice

import "reflect"

const (
	// MaxClassInstances 是单个 Encapsulation 内 class 实例数上限。
	MaxClassInstances = 100000
	// MaxClassTableRounds 是对象表最大轮次上限。
	MaxClassTableRounds = 100
	// objectTypeID 是所有 class 实例最终 slice 的类型 ID。
	objectTypeID = "::Ice::Object"
)

// WriteClass 写入一个 class 引用。
//
// 参数：
//   - v：class 实例；nil 表示空引用。
//
// 编码规则（Ice 1.0）：
//   - 空引用写 int32 0；
//   - 首次引用分配正整数 ID 并写 -id，同时登记到待写实例表；
//   - 重复引用写已分配的 -id。
//
// 实际的实例内容在 Encapsulation 结束时由对象表写出。
// 本方法必须在 StartEncapsulation/EndEncapsulation 之间调用。
//
// 示例：
//
//	_ = e.WriteClass(node) // nil → 0；node → -1，EndEncapsulation 时写出内容
func (e *Encoder) WriteClass(v Value) error {
	if !e.encapActive {
		return marshalf("class reference requires an active encapsulation")
	}
	e.classStarted = true
	if v == nil {
		return e.WriteInt(0)
	}
	if e.classIDs == nil {
		e.classIDs = make(map[Value]int32)
	}
	if id, ok := e.classIDs[v]; ok {
		return e.WriteInt(-id)
	}
	if int(e.classNextID) >= MaxClassInstances {
		return marshalf("class instance count exceeds %d", MaxClassInstances)
	}
	e.classNextID++
	id := e.classNextID
	e.classIDs[v] = id
	e.classPending = append(e.classPending, v)
	return e.WriteInt(-id)
}

// writeClassTable 按轮次写出对象表并以 size 0 结束。
//
// 每轮先写本轮实例数量（Ice size），再逐个写“正 ID + slice 链”。
// 写实例字段时可能发现新实例，它们进入下一轮。
func (e *Encoder) writeClassTable() error {
	round := 0
	for len(e.classPending) > 0 {
		round++
		if round > MaxClassTableRounds {
			return marshalf("class table exceeds %d rounds", MaxClassTableRounds)
		}
		pending := e.classPending
		e.classPending = nil
		if err := e.WriteSize(len(pending)); err != nil {
			return err
		}
		for _, v := range pending {
			if err := e.WriteInt(e.classIDs[v]); err != nil {
				return err
			}
			if err := v.IceMarshalSlices(e); err != nil {
				return err
			}
			if err := e.writeObjectSlice(); err != nil {
				return err
			}
		}
	}
	return e.WriteSize(0)
}

// writeObjectSlice 写出所有 class 实例的结束 slice（::Ice::Object）。
//
// 该 slice 含一个空的“未知 slice”字典（size 0），与 Ice 1.0 一致。
func (e *Encoder) writeObjectSlice() error {
	if err := e.WriteBool(false); err != nil {
		return err
	}
	if err := e.StartSlice(objectTypeID); err != nil {
		return err
	}
	if err := e.WriteSize(0); err != nil {
		return err
	}
	return e.EndSlice()
}

// ReadClass 读取一个 class 引用并写入 dst 指向的接口字段。
//
// 参数：
//   - dst：必须是指向接口字段的非空指针，例如 &v.Next；
//   - declaredTypeID：Slice 声明类型 ID，仅用于诊断。
//
// 负数引用会登记到 patch 表，在 EndEncapsulation 读取对象表时回填，
// 因此支持前向引用、后向引用与环。
//
// 示例：
//
//	var node Node
//	if err := d.ReadClass(&node, NodeTypeID); err != nil { ... }
func (d *Decoder) ReadClass(dst any, declaredTypeID string) error {
	_ = declaredTypeID
	if !d.encapActive {
		return unmarshalf("class reference requires an active encapsulation")
	}
	rv := reflect.ValueOf(dst)
	if !rv.IsValid() || rv.Kind() != reflect.Ptr || rv.IsNil() {
		return unmarshalf("invalid class destination")
	}
	target := rv.Elem()
	if !target.CanSet() {
		return unmarshalf("class destination is not settable")
	}

	d.classExpected = true
	id, err := d.ReadInt()
	if err != nil {
		return err
	}
	if id == 0 {
		target.Set(reflect.Zero(target.Type()))
		return nil
	}
	if id > 0 {
		return unmarshalf("unexpected inline class instance id %d", id)
	}

	ref := -id
	if inst, ok := d.classInstances[ref]; ok {
		d.assignClass(target, inst)
		return nil
	}
	if d.classPatches == nil {
		d.classPatches = make(map[int32][]reflect.Value)
	}
	d.classPatches[ref] = append(d.classPatches[ref], target)
	target.Set(reflect.Zero(target.Type()))
	return nil
}

// SkipSlice 读取一个 slice 的字节数并跳过其字段数据。
//
// 用于外部代码手工跳过未知 slice；对象表解码内部使用同样的规则。
func (d *Decoder) SkipSlice() error {
	size, err := d.ReadInt()
	if err != nil {
		return err
	}
	if size < 4 {
		return unmarshalf("invalid slice size: %d", size)
	}
	return d.Skip(int(size) - 4)
}

// readClassTable 读取当前 Encapsulation 结束处的对象表并回填引用。
//
// 未调用过 ReadClass 时直接返回，避免把普通载荷误当对象表。
func (d *Decoder) readClassTable() error {
	if !d.classExpected {
		return nil
	}
	d.classExpected = false

	round := 0
	for {
		n, err := d.ReadSize()
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		if n > MaxClassInstances {
			return unmarshalf("invalid class table size: %d", n)
		}
		round++
		if round > MaxClassTableRounds {
			return unmarshalf("class table exceeds %d rounds", MaxClassTableRounds)
		}
		for i := 0; i < n; i++ {
			id, err := d.ReadInt()
			if err != nil {
				return err
			}
			if id <= 0 {
				return unmarshalf("invalid class instance id: %d", id)
			}
			if err := d.readInstance(id); err != nil {
				return err
			}
		}
	}
}

// readInstance 读取一个实例的 slice 链并实例化。
//
// 处理规则：
//   - 读到已知类型：首个已知 slice 时构造实例并登记，后续基类 slice 通过 IceBase 定位；
//   - 读到未知类型：按 slice 长度跳过；
//   - 读到 ::Ice::Object：跳过其内容并结束本实例。
func (d *Decoder) readInstance(id int32) error {
	var inst Value
	for {
		indexed, err := d.ReadBool()
		if err != nil {
			return err
		}
		typeID, err := d.readClassTypeID(indexed)
		if err != nil {
			return err
		}
		size, err := d.ReadInt()
		if err != nil {
			return err
		}
		if size < 4 {
			return unmarshalf("invalid class slice size: %d", size)
		}
		end := d.r.Position() + int(size) - 4
		if end > d.r.Position()+d.r.Remaining() {
			return unmarshalf("class slice size %d exceeds remaining bytes", size)
		}

		if typeID != objectTypeID {
			if meta, ok := d.lookupClass(typeID); ok {
				if inst == nil {
					inst = meta.New()
					if inst == nil {
						return unmarshalf("class %s constructor returned nil", typeID)
					}
					if err := d.registerInstance(id, inst); err != nil {
						return err
					}
				}
				if target := inst.IceBase(typeID); target != nil && meta.ReadFields != nil {
					if err := meta.ReadFields(target, d); err != nil {
						return err
					}
				}
			}
		}

		pos := d.r.Position()
		if pos > end {
			return unmarshalf("class slice %s overrun by %d bytes", typeID, pos-end)
		}
		if pos < end {
			if err := d.Skip(end - pos); err != nil {
				return err
			}
		}
		if typeID == objectTypeID {
			return nil
		}
	}
}

// readClassTypeID 读取 class slice 的类型 ID。
//
// indexed 为 true 时读取 1-based 索引并查表；否则读取字符串并登记到类型 ID 表。
func (d *Decoder) readClassTypeID(indexed bool) (string, error) {
	if indexed {
		idx, err := d.ReadSize()
		if err != nil {
			return "", err
		}
		if idx < 1 || idx > len(d.classTypeIDs) {
			return "", unmarshalf("invalid class type id index: %d", idx)
		}
		return d.classTypeIDs[idx-1], nil
	}
	typeID, err := d.ReadString()
	if err != nil {
		return "", err
	}
	d.classTypeIDs = append(d.classTypeIDs, typeID)
	return typeID, nil
}

// registerInstance 登记新实例并回填所有等待该 ID 的引用。
func (d *Decoder) registerInstance(id int32, inst Value) error {
	if _, ok := d.classInstances[id]; ok {
		return unmarshalf("duplicate class instance id: %d", id)
	}
	if len(d.classInstances) >= MaxClassInstances {
		return unmarshalf("class instance count exceeds %d", MaxClassInstances)
	}
	d.classInstances[id] = inst
	for _, dst := range d.classPatches[id] {
		d.assignClass(dst, inst)
	}
	delete(d.classPatches, id)
	return nil
}

// assignClass 把 inst 赋给接口字段；类型不匹配或 inst 为空时置空。
func (d *Decoder) assignClass(dst reflect.Value, inst Value) {
	if !dst.CanSet() {
		return
	}
	if inst == nil {
		dst.Set(reflect.Zero(dst.Type()))
		return
	}
	iv := reflect.ValueOf(inst)
	if iv.Type().AssignableTo(dst.Type()) {
		dst.Set(iv)
		return
	}
	dst.Set(reflect.Zero(dst.Type()))
}

// lookupClass 通过绑定的 Communicator 查找 class 元数据。
func (d *Decoder) lookupClass(typeID string) (ClassMeta, bool) {
	if d.comm == nil {
		return ClassMeta{}, false
	}
	return d.comm.lookupClass(typeID)
}
