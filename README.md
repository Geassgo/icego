# IceGo

IceGo 是 [ZeroC Ice](https://zeroc.com/ice) 的 Go 语言实现，目标是填补官方没有 Go 语言映射的空白。

v1 聚焦**客户端**：提供 `slice2go` 编译器与 Go 运行时，最低兼容 **Ice 3.4**（Ice Protocol 1.0 / Ice Encoding 1.0）。同一套实现也可调用 Ice 3.5～3.8 的服务端（使用 1.0 编码）。

> 当前状态：M3 已完成（Slice 前端、`slice2go` 基础类型与 class 对象图生成、类型化 Proxy 及 Proxy/class 参数；TLS 与压缩在 M4）。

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
- [ ] M4：TLS、压缩、超时与 Ice 3.4 兼容矩阵
- [ ] M5：encoding 1.1、UDP、Locator/Glacier2、服务端（后续）

## 文档

- [设计方案与实施计划](docs/design.md)
- 协议与编码参考：ZeroC Ice 3.4 / 3.8 官方文档

## 许可证

Apache-2.0（计划）。本项目按公开规范独立实现，不移植 ZeroC 的 GPL 源码。
