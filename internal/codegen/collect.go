package codegen

import (
	"fmt"
	"mime"
	"strings"

	"github.com/easyp-tech/protoc-gen-mcp/internal/schema"
	mcpoptionsv1 "github.com/easyp-tech/protoc-gen-mcp/mcp/options/v1"
	"github.com/google/jsonschema-go/jsonschema"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// CollectFileModel normalizes a protobuf file into the shared semantic IR used
// by language-specific renderers.
func CollectFileModel(file *protogen.File, opts Options) (FileModel, error) {
	if file.Desc.Syntax() != protoreflect.Proto3 {
		return FileModel{}, fmt.Errorf("only proto3 files are supported in MVP: %s", file.Desc.Path())
	}

	serverConfig, err := getServerConfig(file)
	if err != nil {
		return FileModel{}, err
	}
	model := FileModel{
		ServerConfig:            serverConfig,
		ProtoPath:               file.Desc.Path(),
		GeneratedFilenamePrefix: file.GeneratedFilenamePrefix,
		Options:                 opts,
		Services:                make([]ServiceModel, 0, len(file.Services)),
	}
	mediaByMessage, err := validateAndCollectMediaFields(file)
	if err != nil {
		return FileModel{}, err
	}

	var pythonGraphMethods []*protogen.Method

	for _, service := range file.Services {
		serviceMetadata, err := loadServiceMetadata(service)
		if err != nil {
			return FileModel{}, err
		}

		serviceModel := ServiceModel{
			ProtoFullName: string(service.Desc.FullName()),
			ProtoName:     string(service.Desc.Name()),
			Namespace:     serviceMetadata.Namespace,
			Description:   serviceMetadata.Description,
			Icons:         serviceMetadata.Icons,
			Methods:       make([]MethodModel, 0, len(service.Methods)),
		}

		for _, method := range service.Methods {
			methodMetadata, include, err := selectToolMethod(method)
			if err != nil {
				return FileModel{}, err
			}
			if !include {
				continue
			}
			// The official Go SDK cannot accept the 2025-11-25 task opt-in
			// or return its task lifecycle. OPTIONAL lets clients call the tool
			// normally, so it is advertised without execution.taskSupport and
			// runs synchronously. Silently dropping REQUIRED would run a
			// task-only operation synchronously, so it is rejected.
			if opts.Language == LanguageGo || opts.Language == LanguageSwift {
				switch methodMetadata.TaskSupport {
				case mcpoptionsv1.TaskSupport_TASK_SUPPORT_NONE, mcpoptionsv1.TaskSupport_TASK_SUPPORT_OPTIONAL:
				default:
					return FileModel{}, fmt.Errorf("method %s in %s: execution.task_support=%s is not supported by lang=%s: the official MCP SDK of that language does not implement the MCP 2025-11-25 Tasks lifecycle; omit execution.task_support or use TASK_SUPPORT_NONE or TASK_SUPPORT_OPTIONAL for synchronous execution", method.Desc.FullName(), file.Desc.Path(), methodMetadata.TaskSupport, opts.Language)
				}
			}

			inputSchema, err := generateSchema(method.Input, false)
			if err != nil {
				return FileModel{}, fmt.Errorf("input schema for %s: %w", method.Desc.FullName(), err)
			}
			if len(methodMetadata.Examples) > 0 {
				inputSchema.Examples = schema.MaterializeExamples(methodMetadata.Examples)
			}

			if methodMetadata.Deprecated {
				inputSchema.Deprecated = true
			}

			outputSchema, err := generateSchema(method.Output, true)
			if err != nil {
				return FileModel{}, fmt.Errorf("output schema for %s: %w", method.Desc.FullName(), err)
			}

			inputSchemaJSON, err := schema.MarshalJSON(inputSchema)
			if err != nil {
				return FileModel{}, fmt.Errorf("marshal input schema for %s: %w", method.Desc.FullName(), err)
			}
			outputSchemaJSON, err := schema.MarshalJSON(outputSchema)
			if err != nil {
				return FileModel{}, fmt.Errorf("marshal output schema for %s: %w", method.Desc.FullName(), err)
			}

			methodModel := MethodModel{
				ProtoFullName:    string(method.Desc.FullName()),
				ProtoName:        string(method.Desc.Name()),
				Name:             methodMetadata.Name,
				Title:            methodMetadata.Title,
				Description:      methodMetadata.Description,
				Examples:         methodMetadata.Examples,
				Deprecated:       methodMetadata.Deprecated,
				Input:            newTypeRef(method.Input),
				Output:           newTypeRef(method.Output),
				InputSchemaJSON:  inputSchemaJSON,
				OutputSchemaJSON: outputSchemaJSON,
				Annotations:      methodMetadata.Annotations,
				Icons:            methodMetadata.Icons,
				TaskSupport:      methodMetadata.TaskSupport,
				AppUI:            methodMetadata.AppUI,
				RequiredScopes:   methodMetadata.RequiredScopes,
				MediaFields:      append([]MediaFieldModel(nil), mediaByMessage[method.Output.Desc.FullName()]...),
			}
			if len(methodModel.Icons) == 0 {
				methodModel.Icons = serviceModel.Icons
			}

			if err := validateToolNameLength(serviceModel.Namespace, methodModel.Name); err != nil {
				return FileModel{}, fmt.Errorf("method %s: %w", method.Desc.FullName(), err)
			}

			serviceModel.Methods = append(serviceModel.Methods, methodModel)
			pythonGraphMethods = append(pythonGraphMethods, method)
		}

		if len(serviceModel.Methods) > 0 {
			model.Services = append(model.Services, serviceModel)
		}
	}

	if opts.Language == LanguagePython {
		includeCurrentFileTypes := len(pythonGraphMethods) == 0
		pythonTypes, err := collectPythonTypeGraphFromMethods(file, opts.PythonRuntime, pythonGraphMethods, includeCurrentFileTypes)
		if err != nil {
			return FileModel{}, err
		}
		model.PythonTypes = &pythonTypes
	}

	prompts, err := collectPrompts(file)
	if err != nil {
		return FileModel{}, err
	}
	model.Prompts = prompts

	resources, err := collectResources(file)
	if err != nil {
		return FileModel{}, err
	}
	model.Resources = resources
	if err := validateServerModel(model); err != nil {
		return FileModel{}, err
	}
	model.Factory = newServerFactoryModel(model)
	return model, nil
}

func selectToolMethod(method *protogen.Method) (methodMetadata, bool, error) {
	if method.Desc.IsStreamingClient() || method.Desc.IsStreamingServer() {
		return methodMetadata{}, false, fmt.Errorf("streaming RPC is not supported: %s", method.Desc.FullName())
	}

	metadata, err := loadMethodMetadata(method)
	if err != nil {
		return methodMetadata{}, false, err
	}
	if metadata.Hidden || metadata.Disabled {
		return metadata, false, nil
	}

	return metadata, true, nil
}

func generateSchema(message *protogen.Message, excludeMedia bool) (*jsonschema.Schema, error) {
	var fieldErr error

	generatedSchema, err := schema.GenerateMessageSchema(message, schema.Options{
		MessageMetadata: func(current *protogen.Message) schema.Metadata {
			metadata, err := loadMessageMetadata(current)
			if err != nil && fieldErr == nil {
				fieldErr = err
			}
			commentMetadata := parseCommentBlock(current.Comments.Leading)
			return schema.Metadata{
				Title:         metadata.Title,
				Description:   metadata.Description,
				Examples:      commentMetadata.Examples,
				TypedExamples: metadata.TypedExamples,
			}
		},
		FieldMetadata: func(field *protogen.Field) schema.FieldMetadata {
			metadata, err := loadFieldMetadata(field)
			if err != nil && fieldErr == nil {
				fieldErr = err
			}
			if excludeMedia && field.Parent == message {
				opts, optErr := getFieldOptions(field)
				if optErr != nil && fieldErr == nil {
					fieldErr = optErr
				} else if opts != nil && opts.Content != nil {
					metadata.Exclude = true
				}
			}
			return metadata.FieldMetadata
		},
		EnumMetadata: func(enum *protogen.Enum) schema.EnumMetadata {
			metadata, err := loadEnumMetadata(enum)
			if err != nil && fieldErr == nil {
				fieldErr = err
			}
			return schema.EnumMetadata{
				Title:       metadata.Title,
				Description: metadata.Description,
			}
		},
		EnumValueMetadata: func(enumValue *protogen.EnumValue) schema.EnumValueMetadata {
			metadata, err := loadEnumValueMetadata(enumValue)
			if err != nil && fieldErr == nil {
				fieldErr = err
			}
			return schema.EnumValueMetadata{
				Description: metadata.Description,
				Hidden:      metadata.Hidden,
			}
		},
	})
	if err != nil {
		return nil, err
	}
	if fieldErr != nil {
		return nil, fieldErr
	}

	return generatedSchema, nil
}

func validateAndCollectMediaFields(file *protogen.File) (map[protoreflect.FullName][]MediaFieldModel, error) {
	usedInRequest := map[protoreflect.FullName]bool{}
	topLevelResponse := map[protoreflect.FullName]bool{}
	usedNested := map[protoreflect.FullName]bool{}
	usedNonToolResponse := map[protoreflect.FullName]bool{}

	seenMessages := map[protoreflect.FullName]bool{}
	var allMessages []*protogen.Message
	trackMessage := func(msg *protogen.Message) {
		if msg == nil || msg.Desc.IsMapEntry() {
			return
		}
		fullName := msg.Desc.FullName()
		if seenMessages[fullName] {
			return
		}
		seenMessages[fullName] = true
		allMessages = append(allMessages, msg)
	}

	var walkNested func(msg *protogen.Message, target map[protoreflect.FullName]bool, visited map[protoreflect.FullName]bool)
	walkNested = func(msg *protogen.Message, target map[protoreflect.FullName]bool, visited map[protoreflect.FullName]bool) {
		if msg == nil || msg.Desc.IsMapEntry() {
			return
		}
		trackMessage(msg)
		for _, field := range msg.Fields {
			var child *protogen.Message
			if field.Desc.IsMap() {
				if field.Message != nil && len(field.Message.Fields) == 2 {
					child = field.Message.Fields[1].Message
				}
			} else {
				child = field.Message
			}
			if child == nil || child.Desc.IsMapEntry() {
				continue
			}
			fullName := child.Desc.FullName()
			if target != nil {
				target[fullName] = true
			}
			trackMessage(child)
			if visited[fullName] {
				continue
			}
			visited[fullName] = true
			walkNested(child, target, visited)
		}
	}

	for _, service := range file.Services {
		for _, method := range service.Methods {
			if method.Desc.IsStreamingClient() || method.Desc.IsStreamingServer() {
				continue
			}
			meta, err := loadMethodMetadata(method)
			if err != nil {
				return nil, err
			}
			if meta.Hidden || meta.Disabled {
				continue
			}
			trackMessage(method.Input)
			usedInRequest[method.Input.Desc.FullName()] = true
			walkNested(method.Input, usedInRequest, map[protoreflect.FullName]bool{method.Input.Desc.FullName(): true})

			trackMessage(method.Output)
			topLevelResponse[method.Output.Desc.FullName()] = true
			walkNested(method.Output, usedNested, map[protoreflect.FullName]bool{method.Output.Desc.FullName(): true})
		}
	}

	var walkDeclared func(messages []*protogen.Message) error
	walkDeclared = func(messages []*protogen.Message) error {
		for _, msg := range messages {
			if msg.Desc.IsMapEntry() {
				continue
			}
			trackMessage(msg)
			promptOpts, err := getPromptOptions(msg)
			if err != nil {
				return err
			}
			resOpts, err := getResourceOptions(msg)
			if err != nil {
				return err
			}
			if promptOpts != nil || resOpts != nil {
				usedNonToolResponse[msg.Desc.FullName()] = true
				walkNested(msg, usedNested, map[protoreflect.FullName]bool{msg.Desc.FullName(): true})
			}
			if err := walkDeclared(msg.Messages); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walkDeclared(file.Messages); err != nil {
		return nil, err
	}

	mediaByMessage := map[protoreflect.FullName][]MediaFieldModel{}
	for _, msg := range allMessages {
		msgFullName := msg.Desc.FullName()
		for _, field := range msg.Fields {
			opts, err := getFieldOptions(field)
			if err != nil {
				return nil, err
			}
			if opts == nil || opts.Content == nil {
				continue
			}
			if usedInRequest[msgFullName] {
				return nil, fmt.Errorf("field %s: (mcp.options.v1.field).content is not allowed on request fields", field.Desc.FullName())
			}
			if usedNested[msgFullName] || usedNonToolResponse[msgFullName] {
				return nil, fmt.Errorf("field %s: (mcp.options.v1.field).content is only allowed on top-level fields of a tool response message", field.Desc.FullName())
			}
			if !topLevelResponse[msgFullName] {
				// Message is not used by any active RPC, prompt, or resource in this file
				// (for example, it lives in a shared messages.proto imported by service.proto,
				// or only belongs to a hidden RPC). Skip silently here; when imported as an
				// RPC response in a service file, it is validated as a top-level response there.
				continue
			}
			if field.Desc.ContainingOneof() != nil && !field.Desc.ContainingOneof().IsSynthetic() {
				return nil, fmt.Errorf("field %s: (mcp.options.v1.field).content is not allowed inside a oneof", field.Desc.FullName())
			}
			if field.Desc.IsMap() || field.Desc.Kind() != protoreflect.BytesKind {
				return nil, fmt.Errorf("field %s: (mcp.options.v1.field).content requires a bytes or repeated bytes field, got %s", field.Desc.FullName(), field.Desc.Kind())
			}

			var kind MediaKind
			switch opts.Content.GetKind() {
			case mcpoptionsv1.ContentKind_CONTENT_KIND_IMAGE:
				kind = MediaKindImage
			case mcpoptionsv1.ContentKind_CONTENT_KIND_AUDIO:
				kind = MediaKindAudio
			default:
				return nil, fmt.Errorf("field %s: (mcp.options.v1.field).content.kind must be CONTENT_KIND_IMAGE or CONTENT_KIND_AUDIO", field.Desc.FullName())
			}

			mimeType := strings.TrimSpace(opts.Content.GetMimeType())
			mimeTypeField := strings.TrimSpace(opts.Content.GetMimeTypeField())
			if mimeType != "" && mimeTypeField != "" {
				return nil, fmt.Errorf("field %s: (mcp.options.v1.field).content mime_type and mime_type_field are mutually exclusive", field.Desc.FullName())
			}
			if mimeType == "" && mimeTypeField == "" {
				return nil, fmt.Errorf("field %s: (mcp.options.v1.field).content requires either mime_type or mime_type_field", field.Desc.FullName())
			}

			var mimeTypeJSON string
			if mimeType != "" {
				mediaType, _, err := mime.ParseMediaType(mimeType)
				if err != nil || !strings.Contains(mediaType, "/") {
					return nil, fmt.Errorf("field %s: invalid content mime_type %q", field.Desc.FullName(), mimeType)
				}
			} else {
				sibling := msg.Desc.Fields().ByName(protoreflect.Name(mimeTypeField))
				if sibling == nil {
					return nil, fmt.Errorf("field %s: content.mime_type_field %q does not exist on message %s", field.Desc.FullName(), mimeTypeField, msgFullName)
				}
				if sibling.Kind() != protoreflect.StringKind || sibling.IsList() || sibling.IsMap() {
					return nil, fmt.Errorf("field %s: content.mime_type_field %q must be a singular string field", field.Desc.FullName(), mimeTypeField)
				}
				if sibling.ContainingOneof() != nil && !sibling.ContainingOneof().IsSynthetic() {
					return nil, fmt.Errorf("field %s: content.mime_type_field %q must not be inside a oneof", field.Desc.FullName(), mimeTypeField)
				}
				mimeTypeJSON = sibling.JSONName()
			}

			mediaByMessage[msgFullName] = append(mediaByMessage[msgFullName], MediaFieldModel{
				ProtoName:     string(field.Desc.Name()),
				JSONName:      field.Desc.JSONName(),
				Kind:          kind,
				MIMEType:      mimeType,
				MIMETypeField: mimeTypeField,
				MIMETypeJSON:  mimeTypeJSON,
				Repeated:      field.Desc.IsList(),
			})
		}
	}

	return mediaByMessage, nil
}

func newTypeRef(message *protogen.Message) TypeRef {
	return TypeRef{
		ProtoFullName:    string(message.Desc.FullName()),
		ProtoDisplayName: string(message.Desc.Name()),
	}
}

// maxToolNameLength is the maximum allowed length for a fully qualified MCP
// tool name (namespace + "_" + methodName). Claude Desktop and several MCP
// clients enforce a 64-character limit.
const maxToolNameLength = 64

// validateToolNameLength checks that the fully qualified MCP tool name does not
// exceed maxToolNameLength after dot-to-underscore normalization.
func validateToolNameLength(namespace, methodName string) error {
	namespace = normalizeSegment(namespace)
	methodName = normalizeSegment(methodName)

	var fullName string
	if namespace == "" {
		fullName = methodName
	} else {
		fullName = namespace + "_" + methodName
	}

	if len(fullName) > maxToolNameLength {
		return fmt.Errorf("tool name %q exceeds maximum length: %d > %d", fullName, len(fullName), maxToolNameLength)
	}

	return nil
}

// normalizeSegment replaces dots with underscores and trims whitespace,
// mirroring the runtime normalizeToolSegment behavior.
func normalizeSegment(segment string) string {
	segment = strings.TrimSpace(segment)
	if segment == "" {
		return ""
	}
	return strings.ReplaceAll(segment, ".", "_")
}
