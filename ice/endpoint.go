/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description 解析 Ice endpoint 与 endpoint 列表
--------------------------------
支持的 endpoint 语法（v1）：

	tcp -h 127.0.0.1 -p 10000 -t 3000 -z
	ssl -h host -p 40605
	udp -h host -p 10000

v1 只真正连接 tcp；ssl 与 udp 会解析但拨号阶段报“不支持”。
多个 endpoint 以 ':' 分隔，例如：

	tcp -h host1 -p 10000:tcp -h host2 -p 10001

解析器只在“冒号后紧跟传输类型关键字”时切分，避免误伤 IPv6 地址。
*/

package ice

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Endpoint 表示一个已解析的 Ice endpoint。
//
// 字段说明：
//   - Transport：传输类型，tcp/ssl/udp；
//   - Host：主机名或 IP；
//   - Port：端口；
//   - Timeout：连接/调用超时（来自 -t，毫秒）；
//   - Compress：是否请求压缩（来自 -z）。
type Endpoint struct {
	Transport string
	Host      string
	Port      int
	Timeout   time.Duration
	Compress  bool
}

// String 返回规范化的 endpoint 字符串。
//
// 示例：
//
//	tcp -h 127.0.0.1 -p 10000
func (e Endpoint) String() string {
	var b strings.Builder
	b.WriteString(e.Transport)
	b.WriteString(" -h ")
	b.WriteString(e.Host)
	b.WriteString(" -p ")
	b.WriteString(strconv.Itoa(e.Port))
	if e.Timeout > 0 {
		b.WriteString(" -t ")
		b.WriteString(strconv.FormatInt(e.Timeout.Milliseconds(), 10))
	}
	if e.Compress {
		b.WriteString(" -z")
	}
	return b.String()
}

// endpointDefaults 是 endpoint 缺省值。
type endpointDefaults struct {
	// transport 缺省传输类型，来自 Ice.Default.Protocol。
	transport string
	// host 缺省主机，来自 Ice.Default.Host。
	host string
	// port 缺省端口，来自 Ice.Default.Port。
	port int
}

// defaultEndpointDefaults 返回不依赖 Communicator 的缺省值。
func defaultEndpointDefaults() endpointDefaults {
	return endpointDefaults{transport: "tcp", host: "localhost", port: 10000}
}

// ParseEndpoint 解析单个 endpoint 字符串。
//
// 参数：
//   - s：例如 "tcp -h 127.0.0.1 -p 10000"；省略传输类型时使用 tcp。
//
// 返回值：
//   - 解析后的 Endpoint；
//   - 语法错误、端口越界或未知选项时返回 error。
//
// 示例：
//
//	ep, err := ice.ParseEndpoint("tcp -h localhost -p 10000")
func ParseEndpoint(s string) (Endpoint, error) {
	return parseEndpoint(s, defaultEndpointDefaults())
}

// parseEndpoint 按给定缺省值解析 endpoint。
//
// 当字符串省略传输类型（以 -h/-p 等选项开头）时使用 def.transport。
func parseEndpoint(s string, def endpointDefaults) (Endpoint, error) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return Endpoint{}, fmt.Errorf("ice: empty endpoint")
	}
	if strings.HasPrefix(fields[0], "-") {
		fields = append([]string{def.transport}, fields...)
	}

	ep := Endpoint{
		Transport: strings.ToLower(fields[0]),
		Host:      def.host,
		Port:      def.port,
	}
	switch ep.Transport {
	case "tcp", "ssl", "udp":
	default:
		return Endpoint{}, fmt.Errorf("ice: unsupported transport %q", ep.Transport)
	}
	if ep.Port < 1 || ep.Port > 65535 {
		return Endpoint{}, fmt.Errorf("ice: invalid default port %d", ep.Port)
	}

	for i := 1; i < len(fields); i++ {
		switch fields[i] {
		case "-h":
			i++
			if i >= len(fields) {
				return Endpoint{}, fmt.Errorf("ice: endpoint option -h requires a host")
			}
			ep.Host = fields[i]
		case "-p":
			i++
			if i >= len(fields) {
				return Endpoint{}, fmt.Errorf("ice: endpoint option -p requires a port")
			}
			port, err := strconv.Atoi(fields[i])
			if err != nil || port < 1 || port > 65535 {
				return Endpoint{}, fmt.Errorf("ice: invalid port %q", fields[i])
			}
			ep.Port = port
		case "-t":
			i++
			if i >= len(fields) {
				return Endpoint{}, fmt.Errorf("ice: endpoint option -t requires milliseconds")
			}
			ms, err := strconv.Atoi(fields[i])
			if err != nil || ms < 0 {
				return Endpoint{}, fmt.Errorf("ice: invalid timeout %q", fields[i])
			}
			ep.Timeout = time.Duration(ms) * time.Millisecond
		case "-z", "--compress":
			ep.Compress = true
		case "--sourceAddress":
			i++ // 客户端不关心源地址，跳过其值
		default:
			return Endpoint{}, fmt.Errorf("ice: unknown endpoint option %q", fields[i])
		}
	}
	return ep, nil
}

// ParseEndpointList 解析以 ':' 分隔的多个 endpoint。
//
// 示例：
//
//	eps, err := ice.ParseEndpointList("tcp -h h1 -p 10000:tcp -h h2 -p 10001")
func ParseEndpointList(s string) ([]Endpoint, error) {
	return parseEndpointList(s, defaultEndpointDefaults())
}

// parseEndpointList 按给定缺省值解析以 ':' 分隔的 endpoint 列表。
func parseEndpointList(s string, def endpointDefaults) ([]Endpoint, error) {
	parts := splitEndpointList(s)
	eps := make([]Endpoint, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		ep, err := parseEndpoint(part, def)
		if err != nil {
			return nil, err
		}
		eps = append(eps, ep)
	}
	if len(eps) == 0 {
		return nil, fmt.Errorf("ice: empty endpoint list")
	}
	return eps, nil
}

// splitEndpointList 只在“冒号后紧跟传输类型”时切分。
func splitEndpointList(s string) []string {
	var parts []string
	rest := s
	for {
		idx := findEndpointSeparator(rest)
		if idx < 0 {
			parts = append(parts, strings.TrimSpace(rest))
			return parts
		}
		parts = append(parts, strings.TrimSpace(rest[:idx]))
		rest = strings.TrimSpace(rest[idx+1:])
	}
}

// findEndpointSeparator 返回下一个 endpoint 分隔冒号的位置。
func findEndpointSeparator(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] != ':' {
			continue
		}
		tail := strings.TrimSpace(s[i+1:])
		for _, transport := range []string{"tcp", "ssl", "udp"} {
			if tail == transport || strings.HasPrefix(tail, transport+" ") || strings.HasPrefix(tail, transport+"\t") {
				return i
			}
		}
	}
	return -1
}
