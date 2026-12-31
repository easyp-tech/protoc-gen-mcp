# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.2.1] - 2027-01-01

### Changed

- The Python runtime package carries its license file, authors, classifiers and
  project links, and its README describes installation from PyPI. No runtime API
  changes; runtime versions move to 1.2.1 together.

## [1.2.0] - 2026-12-05

### Added

- **Multimodal tool results (`ImageContent` and `AudioContent`)** across all 6
  target languages (**Go, Python, TypeScript, Java, Kotlin, Swift**):
  - New `FieldOptions.content` (`ContentOptions` with `ContentKind`:
    `CONTENT_KIND_IMAGE`, `CONTENT_KIND_AUDIO`, and mutually exclusive
    `mime_type` / `mime_type_field`) for top-level tool response `bytes` and
    `repeated bytes` fields.
  - Fail-fast generation validation rejecting non-`bytes` fields, request /
    nested / prompt / resource / unused message fields, `CONTENT_KIND_NONE`,
    missing or dual MIME configuration, invalid static MIME types, and missing
    or non-singular-string `mime_type_field` targets.
  - At runtime, media fields are stripped from `outputSchema`,
    `structuredContent`, and `content[0]` (`TextContent` ProtoJSON), and each
    non-empty byte slice is appended to `content` in field order as a native
    MCP `ImageContent` or `AudioContent` block. Empty `bytes` omit the media
    block; non-empty bytes with an empty dynamic `mime_type_field` return an
    MCP tool error (`isError: true`).
- **Server `title`, `instructions`, `instructions_file`, and Go `ServerOption`s**
  across all 6 target languages:
  - New `ServerConfig.title`, `ServerConfig.instructions`, and mutually
    exclusive `ServerConfig.instructions_file` (validated like
    `ResourceOptions.source_file`; embedded via `go:embed` in Go and supplied
    via `<File>MCPHandlers.instructions` on other targets).
  - Variadic `...mcpruntime.ServerOption` on `mcpruntime.NewConfiguredServer`
    and generated Go `New<File>MCPServer` factories (`WithTitle`,
    `WithInstructions`, `WithLogger`, `WithServerOptions`,
    `WithReceivingMiddleware`, `WithSendingMiddleware`) preserving
    protobuf-declared `instructions` and MCP Apps capabilities without breaking
    existing callers; TypeScript `create<File>MCPServer` gains optional
    `ConfiguredServerOptions` and Swift `new<File>MCPServer` gains optional
    `Server.Configuration`.
- Backwards-compatible runtime API versioning (`MIN_GENCODE_VERSION = 1`,
  `GENCODE_VERSION = 2`) across Python, TypeScript, Java, Kotlin, and Swift
  runtimes: v1.1.0 generated code keeps working on v1.2.0 runtimes, and the
  generator emits version `1` unless a file uses v1.2.0 runtime features (or
  emits a TypeScript/Swift server factory, whose signature adds optional
  `ConfiguredServerOptions` / `Server.Configuration`).
- Runnable Go example [`examples/13_media_mcp`](examples/13_media_mcp/README.md)
  demonstrating `CONTENT_KIND_IMAGE` + `mime_type_field`, server `title` and
  `instructions`, `annotations.title`, `integer_value`, and
  `mcpruntime.WithLogger`, plus cross-language `internal/testproto/media/v1`
  golden fixtures.

### Fixed

- **Go `annotations.title` compilation bug:** added `Title string` to
  `mcpruntime.ToolAnnotations`, forwarded it to `mcp.ToolAnnotations.Title`,
  and fixed `render_go.go` to emit a Go string literal instead of the
  non-compiling `proto.String(...)`.
- **`ExampleValue.integer_value` silently dropped from JSON Schema:** handled
  `*mcpoptionsv1.ExampleValue_IntegerValue` in schema materialization across
  `examples`, `default_value`, `repeated`, `map`, nullable wrappers, and nested
  `object_value`/`array_value` without float64 precision loss (preserving
  64-bit integers such as `9007199254740993`), and switched Go `mcpruntime`
  tool listings to emit raw generator schema JSON (`json.RawMessage`) so
  `tools/list` preserves exact 64-bit integers on the wire. Regenerated
  examples (`5_python_standalone`, `8_typescript_standalone`,
  `9_swift_standalone`) now emit `"default": 10`.

