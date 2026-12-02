/*
--------------------------------
@Create 2026/12/02 18:25
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 18:25
@Description Ice 1.0 Proxy 值编解码
--------------------------------
本文件实现 Proxy 作为参数/返回值时的 1.0 编码：

	Identity(name, category)
	facet StringSeq（0 或 1 个元素）
	mode byte
	secure bool
	endpoint 数量 size
	  非 0：每个 endpoint 为 short 类型 + Encapsulation
	  为 0：adapter ID string

空 Proxy 只写两个空字符串，不写后续字段。

endpoint 的 Encapsulation 直接使用底层 wire 读写，避免与外层
请求参数的 Encapsulation 冲突（Ice 允许端点封装嵌套在参数封装内）。

示例：

	_ = e.WriteProxy(prx)
	p, err := d.ReadProxy()
*/

package ice

import (
	"fmt"
	"time"

	"github.com/Geassgo/icego/internal/wire"
)

// Ice 1.0 endpoint 类型值。
const (
	endpointTypeTCP int16 = 1
	endpointTypeSSL int16 = 2
	endpointTypeUDP int16 = 3
)

// WriteProxy 按 Ice 1.0 写入一个 Proxy 值。
//
// 参数：
//   - p：待写入的 Proxy；零值表示空 Proxy。
//
// 示例：
//
//	_ = e.WriteProxy(p)
func (e *Encoder) WriteProxy(p Proxy) error {
	if err := e.WriteString(p.identity.Name); err != nil {
		return err
	}
	if err := e.WriteString(p.identity.Category); err != nil {
		return err
	}
	if p.identity.Name == "" && p.identity.Category == "" {
		return nil
	}

	if p.facet == "" {
		if err := e.WriteSize(0); err != nil {
			return err
		}
	} else {
		if err := e.WriteSize(1); err != nil {
			return err
		}
		if err := e.WriteString(p.facet); err != nil {
			return err
		}
	}
	if err := e.WriteByte(byte(p.mode)); err != nil {
		return err
	}
	if err := e.WriteBool(p.secure); err != nil {
		return err
	}

	if len(p.endpoints) == 0 {
		if err := e.WriteSize(0); err != nil {
			return err
		}
		return e.WriteString(p.adapterID)
	}
	if err := e.WriteSize(len(p.endpoints)); err != nil {
		return err
	}
	for _, ep := range p.endpoints {
		if err := e.writeEndpoint(ep); err != nil {
			return err
		}
	}
	return nil
}

// writeEndpoint 写入单个 endpoint：short 类型 + Encapsulation。
//
// Encapsulation 直接操作底层缓冲，允许嵌套在外层参数封装内。
func (e *Encoder) writeEndpoint(ep Endpoint) error {
	typ, ok := endpointTypeValue(ep.Transport)
	if !ok {
		return marshalf("unsupported endpoint transport %q", ep.Transport)
	}
	if err := e.WriteShort(typ); err != nil {
		return err
	}

	start := wire.StartEncapsulation(e.w, Encoding10.Major, Encoding10.Minor)
	if err := e.WriteString(ep.Host); err != nil {
		return err
	}
	if err := e.WriteInt(int32(ep.Port)); err != nil {
		return err
	}
	if ep.Transport == "udp" {
		// protocolMajor/Minor = 1.0，encodingMajor/Minor = 1.0。
		for _, b := range []byte{1, 0, 1, 0} {
			if err := e.WriteByte(b); err != nil {
				return err
			}
		}
	} else {
		var timeout int32
		if ep.Timeout > 0 {
			timeout = int32(ep.Timeout.Milliseconds())
		}
		if err := e.WriteInt(timeout); err != nil {
			return err
		}
	}
	if err := e.WriteBool(ep.Compress); err != nil {
		return err
	}
	if err := wire.EndEncapsulation(e.w, start); err != nil {
		return marshalWrap("end endpoint encapsulation", err)
	}
	return nil
}

// endpointTypeValue 返回 endpoint 字符串类型对应的 1.0 数值。
func endpointTypeValue(transport string) (int16, bool) {
	switch transport {
	case "tcp":
		return endpointTypeTCP, true
	case "ssl":
		return endpointTypeSSL, true
	case "udp":
		return endpointTypeUDP, true
	default:
		return 0, false
	}
}

