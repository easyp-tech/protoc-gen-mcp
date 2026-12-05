# protoc-gen-mcp

<p align="center">
  <a href="https://github.com/easyp-tech/protoc-gen-mcp/actions/workflows/tests.yml"><img alt="CI" src="https://github.com/easyp-tech/protoc-gen-mcp/actions/workflows/tests.yml/badge.svg"></a>
  <a href="https://coveralls.io/github/easyp-tech/protoc-gen-mcp?branch=master"><img alt="Coverage Status" src="https://coveralls.io/repos/github/easyp-tech/protoc-gen-mcp/badge.svg?branch=master"></a>
  <a href="https://pkg.go.dev/github.com/easyp-tech/protoc-gen-mcp"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/easyp-tech/protoc-gen-mcp.svg"></a>
  <a href="https://github.com/easyp-tech/protoc-gen-mcp/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/easyp-tech/protoc-gen-mcp?sort=semver"></a>
  <a href="https://github.com/easyp-tech/protoc-gen-mcp/blob/master/LICENSE"><img alt="License" src="https://img.shields.io/github/license/easyp-tech/protoc-gen-mcp"></a>
  <a href="https://github.com/easyp-tech/protoc-gen-mcp/blob/master/go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/easyp-tech/protoc-gen-mcp?logo=go&logoColor=white"></a>
</p>


`protoc-gen-mcp` generates Go, Python, Kotlin, Java, TypeScript and Swift MCP
bindings from protobuf definitions — covering **tools**, **prompts**, and
**resources**. Protobuf is the source of truth: RPCs become tools, annotated
messages become prompts and resources, and the generated code validates
ProtoJSON payloads against generated JSON Schema before calling your typed
handlers. JavaScript projects consume the compiled TypeScript output.

## Why protoc-gen-mcp?

### One `.proto` Contract, Every Package Manager and Consumer

MCP consumers expect servers packaged in their native ecosystem, and backend
teams run different stacks. Define your tools, prompts, resources, OAuth scopes,
and MCP Apps UI **once** in `.proto`, then generate idiomatic servers for every
distribution target with byte-identical tool names, JSON Schemas, ProtoJSON wire
semantics, URI templates, and OAuth 2.1 `401`/`403 insufficient_scope` behavior:

| Consumer / Ecosystem | Target | Native SDK & Transport | Typical Distribution |
|---|---|---|---|
| CLI, DevOps, Kubernetes, single binary | **Go** | `modelcontextprotocol/go-sdk` (stdio + `net/http`) | `go install`, Homebrew, static Docker image |
| AI / Data tooling, local Python agents | **Python** | `mcp` (`dataclass` or `protobuf`) + ASGI (`uvicorn`) | `uvx` / `pip` (`pyproject.toml` wheel) |
| Web, Desktop IDEs, Node workflows | **TypeScript / JS** | `@modelcontextprotocol/sdk` + Protobuf-ES (`node:http` / Express) | `npx` / `npm` (`package.json` ESM) |
| Enterprise JVM services | **Java & Kotlin** | `io.modelcontextprotocol.sdk:mcp` (Servlet 6) / `kotlin-sdk` (Ktor) | Maven / Gradle JAR |
| Native macOS / iOS apps and daemons | **Swift 6.2** | `modelcontextprotocol/swift-sdk` (Hummingbird / Vapor / NIO) | Swift Package Manager (`Package.swift`) |

### One Source of Truth Across gRPC, REST/OpenAPI, and MCP

If your APIs already live in Protobuf alongside `protoc-gen-go-grpc`,
`grpc-gateway`, or `protoc-gen-openapiv2`, you do not need a parallel hand-written
Zod or JSON Schema layer just to expose MCP tools. Contract evolution stays in
one `.proto` review and lint cycle.

### Measured AI-Agent Build and Evolution Economics

Controlled comparison of building identical MCP servers with an AI coding agent
using **`protoc-gen-mcp v1.1.0`** (`+ protoc-gen-mcp-skill`) relative to
**Native SDKs** (`modelcontextprotocol/go-sdk`, Python `mcp` + ASGI). Both sides
shared the same read-only in-memory business store and passed the exact same
external black-box MCP conformance suite:

