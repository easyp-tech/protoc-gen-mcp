package codegen

import (
	"path"
	"strings"

	mcpoptionsv1 "github.com/easyp-tech/protoc-gen-mcp/mcp/options/v1"
)

// appsExtensionID and appsMIMEType mirror mcpruntime.AppExtensionID and
// mcpruntime.AppHTMLMIMEType.
const (
	appsExtensionID = "io.modelcontextprotocol/ui"
	appsMIMEType    = "text/html;profile=mcp-app"
)

// ServerFactoryModel describes the file-scoped server factory every target
// generates, following render_go_server.go.
type ServerFactoryModel struct {
	// Emit is set when the file has a server option or needs MCP Apps.
	Emit             bool
	Name             string
	Title            string
	Version          string
	Instructions     string
	InstructionsFile string
	Apps             bool
	// HTTP is set when the file declares a server option; the generated HTTP
	// handler serves it, protected by OAuth when OAuth is non-nil.
	HTTP  bool
	OAuth *mcpoptionsv1.OAuthConfig
}

func newServerFactoryModel(model FileModel) ServerFactoryModel {
	apps := modelNeedsApps(model)
	factory := ServerFactoryModel{
		Emit:    model.ServerConfig != nil || apps,
		Name:    path.Base(model.ProtoPath),
		Version: "v0.0.1",
		Apps:    apps,
	}
	if model.ServerConfig != nil {
		factory.HTTP = true
		factory.OAuth = model.ServerConfig.GetOauth()
		if model.ServerConfig.GetName() != "" {
			factory.Name = model.ServerConfig.GetName()
		}
		if model.ServerConfig.GetVersion() != "" {
			factory.Version = model.ServerConfig.GetVersion()
		}
		factory.Title = strings.TrimSpace(model.ServerConfig.GetTitle())
		factory.Instructions = model.ServerConfig.GetInstructions()
		factory.InstructionsFile = strings.TrimSpace(model.ServerConfig.GetInstructionsFile())
	}
	return factory
}

// gencodeVersionFor selects the minimum runtime API version required by a
// generated file. Files that do not use v1.2.0 runtime features (media fields,
// server title, instructions, or instructions_file) stay on version 1 so
// existing v1.1.0 golden output and runtimes remain compatible.
func gencodeVersionFor(hasMedia bool, factory ServerFactoryModel) string {
	if hasMedia || factory.Title != "" || factory.Instructions != "" || factory.InstructionsFile != "" {
		return "2"
	}
	return "1"
}

func modelGencodeVersion(model FileModel) string {
	for _, service := range model.Services {
		for _, method := range service.Methods {
			if len(method.MediaFields) > 0 {
				return "2"
			}
		}
	}
	return gencodeVersionFor(false, model.Factory)
}
