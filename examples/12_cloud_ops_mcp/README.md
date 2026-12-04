# Large Multi-Service CloudOps MCP Showcase (Go)

A production-scale, self-contained in-memory MCP server demonstrating how to
structure a **multi-file, multi-service protobuf contract** (`9` `.proto` files,
`~2,500` lines of proto, `6` services, `44` tools, `9` resources, `6` prompts,
`129` messages, `8` enums) on `protoc-gen-mcp` and the official
`modelcontextprotocol/go-sdk`.

Unlike single-file quickstarts, this example shows how real control-plane
servers split their contract across domain `.proto` files with shared imports
and compose them onto **one `*mcp.Server`** and **one OAuth 2.1 / JWKS HTTP
handler** with per-service scope enforcement.

## Contract Architecture (`proto/cloudops/v1/`)

| File | Role | Primitives | Required Write Scope |
|---|---|---|---|
| `platform.proto` | Server factory (`option (mcp.options.v1.server)`), OAuth 2.1/JWKS, MCP Apps, shared enums & types | Server + HTTP factory | `cloudops:read` (server baseline) |
| `diagnostics.proto` | `DiagnosticsAPI` (`cloudops_diag`) | 10 read-only tools (`GetClusterOverview` links `ui://cloudops/console`) | — |
| `nodes.proto` | `NodesAPI` (`cloudops_nodes`) | 10 tools (4 read, 6 write/destructive) | `cloudops:nodes:write` |
| `workloads.proto` | `WorkloadsAPI` (`cloudops_workloads`) | 9 tools (3 read, 6 write incl. required `oneof sizing`) | `cloudops:workloads:write` |
| `incidents.proto` | `IncidentsAPI` (`cloudops_incidents`) | 6 tools (3 read, 3 write incl. `MessageOptions.examples`) | `cloudops:incidents:write` |
| `releases.proto` | `ReleasesAPI` (`cloudops_releases`) | 5 tools (3 read, 2 write with live preflight gate) | `cloudops:releases:approve` |
| `policies.proto` | `PoliciesAPI` (`cloudops_policies`) | 4 tools (2 read, 2 write incl. `Struct` + `FieldMask`) | `cloudops:policies:admin` |
| `resources.proto` | Static JSON, 1- and 2-param URI templates, `text/plain` `content_field`, `go:embed` Markdown & MCP App HTML | 9 resources | — |
| `prompts.proto` | Operational SRE playbooks | 6 prompts | — |

## Multi-File Composition Pattern

`platform.proto` declares `option (mcp.options.v1.server)` with `apps: { enabled: true }`
and OAuth policy, generating `NewPlatformMCPServer` and `NewPlatformMCPHTTPHandler`.
In `server.go`, all sibling services, resources, and prompts register onto that
same `*mcp.Server`:

```go
server, err := cloudopsv1.NewPlatformMCPServer(ctx, cloudopsv1.PlatformMCPHandlers{})
_ = cloudopsv1.RegisterDiagnosticsAPITools(server, handlers.NewDiagnosticsHandler(st))
_ = cloudopsv1.RegisterNodesAPITools(server, handlers.NewNodesHandler(st))
_ = cloudopsv1.RegisterWorkloadsAPITools(server, handlers.NewWorkloadsHandler(st))
_ = cloudopsv1.RegisterIncidentsAPITools(server, handlers.NewIncidentsHandler(st))
_ = cloudopsv1.RegisterReleasesAPITools(server, handlers.NewReleasesHandler(st))
_ = cloudopsv1.RegisterPoliciesAPITools(server, handlers.NewPoliciesHandler(st))
_ = cloudopsv1.RegisterResourcesResources(ctx, server, handlers.NewResourcesHandler(st))
_ = cloudopsv1.RegisterPromptsPrompts(server, handlers.NewPromptsHandler(st))
httpHandler, err := cloudopsv1.NewPlatformMCPHTTPHandler(server, verifier)
```

Because `mcpruntime` tracks per-tool `required_scopes` on the `*mcp.Server`
instance across all `Register*Tools` calls, `NewPlatformMCPHTTPHandler`
enforces HTTP `403 insufficient_scope` step-up across all six services.

## Seeded Scenario & Demo Roles

The in-memory `ClusterStore` boots with realistic degradation so an operator or
agent can execute a complete remediation loop with zero external dependencies:
- **`checkout/checkout-api`** in `CrashLoopBackOff` on revision 12 (`v2.14.0-rc3`), tracked by **SEV1** `INC-401`.
- **`gpu-eu-2`** experiencing `DiskPressure` (93.4%), tracked by **SEV2** `INC-402`.
- **`v1.32.0`** platform release blocked by the live upgrade readiness gate until `INC-401`, `checkout-api`, and `gpu-eu-2` are mitigated.

Loopback-only `-demo-auth` tokens:
- `demo-viewer` — `cloudops:read`
- `demo-operator` — `cloudops:read`, `cloudops:nodes:write`, `cloudops:workloads:write`, `cloudops:incidents:write`
- `demo-sre-admin` — all operator scopes plus `cloudops:releases:approve` and `cloudops:policies:admin`

## Run & Verify

From the repository root:

```bash
# Run end-to-end integration tests (44 tools, 9 resources, 6 prompts, OAuth matrix, stateful remediation)
go test -count=1 ./examples/12_cloud_ops_mcp/...

# Start stateless Streamable HTTP with loopback-only demo auth
go run ./examples/12_cloud_ops_mcp -transport=http -addr=127.0.0.1:8080 -demo-auth

# In another terminal, run the Go MCP SDK demo client
go run ./examples/12_cloud_ops_mcp/client -token=demo-viewer
go run ./examples/12_cloud_ops_mcp/client -token=demo-sre-admin

# Or run over stdio (for MCP Inspector, Claude Code, Cursor, etc.)
go run ./examples/12_cloud_ops_mcp -transport=stdio
```

To regenerate protobuf and MCP bindings after editing `.proto` files:

```bash
make -C examples/12_cloud_ops_mcp lint
make -C examples/12_cloud_ops_mcp generate
```
