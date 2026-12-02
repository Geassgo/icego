# IceGo

**简体中文** | [English](README.en.md)

IceGo 是 [ZeroC Ice](https://zeroc.com/ice) 的纯 Go 客户端实现，包含：

- `slice2go`：把 Slice 3.4 定义编译为 Go 类型和类型化客户端代理；
- `ice`：Go 运行时，负责 Ice Protocol 1.0、Ice Encoding 1.0、连接、调用和异常解码。

项目用于让 Go 服务调用已有 Ice 服务，**当前不包含 Go 服务端实现**。运行时不依赖 CGO。

> 当前为 `v0.1.0` 预览阶段。已通过单元测试、编码 golden 向量和 Ice 3.8.3 真实对端互操作测试；Ice 3.4/3.7 实机验证尚未完成，不应理解为完整的官方 Ice 替代品。

## 功能概览

| 能力 | 当前状态 |
|---|---|
| Slice 基础类型、enum、struct、sequence、dictionary | 支持 |
| interface 类型化 Proxy、oneway、idempotent | 支持 |
| class 对象图、继承、共享引用 | 支持 |
| 单层与多级用户异常 | 支持 |
| TCP、连接复用、并发调用 | 支持 |
| TLS、bzip2 压缩、调用/连接超时 | 支持 |
| batch oneway | 支持 |
| Ice Encoding 1.1 | 不支持 |
| UDP、Locator、Glacier2 | 不支持 |
| ObjectAdapter 与 Go 服务端 | 不支持 |

完整边界见[运行时与兼容性](docs/runtime.md)。

## 快速开始

### 1. 环境与获取

需要 Go 1.22 或更高版本。

```bash
git clone https://github.com/Geassgo/icego.git
cd icego
go test ./...
```

在自己的项目中使用已发布版本：

```bash
go get github.com/Geassgo/icego@latest
go install github.com/Geassgo/icego/cmd/slice2go@latest
```

### 2. 编写 Slice

保存为 `Greeter.ice`：

```ice
module Demo
{
    interface Greeter
    {
        string greet(string name);
    };
};
```

### 3. 生成 Go 代码

```bash
slice2go --out gen --package demo Greeter.ice
```

在仓库内也可以不安装命令，直接运行：

```bash
go run ./cmd/slice2go --out gen --package demo Greeter.ice
```

### 4. 调用 Ice 服务

```go
package main

import (
    "context"
    "fmt"
    "log"
    "time"

    "github.com/Geassgo/icego/ice"
    demo "your/module/gen"
)

func main() {
    comm, err := ice.NewCommunicator()
    if err != nil {
        log.Fatal(err)
    }
    defer comm.Destroy()

    demo.RegisterTypes(comm)

    base, err := comm.StringToProxy("greeter:tcp -h 127.0.0.1 -p 10000")
    if err != nil {
        log.Fatal(err)
    }
    greeter := demo.NewGreeterPrx(base)

    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    message, err := greeter.Greet(ctx, "world")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(message)
}
```

把 `your/module/gen` 替换为实际生成包路径。更完整的步骤见[入门指南](docs/getting-started.md)。

## 示例

仓库提供可编译的 Go 示例：

```bash
# 无需服务端：编码和解码 Ice 1.0 数据
go run ./examples/encoding

# 类型化客户端：需要可访问的 Ice 服务端
go run ./examples/quickstart

# 不使用生成代码，手动编码参数并动态调用
go run ./examples/generic-invoke
```

示例的服务端准备、参数、预期输出和代码讲解见[示例文档](examples/README.md)。

## 文档

- [快速入门](docs/getting-started.md)
- [slice2go 与类型映射](docs/slice2go.md)
- [运行时配置与兼容性](docs/runtime.md)
- [Go 示例讲解](examples/README.md)
- [设计与实施细节](docs/design.md)（目前仅中文）

## 项目结构

```text
cmd/slice2go/      Slice 编译器入口
internal/slice/    预处理、词法、语法、语义分析与 IR
internal/gen/      Go 代码生成
ice/               公开 Go 运行时
examples/          可编译的 Go 使用案例
docs/              入门、CLI、运行时和设计文档
testdata/          测试 Slice、golden 数据与互操作服务端
```

## 开发与验证

```bash
gofmt -l .
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...   # Linux/macOS；PowerShell 使用 $env:CGO_ENABLED="0"
```

Windows 的 `go test -race` 需要 CGO 和 C 编译器；这只是测试工具要求，IceGo 运行库本身不需要 CGO。
