# IceGo：兼容 Ice 3.4 的 Go 客户端 SDK 与 slice2go 设计与实施方案

| 项目 | 内容 |
|---|---|
| 项目名 | **IceGo** |
| 仓库 | `github.com/Geassgo/icego` |
| 文档状态 | 设计基线 v0.1 |
| 版本 | v0.1 |
| 日期 | 2026-12-01 |
| 目标 | 填补 ZeroC Ice 无 Go 实现的空白 |
| v1 范围 | `slice2go` 编译器 + Go 客户端 SDK |
| 最低兼容 | **ZeroC Ice 3.4**（协议 1.0 / 编码 1.0） |
| 实现方式 | 按公开规范独立实现（clean-room），不移植 GPL 源码 |
| 本文档 | v1 设计基线，指导后续开发；计划同源版本位于 `.trae/documents` |

---

## 1. 摘要

本项目从零实现一套 Go 语言的 ZeroC Ice 客户端：

1. **`slice2go`**：把 `.ice`（Slice IDL）编译为 Go 类型、序列化代码和类型化 Proxy。
2. **`ice` 运行时**：实现 Ice 1.0 线协议、1.0 编码、TCP/SSL 传输、连接管理、超时、压缩与异常映射。

v1 只做**客户端**，默认使用 **encoding 1.0**，因此可以与 Ice 3.4 直接互通；同一套代码也能调用 3.5～3.8 的服务端（显式使用 1.0 编码）。encoding 1.1、optional、UDP、Glacier2/IceGrid、服务端能力均放到后续版本。

本方案的关键取舍是：**先用手写 Proxy 打通 `ice_ping`/`ice_invoke`，再投入 slice2go 代码生成**。这样可以在写生成器之前证明线协议和编码理解正确，避免把主要精力耗在编译器上却卡在协议细节。

---

## 2. 现状分析（Current State）

### 2.1 仓库现状

- 当前工作目录 `d:\dev\dsh-plugins\slice2go` 为空：没有 `go.mod`、没有历史代码、没有既有约定。
- 因此本方案可以自由确定目录结构、模块路径和 API 风格，不存在兼容旧代码的问题。

### 2.2 生态现状

| 对象 | 结论 |
|---|---|
| ZeroC Ice 官方语言映射 | C++、C#、Java、JavaScript、Swift、Python；客户端另有 MATLAB、PHP、Ruby。**没有 Go** |
| IceRPC（官方下一代） | 只有 C#，路线图为 Rust，**没有 Go** |
| `BobbWu/go-ice` | 2016 年社区项目，11 star，创建后约一个月停更，不可用 |
| `dhjack/slice2go` | 2022 年，1 star；只生成客户端，且强制 `sequence<byte>` 签名，属于 demo |
| 结论 | 没有可用的 Go 实现；但协议/编码规范完整公开，具备独立实现条件 |

### 2.3 许可证约束

- ZeroC Ice 运行时与 `slice2cpp` 等工具是 **GPLv2 或商业许可**。
- 本项目的策略是 **clean-room**：只依据公开的协议、编码、Slice 语言文档实现，不复制官方 Bison 语法文件、C++ 生成器和运行时源码。
- 建议本项目使用 Apache-2.0（最终由项目所有者确认）；文档引用保留 ZeroC 文档署名。
- 需要特别避免：直接把官方 `Grammar.y`、`slice2cpp` 生成器或 Ice 运行时源码翻译为 Go。

### 2.4 技术依据

- Ice 3.4 官方手册（含协议与编码章节）：`Distributed Programming with Ice, Revision 3.4`。
- ZeroC 现行文档中仍然有效的 1.0 编码章节：Basic Data Encoding、Slices、Exceptions、Classes、Proxies、Protocol Messages、Compression。
- Ice 3.8 文档明确说明：encoding 1.0 与 1.1 的读写能力长期保留；3.4 对端只理解 1.0。

---

## 3. 目标与非目标

### 3.1 v1 目标（必须完成）

1. `slice2go` 可编译 Ice 3.4 语法范围内的 `.ice` 文件，生成可读、可调试的 Go 代码。
2. Go 客户端可连接 Ice 3.4 服务端，完成：
   - `ice_ping`、`ice_isA`、`ice_id`、`ice_ids`、`ice_invoke`；
   - 类型化 Proxy 的同步调用（带 `context.Context`）；
   - 基本类型、`struct`、`sequence`、`dictionary`、`enum`、`exception`、`class` 的编解码；
   - twoway、oneway、batch oneway；
   - TCP 与 SSL 传输；
   - bzip2 压缩的读取与可选发送。
3. 与 Ice 3.7/3.8 服务端在 encoding 1.0 下互通，作为日常开发对端。
4. 提供可重复的互操作测试与 golden 字节测试。

### 3.2 v1 非目标（明确不做）

| 项 | 原因 |
|---|---|
| 服务端 ObjectAdapter / servant / dispatch | 客户端优先，工作量翻倍 |
| encoding 1.1（optional、1.1 class/exception 格式） | 3.4 不支持；v1 默认 1.0 |
| UDP / WebSocket / Bluetooth | 3.4 场景以 TCP/SSL 为主 |
| Glacier2 Router、IceGrid Locator、IceStorm、DataStorm | 属于生态层，后续用生成的 Slice 客户端扩展 |
| 双向回调（客户端作为服务端接收请求） | 需要最小 dispatch，与“仅客户端”目标冲突 |
| 性能极限优化、零拷贝 | 先正确，后优化 |
| 官方 `slice2cpp` 行为 100% 复刻 | 只保证线级兼容与 API 可用 |

---

## 4. 兼容性设计

### 4.1 兼容矩阵

| 对端 | 协议版本 | 编码版本 | v1 支持 | 说明 |
|---|---|---|---|---|
| Ice 3.4.x | 1.0 | 1.0 | ✅ 首要目标 | 默认配置即匹配 |
| Ice 3.5～3.6 | 1.0 | 1.0 | ✅ | 对端可读 1.0 |
| Ice 3.7.x | 1.0 | 1.0 | ✅ | 对端需显式使用 1.0 编码或接受 1.0 请求 |
| Ice 3.8.x | 1.0 | 1.0 | ✅ | 同上；3.8 仍可解 1.0 |
| Ice 3.5+ | 1.0 | 1.1 | ❌ v1 | 未来增加 1.1 |

### 4.2 默认版本策略（已确认）

- **默认 encoding = 1.0**，最大化 3.4 兼容。
- Proxy 的 `encoding` 字段在 1.0 中不存在；从 1.0 消息中解出的 Proxy 隐式为 1.0。
- 如果用户在 Proxy 字符串中写 `-e 1.1`：v1 直接返回明确错误 `encoding 1.1 is not supported in this version`，不做静默降级。
- 不实现版本协商：Ice 没有连接级协商，编码版本由请求携带、Proxy 持有。

### 4.3 Ice 3.4 特性边界

必须按 3.4 规则实现，不能按 3.8 的行为想当然：

| 特性 | 3.4 行为（v1 必须遵循） |
|---|---|
| optional 参数/字段 | **不存在**；解析到 `optional` 时编译报错 |
| enum 编码 | 按枚举最大值决定 1/2/4 字节，不是 1.1 的 size |
| class/exception | 使用 1.0 的实例 ID、对象表、4 字节 slice 长度 |
| proxy 编码 | 无 protocol/encoding 字段 |
| compact type ID | 3.4 不支持；解析到相关元数据时报错或忽略并警告 |
| `Ice::Object` 内建操作 | `ice_ping`、`ice_isA`、`ice_id`、`ice_ids`、`ice_invoke` |
| 压缩 | bzip2，可选；压缩状态位 0/1/2 |
| 批量调用 | batch oneway，无 Reply |

---

## 5. 总体架构

```text
┌──────────────────────────────────────────────────────────────┐
│ 业务 Go 代码                                                  │
│   greeter.NewGreeterPrx(p).Greet(ctx, "hi")                  │
└───────────────────────────┬──────────────────────────────────┘
                            │ 生成代码（类型化 Proxy + 编解码）
┌───────────────────────────▼──────────────────────────────────┐
│ slice2go 生成层                                               │
│   *_ice.go：类型、Marshal/Unmarshal、Prx、异常、注册函数       │
└───────────────────────────┬──────────────────────────────────┘
                            │ 只依赖公开包 ice
┌───────────────────────────▼──────────────────────────────────┐
│ package ice（公开运行时 API）                                 │
│  Communicator · Proxy · Encoder/Decoder · Value · Exception   │
├──────────────────────────────────────────────────────────────┤
│ internal/protocol   header · request/reply · reply status     │
│ internal/transport  endpoint 解析 · tcp · tls · 连接读写       │
│ internal/wire       size · encapsulation · bzip2              │
└───────────────────────────┬──────────────────────────────────┘
                            │ TCP / TLS
┌───────────────────────────▼──────────────────────────────────┐
│ ZeroC Ice 服务端（3.4 / 3.7 / 3.8，encoding 1.0）             │
└──────────────────────────────────────────────────────────────┘
```

### 5.1 模块职责

| 模块 | 职责 |
|---|---|
| `cmd/slice2go` | CLI 入口，参数解析，调用编译器 |
| `internal/slice` | 预处理、词法、语法、AST、语义分析、IR |
| `internal/gen` | Go 代码生成（类型、编解码、Proxy、异常、注册） |
| `ice` | 公开运行时：Communicator、Proxy、编码器/解码器、Value、异常、内建操作 |
| `internal/protocol` | 1.0 消息头/消息体编码解码、常量、回复状态 |
| `internal/transport` | endpoint 字符串解析、TCP/TLS 连接、读写循环 |
| `internal/wire` | size、encapsulation、bzip2、上下限校验 |

### 5.2 依赖规则（硬约束）

1. 生成代码只允许导入 `ice`（以及 Go 标准库），不能导入 `internal/*`。
2. `ice` 可以导入 `internal/protocol`、`internal/transport`、`internal/wire`。
3. `internal/slice` 与 `internal/gen` 不得被运行时代码导入。
4. 运行时不得依赖任何代码生成器逻辑；生成器不得在运行时执行。

### 5.3 目录结构