## [1.1.0] - 2026-12-03

### Added

- **Swift** target (`lang=swift`) on the official `modelcontextprotocol/swift-sdk`
  and swift-protobuf, with the parity of the other targets: tools, prompts,
  resources (ProtoJSON, text and blob fields, raw bodies), the proto-declared
  server factory, MCP Apps under `capabilities.extensions`, and OAuth over
  stateless Streamable HTTP with RFC 9728 metadata, the per-tool
  `required_scopes` step-up, an in-call scope guard and an RS256 JWKS verifier
  on jwt-kit. The runtime is a Swift package at the repository root
  (`ProtocGenMCPRuntime`, `ProtocGenMCPHTTP`), resolved by git tag without a
  registry. The shared stdio and HTTP contracts run against a Swift fixture
  server, and `examples/9_swift_standalone` shows the notebook over stdio and
  HTTP. Like Go, Swift generation rejects `TASK_SUPPORT_REQUIRED`, and protos
  used only for Swift need no `go_package`.
- `runtime/typescript/README.md` for the npm runtime package.

### Changed

- Documentation states that no runtime is published to PyPI, npm or Maven
  Central yet and points to the wheel and npm tarball attached to each GitHub
  release; the README gains an Install section (`go install`, release
  archives, plain `protoc` usage) and marks Swift as unreleased.
- The JVM test harness (`internal/examplemcp/jvm`) builds the plugin binary
  under its own `build/` directory instead of `.protoc-gen-mcp-jvm-build`
  next to the repository checkout.
- `mcp/options/v1/options.proto` comments describe every target, the actual
  `TASK_SUPPORT_REQUIRED` behaviour per target and the file-level `server`
  option.

### Fixed

- Swift HTTP fixture and standalone example now write the listening address
  via `FileHandle.standardOutput.write` instead of `fflush(stdout)` for
  Swift 6.4 strict concurrency compatibility on Linux.
- `make setup` in `examples/5_python_standalone` failed because
  `protoc-gen-mcp-runtime` is not on PyPI; it now installs the runtime from
  `runtime/python`.

## [1.0.0] - 2026-11-14

### Changed

- **Breaking (Go):** generated bindings now use the official
  `github.com/modelcontextprotocol/go-sdk v1.8.0` and `*mcp.Server`; the
  self-contained `mcpruntime` wire server, transports and sessions are removed.
  Regenerate Go bindings and update server wiring before upgrading. Go 1.26+
  is required. Python, JVM and TypeScript targets retain their existing SDKs.
- Replace `mcpruntime.NewServer` with `mcp.NewServer`, `ServeStdio` with
  `server.Run(ctx, &mcp.StdioTransport{})`, and `ServeIO` with
  `server.Run(ctx, &mcp.IOTransport{Reader: reader, Writer: writer})`.
  `IOTransport` requires an `io.ReadCloser` and `io.WriteCloser`.
- Replace the old `NewStreamableHTTPHandler` / `ServeStreamableHTTP` /
  `StreamableHTTPOptions` with SDK `mcp.NewStreamableHTTPHandler` /
  `mcp.StreamableHTTPOptions` and `net/http` serving. The generated
  `New<File>MCPHTTPHandler`, `mcpruntime.NewConfiguredHTTPHandler` and
  `mcpruntime.NewOAuthResourceHandler` deliberately serve **stateless** HTTP,
  including MCP 2026-07-28. They do not preserve the 0.7.0 session-ID, GET
  listen-stream or `Last-Event-ID` resumption contract.
- `Session`, `WithSession`, `SessionFromContext`, `Session.SendNotification`
  and `Server.HandleRaw` have no compatibility shim. Use SDK requests/sessions,
  typed notification APIs and SDK client transports. Stateless HTTP can still
  deliver request-associated SSE notifications, including the new protocol's
  `subscriptions/listen`; legacy stateful HTTP is available through direct
  SDK configuration.
