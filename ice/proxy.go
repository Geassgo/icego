/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description 定义 Ice Proxy 值类型与字符串解析
--------------------------------
Proxy 是冰对象引用的不可变描述，包含：

- Identity 与 facet；
- endpoint 列表或 adapter ID；
- 调用模式（twoway/oneway/batch）；
- 编码版本（v1 固定 1.0）；
- 调用超时与压缩偏好。

所有 With 方法返回新值，不修改原 Proxy，便于并发共享。

支持的字符串形式：

	greeter:tcp -h 127.0.0.1 -p 10000
	demo/greeter -f facet:tcp -h 127.0.0.1 -p 10000
	greeter@AdapterId
*/

package ice

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ProxyMode 表示客户端希望的调用方式。
type ProxyMode byte

const (
	// ProxyTwoway 是默认模式，发送请求并等待回复。
	ProxyTwoway ProxyMode = 0
	// ProxyOneway 发送请求后不等待回复。
	ProxyOneway ProxyMode = 1
	// ProxyBatchOneway 批量 oneway，v1 暂不支持。
	ProxyBatchOneway ProxyMode = 2
	// ProxyDatagram 数据报，v1 不支持。
	ProxyDatagram ProxyMode = 3
	// ProxyBatchDatagram 批量数据报，v1 不支持。
	ProxyBatchDatagram ProxyMode = 4
)

// OperationMode 是请求消息中的操作模式。
type OperationMode byte

const (
	// ModeNormal 表示普通操作。
	ModeNormal OperationMode = 0
	// ModeNonmutating 已废弃，等价于 Idempotent。
	ModeNonmutating OperationMode = 1
	// ModeIdempotent 表示幂等操作，可安全重试。
	ModeIdempotent OperationMode = 2
)

// Proxy 是 Ice 对象引用的不可变值。
type Proxy struct {
	comm      *Communicator
	identity  Identity
	facet     string
	adapterID string
	endpoints []Endpoint
	mode      ProxyMode
	encoding  EncodingVersion
	timeout   time.Duration
	secure    bool
	compress  bool
}

// IceIdentity 返回对象身份。
func (p Proxy) IceIdentity() Identity {
	return p.identity
}

// IceFacet 返回 facet 名称；默认 facet 返回空字符串。
func (p Proxy) IceFacet() string {
	return p.facet
}

// IceAdapterID 返回间接代理的 adapter ID；直接代理返回空字符串。
func (p Proxy) IceAdapterID() string {
	return p.adapterID
}

// IceEncoding 返回代理使用的编码版本。
func (p Proxy) IceEncoding() EncodingVersion {
	return p.encoding
}

// IceMode 返回代理的调用模式。
func (p Proxy) IceMode() ProxyMode {
	return p.mode
}

// IceTimeout 返回代理级调用超时；0 表示使用 Communicator 默认值。
func (p Proxy) IceTimeout() time.Duration {
	return p.timeout
}

// IceSecure 返回代理是否要求安全传输。
func (p Proxy) IceSecure() bool {
	return p.secure
}

// IceIdentityWith 返回替换了 Identity 的新 Proxy。
//
// 示例：
//
//	p2 := p.IceIdentityWith(ice.Identity{Name: "other"})
func (p Proxy) IceIdentityWith(id Identity) Proxy {
	p.identity = id
	return p
}

// IceFacetWith 返回替换了 facet 的新 Proxy。
func (p Proxy) IceFacetWith(facet string) Proxy {
	p.facet = facet
	return p
}

// IceModeWith 返回替换了调用模式的新 Proxy。
func (p Proxy) IceModeWith(mode ProxyMode) Proxy {
	p.mode = mode
	return p
}

// IceOneway 返回 oneway 模式的 Proxy。
func (p Proxy) IceOneway() Proxy {
	return p.IceModeWith(ProxyOneway)
}

// IceBatchOneway 返回 batch oneway 模式的 Proxy。
//
// batch 请求先缓存在连接上，调用 IceFlushBatchRequests 或队列达到上限时发送。
func (p Proxy) IceBatchOneway() Proxy {
	return p.IceModeWith(ProxyBatchOneway)
}

