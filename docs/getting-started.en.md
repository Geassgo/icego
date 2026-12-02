# Getting started

[简体中文](getting-started.md) | **English**

This guide starts with a Slice interface and walks through code generation, client initialization, and the first remote invocation. Commands run from the repository root unless stated otherwise.

## 1. Prerequisites

- Go 1.22 or later;
- a reachable Ice server;
- matching Slice definitions on both peers, using Ice Encoding 1.0 on the wire.

Clone and verify the source:

```bash
git clone https://github.com/Geassgo/icego.git
cd icego
go test ./...
```

Install the compiler:

```bash
go install github.com/Geassgo/icego/cmd/slice2go@latest
slice2go --version
```

Inside a repository checkout, you can replace `slice2go` with `go run ./cmd/slice2go` instead of installing it.

## 2. Define an interface

Create `Greeter.ice`:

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

Operation names, parameter order, and types must match the server. An interface proxy type may also be written as `Greeter*`; the generator currently maps it to `ice.Proxy`.

## 3. Generate code

```bash
slice2go --out gen --package demo Greeter.ice
```

This creates `gen/greeter_ice.go`, including:

- `GreeterPrx`: the typed client proxy;
- `NewGreeterPrx`: wraps a generic `ice.Proxy`;
- `Greet` and `Add`: Go methods corresponding to Slice operations;
- `RegisterTypes`: registers user exceptions and class metadata declared in the Slice file.

Generated code imports only the public runtime `github.com/Geassgo/icego/ice`, never an `internal` package. Normally, commit both the `.ice` source and generated code, then regenerate after Slice changes.

## 4. Write the client

This example assumes that the generated package import path is `example.com/helloworld/gen`:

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

The important sequence is:

1. create a `Communicator` and destroy it on exit;
2. call the generated package's `RegisterTypes` before invocations;
3. parse the object identity and endpoint with `StringToProxy`;
4. create a `context.Context` with cancellation or a deadline;
5. invoke remote operations through generated methods.

## 5. Run

For a server object named `greeter` listening on `127.0.0.1:10000`:

```bash
go run . -proxy "greeter:tcp -h 127.0.0.1 -p 10000"
```

The `-proxy` option belongs to the complete repository example. If you copy the minimal code above, add your own flag handling or edit the proxy string directly.

The complete, compilable repository version is:

```bash
go run ./examples/quickstart -proxy "greeter:tcp -h 127.0.0.1 -p 10000"
```

Without a server, start with the offline example:

```bash
go run ./examples/encoding
```

See the [example guide](../examples/README.en.md) for server setup and expected output.

## 6. Errors and lifecycle

- Check every returned `error`; network failures, timeouts, and Ice exceptions are reported there.
- Use `context.Context` for cancellation and deadlines. `Ice.InvocationTimeout` and `Proxy.IceTimeoutWith` are also available.
- Registered user exceptions decode into generated Go types and can be matched with `errors.As`.
- A `Proxy` is immutable: methods such as `IceOneway` and `IceTimeoutWith` return a new value.
- Reuse a `Communicator` across proxies and concurrent calls, then call `Destroy` during shutdown.

## Next steps

- [slice2go options and type mapping](slice2go.en.md)
- [Runtime configuration, TLS, and compatibility](runtime.en.md)
- [Complete Go examples](../examples/README.en.md)
