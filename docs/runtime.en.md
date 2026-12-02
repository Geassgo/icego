# Runtime and compatibility

[简体中文](runtime.md) | **English**

The public runtime is `github.com/Geassgo/icego/ice`. It owns proxies, connections, Ice 1.0 encoding, exceptions, TLS, compression, and invocation lifecycles.

## Communicator lifecycle

```go
comm, err := ice.NewCommunicator(
    ice.WithProperty("Ice.ConnectTimeout", "3000"),
    ice.WithProperty("Ice.InvocationTimeout", "5000"),
)
if err != nil {
    // Handle initialization failure.
}
defer comm.Destroy()
```

- Reuse a small number of communicators rather than creating one per call.
- Connections to the same endpoint are reused, and concurrent dialing is serialized.
- Call `Destroy` during shutdown to close cached connections.
- The runtime is pure Go; neither building nor running it requires CGO.

Command-line properties are also supported:

```go
comm, err := ice.NewCommunicatorFromArgs(os.Args[1:])
```

Use `--Ice.Key=Value` and `--Ice.Config=file`. Config files contain `key=value` lines; blank lines and `#` comments are ignored.

## Proxies

Direct proxy examples:

```text
greeter:tcp -h 127.0.0.1 -p 10000
demo/greeter -f facet:tcp -h 127.0.0.1 -p 10000
greeter:ssl -h service.example.com -p 40605
```

Endpoints support `-h` for host, `-p` for port, `-t` for timeout in milliseconds, and `-z` for compression. `Ice.Default.*` supplies omitted host, port, and protocol values.

```go
base, err := comm.StringToProxy("greeter:tcp -h 127.0.0.1 -p 10000")
```

A proxy is immutable. Derived options leave the original value unchanged:

```go
oneway := base.IceOneway()
batch := base.IceBatchOneway()
shortTimeout := base.IceTimeoutWith(500 * time.Millisecond)
compressed := base.IceCompressWith(true)
```

An indirect proxy such as `greeter@AdapterId` can be parsed, but IceGo currently has no Locator and cannot resolve it for remote invocation.

## Built-in and dynamic operations

A generic proxy provides:

- `IcePing`: check object reachability;
- `IceIsA`: check a type ID;
- `IceID` / `IceIDs`: inspect object types;
- `IceInvoke`: Blobject-style invocation using raw encapsulations;
- `Invoke`: manually encode parameters and decode results with callbacks.

`Invoke` is useful for debugging, bridging, or avoiding generated code. Prefer typed proxies for regular application code.

## Main properties

Duration properties use milliseconds:

| Property | Default | Purpose |
|---|---|---|
| `Ice.Default.Host` | `localhost` | Default endpoint host |
| `Ice.Default.Port` | `10000` | Default endpoint port |
| `Ice.Default.Protocol` | `tcp` | Default endpoint protocol |
| `Ice.MessageSizeMax` | `1024` KB | Maximum message body size |
| `Ice.ConnectTimeout` | `10000` ms | Connection timeout |
| `Ice.InvocationTimeout` | `0` | Invocation timeout; 0 disables the additional limit |
| `Ice.IdleTimeout` | `60000` ms | Idle connection close delay when no requests are pending |
| `Ice.Compress` | `false` | Global request compression preference |
| `Ice.Compress.Threshold` | `1000` bytes | Minimum size before compression |
| `Ice.Trace.Network` | `0` | Network trace level |
| `Ice.Trace.Protocol` | `0` | Protocol trace level |
| `IceSSL.CAs` | empty | CA PEM file |
| `IceSSL.CertFile` | empty | Client certificate PEM |
| `IceSSL.KeyFile` | empty | Client private-key PEM |
| `IceSSL.VerifyPeer` | `2` | Peer certificate verification mode |
| `IceSSL.CheckCertName` | `true` | Hostname verification |

Even with properties configured, use a `context.Context` deadline for individual calls so cancellation remains explicit and manageable.

## TLS

Use an `ssl` endpoint and provide a CA or client credentials as required by the deployment:

```go
comm, err := ice.NewCommunicator(
    ice.WithProperty("IceSSL.CAs", "ca.pem"),
    ice.WithProperty("IceSSL.CertFile", "client-cert.pem"),
    ice.WithProperty("IceSSL.KeyFile", "client-key.pem"),
)
if err != nil {
    // Handle initialization failure.
}
defer comm.Destroy()

p, err := comm.StringToProxy("greeter:ssl -h service.example.com -p 40605")
```

Only standard PEM is supported. Ice-specific certificate containers and password-protected private keys are not supported. Do not disable certificate or hostname verification in production to work around configuration problems.

## Compression

Enable compression globally, with endpoint `-z`, or on a derived proxy:

```go
p2 := p.IceCompressWith(true)
```

Messages at or above `Ice.Compress.Threshold` use bzip2. The runtime also accepts compressed replies from Ice peers.

## Batch oneway

```go
batch := p.IceBatchOneway()
if err := batch.IcePing(ctx); err != nil {
    // Handle queueing failure.
}
if err := batch.IcePing(ctx); err != nil {
    // Handle queueing failure.
}
if err := batch.IceFlushBatchRequests(ctx); err != nil {
    // Handle send failure.
}
```

Batch oneway combines requests for sending. Success means data was written to the connection; it does not include server processing results.

## Concurrency and errors

- Communicators and proxies support concurrent invocations. Do not share or mutate an invocation's `Encoder` or `Decoder`.
- Context cancellation affects only the associated invocation.
- Network, timeout, and object-not-exist failures use concrete Ice exception types and can be inspected with `errors.As`.
- Registered user exceptions decode into generated types; unknown exceptions produce `UnknownUserException`.
- String, collection, and message-size limits restrict memory allocation from malicious input.

## Compatibility and verification

| Peer/capability | Status |
|---|---|
| Ice Protocol 1.0 / Encoding 1.0 | Implemented and tested |
| Ice 3.8.3 | Passed interoperability tests against a real Python server |
| Ice 3.4 | Primary compatibility target; real-peer verification is not complete |
| Ice 3.5–3.7 | Encoding-1.0 design target; real-peer verification is not complete |
| Ice Encoding 1.1 | Not supported |
| TCP / TLS | Supported |
| UDP / datagram / batch datagram | Not supported |
| Locator / Glacier2 | Not supported |
| Go server / ObjectAdapter | Not supported |
| Optional and compact type IDs | Outside the current version |

Verification includes `go vet ./...`, the full unit test suite, encoding golden vectors, CGO-free builds, and Ice 3.8.3 interoperability for basic calls, oneway, dynamic invocation, classes, exceptions, and returned proxies.

The Ice 3.4/3.7 real-peer matrix, Windows race detection, and long-running fuzzing are not complete. Treat this release as a preview, not a complete official Ice replacement.
