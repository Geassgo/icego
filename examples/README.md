# IceGo Go 示例

**简体中文** | [English](README.en.md)

本目录提供三个可编译示例，分别覆盖离线编码、类型化客户端和动态调用。除特别说明外，命令都从仓库根目录执行。

## 目录

```text
examples/
├── encoding/
│   └── main.go                 # 无需服务端的编码/解码往返
├── generic-invoke/
│   └── main.go                 # 手动编码参数的动态调用
└── quickstart/
    ├── Greeter.ice             # 示例 Slice 契约
    ├── main.go                 # 类型化客户端
    └── demo/
        └── greeter_ice.go      # 已生成并随仓库提交的客户端代码
```

## 1. 离线编码与解码

源码：[encoding/main.go](encoding/main.go)

```bash
go run ./examples/encoding
```

这个案例不需要网络或服务端。它完成以下步骤：

1. 创建 `ice.Encoder`，开始一个 Encoding 1.0 Encapsulation；
2. 依次写入字符串 `IceGo`、整数 `42` 和 `sequence<int> [2,4,8]`；
3. 结束 Encapsulation，得到完整字节载荷；
4. 创建 `ice.Decoder`，按相同顺序读取；
5. 调用 `EndEncapsulation` 并检查没有多余字节。

预期输出：

```text
encoding: 1.0
payload: 1d000000010005496365476f2a00000003020000000400000008000000
name: IceGo
answer: 42
numbers: [2 4 8]
```

这个案例说明生成代码如何使用底层编码 API：**写入顺序必须与 Slice 参数声明顺序一致，读取顺序必须与返回值和 out 参数顺序一致。**

## 2. 类型化客户端快速开始

源码：

- [quickstart/Greeter.ice](quickstart/Greeter.ice)
- [quickstart/main.go](quickstart/main.go)
- [quickstart/demo/greeter_ice.go](quickstart/demo/greeter_ice.go)

运行：

```bash
go run ./examples/quickstart -proxy "greeter:tcp -h 127.0.0.1 -p 10000"
```

可选参数：

| 参数 | 默认值 | 说明 |
|---|---|---|
| `-proxy` | `greeter:tcp -h 127.0.0.1 -p 10000` | 服务端对象与 endpoint |
| `-name` | `world` | 传给 `greet` 的字符串 |

与下文 Python 服务端一起运行时，预期输出：

```text
ping: ok
greet: Hello, world!
add(20, 22): 42
oneway notify: sent
```

服务端终端还会打印 `notify: hello from IceGo`。

代码流程：

1. `NewCommunicator` 设置连接和调用超时；
2. `demo.RegisterTypes(comm)` 注册生成包中的 class 和用户异常；
3. `StringToProxy` 解析对象身份与 endpoint；
4. `base.IcePing(ctx)` 验证服务端可达；
5. `demo.NewGreeterPrx(base)` 得到类型化客户端；
6. `Greet` 和 `Add` 使用普通 twoway 调用；
7. `base.IceOneway()` 派生新 Proxy，`Notify` 只确认发送成功。

Slice 变化后重新生成：

```bash
go generate ./examples/quickstart
```

也可以直接执行：

```bash
go run ./cmd/slice2go --out examples/quickstart/demo --package demo --header-time "2026/12/02 15:54" examples/quickstart/Greeter.ice
```

生成代码已经提交，因此仅构建和运行示例不需要先安装 `slice2go`。

## 3. 无生成代码的动态调用

源码：[generic-invoke/main.go](generic-invoke/main.go)

```bash
go run ./examples/generic-invoke -proxy "greeter:tcp -h 127.0.0.1 -p 10000" -name world
```

预期输出：

```text
type: ::Demo::Greeter
greet: Hello, world!
```

这个案例不导入任何生成包：

- `proxy.IceID(ctx)` 调用 Ice 内建 `ice_id`；
- `proxy.Invoke` 的操作名使用 Slice 中的原始名称 `greet`；
- 编码回调用 `WriteString` 写入唯一的 in 参数；
- 解码回调用 `ReadString` 读取返回值；
- `ice.ModeNormal` 表示普通、非幂等操作。

动态调用更灵活，但编译器无法检查操作名和参数类型。业务代码应优先使用类型化客户端。

## 可选：启动配套 Ice Python 服务端

快速开始和动态调用需要真实 Ice 服务端。你可以使用自己的服务，也可以使用仓库中的互操作服务端。

准备 Python 3.7/3.8 对应环境：

```bash
python -m venv .venv
```

激活虚拟环境：

```powershell
# Windows PowerShell
.venv\Scripts\Activate.ps1
```

```bash
# Linux / macOS
source .venv/bin/activate
```

安装 Ice、生成 Python 代码并启动：

```bash
python -m pip install zeroc-ice
slice2py testdata/interop/slice/Demo.ice --output-dir testdata/interop/server_py
python testdata/interop/server_py/server.py
```

默认监听 `tcp -h 127.0.0.1 -p 10000`。可通过环境变量 `ICE_INTEROP_ENDPOINT` 修改。

Ice 3.4 环境请改用 `testdata/interop/server_py/server34.py`。Python 服务端仅用于验证和演示；IceGo 本身不要求安装 Python。

## 常见问题

| 现象 | 检查项 |
|---|---|
| 连接被拒绝或超时 | 服务端是否启动、主机/端口是否正确、防火墙是否允许连接 |
| `ObjectNotExistException` | Proxy 的对象名是否为 `greeter`，与服务端 `Identity` 是否一致 |
| 操作不存在 | 对端是否实现相同的 `greet/add/notify` Slice 操作 |
| 解码异常或 unknown exception | 客户端与服务端 Slice 是否一致，是否调用 `RegisterTypes` |
| oneway 成功但没看到业务结果 | oneway 不返回处理结果，这是预期语义 |

更多运行时配置见[运行时与兼容性](../docs/runtime.md)，完整生成规则见[slice2go 与类型映射](../docs/slice2go.md)。