| Scenario (`protoc-gen-mcp` vs Native SDK) | Uncached Input | Cached Input | Output Tokens | API Cost (`$`)* | Hand-Maintained LOC (Imperative Code) |
|---|---:|---:|---:|---:|---:|
| **S — 1 tool** (Go) | +126% | +74% | **-4%** | +70% | +2% (**-49%** Go) |
| **M — 6 tools + 4 resources + 2 prompts + MCP Apps + OAuth 2.1** (Go) | **-22%** | **-60%** | **-37%** | **-38%** | **-30%** (**-68%** Go) |
| **XL — 30 tools (5 services) + 6 resources + 4 prompts + WKT + `oneof` + OAuth roles** (Go) | **-38%** | +1% | **-29%** | **-28%** | **-6%** (**-52%** Go) |
| **Day-2 — Evolve `M` (+2 tools, `dryRun`, new scope) + ship 2nd Python (`pyproject.toml`) server** | **-9%** | +28% | **-39%** | **-17%** | **-45%** (**-62%** Py) |
| **Lifecycle (`M + Day-2`) — Build + evolve + 2nd language** | **-15%** | **-21%** | **-38%** | **-27%** | **-45%** (**-66%** Go + Py) |

*\*`API Cost ($)` uses the standard `1 : 0.05 : 5` frontier coding-model pricing weight ratio (uncached input : cached input read : output tokens), so percentage deltas are invariant across model tiers.*

Takeaways from the measurements:
- **1-tool scripts do not need codegen:** on `S`, `output_tokens` is already **4% lower**, and the **+70%** cost delta comes solely from loading the skill reference into input context (**+126%** uncached input) for a single trivial tool.
- **Plain `stdio` servers (without OAuth) get the same core savings once past ~5 tools:** in `XL`, **91%** of the native server is transport-agnostic JSON Schemas, DTOs, `oneof`/WKT validation, resources, and prompts — only **9%** is OAuth. Offloading those schemas and routers to codegen cuts expensive `output_tokens` by **29–39%** and total API dollar cost by **28–38%** (`M` and `XL`).
- **Multi-language and Day-2 evolution compounds the gap:** across building `M`, evolving the contract, and shipping a second Python (`pyproject.toml`) package (`M + Day-2`), `protoc-gen-mcp` cuts API dollar cost by **27%**, cuts `output_tokens` by **38%**, and shrinks hand-written Python code by **62%** (**-66%** combined Go + Python imperative code) — with every additional target (`npx`, Maven/Gradle, SwiftPM) reusing the same `.proto`.
- **Production OAuth parity out of the box when HTTP is enabled:** none of the native agent runs implemented real RS256 JWKS verification (stopping at fixture tokens), whereas every generated `New*MCPHTTPHandler` / `create_*_mcp_http_app` ships production RS256 JWKS verification by default.

## Supported MCP Primitives

| Primitive | Go | Python | Kotlin | Java | TypeScript | Swift |
|-----------|:--:|:------:|:------:|:----:|:----------:|:-----:|
| **Tools** | ✅ Full | ✅ Full | ✅ Full | ✅ Full | ✅ Full | ✅ Full |
| **Tool media (`ImageContent` / `AudioContent`)** | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Prompts** | ✅ Full | ✅ Full | ✅ Full | ✅ Full | ✅ Full | ✅ Full |
| **Resources** | ✅ Full | ✅ Full | ✅ Full | ✅ Full | ✅ Full | ✅ Full |
| **Protobuf server factory (`title`, `instructions`)** | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| **MCP Apps UI / CSP** | ✅ | ✅ | ✅¹ | ✅¹ | ✅ | ✅ |
| **Markdown, HTML, binary resources** | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| **OAuth/JWKS and tool scopes** | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |

Every target serves the same resources contract: ProtoJSON or raw text/blob
bodies, percent-decoded template parameters, annotations, icons and the MCP
Apps `_meta.ui` of a resource. Only Go embeds `source_file` at build time;
the other targets read it through a generated handler that returns the file
body.

Every target generates a file-scoped server factory from
`option (mcp.options.v1.server)`: Python `create_<file>_mcp_server(handlers)`,
TypeScript `create<File>MCPServer(handlers)`, Swift
`new<File>MCPServer(handlers) async throws`, Kotlin
`suspend new<File>MCPServer(handlers)` and Java
`<ProtoFile>Mcp.install<File>MCPServer(transportProvider, handlers)`. ¹ The
Kotlin SDK 0.11 and the stdio transport of the Java SDK 1.1 cannot express
`capabilities.extensions`, so they advertise MCP Apps under
`capabilities.experimental`; Java over HTTP serves `capabilities.extensions`
like Go. Tools and resources carry `_meta.ui` everywhere. Every target serves
`option (mcp.options.v1.server).oauth` and per-tool `required_scopes` over
stateless Streamable HTTP with the same metadata, 401 challenge and 403
step-up, checked by one shared contract.

