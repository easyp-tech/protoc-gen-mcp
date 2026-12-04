package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/internal/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type testBearerTransport struct {
	token string
	base  http.RoundTripper
}

func (t testBearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	copied := req.Clone(req.Context())
	if t.token != "" {
		copied.Header.Set("Authorization", "Bearer "+t.token)
	}
	return t.base.RoundTrip(copied)
}

func newLoopbackHTTPServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen 127.0.0.1:0: %v", err)
	}
	srv := httptest.NewUnstartedServer(handler)
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

func connectHTTPClient(t *testing.T, ctx context.Context, endpoint, token string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "cloudops-test-client", Version: "v1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: endpoint,
		HTTPClient: &http.Client{
			Timeout:   10 * time.Second,
			Transport: testBearerTransport{token: token, base: http.DefaultTransport},
		},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect MCP (%s): %v", token, err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestCloudOpsCatalogSchemasResourcesAndPrompts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	st := store.NewSeeded()
	server, err := newCloudOpsServer(ctx, st)
	if err != nil {
		t.Fatalf("newCloudOpsServer: %v", err)
	}
	httpHandler, err := newCloudOpsHTTPHandler(server, demoTokenVerifier)
	if err != nil {
		t.Fatalf("newCloudOpsHTTPHandler: %v", err)
	}
	ts := newLoopbackHTTPServer(t, httpHandler)

	session := connectHTTPClient(t, ctx, ts.URL+"/mcp", demoViewerToken)

	// 1. Verify server info and MCP Apps extension capability.
	init := session.InitializeResult()
	if init == nil || init.ServerInfo == nil || init.ServerInfo.Name != "cloudops-mcp" {
		t.Fatalf("unexpected ServerInfo: %+v", init)
	}
	if init.Capabilities == nil || init.Capabilities.Extensions == nil || init.Capabilities.Extensions["io.modelcontextprotocol/ui"] == nil {
		t.Fatalf("expected io.modelcontextprotocol/ui capability, got %+v", init.Capabilities)
	}

	// 2. Verify all 44 tools are registered and check schema fidelity.
	toolsRes, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(toolsRes.Tools) != 44 {
		t.Fatalf("got %d tools, want 44", len(toolsRes.Tools))
	}

	byName := make(map[string]*mcp.Tool, len(toolsRes.Tools))
	for _, tool := range toolsRes.Tools {
		byName[tool.Name] = tool
	}

	overviewTool, ok := byName["cloudops_diag_GetClusterOverview"]
	if !ok {
		t.Fatalf("missing cloudops_diag_GetClusterOverview tool")
	}
	if overviewTool.Meta == nil || overviewTool.Meta["ui"] == nil {
		t.Fatalf("expected _meta.ui on GetClusterOverview, got %+v", overviewTool.Meta)
	}

	// Verify number_value default materialized in GetWorkloadLogs schema.
	logsTool, ok := byName["cloudops_diag_GetWorkloadLogs"]
	if !ok {
		t.Fatalf("missing cloudops_diag_GetWorkloadLogs tool")
	}
	rawLogsSchema, err := json.Marshal(logsTool.InputSchema)
	if err != nil {
		t.Fatalf("marshal GetWorkloadLogs schema: %v", err)
	}
	if !strings.Contains(string(rawLogsSchema), `"default":100`) {
		t.Fatalf("expected default:100 in GetWorkloadLogs input schema, got %s", rawLogsSchema)
	}

	// Verify MessageOptions ExampleObject.properties materialized on DeclareIncident.
	declareTool, ok := byName["cloudops_incidents_DeclareIncident"]
	if !ok {
		t.Fatalf("missing cloudops_incidents_DeclareIncident tool")
	}
	rawDeclareSchema, err := json.Marshal(declareTool.InputSchema)
	if err != nil {
		t.Fatalf("marshal DeclareIncident schema: %v", err)
	}
	if !strings.Contains(string(rawDeclareSchema), `"search/search-gateway"`) {
		t.Fatalf("expected message example object in DeclareIncident schema, got %s", rawDeclareSchema)
	}

	// 3. Verify all 6 prompts are registered and render live state.
	promptsRes, err := session.ListPrompts(ctx, nil)
	if err != nil {
		t.Fatalf("ListPrompts: %v", err)
	}
	if len(promptsRes.Prompts) != 6 {
		t.Fatalf("got %d prompts, want 6", len(promptsRes.Prompts))
	}
	promptOut, err := session.GetPrompt(ctx, &mcp.GetPromptParams{
		Name:      "triage_production_incident",
		Arguments: map[string]string{"incidentId": "INC-401", "focus": "rollouts"},
	})
	if err != nil {
		t.Fatalf("GetPrompt: %v", err)
	}
	if len(promptOut.Messages) != 1 {
		t.Fatalf("got %d prompt messages, want 1", len(promptOut.Messages))
	}
	tc, ok := promptOut.Messages[0].Content.(*mcp.TextContent)
	if !ok || !strings.Contains(tc.Text, "INC-401") || !strings.Contains(tc.Text, "checkout/checkout-api") {
		t.Fatalf("unexpected prompt text: %+v", promptOut.Messages[0].Content)
	}

	// 4. Verify static resources, 4 URI templates, and reading all content types.
	templatesRes, err := session.ListResourceTemplates(ctx, nil)
	if err != nil {
		t.Fatalf("ListResourceTemplates: %v", err)
	}
	if len(templatesRes.ResourceTemplates) != 4 {
		t.Fatalf("got %d resource templates, want 4", len(templatesRes.ResourceTemplates))
	}

	checks := []struct {
		uri      string
		wantMIME string
		contains string
	}{
		{"cloudops://cluster/status", "application/json", `"prod-eu-central-1"`},
		{"cloudops://releases/pending", "application/json", `"v1.32.0"`},
		{"cloudops://policies/guardrails", "application/json", `"pol-trusted-registry"`},
		{"cloudops://nodes/gpu-eu-2", "application/json", `"DiskPressure"`},
		{"cloudops://workloads/checkout/checkout-api", "application/json", "checkout-api:v2.14.0-rc3"},
		{"cloudops://incidents/INC-401", "application/json", "Checkout API CrashLoopBackOff"},
		{"cloudops://logs/checkout/checkout-api", "text/plain", "CHECKOUT_SIGNING_KEY_V2"},
		{"cloudops://runbooks/SRE_PLAYBOOK.md", "text/markdown", "# CloudOps SRE Operational Playbook"},
		{"ui://cloudops/console", "text/html;profile=mcp-app", "CloudOps Fleet Console"},
	}
	for _, c := range checks {
		res, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: c.uri})
		if err != nil {
			t.Fatalf("ReadResource(%s): %v", c.uri, err)
		}
		if len(res.Contents) != 1 {
			t.Fatalf("ReadResource(%s): got %d contents, want 1", c.uri, len(res.Contents))
		}
		if res.Contents[0].MIMEType != c.wantMIME {
			t.Fatalf("ReadResource(%s) MIME = %q, want %q", c.uri, res.Contents[0].MIMEType, c.wantMIME)
		}
		if !strings.Contains(res.Contents[0].Text, c.contains) {
			t.Fatalf("ReadResource(%s) body missing %q: %s", c.uri, c.contains, res.Contents[0].Text)
		}
	}
}

