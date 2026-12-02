# slice2go and type mapping

[简体中文](slice2go.md) | **English**

`slice2go` compiles Slice 3.4 files into Go source using Ice Encoding 1.0. It generates client-side types and proxies, not server skeletons.

## Command line

```text
slice2go [flags] <file.ice> [<file2.ice> ...]
```

| Option | Default | Description |
|---|---|---|
| `--out DIR` | `.` | Output directory; created when necessary |
| `--package NAME` | lowercase module name | Go package name |
| `--ice VERSION` | `3.4` | Slice language version; only 3.4 is accepted |
| `--encoding VERSION` | `1.0` | Wire encoding; only 1.0 is accepted |
| `--runtime-import PATH` | `github.com/Geassgo/icego/ice` | Runtime import path in generated code |
| `--header-time TIME` | empty | Writes `@Create/@Version` header time; empty supports reproducible builds |
| `--strict` | `false` | Treat warnings as compilation failures |
| `--version` | — | Print compiler version |
| `-I DIR` | — | Add an `#include` search directory; repeatable |

Exit codes: `0` for success, `1` for compilation errors or strict warnings, and `2` for command-line usage errors.

## Basic usage

```bash
# One input file
slice2go --out gen --package demo Greeter.ice

# Multiple input files
slice2go --out gen --package demo Greeter.ice Types.ice

# Include search paths
slice2go -I slice -I third_party/slice --out gen --package demo Greeter.ice
```

Each input produces `<lowercase-base-name>_ice.go`; for example, `Greeter.ice` produces `greeter_ice.go`.

Current limitations: generation supports one Slice module at a time. With `--strict`, warnings such as `local class/interface` also fail the build.

## Run from a repository checkout

No installation is needed:

```bash
go run ./cmd/slice2go --out gen --package demo Greeter.ice
```

You can also add a generation directive to a Go file:

```go
//go:generate go run ../../cmd/slice2go --out demo --package demo Greeter.ice
```

Then run:

```bash
go generate ./examples/quickstart
```

Paths are relative to the directory containing the Go file with the directive; adjust them for your project layout.

## Primitive type mapping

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

## Composite type mapping

| Slice | Generated Go |
|---|---|
| `enum Color { Red, Green }` | `type Color int32`, `ColorRed`, `ColorGreen`, and `String()` |
| `sequence<int> IntSeq` | `type IntSeq []int32` |
| Anonymous `sequence<T>` | `[]T` |
| `dictionary<string, int> StringIntMap` | `type StringIntMap map[string]int32` |
| Anonymous `dictionary<K, V>` | `map[K]V` |
| `struct Point { int x; int y; }` | `type Point struct { X int32; Y int32 }` |
| `exception GreetError { string reason; }` | `GreetError`, implementing `error` and `ice.UserException` |
| `interface Greeter` | `GreeterPrx`, `NewGreeterPrx`, `CheckGreeterPrx` |
| Interface parameter or `Greeter*` | `ice.Proxy` |
| `class Node` | `Node` interface, `NodeData` implementation, and `NewNode` |

Fields and operation names become exported Go names: `greet` → `Greet`, `retryCount` → `RetryCount`.

## Operation results

| Slice operation | Go method result |
|---|---|
| `void op()` | `error` |
| `T op()` | `(T, error)` |
| `void op(out T value)` | `(T, error)` |
| `T op(out U value)` | `(*OpResult, error)` |
| Multiple out parameters | `(*OpResult, error)` |

For multiple outputs, `OpResult.Return` contains the Slice return value and the other exported fields contain out parameters.

A `["oneway"]` operation still returns `error`, but success only means that the request was sent, not that the server processed it. An `idempotent` operation sends `ice.ModeIdempotent` in the request.

## Classes and exceptions

- A Slice class maps to a Go interface; `XxxData` is the generated default implementation. Inheritance uses anonymous embedding of the base Data type.
- The runtime handles shared and cyclic object graphs using class instance IDs.
- Exception inheritance is encoded as Ice 1.0 derived-to-base slices.
- Call `RegisterTypes(comm)` from the generated package so the decoder can instantiate registered classes and user exceptions.
- Unknown class slices can be reduced to a known base; an unknown user exception produces `UnknownUserException`.

## Language boundaries

Common Slice 3.4 constructs are supported, including parsing `abstract class`, `local class/interface`, and the proxy suffix `*`. Important qualifications:

- `abstract class` currently generates like a regular class and does not prevent Go-side instantiation;
- `local class/interface` produces a warning and is generated as a regular declaration;
- optional, compact type IDs, and encoding-1.1-only syntax are outside the current scope;
- the complete official `Ice.ice` has not been verified as a compatibility target; tests use a core subset.

## Working with generated code

- Do not edit generated files manually; change the `.ice` source and regenerate.
- Use generated code with a compatible runtime version.
- Keep the `.ice` source and generation command available for review and reproducibility.
- Generated code may be committed so users can build without first installing `slice2go`.