```text
slice2go/
├── go.mod
├── README.md
├── LICENSE
├── cmd/
│   └── slice2go/
│       └── main.go
├── internal/
│   ├── diag/
│   │   └── diag.go
│   ├── slice/
│   │   ├── token.go
│   │   ├── lexer.go
│   │   ├── preprocess.go
│   │   ├── ast.go
│   │   ├── parser.go
│   │   ├── types.go
│   │   ├── sema.go
│   │   └── ir.go
│   ├── gen/
│   │   ├── generator.go
│   │   ├── names.go
│   │   ├── types.go
│   │   ├── marshal.go
│   │   ├── proxy.go
│   │   └── registry.go
│   ├── protocol/
│   │   ├── constants.go
│   │   ├── header.go
│   │   └── message.go
│   ├── transport/
│   │   ├── endpoint.go
│   │   ├── dial.go
│   │   ├── tcp.go
│   │   └── tls.go
│   └── wire/
│       ├── buffer.go
│       ├── size.go
│       ├── encapsulation.go
│       └── bzip2.go
├── ice/
│   ├── communicator.go
│   ├── properties.go
│   ├── identity.go
│   ├── proxy.go
│   ├── endpoint.go
│   ├── encoder.go
│   ├── decoder.go
│   ├── value.go
│   ├── class.go
│   ├── exception.go
│   ├── invocation.go
│   ├── connection.go
│   ├── builtin.go
│   └── logger.go
├── testdata/
│   ├── slice/
│   ├── golden/
│   └── interop/
│       ├── slice/
│       ├── server_py/
│       └── client/
└── scripts/
    └── interop.ps1
```

---

## 6. 线协议层（Ice Protocol 1.0）

### 6.1 消息头（14 字节）

按规范顺序编码，全部小端：

| 字段 | 类型 | 说明 |
|---|---|---|
| `magic` | 4 字节 | `0x49 0x63 0x65 0x50`（`IceP`） |
| `protocolMajor` | byte | 1 |
| `protocolMinor` | byte | 0 |
| `encodingMajor` | byte | 1 |
| `encodingMinor` | byte | 0 |
| `messageType` | byte | 见下表 |
| `compressionStatus` | byte | 0/1/2 |
| `messageSize` | int32 | 含 14 字节头 |

校验规则：

- magic 不匹配、版本不支持、`messageSize < 14`、超过 `Ice.MessageSizeMax` → `ProtocolException` 并关闭连接。
- 读取时先读 14 字节头，再按 `messageSize-14` 读消息体。

### 6.2 消息类型

| 值 | 名称 | 方向 |
|---|---|---|
| 0 | Request | client → server |
| 1 | BatchRequest | client → server |
| 2 | Reply | server → client |
| 3 | ValidateConnection | server → client（也作心跳） |
| 4 | CloseConnection | 双向 |

### 6.3 Request 消息体（1.0）

按顺序：

1. `requestId`：int32。`0` 保留给 oneway，服务端不得回复。
2. `Identity`：`name` string、`category` string。
3. `facet`：StringSeq（0 或 1 个元素）。
4. `operation`：string。
5. `mode`：byte。`0` = normal，`2` = idempotent。
6. `context`：`dictionary<string,string>`，用 size + 键值对。
7. `params`：Encapsulation。

BatchRequest：int32 请求数量，后接若干个 **不含 requestId** 的请求体。

### 6.4 Reply 消息体（1.0）

1. `requestId`：int32。
2. `replyStatus`：byte。
3. payload：取决于状态。

| 状态 | 值 | 处理 |
|---|---|---|
| Ok | 0 | payload 是 Encapsulation，包含 out 参数 + 返回值 |
| UserException | 1 | payload 是 Encapsulation，包含用户异常 |
| ObjectNotExist | 2 | payload 是 1.0 编码的 `RequestFailedData`（id/facet/operation），映射为 `ice.ObjectNotExistException` |
| FacetNotExist | 3 | 同上，`FacetNotExistException` |
| OperationNotExist | 4 | 同上，`OperationNotExistException` |
| UnknownLocalException | 5 | 1.0 string，映射 `UnknownLocalException` |
| UnknownUserException | 6 | 1.0 string，映射 `UnknownUserException` |
| UnknownException | 7 | 1.0 string，映射 `UnknownException` |
| InvalidData | 8 | 1.0 string，映射 `MarshalException` |
| Unauthorized | 9 | 1.0 string，映射 `UnknownException`（3.4 不产生该状态，容错处理） |
| 其他 | 10..255 | 1.0 string，映射 `UnknownException` |

`RequestFailedData` **不在 encaps 内**，按 1.0 结构直接读。

### 6.5 Validate / Close / 心跳

- TCP/SSL 建立后，服务端先发 `ValidateConnection`；客户端**必须等到该消息后才能发第一个请求**。
- `ValidateConnection` 和 `CloseConnection` 只有 14 字节头，压缩状态必须为 0。
- 任意一方可发送 `ValidateConnection` 作为心跳；客户端收到后重置空闲计时。
- 客户端主动关闭：发 `CloseConnection` → 关闭写端 → 等待对端关闭。
- 收到关闭或读写出错：所有 pending 请求以 `ConnectionLostException` 失败。

### 6.6 压缩

- 消息头不压缩；消息体压缩。
- 压缩消息体 = `int32 uncompressedSize` + bzip2 数据。
- `compressionStatus`：
  - `0`：未压缩，且不希望收到压缩回复；
  - `1`：未压缩，但接受压缩回复；
  - `2`：已压缩。
- v1 实现：
  - **必须能解压**服务端压缩回复；
  - 发送侧默认 `1`（声明可接收压缩）；Proxy 带 `-z` 时，对超过阈值的请求使用 `2` 压缩；
  - bzip2 压缩器使用 `github.com/dsnet/compress/bzip2`（标准库只有解压）。
- 解压前必须检查压缩长度和解压后长度上限，防止解压炸弹。

### 6.7 客户端连接状态机

```text
Dial → Validating → Active → Closing → Closed
         │             │
         └─ 超时/协议错 ─┴─ 读写错 → Closed（pending 全部失败）
```

- `Validating` 期间不允许写请求。
- `Active` 后才允许发送。
- 连接关闭后不自动重发已写出的请求（at-most-once）。
- 连接建立失败可在 `Ice.RetryIntervals` 范围内重试；v1 默认只重试连接建立，不重试已发送请求。

---

## 7. 编码层（Ice Encoding 1.0）

### 7.1 基础规则

- 全部小端，无对齐。
- `size`：`0..254` 用单字节；`255` 后跟 int32。
- Encapsulation：`int32 size` + `byte major` + `byte minor` + `size-6` 字节数据；空 encaps 的 size 为 6。
- 字符串：size + UTF-8 字节。
- sequence：size + 元素。
- dictionary：size + 键值对（键、值依次编码）。
- struct：按声明顺序编码字段。
- 读取必须严格校验长度，任何越界返回 `UnmarshalException`。

### 7.2 基本类型与 enum（1.0）

| Slice | Go | 编码 |
|---|---|---|
| bool | bool | 1 字节 0/1 |
| byte | byte | 1 字节 |
| short | int16 | 2 字节 |
| int | int32 | 4 字节 |
| long | int64 | 8 字节 |
| float | float32 | IEEE 754 小端 |
| double | float64 | IEEE 754 小端 |
| string | string | size + UTF-8 |
| enum | 命名 int32 | 见下 |

enum 1.0 的宽度由**枚举最大值**决定：

- 最大枚举值 ≤ 126：1 字节；
- 127..32766：2 字节；
- > 32766：4 字节。

生成器必须在编译期计算宽度并把宽度写入生成代码，运行时不能依赖反射猜测。

### 7.3 Exception（1.0）

编码顺序：

1. `usesClasses`：bool，表示异常字段（递归）是否包含 class。
2. `typeId`：string，最派生异常类型 ID。
3. 从派生到基类的若干个 `(typeId string, slice)` 对；slice 是 `int32 count` + 字段数据，count 含 4 字节自身。
4. 如果 `usesClasses == true`，最后写异常引用的 class 实例（按 7.4 的对象表规则）。

读取时：

- 若类型未知，用 slice 长度跳过；
- 若最终没有任何已知类型匹配，返回 `UnknownUserException`，保留类型 ID 与原始字节（可选）。

### 7.4 Class 与对象图（1.0）

这是 v1 最复杂的部分，必须独立实现并单独测试。

**引用编码**：

- 每个 Encapsulation 维护一张实例表：实例 → 正整数 ID。
- 空引用：int32 `0`。
- 首次引用：写 `-id`，把实例放入待发送表。
- 重复引用：写之前分配的 `-id`。
- 所有实例在 encaps 末尾按“轮次”写出：每轮写 `size 数量` + 实例（正 ID + 内容），直到写 `size 0` 结束。
- 即使字段全为 null，只要声明中有 class 类型，也必须写结束的 `0`。

**实例内容**：正 ID + 从派生到基类的 `(typeId string, slice)` 对。

**读取**：

- 读到负数：登记 patch 表（字段地址 → 等待实例 ID）；读到正数实例后回填。
- 支持前向引用、后向引用和环。
- 未知类型：按 slice 长度跳过；若最派生类型未知，切片到最近已知基类并实例化该基类。

**Go 类型模型（关键决策）**：

Slice 的 class 具有多态和引用语义，Go 没有继承，因此：

- 每个 Slice class `C` 生成：
  - `type C interface { ice.Value; ... }`
  - `type CData struct { ... }`，实现 `C`
  - `func NewC() *CData`
- class 类型字段、参数、返回值统一使用接口 `C`，以保留动态类型。
- 继承通过**结构体嵌入**表达：`type DerivedData struct { BaseData; ... }`。
- 运行时通过以下接口完成切片读取：

```go
type Value interface {
    IceTypeID() string
    IceMarshalSlices(e *Encoder) error
    IceBase(typeID string) Value // 返回嵌入的基类值，供运行时写入基类字段
}
```

- 每个 class 注册元数据：

```go
type ClassMeta struct {
    TypeID     string
    New        func() Value
    ReadFields func(v Value, d *Decoder) error
    BaseTypeID string
}
```

- 注册按 Communicator 隔离，禁止包级全局可变状态；生成 `RegisterTypes(c *ice.Communicator)`，由使用方在启动时调用。

### 7.5 Proxy 与 Endpoint（1.0）

**ProxyData（1.0）**：

1. `Identity`：name string、category string。
2. `facet`：StringSeq。
3. `mode`：byte（0 twoway、1 oneway、2 batch oneway、3 datagram、4 batch datagram）。
4. `secure`：bool（兼容字段）。
5. `size` 个 endpoint；若为 0，则后跟 adapter ID 字符串。

空 Proxy：identity 的 name 与 category 都为空字符串，**不写后续字段**。

**Endpoint**：`short type` + Encapsulation。

