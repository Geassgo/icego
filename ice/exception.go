/*
--------------------------------
@Create 2026/12/01 21:26
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:26
@Description 定义 Ice 本地异常与编解码异常
--------------------------------
本文件先提供 M0 需要的异常类型：

- LocalException：所有 Ice 本地异常的公共接口；
- MarshalException：编码失败；
- UnmarshalException：解码失败或数据非法。

后续里程碑会在此基础上增加连接、超时、对象不存在等异常，
并保持 errors.Is / errors.As 可用。
*/

package ice

import "fmt"

// LocalException 是所有 Ice 本地异常的公共接口。
//
// IceName 返回 Ice 规范中的异常名，例如 "Ice::MarshalException"。
type LocalException interface {
	error
	// IceName 返回规范的异常名称。
	IceName() string
}

// MarshalException 表示编码阶段失败。
//
// 字段说明：
//   - Message：人类可读的原因；
//   - Cause：可选的底层错误。
type MarshalException struct {
	Message string
	Cause   error
}

// Error 实现 error 接口。
func (e *MarshalException) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("Ice::MarshalException: %s: %v", e.Message, e.Cause)
	}
	return "Ice::MarshalException: " + e.Message
}

// Unwrap 返回底层错误，供 errors.Is / errors.As 使用。
func (e *MarshalException) Unwrap() error {
	return e.Cause
}

// IceName 返回规范的异常名称。
func (e *MarshalException) IceName() string {
	return "Ice::MarshalException"
}

// UnmarshalException 表示解码阶段失败或输入数据非法。
//
// 字段说明：
//   - Message：人类可读的原因；
//   - Cause：可选的底层错误。
type UnmarshalException struct {
	Message string
	Cause   error
}

// Error 实现 error 接口。
func (e *UnmarshalException) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("Ice::UnmarshalException: %s: %v", e.Message, e.Cause)
	}
	return "Ice::UnmarshalException: " + e.Message
}

// Unwrap 返回底层错误，供 errors.Is / errors.As 使用。
func (e *UnmarshalException) Unwrap() error {
	return e.Cause
}

// IceName 返回规范的异常名称。
func (e *UnmarshalException) IceName() string {
	return "Ice::UnmarshalException"
}

// marshalf 构造一个带格式化原因的 MarshalException。
func marshalf(format string, args ...any) error {
	return &MarshalException{Message: fmt.Sprintf(format, args...)}
}

// marshalWrap 用给定原因包装一个 MarshalException。
func marshalWrap(message string, cause error) error {
	return &MarshalException{Message: message, Cause: cause}
}

// unmarshalf 构造一个带格式化原因的 UnmarshalException。
func unmarshalf(format string, args ...any) error {
	return &UnmarshalException{Message: fmt.Sprintf(format, args...)}
}

// unmarshalWrap 用给定原因包装一个 UnmarshalException。
func unmarshalWrap(message string, cause error) error {
	return &UnmarshalException{Message: message, Cause: cause}
}

// ProtocolException 表示对端违反 Ice 协议或消息格式非法。
type ProtocolException struct {
	Message string
	Cause   error
}

// Error 实现 error 接口。
func (e *ProtocolException) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("Ice::ProtocolException: %s: %v", e.Message, e.Cause)
	}
	return "Ice::ProtocolException: " + e.Message
}

// Unwrap 返回底层错误。
func (e *ProtocolException) Unwrap() error { return e.Cause }

// IceName 返回规范异常名。
func (e *ProtocolException) IceName() string { return "Ice::ProtocolException" }

// NoEndpointException 表示 Proxy 没有可用的 endpoint。
type NoEndpointException struct {
	Proxy string
}

// Error 实现 error 接口。
func (e *NoEndpointException) Error() string {
	return fmt.Sprintf("Ice::NoEndpointException: no endpoint for proxy %q", e.Proxy)
}

// IceName 返回规范异常名。
func (e *NoEndpointException) IceName() string { return "Ice::NoEndpointException" }

// ConnectFailedException 表示连接建立失败。
type ConnectFailedException struct {
	Endpoint string
	Cause    error
}

// Error 实现 error 接口。
func (e *ConnectFailedException) Error() string {
	return fmt.Sprintf("Ice::ConnectFailedException: %s: %v", e.Endpoint, e.Cause)
}

// Unwrap 返回底层错误。
func (e *ConnectFailedException) Unwrap() error { return e.Cause }

// IceName 返回规范异常名。
func (e *ConnectFailedException) IceName() string { return "Ice::ConnectFailedException" }

// ConnectTimeoutException 表示连接或等待 ValidateConnection 超时。
type ConnectTimeoutException struct {
	Endpoint string
	Timeout  string
}

