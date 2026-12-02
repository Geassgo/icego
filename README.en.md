# IceGo

[简体中文](README.md) | **English**

IceGo is a pure Go client implementation of [ZeroC Ice](https://zeroc.com/ice). It provides:

- `slice2go`: compiles Slice 3.4 definitions into Go types and typed client proxies;
- `ice`: the Go runtime for Ice Protocol 1.0, Ice Encoding 1.0, connections, invocations, and exception decoding.

IceGo lets Go programs call existing Ice services. **It does not currently implement Go servers.** The runtime has no CGO dependency.

> IceGo is at the `v0.1.0` preview stage. Unit tests, encoding golden vectors, and interoperability tests against a real Ice 3.8.3 peer pass. Ice 3.4/3.7 have not yet been verified with real peers; IceGo is not a complete replacement for the official Ice runtimes.

## Feature overview

| Capability | Status |
|---|---|
| Slice primitives, enums, structs, sequences, dictionaries | Supported |
| Typed interface proxies, oneway, idempotent operations | Supported |
| Class object graphs, inheritance, shared references | Supported |
| Single-level and multi-level user exceptions | Supported |
| TCP, connection reuse, concurrent invocations | Supported |
| TLS, bzip2 compression, invocation/connect timeouts | Supported |
| Batch oneway | Supported |
| Ice Encoding 1.1 | Not supported |
| UDP, Locator, Glacier2 | Not supported |
| ObjectAdapter and Go servers | Not supported |

See [Runtime and compatibility](docs/runtime.en.md) for exact boundaries.

## Quick start

### 1. Requirements and source

Go 1.22 or later is required.

```bash
git clone https://github.com/Geassgo/icego.git
cd icego
go test ./...
```

To use a published release from your own project:

```bash
go get github.com/Geassgo/icego@latest
go install github.com/Geassgo/icego/cmd/slice2go@latest
```

### 2. Write Slice

Save as `Greeter.ice`:

```ice
module Demo
{
    interface Greeter
    {
        string greet(string name);
    };
};
```

### 3. Generate Go code

```bash
slice2go --out gen --package demo Greeter.ice
```

From a repository checkout, you can run the compiler without installing it:

```bash
go run ./cmd/slice2go --out gen --package demo Greeter.ice
```

### 4. Call an Ice service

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

Replace `your/module/gen` with the actual generated package import path. See the [Getting started guide](docs/getting-started.en.md) for details.

## Examples

The repository contains compilable Go examples:

```bash
# No server required: encode and decode Ice 1.0 data
go run ./examples/encoding

# Typed client: requires a reachable Ice server
go run ./examples/quickstart

# Dynamic invocation with manually encoded parameters
go run ./examples/generic-invoke
```

See the [example guide](examples/README.en.md) for server setup, options, expected output, and code walkthroughs.

## Documentation

- [Getting started](docs/getting-started.en.md)
- [slice2go and type mapping](docs/slice2go.en.md)
- [Runtime configuration and compatibility](docs/runtime.en.md)
- [Go example guide](examples/README.en.md)
- [Design and implementation details](docs/design.md) (currently Chinese only)

## Project layout

```text
cmd/slice2go/      Slice compiler entry point
internal/slice/    Preprocessor, lexer, parser, semantic analysis, and IR
internal/gen/      Go code generator
ice/               Public Go runtime
examples/          Compilable Go examples
docs/              Guides, CLI, runtime, and design documentation
testdata/          Test Slice files, golden data, and interop server
```

## Development and verification

```bash
gofmt -l .
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...   # Linux/macOS; PowerShell: $env:CGO_ENABLED="0"
```

`go test -race` on Windows requires CGO and a C compiler. This is a test-tool requirement; the IceGo runtime itself does not require CGO.
