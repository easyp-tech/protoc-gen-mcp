package handlers

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/internal/store"
	cloudopsv1 "github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/proto/cloudops/v1"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"
)

// ResourcesHandler implements cloudopsv1.ResourcesResourceHandler.
// Embedded static assets (SRE_PLAYBOOK.md and console.html) are registered
// directly from go:embed by generated code and need no handler methods here.
type ResourcesHandler struct {
	store *store.ClusterStore
}

// NewResourcesHandler creates a live MCP resource handler backed by ClusterStore.
func NewResourcesHandler(s *store.ClusterStore) *ResourcesHandler {
	return &ResourcesHandler{store: s}
}

func (h *ResourcesHandler) ReadClusterStatusResource(_ context.Context) (*cloudopsv1.ClusterStatusResource, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()
	return &cloudopsv1.ClusterStatusResource{
		Overview: h.store.ComputeOverviewLocked(true),
	}, nil
}

func (h *ResourcesHandler) ReadPendingReleasesResource(_ context.Context) (*cloudopsv1.PendingReleasesResource, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	versions := make([]string, 0, len(h.store.Releases))
	for v := range h.store.Releases {
		versions = append(versions, v)
	}
	slices.Sort(versions)

	var pending []*cloudopsv1.PlatformRelease
	for _, v := range versions {
		r := h.store.Releases[v]
		if r.Phase == cloudopsv1.ReleasePhase_RELEASE_PHASE_PENDING_APPROVAL {
			pending = append(pending, proto.Clone(r).(*cloudopsv1.PlatformRelease))
		}
	}
	return &cloudopsv1.PendingReleasesResource{
		CurrentVersion: h.store.PlatformVersion,
		Releases:       pending,
	}, nil
}

