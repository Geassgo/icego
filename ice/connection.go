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
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Geassgo/icego/internal/protocol"
	"github.com/Geassgo/icego/internal/wire"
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

	// lastActivity 记录最近一次读写时间（Unix 纳秒），用于空闲关闭。
	lastActivity atomic.Int64

	// batchMu 保护 batchBody/batchCount（batch oneway 待发送队列）。
	batchMu    sync.Mutex
	batchBody  []byte
	batchCount int
}

// newConnection 建立 TCP/SSL 连接并等待对端 ValidateConnection。
func newConnection(comm *Communicator, ep Endpoint) (*Connection, error) {
	switch ep.Transport {
	case "tcp", "ssl":
	default:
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

	var conn net.Conn = raw
	if ep.Transport == "ssl" {
		cfg, err := comm.tlsClientConfig(ep.Host)
		if err != nil {
			_ = raw.Close()
			return nil, &ConnectFailedException{Endpoint: ep.String(), Cause: err}
		}
		tlsConn := tls.Client(raw, cfg)
		handshakeTimeout := timeout
		if handshakeTimeout <= 0 {
			handshakeTimeout = 10 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), handshakeTimeout)
		err = tlsConn.HandshakeContext(ctx)
		cancel()
		if err != nil {
			_ = raw.Close()
			return nil, &ConnectFailedException{Endpoint: ep.String(), Cause: err}
		}
		conn = tlsConn
	}

	c := &Connection{
		comm:     comm,
		endpoint: ep,
		conn:     conn,
		reader:   bufio.NewReader(conn),
		pending:  make(map[int32]*pendingRequest),
		ready:    make(chan struct{}),
		closed:   make(chan struct{}),
	}
	c.touch()
	go c.readLoop()
	go c.idleLoop()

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

// touch 更新最近活动时间。
func (c *Connection) touch() {
	c.lastActivity.Store(time.Now().UnixNano())
}

// idleSince 返回距离最近活动的时长。
func (c *Connection) idleSince() time.Duration {
	return time.Since(time.Unix(0, c.lastActivity.Load()))
}

// pendingCount 返回当前等待回复的请求数。
func (c *Connection) pendingCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.pending)
}

// idleLoop 在空闲超过 Ice.IdleTimeout 时关闭连接。
//
// 有 pending 请求时不关闭，由 InvocationTimeout 负责。
func (c *Connection) idleLoop() {
	idle := c.comm.idleTimeout
	if idle <= 0 {
		return
	}
	interval := idle / 2
	if interval < 50*time.Millisecond {
		interval = 50 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-c.closed:
			return
		case <-ticker.C:
			if c.pendingCount() > 0 {
				continue
			}
			if c.idleSince() >= idle {
				c.fail(&ConnectionLostException{
					Cause: fmt.Errorf("connection idle for %s", idle),
				})
				return
			}
		}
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
		c.comm.removeConnection(c.endpoint.String(), c)
	})
}

// close 优雅关闭连接。
func (c *Connection) close() {
	if c.isClosed() {
		return
	}
	_ = c.flushBatch()
	_ = c.sendMessage(protocol.MsgCloseConnection, nil)
	c.fail(&ConnectionLostException{Cause: fmt.Errorf("connection closed by client")})
}

// queueBatch 把一条不含 requestId 的请求体加入 batch oneway 队列。
//
// 队列超过消息大小上限时自动发送一条 BatchRequest。
func (c *Connection) queueBatch(entry []byte) error {
	c.batchMu.Lock()
	defer c.batchMu.Unlock()

	if len(entry)+4 > c.comm.maxMessageSize {
		return &ProtocolException{
			Message: fmt.Sprintf("batch request entry %d exceeds limit %d", len(entry)+4, c.comm.maxMessageSize),
		}
	}
	if c.batchCount > 0 && len(c.batchBody)+len(entry)+4 > c.comm.maxMessageSize {
		if err := c.flushBatchLocked(); err != nil {
			return err
		}
	}
	c.batchBody = append(c.batchBody, entry...)
	c.batchCount++
	return nil
}

// flushBatch 发送当前累积的 batch oneway 队列。
//
// 队列为空时直接返回。
func (c *Connection) flushBatch() error {
	c.batchMu.Lock()
	defer c.batchMu.Unlock()
	return c.flushBatchLocked()
}

// flushBatchLocked 在持有 batchMu 时发送 BatchRequest。
func (c *Connection) flushBatchLocked() error {
	if c.batchCount == 0 {
		return nil
	}
	body := make([]byte, 4, 4+len(c.batchBody))
	binary.LittleEndian.PutUint32(body, uint32(c.batchCount))
	body = append(body, c.batchBody...)

	c.batchBody = nil
	c.batchCount = 0
	return c.sendMessage(protocol.MsgBatchRequest, body)
}

// sendMessage 发送一条完整协议消息（不压缩消息体）。
func (c *Connection) sendMessage(msgType byte, body []byte) error {
	return c.sendMessageCompressed(msgType, body, false)
}

// sendMessageCompressed 发送一条完整协议消息，按需压缩消息体。
//
// 参数：
//   - msgType：消息类型；
//   - body：未压缩消息体；
//   - compress：是否允许压缩（仅当长度达到 Ice.Compress.Threshold 时生效）。
//
// 压缩状态：
//   - 空消息体：0；
//   - 未压缩：1（声明可接收压缩回复）；
//   - 已压缩：2。
func (c *Connection) sendMessageCompressed(msgType byte, body []byte, compress bool) error {
	status := protocol.CompressionAccept
	payload := body
	if len(body) == 0 {
		status = protocol.CompressionNone
	} else if compress && len(body) >= c.comm.compressThreshold {
		compressed, err := wire.Compress(body)
		if err != nil {
			return &MarshalException{Message: err.Error()}
		}
		payload = compressed
		status = protocol.CompressionCompressed
	}

	total := protocol.HeaderSize + len(payload)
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
		Compression:   status,
		MessageSize:   int32(total),
	}

	buf := make([]byte, 0, total)
	buf = h.AppendTo(buf)
	buf = append(buf, payload...)

	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if err := writeAll(c.conn, buf); err != nil {
		return &ConnectionLostException{Cause: err}
	}
	c.touch()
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
		c.touch()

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
	switch h.Compression {
	case protocol.CompressionCompressed:
		plain, err := wire.Decompress(body, c.comm.maxMessageSize)
		if err != nil {
			return &ProtocolException{Message: err.Error()}
		}
		body = plain
	case protocol.CompressionNone, protocol.CompressionAccept:
	default:
		return &ProtocolException{
			Message: fmt.Sprintf("invalid compression status %d", h.Compression),
		}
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
