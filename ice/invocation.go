/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description 实现 Proxy 调用流程：请求编码、发送、等待与回复解码
--------------------------------
调用流程：

	Proxy.Invoke
	  → 获取连接
	  → 编码 Request 消息体
	  → 发送并注册 pending
	  → 等待 Reply / context / 超时 / 连接关闭
	  → 按 ReplyStatus 解码结果或异常

oneway 请求 requestId 为 0，不注册 pending，也不等待回复。
*/

package ice

import (
	"context"
	"fmt"
	"time"

	"github.com/Geassgo/icego/internal/protocol"
)

// Invoke 执行一次 Ice 调用。
//
// 参数：
//   - ctx：调用上下文；取消时返回 ctx.Err()；
//   - operation：操作名，例如 "ice_ping"；
//   - mode：请求消息中的操作模式；
//   - encode：写入 in 参数的回调，可为 nil；
//   - decode：读取 out 参数/返回值的回调，可为 nil。
//
// 返回值：
//   - 成功返回 nil；
//   - 用户异常、对象不存在、连接/超时等错误返回对应异常。
//
// 示例：
//
//	err := p.Invoke(ctx, "ice_ping", ice.ModeNormal, nil, nil)
func (p Proxy) Invoke(
	ctx context.Context,
	operation string,
	mode OperationMode,
	encode func(*Encoder) error,
	decode func(*Decoder) error,
) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if p.comm == nil {
		return &ProtocolException{Message: "proxy has no communicator"}
	}

	conn, err := p.comm.connection(p)
	if err != nil {
		return err
	}

	switch p.mode {
	case ProxyDatagram, ProxyBatchDatagram:
		return &ProtocolException{Message: fmt.Sprintf("proxy mode %d is not supported in v1", p.mode)}
	case ProxyBatchOneway:
		body, err := encodeRequest(p, 0, operation, mode, encode)
		if err != nil {
			return err
		}
		if len(body) < 4 {
			return &ProtocolException{Message: "batch request body too short"}
		}
		return conn.queueBatch(body[4:])
	case ProxyOneway:
		if err := conn.flushBatch(); err != nil {
			return err
		}
		body, err := encodeRequest(p, 0, operation, mode, encode)
		if err != nil {
			return err
		}
		return conn.sendMessageCompressed(protocol.MsgRequest, body, p.shouldCompress())
	}

	if err := conn.flushBatch(); err != nil {
		return err
	}
	requestID := conn.nextRequestID()
	pending := conn.addPending(requestID, operation)
	defer conn.removePending(requestID)

	body, err := encodeRequest(p, requestID, operation, mode, encode)
	if err != nil {
		return err
	}
	if err := conn.sendMessageCompressed(protocol.MsgRequest, body, p.shouldCompress()); err != nil {
		return err
	}

	timeout := p.timeout
	if timeout <= 0 {
		timeout = p.comm.invocationTimeout
	}
	var timeoutC <-chan time.Time
	if timeout > 0 {
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		timeoutC = timer.C
	}

	select {
	case res := <-pending.done:
		if res.err != nil {
			return res.err
		}
		return p.decodeReply(res.status, res.payload, decode)
	case <-ctx.Done():
		return ctx.Err()
	case <-conn.closed:
		return conn.closeError()
	case <-timeoutC:
		return &InvocationTimeoutException{Operation: operation, Timeout: timeout.String()}
	}
}

// encodeRequest 构造 Request 消息体。
func encodeRequest(
	p Proxy,
	requestID int32,
	operation string,
	mode OperationMode,
	encode func(*Encoder) error,
) ([]byte, error) {
	e := NewEncoder(p.encoding)

	if err := e.WriteInt(requestID); err != nil {
		return nil, err
	}
	if err := writeIdentity(e, p.identity); err != nil {
		return nil, err
	}
	if p.facet == "" {
		if err := e.WriteSize(0); err != nil {
			return nil, err
		}
	} else {
		if err := e.WriteSize(1); err != nil {
			return nil, err
		}
		if err := e.WriteString(p.facet); err != nil {
			return nil, err
		}
	}
	if err := e.WriteString(operation); err != nil {
		return nil, err
	}
	if err := e.WriteByte(byte(mode)); err != nil {
		return nil, err
	}
	// v1 不发送 request context。
	if err := e.WriteSize(0); err != nil {
		return nil, err
	}

	if err := e.StartEncapsulation(p.encoding); err != nil {
		return nil, err
	}
	if encode != nil {
		if err := encode(e); err != nil {
			return nil, err
		}
	}
	if err := e.EndEncapsulation(); err != nil {
		return nil, err
	}
	return e.Bytes(), nil
}

// writeIdentity 按 Ice 1.0 编码 Identity：name、category。
func writeIdentity(e *Encoder, id Identity) error {
	if err := e.WriteString(id.Name); err != nil {
		return err
	}
	return e.WriteString(id.Category)
}

// readIdentity 按 Ice 1.0 解码 Identity。
func readIdentity(d *Decoder) (Identity, error) {
	name, err := d.ReadString()
	if err != nil {
		return Identity{}, err
	}
	category, err := d.ReadString()
	if err != nil {
		return Identity{}, err
	}
	return Identity{Name: name, Category: category}, nil
}

