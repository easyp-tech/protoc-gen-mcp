package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMediaExampleServerInMemory(t *testing.T) {
	ctx := context.Background()
	svc := defaultArchiveService()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	server, err := newMediaServer(ctx, svc, logger)
	if err != nil {
		t.Fatalf("newMediaServer: %v", err)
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
	if initRes == nil {
		t.Fatal("InitializeResult is nil")
	}
	if initRes.ServerInfo == nil || initRes.ServerInfo.Title != "Historical Archive Reader" {
		t.Fatalf("ServerInfo = %+v, want title %q", initRes.ServerInfo, "Historical Archive Reader")
	}
	if !strings.Contains(initRes.Instructions, "archive_SearchCatalog") {
		t.Fatalf("Instructions = %q, want catalog search guidance", initRes.Instructions)
	}

	listed, err := clientSession.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var getPageTool *mcp.Tool
	for _, tool := range listed.Tools {
		if tool.Name == "archive_GetPageImage" {
			getPageTool = tool
		}
	}
	if getPageTool == nil {
		t.Fatalf("archive_GetPageImage missing from tools/list: %+v", listed.Tools)
	}
	if getPageTool.Annotations == nil || getPageTool.Annotations.Title != "View digitized page scan" {
		t.Fatalf("archive_GetPageImage annotations = %+v, want title %q", getPageTool.Annotations, "View digitized page scan")
	}
	outSchemaBytes, err := json.Marshal(getPageTool.OutputSchema)
	if err != nil {
		t.Fatalf("marshal outputSchema: %v", err)
	}
	var outSchema map[string]any
	if err := json.Unmarshal(outSchemaBytes, &outSchema); err != nil {
		t.Fatalf("unmarshal outputSchema: %v", err)
	}
	props, _ := outSchema["properties"].(map[string]any)
	if _, exists := props["image"]; exists {
		t.Fatalf("outputSchema must omit media field 'image': %s", outSchemaBytes)
	}

	callRes, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "archive_GetPageImage",
		Arguments: map[string]any{"recordId": "spb-gazette-1895", "page": 2},
	})
	if err != nil {
		t.Fatalf("CallTool(GetPageImage): %v", err)
	}
	if callRes.IsError {
		t.Fatalf("CallTool(GetPageImage) returned unexpected tool error: %+v", callRes.Content)
	}
	if len(callRes.Content) != 2 {
		t.Fatalf("CallTool(GetPageImage) content count = %d, want 2 (TextContent + ImageContent)", len(callRes.Content))
	}

	textBlock, ok := callRes.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] has type %T, want *mcp.TextContent", callRes.Content[0])
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(textBlock.Text), &payload); err != nil {
		t.Fatalf("unmarshal text content: %v", err)
	}
	if _, exists := payload["image"]; exists {
		t.Fatalf("TextContent JSON must omit 'image': %s", textBlock.Text)
	}
	if payload["recordId"] != "spb-gazette-1895" || payload["mimeType"] != "image/png" {
		t.Fatalf("TextContent JSON = %v, want recordId=spb-gazette-1895 mimeType=image/png", payload)
	}

	structuredBytes, err := json.Marshal(callRes.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structuredContent: %v", err)
	}
	var structured map[string]any
	if err := json.Unmarshal(structuredBytes, &structured); err != nil {
		t.Fatalf("unmarshal structuredContent: %v", err)
	}
	if _, exists := structured["image"]; exists {
		t.Fatalf("structuredContent must omit 'image': %s", structuredBytes)
	}

	imgBlock, ok := callRes.Content[1].(*mcp.ImageContent)
	if !ok {
		t.Fatalf("content[1] has type %T, want *mcp.ImageContent", callRes.Content[1])
	}
	if imgBlock.MIMEType != "image/png" {
		t.Fatalf("ImageContent.MIMEType = %q, want image/png", imgBlock.MIMEType)
	}
	decoded, err := png.Decode(bytes.NewReader(imgBlock.Data))
	if err != nil {
		t.Fatalf("ImageContent.Data is not a valid PNG: %v", err)
	}
	if decoded.Bounds().Dx() != 16 || decoded.Bounds().Dy() != 12 {
		t.Fatalf("decoded PNG size = %v, want 16x12", decoded.Bounds())
	}

	// Empty bytes omit the ImageContent block while keeping valid TextContent + structuredContent.
	svc.emptyBytesForRecord = "moscow-chronicle-1902"
	emptyRes, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "archive_GetPageImage",
		Arguments: map[string]any{"recordId": "moscow-chronicle-1902", "page": 1},
	})
	if err != nil {
		t.Fatalf("CallTool(empty bytes): %v", err)
	}
	if emptyRes.IsError || len(emptyRes.Content) != 1 {
		t.Fatalf("empty bytes result = (isError=%t, len=%d), want (false, 1)", emptyRes.IsError, len(emptyRes.Content))
	}

	// Non-empty bytes with empty dynamic mime_type_field return an MCP tool error (isError: true).
	svc.emptyBytesForRecord = ""
	svc.emptyMIMEForRecord = "spb-gazette-1895"
	badMIMERes, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "archive_GetPageImage",
		Arguments: map[string]any{"recordId": "spb-gazette-1895", "page": 1},
	})
	if err != nil {
		t.Fatalf("CallTool(empty mime): %v", err)
	}
	if !badMIMERes.IsError {
		t.Fatalf("expected isError=true for empty mime_type_field, got %+v", badMIMERes)
	}
	errText, ok := badMIMERes.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(errText.Text, "mime_type") {
		t.Fatalf("empty mime error content = %+v, want message mentioning mime_type", badMIMERes.Content)
	}
}