// Error 实现 error 接口。
func (e *ConnectTimeoutException) Error() string {
	return fmt.Sprintf("Ice::ConnectTimeoutException: %s timed out after %s", e.Endpoint, e.Timeout)
}

// IceName 返回规范异常名。
func (e *ConnectTimeoutException) IceName() string { return "Ice::ConnectTimeoutException" }

// ConnectionLostException 表示连接已断开，未完成的请求失败。
type ConnectionLostException struct {
	Cause error
}

// Error 实现 error 接口。
func (e *ConnectionLostException) Error() string {
	if e.Cause != nil {
		return "Ice::ConnectionLostException: " + e.Cause.Error()
	}
	return "Ice::ConnectionLostException: connection lost"
}

// Unwrap 返回底层错误。
func (e *ConnectionLostException) Unwrap() error { return e.Cause }

// IceName 返回规范异常名。
func (e *ConnectionLostException) IceName() string { return "Ice::ConnectionLostException" }

// InvocationTimeoutException 表示调用在指定时间内没有收到回复。
type InvocationTimeoutException struct {
	Operation string
	Timeout   string
}

// Error 实现 error 接口。
func (e *InvocationTimeoutException) Error() string {
	return fmt.Sprintf("Ice::InvocationTimeoutException: operation %q timed out after %s", e.Operation, e.Timeout)
}

// IceName 返回规范异常名。
func (e *InvocationTimeoutException) IceName() string { return "Ice::InvocationTimeoutException" }

// ObjectNotExistException 表示目标对象不存在。
type ObjectNotExistException struct {
	ID        Identity
	Facet     string
	Operation string
	Cause     error
}

// Error 实现 error 接口。
func (e *ObjectNotExistException) Error() string {
	return fmt.Sprintf("Ice::ObjectNotExistException: %s facet=%q operation=%q",
		e.ID.String(), e.Facet, e.Operation)
}

// Unwrap 返回底层错误。
func (e *ObjectNotExistException) Unwrap() error { return e.Cause }

// IceName 返回规范异常名。
func (e *ObjectNotExistException) IceName() string { return "Ice::ObjectNotExistException" }

// FacetNotExistException 表示对象的 facet 不存在。
type FacetNotExistException struct {
	ID        Identity
	Facet     string
	Operation string
	Cause     error
}

// Error 实现 error 接口。
func (e *FacetNotExistException) Error() string {
	return fmt.Sprintf("Ice::FacetNotExistException: %s facet=%q operation=%q",
		e.ID.String(), e.Facet, e.Operation)
}

// Unwrap 返回底层错误。
func (e *FacetNotExistException) Unwrap() error { return e.Cause }

// IceName 返回规范异常名。
func (e *FacetNotExistException) IceName() string { return "Ice::FacetNotExistException" }

// OperationNotExistException 表示目标对象没有该操作。
type OperationNotExistException struct {
	ID        Identity
	Facet     string
	Operation string
	Cause     error
}

// Error 实现 error 接口。
func (e *OperationNotExistException) Error() string {
	return fmt.Sprintf("Ice::OperationNotExistException: %s facet=%q operation=%q",
		e.ID.String(), e.Facet, e.Operation)
}

// Unwrap 返回底层错误。
func (e *OperationNotExistException) Unwrap() error { return e.Cause }

// IceName 返回规范异常名。
func (e *OperationNotExistException) IceName() string { return "Ice::OperationNotExistException" }

// UnknownUserException 表示服务端返回了客户端无法映射的用户异常。
type UnknownUserException struct {
	Reason string
}

// Error 实现 error 接口。
func (e *UnknownUserException) Error() string {
	if e.Reason == "" {
		return "Ice::UnknownUserException"
	}
	return "Ice::UnknownUserException: " + e.Reason
}

// IceName 返回规范异常名。
func (e *UnknownUserException) IceName() string { return "Ice::UnknownUserException" }

// UnknownLocalException 表示服务端返回了未知的本地异常。
type UnknownLocalException struct {
	Reason string
}

// Error 实现 error 接口。
func (e *UnknownLocalException) Error() string {
	return "Ice::UnknownLocalException: " + e.Reason
}

// IceName 返回规范异常名。
func (e *UnknownLocalException) IceName() string { return "Ice::UnknownLocalException" }

// UnknownException 表示服务端返回了其他未知异常。
type UnknownException struct {
	Reason string
}

// Error 实现 error 接口。
func (e *UnknownException) Error() string {
	return "Ice::UnknownException: " + e.Reason
}

// IceName 返回规范异常名。
func (e *UnknownException) IceName() string { return "Ice::UnknownException" }
