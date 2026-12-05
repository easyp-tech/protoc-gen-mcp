package mcpruntime

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestValidateMediaFieldsErrors(t *testing.T) {
	tests := []struct {
		name      string
		fields    []MediaField
		wantError string
	}{
		{
			name:      "empty proto name",
			fields:    []MediaField{{JSONName: "image", Kind: ContentKindImage, MIMEType: "image/png"}},
			wantError: "proto and JSON names",
		},
		{
			name:      "unsupported kind",
			fields:    []MediaField{{ProtoName: "image", JSONName: "image", Kind: ContentKind("video"), MIMEType: "video/mp4"}},
			wantError: "unsupported kind",
		},
		{
			name:      "both static and dynamic MIME",
			fields:    []MediaField{{ProtoName: "image", JSONName: "image", Kind: ContentKindImage, MIMEType: "image/png", MIMETypeField: "mime_type"}},
			wantError: "exactly one of MIMEType or MIMETypeField",
		},
		{
			name:      "neither static nor dynamic MIME",
			fields:    []MediaField{{ProtoName: "image", JSONName: "image", Kind: ContentKindAudio}},
			wantError: "exactly one of MIMEType or MIMETypeField",
		},
		{
			name: "valid fields",
			fields: []MediaField{
				{ProtoName: "image", JSONName: "image", Kind: ContentKindImage, MIMETypeField: "mime_type"},
				{ProtoName: "audio", JSONName: "audio", Kind: ContentKindAudio, MIMEType: "audio/wav"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateMediaFields("demo_Tool", tc.fields)
			if tc.wantError == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("validateMediaFields error = %v, want %q", err, tc.wantError)
			}
		})
	}
}

func TestReadEmbeddedText(t *testing.T) {
	if _, err := ReadEmbeddedText(nil, "a.md"); err == nil || !strings.Contains(err.Error(), "nil") {
		t.Fatalf("nil FS error = %v, want nil error", err)
	}
	mem := fstest.MapFS{
		"ok.md":      {Data: []byte("Hello instructions\n")},
		"invalid.md": {Data: []byte{0xff, 0xfe, 0xfd}},
	}
	text, err := ReadEmbeddedText(mem, "ok.md")
	if err != nil || text != "Hello instructions\n" {
		t.Fatalf("ReadEmbeddedText(ok.md) = (%q, %v)", text, err)
	}
	if _, err := ReadEmbeddedText(mem, "missing.md"); err == nil {
		t.Fatal("expected error for missing file")
	}
	if _, err := ReadEmbeddedText(mem, "invalid.md"); err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("invalid UTF-8 error = %v, want UTF-8 error", err)
	}
}

func TestNewConfiguredServerOptionsAndMiddleware(t *testing.T) {
	ctx := context.Background()
	var recvCalls, sendCalls int
	var hookSawInstructions string
	var hookSawApps bool

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server, err := NewConfiguredServer(
		"opts-server",
		"v1.2.0",
		true,
		nil,
		WithTitle("Opts Server Title"),
		WithInstructions("Follow the archive rules."),
		WithLogger(logger),
		WithServerOptions(func(o *mcp.ServerOptions) {
			hookSawInstructions = o.Instructions
			hookSawApps = o.Capabilities != nil && o.Capabilities.Extensions != nil && o.Capabilities.Extensions[AppExtensionID] != nil
		}),
		WithReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				recvCalls++
				return next(ctx, method, req)
			}
		}),
		WithSendingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				sendCalls++
				return next(ctx, method, req)
			}
		}),
	)
	if err != nil {
		t.Fatalf("NewConfiguredServer: %v", err)
	}
	if hookSawInstructions != "Follow the archive rules." {
		t.Fatalf("WithServerOptions hook saw Instructions = %q", hookSawInstructions)
	}
	if !hookSawApps {
		t.Fatal("WithServerOptions hook did not see MCP Apps capabilities preserved")
	}

	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server.Connect: %v", err)
	}
	defer func() { _ = serverSession.Close() }()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "v0.0.1"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}
	defer func() { _ = clientSession.Close() }()

	initRes := clientSession.InitializeResult()
	if initRes.ServerInfo.Title != "Opts Server Title" {
		t.Fatalf("ServerInfo.Title = %q, want Opts Server Title", initRes.ServerInfo.Title)
	}
	if initRes.Instructions != "Follow the archive rules." {
		t.Fatalf("Instructions = %q, want Follow the archive rules.", initRes.Instructions)
	}
	if initRes.Capabilities.Extensions == nil || initRes.Capabilities.Extensions[AppExtensionID] == nil {
		t.Fatalf("Apps extension missing from capabilities: %+v", initRes.Capabilities)
	}
	if recvCalls == 0 {
		t.Fatal("expected receiving middleware to be invoked during initialization")
	}
	_ = sendCalls
}
