# slice2go 与类型映射

**简体中文** | [English](slice2go.en.md)

`slice2go` 将 Slice 3.4 文件编译为使用 Ice Encoding 1.0 的 Go 源码。生成器只生成客户端类型和 Proxy，不生成服务端 skeleton。

## 命令行

```text
slice2go [flags] <file.ice> [<file2.ice> ...]
```

| 参数 | 默认值 | 说明 |
|---|---|---|
| `--out DIR` | `.` | 输出目录，不存在时创建 |
| `--package NAME` | module 名小写 | 生成文件的 Go 包名 |
| `--ice VERSION` | `3.4` | Slice 语法版本；当前只接受 3.4 |
| `--encoding VERSION` | `1.0` | 线上编码；当前只接受 1.0 |
| `--runtime-import PATH` | `github.com/Geassgo/icego/ice` | 生成代码导入的运行时路径 |
| `--header-time TIME` | 空 | 写入文件头 `@Create/@Version`；留空有利于可重复构建 |
| `--strict` | `false` | 把 warning 也视为编译失败 |
| `--version` | — | 打印编译器版本 |
| `-I DIR` | — | 添加 `#include` 搜索目录，可重复 |

退出码：`0` 成功，`1` 编译错误或 strict 警告，`2` 命令行用法错误。

## 基本用法

```bash
# 单个文件
slice2go --out gen --package demo Greeter.ice

# 多个输入文件
slice2go --out gen --package demo Greeter.ice Types.ice

# 搜索 include 目录
slice2go -I slice -I third_party/slice --out gen --package demo Greeter.ice
```

每个输入文件生成 `<小写文件名>_ice.go`。例如 `Greeter.ice` 生成 `greeter_ice.go`。

当前限制：一次生成只支持一个 Slice module。使用 `--strict` 时，`local class/interface` 等警告也会导致失败。

## 在仓库中运行

无需安装：

```bash
go run ./cmd/slice2go --out gen --package demo Greeter.ice
```

也可以在 Go 文件中添加生成指令：

```go
//go:generate go run ../../cmd/slice2go --out demo --package demo Greeter.ice
```

然后执行：

```bash
go generate ./examples/quickstart
```

路径相对于包含该指令的 Go 文件所在目录，应根据项目位置调整。

## 基础类型映射

| Slice | Go |
|---|---|
| `bool` | `bool` |
| `byte` | `byte` |
| `short` | `int16` |
| `int` | `int32` |
| `long` | `int64` |
| `float` | `float32` |
| `double` | `float64` |
| `string` | `string` |
| `Object` / `Object*` | `ice.Proxy` |

## 复合类型映射

| Slice | 生成形式 |
|---|---|
| `enum Color { Red, Green }` | `type Color int32`、`ColorRed`、`ColorGreen` 和 `String()` |
| `sequence<int> IntSeq` | `type IntSeq []int32` |
| 匿名 `sequence<T>` | `[]T` |
| `dictionary<string, int> StringIntMap` | `type StringIntMap map[string]int32` |
| 匿名 `dictionary<K, V>` | `map[K]V` |
| `struct Point { int x; int y; }` | `type Point struct { X int32; Y int32 }` |
| `exception GreetError { string reason; }` | 实现 `error` 和 `ice.UserException` 的 `GreetError` |
| `interface Greeter` | `GreeterPrx`、`NewGreeterPrx`、`CheckGreeterPrx` |
| 接口类型参数或 `Greeter*` | `ice.Proxy` |
| `class Node` | `Node` 接口、`NodeData` 实现和 `NewNode` |

字段和操作名会转为 Go 导出名称，例如 `greet` → `Greet`、`retryCount` → `RetryCount`。

## 操作返回值

| Slice 操作 | Go 方法返回 |
|---|---|
| `void op()` | `error` |
| `T op()` | `(T, error)` |
| `void op(out T value)` | `(T, error)` |
| `T op(out U value)` | `(*OpResult, error)` |
| 多个 out 参数 | `(*OpResult, error)` |

多输出时，`OpResult.Return` 保存 Slice 返回值，其他导出字段保存 out 参数。

`["oneway"]` 操作仍返回 `error`，但它只表示请求是否成功发送，不表示服务端已经处理。`idempotent` 操作会在请求中携带 `ice.ModeIdempotent`。

## class 与异常

- class 以 Go 接口表示，`XxxData` 是生成器提供的默认实现；继承通过匿名嵌入基类 Data 表达。
- 共享引用和循环对象图由运行时按 class 实例 ID 处理。
- 异常支持 `extends`，按 Ice 1.0 的 derived → base 逐层 slice 编解码。
- 调用生成包的 `RegisterTypes(comm)` 后，解码器才能构造已注册的 class 和用户异常。
- 未注册的 class 可按已知基类裁剪；未知用户异常会返回 `UnknownUserException`。

## 语法边界

当前支持常用 Slice 3.4 构造，包括 `abstract class`、`local class/interface` 的解析和 Proxy 类型后缀 `*`。需要注意：

- `abstract class` 目前按普通 class 生成，尚未禁止 Go 侧实例化；
- `local class/interface` 会产生警告，并按普通声明生成；
- optional、compact type ID 和 encoding 1.1 专属语法不属于当前支持范围；
- 完整官方 `Ice.ice` 尚未作为兼容目标验证，仓库测试使用其核心子集。

## 生成代码的使用约束

- 不要手改生成文件；修改 `.ice` 后重新生成。
- 生成代码与运行时应使用兼容版本。
- 对外发布生成代码时，保留 `.ice` 来源和生成命令，便于复查。
- 生成文件可以提交版本管理，这样使用者不必先安装 `slice2go` 即可构建。
