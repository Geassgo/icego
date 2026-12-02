# 快速入门

**简体中文** | [English](getting-started.en.md)

本文从一个 Slice 接口开始，完成代码生成、客户端初始化和第一次远程调用。示例命令默认在仓库根目录执行。

## 1. 准备环境

- Go 1.22 或更高版本；
- 一个可访问的 Ice 服务端；
- 服务端与客户端使用兼容的 Slice 定义，线上编码使用 Ice Encoding 1.0。

获取并检查源码：

```bash
git clone https://github.com/Geassgo/icego.git
cd icego
go test ./...
```

安装编译器：

```bash
go install github.com/Geassgo/icego/cmd/slice2go@latest
slice2go --version
```

不安装也可以在仓库中使用 `go run ./cmd/slice2go` 替代后续 `slice2go` 命令。

## 2. 定义接口

创建 `Greeter.ice`：

```ice
module Demo
{
    interface Greeter
    {
        string greet(string name);
        int add(int a, int b);
    };
};
```

操作名、参数顺序和类型必须与服务端一致。interface 的 Proxy 类型也可以写成 `Greeter*`，当前生成器会将其作为 `ice.Proxy` 处理。

## 3. 生成代码

```bash
slice2go --out gen --package demo Greeter.ice
```

结果为 `gen/greeter_ice.go`，主要包含：

- `GreeterPrx`：类型化客户端代理；
- `NewGreeterPrx`：把通用 `ice.Proxy` 包装成类型化代理；
- `Greet`、`Add`：与 Slice 操作对应的 Go 方法；
- `RegisterTypes`：注册当前 Slice 文件中的用户异常和 class 元数据。

生成代码只依赖公开运行时 `github.com/Geassgo/icego/ice`，不依赖 `internal` 包。通常应把 `.ice` 和生成代码一起纳入版本管理，并在 Slice 变化后重新生成。

## 4. 编写客户端

在自己的模块中导入生成包。下面假设导入路径为 `example.com/helloworld/gen`：

```go
package main

import (
    "context"
    "fmt"
    "log"
    "time"

    "github.com/Geassgo/icego/ice"
    demo "example.com/helloworld/gen"
)

func main() {
    comm, err := ice.NewCommunicator(
        ice.WithProperty("Ice.ConnectTimeout", "3000"),
        ice.WithProperty("Ice.InvocationTimeout", "5000"),
    )
    if err != nil {
        log.Fatal(err)
    }
    defer comm.Destroy()

    demo.RegisterTypes(comm)

    base, err := comm.StringToProxy("greeter:tcp -h 127.0.0.1 -p 10000")
    if err != nil {
        log.Fatal(err)
    }

    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    if err := base.IcePing(ctx); err != nil {
        log.Fatal(err)
    }

    greeter := demo.NewGreeterPrx(base)
    message, err := greeter.Greet(ctx, "world")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(message)
}
```

关键顺序：

1. 创建并最后销毁 `Communicator`；
2. 在调用前执行生成包的 `RegisterTypes`；
3. 用 `StringToProxy` 解析对象标识和 endpoint；
4. 创建带取消或截止时间的 `context.Context`；
5. 使用生成的方法调用远程操作。

## 5. 运行

如果服务端对象名为 `greeter`，监听 `127.0.0.1:10000`：

```bash
go run . -proxy "greeter:tcp -h 127.0.0.1 -p 10000"
```

上面的 `-proxy` 参数只适用于仓库的完整示例；自己复制的最小代码需要自行加入命令行参数，或直接修改 Proxy 字符串。

仓库内可直接构建的完整版本：

```bash
go run ./examples/quickstart -proxy "greeter:tcp -h 127.0.0.1 -p 10000"
```

没有服务端时，先运行不依赖网络的案例：

```bash
go run ./examples/encoding
```

服务端准备方式和预期输出见[示例文档](../examples/README.md)。

## 6. 错误与生命周期

- 每次调用都应检查 `error`；网络错误、超时和 Ice 异常会通过返回值报告。
- `context.Context` 用于取消和截止时间；也可使用 `Ice.InvocationTimeout` 或 `Proxy.IceTimeoutWith`。
- 用户异常注册后会解码为生成的 Go 类型，可用 `errors.As` 匹配。
- `Proxy` 是不可变值，`IceOneway`、`IceTimeoutWith` 等方法返回新值。
- `Communicator` 可复用于多个 Proxy 和并发调用，退出前调用 `Destroy`。

## 下一步

- [slice2go 参数与类型映射](slice2go.md)
- [运行时配置、TLS 和兼容性](runtime.md)
- [完整 Go 示例](../examples/README.md)