- File-scoped Go APIs now use CamelCase proto basenames within `go_package`,
  independent of directory layout. Prior descriptor-path names remain deprecated
  aliases/wrappers; generation rejects collisions with other generated names
  and protobuf declarations. Migrate to canonical names before moving files.
- Go generation rejects `TASK_SUPPORT_REQUIRED` declarations instead of
  silently running task-only operations synchronously. Omitted, `NONE` and
  `OPTIONAL` declarations generate synchronous tools without advertising
  `execution.taskSupport`, so protobuf files shared with Tasks-capable targets
  still generate for Go. Neither the legacy Tasks API
  nor the separate MCP 2026-07-28 Tasks extension is advertised.

### Removed

- Unused public `mcpruntime.Ptr` helper. SDK resource `Annotations.Priority`
  is scalar; generated optional tool annotation pointers use `proto.Bool`.

### Added

- The standalone examples 5–8 (Python, Java, Kotlin, TypeScript) declare an
  OAuth protected resource and a scoped delete tool in their protos, build the
  server through the generated factory and serve stateless Streamable HTTP with
  `--http --demo-auth`; tests check discovery, the 401 challenge and the 403
  step-up for each, plus the in-call denial over stdio.
- Kotlin serves `option (mcp.options.v1.server).oauth` through
  `Application.install<File>MCPHttp(handlers, verifier)`, a Ktor route on the
  SDK `StreamableHttpServerTransport` with the same metadata, bearer check,
  scope step-up and JVM JWKS verifier; handlers read the token with
  `currentAccessToken()`. No target rejects `oauth` or `required_scopes` at
  generation any more.
- Java serves `option (mcp.options.v1.server).oauth` through
  `new<File>MCPHttpServlet(server, verifier)`: the SDK
  `HttpServletStatelessServerTransport` behind a servlet that adds bearer
  authentication, RFC 9728 metadata, per-tool `403 insufficient_scope`
  step-up and MCP Apps under `capabilities.extensions`. The RS256 JWKS
  verifier lives in the new `tech.easyp:protoc-gen-mcp-runtime-oauth`
  artifact (nimbus-jose-jwt), shared by the JVM runtimes. Scoped tools are
  also denied inside the call without a token, including on stdio.
- TypeScript serves `option (mcp.options.v1.server).oauth` through
  `create<File>MCPHttpHandler`: SDK `requireBearerAuth`, RFC 9728 metadata,
  per-tool `403 insufficient_scope` step-up, an in-tool scope guard and an RS256
  JWKS verifier on `jose`, checked by the shared HTTP contract.
- Python serves `option (mcp.options.v1.server).oauth`: an ASGI Streamable
  HTTP app with RFC 9728 metadata, bearer authentication through the SDK
  middleware, `403 insufficient_scope` step-up for per-tool `required_scopes`,
  an in-tool scope guard and an RS256 JWKS verifier ported from Go. A shared
  HTTP contract (`internal/httpcontract`) checks Go and Python against the same
  cases.
- Python, TypeScript, Java and Kotlin generate the server factory declared by
  `option (mcp.options.v1.server)`: proto name and version, the MCP Apps
  capability and registration of the file's tools, prompts and resources.
- `tech.easyp:protoc-gen-mcp-runtime` and `protoc-gen-mcp-runtime-kotlin`,
  JVM libraries built from `runtime/jvm` (not on Maven Central yet) with the
  registries and dispatch that generated Java and Kotlin sidecars previously
  embedded. Java sidecars of several proto files now
  share one registry per transport, so their tools, prompts and resources
  compose instead of failing.
- `@easyp-tech/protoc-gen-mcp-runtime`, an npm package (attached to the
  release as a tarball, not on npm yet) with the TypeScript registries and
  dispatch that generated `*_mcp.ts` files previously embedded; the SDK,
  Protobuf-ES and Ajv are peer dependencies.
- `protoc-gen-mcp-runtime`, a Python package (attached to the release as a
  wheel, not on PyPI yet) with the tool, prompt and resource registries that
  generated Python code previously embedded in every
  `*_mcp.py`. Several generated modules now share one registry per server, and
  generated code checks the runtime API version on import. Install it next to
  the generated code.
