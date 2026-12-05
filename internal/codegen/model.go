package codegen

import (
	mcpoptionsv1 "github.com/easyp-tech/protoc-gen-mcp/mcp/options/v1"
)

// FileModel is the shared semantic IR entrypoint for language-specific renderers.
type FileModel struct {
	ServerConfig            *mcpoptionsv1.ServerConfig
	ProtoPath               string
	GeneratedFilenamePrefix string
	Options                 Options
	PythonTypes             *PythonTypeGraph
	Services                []ServiceModel
	Prompts                 []PromptModel
	Resources               []ResourceModel
	Factory                 ServerFactoryModel
}

type ServiceModel struct {
	ProtoFullName string
	ProtoName     string
	Namespace     string
	Description   string
	Icons         []*mcpoptionsv1.Icon
	Methods       []MethodModel
}

type MethodModel struct {
	RequiredScopes   []string
	ProtoFullName    string
	ProtoName        string
	Name             string
	Title            string
	Description      string
	Examples         []string
	Deprecated       bool
	Input            TypeRef
	Output           TypeRef
	InputSchemaJSON  string
	OutputSchemaJSON string
	Annotations      *mcpoptionsv1.ToolAnnotations
	Icons            []*mcpoptionsv1.Icon
	// TaskSupport mcpoptionsv1.TaskSupport preserves execution.task_support.
	TaskSupport mcpoptionsv1.TaskSupport
	AppUI       *mcpoptionsv1.AppUIOptions
	MediaFields []MediaFieldModel
}

// MediaKind identifies the MCP media content block kind emitted for a bytes field.
type MediaKind string

const (
	// MediaKindImage represents MCP ImageContent.
	MediaKindImage MediaKind = "image"
	// MediaKindAudio represents MCP AudioContent.
	MediaKindAudio MediaKind = "audio"
)

// MediaFieldModel describes a top-level tool response bytes or repeated bytes
// field annotated with (mcp.options.v1.field).content.
type MediaFieldModel struct {
	ProtoName     string
	JSONName      string
	Kind          MediaKind
	MIMEType      string
	MIMETypeField string
	MIMETypeJSON  string
	Repeated      bool
}

type TypeRef struct {
	ProtoFullName    string
	ProtoDisplayName string
}

// PromptModel represents a single MCP prompt derived from a proto message
// marked with (mcp.options.v1.prompt).
type PromptModel struct {
	ProtoFullName string
	ProtoName     string
	Name          string
	Title         string
	Description   string
	Icons         []*mcpoptionsv1.Icon
	Arguments     []PromptArgumentModel
	Input         TypeRef
}

// PromptArgumentModel represents one argument of an MCP prompt.
type PromptArgumentModel struct {
	ProtoName   string
	Name        string
	Description string
	Required    bool
}

// ResourceModel represents a single MCP resource derived from a proto message
// marked with (mcp.options.v1.resource).
type ResourceModel struct {
	SourceFile    string
	AppUI         *mcpoptionsv1.AppResourceOptions
	ProtoFullName string
	ProtoName     string
	Name          string
	Description   string
	URI           string // Non-empty for static resources
	URITemplate   string // Non-empty for template resources
	MIMEType      string // Defaults to "application/json"
	ContentField  string // Optional singular string/bytes field to return as raw resource body
	ContentBytes  bool   // ContentField is a bytes field served as a blob
	IsTemplate    bool
	Params        []ResourceParamModel
	Annotations   *mcpoptionsv1.ResourceAnnotations
	Icons         []*mcpoptionsv1.Icon
	Output        TypeRef
}

// ResourceParamModel represents one parameter from a URI template.
type ResourceParamModel struct {
	Name string
}
