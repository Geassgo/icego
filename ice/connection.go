/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description 实现 Ice TCP 连接、ValidateConnection 握手与请求分发
--------------------------------
连接生命周期：

	Dial → Validating → Active → Closing → Closed

关键规则：
  - 打开连接的一方必须等待 ValidateConnection 后才能发送请求；
  - 每个 twoway 请求分配唯一非零 requestId；
  - oneway 请求 requestId 为 0，不等待回复；
  - 连接关闭时，所有未完成请求以 ConnectionLostException 失败。

本文件不处理 Proxy 语义与业务解码，只负责字节收发与请求关联。
*/

package ice

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Geassgo/icego/internal/protocol"
)

// replyResult 是读循环交给等待方的回复结果。
type replyResult struct {
	status  byte
	payload []byte
	err     error
}

// pendingRequest 表示一个等待回复的 twoway 请求。
type pendingRequest struct {
	operation string
	done      chan replyResult
}

// Connection 表示一条已建立的 Ice TCP 连接。
type Connection struct {
	comm     *Communicator
	endpoint Endpoint
	conn     net.Conn
	reader   *bufio.Reader

	writeMu sync.Mutex

	mu      sync.Mutex
	nextID  int32
	pending map[int32]*pendingRequest
	err     error

	ready     chan struct{}
	readyOnce sync.Once

	closed    chan struct{}
	closeOnce sync.Once
}

// newConnection 建立 TCP 连接并等待对端 ValidateConnection。
func newConnection(comm *Communicator, ep Endpoint) (*Connection, error) {
	if ep.Transport != "tcp" {
		return nil, &ConnectFailedException{
			Endpoint: ep.String(),
			Cause:    fmt.Errorf("transport %q is not supported in v1", ep.Transport),
		}
	}

	timeout := comm.connectTimeout
	if ep.Timeout > 0 && (timeout <= 0 || ep.Timeout < timeout) {
		timeout = ep.Timeout
	}

	dialer := net.Dialer{Timeout: timeout}
	raw, err := dialer.Dial("tcp", net.JoinHostPort(ep.Host, strconv.Itoa(ep.Port)))
	if err != nil {
		return nil, &ConnectFailedException{Endpoint: ep.String(), Cause: err}
	}

	c := &Connection{
		comm:     comm,
		endpoint: ep,
		conn:     raw,
		reader:   bufio.NewReader(raw),
		pending:  make(map[int32]*pendingRequest),
		ready:    make(chan struct{}),
		closed:   make(chan struct{}),
	}
	go c.readLoop()

	wait := timeout
	if wait <= 0 {
		wait = 10 * time.Second
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-c.ready:
		comm.traceNetwork("connected %s", ep.String())
		return c, nil
	case <-c.closed:
		return nil, c.closeError()
	case <-timer.C:
		err := &ConnectTimeoutException{Endpoint: ep.String(), Timeout: wait.String()}
		c.fail(err)
		return nil, err
	}
}

// isClosed 返回连接是否已关闭。
func (c *Connection) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

// closeError 返回连接关闭原因。
func (c *Connection) closeError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return c.err
	}
	return &ConnectionLostException{}
}

// markReady 标记已收到 ValidateConnection。
func (c *Connection) markReady() {
	c.readyOnce.Do(func() {
		close(c.ready)
	})
}

// nextRequestID 分配一个非零 requestId。
func (c *Connection) nextRequestID() int32 {
	for {
		id := atomic.AddInt32(&c.nextID, 1)
		if id != 0 {
			return id
		}
	}
}

// addPending 注册等待回复的请求。
func (c *Connection) addPending(id int32, operation string) *pendingRequest {
	p := &pendingRequest{
		operation: operation,
		done:      make(chan replyResult, 1),
	}
	c.mu.Lock()
	c.pending[id] = p
	c.mu.Unlock()
	return p
}

// removePending 移除请求，避免超时后仍然占用内存。
func (c *Connection) removePending(id int32) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

