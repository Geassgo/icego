# 运行时与兼容性

**简体中文** | [English](runtime.en.md)

公开运行时位于 `github.com/Geassgo/icego/ice`。它负责 Proxy、连接、Ice 1.0 编解码、异常、TLS、压缩和调用生命周期。

## Communicator 生命周期

```go
comm, err := ice.NewCommunicator(
    ice.WithProperty("Ice.ConnectTimeout", "3000"),
    ice.WithProperty("Ice.InvocationTimeout", "5000"),
)
if err != nil {
    // 处理初始化错误
}
defer comm.Destroy()
```

- 一个进程通常复用少量 `Communicator`，不必为每次调用创建。
- 同一 endpoint 的连接会复用；建连过程串行化，避免并发惊群。
- `Destroy` 关闭缓存连接，应在进程或服务退出时执行。
- 运行时为纯 Go，构建和运行不需要 CGO。

也可以使用命令行属性：

```go
comm, err := ice.NewCommunicatorFromArgs(os.Args[1:])
```

支持 `--Ice.Key=Value` 和 `--Ice.Config=file`；配置文件采用 `key=value`，空行和 `#` 注释会被忽略。

## Proxy

直接 Proxy 字符串：

```text
greeter:tcp -h 127.0.0.1 -p 10000
demo/greeter -f facet:tcp -h 127.0.0.1 -p 10000
greeter:ssl -h service.example.com -p 40605
```

endpoint 支持 `-h` 主机、`-p` 端口、`-t` 超时毫秒和 `-z` 压缩。缺省主机、端口和传输协议由 `Ice.Default.*` 决定。

```go
base, err := comm.StringToProxy("greeter:tcp -h 127.0.0.1 -p 10000")
```

Proxy 是不可变值，派生配置不会修改原对象：

```go
oneway := base.IceOneway()
batch := base.IceBatchOneway()
shortTimeout := base.IceTimeoutWith(500 * time.Millisecond)
compressed := base.IceCompressWith(true)
```

间接 Proxy（如 `greeter@AdapterId`）可以解析，但当前没有 Locator，不能直接完成远程调用。

## 内建操作与动态调用

通用 Proxy 提供：

- `IcePing`：检查对象是否可达；
- `IceIsA`：检查类型 ID；
- `IceID` / `IceIDs`：读取对象类型；
- `IceInvoke`：使用原始 Encapsulation 做 Blobject 泛化调用；
- `Invoke`：用回调手动写入参数、读取结果。

`Invoke` 适合临时调试、桥接或不希望引入生成代码的场景；常规业务代码优先使用类型化 Proxy。

## 主要属性

时长属性以毫秒为单位：

| 属性 | 默认值 | 用途 |
|---|---|---|
| `Ice.Default.Host` | `localhost` | endpoint 缺省主机 |
| `Ice.Default.Port` | `10000` | endpoint 缺省端口 |
| `Ice.Default.Protocol` | `tcp` | endpoint 缺省协议 |
| `Ice.MessageSizeMax` | `1024` KB | 最大消息体限制 |
| `Ice.ConnectTimeout` | `10000` ms | 建连超时 |
| `Ice.InvocationTimeout` | `0` | 调用超时；0 表示不额外限制 |
| `Ice.IdleTimeout` | `60000` ms | 无 pending 请求时的空闲连接关闭时间 |
| `Ice.Compress` | `false` | 全局请求压缩偏好 |
| `Ice.Compress.Threshold` | `1000` bytes | 达到阈值后才压缩 |
| `Ice.Trace.Network` | `0` | 网络跟踪级别 |
| `Ice.Trace.Protocol` | `0` | 协议跟踪级别 |
| `IceSSL.CAs` | 空 | CA PEM 文件 |
| `IceSSL.CertFile` | 空 | 客户端证书 PEM |
| `IceSSL.KeyFile` | 空 | 客户端私钥 PEM |
| `IceSSL.VerifyPeer` | `2` | 对端证书校验模式 |
| `IceSSL.CheckCertName` | `true` | 是否校验主机名 |

即使设置了属性，也建议为单次调用传入带截止时间的 `context.Context`，便于统一管理取消。

## TLS

使用 `ssl` endpoint，并按部署需要提供 CA 或客户端证书：

```go
comm, err := ice.NewCommunicator(
    ice.WithProperty("IceSSL.CAs", "ca.pem"),
    ice.WithProperty("IceSSL.CertFile", "client-cert.pem"),
    ice.WithProperty("IceSSL.KeyFile", "client-key.pem"),
)
if err != nil {
    // 处理错误
}
defer comm.Destroy()

p, err := comm.StringToProxy("greeter:ssl -h service.example.com -p 40605")
```

当前只支持标准 PEM；不支持 Ice 私有证书封装和带口令私钥。生产环境不要关闭证书或主机名校验来绕过配置问题。

## 压缩

可通过全局属性、endpoint `-z` 或 Proxy 派生值开启：

```go
p2 := p.IceCompressWith(true)
```

消息达到 `Ice.Compress.Threshold` 后使用 bzip2。运行时可以接收 Ice 对端发送的压缩回复。

## batch oneway

```go
batch := p.IceBatchOneway()
if err := batch.IcePing(ctx); err != nil {
    // 处理排队错误
}
if err := batch.IcePing(ctx); err != nil {
    // 处理排队错误
}
if err := batch.IceFlushBatchRequests(ctx); err != nil {
    // 处理发送错误
}
```

batch oneway 把多个请求合并发送；成功只表示已写入连接，不包含服务端处理结果。

## 并发与错误

- `Communicator` 和 `Proxy` 可用于并发调用；不要共享和修改单个调用的 `Encoder/Decoder`。
- `context.Context` 取消只影响当前调用。
- 连接、超时、对象不存在等错误以具体 Ice 异常类型返回，可使用 `errors.As`。
- 注册用户异常后可匹配生成的异常类型；未知异常返回 `UnknownUserException`。
- 解码器有字符串、集合和消息大小上限，用于限制恶意输入造成的内存分配。

## 兼容性与验证状态

| 对端/能力 | 状态 |
|---|---|
| Ice Protocol 1.0 / Encoding 1.0 | 已实现并测试 |
| Ice 3.8.3 | 已通过真实 Python 服务端互操作测试 |
| Ice 3.4 | 首要兼容目标；真实对端验证尚未完成 |
| Ice 3.5～3.7 | 使用 1.0 编码的设计目标；实机验证尚未完成 |
| Ice Encoding 1.1 | 不支持 |
| TCP / TLS | 支持 |
| UDP / datagram / batch datagram | 不支持 |
| Locator / Glacier2 | 不支持 |
| Go 服务端 / ObjectAdapter | 不支持 |
| optional、compact type ID | 不属于当前版本 |

已完成的验证包括 `go vet ./...`、全量单元测试、编码 golden 向量、无 CGO 构建，以及 Ice 3.8.3 的基础调用、oneway、动态调用、class、异常和 Proxy 返回值互操作。

尚未完成 Ice 3.4/3.7 实机矩阵、Windows race 检测和长时间 fuzz。当前版本应按预览版评估，而不是完整官方 Ice 替代品。