| 类型 | 值 | 1.0 字段 |
|---|---|---|
| tcp | 1 | host string、port int32、timeout int32、compress bool |
| ssl | 2 | host string、port int32、timeout int32、compress bool |
| udp | 3 | host、port、protocolMajor/Minor、encodingMajor/Minor、compress（v1 只解析不连接） |

> 端点类型数值以 Ice 3.4 源码 `EndpointFactory` 常量为准，实现前逐项核对。

**字符串形式**：

- Proxy：`Identity -f facet:tcp -h host -p port -t timeout -z`。
- 间接 Proxy：`Identity@AdapterId`；v1 无 Locator 时返回 `NoEndpointException`。
- 解析器必须记录原始字符串，`ProxyToString` 输出规范化形式。

### 7.6 编解码 API（公开包 `ice`）

```go
type Encoder struct { /* 内部缓冲、版本、实例表 */ }

func (e *Encoder) WriteBool(v bool) error
func (e *Encoder) WriteByte(v byte) error
func (e *Encoder) WriteShort(v int16) error
func (e *Encoder) WriteInt(v int32) error
func (e *Encoder) WriteLong(v int64) error
func (e *Encoder) WriteFloat(v float32) error
func (e *Encoder) WriteDouble(v float64) error
func (e *Encoder) WriteString(v string) error
func (e *Encoder) WriteSize(v int) error
func (e *Encoder) WriteProxy(p Proxy) error
func (e *Encoder) WriteClass(v Value) error

func (e *Encoder) StartEncapsulation(ver EncodingVersion) error
func (e *Encoder) EndEncapsulation() error
func (e *Encoder) StartSlice(typeID string) error
func (e *Encoder) EndSlice() error
```

```go
type Decoder struct { /* 内部缓冲、版本、patch 表 */ }

func (d *Decoder) ReadBool() (bool, error)
func (d *Decoder) ReadByte() (byte, error)
func (d *Decoder) ReadShort() (int16, error)
func (d *Decoder) ReadInt() (int32, error)
func (d *Decoder) ReadLong() (int64, error)
func (d *Decoder) ReadFloat() (float32, error)
func (d *Decoder) ReadDouble() (float64, error)
func (d *Decoder) ReadString() (string, error)
func (d *Decoder) ReadSize() (int, error)
func (d *Decoder) ReadProxy() (Proxy, error)
func (d *Decoder) ReadClass(dst *Value, declaredTypeID string) error
func (d *Decoder) SkipSlice() error
```

设计要点：

- 编码器使用可增长缓冲，`StartEncapsulation` 预留 6 字节头，`EndEncapsulation` 回填 size。
- 解码器所有读取都返回 `error`，不允许 panic；对 `size`、字符串长度、sequence 数量做上限检查。
- 读取 class 时允许“未知类型 + 已知基类”切片；不允许“未知类型且无已知基类”时静默丢弃，必须报 `UnmarshalException`（除非字段本身可空）。

### 7.7 安全限制

| 限制 | 默认值 | 配置 |
|---|---|---|
| 单条消息最大字节 | 1 MiB | `Ice.MessageSizeMax`（KB） |
| 字符串最大字节 | 4 MiB | 内部常量 |
| sequence/dictionary 元素数 | 1,048,576 | 内部常量 |
| class 实例数 | 100,000 | 内部常量 |
| class 嵌套轮次 | 100 | 内部常量 |

---

## 8. slice2go 编译器

### 8.1 CLI

```text
slice2go [flags] <file.ice> [<file2.ice> ...]

  --out DIR             输出目录，默认当前目录
  --package NAME        Go 包名；默认取第一个顶层 module 的小写形式
  --ice VERSION         目标 Ice 语法版本，v1 仅支持 3.4
  --encoding VERSION    v1 仅支持 1.0
  --runtime-import PATH 运行时导入路径，默认 github.com/Geassgo/icego/ice
  --header-time TIME    生成文件头部的 @Create 时间；默认留空以保证可重复构建
  --strict              警告视为错误
  --version             打印版本
  -I DIR                追加 #include 搜索路径（可重复）
```

退出码：`0` 成功；`1` 编译错误；`2` 用法错误。

### 8.2 编译流水线

```text
.ice 文件
  → 预处理（#include、注释、编码）
  → 词法分析（token）
  → 语法分析（AST）
  → 符号表/作用域解析
  → 语义检查
  → IR（已解析类型引用、继承链、类型 ID）
  → Go 代码生成
  → gofmt
```

### 8.3 v1 支持的 Slice 子集（3.4）

| 构造 | 支持 | 说明 |
|---|---|---|
| `module` | ✅ | 每个编译单元只允许一个顶层 module（v1 约束） |
| `interface` | ✅ | 仅生成客户端 Proxy |
| `operation` | ✅ | `void`/返回值、in/out 参数、`oneway`、`idempotent` |
| `exception` | ✅ | 支持 `extends` |
| `struct` | ✅ | 字段按声明顺序 |
| `class` | ✅ | 支持 `extends`、引用语义、对象图 |
| `enum` | ✅ | 支持显式值；按 3.4 宽度规则 |
| `sequence` | ✅ | 支持嵌套 |
| `dictionary` | ✅ | 键类型按 Slice 限制 |
| `const` | ✅ | 基本类型/字符串/enum |
| `#include` | ✅ | `-I` 搜索 |
| forward declaration | ✅ | 解析并记录 |
| metadata | ✅ | 解析；仅使用 `oneway`/`idempotent`，其余忽略并警告 |
| `local interface` / `local class` | ⚠️ | 解析但生成空实现并警告 |
| `optional` | ❌ | 编译错误：`optional requires encoding 1.1` |
| compact type ID | ❌ | 编译错误：`compact type IDs are not supported by Ice 3.4` |
| `["cpp:..."]` 等平台元数据 | ⚠️ | 忽略并警告 |

### 8.4 语义检查

必须报告 `file:line:col`，错误信息包含期望与实际：

1. 类型未定义、循环 by-value 结构（struct 不能直接/间接包含自身）。
2. interface 继承、operation 重名、参数重名。
3. `oneway` 操作不能有返回值、out 参数或 `throws`。
4. exception 必须最终继承 `Ice::UserException`。
5. enum 值重复；const 类型匹配。
6. dictionary 键类型必须是 Slice 允许的键类型。
7. class 循环引用合法；struct 循环引用非法。
8. 顶层 module 数量 > 1 时报错（v1 限制）。
9. 名字冲突：生成后的 Go 标识符冲突（如 `Foo` 与 `foo`）报错并给出建议名。

### 8.5 IR 形态

```go
type Unit struct {
    Files []*File
}

type File struct {
    Path    string
    Modules []*Module
}

type Module struct {
    Name    string
    Types   []Type
    Consts  []*Const
}

type Type interface {
    Name() string
    TypeID() string // "::Demo::Point"
}

type Struct struct {
    Name   string
    Fields []Field
}

type Class struct {
    Name       string
    Base       *Class
    Fields     []Field
    IsAbstract bool
}

type Interface struct {
    Name       string
    Bases      []*Interface
    Operations []*Operation
}

type Operation struct {
    Name       string
    Return     Type
    InParams   []Param
    OutParams  []Param
    Throws     []*Exception
    Oneway     bool
    Idempotent bool
}
```

### 8.6 Go 映射规则（v1 固定）

| Slice | Go |
|---|---|
| module `Demo` | package `demo`（或 `--package`） |
| struct `Point` | `type Point struct { X int32; Y int32 }` |
| sequence `StringSeq` | `type StringSeq []string` |
| dictionary `StringMap` | `type StringMap map[string]string` |
| enum `Color` | `type Color int32` + const + `String()` |
| class `Node` | `type Node interface { ice.Value }` + `type NodeData struct {...}` + `NewNode()` |
| interface `Greeter` | `type GreeterPrx struct { ice.Proxy }` + `NewGreeterPrx(ice.Proxy) *GreeterPrx` |
| exception `MyError` | `type MyError struct { ice.UserExceptionBase; ... }` + `Error() string` |
| `Ice::Identity` | `ice.Identity{Name, Category string}` |
| `Ice::Context` | `map[string]string` |
| proxy 参数 | `ice.Proxy` |

**操作返回值规则**（避免歧义）：

| 形态 | Go 方法签名 |
|---|---|
| `void op()` | `error` |
| `T op()` | `(T, error)` |
| `void op(out T x)` | `(T, error)` |
| `T op(out U u)` | `(*OpResult, error)`，结果结构含 `Return T`、`U U` |
| `void op(out T x, out U y)` | `(*OpResult, error)` |
| `oneway void op()` | `error`（仅表示发送失败） |

**方法命名**：

- 首个字母大写，保留其余部分：`greet` → `Greet`，`getHTTPStatus` → `GetHTTPStatus`。
- 内建方法固定：`IcePing`、`IceIsA`、`IceID`、`IceIDs`、`IceInvoke`、`IceIdentity`、`IceFacet`、`IceAdapterID`、`IceEncoding`、`IceTimeout`、`IceSecure`、`IceToString`。
- 与 Go 关键字/预声明标识符冲突时加 `_` 后缀，并在警告中说明。

**Proxy 示例**：

```go
type GreeterPrx struct {
    ice.Proxy
}

func NewGreeterPrx(p ice.Proxy) *GreeterPrx {
    return &GreeterPrx{Proxy: p}
}

func (p *GreeterPrx) Greet(ctx context.Context, name string) (string, error) {
    var out string
    err := p.Proxy.Invoke(ctx, "greet", ice.ModeNormal,
        func(e *ice.Encoder) error {
            return e.WriteString(name)
        },
        func(d *ice.Decoder) error {
            var err error
            out, err = d.ReadString()
            return err
        })
    return out, err
}

func CheckGreeterPrx(ctx context.Context, p ice.Proxy) (*GreeterPrx, bool, error) {
    ok, err := p.IceIsA(ctx, "::Demo::Greeter")
    if err != nil || !ok {
        return nil, false, err
    }
    return NewGreeterPrx(p), true, nil
}
```

### 8.7 生成文件组织

- 每次调用 `slice2go` 编译一组 `.ice` 文件，输出到**同一个 Go 包目录**。
- 每个输入文件生成 `<name>_ice.go`。
- 所有生成文件以以下头部开始（不使用时间戳，保证可重复构建）：

```go
// Code generated by slice2go. DO NOT EDIT.
// Source: Greeter.ice
// Ice version: 3.4
// Encoding: 1.0
package demo
```

- `--header-time` 非空时，追加项目要求的人工头部注释；默认不追加，避免每次生成都产生 diff。
- 生成后统一 `gofmt`。
- 生成顺序按文件名、类型声明顺序排序，确保可重复。

