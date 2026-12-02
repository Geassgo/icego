/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description 实现 Communicator：属性、连接缓存与 Proxy 创建
--------------------------------
Communicator 是 Ice 运行时的入口：

	comm, _ := ice.NewCommunicator()
	defer comm.Destroy()

	p, _ := comm.StringToProxy("greeter:tcp -h 127.0.0.1 -p 10000")
	err := p.IcePing(ctx)

v1 每个 endpoint 复用一个 TCP 连接；连接在 Destroy 时统一关闭。
*/

package ice

import (
	"crypto/tls"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Geassgo/icego/internal/transport"
)

// options 保存 NewCommunicator 的可选配置。
type options struct {
	props  map[string]string
	logger Logger
}

// Option 是 Communicator 的配置函数。
type Option func(*options)

// WithProperty 设置单个 Ice 属性。
//
// 示例：
//
//	comm, _ := ice.NewCommunicator(ice.WithProperty("Ice.ConnectTimeout", "3000"))
func WithProperty(key, value string) Option {
	return func(o *options) {
		o.props[key] = value
	}
}

// WithProperties 批量设置 Ice 属性。
func WithProperties(values map[string]string) Option {
	return func(o *options) {
		for k, v := range values {
			o.props[k] = v
		}
	}
}

// WithLogger 设置日志实现；传 nil 表示关闭日志。
func WithLogger(l Logger) Option {
	return func(o *options) {
		o.logger = l
	}
}

// Communicator 持有运行时配置、连接缓存与日志。
type Communicator struct {
	props  *Properties
	logger Logger

	traceNetworkLevel  int
	traceProtocolLevel int

	maxMessageSize    int
	connectTimeout    time.Duration
	invocationTimeout time.Duration
	idleTimeout       time.Duration
	compressThreshold int

	// tlsConfig 是客户端 TLS 基础配置；tlsErr 记录构建失败原因。
	tlsConfig *tls.Config
	tlsErr    error

	mu     sync.Mutex
	conns  map[string]*Connection
	closed bool

	// dialLocks 保证同一 endpoint 同时只有一个建连流程。
	dialLocks map[string]*sync.Mutex

	// exceptions 用户异常元数据表：type ID → 构造函数与字段读取函数。
	exceptions map[string]ExceptionMeta
	// classes Slice class 元数据表：type ID → 构造函数与字段读取函数。
	classes map[string]ClassMeta
}

// NewCommunicator 创建 Communicator。
//
// 默认值：
//   - Ice.Default.Host = localhost
//   - Ice.Default.Port = 10000
//   - Ice.Default.Protocol = tcp
//   - Ice.MessageSizeMax = 1024 (KB)
//   - Ice.ConnectTimeout = 10000 ms
//   - Ice.InvocationTimeout = 0（不限制）
//
// 示例：
//
//	comm, err := ice.NewCommunicator(
//	    ice.WithProperty("Ice.ConnectTimeout", "5000"),
//	    ice.WithProperty("Ice.InvocationTimeout", "3000"),
//	)
func NewCommunicator(opts ...Option) (*Communicator, error) {
	o := options{props: make(map[string]string)}
	for _, opt := range opts {
		opt(&o)
	}

	props := NewProperties()
	props.Set("Ice.Default.Host", "localhost")
	props.Set("Ice.Default.Port", "10000")
	props.Set("Ice.Default.Protocol", "tcp")
	props.Set("Ice.MessageSizeMax", "1024")
	props.Set("Ice.ConnectTimeout", "10000")
	props.Set("Ice.InvocationTimeout", "0")
	props.Set("Ice.IdleTimeout", "60000")
	props.Set("Ice.Compress", "false")
	props.Set("Ice.Compress.Threshold", "1000")
	props.Set("Ice.Trace.Network", "0")
	props.Set("Ice.Trace.Protocol", "0")
	props.Set("IceSSL.CAs", "")
	props.Set("IceSSL.CertFile", "")
	props.Set("IceSSL.KeyFile", "")
	props.Set("IceSSL.VerifyPeer", "2")
	props.Set("IceSSL.CheckCertName", "true")
	for k, v := range o.props {
		props.Set(k, v)
	}

	messageSizeKB := props.GetInt("Ice.MessageSizeMax", 1024)
	if messageSizeKB <= 0 {
		messageSizeKB = 1024
	}

	logger := o.logger
	if logger == nil {
		logger = &stderrLogger{}
	}

	c := &Communicator{
		props:              props,
		logger:             logger,
		traceNetworkLevel:  props.GetInt("Ice.Trace.Network", 0),
		traceProtocolLevel: props.GetInt("Ice.Trace.Protocol", 0),
		maxMessageSize:     messageSizeKB * 1024,
		connectTimeout:     props.GetDuration("Ice.ConnectTimeout", 10*time.Second),
		invocationTimeout:  props.GetDuration("Ice.InvocationTimeout", 0),
		idleTimeout:        props.GetDuration("Ice.IdleTimeout", 60*time.Second),
		compressThreshold:  props.GetInt("Ice.Compress.Threshold", 1000),
		conns:              make(map[string]*Connection),
		dialLocks:          make(map[string]*sync.Mutex),
		exceptions:         make(map[string]ExceptionMeta),
		classes:            make(map[string]ClassMeta),
	}
	if c.compressThreshold < 0 {
		c.compressThreshold = 0
	}

	c.tlsConfig, c.tlsErr = transport.ClientConfig(transport.TLSOptions{
		CAsFile:       props.GetString("IceSSL.CAs", ""),
		CertFile:      props.GetString("IceSSL.CertFile", ""),
		KeyFile:       props.GetString("IceSSL.KeyFile", ""),
		VerifyPeer:    props.GetInt("IceSSL.VerifyPeer", 2),
		CheckCertName: props.GetBool("IceSSL.CheckCertName", true),
	})
	return c, nil
}

