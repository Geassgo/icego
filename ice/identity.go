/*
--------------------------------
@Create 2026/12/01 21:26
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/01 21:26
@Description 定义 Ice 的基础值类型：Identity、Context 与编码版本
--------------------------------
本文件只包含不依赖网络与编解码状态的纯数据类型：

- Identity：Ice 对象身份，由 name 与 category 组成。
- Context：随请求发送的字符串键值对。
- EncodingVersion：Slice 编码版本；v1 仅支持 1.0。

这些类型会被生成代码、Proxy 与 Encoder/Decoder 共同使用。
*/

package ice

import "fmt"

// Identity 对应 Slice 的 Ice::Identity。
//
// 字段说明：
//   - Name：对象名，不能为空字符串；
//   - Category：对象类别，可为空字符串。
type Identity struct {
	Name     string
	Category string
}

// String 返回 Ice 字符串化形式 "category/name"。
//
// category 为空时只返回 name，例如：
//
//	Identity{Name: "greeter"}.String()             // "greeter"
//	Identity{Name: "greeter", Category: "demo"}.String() // "demo/greeter"
func (id Identity) String() string {
	if id.Category == "" {
		return id.Name
	}
	return id.Category + "/" + id.Name
}

// Context 对应 Slice 的 Ice::Context。
//
// 它会在请求消息中以 dictionary<string, string> 的形式编码。
type Context map[string]string

// EncodingVersion 表示 Slice 编码版本。
//
// 字段说明：
//   - Major：主版本号；
//   - Minor：次版本号。
//
// v1 只实现 1.0；1.1 会在后续版本加入。
type EncodingVersion struct {
	Major byte
	Minor byte
}

// Encoding10 是 Ice Encoding 1.0，也是 v1 唯一支持的版本。
var Encoding10 = EncodingVersion{Major: 1, Minor: 0}

// String 返回 "major.minor" 形式，便于日志与错误信息使用。
func (v EncodingVersion) String() string {
	return fmt.Sprintf("%d.%d", v.Major, v.Minor)
}