- Resources for Python, Kotlin, Java and TypeScript: static and template
  resources, ProtoJSON or raw text/blob content fields, percent-decoded
  template parameters, annotations, icons and MCP Apps `_meta.ui`. A
  `source_file` resource is read through a generated handler outside Go.
  Kotlin `register<File>Resources` is a `suspend` function.
- Method `app_ui` becomes tool `_meta.ui` in Python, TypeScript, Java and
  Kotlin, and every standalone example serves a resource template and a prompt.
- Every TypeScript fixture is type-checked against real `protoc-gen-es` output.
- A shared stdio contract (`internal/stdiotest`) runs the resources and
  prompts fixtures against the Go, Python, TypeScript, Java and Kotlin servers.
- Protobuf-defined Go server/HTTP factories, MCP Apps UI metadata and embedded
  resources, raw text/blob resource fields, OAuth resource-server discovery,
  RS256 JWKS verification and per-tool required scopes.
- Executable Tasks SDK-boundary and raw-wire regressions for both negotiated
  protocol versions; these detect future upstream integration opportunities.

### Fixed

- The Java and Kotlin standalone examples are now compiled and run in CI.
- Python prompt registration called a `server.add_prompt` method the low-level
  MCP server does not have and raised `AttributeError`.
- Java prompts were stored but never served, and a second generated sidecar
  on the same transport replaced the first one's handlers.
- TypeScript prompts from several proto files overwrote each other, did not
  declare the prompts capability, and the handler interface did not compile
  in strict mode (`arguments` parameter).
- Kotlin prompts with a `title` did not compile against kotlin-sdk-server 0.11.
- `// Example:` comments on an RPC are emitted into the tool `inputSchema` as
  JSON values instead of strings, matching field and message examples.
- Go bindings keep icon `sizes` and `theme`, render icons declared on
  resources and resource templates, and reject icon themes other than
  `light`/`dark` at generation time.
- `uri_template` parameters named after reserved words (`{type}`, `{class}`,
  `{fun}`, `{default}`, …) or Go handler identifiers (`{ctx}`, `{result}`)
  now generate compilable code in every target language; a template that
  repeats a parameter fails generation.
- `mcpruntime.ExtractURIParams` percent-decodes template values, so generated
  Go resource handlers receive `john doe` rather than `john%20doe`. Handlers
  that decoded values themselves must stop doing so.
- JWKS refreshes share one in-flight request and no longer hold the cache mutex
  during network I/O. Failed refreshes back off exponentially from one second
  to one minute; successful refreshes reset the delay. Past the five-minute
  TTL, known keys are served immediately while the cache revalidates in the
  background, and stay usable for `JWKSVerifierConfig.MaxStale` (one hour by
  default) after the last successful fetch, then **fail closed**. Unknown keys
  never use a stale cache; negative `MaxStale` restores strict expiry at the
  TTL. Unknown-key refresh throttling remains.
- MCP Apps servers retain the SDK logging capability, and Apps capability
  inference parses MIME parameters consistently with validation.
- Duplicate-tool registries use weak server references and cleanup, so they do
  not retain unreachable SDK servers or their handlers.
- Generation rejects root/reserved OAuth MCP paths and non-HTTPS issuers
  before producing server wiring.
- Go development guidance now uses SDK server, prompt, resource and transport
  types instead of removed `mcpruntime` APIs.
- OAuth discovery includes registered generated tools' required scopes as well
  as global scopes, without making tool-only scopes mandatory for every request.
  Missing global/per-tool scopes now return HTTP 403 `insufficient_scope`
  challenges with request-specific scopes and resource metadata before any
  tool dispatch, enabling the official SDK client's OAuth step-up/retry flow.
  Authentication precedes bounded body parsing; legacy batches authorize as
  a whole and callback guards remain for other transports.
- Protected-resource metadata for a `resource_url` with a path is also served
  at the RFC 9728 location (`/.well-known/oauth-protected-resource/<path>`),
  and `WWW-Authenticate` challenges point there; the root location remains.
  OAuth `mcp_path` values under `/.well-known/` are rejected.

## [0.7.1] - 2026-09-27

### Added

