package mcpruntime

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type configuredServerConfig struct {
	title               string
	instructions        string
	logger              *slog.Logger
	serverOptionHooks   []func(*mcp.ServerOptions)
	receivingMiddleware []mcp.Middleware
	sendingMiddleware   []mcp.Middleware
}

// ServerOption customizes a server built by NewConfiguredServer or a generated
// New<File>MCPServer factory without clobbering protobuf-declared instructions
// or MCP Apps capabilities.
type ServerOption func(*configuredServerConfig)

// WithTitle sets the human-readable Implementation.Title reported during MCP
// initialization.
func WithTitle(title string) ServerOption {
	return func(cfg *configuredServerConfig) {
		cfg.title = title
	}
}

// WithInstructions sets mcp.ServerOptions.Instructions reported during MCP
// initialization.
func WithInstructions(instructions string) ServerOption {
	return func(cfg *configuredServerConfig) {
		cfg.instructions = instructions
	}
}

// WithLogger configures mcp.ServerOptions.Logger for server activity logging.
func WithLogger(logger *slog.Logger) ServerOption {
	return func(cfg *configuredServerConfig) {
		cfg.logger = logger
	}
}

// WithServerOptions applies a mutator to mcp.ServerOptions after protobuf-declared
// instructions, logger, and MCP Apps capabilities have been populated. The hook
// receives those pre-populated fields so modifying one field preserves the others;
// reassigning Instructions or Capabilities inside the hook overrides them.
func WithServerOptions(configure func(*mcp.ServerOptions)) ServerOption {
	return func(cfg *configuredServerConfig) {
		if configure != nil {
			cfg.serverOptionHooks = append(cfg.serverOptionHooks, configure)
		}
	}
}

// WithReceivingMiddleware registers one or more receiving middleware wrappers
// on the constructed *mcp.Server.
func WithReceivingMiddleware(middleware ...mcp.Middleware) ServerOption {
	return func(cfg *configuredServerConfig) {
		cfg.receivingMiddleware = append(cfg.receivingMiddleware, middleware...)
	}
}

// WithSendingMiddleware registers one or more sending middleware wrappers on
// the constructed *mcp.Server.
func WithSendingMiddleware(middleware ...mcp.Middleware) ServerOption {
	return func(cfg *configuredServerConfig) {
		cfg.sendingMiddleware = append(cfg.sendingMiddleware, middleware...)
	}
}

// NewConfiguredServer enables MCP Apps when selected by protobuf options and
// applies optional ServerOption customizers (title, instructions, logger,
// mcp.ServerOptions hooks, and middleware).
// The official SDK owns version negotiation, sessions, tools and transports.
func NewConfiguredServer(name, version string, apps bool, opts ...ServerOption) (*mcp.Server, error) {
	if name == "" {
		return nil, errors.New("mcpruntime: configured server needs a name")
	}
	if version == "" {
		version = "v0.0.1"
	}
	var cfg configuredServerConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	var options *mcp.ServerOptions
	ensureOptions := func() *mcp.ServerOptions {
		if options == nil {
			options = &mcp.ServerOptions{}
		}
		return options
	}
	if apps {
		capabilities := AppCapabilities()
		// Supplying capabilities replaces the SDK defaults, so preserve logging
		// while adding the Apps extension. Other capabilities remain inferred.
		capabilities.Logging = &mcp.LoggingCapabilities{}
		ensureOptions().Capabilities = capabilities
	}
	if cfg.instructions != "" {
		ensureOptions().Instructions = cfg.instructions
	}
	if cfg.logger != nil {
		ensureOptions().Logger = cfg.logger
	}
	for _, hook := range cfg.serverOptionHooks {
		hook(ensureOptions())
	}

	server := mcp.NewServer(&mcp.Implementation{
		Name:    name,
		Title:   cfg.title,
		Version: version,
	}, options)
	if len(cfg.receivingMiddleware) > 0 {
		server.AddReceivingMiddleware(cfg.receivingMiddleware...)
	}
	if len(cfg.sendingMiddleware) > 0 {
		server.AddSendingMiddleware(cfg.sendingMiddleware...)
	}
	return server, nil
}

// ReadEmbeddedText reads a UTF-8 text asset (such as server instructions_file)
// from an embedded filesystem generated alongside *.mcp.go.
func ReadEmbeddedText(assets fs.FS, assetPath string) (string, error) {
	if assets == nil {
		return "", errors.New("mcpruntime: embedded assets filesystem is nil")
	}
	data, err := fs.ReadFile(assets, assetPath)
	if err != nil {
		return "", fmt.Errorf("mcpruntime: read embedded file %q: %w", assetPath, err)
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("mcpruntime: embedded file %q must be valid UTF-8", assetPath)
	}
	return string(data), nil
}

// NewConfiguredHTTPHandler creates a protected or open stateless SDK endpoint.
// A custom verifier overrides JWKS. When JWKS is configured, nil verifier
// enables built-in JWT verification without requiring application auth code.
func NewConfiguredHTTPHandler(server *mcp.Server, oauth *OAuthResourceServer, verifier auth.TokenVerifier) (http.Handler, error) {
	if server == nil {
		return nil, errors.New("mcpruntime: server is nil")
	}
	if oauth == nil {
		handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true})
		mux := http.NewServeMux()
		mux.Handle("/mcp", http.NewCrossOriginProtection().Handler(handler))
		return mux, nil
	}
	cfg := *oauth
	cfg.Verifier = verifier
	if cfg.Verifier == nil {
		v, err := NewJWKSVerifier(JWKSVerifierConfig{JWKSURL: cfg.JWKSURL, Issuer: cfg.Issuer, Audience: cfg.Audience})
		if err != nil {
			return nil, err
		}
		cfg.Verifier = v
	}
	return NewOAuthResourceHandler(server, cfg)
}
