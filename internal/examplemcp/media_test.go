package examplemcp_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/easyp-tech/protoc-gen-mcp/internal/examplemcp"
	examplev1 "github.com/easyp-tech/protoc-gen-mcp/internal/testproto/example/v1"
	mediav1 "github.com/easyp-tech/protoc-gen-mcp/internal/testproto/media/v1"
	"github.com/easyp-tech/protoc-gen-mcp/mcpruntime"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"
)

type mediaHandler struct {
	pageResp  *mediav1.GetPageImageResponse
	audioResp *mediav1.GetAudioClipResponse
}

func (h *mediaHandler) GetPageImage(_ context.Context, _ *mediav1.GetPageImageRequest) (*mediav1.GetPageImageResponse, error) {
	return h.pageResp, nil
}

func (h *mediaHandler) GetAudioClip(_ context.Context, _ *mediav1.GetAudioClipRequest) (*mediav1.GetAudioClipResponse, error) {
	return h.audioResp, nil
}

func TestMediaServerInMemoryContract(t *testing.T) {
	ctx := context.Background()
	handler := &mediaHandler{
		pageResp: &mediav1.GetPageImageResponse{
			RecordId: "rus-lib-1899",
			Page:     7,
			Image:    []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10},
			MimeType: "image/jpeg",
			Width:    1200,
			Height:   1800,
			Url:      proto.String("https://library.example/items/rus-lib-1899/7"),
		},
		audioResp: &mediav1.GetAudioClipResponse{
			ClipId:             "oral-history-1945",
			Audio:              []byte("RIFF\x24\x00\x00\x00WAVE"),
			WaveformThumbnails: [][]byte{{0x89, 0x50, 0x4E, 0x47, 0x01}, {}, {0x89, 0x50, 0x4E, 0x47, 0x02}},
			DurationSeconds:    42,
		},
	}

	var middlewareHits int
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server, err := mediav1.NewMediaMCPServer(
		ctx,
		mediav1.MediaMCPHandlers{MediaAPI: handler},
		mcpruntime.WithLogger(logger),
		mcpruntime.WithReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				middlewareHits++
				return next(ctx, method, req)
			}
		}),
	)
	if err != nil {
		t.Fatalf("NewMediaMCPServer: %v", err)
	}
	if err := examplev1.RegisterExampleAPITools(server, &examplemcp.Handler{}); err != nil {
		t.Fatalf("RegisterExampleAPITools: %v", err)
	}

	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server.Connect: %v", err)
	}
	defer func() { _ = serverSession.Close() }()

	client := mcp.NewClient(&mcp.Implementation{Name: "media-test-client", Version: "v0.0.1"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}
	defer func() { _ = clientSession.Close() }()

	wantInstructionsBytes, err := os.ReadFile(filepath.Join(repoRoot(t), "internal/testproto/media/v1/testdata/instructions.md"))
	if err != nil {
		t.Fatalf("read instructions.md: %v", err)
	}
	initRes := clientSession.InitializeResult()
	if initRes.ServerInfo.Title != "Media Fixture Server" {
		t.Fatalf("ServerInfo.Title = %q, want Media Fixture Server", initRes.ServerInfo.Title)
	}
	if initRes.Instructions != string(wantInstructionsBytes) {
		t.Fatalf("Instructions = %q, want %q", initRes.Instructions, string(wantInstructionsBytes))
	}
	if middlewareHits == 0 {
		t.Fatal("expected receiving middleware to run")
	}

	listed, err := clientSession.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	toolsByName := map[string]*mcp.Tool{}
	for _, tool := range listed.Tools {
		toolsByName[tool.Name] = tool
	}

	// Verify annotations.title across both MediaAPI and ExampleAPI.
	pageTool := toolsByName["media_GetPageImage"]
	if pageTool == nil || pageTool.Annotations == nil || pageTool.Annotations.Title != "Fetch page scan" {
		t.Fatalf("media_GetPageImage annotations = %+v", pageTool)
	}
	healthTool := toolsByName["example_Health"]
	if healthTool == nil || healthTool.Annotations == nil || healthTool.Annotations.Title != "Health status" {
		t.Fatalf("example_Health annotations = %+v", healthTool)
	}

	// Verify outputSchema omits media fields.
	pageOutSchema, _ := json.Marshal(pageTool.OutputSchema)
	if strings.Contains(string(pageOutSchema), `"image"`) {
		t.Fatalf("media_GetPageImage outputSchema still contains image: %s", pageOutSchema)
	}

	// Verify exact 64-bit integer_value survives server JSON-RPC wire serialization in tools/list.
	// Note: go-sdk's typed Client.ListTools decodes Tool.InputSchema into `any` (float64),
	// so verify the raw JSON-RPC bytes emitted by the server over IOTransport.
	wireInR, wireInW := io.Pipe()
	wireOutR, wireOutW := io.Pipe()
	ioSess, err := server.Connect(ctx, &mcp.IOTransport{Reader: wireInR, Writer: wireOutW}, nil)
	if err != nil {
		t.Fatalf("server.Connect(IOTransport): %v", err)
	}
	defer func() {
		_ = wireInW.Close()
		_ = wireOutR.Close()
		_ = ioSess.Close()
	}()
	wireReader := bufio.NewReader(wireOutR)
	writeLine := func(line string) {
		t.Helper()
		if _, err := io.WriteString(wireInW, line+"\n"); err != nil {
			t.Fatalf("write wire request: %v", err)
		}
	}
	readLine := func() string {
		t.Helper()
		line, err := wireReader.ReadString('\n')
		if err != nil {
			t.Fatalf("read wire response: %v", err)
		}
		return line
	}
	writeLine(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"wire","version":"0.0.1"}}}`)
	_ = readLine()
	writeLine(`{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}`)
	writeLine(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	rawToolsList := readLine()
	if !strings.Contains(rawToolsList, "9007199254740993") {
		t.Fatalf("raw tools/list wire JSON lost 9007199254740993: %s", rawToolsList)
	}
	if strings.Contains(rawToolsList, "9007199254740992") {
		t.Fatalf("raw tools/list wire JSON rounded 9007199254740993 to float64: %s", rawToolsList)
	}

	// 1. GetPageImage returns TextContent (without image) + ImageContent + structuredContent (without image).
	pageRes, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "media_GetPageImage",
		Arguments: map[string]any{"recordId": "rus-lib-1899", "page": 7},
	})
	if err != nil {
		t.Fatalf("CallTool(GetPageImage): %v", err)
	}
	if pageRes.IsError || len(pageRes.Content) != 2 {
		t.Fatalf("GetPageImage = (isError=%t, len=%d), want (false, 2)", pageRes.IsError, len(pageRes.Content))
	}
	textBlock, ok := pageRes.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] type = %T, want *mcp.TextContent", pageRes.Content[0])
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(textBlock.Text), &payload); err != nil {
		t.Fatalf("unmarshal text content: %v", err)
	}
	if _, hasImage := payload["image"]; hasImage {
		t.Fatalf("TextContent JSON contains media field image: %s", textBlock.Text)
	}
	structuredRaw, _ := json.Marshal(pageRes.StructuredContent)
	if strings.Contains(string(structuredRaw), `"image"`) {
		t.Fatalf("structuredContent contains media field image: %s", structuredRaw)
	}
	imgBlock, ok := pageRes.Content[1].(*mcp.ImageContent)
	if !ok {
		t.Fatalf("content[1] type = %T, want *mcp.ImageContent", pageRes.Content[1])
	}
	if imgBlock.MIMEType != "image/jpeg" || !bytes.Equal(imgBlock.Data, handler.pageResp.Image) {
		t.Fatalf("ImageContent = (mime=%q, bytes=%x), want (image/jpeg, %x)", imgBlock.MIMEType, imgBlock.Data, handler.pageResp.Image)
	}

	// 2. GetAudioClip returns TextContent + AudioContent + 2 non-empty ImageContent thumbnails in field order.
	audioRes, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "media_GetAudioClip",
		Arguments: map[string]any{"clipId": "oral-history-1945"},
	})
	if err != nil {
		t.Fatalf("CallTool(GetAudioClip): %v", err)
	}
	if audioRes.IsError || len(audioRes.Content) != 4 {
		t.Fatalf("GetAudioClip = (isError=%t, len=%d), want (false, 4)", audioRes.IsError, len(audioRes.Content))
	}
	audioBlock, ok := audioRes.Content[1].(*mcp.AudioContent)
	if !ok || audioBlock.MIMEType != "audio/wav" || !bytes.Equal(audioBlock.Data, handler.audioResp.Audio) {
		t.Fatalf("content[1] = %#v, want AudioContent(audio/wav)", audioRes.Content[1])
	}
	thumb1, ok1 := audioRes.Content[2].(*mcp.ImageContent)
	thumb2, ok2 := audioRes.Content[3].(*mcp.ImageContent)
	if !ok1 || !ok2 || thumb1.MIMEType != "image/png" || !bytes.Equal(thumb1.Data, []byte{0x89, 0x50, 0x4E, 0x47, 0x01}) ||
		thumb2.MIMEType != "image/png" || !bytes.Equal(thumb2.Data, []byte{0x89, 0x50, 0x4E, 0x47, 0x02}) {
		t.Fatalf("thumbnails = (%#v, %#v), want two PNG ImageContent blocks", audioRes.Content[2], audioRes.Content[3])
	}

	// 3. Empty bytes omit the media block cleanly.
	handler.pageResp = &mediav1.GetPageImageResponse{
		RecordId: "rus-lib-1899",
		Page:     8,
		MimeType: "",
		Width:    0,
		Height:   0,
	}
	emptyRes, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "media_GetPageImage",
		Arguments: map[string]any{"recordId": "rus-lib-1899", "page": 8},
	})
	if err != nil {
		t.Fatalf("CallTool(empty bytes): %v", err)
	}
	if emptyRes.IsError || len(emptyRes.Content) != 1 {
		t.Fatalf("empty bytes result = (isError=%t, len=%d), want (false, 1)", emptyRes.IsError, len(emptyRes.Content))
	}

	// 4. Non-empty bytes with empty mime_type_field return tool error (isError: true).
	handler.pageResp = &mediav1.GetPageImageResponse{
		RecordId: "rus-lib-1899",
		Page:     9,
		Image:    []byte{1, 2, 3},
		MimeType: "   ",
		Width:    10,
		Height:   10,
	}
	badMimeRes, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "media_GetPageImage",
		Arguments: map[string]any{"recordId": "rus-lib-1899", "page": 9},
	})
	if err != nil {
		t.Fatalf("CallTool(empty mime): %v", err)
	}
	if !badMimeRes.IsError {
		t.Fatalf("expected isError=true for empty mime_type, got %+v", badMimeRes)
	}
	errBlock, ok := badMimeRes.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(errBlock.Text, "mime_type") {
		t.Fatalf("error block = %+v, want mime_type mentioned", badMimeRes.Content)
	}

	// 5. Caller options can override generated Title / Instructions if desired.
	overrideServer, err := mediav1.NewMediaMCPServer(
		ctx,
		mediav1.MediaMCPHandlers{MediaAPI: handler},
		mcpruntime.WithTitle("Custom Title"),
		mcpruntime.WithInstructions("Custom Instructions"),
	)
	if err != nil {
		t.Fatalf("NewMediaMCPServer override: %v", err)
	}
	ct2, st2 := mcp.NewInMemoryTransports()
	ss2, err := overrideServer.Connect(ctx, st2, nil)
	if err != nil {
		t.Fatalf("override server.Connect: %v", err)
	}
	defer func() { _ = ss2.Close() }()
	cs2, err := client.Connect(ctx, ct2, nil)
	if err != nil {
		t.Fatalf("override client.Connect: %v", err)
	}
	defer func() { _ = cs2.Close() }()
	if cs2.InitializeResult().ServerInfo.Title != "Custom Title" || cs2.InitializeResult().Instructions != "Custom Instructions" {
		t.Fatalf("override initialize = (%q, %q)", cs2.InitializeResult().ServerInfo.Title, cs2.InitializeResult().Instructions)
	}
}
