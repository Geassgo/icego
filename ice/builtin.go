/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description 实现 Ice::Object 的内建操作
--------------------------------
内建操作是所有 Ice 对象都必须支持的操作：

	ice_ping
	ice_isA
	ice_id
	ice_ids
	ice_invoke

这些操作让客户端在不需要 Slice 生成代码的情况下完成握手、类型探测和泛化调用。
M1 的互操作验证主要依赖 ice_ping 与 ice_invoke。
*/

package ice

import (
	"context"
)

// IcePing 调用 ice_ping，验证对象是否可达。
//
// 示例：
//
//	if err := p.IcePing(ctx); err != nil {
//	    log.Fatal(err)
//	}
func (p Proxy) IcePing(ctx context.Context) error {
	return p.Invoke(ctx, "ice_ping", ModeNormal, nil, nil)
}

// IceIsA 调用 ice_isA，判断对象是否实现了指定类型。
//
// 参数：
//   - typeID：类型 ID，例如 "::Demo::Greeter"。
//
// 示例：
//
//	ok, err := p.IceIsA(ctx, "::Demo::Greeter")
func (p Proxy) IceIsA(ctx context.Context, typeID string) (bool, error) {
	var result bool
	err := p.Invoke(ctx, "ice_isA", ModeNormal,
		func(e *Encoder) error {
			return e.WriteString(typeID)
		},
		func(d *Decoder) error {
			var err error
			result, err = d.ReadBool()
			return err
		})
	if err != nil {
		return false, err
	}
	return result, nil
}

// IceID 调用 ice_id，返回对象最派生类型 ID。
func (p Proxy) IceID(ctx context.Context) (string, error) {
	var result string
	err := p.Invoke(ctx, "ice_id", ModeNormal, nil,
		func(d *Decoder) error {
			var err error
			result, err = d.ReadString()
			return err
		})
	if err != nil {
		return "", err
	}
	return result, nil
}

// IceIDs 调用 ice_ids，返回对象实现的全部类型 ID。
func (p Proxy) IceIDs(ctx context.Context) ([]string, error) {
	var result []string
	err := p.Invoke(ctx, "ice_ids", ModeNormal, nil,
		func(d *Decoder) error {
			n, err := d.ReadSequenceSize()
			if err != nil {
				return err
			}
			result = make([]string, n)
			for i := 0; i < n; i++ {
				if result[i], err = d.ReadString(); err != nil {
					return err
				}
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// IceInvoke 调用 ice_invoke，使用原始 Encapsulation 执行泛化调用。
//
// ice_invoke 的 Slice 签名是：
//
//	idempotent bool ice_invoke(string operation, ByteSeq inParams, out ByteSeq outParams);
//
// 因此请求参数只有 operation 与 inParams 两个；模式由外层请求头携带。
//
// 参数：
//   - operation：被调用的操作名；
//   - mode：外层请求的操作模式；
//   - inParams：完整的 in 参数 Encapsulation（含 6 字节头）。
//
// 返回值：
//   - outParams：完整的 out 参数 Encapsulation；
//   - ok：服务端是否找到并执行了该操作；
//   - err：传输或协议错误。
//
// 示例：
//
//	e := ice.NewEncoder(ice.Encoding10)
//	_ = e.StartEncapsulation(ice.Encoding10)
//	_ = e.EndEncapsulation()
//	out, ok, err := p.IceInvoke(ctx, "ice_id", ice.ModeNormal, e.Bytes())
func (p Proxy) IceInvoke(
	ctx context.Context,
	operation string,
	mode OperationMode,
	inParams []byte,
) (outParams []byte, ok bool, err error) {
	err = p.Invoke(ctx, "ice_invoke", mode,
		func(e *Encoder) error {
			if err := e.WriteString(operation); err != nil {
				return err
			}
			if err := e.WriteSize(len(inParams)); err != nil {
				return err
			}
			return e.WriteRaw(inParams)
		},
		func(d *Decoder) error {
			n, err := d.ReadSequenceSize()
			if err != nil {
				return err
			}
			outParams, err = d.ReadRaw(n)
			if err != nil {
				return err
			}
			ok, err = d.ReadBool()
			return err
		})
	if err != nil {
		return nil, false, err
	}
	return outParams, ok, nil
}