// IceFlushBatchRequests 发送当前 Proxy 所用连接上缓存的 batch oneway 请求。
//
// 参数：
//   - ctx：用于提前取消；已取消时直接返回 ctx.Err()。
//
// 示例：
//
//	batch := p.IceBatchOneway()
//	_ = batch.IcePing(ctx)
//	_ = batch.IcePing(ctx)
//	_ = batch.IceFlushBatchRequests(ctx)
func (p Proxy) IceFlushBatchRequests(ctx context.Context) error {
	if p.comm == nil {
		return &ProtocolException{Message: "proxy has no communicator"}
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	conn, err := p.comm.connection(p)
	if err != nil {
		return err
	}
	return conn.flushBatch()
}

// IceTwoway 返回 twoway 模式的 Proxy。
func (p Proxy) IceTwoway() Proxy {
	return p.IceModeWith(ProxyTwoway)
}

// IceTimeoutWith 返回替换了调用超时的新 Proxy。
func (p Proxy) IceTimeoutWith(d time.Duration) Proxy {
	p.timeout = d
	return p
}

// IceSecureWith 返回设置安全标记的新 Proxy。
func (p Proxy) IceSecureWith(secure bool) Proxy {
	p.secure = secure
	return p
}

// IceCompress 返回代理是否请求压缩。
//
// 代理级 compress 标记或首个 endpoint 的 -z 任一为真即返回 true。
func (p Proxy) IceCompress() bool {
	if p.compress {
		return true
	}
	return len(p.endpoints) > 0 && p.endpoints[0].Compress
}

// IceCompressWith 返回设置压缩偏好的新 Proxy。
func (p Proxy) IceCompressWith(compress bool) Proxy {
	p.compress = compress
	return p
}

// shouldCompress 综合代理与 Ice.Compress 属性判断是否压缩请求。
func (p Proxy) shouldCompress() bool {
	if p.IceCompress() {
		return true
	}
	return p.comm != nil && p.comm.props != nil && p.comm.props.GetBool("Ice.Compress", false)
}

// IceEncodingWith 返回替换编码版本的新 Proxy。
//
// v1 只支持 encoding 1.0；传入其他版本返回 ProtocolException。
func (p Proxy) IceEncodingWith(v EncodingVersion) (Proxy, error) {
	if v != Encoding10 {
		return Proxy{}, &ProtocolException{
			Message: fmt.Sprintf("encoding %s is not supported, only 1.0", v),
		}
	}
	p.encoding = v
	return p, nil
}

// IceToString 返回 Proxy 的字符串表示。
func (p Proxy) IceToString() string {
	var b strings.Builder
	b.WriteString(p.identity.String())
	if p.facet != "" {
		b.WriteString(" -f ")
		b.WriteString(p.facet)
	}
	if p.adapterID != "" {
		b.WriteString("@")
		b.WriteString(p.adapterID)
		return b.String()
	}
	if len(p.endpoints) > 0 {
		b.WriteString(":")
		for i, ep := range p.endpoints {
			if i > 0 {
				b.WriteString(":")
			}
			b.WriteString(ep.String())
		}
	}
	return b.String()
}

// String 实现 fmt.Stringer。
func (p Proxy) String() string {
	return p.IceToString()
}

// parseProxy 解析 Ice 字符串化 Proxy。
func parseProxy(comm *Communicator, s string) (Proxy, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Proxy{}, fmt.Errorf("ice: empty proxy string")
	}

	head := s
	tail := ""
	hasEndpoints := false
	if idx := strings.IndexByte(s, ':'); idx >= 0 {
		head = strings.TrimSpace(s[:idx])
		tail = strings.TrimSpace(s[idx+1:])
		hasEndpoints = true
	}

	adapterID := ""
	if !hasEndpoints {
		if at := strings.IndexByte(head, '@'); at >= 0 {
			adapterID = strings.TrimSpace(head[at+1:])
			head = strings.TrimSpace(head[:at])
			if adapterID == "" {
				return Proxy{}, fmt.Errorf("ice: empty adapter id in proxy")
			}
		}
	}

	fields := strings.Fields(head)
	if len(fields) == 0 {
		return Proxy{}, fmt.Errorf("ice: missing object identity")
	}

	identity, err := parseIdentity(fields[0])
	if err != nil {
		return Proxy{}, err
	}

	p := Proxy{
		comm:      comm,
		identity:  identity,
		adapterID: adapterID,
		encoding:  Encoding10,
	}

	for i := 1; i < len(fields); i++ {
		switch fields[i] {
		case "-f":
			i++
			if i >= len(fields) {
				return Proxy{}, fmt.Errorf("ice: proxy option -f requires a facet")
			}
			p.facet = fields[i]
		case "-e":
			i++
			if i >= len(fields) {
				return Proxy{}, fmt.Errorf("ice: proxy option -e requires a version")
			}
			if fields[i] != "1.0" {
				return Proxy{}, &ProtocolException{
					Message: fmt.Sprintf("encoding %s is not supported, only 1.0", fields[i]),
				}
			}
		case "-t":
			i++
			if i >= len(fields) {
				return Proxy{}, fmt.Errorf("ice: proxy option -t requires milliseconds")
			}
			ms, err := strconv.Atoi(fields[i])
			if err != nil || ms < 0 {
				return Proxy{}, fmt.Errorf("ice: invalid proxy timeout %q", fields[i])
			}
			p.timeout = time.Duration(ms) * time.Millisecond
		default:
			return Proxy{}, fmt.Errorf("ice: unknown proxy option %q", fields[i])
		}
	}

	if hasEndpoints {
		if tail == "" {
			return Proxy{}, fmt.Errorf("ice: missing endpoint list")
		}
		endpoints, err := parseEndpointList(tail, commEndpointDefaults(comm))
		if err != nil {
			return Proxy{}, err
		}
		p.endpoints = endpoints
	}
	return p, nil
}

// commEndpointDefaults 读取 Communicator 的 Ice.Default.* 属性作为 endpoint 缺省值。
func commEndpointDefaults(comm *Communicator) endpointDefaults {
	def := defaultEndpointDefaults()
	if comm == nil || comm.props == nil {
		return def
	}
	def.transport = strings.ToLower(comm.props.GetString("Ice.Default.Protocol", def.transport))
	def.host = comm.props.GetString("Ice.Default.Host", def.host)
	def.port = comm.props.GetInt("Ice.Default.Port", def.port)
	return def
}

// parseIdentity 解析 "category/name" 或 "name"。
func parseIdentity(s string) (Identity, error) {
	if s == "" {
		return Identity{}, fmt.Errorf("ice: empty identity")
	}
	if idx := strings.IndexByte(s, '/'); idx >= 0 {
		category := s[:idx]
		name := s[idx+1:]
		if name == "" {
			return Identity{}, fmt.Errorf("ice: identity %q has empty name", s)
		}
		return Identity{Name: name, Category: category}, nil
	}
	return Identity{Name: s}, nil
}