Each target uses the official MCP SDK of its language: the Go MCP SDK,
the Python `mcp` SDK with `google.protobuf`, `io.modelcontextprotocol.sdk:mcp`
for Java, `io.modelcontextprotocol:kotlin-sdk-server` for Kotlin, and
`@modelcontextprotocol/sdk` with Protobuf-ES and Ajv for TypeScript, and
`modelcontextprotocol/swift-sdk` with swift-protobuf for Swift.

## Install

The latest release is
[v1.2.0](https://github.com/easyp-tech/protoc-gen-mcp/releases/tag/v1.2.0).
Install the prebuilt binary with SHA-256 checksum verification (Linux, macOS, and CI/CD):

```bash
curl -fsSL https://easyp.tech/install-mcp.sh | sh
# or pin a release and destination directory:
curl -fsSL https://easyp.tech/install-mcp.sh | sh -s -- -b /usr/local/bin v1.2.0
```

Or build from source with Go 1.26+:

```bash
go install github.com/easyp-tech/protoc-gen-mcp/cmd/protoc-gen-mcp@v1.2.0
```

Prebuilt archives are also published on the release page:
`protoc-gen-mcp-<version>-<os>-<arch>.tar.gz` for `linux` and `darwin`
and `protoc-gen-mcp-<version>-windows-<arch>.zip`, each for `amd64` and
`arm64`, plus `protoc-gen-mcp-<version>-checksums.txt`. Put
`protoc-gen-mcp` on `PATH`.

[Easyp](#generation-with-easyp) is the recommended driver. With plain
`protoc` the plugin is `--mcp_out`, and `--mcp_opt=lang=` selects the target
(`go` by default, or `python`, `java`, `kotlin`, `typescript`, `swift`). `mcp/options/v1/options.proto` must be on the
include path, for example from a clone of this repository at the release
tag:

```bash
# Go, next to protoc-gen-go output
protoc -I . -I path/to/protoc-gen-mcp \
  --go_out=. --go_opt=paths=source_relative \
  --mcp_out=. --mcp_opt=paths=source_relative \
  proto/weather/v1/weather.proto

# Python; also generate the options module the generated code imports
protoc -I . -I path/to/protoc-gen-mcp \
  --python_out=. --mcp_out=. --mcp_opt=lang=python \
  proto/weather/v1/weather.proto mcp/options/v1/options.proto
```

Generated code imports a small runtime of its language; see
[Runtime packages](#runtime-packages).

## Quickstart: run the full Go showcase

The [protobuf-first showcase](examples/11_protobuf_first_mcp/README.md)
runs one server with generated tools, prompts, JSON/text/blob resources,
embedded `SKILL.md`, an MCP Apps UI resource, CSP/permissions, and OAuth
resource-server configuration. With **Go 1.26+**, from a clone of the
repository:

```bash
git clone https://github.com/easyp-tech/protoc-gen-mcp.git
cd protoc-gen-mcp

# Terminal A: explicitly enable local development-only OAuth tokens.
go run ./examples/11_protobuf_first_mcp -transport=http -demo-auth

# Terminal B: use the official MCP Go SDK client.
go run ./examples/11_protobuf_first_mcp/client -token=demo-read
go run ./examples/11_protobuf_first_mcp/client -token=demo-write
```

A read-only token cannot invoke the write-scoped tool; a write token can.
`-demo-auth` is intentionally insecure and loopback-only; never expose these
tokens publicly. Sample issuer/JWKS URLs in the protobuf fixture are
placeholders, **not** an identity provider.

To inspect any generated server interactively, point the official
[MCP Inspector](https://modelcontextprotocol.io/docs/tools/inspector) at its
command, for example
`npx -y @modelcontextprotocol/inspector go run ./examples/1_helloworld`.

## Generation With Easyp

The intended workflow is [easyp](https://github.com/easyp-tech/easyp), not
manual `protoc` invocation. One config can drive `protoc-gen-go`, the standard
Python generator, Protobuf-ES and `protoc-gen-mcp`. If your config uses the
standard Go plugin, install it first:

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.11
```

Example `easyp.yaml` with every target enabled (keep only the ones you need):

```yaml
deps:
  - github.com/easyp-tech/protoc-gen-mcp

generate:
  inputs:
    - directory:
        path: proto
        root: "."
  plugins:
    # Go
    - name: go
      out: .
      opts:
        paths: source_relative
    - command: ["go", "run", "github.com/easyp-tech/protoc-gen-mcp/cmd/protoc-gen-mcp@v1.2.0"]
      out: .
      opts:
        paths: source_relative
    # Python
    - name: python
      with_imports: true
      out: .
    - command: ["go", "run", "github.com/easyp-tech/protoc-gen-mcp/cmd/protoc-gen-mcp@v1.2.0"]
      out: .
      opts:
        lang: python
        # python_handler: protobuf            # raw *_pb2 handlers
        # python_handler: dataclass+protobuf  # both, raw ones in *_mcp_pb.py
    # Java and Kotlin both need protobuf Java output; Kotlin also needs
    # protobuf Kotlin output (examples 6 and 7)
    - name: java
      with_imports: true
      out: src/generated/main/java
    - name: kotlin # Kotlin only
      out: src/generated/main/kotlin
    - command: ["go", "run", "github.com/easyp-tech/protoc-gen-mcp/cmd/protoc-gen-mcp@v1.2.0"]
      out: src/generated/main/java # src/generated/main/kotlin for lang=kotlin
      opts:
        paths: source_relative
        lang: java # or kotlin
    # TypeScript
    - command: ["./node_modules/.bin/protoc-gen-es"]
      with_imports: true
      out: src/generated
      opts:
        target: ts
        import_extension: js
    - command: ["go", "run", "github.com/easyp-tech/protoc-gen-mcp/cmd/protoc-gen-mcp@v1.2.0"]
      out: src/generated
      opts:
        lang: typescript
    # Swift: protoc-gen-swift must be on PATH
    - name: swift
      out: Sources/App/Generated
    - command: ["go", "run", "github.com/easyp-tech/protoc-gen-mcp/cmd/protoc-gen-mcp@v1.2.0"]
      out: Sources/App/Generated
      opts:
        paths: source_relative
        lang: swift
```

```bash
easyp --cfg easyp.yaml mod download
easyp --cfg easyp.yaml generate -p proto -r .
```

Pin a release tag (not `@latest`) for reproducible builds. Protos used only for Python,
JVM, TypeScript or Swift do not need a `go_package` option; the plugin
synthesizes the metadata it needs. `mcp.options.v1` declares its own
`go_package`, so no Easyp override is required.

Language notes:

- **Python** supports `python_runtime=google.protobuf`. The default
  `python_handler=dataclass` hands your code dataclasses from `*_mcp.py`, with
  `UNSET` (not `None`) for absent optional fields and explicit `oneof` wrapper
  variants. `python_handler=protobuf` uses raw `*_pb2` messages instead, and
  `dataclass+protobuf` emits both. Generation also writes a small
  `mcp/__init__.py` bridge so `mcp.options.*` modules coexist with the official
  `mcp` SDK package. Enable `with_imports: true` on the Python plugin when your
  protos import other packages. Generated modules import the
  `protoc-gen-mcp-runtime` package, which holds the tool, prompt and resource
  registries; it is not on PyPI yet, so install the wheel attached to the
  release (see [Runtime packages](#runtime-packages)). Generated code checks
  on import that the runtime matches it. With
  `option (mcp.options.v1.server)` a module also exports
  `create_<file>_mcp_http_app(server, verifier=None)`, an ASGI app (for
  example for uvicorn) that serves stateless Streamable HTTP through the SDK
  session manager and, with `oauth`, enforces bearer tokens, RFC 9728
  metadata and per-tool `required_scopes` exactly like the Go handler;
  `verifier` is an SDK `TokenVerifier`, and without one the built-in RS256
  JWKS verifier is used.
- **Java** (`lang=java`) generates one `<ProtoFile>Mcp` sidecar per proto next
  to protobuf Java output. **Kotlin** (`lang=kotlin`) needs Java protobuf
  output, Kotlin protobuf output, and the MCP sidecar together. Generated
  sidecars depend on `tech.easyp:protoc-gen-mcp-runtime` (Java) or
  `tech.easyp:protoc-gen-mcp-runtime-kotlin` (Kotlin), which hold the
  registries and dispatch; sidecars of several proto files share one registry
  per transport or server. With `option (mcp.options.v1.server)` a Java
  sidecar also exports `new<File>MCPHttpServlet(server[, verifier])`: fill a
  `tech.easyp.mcp.runtime.McpHttpServer` with `install<File>MCPServer` and
  mount the returned servlet at `/*` in any Jakarta Servlet 6 container. MCP
  is served by the SDK `HttpServletStatelessServerTransport`; with `oauth` the
  servlet adds bearer authentication, RFC 9728 metadata and the per-tool
  `required_scopes` step-up of the Go handler. `verifier` is a
  `tech.easyp.mcp.runtime.oauth.TokenVerifier`; when it is null the built-in
  RS256 JWKS verifier (nimbus-jose-jwt, from
  `tech.easyp:protoc-gen-mcp-runtime-oauth`) is used. Handlers read the token
  with `McpRuntime.currentAccessToken()`; the `McpAsyncServerExchange`
  argument is null over stateless HTTP. A Kotlin file with the server option
  exports `Application.install<File>MCPHttp(handlers, verifier = null)` for
  Ktor: a route that builds a fresh server per request on the SDK
  `StreamableHttpServerTransport` (as the SDK's own stateless endpoint does)
  and adds the same metadata, bearer check and scope step-up; suspend
  handlers read the token with `currentAccessToken()`.
- **TypeScript** (`lang=typescript`) expects Protobuf-ES `_pb.ts` files in the
  same tree, generated with `import_extension=js` for Node ESM and
  `moduleResolution: NodeNext`. **JavaScript** projects import the compiled
  `.js` output and `.d.ts` declarations; there is no `lang=javascript`.
  Generated files import `@easyp-tech/protoc-gen-mcp-runtime`, which keeps
  the tool, prompt and resource registries; it is not on npm yet, so install
  the tarball attached to the release (see
  [Runtime packages](#runtime-packages)). `@modelcontextprotocol/sdk`,
  `@bufbuild/protobuf` and `ajv` are its peer dependencies, so the server and
  the runtime share one SDK. With `option (mcp.options.v1.server)` a file also
  exports `create<File>MCPHttpHandler(handlers, verifier?)`, a request
  listener for `node:http` or express that builds a fresh server per request
  (the stateless SDK transport requires it) and, with `oauth`, uses the SDK
  `requireBearerAuth` plus the runtime scope gate and RFC 9728 metadata;
  `verifier` defaults to the built-in RS256 JWKS verifier on `jose`.
- **Swift** (`lang=swift`) writes
  `<file>.mcp.swift` next to the `<file>.pb.swift` of `protoc-gen-swift`
  (swift-protobuf 1.39+), in the same module. The runtime ships from this
  repository as a Swift package resolved by git, like the Go module, so no
  registry is involved:
  `.package(url: "https://github.com/easyp-tech/protoc-gen-mcp.git", from: "1.2.0")`,
  with the products
  `ProtocGenMCPRuntime` and, for files with a server option,
  `ProtocGenMCPHTTP`. Handlers are `Sendable` protocols with `async throws`
  methods that receive a `ToolContext` carrying the bearer token. Start a
  server with `serve(server, transport:)`, which advertises MCP Apps under
  `capabilities.extensions` through a transport wrapper because the SDK's typed
  capabilities cannot express it. `new<File>MCPHTTPHandler(handlers, verifier:)`
  returns a framework-neutral `MCPHTTPHandler` (SDK `HTTPRequest` in,
  `MCPHTTPResponse` out) to mount in Hummingbird, Vapor or SwiftNIO; it uses
  the SDK `StatelessHTTPServerTransport` and, with `oauth`, the RS256 JWKS
  verifier on jwt-kit. swift-protobuf cannot print default values, so
  generated field tables complete ProtoJSON output like protojson
  `EmitDefaultValues`. `TASK_SUPPORT_REQUIRED` is rejected as for Go.
  See [examples/9_swift_standalone](examples/9_swift_standalone).

### Runtime packages

The runtimes are versioned with the plugin, but **none of them is published
to a package registry yet**: there is no PyPI, npm or Maven Central release.
Every GitHub release carries the Python wheel and the npm tarball, so
install them straight from the release:

```bash
pip install https://github.com/easyp-tech/protoc-gen-mcp/releases/download/v1.2.0/protoc_gen_mcp_runtime-1.2.0-py3-none-any.whl
npm install https://github.com/easyp-tech/protoc-gen-mcp/releases/download/v1.2.0/easyp-tech-protoc-gen-mcp-runtime-1.2.0.tgz
```

The JVM runtimes (`tech.easyp:protoc-gen-mcp-runtime`,
`protoc-gen-mcp-runtime-kotlin` and `protoc-gen-mcp-runtime-oauth`) are not
attached to the release. Build them from a checkout of the release tag with
`gradle -p runtime/jvm publishToMavenLocal` and add `mavenLocal()` to your
repositories, or use them through a Gradle `includeBuild` of `runtime/jvm`
as examples 6 and 7 do. Swift resolves its runtime from this repository by
git (see above). The examples in this repository use the in-repo runtimes
directly.

## Generated API

Every target exposes a typed handler interface per service and a registration
helper. Tool names are `{namespace}_{method}`; dots in either segment become
underscores, so namespace `weather.v1` and RPC `GetForecast` become
`weather_v1_GetForecast`.

| Target | Handler | Registration |
|---|---|---|
| Go | `<Service>ToolHandler` | `Register<Service>Tools(server *mcp.Server, impl, opts...) error` |
| Python | `<Service>ToolHandler` protocol | `register_<service>_tools(server, impl, *, namespace=None)` |
| Kotlin | `<Service>ToolHandler` | `register<Service>Tools(server, impl, namespace: String? = null)` |
| Java | `<ProtoFile>Mcp.<Service>ToolHandler` | `<ProtoFile>Mcp.register<Service>Tools(transportProvider, impl, namespace)` |
| TypeScript | `<Service>ToolHandler` | `register<Service>Tools(server, impl, namespace?)` |
| Swift | `<Service>ToolHandler` protocol | `register<Service>Tools(server, impl, namespace: String? = nil) async throws` |

Prompts and resources are declared on messages, so their Go registration is
file-scoped: `Register<File>Prompts(server, impl, opts...)` and
`Register<File>Resources(ctx, server, impl, opts...)`, where `<File>` is the
CamelCase proto basename. A static resource (`uri`) needs `Read<Msg>(ctx)`; a
template resource (`uri_template`) needs `List<Msg>s(ctx)` and
`Read<Msg>(ctx, params...)` with percent-decoded template values.

The other targets follow the same shape:

| Target | Prompts | Resources |
|---|---|---|
| Python | `register_<file>_prompts(server, impl, *, namespace=None)` | `register_<file>_resources(server, impl, *, namespace=None)` |
| Kotlin | `register<File>Prompts(server, impl, namespace)` | `suspend fun register<File>Resources(server, impl, namespace)` |
| Java | `<ProtoFile>Mcp.register<File>Prompts(transportProvider, impl, namespace)` | `<ProtoFile>Mcp.register<File>Resources(transportProvider, impl, namespace)` |
| TypeScript | `register<File>Prompts(server, impl, namespace?)` | `register<File>Resources(server, impl, namespace?)` |
| Swift | `register<File>Prompts(server, impl, namespace:) async throws` | `register<File>Resources(server, impl, namespace:) async throws` |

Resource handlers return the generated message type of the target (a Python
dataclass or `*_pb2` message, a Protobuf-ES message, a Java/Kotlin protobuf
message). Like Go, Kotlin lists template instances once, at registration, so
its Server must declare the resources and prompts capabilities; Python,
TypeScript and Java list them on every `resources/list` and declare the
capabilities themselves.

At runtime the generated code validates arguments against the input schema,
unmarshals them with ProtoJSON, calls your handler, marshals the response with
ProtoJSON, validates it against the output schema, and returns it as both
`structuredContent` and text content. When a top-level response `bytes` or
`repeated bytes` field carries `[(mcp.options.v1.field).content = { ... }]`,
the field is excluded from `outputSchema`, `structuredContent`, and the JSON
`TextContent`, and each non-empty byte slice is appended to `content` as a
native MCP `ImageContent` (`CONTENT_KIND_IMAGE`) or `AudioContent`
(`CONTENT_KIND_AUDIO`) block with its static `mime_type` or dynamic sibling
`mime_type_field` (returning `isError: true` if non-empty bytes arrive with an
empty dynamic MIME type). Handler errors become tool results with
`isError: true`. See [examples/13_media_mcp](examples/13_media_mcp/README.md).

Minimal Go server:

```go
package main

import (
	"context"
	"log"

	weatherv1 "github.com/acme/weather/gen/weather/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type handler struct{}

func (handler) Forecast(_ context.Context, req *weatherv1.GetForecastRequest) (*weatherv1.GetForecastResponse, error) {
	return &weatherv1.GetForecastResponse{ReportId: "forecast-1"}, nil
}

func main() {
	server := mcp.NewServer(&mcp.Implementation{Name: "weather-mcp", Version: "v0.1.0"}, nil)
	if err := weatherv1.RegisterWeatherAPITools(server, handler{}); err != nil {
		log.Fatal(err)
	}
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
```

The [examples](examples/README.md) show the same wiring for Python, Java,
Kotlin, TypeScript and Swift.

### Go: HTTP, protobuf-defined servers, Apps and OAuth

Generated registration accepts `*mcp.Server` from the official Go SDK, which
owns transports, sessions and protocol negotiation. A plain Streamable HTTP
endpoint:

```go
handler := mcp.NewStreamableHTTPHandler(
	func(*http.Request) *mcp.Server { return server },
	&mcp.StreamableHTTPOptions{Stateless: true},
)
mux := http.NewServeMux()
mux.Handle("/mcp", http.NewCrossOriginProtection().Handler(handler))
_ = http.ListenAndServe("127.0.0.1:8080", mux)
```

That endpoint is **unprotected**. For configured stdio or public HTTP servers,
declare the file-level `(mcp.options.v1.server)` option instead: it carries
`name`, `title`, `version`, `instructions` or `instructions_file` (embedded via
`go:embed` in Go), MCP Apps capabilities, and OAuth resource-server settings.
The generator emits a typed `New<File>MCPServer(ctx, handlers, opts...)` factory
plus `New<File>MCPHTTPHandler(server, verifier)`. Pass optional
`mcpruntime.ServerOption` customizers (`WithLogger`, `WithServerOptions`,
`WithReceivingMiddleware`, `WithSendingMiddleware`, `WithTitle`,
`WithInstructions`) to configure logging or SDK middleware without losing
protobuf-declared `instructions` or MCP Apps capabilities. OAuth verifies RS256 access JWTs
against a configured HTTPS JWKS endpoint, issuer and audience, or calls your
own `auth.TokenVerifier`. Per-RPC `required_scopes` add authorization; a
missing scope returns HTTP 403 `insufficient_scope` before dispatch, so SDK
clients can step up and retry. Never put bearer tokens or client secrets in
protobuf options.

Resources can also carry raw bodies: set `mime_type` and `content_field` to a
singular `string` or `bytes` field for dynamic text or blobs, or `source_file`
for a static file that the generator embeds with `go:embed` (no handler
needed). A static resource with `mime_type: "text/html;profile=mcp-app"` and
`app_ui` CSP/permissions becomes an MCP Apps UI. Go rejects
`execution.task_support: TASK_SUPPORT_REQUIRED` because the Go SDK does not
implement the Tasks lifecycle; other values stay synchronous. The
[showcase](examples/11_protobuf_first_mcp/README.md) exercises all of this.

## Schema Contract

Generated `inputSchema` and `outputSchema` follow ProtoJSON:

- `int64`, `uint64`, `fixed64`, `sfixed64`, `sint64` are JSON strings; 32-bit
  integers are JSON integers
- `float` / `double` accept numbers and the strings `NaN`, `Infinity`,
  `-Infinity`
- `bytes` are base64 strings and enums use value names
- `Timestamp` is an RFC 3339 string, `Duration` a string such as `"3600s"`,
  `FieldMask` a field-mask string
- `Struct`, `Value` and `ListValue` accept arbitrary JSON; `Any` uses the object
  form with `@type`
- recursive messages use `$defs` / `$ref`; `oneof` groups become JSON Schema
  constraints

Requiredness is proto3-driven: a singular field without `optional` is required;
`optional`, `repeated`, `map` and `oneof` fields are not, and they accept
explicit JSON `null` so clients that pre-validate cached schemas stay
compatible with ProtoJSON unset semantics. Field options do not change
requiredness.

Supported scope: proto3 only, unary RPCs only, and the well-known types `Any`,
`Empty`, `Timestamp`, `Duration`, `FieldMask`, `Struct`, `Value`, `ListValue`
and all scalar wrappers. Streaming RPCs and other `google.protobuf` messages
fail at generation time.

## Metadata Options

Import `mcp/options/v1/options.proto` to control generation. The proto file
documents every field; this is the summary.

- **File** `option (mcp.options.v1.server)`: `name` (default: the proto
  basename), `title` (human-readable `Implementation.Title`), `version`
  (default `v0.0.1`), `instructions` or mutually exclusive `instructions_file`
  (relative UTF-8 path embedded via `go:embed` in Go; supplied via
  `<File>MCPHandlers.instructions` on other targets), `apps.enabled` (unset
  follows whether the file uses MCP Apps), and `oauth` with `resource_url`,
  `authorization_servers`, `scopes`, `issuer`, `jwks_uri`, `audience` and
  `mcp_path` (default `/mcp`). Every target then generates the file's server
  factory and Streamable HTTP handler.
- **Service** `option (mcp.options.v1.service)`: `namespace`, `description`,
  default `icons`.
- **Method** `option (mcp.options.v1.method)`: `name`, `title`, `description`,
  `hidden`, `annotations` (`title`, `read_only_hint`, `destructive_hint`,
  `idempotent_hint`, `open_world_hint`), `icons`, `execution.task_support`,
  `app_ui` (`resource_uri`, `visibility`) for MCP Apps tool `_meta.ui`, and
  `required_scopes` for per-tool OAuth scopes. Omitted hints stay omitted;
  some clients render their own defaults, so set hints such as
  `destructive_hint: false` explicitly when it matters.
- **Field** `[(mcp.options.v1.field)]`: `description`, typed `examples` and
  `default_value` (including exact 64-bit `integer_value`), string constraints
  (`pattern`, `format`, `min_length`, `max_length`), number constraints
  (`minimum`, `maximum`, `exclusive_minimum`, `exclusive_maximum`,
  `multiple_of`), array constraints (`min_items`, `max_items`, `unique_items`),
  `read_only`, and `content` (`ContentOptions`: `kind` =
  `CONTENT_KIND_IMAGE` / `CONTENT_KIND_AUDIO`, plus exactly one of `mime_type`
  or `mime_type_field`) on top-level response `bytes` / `repeated bytes` fields
  to emit MCP `ImageContent` / `AudioContent` blocks instead of ProtoJSON base64.
- **Message** `option (mcp.options.v1.message)`: `title`, `description`,
  `examples`. **Enum** `option (mcp.options.v1.enum)`: `title`,
  `description`. **Enum value** `[(mcp.options.v1.enum_value)]`:
  `description`, `hidden` (typically for `_NONE` sentinels). **Oneof**
  `option (mcp.options.v1.oneof)`: `description`, `required`.
- **Prompt** `option (mcp.options.v1.prompt)` on a message: `name`, `title`,
  `description`, `icons`. Fields become prompt arguments; `optional` ones are
  not required.
- **Resource** `option (mcp.options.v1.resource)` on a message: exactly one of
  `uri` or `uri_template` (`{param}` placeholders), `name`, `description`,
  `mime_type` (default `application/json`), `annotations` (`audience`,
  `priority`), `icons`, `content_field` (a singular `string` or `bytes` field
  served as raw text or blob), `source_file` (a static file body: Go embeds
  it, the other targets return it from a generated handler method) and
  `app_ui` (`csp`, `permissions`, `domain`, `prefers_border`) for MCP Apps
  UI resources. All of them work in every target.

Comments are metadata too: plain lines become descriptions, `Example: <json>`
adds one schema example and `Examples: a | b` adds several. Typed `examples`
in field options take precedence.

```proto
service WeatherAPI {
  option (mcp.options.v1.service) = { namespace: "weather" };

  // Forecast returns a weather report.
  rpc Forecast(GetForecastRequest) returns (GetForecastResponse) {
    option (mcp.options.v1.method) = {
      name: "GetForecast"
      title: "Get forecast"
      annotations: { read_only_hint: true }
    };
  }
}

message GetForecastRequest {
  // city is required because it is singular and not `optional`.
  string city = 1 [(mcp.options.v1.field) = {
    examples: [{ string_value: "Paris" }]
    min_length: 2
  }];
  optional string units = 2 [(mcp.options.v1.field) = {
    default_value: { string_value: "metric" }
  }];
  oneof selector {
    option (mcp.options.v1.oneof) = { required: true };
    string city_alias = 3;
    int64 city_id = 4;
  }
}
```

## Agent Skill

Install the [skills.sh](https://skills.sh/) agent skill to let your AI coding
assistant build MCP servers with protoc-gen-mcp:

```bash
npx skills add easyp-tech/protoc-gen-mcp-skill
```

The skill lives in
[easyp-tech/protoc-gen-mcp-skill](https://github.com/easyp-tech/protoc-gen-mcp-skill).

## Development

```bash
go build ./cmd/protoc-gen-mcp
(cd runtime/typescript && npm ci && npm run build)   # TypeScript runtime, consumed through file:
(cd internal/codegen/testdata/node && npm ci)        # TypeScript test harness
go test ./...
```

JVM tests need JDK 17+ and Gradle 9.2+ and Swift tests a Swift 6.4+
toolchain; both skip otherwise. Fixtures and examples are regenerated with
`easyp` (`easyp.test.yaml`, `easyp.test.swift.yaml` with `protoc-gen-swift` on
`PATH`, `easyp.showcase.yaml`,
`examples/Makefile`); [AGENTS.md](AGENTS.md) lists every command and the
repository layout. Releases publish the `protoc-gen-mcp` binary through
[GoReleaser](.goreleaser.yaml); downstream projects compile generated sources
against their language SDKs.

## License

Apache License 2.0. See [LICENSE](LICENSE).