// readFacet 读取 0 或 1 个元素的 facet 序列。
func readFacet(d *Decoder) (string, error) {
	n, err := d.ReadSequenceSize()
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", nil
	}
	if n != 1 {
		return "", &UnmarshalException{Message: fmt.Sprintf("facet sequence has %d elements", n)}
	}
	return d.ReadString()
}

// decodeReply 按 ReplyStatus 解码服务端回复。
func (p Proxy) decodeReply(status byte, payload []byte, decode func(*Decoder) error) error {
	switch status {
	case protocol.ReplyOk:
		d := NewDecoder(payload, p.encoding)
		d.SetCommunicator(p.comm)
		ver, err := d.StartEncapsulation()
		if err != nil {
			return err
		}
		if ver != p.encoding {
			return &ProtocolException{
				Message: fmt.Sprintf("reply encapsulation encoding %s, want %s", ver, p.encoding),
			}
		}
		if decode != nil {
			if err := decode(d); err != nil {
				return err
			}
		}
		return d.EndEncapsulation()

	case protocol.ReplyUserException:
		return p.decodeUserException(payload)

	case protocol.ReplyObjectNotExist,
		protocol.ReplyFacetNotExist,
		protocol.ReplyOperationNotExist:
		return decodeRequestFailed(p.encoding, status, payload)

	default:
		return decodeStringReply(p.encoding, status, payload)
	}
}

// decodeUserException 解码服务端返回的用户异常。
//
// Ice 1.0 格式：
//
//	bool usesClasses
//	逐层 slice（derived → base）：typeID string + int32 字节数 + 本层字段
//	usesClasses 为 true 时，随后是 class 对象表
//
// 若首个类型 ID 未注册，返回 UnknownUserException。
func (p Proxy) decodeUserException(payload []byte) error {
	d := NewDecoder(payload, p.encoding)
	d.SetCommunicator(p.comm)
	if _, err := d.StartEncapsulation(); err != nil {
		return &UnknownUserException{Reason: "invalid user exception payload"}
	}
	if p.comm == nil {
		return &UnknownUserException{Reason: "no communicator for user exception"}
	}

	usesClasses, err := d.ReadBool()
	if err != nil {
		return &UnknownUserException{Reason: "invalid user exception header"}
	}

	typeID, err := d.StartSlice()
	if err != nil || typeID == "" {
		return &UnknownUserException{Reason: "unknown user exception"}
	}
	meta, ok := p.comm.lookupException(typeID)
	if !ok {
		return &UnknownUserException{Reason: typeID}
	}
	v := meta.New()
	if v == nil {
		return &UnknownUserException{Reason: typeID}
	}

	cur := v
	for {
		if meta.ReadFields != nil {
			if err := meta.ReadFields(cur, d); err != nil {
				return &UnknownUserException{Reason: meta.TypeID}
			}
		}
		if err := d.EndSlice(); err != nil {
			return &UnknownUserException{Reason: meta.TypeID}
		}
		if meta.BaseTypeID == "" {
			break
		}

		baseID, err := d.StartSlice()
		if err != nil {
			return &UnknownUserException{Reason: meta.TypeID}
		}
		baseMeta, ok := p.comm.lookupException(baseID)
		if !ok {
			return &UnknownUserException{Reason: baseID}
		}
		base := v.IceBase(baseMeta.TypeID)
		if base == nil {
			return &UnknownUserException{Reason: baseID}
		}
		cur = base
		meta = baseMeta
	}

	if usesClasses {
		// 异常数据末尾可能跟着对象表；ReadFields 未触发 ReadClass 时也要读。
		d.classExpected = true
	}
	if err := d.EndEncapsulation(); err != nil {
		return &UnknownUserException{Reason: typeID}
	}
	return v
}

// decodeRequestFailed 解码 ObjectNotExist/FacetNotExist/OperationNotExist。
func decodeRequestFailed(ver EncodingVersion, status byte, payload []byte) error {
	d := NewDecoder(payload, ver)
	id, err := readIdentity(d)
	if err != nil {
		return err
	}
	facet, err := readFacet(d)
	if err != nil {
		return err
	}
	operation, err := d.ReadString()
	if err != nil {
		return err
	}

	switch status {
	case protocol.ReplyObjectNotExist:
		return &ObjectNotExistException{ID: id, Facet: facet, Operation: operation}
	case protocol.ReplyFacetNotExist:
		return &FacetNotExistException{ID: id, Facet: facet, Operation: operation}
	default:
		return &OperationNotExistException{ID: id, Facet: facet, Operation: operation}
	}
}

// decodeStringReply 解码字符串型异常状态。
func decodeStringReply(ver EncodingVersion, status byte, payload []byte) error {
	d := NewDecoder(payload, ver)
	reason, err := d.ReadString()
	if err != nil {
		reason = "unable to decode reply reason"
	}

	switch status {
	case protocol.ReplyUnknownLocalException:
		return &UnknownLocalException{Reason: reason}
	case protocol.ReplyUnknownUserException:
		return &UnknownUserException{Reason: reason}
	case protocol.ReplyInvalidData:
		return &MarshalException{Message: reason}
	default:
		return &UnknownException{Reason: reason}
	}
}
