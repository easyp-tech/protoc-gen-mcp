# Media Content & Server Instructions Example (`13_media_mcp`)

This Go example demonstrates the `v1.2.0` features in one runnable stdio MCP server:

- **Multimodal tool results (`FieldOptions.content`):** `GetPageImageResponse.image` is annotated with `CONTENT_KIND_IMAGE` and `mime_type_field: "mime_type"`. At runtime the generated wrapper excludes `image` from `outputSchema`, `structuredContent`, and `content[0]` (`TextContent`), and appends a native MCP `ImageContent` block (`content[1]`) carrying the raw PNG bytes and resolved MIME type.
- **Server `title`, `instructions`, and `mcpruntime.ServerOption`s:** `option (mcp.options.v1.server)` declares `title` and `instructions`, and `server.go` passes `mcpruntime.WithLogger(logger)` to the generated `NewMediaMCPServer` constructor without overriding the protobuf-declared `instructions`.
- **`annotations.title` and `integer_value`:** `ArchiveAPI` uses `annotations.title` on its RPCs and exact `integer_value` defaults/examples on integer parameters.

## Regenerate

From the repository root:

```bash
easyp --cfg easyp.showcase.yaml lint -p examples/13_media_mcp/proto -r .
easyp --cfg easyp.showcase.yaml generate -p examples/13_media_mcp/proto -r .
```

## Run & Test

```bash
go test ./examples/13_media_mcp/... -count=1
go run ./examples/13_media_mcp
```