func (h *ResourcesHandler) ReadGuardrailPoliciesResource(_ context.Context) (*cloudopsv1.GuardrailPoliciesResource, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	ids := make([]string, 0, len(h.store.Policies))
	for id := range h.store.Policies {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	policies := make([]*cloudopsv1.GuardrailPolicy, 0, len(ids))
	for _, id := range ids {
		policies = append(policies, proto.Clone(h.store.Policies[id]).(*cloudopsv1.GuardrailPolicy))
	}
	windows := make([]*cloudopsv1.MaintenanceWindow, 0, len(h.store.Windows))
	for _, w := range h.store.Windows {
		windows = append(windows, proto.Clone(w).(*cloudopsv1.MaintenanceWindow))
	}
	return &cloudopsv1.GuardrailPoliciesResource{
		Policies:           policies,
		MaintenanceWindows: windows,
	}, nil
}

func (h *ResourcesHandler) ListNodeResources(_ context.Context) ([]mcp.Resource, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	names := make([]string, 0, len(h.store.Nodes))
	for name := range h.store.Nodes {
		names = append(names, name)
	}
	slices.Sort(names)

	out := make([]mcp.Resource, 0, len(names))
	for _, name := range names {
		n := h.store.Nodes[name]
		out = append(out, mcp.Resource{
			Name:        "node_" + name,
			Title:       fmt.Sprintf("Node %s (%s)", name, n.PoolName),
			Description: fmt.Sprintf("%s node in %s (%s)", n.InstanceType, n.Zone, n.Health),
			URI:         "cloudops://nodes/" + name,
			MIMEType:    "application/json",
		})
	}
	return out, nil
}

func (h *ResourcesHandler) ReadNodeResource(_ context.Context, name string) (*cloudopsv1.NodeResource, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	n, ok := h.store.Nodes[name]
	if !ok {
		return nil, fmt.Errorf("node %q not found", name)
	}
	return &cloudopsv1.NodeResource{Node: proto.Clone(n).(*cloudopsv1.NodeInfo)}, nil
}

func (h *ResourcesHandler) ListWorkloadResources(_ context.Context) ([]mcp.Resource, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	keys := make([]string, 0, len(h.store.Deployments))
	for k := range h.store.Deployments {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	out := make([]mcp.Resource, 0, len(keys))
	for _, k := range keys {
		d := h.store.Deployments[k]
		out = append(out, mcp.Resource{
			Name:        "workload_" + strings.ReplaceAll(k, "/", "_"),
			Title:       k,
			Description: fmt.Sprintf("Deployment %s (%s, %d/%d ready)", k, d.Phase, d.ReadyReplicas, d.DesiredReplicas),
			URI:         fmt.Sprintf("cloudops://workloads/%s/%s", d.Namespace, d.Meta.Name),
			MIMEType:    "application/json",
		})
	}
	return out, nil
}

func (h *ResourcesHandler) ReadWorkloadResource(_ context.Context, namespace, name string) (*cloudopsv1.WorkloadResource, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	key := store.DeploymentKey(namespace, name)
	d, ok := h.store.Deployments[key]
	if !ok {
		return nil, fmt.Errorf("workload %q not found", key)
	}
	revs := make([]*cloudopsv1.RolloutRevision, 0, len(h.store.Revisions[key]))
	for _, r := range h.store.Revisions[key] {
		revs = append(revs, proto.Clone(r).(*cloudopsv1.RolloutRevision))
	}
	return &cloudopsv1.WorkloadResource{
		Deployment:      proto.Clone(d).(*cloudopsv1.DeploymentInfo),
		RecentRevisions: revs,
	}, nil
}

func (h *ResourcesHandler) ListIncidentResources(_ context.Context) ([]mcp.Resource, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	ids := make([]string, 0, len(h.store.Incidents))
	for id := range h.store.Incidents {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	out := make([]mcp.Resource, 0, len(ids))
	for _, id := range ids {
		inc := h.store.Incidents[id]
		out = append(out, mcp.Resource{
			Name:        "incident_" + id,
			Title:       fmt.Sprintf("%s: %s", id, inc.Title),
			Description: fmt.Sprintf("%s (%s)", inc.Severity, inc.State),
			URI:         "cloudops://incidents/" + id,
			MIMEType:    "application/json",
		})
	}
	return out, nil
}

func (h *ResourcesHandler) ReadIncidentResource(_ context.Context, id string) (*cloudopsv1.IncidentResource, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	inc, ok := h.store.Incidents[id]
	if !ok {
		return nil, fmt.Errorf("incident %q not found", id)
	}
	return &cloudopsv1.IncidentResource{Incident: proto.Clone(inc).(*cloudopsv1.IncidentRecord)}, nil
}

func (h *ResourcesHandler) ListWorkloadLogsResources(_ context.Context) ([]mcp.Resource, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	keys := make([]string, 0, len(h.store.Deployments))
	for k := range h.store.Deployments {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	out := make([]mcp.Resource, 0, len(keys))
	for _, k := range keys {
		d := h.store.Deployments[k]
		out = append(out, mcp.Resource{
			Name:        "logs_" + strings.ReplaceAll(k, "/", "_"),
			Title:       fmt.Sprintf("Logs for %s", k),
			Description: fmt.Sprintf("Recent plain-text container logs for %s", k),
			URI:         fmt.Sprintf("cloudops://logs/%s/%s", d.Namespace, d.Meta.Name),
			MIMEType:    "text/plain",
		})
	}
	return out, nil
}

func (h *ResourcesHandler) ReadWorkloadLogsResource(_ context.Context, namespace, workload string) (*cloudopsv1.WorkloadLogsResource, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	key := store.DeploymentKey(namespace, workload)
	if _, ok := h.store.Deployments[key]; !ok {
		return nil, fmt.Errorf("workload %q not found", key)
	}
	lines := h.store.Logs[key]
	return &cloudopsv1.WorkloadLogsResource{
		LogOutput: strings.Join(lines, "\n") + "\n",
	}, nil
}
