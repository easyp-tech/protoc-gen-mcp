package mcpruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"weak"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// sdkServerRegistries keeps duplicate-name validation scoped to the SDK server.
// Weak keys and cleanup let short-lived servers, their handlers and their
// registry entries be collected without requiring a separate runtime Close API.
var sdkServerRegistries sync.Map

// RegisterSDKProtoTool registers a generated protobuf-backed tool with the
// official Go MCP SDK. JSON Schema and ProtoJSON remain generator-owned.
func RegisterSDKProtoTool[Req proto.Message, Resp proto.Message](
	server *mcp.Server,
	spec ToolSpec[Req, Resp],
	options ...RegisterOption,
) error {
	if server == nil {
		return errors.New("mcpruntime: server is nil")
	}
	if strings.TrimSpace(spec.Name) == "" || normalizeToolSegment(spec.Name) == "" {
		return fmt.Errorf("mcpruntime: invalid tool name %q", spec.Name)
	}
	if spec.NewRequest == nil || spec.NewResponse == nil || spec.Handler == nil {
		return fmt.Errorf("mcpruntime: tool %q requires request, response and handler constructors", spec.Name)
	}
	_, inputResolved, err := loadSchema(spec.InputSchemaJSON)
	if err != nil {
		return fmt.Errorf("mcpruntime: tool %q input schema: %w", spec.Name, err)
	}
	_, outputResolved, err := loadSchema(spec.OutputSchemaJSON)
	if err != nil {
		return fmt.Errorf("mcpruntime: tool %q output schema: %w", spec.Name, err)
	}

	opts := resolveOptions(spec.Namespace, options)
	fullName := qualifyToolName(opts.Namespace, spec.Name)

	icons := make([]mcp.Icon, 0, len(spec.Icons))
	for _, icon := range spec.Icons {
		icons = append(icons, mcp.Icon{
			Source:   icon.URL,
			MIMEType: icon.MIMEType,
			Sizes:    slices.Clone(icon.Sizes),
			Theme:    mcp.IconTheme(icon.Theme),
		})
	}
	tool := &mcp.Tool{
		Name:         fullName,
		Title:        spec.Title,
		Description:  spec.Description,
		InputSchema:  json.RawMessage(spec.InputSchemaJSON),
		OutputSchema: json.RawMessage(spec.OutputSchemaJSON),
		Annotations:  sdkToolAnnotations(spec.Annotations),
		Icons:        icons,
	}

	// Explicit registration options override UI metadata declared on the RPC.
	// The tool's ordinary result remains available to clients without MCP Apps.
	ui, found := opts.appUIFor(spec.Name, fullName)
	if !found && spec.AppUI != nil {
		ui, found = *spec.AppUI, true
	}
	if found {
		if err := validateAppUI(ui); err != nil {
			return fmt.Errorf("mcpruntime: tool %q UI: %w", fullName, err)
		}
		tool.Meta = mcp.Meta{"ui": ui.metadata()}
	}
	if err := validateMediaFields(spec.Name, spec.MediaFields); err != nil {
		return err
	}
	mediaFields := slices.Clone(spec.MediaFields)

	// Reserve only after all schema and metadata validation succeeds so a
	// failed registration does not block a subsequent valid attempt.
	spec.RequiredScopes = slices.Clone(spec.RequiredScopes)
	if err := reserveSDKToolName(server, fullName, spec.RequiredScopes); err != nil {
		return err
	}

	server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if len(spec.RequiredScopes) > 0 {
			if req == nil || req.Extra == nil || req.Extra.TokenInfo == nil {
				return sdkToolError(errors.New("permission denied: an authenticated token is required")), nil
			}
			for _, required := range spec.RequiredScopes {
				if !slices.Contains(req.Extra.TokenInfo.Scopes, required) {
					return sdkToolError(fmt.Errorf("permission denied: missing required scope %q", required)), nil
				}
			}
		}
		rawArgs := json.RawMessage("{}")
		if req != nil && req.Params != nil && len(req.Params.Arguments) > 0 {
			rawArgs = req.Params.Arguments
		}
		if err := validateJSON(rawArgs, inputResolved); err != nil {
			return sdkToolError(fmt.Errorf("invalid arguments for tool %q: %w", fullName, err)), nil
		}
		request := spec.NewRequest()
		if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(rawArgs, request); err != nil {
			return sdkToolError(fmt.Errorf("invalid arguments for tool %q: %w", fullName, err)), nil
		}

		response, err := spec.Handler(ctx, request)
		if err != nil {
			return sdkToolError(err), nil
		}
		var empty Resp
		if any(response) == any(empty) {
			response = spec.NewResponse()
		}

		if len(mediaFields) == 0 {
			raw, err := (protojson.MarshalOptions{EmitDefaultValues: true}).Marshal(response)
			if err != nil {
				return nil, fmt.Errorf("mcpruntime: marshal output for tool %q: %w", fullName, err)
			}
			if err := validateJSON(raw, outputResolved); err != nil {
				return nil, fmt.Errorf("mcpruntime: validate output for tool %q: %w", fullName, err)
			}
			return &mcp.CallToolResult{
				Content:           []mcp.Content{&mcp.TextContent{Text: string(raw)}},
				StructuredContent: json.RawMessage(raw),
			}, nil
		}

		mediaBlocks, toolErr, err := extractMediaContent(fullName, response, mediaFields)
		if err != nil {
			return nil, err
		}
		if toolErr != nil {
			return sdkToolError(toolErr), nil
		}

		raw, err := marshalOutputWithoutMedia(fullName, response, mediaFields)
		if err != nil {
			return nil, err
		}
		if err := validateJSON(raw, outputResolved); err != nil {
			return nil, fmt.Errorf("mcpruntime: validate output for tool %q: %w", fullName, err)
		}
		content := make([]mcp.Content, 0, 1+len(mediaBlocks))
		content = append(content, &mcp.TextContent{Text: string(raw)})
		content = append(content, mediaBlocks...)
		return &mcp.CallToolResult{
			Content:           content,
			StructuredContent: json.RawMessage(raw),
		}, nil
	})
	return nil
}

