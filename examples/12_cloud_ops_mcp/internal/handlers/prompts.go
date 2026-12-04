package handlers

import (
	"context"
	"fmt"
	"strings"

	"github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/internal/store"
	cloudopsv1 "github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/proto/cloudops/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// PromptsHandler implements cloudopsv1.PromptsPromptHandler.
type PromptsHandler struct {
	store *store.ClusterStore
}

// NewPromptsHandler creates an operational prompt handler enriched with live cluster state.
func NewPromptsHandler(s *store.ClusterStore) *PromptsHandler {
	return &PromptsHandler{store: s}
}

func (h *PromptsHandler) TriageProductionIncidentPrompt(_ context.Context, req *cloudopsv1.TriageProductionIncidentPrompt) ([]*mcp.PromptMessage, error) {
	h.store.Mu.RLock()
	inc := h.store.Incidents[req.GetIncidentId()]
	h.store.Mu.RUnlock()

	focus := "full-stack triage"
	if req.Focus != nil && req.GetFocus() != "" {
		focus = req.GetFocus()
	}
	headline := "unknown incident"
	services := "unspecified"
	if inc != nil {
		headline = fmt.Sprintf("%s (%s, %s)", inc.Title, inc.Severity, inc.State)
		if len(inc.AffectedServices) > 0 {
			services = strings.Join(inc.AffectedServices, ", ")
		}
	}

	text := fmt.Sprintf(
		"Triage incident %s [%s] with focus=%s.\n"+
			"Affected services: %s.\n"+
			"Steps:\n"+
			"1. Read cloudops://runbooks/SRE_PLAYBOOK.md and cloudops://incidents/%s.\n"+
			"2. Call cloudops_diag_GetClusterOverview and cloudops_diag_ListUnhealthyWorkloads.\n"+
			"3. Inspect logs via cloudops_diag_GetWorkloadLogs and rollout history via cloudops_workloads_GetRolloutHistory.\n"+
			"4. Propose or apply mitigation, append a note with cloudops_incidents_AddIncidentNote, and resolve via cloudops_incidents_ResolveIncident once SLO burn normalizes.",
		req.GetIncidentId(), headline, focus, services, req.GetIncidentId(),
	)
	return userPrompt(text), nil
}

func (h *PromptsHandler) InvestigateDegradedNodePrompt(_ context.Context, req *cloudopsv1.InvestigateDegradedNodePrompt) ([]*mcp.PromptMessage, error) {
	h.store.Mu.RLock()
	node := h.store.Nodes[req.GetNodeName()]
	h.store.Mu.RUnlock()

	state := "not found in inventory"
	if node != nil {
		state = fmt.Sprintf("pool=%s zone=%s health=%s disk=%.1f%%", node.PoolName, node.Zone, node.Health, node.DiskUsagePct)
	}
	evictionStep := "4. Recommend whether cordon/drain is warranted before mutating state."
	if req.GetIncludeEvictionPlan() {
		evictionStep = "4. Execute cloudops_nodes_CordonNode followed by cloudops_nodes_DrainNode (ignore_daemonsets=true), and evaluate cloudops_nodes_ReplaceNode if DiskPressure persists."
	}

	text := fmt.Sprintf(
		"Investigate node %s (%s).\n"+
			"1. Read cloudops://nodes/%s and call cloudops_diag_ListClusterEvents with involved_object=%q.\n"+
			"2. Call cloudops_diag_QueryMetricsSnapshot for target=%q.\n"+
			"3. Check hosted workloads and pool capacity via cloudops_nodes_GetNodePool.\n"+
			"%s",
		req.GetNodeName(), state, req.GetNodeName(), req.GetNodeName(), req.GetNodeName(), evictionStep,
	)
	return userPrompt(text), nil
}

func (h *PromptsHandler) DiagnoseCrashloopWorkloadPrompt(_ context.Context, req *cloudopsv1.DiagnoseCrashloopWorkloadPrompt) ([]*mcp.PromptMessage, error) {
	key := store.DeploymentKey(req.GetNamespace(), req.GetWorkload())
	h.store.Mu.RLock()
	dep := h.store.Deployments[key]
	h.store.Mu.RUnlock()

	summary := "not currently found"
	if dep != nil {
		summary = fmt.Sprintf("image=%s rev=%d phase=%s ready=%d/%d restarts=%d", dep.Image, dep.CurrentRevision, dep.Phase, dep.ReadyReplicas, dep.DesiredReplicas, dep.RestartCount)
	}

	text := fmt.Sprintf(
		"Diagnose CrashLoopBackOff on %s (%s).\n"+
			"1. Read cloudops://workloads/%s/%s and cloudops://logs/%s/%s.\n"+
			"2. Call cloudops_workloads_GetRolloutHistory and cloudops_diag_TraceServiceDependency.\n"+
			"3. If a recent image rollout caused the crash, run cloudops_workloads_RollbackDeployment to the latest known-good revision.",
		key, summary, req.GetNamespace(), req.GetWorkload(), req.GetNamespace(), req.GetWorkload(),
	)
	return userPrompt(text), nil
}

func (h *PromptsHandler) PreparePlatformUpgradePrompt(_ context.Context, req *cloudopsv1.PreparePlatformUpgradePrompt) ([]*mcp.PromptMessage, error) {
	env := "production"
	if req.Environment != nil && req.GetEnvironment() != "" {
		env = req.GetEnvironment()
	}
	text := fmt.Sprintf(
		"Prepare preflight upgrade readiness review for platform %s (%s).\n"+
			"1. Read cloudops://releases/pending and cloudops://policies/guardrails.\n"+
			"2. Call cloudops_releases_GetPlatformRelease and cloudops_releases_EvaluateUpgradeReadiness for target_version=%q.\n"+
			"3. Confirm all blocking checks pass before requesting cloudops_releases_ApprovePlatformRelease.",
		req.GetTargetVersion(), env, req.GetTargetVersion(),
	)
	return userPrompt(text), nil
}

func (h *PromptsHandler) DraftPostmortemPrompt(_ context.Context, req *cloudopsv1.DraftPostmortemPrompt) ([]*mcp.PromptMessage, error) {
	audience := "engineering"
	if req.Audience != nil && req.GetAudience() != "" {
		audience = req.GetAudience()
	}
	text := fmt.Sprintf(
		"Draft a blameless postmortem for incident %s tailored to audience=%s.\n"+
			"1. Read cloudops://incidents/%s for timeline, root cause, and resolution notes.\n"+
			"2. Call cloudops_diag_ListAuditEvents to correlate operator actions with recovery timestamps.\n"+
			"3. Include sections: Impact & SLO Burn, Root Cause, Timeline, What Went Well, and Concrete Follow-Up Actions.",
		req.GetIncidentId(), audience, req.GetIncidentId(),
	)
	return userPrompt(text), nil
}

func (h *PromptsHandler) RebalanceNodePoolPrompt(_ context.Context, req *cloudopsv1.RebalanceNodePoolPrompt) ([]*mcp.PromptMessage, error) {
	pool := "all pools"
	if req.NodePool != nil && req.GetNodePool() != "" {
		pool = req.GetNodePool()
	}
	headroom := int32(25)
	if req.HeadroomPercent != nil && req.GetHeadroomPercent() > 0 {
		headroom = req.GetHeadroomPercent()
	}
	text := fmt.Sprintf(
		"Plan capacity rebalancing for %s targeting %d%% spare headroom.\n"+
			"1. Call cloudops_nodes_ListNodePools and cloudops_nodes_ListNodes.\n"+
			"2. Identify pools with degraded nodes or tight CPU/GPU headroom.\n"+
			"3. Recommend cloudops_nodes_ScaleNodePool or cloudops_workloads_TuneWorkloadResources adjustments.",
		pool, headroom,
	)
	return userPrompt(text), nil
}

func userPrompt(text string) []*mcp.PromptMessage {
	return []*mcp.PromptMessage{
		{
			Role:    "user",
			Content: &mcp.TextContent{Text: text},
		},
	}
}
