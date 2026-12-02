/*
--------------------------------
@Create 2026/12/02 15:54
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 15:54
@Description 不依赖生成代码的 Ice 动态调用示例
--------------------------------
本示例直接使用 ice.Proxy、Encoder 和 Decoder 调用 greet，并通过
IceID 读取对端类型。它展示类型化 Proxy 底层的调用方式，适合调试、
桥接和无法提前生成代码的场景。

与仓库互操作服务端一起使用时：

	go run ./examples/generic-invoke -proxy "greeter:tcp -h 127.0.0.1 -p 10000"
*/

package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/Geassgo/icego/ice"
)

// main 是动态调用示例入口，任何错误都会记录并终止进程。
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run 手动编码 greet 的 string 参数，并解码 string 返回值。
//
// 命令行参数：
//   - -proxy：服务端 Proxy 字符串；
//   - -name：问候对象名字，默认 world。
//
// 返回值：Proxy 解析、网络调用或参数编解码失败时返回错误。
// 成功时打印服务端最派生类型 ID 和 greet 返回值。
func run() error {
	proxyText := flag.String(
		"proxy",
		"greeter:tcp -h 127.0.0.1 -p 10000",
		"Ice 服务端 Proxy 字符串",
	)
	name := flag.String("name", "world", "传给 greet 的名字")
	flag.Parse()

	comm, err := ice.NewCommunicator(
		ice.WithProperty("Ice.ConnectTimeout", "3000"),
		ice.WithProperty("Ice.InvocationTimeout", "5000"),
	)
	if err != nil {
		return fmt.Errorf("create communicator: %w", err)
	}
	defer func() { _ = comm.Destroy() }()

	proxy, err := comm.StringToProxy(*proxyText)
	if err != nil {
		return fmt.Errorf("parse proxy: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	typeID, err := proxy.IceID(ctx)
	if err != nil {
		return fmt.Errorf("ice_id: %w", err)
	}

	var greeting string
	err = proxy.Invoke(
		ctx,
		"greet",
		ice.ModeNormal,
		func(e *ice.Encoder) error {
			// in 参数必须严格按照 Slice 声明顺序写入。
			return e.WriteString(*name)
		},
		func(d *ice.Decoder) error {
			// 非 void 返回值先于 out 参数读取。
			var decodeErr error
			greeting, decodeErr = d.ReadString()
			return decodeErr
		},
	)
	if err != nil {
		return fmt.Errorf("greet: %w", err)
	}

	fmt.Printf("type: %s\ngreet: %s\n", typeID, greeting)
	return nil
}