func validateMediaFields(toolName string, fields []MediaField) error {
	for _, mf := range fields {
		if strings.TrimSpace(mf.ProtoName) == "" || strings.TrimSpace(mf.JSONName) == "" {
			return fmt.Errorf("mcpruntime: tool %q media field requires proto and JSON names", toolName)
		}
		if mf.Kind != ContentKindImage && mf.Kind != ContentKindAudio {
			return fmt.Errorf("mcpruntime: tool %q media field %q has unsupported kind %q", toolName, mf.ProtoName, mf.Kind)
		}
		hasStatic := strings.TrimSpace(mf.MIMEType) != ""
		hasField := strings.TrimSpace(mf.MIMETypeField) != ""
		if hasStatic == hasField {
			return fmt.Errorf("mcpruntime: tool %q media field %q requires exactly one of MIMEType or MIMETypeField", toolName, mf.ProtoName)
		}
	}
	return nil
}

func extractMediaContent(toolName string, response proto.Message, fields []MediaField) ([]mcp.Content, error, error) {
	msg := response.ProtoReflect()
	desc := msg.Descriptor()
	var blocks []mcp.Content

	for _, mf := range fields {
		fd := desc.Fields().ByName(protoreflect.Name(mf.ProtoName))
		if fd == nil {
			return nil, nil, fmt.Errorf("mcpruntime: tool %q media field %q not found on %s", toolName, mf.ProtoName, desc.FullName())
		}

		var blobs [][]byte
		if fd.IsList() {
			list := msg.Get(fd).List()
			for i := 0; i < list.Len(); i++ {
				if b := list.Get(i).Bytes(); len(b) > 0 {
					blobs = append(blobs, slices.Clone(b))
				}
			}
		} else if !fd.HasPresence() || msg.Has(fd) {
			if b := msg.Get(fd).Bytes(); len(b) > 0 {
				blobs = append(blobs, slices.Clone(b))
			}
		}

		if len(blobs) == 0 {
			continue
		}

		mimeType := strings.TrimSpace(mf.MIMEType)
		if mf.MIMETypeField != "" {
			mfd := desc.Fields().ByName(protoreflect.Name(mf.MIMETypeField))
			if mfd == nil {
				return nil, nil, fmt.Errorf("mcpruntime: tool %q mime_type_field %q not found on %s", toolName, mf.MIMETypeField, desc.FullName())
			}
			if !mfd.HasPresence() || msg.Has(mfd) {
				mimeType = strings.TrimSpace(msg.Get(mfd).String())
			}
			if mimeType == "" {
				return nil, fmt.Errorf("tool %q: media field %q has non-empty data but %q is empty", toolName, mf.ProtoName, mf.MIMETypeField), nil
			}
		}

		for _, b := range blobs {
			switch mf.Kind {
			case ContentKindImage:
				blocks = append(blocks, &mcp.ImageContent{Data: b, MIMEType: mimeType})
			case ContentKindAudio:
				blocks = append(blocks, &mcp.AudioContent{Data: b, MIMEType: mimeType})
			}
		}
	}

	return blocks, nil, nil
}