### 8.8 诊断与确定性

- 诊断格式：`Greeter.ice:12:5: error: unknown type 'Foo'`。
- 同一输入多次编译输出字节完全一致。
- 不依赖 map 遍历顺序生成代码，所有集合先排序。
- 生成的 `RegisterTypes` 顺序稳定。

---

## 9. Go 运行时 API

### 9.1 Communicator 与 Properties

```go
type Communicator struct { /* ... */ }

func NewCommunicator(opts ...Option) (*Communicator, error)
func NewCommunicatorFromArgs(args []string) (*Communicator, error) // 支持 --Ice.Key=Value 与 --Ice.Config=file
func (c *Communicator) StringToProxy(s string) (Proxy, error)
func (c *Communicator) ProxyToString(p Proxy) string
func (c *Communicator) RegisterTypes(reg func(*Communicator))
func (c *Communicator) Destroy() error
```

v1 支持的属性：

| 属性 | 默认 | 说明 |
|---|---|---|
| `Ice.Default.Host` | 空 | endpoint 缺省 host |
| `Ice.Default.Port` | 10000 | endpoint 缺省端口 |
| `Ice.Default.Protocol` | tcp | `tcp`/`ssl` |
| `Ice.MessageSizeMax` | 1024 | KB |
| `Ice.ConnectTimeout` | 10000 | 毫秒 |
| `Ice.InvocationTimeout` | 0 | 毫秒，0 表示不限制 |
| `Ice.IdleTimeout` | 60000 | 毫秒，空闲连接关闭 |
| `Ice.Compress` | false | 是否请求压缩 |
| `Ice.Compress.Threshold` | 1000 | 字节 |
| `Ice.Trace.Network` | 0 | 0/1/2 |
| `Ice.Trace.Protocol` | 0 | 0/1/2 |
| `IceSSL.CAs` | 空 | CA PEM |
| `IceSSL.CertFile` | 空 | 客户端证书 PEM |
| `IceSSL.KeyFile` | 空 | 私钥 PEM |
| `IceSSL.VerifyPeer` | 2 | 0/1/2 |
| `IceSSL.CheckCertName` | true | 是否校验主机名 |

### 9.2 Proxy

```go
type Proxy struct {
    // 不导出字段，保证不可变语义
}

func (p Proxy) IceIdentity() Identity
func (p Proxy) IceFacet() string
func (p Proxy) IceAdapterID() string
func (p Proxy) IceEncoding() EncodingVersion
func (p Proxy) IceTimeout() time.Duration
func (p Proxy) IceSecure() bool
func (p Proxy) IceToString() string

func (p Proxy) IceIdentityWith(id Identity) Proxy
func (p Proxy) IceFacetWith(facet string) Proxy
func (p Proxy) IceEncodingWith(v EncodingVersion) (Proxy, error)
func (p Proxy) IceTimeoutWith(d time.Duration) Proxy
func (p Proxy) IceOneway() Proxy
func (p Proxy) IceBatchOneway() Proxy
func (p Proxy) IceTwoway() Proxy
```

Proxy 是值类型，所有 `IceXxxWith` 返回新值，不修改原值。

### 9.3 调用模型

```go
type OperationMode byte

const (
    ModeNormal     OperationMode = 0
    ModeIdempotent OperationMode = 2
)

func (p Proxy) Invoke(
    ctx context.Context,
    operation string,
    mode OperationMode,
    encode func(*Encoder) error,
    decode func(*Decoder) error,
) error

func (p Proxy) InvokeRaw(
    ctx context.Context,
    operation string,
    mode OperationMode,
    inParams []byte,
) (outParams []byte, err error)
```

- 生成代码只使用 `Invoke`。
- 每次调用构造 params Encapsulation，写入请求，等待 Reply。
- `ctx` 取消：移除 pending，返回 `context.Canceled`；迟到的 Reply 丢弃。
- `InvocationTimeout` 优先于 context deadline 时，返回 `InvocationTimeoutException`。

### 9.4 内建操作

```go
func (p Proxy) IcePing(ctx context.Context) error
func (p Proxy) IceIsA(ctx context.Context, typeID string) (bool, error)
func (p Proxy) IceID(ctx context.Context) (string, error)
func (p Proxy) IceIDs(ctx context.Context) ([]string, error)
func (p Proxy) IceInvoke(ctx context.Context, operation string, mode OperationMode, inParams []byte) ([]byte, error)
```

`IceInvoke` 是打通协议验证的关键：不需要 slice2go 即可与官方服务端通信。

### 9.5 异常模型

```go
type LocalException interface {
    error
    IceName() string
}

type UserException interface {
    error
    IceTypeID() string
}

type UserExceptionBase struct {
    TypeID string
    Reason string
}
```

必须实现的本地异常：

- `ObjectNotExistException`
- `FacetNotExistException`
- `OperationNotExistException`
- `ConnectionLostException`
- `ConnectFailedException`
- `ConnectTimeoutException`
- `CloseConnectionException`
- `InvocationTimeoutException`
- `NoEndpointException`
- `MarshalException`
- `UnmarshalException`
- `ProtocolException`
- `UnknownLocalException`
- `UnknownUserException`
- `UnknownException`

要求：

- 所有异常都能 `errors.As`/`errors.Is` 使用。
- 网络类异常保留底层 `error`（`Unwrap()`）。
- 用户异常由生成代码映射；未知用户异常返回 `UnknownUserException`。

### 9.6 连接与并发

```go
type Connection struct {
    // ...
}
```

并发模型：

- 每个 endpoint 复用一个连接（v1 不做多路连接池）。
- 每个连接：1 个读 goroutine + 1 个写锁。
- `pending map[int32]*pendingRequest`，requestId 用原子递增分配，跳过 0。
- Reply 到达后关闭对应 channel；重复/未知 requestId 丢弃并记录 Trace。
- 连接关闭时统一唤醒所有 pending。
- `Destroy` 幂等，关闭所有连接并等待读 goroutine 退出。

### 9.7 TLS

- `ssl` endpoint 使用 `crypto/tls`。
- 支持 PEM 证书/私钥、CA 文件、`InsecureSkipVerify`（对应 `VerifyPeer=0`）、主机名校验开关。
- 不支持 Ice 私有证书格式；不支持口令保护私钥（v1 可用环境变量读取无口令 PEM）。
- 失败必须映射为 `ConnectFailedException` 并保留底层错误。

### 9.8 日志与可观测性

```go
type Logger interface {
    Trace(category, message string)
    Warning(message string)
    Error(message string)
}
```

- `Ice.Trace.Network`：连接、读写、关闭。
- `Ice.Trace.Protocol`：消息头、requestId、操作名、字节数（不打印 payload）。
- 默认 Logger 输出到 `stderr`，可关闭。

---

## 10. 文件级实施计划（按里程碑）

### M0：骨架、编码内核、Slice 前端

**目标**：有可测试的编码器/解码器与 Slice 解析器，不依赖网络。

新建文件：

| 文件 | 内容 | 为什么 |
|---|---|---|
| `docs/design.md` | 本方案的完整落盘版本，作为长期开发指南 | 用户指定的最终文档位置 |
| `README.md` | 项目介绍、兼容范围、快速开始、文档入口 | 开源仓库必备 |
| `go.mod` | `module github.com/Geassgo/icego`，Go 1.22 | 统一导入路径 |
| `.gitignore` | Go 构建产物、测试临时目录 | 基础工程 |

并在 M0 开始时执行 `git init -b main` 初始化仓库（不做提交，除非用户明确要求）。
| `cmd/slice2go/main.go` | flag 解析、调用编译管线、退出码 | CLI 入口 |
| `internal/diag/diag.go` | `Diagnostic{File,Line,Col,Severity,Message}`、排序输出 | 统一诊断 |
| `internal/slice/token.go` | token 类型与位置 | 词法基础 |
| `internal/slice/lexer.go` | 标识符、数字、字符串、注释、标点、`#include` | 语法前端 |
| `internal/slice/preprocess.go` | `#include` 展开、`-I` 搜索、防重复包含 | 3.4 工程常见用法 |
| `internal/slice/ast.go` | AST 节点定义 | 语法结果 |
| `internal/slice/parser.go` | 递归下降解析完整 3.4 子集 | 核心前端 |
| `internal/slice/types.go` | 内建类型表、类型 ID 生成 | 统一类型规则 |
| `internal/slice/sema.go` | 作用域、继承、语义检查 | 保证生成正确 |
| `internal/slice/ir.go` | 面向生成的中间表示 | 解耦语法与代码生成 |
| `internal/wire/buffer.go` | 可增长字节缓冲、大小端读写 | 编解码基础 |
| `internal/wire/size.go` | size 编解码 | 1.0 基础 |
| `internal/wire/encapsulation.go` | encaps 头预留与回填 | 请求/回复复用 |
| `internal/wire/bzip2.go` | bzip2 解压/压缩封装 | 压缩支持 |
| `ice/encoder.go` | 公开 Encoder，1.0 基础类型 | 生成代码依赖 |
| `ice/decoder.go` | 公开 Decoder，1.0 基础类型 + 上限检查 | 生成代码依赖 |
| `ice/identity.go` | Identity/Context 类型 | 内建类型 |
| `testdata/golden/encoding1/*.hex` | 规范示例的字节向量 | 防止低级错误 |
| `internal/slice/*_test.go` | 词法/语法/语义测试 | 回归保障 |
| `ice/encoder_test.go`、`ice/decoder_test.go` | golden 向量测试 | 回归保障 |

验收：

- `go test ./...` 全部通过。
- 规范中的 exception 1.0 示例、class 引用示例能逐字节匹配。
- `slice2go` 能解析 `testdata/slice/*.ice` 并输出 IR（先不生成代码）。

### M1：协议 + 最小客户端（`ice_ping` / `ice_invoke`）

**目标**：不依赖 slice2go，手写 Proxy 调用官方服务端。

新建文件：