// ReadProxy 按 Ice 1.0 读取一个 Proxy 值。
//
// 返回值：
//   - 解析后的 Proxy；空 Proxy 返回零值；
//   - 数据非法或截断时返回 UnmarshalException。
//
// 示例：
//
//	p, err := d.ReadProxy()
func (d *Decoder) ReadProxy() (Proxy, error) {
	name, err := d.ReadString()
	if err != nil {
		return Proxy{}, err
	}
	category, err := d.ReadString()
	if err != nil {
		return Proxy{}, err
	}
	if name == "" && category == "" {
		return Proxy{}, nil
	}

	p := Proxy{
		comm:     d.comm,
		identity: Identity{Name: name, Category: category},
		encoding: Encoding10,
	}

	facets, err := d.ReadSequenceSize()
	if err != nil {
		return Proxy{}, err
	}
	if facets > 1 {
		return Proxy{}, unmarshalf("proxy facet sequence has %d elements", facets)
	}
	for i := 0; i < facets; i++ {
		facet, err := d.ReadString()
		if err != nil {
			return Proxy{}, err
		}
		p.facet = facet
	}

	mode, err := d.ReadByte()
	if err != nil {
		return Proxy{}, err
	}
	p.mode = ProxyMode(mode)

	secure, err := d.ReadBool()
	if err != nil {
		return Proxy{}, err
	}
	p.secure = secure

	n, err := d.ReadSequenceSize()
	if err != nil {
		return Proxy{}, err
	}
	if n == 0 {
		p.adapterID, err = d.ReadString()
		if err != nil {
			return Proxy{}, err
		}
		return p, nil
	}

	p.endpoints = make([]Endpoint, 0, n)
	for i := 0; i < n; i++ {
		ep, err := d.readEndpoint()
		if err != nil {
			return Proxy{}, err
		}
		p.endpoints = append(p.endpoints, ep)
	}
	return p, nil
}

// readEndpoint 读取单个 endpoint：short 类型 + Encapsulation。
func (d *Decoder) readEndpoint() (Endpoint, error) {
	typ, err := d.ReadShort()
	if err != nil {
		return Endpoint{}, err
	}

	_, _, end, err := wire.ReadEncapsulationHeader(d.r)
	if err != nil {
		return Endpoint{}, unmarshalWrap("read endpoint encapsulation", err)
	}

	var ep Endpoint
	switch typ {
	case endpointTypeTCP, endpointTypeSSL:
		ep.Transport = "tcp"
		if typ == endpointTypeSSL {
			ep.Transport = "ssl"
		}
		if err := readInetEndpoint(d, &ep); err != nil {
			return Endpoint{}, err
		}
	case endpointTypeUDP:
		ep.Transport = "udp"
		if err := readUDPEndpoint(d, &ep); err != nil {
			return Endpoint{}, err
		}
	default:
		// 未知 endpoint：保留占位并跳过封装内容。
		ep.Transport = fmt.Sprintf("unknown-%d", typ)
	}

	pos := d.Position()
	if pos > end {
		return Endpoint{}, unmarshalf("endpoint encapsulation overrun by %d bytes", pos-end)
	}
	if pos < end {
		if err := d.Skip(end - pos); err != nil {
			return Endpoint{}, err
		}
	}
	return ep, nil
}

// readInetEndpoint 读取 tcp/ssl endpoint 字段。
func readInetEndpoint(d *Decoder, ep *Endpoint) error {
	host, err := d.ReadString()
	if err != nil {
		return err
	}
	port, err := d.ReadInt()
	if err != nil {
		return err
	}
	timeout, err := d.ReadInt()
	if err != nil {
		return err
	}
	compress, err := d.ReadBool()
	if err != nil {
		return err
	}
	ep.Host = host
	ep.Port = int(port)
	if timeout > 0 {
		ep.Timeout = time.Duration(timeout) * time.Millisecond
	}
	ep.Compress = compress
	return nil
}

// readUDPEndpoint 读取 udp endpoint 字段（版本字段读后忽略）。
func readUDPEndpoint(d *Decoder, ep *Endpoint) error {
	host, err := d.ReadString()
	if err != nil {
		return err
	}
	port, err := d.ReadInt()
	if err != nil {
		return err
	}
	for i := 0; i < 4; i++ {
		if _, err := d.ReadByte(); err != nil {
			return err
		}
	}
	compress, err := d.ReadBool()
	if err != nil {
		return err
	}
	ep.Host = host
	ep.Port = int(port)
	ep.Compress = compress
	return nil
}
