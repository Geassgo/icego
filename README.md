# IceGo

IceGo 是 [ZeroC Ice](https://zeroc.com/ice) 的 Go 语言实现，目标是填补官方没有 Go 语言映射的空白。

v1 聚焦**客户端**：提供 `slice2go` 编译器与 Go 运行时，最低兼容 **Ice 3.4**（Ice Protocol 1.0 / Ice Encoding 1.0）。同一套实现也可调用 Ice 3.5～3.8 的服务端（使用 1.0 编码）。

> 当前状态：M4 已完成（TLS、bzip2 压缩、调用/连接超时、空闲关闭、batch oneway、连接复用与 1000 级并发调用）。

## 兼容范围

| 对端 | 协议 | 编码 | 状态 |
|---|---|---|---|
| Ice 3.4.x | 1.0 | 1.0 | 首要目标 |
| Ice 3.5～3.8.x | 1.0 | 1.0 | 支持 |
| Ice 3.5+ | 1.0 | 1.1 | 暂不支持（后续版本） |

## 目标 API

```go
comm, err := ice.NewCommunicator()
if err != nil {
    log.Fatal(err)
}
defer comm.Destroy()

p, err := comm.StringToProxy("greeter:tcp -h 127.0.0.1 -p 10000")
if err != nil {
    log.Fatal(err)
}

greeter := demo.NewGreeterPrx(p)
msg, err := greeter.Greet(context.Background(), "world")
if err != nil {
    log.Fatal(err)
}
fmt.Println(msg)
```

编译 Slice：

```bash
go install github.com/Geassgo/icego/cmd/slice2go@latest
slice2go --out gen --package demo Greeter.ice
```

## 运行时特性

| 能力 | 开启方式 | 说明 |
|---|---|---|
| TLS | `ssl` endpoint + `IceSSL.*` | CA、客户端证书、`VerifyPeer` 0/1/2、主机名校验 |
| 压缩 | endpoint `-z` 或 `Ice.Compress=true` | bzip2；超过 `Ice.Compress.Threshold` 才压缩 |
| 调用超时 | `Ice.InvocationTimeout` 或 Proxy `-t` | 超时后迟到 Reply 自动丢弃 |
| 空闲关闭 | `Ice.IdleTimeout`（毫秒） | 无 pending 请求时关闭空闲连接 |
| batch oneway | `p.IceBatchOneway()` + `p.IceFlushBatchRequests(ctx)` | 多条请求合并为一条 BatchRequest |
| 连接复用 | 默认 | 同一 endpoint 串行建连、共享连接 |

主要属性：`Ice.Default.Host/Port/Protocol`、`Ice.MessageSizeMax`（KB）、`Ice.ConnectTimeout`、`Ice.InvocationTimeout`、`Ice.IdleTimeout`、`Ice.Compress`、`Ice.Compress.Threshold`、`IceSSL.CAs`、`IceSSL.CertFile`、`IceSSL.KeyFile`、`IceSSL.VerifyPeer`、`IceSSL.CheckCertName`。也支持 `--Ice.Key=Value` 与 `--Ice.Config=file`。

已知限制：仅 encoding 1.0；`ssl` 使用标准 PEM（不支持 Ice 私有证书格式与带口令私钥）；`udp`、datagram、batch datagram 未实现。

## 项目结构

```text
cmd/slice2go/      Slice 编译器入口
internal/slice/    预处理、词法、语法、语义分析与 IR
internal/gen/      Go 代码生成
ice/               公开的 Go 运行时（Communicator、Proxy、编码器、异常等）
docs/design.md     设计与实施方案
```

## 开发里程碑

- [x] 设计基线（协议、编码、API、生成规则）
- [x] M0：编码内核 + Slice 前端
- [x] M1：Ice 1.0 协议 + TCP + `ice_ping` / `ice_invoke`
- [x] M2：`slice2go` 基础类型 + 类型化 Proxy
- [x] M3：class 对象图、异常、Proxy 参数
- [x] M4：TLS、压缩、超时、batch oneway 与 3.4 兼容实现
- [ ] M5：encoding 1.1、UDP、Locator/Glacier2、服务端（后续）

> M4 代码与进程内测试已完成；与真实 Ice 3.4 服务端对拍需本地 Python Ice 环境，`go test -race` 需启用 CGO 与 C 编译器。

## 文档

- [设计方案与实施计划](docs/design.md)
- 协议与编码参考：ZeroC Ice 3.4 / 3.8 官方文档

## 许可证

Apache-2.0（计划）。本项目按公开规范独立实现，不移植 ZeroC 的 GPL 源码。
