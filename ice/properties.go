/*
--------------------------------
@Create 2026/12/01 21:40
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:40
@Description 实现 Ice 属性集合与配置文件加载
--------------------------------
v1 使用简化的 Ice 属性：

	Ice.Default.Host
	Ice.Default.Port
	Ice.MessageSizeMax
	Ice.ConnectTimeout
	Ice.InvocationTimeout
	Ice.IdleTimeout
	Ice.Compress
	Ice.Compress.Threshold
	Ice.Trace.Network
	Ice.Trace.Protocol
	IceSSL.CAs
	IceSSL.CertFile
	IceSSL.KeyFile
	IceSSL.VerifyPeer
	IceSSL.CheckCertName

属性来源：
  - 代码默认值；
  - WithProperty / WithProperties；
  - --Ice.Key=Value 命令行；
  - --Ice.Config=file 配置文件。
*/

package ice

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Properties 是只读快照式的属性集合。
type Properties struct {
	values map[string]string
}

// NewProperties 创建空属性集合。
func NewProperties() *Properties {
	return &Properties{values: make(map[string]string)}
}

// Set 设置一个属性值。
func (p *Properties) Set(key, value string) {
	p.values[key] = value
}

// Get 返回属性值；不存在时返回空字符串。
func (p *Properties) Get(key string) string {
	return p.values[key]
}

// GetString 返回字符串属性，不存在时返回 def。
func (p *Properties) GetString(key, def string) string {
	if v, ok := p.values[key]; ok {
		return v
	}
	return def
}

// GetInt 返回整数属性，不存在或非法时返回 def。
func (p *Properties) GetInt(key string, def int) int {
	v, ok := p.values[key]
	if !ok {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

// GetBool 返回布尔属性，不存在或非法时返回 def。
func (p *Properties) GetBool(key string, def bool) bool {
	v, ok := p.values[key]
	if !ok {
		return def
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return b
}

// GetDuration 以毫秒为单位读取时长属性。
func (p *Properties) GetDuration(key string, def time.Duration) time.Duration {
	ms := p.GetInt(key, -1)
	if ms < 0 {
		return def
	}
	return time.Duration(ms) * time.Millisecond
}

// loadConfigFile 读取简单的 key=value 配置文件。
//
// 空行与以 # 开头的行会被忽略；值两侧空白会被裁剪。
func loadConfigFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("ice: open config %s: %w", path, err)
	}
	defer f.Close()

	values := make(map[string]string)
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			return nil, fmt.Errorf("ice: %s:%d: invalid property line", path, lineNo)
		}
		key := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])
		if key == "" {
			return nil, fmt.Errorf("ice: %s:%d: empty property key", path, lineNo)
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("ice: read config %s: %w", path, err)
	}
	return values, nil
}
