// Command client runs a Go MCP SDK smoke walkthrough against the CloudOps
// HTTP server, inspecting all 44 tools, 9 resources, 6 prompts, and exercising
// graduated OAuth scopes.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type bearerTransport struct {
	token string
	base  http.RoundTripper
}

func (t bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	cloned.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(cloned)
}

func main() {
	endpoint := flag.String("url", "http://127.0.0.1:8080/mcp", "CloudOps MCP Streamable HTTP endpoint")
	token := flag.String("token", "demo-sre-admin", "Loopback demo bearer token (demo-viewer, demo-operator, demo-sre-admin)")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "cloudops-demo-client", Version: "v1.1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: *endpoint,
		HTTPClient: &http.Client{
			Timeout:   15 * time.Second,
			Transport: bearerTransport{token: *token, base: http.DefaultTransport},
		},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		log.Fatalf("connect MCP: %v", err)
	}
	defer session.Close()

	init := session.InitializeResult()
	fmt.Printf("Connected to %s (%s %s, protocol %s)\n", *endpoint, init.ServerInfo.Name, init.ServerInfo.Version, init.ProtocolVersion)

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		log.Fatalf("tools/list: %v", err)
	}
	prompts, err := session.ListPrompts(ctx, nil)
	if err != nil {
		log.Fatalf("prompts/list: %v", err)
	}
	resources, err := session.ListResources(ctx, nil)
	if err != nil {
		log.Fatalf("resources/list: %v", err)
	}
	templates, err := session.ListResourceTemplates(ctx, nil)
	if err != nil {
		log.Fatalf("resources/templates/list: %v", err)
	}
	fmt.Printf("Catalog: tools=%d prompts=%d resources=%d templates=%d\n",
		len(tools.Tools), len(prompts.Prompts), len(resources.Resources), len(templates.ResourceTemplates))

	overview, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "cloudops_diag_GetClusterOverview",
		Arguments: map[string]any{"includeSloBudgets": true},
	})
	if err != nil {
		log.Fatalf("GetClusterOverview: %v", err)
	}
	fmt.Printf("Overview: %s\n", extractText(overview.Content))

	playbook, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "cloudops://runbooks/SRE_PLAYBOOK.md"})
	if err != nil {
		log.Fatalf("read playbook: %v", err)
	}
	fmt.Printf("Read SRE_PLAYBOOK.md (%d bytes)\n", len(playbook.Contents[0].Text))

	promptRes, err := session.GetPrompt(ctx, &mcp.GetPromptParams{
		Name:      "triage_production_incident",
		Arguments: map[string]string{"incidentId": "INC-401"},
	})
	if err != nil {
		log.Fatalf("prompts/get: %v", err)
	}
	fmt.Printf("Prompt triage_production_incident messages=%d\n", len(promptRes.Messages))

	// Attempt a scoped write call to demonstrate role enforcement.
	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "cloudops_workloads_RollbackDeployment",
		Arguments: map[string]any{"namespace": "checkout", "name": "checkout-api", "reason": "demo client mitigation"},
	})
	if err != nil {
		fmt.Printf("RollbackDeployment denied (expected for demo-viewer): %v\n", err)
		return
	}
	fmt.Printf("RollbackDeployment succeeded: %s\n", extractText(res.Content))
}

func extractText(contents []mcp.Content) string {
	var parts []string
	for _, c := range contents {
		if tc, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, tc.Text)
		}
	}
	return strings.Join(parts, "\n")
}