- Apache-2.0 `LICENSE` and README badges (CI, coverage, Go reference,
  release, license, Go version).
- CI coverage gate: `mcpruntime` and `internal/codegen` must stay at 80% or
  more.

### Changed

- Exported `mcpruntime` identifiers are documented, generated sources are
  refreshed and code is gofmt-clean; the release workflow takes the Go
  version from `go.mod`.

## [0.7.0] - 2026-07-11

### Added

- Go `mcpruntime` **Streamable HTTP** transport (MCP spec 2025-11-25): single
  endpoint with `POST` / `GET` / `DELETE`, `MCP-Session-Id` multi-client
  sessions, Origin validation, `MCP-Protocol-Version` handling, optional SSE
  response streams (`PreferSSE`), GET listen streams, `Last-Event-ID`
  resumability, and `Session.SendNotification` for server push.
- Public APIs: `NewStreamableHTTPHandler`, `ServeStreamableHTTP`,
  `StreamableHTTPOptions`, `Session` / `WithSession` / `SessionFromContext`.
- `cmd/example-mcp-server` flags `-transport=stdio|http`, `-addr`, `-path`,
  `-allow-all-origins` for manual Streamable HTTP checks.

### Changed

- Protocol lifecycle (`initialize` / ready) is **per-session**, not
  process-global, so one `*Server` can serve multiple concurrent HTTP clients.
  `ServeStdio` / `ServeIO` create one implicit session per connection. Direct
  `HandleRaw` without a context session still uses a lazy default session
  (unit-test compatibility).

## [0.6.0] - 2026-07-08

### Added

- MCP **Prompts** generation from message-level `option (mcp.options.v1.prompt)`.
  Go emits `<File>PromptHandler` and
  `Register<File>Prompts(server, impl, opts...) error`, with one prompt argument
  per message field (scalar/enum; `optional` ⇒ not required).
- MCP **Resources** generation from message-level
  `option (mcp.options.v1.resource)` with either `uri` (static) or `uri_template`
  (templated, RFC-6570 `{param}`). Go emits `<File>ResourceHandler` and
  `Register<File>Resources(ctx, server, impl, opts...) error`; resource output is
  serialized as ProtoJSON. Full Go support; Python/Kotlin/Java/TypeScript emit
  interfaces with stub registration.
- `mcpruntime.Ptr[T]` helper for populating optional pointer fields from values
  in generated code.

### Changed

- **Breaking (Go):** the Go target no longer depends on
  `github.com/modelcontextprotocol/go-sdk`. Generated Go code and `mcpruntime`
  now use the in-repo, self-contained runtime: `RegisterProtoTool`/`ToolSpec`
  take `*mcpruntime.Server` (not `*mcp.Server`), annotation/icon types are
  `mcpruntime.*`, and servers run over stdio via `mcpruntime.ServeStdio`.
  Python, JVM, and TypeScript targets are unaffected and keep their native SDKs.
- The `initialize` handler now parses the request, negotiates the client's
  `protocolVersion`, and rejects a second `initialize` on an already-initialized
  session.

### Fixed

- Resource generation emitted `Priority: <float>` into the `*float64`
  `Annotations.Priority` field, which did not compile; the value is now wrapped
  with `mcpruntime.Ptr`.
- Tool-annotation generation emitted bare `read_only_hint` / `idempotent_hint`
  bools into `*bool` fields, which did not compile; both are now wrapped with
  `proto.Bool` (matching `destructive_hint` / `open_world_hint`).
- `resources/read` held the server read lock while invoking the resource
  handler, deadlocking when a handler registered another primitive; the lock is
  now released before the handler runs.

## [0.5.0] - 2026-05-14

### Added

- **Java** (`lang=java`) and **Kotlin** (`lang=kotlin`) MCP sidecar
  generation on the official JVM MCP SDKs (`io.modelcontextprotocol.sdk:mcp`
  and `io.modelcontextprotocol:kotlin-sdk-server`), with a Gradle compile gate
  and the `examples/6_java_standalone` and `examples/7_kotlin_standalone`
  projects.