| 文件 | 内容 |
|---|---|
| `internal/protocol/constants.go` | 消息类型、回复状态、模式常量 |
| `internal/protocol/header.go` | 14 字节头编解码与校验 |
| `internal/protocol/message.go` | Request/BatchRequest/Reply 消息体编解码 |
| `internal/transport/endpoint.go` | endpoint 字符串解析、Endpoint 结构 |
| `internal/transport/dial.go` | 拨号、超时、TLS 选择 |
| `internal/transport/tcp.go` | TCP 读写、连接封装 |
| `internal/transport/tls.go` | TLS 配置构建 |
| `ice/communicator.go` | 属性、连接缓存、StringToProxy |
| `ice/properties.go` | 属性解析、默认值 |
| `ice/proxy.go` | Proxy 结构、字符串/端点、复制式修改方法 |
| `ice/connection.go` | 读循环、pending、validate 握手、关闭处理 |
| `ice/invocation.go` | 请求构造、发送、等待回复、超时 |
| `ice/builtin.go` | `IcePing`/`IceIsA`/`IceID`/`IceIDs`/`IceInvoke` |
| `ice/exception.go` | 本地异常与错误映射 |
| `ice/logger.go` | Logger 接口与 Trace |
| `testdata/interop/server_py/server.py` | Python Ice 服务端（3.7，强制 1.0） |
| `testdata/interop/client/main.go` | 互操作客户端 |
| `scripts/interop.ps1` | 启动服务端、运行客户端、清理 |

验收：

- 对官方 Python 服务端执行 `IcePing` 成功。
- `IceInvoke` 调用 `ice_id` 成功。
- Wireshark 抓包能看到 `IceP`、Request/Reply、ValidateConnection。
- 连接超时、服务端关闭、非法 magic 均返回正确异常且不 panic。

### M2：slice2go MVP（类型化调用）

**目标**：常见 `.ice` 编译后可直接调用。

新建文件：

| 文件 | 内容 |
|---|---|
| `internal/gen/generator.go` | 生成入口、文件头、包声明、gofmt |
| `internal/gen/names.go` | Go 命名、冲突处理、关键字 |
| `internal/gen/types.go` | struct/enum/sequence/dictionary/class/exception 生成 |
| `internal/gen/marshal.go` | `IceMarshal`/`IceUnmarshal` 生成 |
| `internal/gen/proxy.go` | Proxy 结构、操作方法、`CheckXxxPrx` |
| `internal/gen/registry.go` | `RegisterTypes`、class/exception 元数据注册 |
| `ice/value.go` | `Value` 接口与 class 元数据 |
| `ice/class.go` | 实例表、对象表、patch 表、切片 |
| `testdata/slice/greeter.ice` | Greeter + 基本类型 |
| `testdata/slice/types.ice` | struct/seq/dict/enum/exception |
| `testdata/golden/codegen/*.golden.go` | 生成结果快照 |

验收：

- `slice2go --out testdata/gen testdata/slice/greeter.ice` 生成代码可通过 `go build`。
- 生成的 `GreeterPrx` 能调用官方服务端并返回正确字符串。
- 用户异常能映射为生成的具体异常类型。
- 生成代码不导入 `internal/*`。

### M3：Class / 对象图 / Proxy 参数与返回值

**目标**：完成 1.0 最复杂编码，做到与 3.4 服务端互操作。

新建/修改：

| 文件 | 内容 |
|---|---|
| `ice/class.go` | 负数引用、正数实例、多轮对象表、前向/后向引用、环、未知切片 |
| `ice/decoder.go` | `ReadClass`、`SkipSlice`、patch 表回填 |
| `ice/encoder.go` | `WriteClass`、实例 ID 分配、encaps 末尾对象表 |
| `internal/gen/types.go` | class 接口 + `XxxData` + 嵌入继承 + `IceBase` |
| `internal/gen/marshal.go` | `IceMarshalSlices`、`ReadFields`、基类字段读取 |
| `internal/gen/registry.go` | class 注册与层级元数据 |
| `testdata/slice/tree.ice` | 共享节点、环、派生类 |
| `ice/class_test.go` | 对象图往返测试 |

验收：

- `Node` 树（含共享子节点与环）编码后能原样解码。
- 未知派生类型能切片为已知基类。
- Proxy 作为参数/返回值可往返。
- 与 Ice 3.4 服务端交换 class 成功。

### M4：生产级兼容与 3.4 验证

**目标**：可交付 v0.1，覆盖 3.4 兼容矩阵。

修改/新增：

| 文件 | 内容 |
|---|---|
| `internal/transport/tls.go` | CA、客户端证书、主机名校验、VerifyPeer |
| `internal/wire/bzip2.go` | 压缩阈值、解压上限 |
| `ice/connection.go` | 心跳、空闲关闭、连接复用、错误清理 |
| `ice/invocation.go` | InvocationTimeout、context 取消、迟到 Reply |
| `ice/properties.go` | `--Ice.Config` 文件解析 |
| `testdata/interop/server_py/server34.py` | 3.4 对端（或 Docker 启动脚本） |
| `scripts/interop.ps1` | 全矩阵运行 |
| `README.md` | 使用说明、兼容矩阵、限制 |
| `docs/compat.md` | 3.4 兼容细节与已知差异 |

验收：

- 3.4 对端：twoway、oneway、batch、SSL、压缩、异常、class 全部通过。
- `go test -race ./...` 通过。
- 解码器 fuzz 30 分钟无崩溃。
- 1 MB 消息、1000 并发调用稳定。

### M5：后续版本（不在 v1 承诺内）

- encoding 1.1：optional、1.1 exception/class、compact type ID。
- UDP、WS/WSS。
- Locator / Glacier2 Router。
- 服务端 ObjectAdapter / dispatch。
- IceStorm/IceGrid 客户端模块。

---

## 11. 验收标准（v1 总验收）

1. `go build ./...`、`go test ./...`、`go test -race ./...` 全部通过。
2. `slice2go` 能编译 Ice 3.4 官方示例 Slice 文件（如 `Ice.ice` 的子集）并生成可编译 Go 代码。
3. Go 客户端对 Ice 3.4、3.7、3.8 三个版本的服务端，在 encoding 1.0 下完成：
   - 基本类型、struct、sequence、dictionary、enum；
   - 用户异常与未知异常；
   - class 对象图；
   - Proxy 参数/返回值；
   - twoway、oneway、batch oneway；
   - TCP、SSL；
   - 压缩开/关。
4. 抓包结果符合 1.0 规范；关键报文与官方客户端逐字节对比一致。
5. 无 CGO 依赖，Windows/Linux/macOS 可构建。

---

## 12. 测试方案

### 12.1 单元与 golden 测试

- 编码器/解码器：规范示例、边界值（0、254、255、负数、最大 int）、截断输入。
- 词法/语法：合法与非法 Slice 样例，断言诊断位置。
- 代码生成：快照测试；对生成结果再次运行 `gofmt` 验证稳定。
- class：共享引用、环、前向引用、未知派生切片。

### 12.2 互操作测试

对端选择：

1. **Ice 3.7.10 + Python**：`pip install zeroc-ice`，设置 `Ice.Default.EncodingVersion=1.0`，作为日常对端。
2. **Ice 3.8 + C#**：NuGet，用于验证 3.8 兼容。
3. **Ice 3.4.2 + C++**：首要目标对端。

3.4 对端落地方式（按优先级）：

- 方案 A：Docker 中基于 Debian 旧版本从源码编译 Ice 3.4.2（需老编译器，构建脚本固化）。
- 方案 B：Windows 虚拟机安装 3.4.1 官方包。
- 方案 C：若无 3.4 运行环境，则以 3.4 手册为准，使用 3.7 强制 1.0 作为近似，并保留 3.4 抓包/字节向量作为补充证据；此方案必须在 README 中标注风险。

测试矩阵：

| 维度 | 取值 |
|---|---|
| 对端版本 | 3.4 / 3.7 / 3.8 |
| 编码 | 1.0 |
| 传输 | tcp / ssl |
| 调用模式 | twoway / oneway / batch oneway |
| 压缩 | off / on |
| 数据 | 基本类型 / 复合类型 / 异常 / class / proxy |
| 并发 | 单请求 / 1000 并发 |

### 12.3 健壮性

- 解码器 fuzz：随机字节、截断、超长 size、非法类型 ID。
- 连接异常：对端半关闭、RST、慢速写、超大消息。
- 竞态：`-race`；并发调用 + 关闭 Communicator。

### 12.4 调试工具

- Wireshark Ice 解析器对照报文。
- `Ice.Trace.Protocol=2` 输出请求/回复摘要。
- golden hex 文件作为规范回归基线。

---

## 13. 风险与对策

| 风险 | 影响 | 对策 |
|---|---|---|
| 无法获得 Ice 3.4 运行环境 | 3.4 兼容缺少实证 | 源码编译 Docker；保留 3.4 手册字节示例；README 标注 |
| class/对象图实现错误 | 隐性数据损坏 | M3 独立里程碑；共享/环/前向引用专项测试；与官方对端对拍 |
| Slice 语法覆盖不足 | 真实 `.ice` 编译失败 | 以官方 Slice 文件为语料；逐条实现 3.4 手册语法 |
| Go 无继承导致模型偏差 | API 不自然、动态类型丢失 | 固定 class = interface + Data 结构 + 嵌入；冻结设计 |
| 协议容错不足 | 对端版本差异导致断连 | 读取器宽容、写入严格；未知回复状态映射为 UnknownException |
| GPL 污染 | 许可证风险 | clean-room；不复制官方源码；评审生成器与解析器实现 |
| 性能问题 | 大消息/高并发下退化 | 先正确后优化；缓冲池与零拷贝作为后续项 |
| API 不稳定 | 生成代码返工 | v1 冻结命名与签名规则；变更走版本号 |

---

## 14. 编码规范

- 所有手写 `.go` 文件添加项目规定的文件头注释（`@Create`、`@Author`、`@Project`、`@Version`、`@Description`），与代码之间空一行。
- 所有导出函数、类型、字段必须有注释；复杂函数说明参数、返回值和调用示例。
- 生成代码使用固定 `Code generated by slice2go. DO NOT EDIT.` 头；不使用动态时间戳，保证可重复构建。
- 错误信息使用英文，便于检索；文档与注释使用中文。
- 不使用全局可变状态；所有注册表挂在 Communicator 上。
- 所有网络读取必须有上限与超时；禁止无界 `make([]byte, n)`。

---

## 15. 假设与已定决策

| 项 | 决策 |
|---|---|
| Go 版本 | 1.22+ |
| 模块路径 | `github.com/Geassgo/icego`（可一次性修改） |
| 许可证 | Apache-2.0，clean-room 实现 |
| v1 范围 | 客户端 SDK + slice2go |
| 默认编码 | 1.0 |
| 3.4 兼容 | 首要验收目标 |
| 1.1 | v1 不支持，显式报错 |
| optional | v1 编译错误 |
| 服务端 | 不做 |
| class 模型 | `C` 接口 + `CData` 结构 + 嵌入继承 + `IceBase` |
| 多文件 | 一次编译输出到同一 Go 包 |
| 生成文件头 | 确定性头部；`--header-time` 可选 |
| 运行时导入 | 生成代码只导入 `ice` |
| 文档位置 | 正式文档 `docs/design.md`，README 链接；`.trae/documents` 仅保留计划版本 |