// tlsClientConfig 返回针对目标主机的 TLS 配置副本。
func (c *Communicator) tlsClientConfig(serverName string) (*tls.Config, error) {
	if c.tlsErr != nil {
		return nil, c.tlsErr
	}
	if c.tlsConfig == nil {
		return nil, fmt.Errorf("ice: TLS config is not initialized")
	}
	cfg := c.tlsConfig.Clone()
	cfg.ServerName = serverName
	return cfg, nil
}

// removeConnection 从缓存中移除指定连接（连接关闭时调用）。
func (c *Communicator) removeConnection(key string, conn *Connection) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.conns[key]; ok && existing == conn {
		delete(c.conns, key)
	}
}

// NewCommunicatorFromArgs 从命令行风格参数创建 Communicator。
//
// 支持：
//   - --Ice.Key=Value
//   - --Ice.Config=path
//
// 其他参数会被忽略。
func NewCommunicatorFromArgs(args []string) (*Communicator, error) {
	values := make(map[string]string)
	for _, arg := range args {
		if !strings.HasPrefix(arg, "--Ice.") {
			continue
		}
		kv := strings.TrimPrefix(arg, "--")
		idx := strings.IndexByte(kv, '=')
		if idx <= 0 {
			continue
		}
		key := kv[:idx]
		value := kv[idx+1:]
		if key == "Ice.Config" {
			loaded, err := loadConfigFile(value)
			if err != nil {
				return nil, err
			}
			for k, v := range loaded {
				values[k] = v
			}
			continue
		}
		values[key] = value
	}
	return NewCommunicator(WithProperties(values))
}

// StringToProxy 把字符串解析为 Proxy。
//
// 示例：
//
//	p, err := comm.StringToProxy("greeter -f facet:tcp -h 127.0.0.1 -p 10000")
func (c *Communicator) StringToProxy(s string) (Proxy, error) {
	return parseProxy(c, s)
}

// ProxyToString 返回 Proxy 的字符串形式。
func (c *Communicator) ProxyToString(p Proxy) string {
	return p.IceToString()
}

// connection 返回 Proxy 可用的连接。
//
// v1 只使用第一个 endpoint；连接按 endpoint 字符串缓存。
// 同一 endpoint 的建连通过 dialLocks 串行化，避免并发调用重复拨号。
func (c *Communicator) connection(p Proxy) (*Connection, error) {
	if len(p.endpoints) == 0 {
		return nil, &NoEndpointException{Proxy: p.IceToString()}
	}
	ep := p.endpoints[0]
	key := ep.String()

	if conn, err := c.cachedConnection(key); conn != nil || err != nil {
		return conn, err
	}

	lock := c.dialLock(key)
	lock.Lock()
	defer lock.Unlock()

	// 双重检查：等待期间可能已有其他调用完成建连。
	if conn, err := c.cachedConnection(key); conn != nil || err != nil {
		return conn, err
	}

	conn, err := newConnection(c, ep)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		conn.close()
		return nil, &ConnectionLostException{Cause: fmt.Errorf("communicator destroyed")}
	}
	c.conns[key] = conn
	c.mu.Unlock()
	return conn, nil
}

// cachedConnection 返回缓存中的可用连接；不存在时返回 (nil, nil)。
func (c *Communicator) cachedConnection(key string) (*Connection, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, &ConnectionLostException{Cause: fmt.Errorf("communicator destroyed")}
	}
	if conn, ok := c.conns[key]; ok && !conn.isClosed() {
		return conn, nil
	}
	delete(c.conns, key)
	return nil, nil
}

// dialLock 返回指定 endpoint 的建连互斥锁。
func (c *Communicator) dialLock(key string) *sync.Mutex {
	c.mu.Lock()
	defer c.mu.Unlock()
	lock := c.dialLocks[key]
	if lock == nil {
		lock = &sync.Mutex{}
		c.dialLocks[key] = lock
	}
	return lock
}

// Destroy 关闭所有连接并使 Communicator 失效。
//
// Destroy 可重复调用。
func (c *Communicator) Destroy() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	conns := make([]*Connection, 0, len(c.conns))
	for _, conn := range c.conns {
		conns = append(conns, conn)
	}
	c.conns = make(map[string]*Connection)
	c.dialLocks = make(map[string]*sync.Mutex)
	c.mu.Unlock()

	for _, conn := range conns {
		conn.close()
	}
	return nil
}

// traceNetwork 在 Ice.Trace.Network 开启时输出网络日志。
func (c *Communicator) traceNetwork(format string, args ...any) {
	if c.traceNetworkLevel <= 0 || c.logger == nil {
		return
	}
	c.logger.Trace("Network", fmt.Sprintf(format, args...))
}

// traceProtocol 在 Ice.Trace.Protocol 开启时输出协议日志。
func (c *Communicator) traceProtocol(format string, args ...any) {
	if c.traceProtocolLevel <= 0 || c.logger == nil {
		return
	}
	c.logger.Trace("Protocol", fmt.Sprintf(format, args...))
}