func marshalOutputWithoutMedia(toolName string, response proto.Message, fields []MediaField) ([]byte, error) {
	cloned := proto.Clone(response)
	refl := cloned.ProtoReflect()
	desc := refl.Descriptor()
	for _, mf := range fields {
		if fd := desc.Fields().ByName(protoreflect.Name(mf.ProtoName)); fd != nil {
			refl.Clear(fd)
		}
	}

	raw, err := (protojson.MarshalOptions{EmitDefaultValues: true}).Marshal(cloned)
	if err != nil {
		return nil, fmt.Errorf("mcpruntime: marshal output for tool %q: %w", toolName, err)
	}

	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("mcpruntime: parse output JSON for tool %q: %w", toolName, err)
	}
	for _, mf := range fields {
		delete(obj, mf.JSONName)
	}
	stripped, err := json.Marshal(obj)
	if err != nil {
		return nil, fmt.Errorf("mcpruntime: encode output JSON for tool %q: %w", toolName, err)
	}
	return stripped, nil
}

func sdkToolError(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}
}

func sdkToolAnnotations(a *ToolAnnotations) *mcp.ToolAnnotations {
	if a == nil {
		return nil
	}
	result := &mcp.ToolAnnotations{
		Title:           a.Title,
		DestructiveHint: a.DestructiveHint,
		OpenWorldHint:   a.OpenWorldHint,
	}
	if a.ReadOnlyHint != nil {
		result.ReadOnlyHint = *a.ReadOnlyHint
	}
	if a.IdempotentHint != nil {
		result.IdempotentHint = *a.IdempotentHint
	}
	return result
}

func reserveSDKToolName(server *mcp.Server, name string, scopes []string) error {
	defer runtime.KeepAlive(server)
	key := weak.Make(server)
	registryAny, loaded := sdkServerRegistries.LoadOrStore(key, &serverRegistry{
		tools: make(map[string][]string),
	})
	if !loaded {
		// Neither the cleanup argument nor the registry may retain the server.
		runtime.AddCleanup(server, func(key weak.Pointer[mcp.Server]) {
			sdkServerRegistries.Delete(key)
		}, key)
	}
	registry := registryAny.(*serverRegistry)
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if _, exists := registry.tools[name]; exists {
		return fmt.Errorf("mcpruntime: tool %q is already registered on this server", name)
	}
	registry.tools[name] = slices.Clone(scopes)
	return nil
}

// registeredSDKToolScopes returns a stable snapshot for OAuth discovery. These
// scopes describe optional tool access; they are not server-wide requirements.
func registeredSDKToolScopes(server *mcp.Server) []string {
	defer runtime.KeepAlive(server)
	registryAny, ok := sdkServerRegistries.Load(weak.Make(server))
	if !ok {
		return nil
	}
	registry := registryAny.(*serverRegistry)
	registry.mu.Lock()
	defer registry.mu.Unlock()
	var scopes []string
	for _, required := range registry.tools {
		scopes = append(scopes, required...)
	}
	slices.Sort(scopes)
	return slices.Compact(scopes)
}

func registeredSDKToolRequiredScopes(server *mcp.Server, name string) []string {
	defer runtime.KeepAlive(server)
	registryAny, ok := sdkServerRegistries.Load(weak.Make(server))
	if !ok {
		return nil
	}
	registry := registryAny.(*serverRegistry)
	registry.mu.Lock()
	defer registry.mu.Unlock()
	return slices.Clone(registry.tools[name])
}