---

## 16. 参考资料

- ZeroC Ice 3.8 文档：Protocol Messages、Basic Data Encoding、Data Encoding for Slices/Exceptions/Classes/Proxies、Protocol Compression。
- ZeroC Ice 3.4 手册：`Distributed Programming with Ice, Revision 3.4`（协议与编码章节）。
- ZeroC 归档文档：Protocol and Encoding Versions、Proxy and Endpoint Syntax。
- Ice 3.4/3.8 源码中的 endpoint 类型常量（实现前核对）。
- Wireshark Ice 协议解析器。

---

## 17. 实施顺序速查

```text
Step0  docs/design.md + README 链接
M0  go.mod + 编码内核 + Slice 前端
M1  协议 + TCP + ice_ping / ice_invoke（不依赖生成器）
M2  slice2go 基础类型 + 类型化 Proxy
M3  class 对象图 + 异常 + Proxy 值
M4  TLS + 压缩 + 超时 + 3.4 全矩阵验收
M5  1.1 / UDP / Locator / 服务端（后续）
```

第一条可执行命令：

```powershell
go mod init github.com/Geassgo/icego
go test ./...
```

---

## 18. 执行阶段的文档落盘

实施的第一步不是写代码，而是把本方案落盘为用户指定的长期文档：

0. 执行 `git init -b main` 初始化仓库，默认分支 `main`。
1. 本文件即 `docs/design.md`；`.trae/documents` 中保留同源计划版本。
2. 创建 `README.md`，顶部链接 `docs/design.md`，并写明当前兼容范围：Ice 3.4 / encoding 1.0 / 客户端。
3. 后续所有代码变更涉及协议、编码、生成规则时，必须同步更新 `docs/design.md`，避免文档与实现漂移。

---

## 附录 A：可执行实现细节

本附录给出可以直接照抄的接口、骨架和样例，避免开发时再做设计选择。

### A.1 公开 API 冻结定义

```go
// ice/identity.go
package ice

// Identity 对应 Ice::Identity。
type Identity struct {
    Name     string // 对象名，不能为空
    Category string // 对象类别，可为空
}

// Context 对应 Ice::Context，随请求一起发送。
type Context map[string]string

// EncodingVersion 表示 Slice 编码版本。
type EncodingVersion struct {
    Major byte
    Minor byte
}

// Encoding10 是 v1 唯一支持的编码版本。
var Encoding10 = EncodingVersion{Major: 1, Minor: 0}
```

```go
// ice/proxy.go
type ProxyMode byte

const (
    ProxyTwoway      ProxyMode = 0
    ProxyOneway      ProxyMode = 1
    ProxyBatchOneway ProxyMode = 2
    ProxyDatagram    ProxyMode = 3
)

type OperationMode byte

const (
    ModeNormal     OperationMode = 0
    ModeIdempotent OperationMode = 2
)

// Proxy 是不可变值；所有 WithXxx 返回新值。
type Proxy struct {
    comm      *Communicator
    identity  Identity
    facet     string
    adapterID string
    endpoints []Endpoint
    mode      ProxyMode
    secure    bool
    encoding  EncodingVersion
    timeout   time.Duration
    compress  bool
}

func (p Proxy) Invoke(
    ctx context.Context,
    operation string,
    mode OperationMode,
    encode func(*Encoder) error,
    decode func(*Decoder) error,
) error

func (p Proxy) InvokeRaw(
    ctx context.Context,
    operation string,
    mode OperationMode,
    inParams []byte,
) ([]byte, error)

func (p Proxy) IcePing(ctx context.Context) error
func (p Proxy) IceIsA(ctx context.Context, typeID string) (bool, error)
func (p Proxy) IceID(ctx context.Context) (string, error)
func (p Proxy) IceIDs(ctx context.Context) ([]string, error)
func (p Proxy) IceInvoke(ctx context.Context, op string, mode OperationMode, in []byte) ([]byte, error)
```

```go
// ice/communicator.go
type Option func(*options)

func WithProperty(key, value string) Option
func WithProperties(m map[string]string) Option
func WithLogger(l Logger) Option

type Communicator struct { /* ... */ }

func NewCommunicator(opts ...Option) (*Communicator, error)
func NewCommunicatorFromArgs(args []string) (*Communicator, error)

func (c *Communicator) StringToProxy(s string) (Proxy, error)
func (c *Communicator) ProxyToString(p Proxy) string
func (c *Communicator) RegisterClass(meta ClassMeta)
func (c *Communicator) RegisterException(meta ExceptionMeta)
func (c *Communicator) Destroy() error
```

```go
// ice/value.go
type Value interface {
    IceTypeID() string
    IceMarshalSlices(e *Encoder) error
    IceBase(typeID string) Value
}

type ClassMeta struct {
    TypeID     string
    New        func() Value
    ReadFields func(v Value, d *Decoder) error
    BaseTypeID string
}

type ExceptionMeta struct {
    TypeID     string
    New        func() UserException
    ReadFields func(v UserException, d *Decoder) error
    BaseTypeID string
}

type UserException interface {
    error
    IceTypeID() string
}
```

```go
// ice/exception.go（节选）
type LocalException interface {
    error
    IceName() string
}

type ObjectNotExistException struct {
    ID        Identity
    Facet     string
    Operation string
    Cause     error
}

func (e *ObjectNotExistException) Error() string   { /* ... */ }
func (e *ObjectNotExistException) IceName() string { return "Ice::ObjectNotExistException" }
func (e *ObjectNotExistException) Unwrap() error   { return e.Cause }
```

```go
// ice/encoder.go / decoder.go（节选）
type Encoder struct { /* buf, version, class table */ }

func NewEncoder(ver EncodingVersion) *Encoder
func (e *Encoder) Bytes() []byte
func (e *Encoder) WriteBool(v bool) error
func (e *Encoder) WriteByte(v byte) error
func (e *Encoder) WriteShort(v int16) error
func (e *Encoder) WriteInt(v int32) error
func (e *Encoder) WriteLong(v int64) error
func (e *Encoder) WriteFloat(v float32) error
func (e *Encoder) WriteDouble(v float64) error
func (e *Encoder) WriteString(v string) error
func (e *Encoder) WriteSize(v int) error
func (e *Encoder) WriteEnum(v int32, width int) error
func (e *Encoder) WriteProxy(p Proxy) error
func (e *Encoder) WriteClass(v Value) error
func (e *Encoder) StartEncapsulation(ver EncodingVersion) error
func (e *Encoder) EndEncapsulation() error
func (e *Encoder) StartSlice(typeID string) error
func (e *Encoder) EndSlice() error

type Decoder struct { /* buf, version, patch table */ }

func NewDecoder(buf []byte, ver EncodingVersion) *Decoder
func (d *Decoder) Remaining() int
func (d *Decoder) ReadBool() (bool, error)
func (d *Decoder) ReadByte() (byte, error)
func (d *Decoder) ReadShort() (int16, error)
func (d *Decoder) ReadInt() (int32, error)
func (d *Decoder) ReadLong() (int64, error)
func (d *Decoder) ReadFloat() (float32, error)
func (d *Decoder) ReadDouble() (float64, error)
func (d *Decoder) ReadString() (string, error)
func (d *Decoder) ReadSize() (int, error)
func (d *Decoder) ReadEnum(width int) (int32, error)
func (d *Decoder) ReadProxy() (Proxy, error)
func (d *Decoder) ReadClass(dst *Value, declaredTypeID string) error
func (d *Decoder) SkipSlice() error
```

### A.2 协议层最小实现骨架

```go
// internal/protocol/constants.go
package protocol

const HeaderSize = 14

const (
    Magic0 byte = 0x49 // 'I'
    Magic1 byte = 0x63 // 'c'
    Magic2 byte = 0x65 // 'e'
    Magic3 byte = 0x50 // 'P'
)

const (
    MsgRequest           byte = 0
    MsgBatchRequest      byte = 1
    MsgReply             byte = 2
    MsgValidateConnection byte = 3
    MsgCloseConnection   byte = 4
)

const (
    ReplyOk                  byte = 0
    ReplyUserException       byte = 1
    ReplyObjectNotExist      byte = 2
    ReplyFacetNotExist       byte = 3
    ReplyOperationNotExist   byte = 4
    ReplyUnknownLocal        byte = 5
    ReplyUnknownUser         byte = 6
    ReplyUnknown             byte = 7
    ReplyInvalidData         byte = 8
    ReplyUnauthorized        byte = 9
)
```

```go
// internal/protocol/header.go
package protocol

type Header struct {
    ProtocolMajor byte
    ProtocolMinor byte
    EncodingMajor byte
    EncodingMinor byte
    MessageType   byte
    Compression   byte
    MessageSize   int32
}

func ReadHeader(r io.Reader) (Header, error) {
    var b [HeaderSize]byte
    if _, err := io.ReadFull(r, b[:]); err != nil {
        return Header{}, err
    }
    if b[0] != Magic0 || b[1] != Magic1 || b[2] != Magic2 || b[3] != Magic3 {
        return Header{}, ErrBadMagic
    }
    h := Header{
        ProtocolMajor: b[4],
        ProtocolMinor: b[5],
        EncodingMajor: b[6],
        EncodingMinor: b[7],
        MessageType:   b[8],
        Compression:   b[9],
        MessageSize:   int32(binary.LittleEndian.Uint32(b[10:14])),
    }
    if h.MessageSize < HeaderSize {
        return Header{}, ErrBadSize
    }
    return h, nil
}

func (h Header) WriteTo(w io.Writer) (int, error) {
    var b [HeaderSize]byte
    b[0], b[1], b[2], b[3] = Magic0, Magic1, Magic2, Magic3
    b[4], b[5] = h.ProtocolMajor, h.ProtocolMinor
    b[6], b[7] = h.EncodingMajor, h.EncodingMinor
    b[8], b[9] = h.MessageType, h.Compression
    binary.LittleEndian.PutUint32(b[10:14], uint32(h.MessageSize))
    return w.Write(b[:])
}
```

### A.3 连接读循环与 pending