// fail 关闭连接并让所有未完成请求失败。
func (c *Connection) fail(err error) {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		if c.err == nil {
			c.err = err
		}
		finalErr := c.err
		pending := c.pending
		c.pending = make(map[int32]*pendingRequest)
		c.mu.Unlock()

		_ = c.conn.Close()
		close(c.closed)

		for _, p := range pending {
			p.done <- replyResult{err: finalErr}
		}
		c.comm.traceNetwork("connection closed %s: %v", c.endpoint.String(), finalErr)
	})
}

// close 优雅关闭连接。
func (c *Connection) close() {
	if c.isClosed() {
		return
	}
	_ = c.sendMessage(protocol.MsgCloseConnection, nil)
	c.fail(&ConnectionLostException{Cause: fmt.Errorf("connection closed by client")})
}

// sendMessage 发送一条完整协议消息。
func (c *Connection) sendMessage(msgType byte, body []byte) error {
	total := protocol.HeaderSize + len(body)
	if total > c.comm.maxMessageSize {
		return &ProtocolException{
			Message: fmt.Sprintf("message size %d exceeds limit %d", total, c.comm.maxMessageSize),
		}
	}

	h := protocol.Header{
		ProtocolMajor: protocol.ProtocolMajor,
		ProtocolMinor: protocol.ProtocolMinor,
		EncodingMajor: protocol.EncodingMajor,
		EncodingMinor: protocol.EncodingMinor,
		MessageType:   msgType,
		Compression:   protocol.CompressionNone,
		MessageSize:   int32(total),
	}

	buf := make([]byte, 0, total)
	buf = h.AppendTo(buf)
	buf = append(buf, body...)

	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if err := writeAll(c.conn, buf); err != nil {
		return &ConnectionLostException{Cause: err}
	}
	return nil
}

// readLoop 持续读取对端消息并分发给等待方。
func (c *Connection) readLoop() {
	for {
		h, err := protocol.ReadHeader(c.reader)
		if err != nil {
			c.fail(&ConnectionLostException{Cause: err})
			return
		}

		if int(h.MessageSize) > c.comm.maxMessageSize {
			c.fail(&ProtocolException{
				Message: fmt.Sprintf("message size %d exceeds limit %d", h.MessageSize, c.comm.maxMessageSize),
			})
			return
		}

		bodyLen := int(h.MessageSize) - protocol.HeaderSize
		body := make([]byte, bodyLen)
		if bodyLen > 0 {
			if _, err := io.ReadFull(c.reader, body); err != nil {
				c.fail(&ConnectionLostException{Cause: err})
				return
			}
		}

		c.comm.traceProtocol("recv %s", h.String())

		switch h.MessageType {
		case protocol.MsgValidateConnection:
			c.markReady()
		case protocol.MsgCloseConnection:
			c.fail(&ConnectionLostException{Cause: fmt.Errorf("peer closed connection")})
			return
		case protocol.MsgReply:
			if err := c.handleReply(h, body); err != nil {
				c.fail(err)
				return
			}
		default:
			c.fail(&ProtocolException{
				Message: fmt.Sprintf("unexpected message type %d from server", h.MessageType),
			})
			return
		}
	}
}

// handleReply 把回复交给对应的等待请求。
func (c *Connection) handleReply(h protocol.Header, body []byte) error {
	if h.Compression == protocol.CompressionCompressed {
		return &ProtocolException{Message: "compressed replies are not supported in v1"}
	}
	if len(body) < 5 {
		return &ProtocolException{Message: fmt.Sprintf("reply body too short: %d", len(body))}
	}

	requestID := int32(binary.LittleEndian.Uint32(body[0:4]))
	status := body[4]
	payload := body[5:]

	c.mu.Lock()
	p := c.pending[requestID]
	c.mu.Unlock()

	if p == nil {
		c.comm.traceProtocol("discard reply for unknown requestId=%d", requestID)
		return nil
	}
	p.done <- replyResult{status: status, payload: payload}
	return nil
}

// writeAll 保证把 p 全部写入 w。
func writeAll(w io.Writer, p []byte) error {
	for len(p) > 0 {
		n, err := w.Write(p)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		p = p[n:]
	}
	return nil
}
