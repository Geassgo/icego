/*
--------------------------------
@Create 2026/12/02 15:54
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 15:54
@Description 使用 slice2go 生成代码调用 Ice Greeter 服务
--------------------------------
本示例演示 IceGo 的常规使用流程：创建 Communicator、注册生成类型、
解析 Proxy、执行 ice_ping，以及调用 twoway 和 oneway 操作。

运行前需要可访问的 Ice 服务端。与仓库互操作服务端一起使用时：

	go run ./examples/quickstart -proxy "greeter:tcp -h 127.0.0.1 -p 10000"
*/

package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/Geassgo/icego/examples/quickstart/demo"
	"github.com/Geassgo/icego/ice"
)

//go:generate go run ../../cmd/slice2go --out demo --package demo --header-time "2026/12/02 15:54" Greeter.ice

// main 是快速开始示例入口，任何错误都会记录并终止进程。
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run 初始化客户端并依次执行 ping、greet、add 和 oneway notify。
//
// 命令行参数：
//   - -proxy：服务端 Proxy 字符串，默认 greeter:tcp -h 127.0.0.1 -p 10000；
//   - -name：传给 greet 的名字，默认 world。
//
// 返回值：初始化、连接、编码或远程调用失败时返回带操作信息的错误。
// 正常完成时会向标准输出打印各操作结果。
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

	// 注册生成包中的 class 和用户异常元数据。
	demo.RegisterTypes(comm)

	base, err := comm.StringToProxy(*proxyText)
	if err != nil {
		return fmt.Errorf("parse proxy: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := base.IcePing(ctx); err != nil {
		return fmt.Errorf("ice_ping: %w", err)
	}

	greeter := demo.NewGreeterPrx(base)
	greeting, err := greeter.Greet(ctx, *name)
	if err != nil {
		return fmt.Errorf("greet: %w", err)
	}
	sum, err := greeter.Add(ctx, 20, 22)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}

	// Proxy 派生不会改变 base；Notify 使用 oneway 模式发送。
	oneway := demo.NewGreeterPrx(base.IceOneway())
	if err := oneway.Notify(ctx, "hello from IceGo"); err != nil {
		return fmt.Errorf("notify: %w", err)
	}

	fmt.Printf("ping: ok\ngreet: %s\nadd(20, 22): %d\noneway notify: sent\n", greeting, sum)
	return nil
}