```go
// ice/connection.go（骨架）
type pendingRequest struct {
    operation string
    done      chan replyResult
}

type replyResult struct {
    status  byte
    payload []byte
    err     error
}

type Connection struct {
    conn    net.Conn
    br      *bufio.Reader
    writeMu sync.Mutex
    mu      sync.Mutex
    nextID  int32
    pending map[int32]*pendingRequest
    ready   chan struct{}
    closed  chan struct{}
}

func (c *Connection) readLoop() {
    defer c.failAll(ErrConnectionClosed)

    for {
        h, err := protocol.ReadHeader(c.br)
        if err != nil {
            return
        }
        body := make([]byte, h.MessageSize-protocol.HeaderSize)
        if _, err := io.ReadFull(c.br, body); err != nil {
            return
        }

        switch h.MessageType {
        case protocol.MsgValidateConnection:
            c.markReady()
        case protocol.MsgCloseConnection:
            return
        case protocol.MsgReply:
            c.handleReply(body)
        }
    }
}
```

调用路径：

```go
func (p Proxy) Invoke(ctx context.Context, op string, mode OperationMode,
    encode func(*Encoder) error, decode func(*Decoder) error) error {

    conn, err := p.comm.connection(p)
    if err != nil {
        return err
    }
    id := conn.nextRequestID()
    req := &pendingRequest{operation: op, done: make(chan replyResult, 1)}
    conn.addPending(id, req)
    defer conn.removePending(id)

    if err := conn.sendRequest(id, p, op, mode, encode); err != nil {
        return err
    }
    select {
    case r := <-req.done:
        if r.err != nil {
            return r.err
        }
        return decodeReply(r, decode)
    case <-ctx.Done():
        return ctx.Err()
    case <-conn.closed:
        return ErrConnectionClosed
    }
}
```

### A.4 slice2go 编译入口与 AST

```go
// cmd/slice2go/main.go（骨架）
func main() {
    var opt slice.Options
    flag.StringVar(&opt.OutDir, "out", ".", "output directory")
    flag.StringVar(&opt.Package, "package", "", "go package name")
    flag.StringVar(&opt.RuntimeImport, "runtime-import",
        "github.com/Geassgo/icego/ice", "runtime import path")
    flag.Var((*stringList)(&opt.Includes), "I", "include path")
    flag.Parse()

    if flag.NArg() == 0 {
        fmt.Fprintln(os.Stderr, "slice2go: no input files")
        os.Exit(2)
    }
    if err := slice.Compile(flag.Args(), opt); err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }
}
```

```go
// internal/slice/ir.go（骨架）
type Options struct {
    OutDir        string
    Package       string
    RuntimeImport string
    Includes      []string
}

func Compile(files []string, opt Options) error {
    unit, diags := ParseFiles(files, opt.Includes)
    if diags.HasErrors() {
        return diags
    }
    if err := Check(unit); err != nil {
        return err
    }
    filesOut, err := gen.Generate(unit, gen.Options{
        Package:       opt.Package,
        RuntimeImport: opt.RuntimeImport,
    })
    if err != nil {
        return err
    }
    return WriteFiles(opt.OutDir, filesOut)
}
```

### A.5 生成代码样例

输入 `Greeter.ice`：

```slice
module Demo
{
    struct Point
    {
        int x;
        int y;
    };

    enum Color { Red, Green, Blue };

    exception GreetError
    {
        string reason;
    };

    interface Greeter
    {
        string greet(string name) throws GreetError;
        void ping();
    };
};
```

生成 `greeter_ice.go`（节选）：

```go
// Code generated by slice2go. DO NOT EDIT.
// Source: Greeter.ice
// Ice version: 3.4
// Encoding: 1.0
package demo

import (
    "context"

    "github.com/Geassgo/icego/ice"
)

const (
    PointTypeID      = "::Demo::Point"
    ColorTypeID      = "::Demo::Color"
    GreetErrorTypeID = "::Demo::GreetError"
    GreeterTypeID    = "::Demo::Greeter"
)

type Point struct {
    X int32
    Y int32
}

func (v *Point) IceMarshal(e *ice.Encoder) error {
    if err := e.WriteInt(v.X); err != nil {
        return err
    }
    return e.WriteInt(v.Y)
}

func (v *Point) IceUnmarshal(d *ice.Decoder) error {
    var err error
    if v.X, err = d.ReadInt(); err != nil {
        return err
    }
    v.Y, err = d.ReadInt()
    return err
}

type Color int32

const (
    ColorRed   Color = 0
    ColorGreen Color = 1
    ColorBlue  Color = 2
)

func (v Color) IceMarshal(e *ice.Encoder) error {
    return e.WriteEnum(int32(v), 1) // 最大值 2，宽度 1 字节
}

func (v *Color) IceUnmarshal(d *ice.Decoder) error {
    raw, err := d.ReadEnum(1)
    if err != nil {
        return err
    }
    *v = Color(raw)
    return nil
}

type GreetError struct {
    ice.UserExceptionBase
    Reason string
}

func (e *GreetError) Error() string      { return "Demo.GreetError: " + e.Reason }
func (e *GreetError) IceTypeID() string  { return GreetErrorTypeID }

type GreeterPrx struct {
    ice.Proxy
}

func NewGreeterPrx(p ice.Proxy) *GreeterPrx {
    return &GreeterPrx{Proxy: p}
}

func (p *GreeterPrx) Greet(ctx context.Context, name string) (string, error) {
    var out string
    err := p.Proxy.Invoke(ctx, "greet", ice.ModeNormal,
        func(e *ice.Encoder) error {
            return e.WriteString(name)
        },
        func(d *ice.Decoder) error {
            var err error
            out, err = d.ReadString()
            return err
        })
    return out, err
}

func (p *GreeterPrx) Ping(ctx context.Context) error {
    return p.Proxy.Invoke(ctx, "ping", ice.ModeNormal, nil, nil)
}

func (p *GreeterPrx) Check(ctx context.Context) (*GreeterPrx, bool, error) {
    ok, err := p.Proxy.IceIsA(ctx, GreeterTypeID)
    if err != nil || !ok {
        return nil, false, err
    }
    return p, true, nil
}

func RegisterTypes(c *ice.Communicator) {
    c.RegisterException(ice.ExceptionMeta{
        TypeID: GreetErrorTypeID,
        New:    func() ice.UserException { return &GreetError{} },
        ReadFields: func(v ice.UserException, d *ice.Decoder) error {
            e := v.(*GreetError)
            var err error
            e.Reason, err = d.ReadString()
            return err
        },
    })
}
```

### A.6 golden 字节向量（必须逐字节通过）

规范中的 exception 1.0 示例（`Derived extends Base`，字段值 `99 / "Hello" / true / "World!" / 3.14`）：

```text
00
0A 3A 3A 44 65 72 69 76 65 64
14 00 00 00
01
07 57 6F 72 6C 64 21
1F 85 EB 51 B8 1E 09 40
07 3A 3A 42 61 73 65
0E 00 00 00
63 00 00 00
06 48 65 6C 6C 6F
```

对应断言：

- 第 1 字节 `0x00`：`usesClasses=false`。
- `0x0A` + `::Derived`：类型 ID 长度 10。
- `0x00000014`：派生 slice 长度 20（含 4 字节长度自身）。
- `0x01` + `0x07` + `World!`：bool + string。
- `1F85EB51B81E0940`：double 3.14 小端。
- `0x07` + `::Base`、`0x0000000E`、`0x00000063`、`0x06` + `Hello`：基类 slice。

该向量同时用于 `ice/decoder_test.go` 和 `internal/wire` 的回归测试。

### A.7 互操作脚手架

Python 服务端（Ice 3.7，强制 1.0）：

```python
import Ice

Ice.loadSlice("Greeter.ice")
import Demo


class GreeterI(Demo.Greeter):
    def greet(self, name, current=None):
        return "Hello, " + name

    def ping(self, current=None):
        pass


with Ice.initialize(["--Ice.Default.EncodingVersion=1.0"]) as communicator:
    adapter = communicator.createObjectAdapterWithEndpoints(
        "GreeterAdapter", "tcp -h 127.0.0.1 -p 10000"
    )
    adapter.add(GreeterI(), Ice.stringToIdentity("greeter"))
    adapter.activate()
    communicator.waitForShutdown()
```

Go 客户端：

```go
comm, err := ice.NewCommunicator(
    ice.WithProperty("Ice.Default.EncodingVersion", "1.0"),
)
if err != nil {
    log.Fatal(err)
}
defer comm.Destroy()

p, err := comm.StringToProxy("greeter:tcp -h 127.0.0.1 -p 10000")
if err != nil {
    log.Fatal(err)
}

greeter := demo.NewGreeterPrx(p)
msg, err := greeter.Greet(context.Background(), "Go")
if err != nil {
    log.Fatal(err)
}
fmt.Println(msg) // Hello, Go
```

`scripts/interop.ps1` 顺序：

```powershell
# 1. 启动 Python 服务端（后台）
# 2. 轮询 127.0.0.1:10000 直到可连接
# 3. go run ./testdata/interop/client
# 4. 结束后杀掉服务端进程
```

### A.8 第一个 PR 的完成定义（DoD）

只做 M0，不碰网络：

1. `docs/design.md` 落盘，`README.md` 链接。
2. `go.mod` 初始化。
3. `ice/encoder.go`、`ice/decoder.go` 完成基本类型、size、encapsulation。
4. `ice/encoder_test.go` 包含 A.6 的 golden 向量并通过。
5. `internal/slice` 能解析 `testdata/slice/greeter.ice` 并打印 IR。
6. `go test ./...` 全绿。

完成该 PR 后再进入 M1，避免一开始就把协议、生成器、网络三件事混在一起。

---

## 附录 B：实现级补充规格

### B.1 Slice 3.4 子集 EBNF

```ebnf
unit          := { definition } ;
definition    := module | structDef | classDef | exceptionDef
               | enumDef | sequenceDef | dictionaryDef
               | interfaceDef | constDef | include ;

include       := "#include" string ;

module        := "module" identifier "{" { definition } "}" ";" ;

structDef     := [ metadata ] "struct" identifier "{" { field ";" } "}" ";" ;

classDef      := [ metadata ] [ "abstract" ] "class" identifier
                 [ "extends" scopedName ] "{" { field ";" } "}" ";" ;

exceptionDef  := [ metadata ] "exception" identifier
                 [ "extends" scopedName ] "{" { field ";" } "}" ";" ;

field         := [ metadata ] type identifier [ "=" expr ] ";" ;

enumDef       := [ metadata ] "enum" identifier "{"
                 enumerator { "," enumerator } "}" ";" ;
enumerator    := identifier [ "=" intLiteral ] ;

sequenceDef   := [ metadata ] "sequence" "<" type ">" identifier ";" ;

dictionaryDef := [ metadata ] "dictionary" "<" type "," type ">" identifier ";" ;

interfaceDef  := [ metadata ] "interface" identifier
                 [ "extends" scopedName { "," scopedName } ]
                 "{" { operation } "}" ";" ;

operation     := [ metadata ] ( type | "void" ) identifier
                 "(" [ param { "," param } ] ")"
                 [ "throws" scopedName { "," scopedName } ] ";" ;

param         := [ "out" ] type identifier ;

constDef      := "const" type identifier "=" expr ";" ;

type          := "bool" | "byte" | "short" | "int" | "long"
               | "float" | "double" | "string" | scopedName ;

metadata      := "[" string { "," string } "]" ;

scopedName    := [ "::" ] identifier { "::" identifier } ;

expr          := literal | identifier | "(" expr ")"
               | expr ( "+" | "-" | "*" | "/" ) expr ;
```

