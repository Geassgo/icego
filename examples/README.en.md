# IceGo Go examples

[简体中文](README.md) | **English**

This directory contains three compilable examples covering offline encoding, a typed client, and dynamic invocation. Commands run from the repository root unless stated otherwise.

## Layout

```text
examples/
├── encoding/
│   └── main.go                 # Server-free encoding/decoding round trip
├── generic-invoke/
│   └── main.go                 # Dynamic invocation with manual encoding
└── quickstart/
    ├── Greeter.ice             # Example Slice contract
    ├── main.go                 # Typed client
    └── demo/
        └── greeter_ice.go      # Generated client committed with the example
```

## 1. Offline encoding and decoding

Source: [encoding/main.go](encoding/main.go)

```bash
go run ./examples/encoding
```

This example needs neither a network nor a server. It:

1. creates an `ice.Encoder` and starts an Encoding 1.0 encapsulation;
2. writes the string `IceGo`, integer `42`, and `sequence<int> [2,4,8]`;
3. ends the encapsulation to obtain the complete payload;
4. creates an `ice.Decoder` and reads values in the same order;
5. calls `EndEncapsulation` and checks for trailing bytes.

Expected output:

```text
encoding: 1.0
payload: 1d000000010005496365476f2a00000003020000000400000008000000
name: IceGo
answer: 42
numbers: [2 4 8]
```

This demonstrates how generated code uses the public encoding API: **writes must follow Slice parameter order, and reads must follow return-value and out-parameter order.**

## 2. Typed client quick start

Sources:

- [quickstart/Greeter.ice](quickstart/Greeter.ice)
- [quickstart/main.go](quickstart/main.go)
- [quickstart/demo/greeter_ice.go](quickstart/demo/greeter_ice.go)

Run:

```bash
go run ./examples/quickstart -proxy "greeter:tcp -h 127.0.0.1 -p 10000"
```

Options:

| Option | Default | Description |
|---|---|---|
| `-proxy` | `greeter:tcp -h 127.0.0.1 -p 10000` | Server object and endpoint |
| `-name` | `world` | String passed to `greet` |

With the Python server below, expected output is:

```text
ping: ok
greet: Hello, world!
add(20, 22): 42
oneway notify: sent
```

The server terminal also prints `notify: hello from IceGo`.

Code flow:

1. `NewCommunicator` configures connection and invocation timeouts;
2. `demo.RegisterTypes(comm)` registers generated class and user-exception metadata;
3. `StringToProxy` parses the object identity and endpoint;
4. `base.IcePing(ctx)` checks server reachability;
5. `demo.NewGreeterPrx(base)` creates the typed client;
6. `Greet` and `Add` perform regular twoway invocations;
7. `base.IceOneway()` derives a new proxy; `Notify` only confirms successful sending.

Regenerate after Slice changes:

```bash
go generate ./examples/quickstart
```

Or invoke the compiler directly:

```bash
go run ./cmd/slice2go --out examples/quickstart/demo --package demo --header-time "2026/12/02 15:54" examples/quickstart/Greeter.ice
```

The generated code is committed, so building and running the example does not require installing `slice2go` first.

## 3. Dynamic invocation without generated code

Source: [generic-invoke/main.go](generic-invoke/main.go)

```bash
go run ./examples/generic-invoke -proxy "greeter:tcp -h 127.0.0.1 -p 10000" -name world
```

Expected output:

```text
type: ::Demo::Greeter
greet: Hello, world!
```

This example imports no generated package:

- `proxy.IceID(ctx)` invokes the built-in `ice_id` operation;
- `proxy.Invoke` uses the original Slice operation name `greet`;
- the encoding callback writes the only in parameter with `WriteString`;
- the decoding callback reads the return value with `ReadString`;
- `ice.ModeNormal` denotes a regular, non-idempotent operation.

Dynamic invocation is flexible, but the compiler cannot check operation names or parameter types. Prefer typed clients in application code.

## Optional: start the companion Ice Python server

The quick start and dynamic invocation examples require a real Ice server. You can use your own service or the repository's interoperability server.

Prepare a Python environment with Ice 3.7/3.8:

```bash
python -m venv .venv
```

Activate it:

```powershell
# Windows PowerShell
.venv\Scripts\Activate.ps1
```

```bash
# Linux / macOS
source .venv/bin/activate
```

Install Ice, generate Python code, and start the server:

```bash
python -m pip install zeroc-ice
slice2py testdata/interop/slice/Demo.ice --output-dir testdata/interop/server_py
python testdata/interop/server_py/server.py
```

The default endpoint is `tcp -h 127.0.0.1 -p 10000`; set `ICE_INTEROP_ENDPOINT` to override it.

For Ice 3.4, use `testdata/interop/server_py/server34.py` instead. The Python server is only for verification and demonstration; IceGo itself does not require Python.

## Troubleshooting

| Symptom | What to check |
|---|---|
| Connection refused or timeout | Server process, host/port, and firewall |
| `ObjectNotExistException` | Proxy object name `greeter` and the server `Identity` |
| Operation not found | Matching `greet/add/notify` Slice operations on the server |
| Decode failure or unknown exception | Matching Slice definitions and a `RegisterTypes` call |
| Oneway succeeds without a business result | Oneway has no processing result; this is expected |

See [Runtime and compatibility](../docs/runtime.en.md) for configuration and [slice2go and type mapping](../docs/slice2go.en.md) for generation rules.