- TypeScript MCP sidecar generation through `lang=typescript`, targeting
  `@modelcontextprotocol/sdk`, Protobuf-ES `_pb.ts` output, NodeNext `.js`
  imports, and Ajv-backed raw JSON Schema validation.
- Generated TypeScript runtime wiring for low-level `tools/list` and
  `tools/call` handlers, typed `<Service>ToolHandler` interfaces,
  namespace-aware `register<Service>Tools(server, impl, namespace?)`, ProtoJSON
  conversion, and structured output validation.
- Standalone Node examples:
  `examples/8_typescript_standalone` for a user-style TypeScript project and
  `examples/9_javascript_standalone` for JavaScript consumption of compiled
  TypeScript target `.js` plus `.d.ts` output.
- Node verification gates covering local npm compile/build checks, generated
  Node stdio behavior, and standalone TypeScript/JavaScript stdio parity.
- Python `python_handler=protobuf` (handlers take raw `*_pb2` messages) and
  `python_handler=dataclass+protobuf` (both surfaces, the raw one in
  `*_mcp_pb.py`), shown by `examples/10_python_protobuf_standalone`.
- Python tools carry `execution.taskSupport` metadata.

### Changed

- Documentation now explains that direct `lang=javascript` generation is
  deferred; JavaScript users consume compiled TypeScript target output.
- Release messaging now states that tagged releases publish the
  `protoc-gen-mcp` binary, while downstream Node projects compile generated
  TypeScript against npm dependencies rather than using repository-published
  Node runtime artifacts.

## [0.4.0] - 2026-04-14

### Added

- **Python** MCP server generation (`lang=python`,
  `python_runtime=google.protobuf`) on the official MCP Python SDK: handlers
  receive dataclasses from `*_mcp.py` with `UNSET` for absent optional fields
  and explicit `oneof` wrapper types, while `*_pb2.py` stays internal.
- `examples/5_python_standalone`, a Python-only project with its own
  `pyproject.toml` and `easyp.yaml`.

## [0.3.1] - 2026-03-30

### Changed

- Compiled example server binaries and the old in-repository `skills/`
  directory are no longer tracked; the agent skill lives in
  [easyp-tech/protoc-gen-mcp-skill](https://github.com/easyp-tech/protoc-gen-mcp-skill).

## [0.3.0] - 2026-03-29

### Changed

- Renamed binary from `protoc-gen-mcp-go` to `protoc-gen-mcp` to prepare for
  future multi-language code generation support.
- Updated all easyp configs, GoReleaser manifest, CI workflows, generated code
  headers, golden snapshots, and documentation to reflect the new binary name.

### Added

- Agent skill for [skills.sh](https://skills.sh) in a dedicated repository
  [easyp-tech/protoc-gen-mcp-skill](https://github.com/easyp-tech/protoc-gen-mcp-skill)
  that teaches AI agents how to build MCP servers with this tool.
- Internal developer skill in `.github/skills/protoc-gen-mcp/` with
  troubleshooting and schema generation references.
- "Agent Skill" section in README with one-line install command.

### Fixed

- CI workflow lint and generate steps now use correct `-p mcp` path instead of
  stale `-p api`.

## [0.2.0] - 2026-03-18

### Changed

- Migrated options package to `mcp/options/v1` and added typed field
  customization options.

## [0.1.1] - 2026-03-10

### Fixed

- Escape generated schema string literals so proto comments containing
  backticks do not break `*.mcp.go` output.

## [0.1.0] - 2026-03-10

### Added

- Initial protobuf-first MCP generator MVP.
- `protoc-gen-mcp` protoc plugin and `mcpruntime` registration package.
- Support for proto3 scalars, enums, nested messages, repeated fields, oneof,
  optional, maps, recursive schemas, and well-known types.
- Custom MCP protobuf options (`mcp.options.v1`).
- Four standalone examples (helloworld, weather API, file manager, CRM system).
- Golden snapshot testing and stdio smoke tests.

[Unreleased]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v1.2.1...HEAD
[1.2.1]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v1.2.0...v1.2.1
[1.2.0]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v0.7.1...v1.0.0
[0.7.1]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/easyp-tech/protoc-gen-mcp/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/easyp-tech/protoc-gen-mcp/releases/tag/v0.1.0