关键点：

- `["oneway"]`、`["idempotent"]` 是 metadata，不是关键字。
- `["amd"]`、`["cpp:..."]` 等平台元数据只解析、不生成，`--strict` 下报警告。
- `#include` 在预处理阶段展开；生成器只处理展开后的单一编译单元。
- `optional`、compact type ID 语法直接报错（见 8.3）。

### B.2 各构造的生成模板

**命名 sequence**

```go
type Names []string

func (v *Names) IceMarshal(e *ice.Encoder) error {
    if err := e.WriteSize(len(*v)); err != nil {
        return err
    }
    for _, item := range *v {
        if err := e.WriteString(item); err != nil {
            return err
        }
    }
    return nil
}

func (v *Names) IceUnmarshal(d *ice.Decoder) error {
    n, err := d.ReadSize()
    if err != nil {
        return err
    }
    out := make(Names, n)
    for i := 0; i < n; i++ {
        if out[i], err = d.ReadString(); err != nil {
            return err
        }
    }
    *v = out
    return nil
}
```

**命名 dictionary**

```go
type PointMap map[string]Point

func (v *PointMap) IceMarshal(e *ice.Encoder) error {
    if err := e.WriteSize(len(*v)); err != nil {
        return err
    }
    keys := make([]string, 0, len(*v))
    for k := range *v {
        keys = append(keys, k)
    }
    sort.Strings(keys) // v1 固定按键排序，保证可重复
    for _, k := range keys {
        if err := e.WriteString(k); err != nil {
            return err
        }
        if err := (*v)[k].IceMarshal(e); err != nil {
            return err
        }
    }
    return nil
}
```

> 注意：dictionary 的线上顺序本身无要求；这里排序只是为了生成代码可测试、可重复。

**class（继承 + 对象图）**

```go
type Node interface {
    ice.Value
    GetNext() Node
}

type NodeData struct {
    Value int32
    Next  Node
}

func NewNode() *NodeData { return &NodeData{} }

func (v *NodeData) IceTypeID() string { return "::Demo::Node" }

func (v *NodeData) IceBase(typeID string) ice.Value {
    return nil // 无基类
}

func (v *NodeData) IceMarshalSlices(e *ice.Encoder) error {
    if err := e.StartSlice("::Demo::Node"); err != nil {
        return err
    }
    if err := e.WriteInt(v.Value); err != nil {
        return err
    }
    if err := e.WriteClass(v.Next); err != nil {
        return err
    }
    return e.EndSlice()
}

func (v *NodeData) GetNext() Node { return v.Next }
```

派生类：

```go
type SpecialNode interface {
    Node
}

type SpecialNodeData struct {
    NodeData
    Label string
}

func NewSpecialNode() *SpecialNodeData { return &SpecialNodeData{} }

func (v *SpecialNodeData) IceTypeID() string { return "::Demo::SpecialNode" }

func (v *SpecialNodeData) IceBase(typeID string) ice.Value {
    if typeID == "::Demo::Node" {
        return &v.NodeData
    }
    return nil
}

func (v *SpecialNodeData) IceMarshalSlices(e *ice.Encoder) error {
    if err := e.StartSlice("::Demo::SpecialNode"); err != nil {
        return err
    }
    if err := e.WriteString(v.Label); err != nil {
        return err
    }
    if err := e.EndSlice(); err != nil {
        return err
    }
    return v.NodeData.IceMarshalSlices(e)
}
```

注册：

```go
func RegisterTypes(c *ice.Communicator) {
    c.RegisterClass(ice.ClassMeta{
        TypeID: "::Demo::Node",
        New:    func() ice.Value { return NewNode() },
        ReadFields: func(v ice.Value, d *ice.Decoder) error {
            n := v.(*NodeData)
            var err error
            if n.Value, err = d.ReadInt(); err != nil {
                return err
            }
            return d.ReadClass((*ice.Value)(&n.Next), "::Demo::Node")
        },
    })
    c.RegisterClass(ice.ClassMeta{
        TypeID:     "::Demo::SpecialNode",
        BaseTypeID: "::Demo::Node",
        New:        func() ice.Value { return NewSpecialNode() },
        ReadFields: func(v ice.Value, d *ice.Decoder) error {
            n := v.(*SpecialNodeData)
            var err error
            n.Label, err = d.ReadString()
            return err
        },
    })
}
```

**多 out 参数结果结构**

```go
type SplitResult struct {
    Return int32
    Rest   string
}

func (p *TextPrx) Split(ctx context.Context, s string) (*SplitResult, error) {
    res := &SplitResult{}
    err := p.Proxy.Invoke(ctx, "split", ice.ModeNormal,
        func(e *ice.Encoder) error { return e.WriteString(s) },
        func(d *ice.Decoder) error {
            var err error
            if res.Rest, err = d.ReadString(); err != nil {
                return err
            }
            res.Return, err = d.ReadInt()
            return err
        })
    if err != nil {
        return nil, err
    }
    return res, nil
}
```

### B.3 测试用例清单（命名固定，便于落地）

| 用例 | 输入 | 期望 |
|---|---|---|
| `TestSizeEncodingBoundary` | 0、254、255、256、2^31-1 | 1/1/5/5/5 字节正确 |
| `TestException10Golden` | A.6 字节向量 | 解码出 Derived 与字段值 |
| `TestClassSharedRef` | 两个字段指向同一实例 | 解码后指针相同 |
| `TestClassCycle` | `a.next=b; b.next=a` | 往返成功，无栈溢出 |
| `TestClassForwardRef` | 先引用后定义 | patch 表正确回填 |
| `TestClassSlicingUnknownDerived` | 只注册 Base | 解出 Base，未知 slice 被跳过 |
| `TestProxyNull` | 空 Identity | 不读后续字段 |
| `TestProxyRoundTrip` | tcp 端点 + facet | 字符串/字节双向一致 |
| `TestOnewayNoReply` | `["oneway"]` 操作 | 客户端不等待 Reply |
| `TestBatchRequest` | 3 条 oneway | 服务端收到 BatchRequest |
| `TestInvocationTimeout` | 慢服务端 + 100ms | 返回 `InvocationTimeoutException` |
| `TestContextCancel` | 调用中 cancel | 返回 `context.Canceled`，pending 清理 |
| `TestLateReplyDiscarded` | 超时后服务端才回 | 不 panic，不串请求 |
| `TestValidateBeforeRequest` | 对端延迟发 Validate | 请求必须等待 |
| `TestBadMagic` | 错误 magic | `ProtocolException`，连接关闭 |
| `TestOversizeMessage` | 超过 MessageSizeMax | `ProtocolException`，不分配大缓冲 |
| `TestCompressedReply` | 服务端压缩回复 | 正确解压 |
| `TestTLS` | 自签 CA | 握手成功/校验失败两条路径 |
| `TestGeneratedCompile` | `testdata/slice/*.ice` | 生成代码 `go build` 通过 |

### B.4 CI 与构建矩阵

```yaml
# .github/workflows/ci.yml（示意）
jobs:
  unit:
    strategy:
      matrix:
        os: [ubuntu-latest, windows-latest, macos-latest]
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version: "1.22" }
      - run: go vet ./...
      - run: go test -race ./...
      - run: go build ./...

  interop:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version: "1.22" }
      - uses: actions/setup-python@v5
        with: { python-version: "3.10" }
      - run: pip install "zeroc-ice==3.7.10"
      - run: ./scripts/interop.sh   # 启动 Python 服务端并跑 Go 客户端
```

Windows 本地对应 `scripts/interop.ps1`；CI 用 bash 版本。

### B.5 协议常量速查

| 名称 | 值 |
|---|---|
| 消息头长度 | 14 |
| Request / Batch / Reply / Validate / Close | 0 / 1 / 2 / 3 / 4 |
| Reply Ok / UserException / ObjectNotExist / FacetNotExist / OperationNotExist | 0 / 1 / 2 / 3 / 4 |
| Reply UnknownLocal / UnknownUser / Unknown / InvalidData / Unauthorized | 5 / 6 / 7 / 8 / 9 |
| 操作模式 Normal / Idempotent | 0 / 2 |
| Proxy 模式 Twoway / Oneway / BatchOneway / Datagram / BatchDatagram | 0 / 1 / 2 / 3 / 4 |
| 压缩状态 不压缩 / 可接收压缩回复 / 已压缩 | 0 / 1 / 2 |
| Endpoint 类型 TCP / SSL / UDP | 1 / 2 / 3（实现前与 3.4 源码核对） |

### B.6 Ice 3.4 与 3.8 差异核对清单

实现 1.0 时必须逐条确认，不能把 3.8 行为带入：

| 项 | 3.4 | 3.8 | v1 处理 |
|---|---|---|---|
| 默认 encoding | 1.0 | 1.1 | 固定 1.0 |
| optional | 无 | 有 | 编译报错 |
| exception 编码 | 1.0 格式 | 始终 sliced 1.0/1.1 | 只写 1.0 |
| class 编码 | 1.0 实例 ID | 1.1 内联/间接表 | 只写 1.0 |
| proxy 字段 | 无版本 | 含协议/编码版本 | 只写 1.0 |
| compact type ID | 无 | 有 | 编译报错 |
| reply status 9 | 无 | 有 | 容错映射 |
| WS/WSS | 无 | 有 | v1 不解析 |
| 内建操作 | ice_ping/isA/id/ids/invoke | 同左 | 全支持 |

### B.7 开发完成判据（每里程碑通用）

每个里程碑合并前必须满足：

1. 新增/修改文件都有测试；测试失败必须先修复再合并。
2. `go vet ./...`、`go test -race ./...` 通过。
3. 涉及线协议的改动，必须有 golden 字节或互操作测试证据。
4. 涉及生成器的改动，必须更新 `testdata/golden/codegen` 快照。
5. `docs/design.md` 与实现不一致时，以文档为设计基线，同步修订。

