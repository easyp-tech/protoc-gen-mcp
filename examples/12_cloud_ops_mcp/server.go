package main

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/internal/handlers"
	"github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/internal/store"
	cloudopsv1 "github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/proto/cloudops/v1"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	demoViewerToken   = "demo-viewer"
	demoOperatorToken = "demo-operator"
	demoSREAdminToken = "demo-sre-admin"
)

// newCloudOpsServer demonstrates the canonical multi-file composition pattern:
// NewPlatformMCPServer initializes the configured *mcp.Server from platform.proto
// (including server identity and MCP Apps capabilities), and sibling generated
// files register all six tool services, nine resources, and six prompts onto it.
func newCloudOpsServer(ctx context.Context, st *store.ClusterStore) (*mcp.Server, error) {
	if st == nil {
		st = store.NewSeeded()
	}

	server, err := cloudopsv1.NewPlatformMCPServer(ctx, cloudopsv1.PlatformMCPHandlers{})
	if err != nil {
		return nil, fmt.Errorf("create platform MCP server: %w", err)
	}

	if err := cloudopsv1.RegisterDiagnosticsAPITools(server, handlers.NewDiagnosticsHandler(st)); err != nil {
		return nil, fmt.Errorf("register DiagnosticsAPI tools: %w", err)
	}
	if err := cloudopsv1.RegisterNodesAPITools(server, handlers.NewNodesHandler(st)); err != nil {
		return nil, fmt.Errorf("register NodesAPI tools: %w", err)
	}
	if err := cloudopsv1.RegisterWorkloadsAPITools(server, handlers.NewWorkloadsHandler(st)); err != nil {
		return nil, fmt.Errorf("register WorkloadsAPI tools: %w", err)
	}
	if err := cloudopsv1.RegisterIncidentsAPITools(server, handlers.NewIncidentsHandler(st)); err != nil {
		return nil, fmt.Errorf("register IncidentsAPI tools: %w", err)
	}
	if err := cloudopsv1.RegisterReleasesAPITools(server, handlers.NewReleasesHandler(st)); err != nil {
		return nil, fmt.Errorf("register ReleasesAPI tools: %w", err)
	}
	if err := cloudopsv1.RegisterPoliciesAPITools(server, handlers.NewPoliciesHandler(st)); err != nil {
		return nil, fmt.Errorf("register PoliciesAPI tools: %w", err)
	}
	if err := cloudopsv1.RegisterResourcesResources(ctx, server, handlers.NewResourcesHandler(st)); err != nil {
		return nil, fmt.Errorf("register resources: %w", err)
	}
	if err := cloudopsv1.RegisterPromptsPrompts(server, handlers.NewPromptsHandler(st)); err != nil {
		return nil, fmt.Errorf("register prompts: %w", err)
	}

	return server, nil
}

// newCloudOpsHTTPHandler wraps the composed multi-service server with the
// OAuth 2.1 / JWKS policy declared in platform.proto. When verifier is nil,
// mcpruntime uses built-in RS256 JWKS verification.
func newCloudOpsHTTPHandler(server *mcp.Server, verifier auth.TokenVerifier) (http.Handler, error) {
	return cloudopsv1.NewPlatformMCPHTTPHandler(server, verifier)
}

// demoTokenVerifier maps three intentionally insecure loopback-only fixture
// tokens to graduated CloudOps OAuth scopes across all six services.
func demoTokenVerifier(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	switch {
	case subtle.ConstantTimeCompare([]byte(token), []byte(demoViewerToken)) == 1:
		return &auth.TokenInfo{
			UserID:     "demo-viewer",
			Scopes:     []string{"cloudops:read"},
			Expiration: time.Now().Add(time.Hour),
		}, nil
	case subtle.ConstantTimeCompare([]byte(token), []byte(demoOperatorToken)) == 1:
		return &auth.TokenInfo{
			UserID: "demo-operator",
			Scopes: []string{
				"cloudops:read",
				"cloudops:nodes:write",
				"cloudops:workloads:write",
				"cloudops:incidents:write",
			},
			Expiration: time.Now().Add(time.Hour),
		}, nil
	case subtle.ConstantTimeCompare([]byte(token), []byte(demoSREAdminToken)) == 1:
		return &auth.TokenInfo{
			UserID: "demo-sre-admin",
			Scopes: []string{
				"cloudops:read",
				"cloudops:nodes:write",
				"cloudops:workloads:write",
				"cloudops:incidents:write",
				"cloudops:releases:approve",
				"cloudops:policies:admin",
			},
			Expiration: time.Now().Add(time.Hour),
		}, nil
	default:
		return nil, auth.ErrInvalidToken
	}
}

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}