func TestCloudOpsOAuthAndEndToEndRemediationWorkflow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if isLoopbackAddr("0.0.0.0:8080") {
		t.Fatal("0.0.0.0:8080 must not be treated as loopback")
	}
	if !isLoopbackAddr("127.0.0.1:8080") {
		t.Fatal("127.0.0.1:8080 must be treated as loopback")
	}

	st := store.NewSeeded()
	server, err := newCloudOpsServer(ctx, st)
	if err != nil {
		t.Fatalf("newCloudOpsServer: %v", err)
	}
	httpHandler, err := newCloudOpsHTTPHandler(server, demoTokenVerifier)
	if err != nil {
		t.Fatalf("newCloudOpsHTTPHandler: %v", err)
	}
	ts := newLoopbackHTTPServer(t, httpHandler)

	// RFC 9728 metadata discovery must be public (200).
	metaResp, err := http.Get(ts.URL + "/.well-known/oauth-protected-resource/mcp")
	if err != nil {
		t.Fatalf("GET metadata: %v", err)
	}
	metaBody, _ := io.ReadAll(metaResp.Body)
	_ = metaResp.Body.Close()
	if metaResp.StatusCode != http.StatusOK || !strings.Contains(string(metaBody), `"cloudops:read"`) {
		t.Fatalf("metadata status=%d body=%s", metaResp.StatusCode, metaBody)
	}

	// Unauthenticated POST /mcp must return 401.
	unauthResp, err := http.Post(ts.URL+"/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	if err != nil {
		t.Fatalf("unauth POST /mcp: %v", err)
	}
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /mcp status = %d, want 401", unauthResp.StatusCode)
	}

	// Step 1: demo-viewer inspects cluster state and is denied DrainNode (403 insufficient_scope).
	viewer := connectHTTPClient(t, ctx, ts.URL+"/mcp", demoViewerToken)
	overview := mustCallTool(t, ctx, viewer, "cloudops_diag_GetClusterOverview", map[string]any{"includeSloBudgets": true})
	if !strings.Contains(overview, `"HEALTH_STATUS_CRITICAL"`) {
		t.Fatalf("expected initial CRITICAL cluster health, got %s", overview)
	}
	unhealthy := mustCallTool(t, ctx, viewer, "cloudops_diag_ListUnhealthyWorkloads", map[string]any{})
	if !strings.Contains(unhealthy, `"checkout-api"`) {
		t.Fatalf("expected checkout-api in unhealthy workloads, got %s", unhealthy)
	}
	if _, err := viewer.CallTool(ctx, &mcp.CallToolParams{
		Name:      "cloudops_nodes_DrainNode",
		Arguments: map[string]any{"name": "gpu-eu-2"},
	}); err == nil {
		t.Fatal("expected demo-viewer DrainNode call to be rejected with HTTP 403")
	}

	// Step 2: demo-operator drains gpu-eu-2, rolls back checkout-api, tunes resources, resolves INC-401 & INC-402,
	// and is denied ApprovePlatformRelease (403 insufficient_scope).
	operator := connectHTTPClient(t, ctx, ts.URL+"/mcp", demoOperatorToken)

	// Before remediation, upgrade readiness must report blockers.
	readinessBefore := mustCallTool(t, ctx, operator, "cloudops_releases_EvaluateUpgradeReadiness", map[string]any{
		"targetVersion": "v1.32.0",
	})
	if !strings.Contains(readinessBefore, `"readyToApprove":false`) {
		t.Fatalf("expected upgrade readiness blocked before remediation, got %s", readinessBefore)
	}

	mustCallTool(t, ctx, operator, "cloudops_nodes_CordonNode", map[string]any{
		"name":   "gpu-eu-2",
		"reason": "Isolate DiskPressure node",
	})
	mustCallTool(t, ctx, operator, "cloudops_nodes_DrainNode", map[string]any{
		"name":             "gpu-eu-2",
		"ignoreDaemonsets": true,
	})
	rollbackRes := mustCallTool(t, ctx, operator, "cloudops_workloads_RollbackDeployment", map[string]any{
		"namespace": "checkout",
		"name":      "checkout-api",
		"reason":    "Restore revision 11 after missing env panic",
	})
	if !strings.Contains(rollbackRes, `"restoredRevision":11`) {
		t.Fatalf("expected rollback to revision 11, got %s", rollbackRes)
	}
	tuneRes := mustCallTool(t, ctx, operator, "cloudops_workloads_TuneWorkloadResources", map[string]any{
		"namespace": "checkout",
		"name":      "checkout-api",
		"preset":    "large",
	})
	if !strings.Contains(tuneRes, `"preset:large"`) {
		t.Fatalf("expected preset:large applied, got %s", tuneRes)
	}
	mustCallTool(t, ctx, operator, "cloudops_incidents_ResolveIncident", map[string]any{
		"id":                "INC-401",
		"rootCause":         "v2.14.0-rc3 required unmounted CHECKOUT_SIGNING_KEY_V2",
		"resolutionSummary": "Rolled back checkout-api to v2.13.8 (rev 11); SLO burn normalized",
	})
	mustCallTool(t, ctx, operator, "cloudops_incidents_ResolveIncident", map[string]any{
		"id":                "INC-402",
		"rootCause":         "Containerd image cache filled NVMe root volume on gpu-eu-2",
		"resolutionSummary": "Cordoned and safely drained gpu-eu-2",
	})

	if _, err := operator.CallTool(ctx, &mcp.CallToolParams{
		Name:      "cloudops_releases_ApprovePlatformRelease",
		Arguments: map[string]any{"version": "v1.32.0", "approvalNote": "unauthorized attempt"},
	}); err == nil {
		t.Fatal("expected demo-operator ApprovePlatformRelease to be rejected with HTTP 403")
	}

	// Step 3: demo-sre-admin verifies readiness now passes, approves v1.32.0, updates a guardrail policy,
	// and confirms live cloudops://cluster/status reflects healthy state and v1.32.0.
	admin := connectHTTPClient(t, ctx, ts.URL+"/mcp", demoSREAdminToken)

	readinessAfter := mustCallTool(t, ctx, admin, "cloudops_releases_EvaluateUpgradeReadiness", map[string]any{
		"targetVersion": "v1.32.0",
	})
	if !strings.Contains(readinessAfter, `"readyToApprove":true`) {
		t.Fatalf("expected upgrade readiness green after remediation, got %s", readinessAfter)
	}
	approveRes := mustCallTool(t, ctx, admin, "cloudops_releases_ApprovePlatformRelease", map[string]any{
		"version":      "v1.32.0",
		"approvalNote": "All preflight checks green after INC-401 and INC-402 mitigation",
	})
	if !strings.Contains(approveRes, `"RELEASE_PHASE_DEPLOYED"`) {
		t.Fatalf("expected v1.32.0 deployed, got %s", approveRes)
	}
	mustCallTool(t, ctx, admin, "cloudops_policies_UpsertGuardrailPolicy", map[string]any{
		"policy": map[string]any{
			"id":          "pol-gpu-headroom",
			"title":       "GPU Pool Headroom Enforced",
			"description": "Enforce 25% spare GPU headroom",
			"mode":        "POLICY_ENFORCEMENT_MODE_ENFORCE",
			"parameters":  map[string]any{"minHeadroomPct": 25},
		},
		"updateMask": "mode,title",
	})

	statusRes, err := admin.ReadResource(ctx, &mcp.ReadResourceParams{URI: "cloudops://cluster/status"})
	if err != nil {
		t.Fatalf("ReadResource cluster/status: %v", err)
	}
	statusBody := statusRes.Contents[0].Text
	if !strings.Contains(statusBody, `"HEALTH_STATUS_HEALTHY"`) || !strings.Contains(statusBody, `"v1.32.0"`) {
		t.Fatalf("expected healthy cluster on v1.32.0 after workflow, got %s", statusBody)
	}

	auditRes := mustCallTool(t, ctx, admin, "cloudops_diag_ListAuditEvents", map[string]any{})
	if !strings.Contains(auditRes, `"ApprovePlatformRelease"`) || !strings.Contains(auditRes, `"RollbackDeployment"`) {
		t.Fatalf("expected remediation actions in audit trail, got %s", auditRes)
	}
}

func mustCallTool(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool(%s): %v", name, err)
	}
	var out strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			out.WriteString(tc.Text)
		}
	}
	if res.IsError {
		t.Fatalf("CallTool(%s) returned tool error: %s", name, out.String())
	}
	return out.String()
}
