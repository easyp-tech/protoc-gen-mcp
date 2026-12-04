// Package handlers implements the six CloudOps MCP tool services, the
// resource handler, and the prompt handler backed by ClusterStore.
package handlers

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/internal/store"
	cloudopsv1 "github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/proto/cloudops/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// DiagnosticsHandler implements cloudopsv1.DiagnosticsAPIToolHandler.
type DiagnosticsHandler struct {
	store *store.ClusterStore
}

// NewDiagnosticsHandler creates a diagnostics tool handler.
func NewDiagnosticsHandler(s *store.ClusterStore) *DiagnosticsHandler {
	return &DiagnosticsHandler{store: s}
}

func (h *DiagnosticsHandler) GetClusterOverview(_ context.Context, req *cloudopsv1.GetClusterOverviewRequest) (*cloudopsv1.GetClusterOverviewResponse, error) {
	includeSLOs := true
	if req != nil && req.IncludeSloBudgets != nil {
		includeSLOs = req.GetIncludeSloBudgets()
	}
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()
	return h.store.ComputeOverviewLocked(includeSLOs), nil
}

func (h *DiagnosticsHandler) ListNamespaces(_ context.Context, req *cloudopsv1.ListNamespacesRequest) (*cloudopsv1.ListNamespacesResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()
	h.store.RecomputeLocked()

	names := make([]string, 0, len(h.store.Namespaces))
	for k := range h.store.Namespaces {
		names = append(names, k)
	}
	slices.Sort(names)

	out := make([]*cloudopsv1.NamespaceInfo, 0, len(names))
	for _, name := range names {
		ns := h.store.Namespaces[name]
		if req != nil && req.OwnerTeam != nil && ns.OwnerTeam != req.GetOwnerTeam() {
			continue
		}
		if req != nil && req.Health != nil && ns.Health != req.GetHealth() {
			continue
		}
		out = append(out, proto.Clone(ns).(*cloudopsv1.NamespaceInfo))
	}
	return &cloudopsv1.ListNamespacesResponse{Namespaces: out}, nil
}

func (h *DiagnosticsHandler) GetNamespaceSummary(_ context.Context, req *cloudopsv1.GetNamespaceSummaryRequest) (*cloudopsv1.GetNamespaceSummaryResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()
	h.store.RecomputeLocked()

	ns, ok := h.store.Namespaces[req.GetNamespace()]
	if !ok {
		return nil, fmt.Errorf("namespace %q not found", req.GetNamespace())
	}

	var unhealthy []*cloudopsv1.UnhealthyWorkloadSummary
	for _, d := range h.store.Deployments {
		if d.Namespace != ns.Name {
			continue
		}
		if d.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_CRASH_LOOP || d.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_DEGRADED {
			unhealthy = append(unhealthy, toUnhealthySummary(d))
		}
	}
	var warnings []*cloudopsv1.ClusterEvent
	for _, ev := range h.store.Events {
		if ev.Namespace == ns.Name && ev.EventType == "Warning" {
			warnings = append(warnings, proto.Clone(ev).(*cloudopsv1.ClusterEvent))
		}
	}
	return &cloudopsv1.GetNamespaceSummaryResponse{
		Summary:            proto.Clone(ns).(*cloudopsv1.NamespaceInfo),
		UnhealthyWorkloads: unhealthy,
		RecentWarnings:     warnings,
	}, nil
}

func (h *DiagnosticsHandler) ListUnhealthyWorkloads(_ context.Context, req *cloudopsv1.ListUnhealthyWorkloadsRequest) (*cloudopsv1.ListUnhealthyWorkloadsResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	keys := make([]string, 0, len(h.store.Deployments))
	for k := range h.store.Deployments {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	includePaused := req != nil && req.GetIncludePaused()
	var out []*cloudopsv1.UnhealthyWorkloadSummary
	for _, k := range keys {
		d := h.store.Deployments[k]
		if req != nil && req.Namespace != nil && d.Namespace != req.GetNamespace() {
			continue
		}
		if d.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_CRASH_LOOP ||
			d.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_DEGRADED ||
			(includePaused && d.Paused) {
			out = append(out, toUnhealthySummary(d))
		}
	}
	return &cloudopsv1.ListUnhealthyWorkloadsResponse{Workloads: out}, nil
}

func (h *DiagnosticsHandler) GetWorkloadLogs(_ context.Context, req *cloudopsv1.GetWorkloadLogsRequest) (*cloudopsv1.GetWorkloadLogsResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	key := store.DeploymentKey(req.GetNamespace(), req.GetWorkload())
	dep, ok := h.store.Deployments[key]
	if !ok {
		return nil, fmt.Errorf("workload %q not found", key)
	}

	raw := h.store.Logs[key]
	grep := strings.ToLower(strings.TrimSpace(req.GetGrep()))
	filtered := make([]string, 0, len(raw))
	for _, line := range raw {
		if grep != "" && !strings.Contains(strings.ToLower(line), grep) {
			continue
		}
		filtered = append(filtered, line)
	}

	limit := 100
	if req.TailLines != nil && req.GetTailLines() > 0 {
		limit = int(req.GetTailLines())
	}
	truncated := false
	if len(filtered) > limit {
		filtered = filtered[len(filtered)-limit:]
		truncated = true
	}

	return &cloudopsv1.GetWorkloadLogsResponse{
		Namespace:   dep.Namespace,
		Workload:    dep.Meta.Name,
		ActiveImage: dep.Image,
		Lines:       filtered,
		Truncated:   truncated,
	}, nil
}

func (h *DiagnosticsHandler) ListClusterEvents(_ context.Context, req *cloudopsv1.ListClusterEventsRequest) (*cloudopsv1.ListClusterEventsResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	limit := 50
	if req != nil && req.Limit != nil && req.GetLimit() > 0 {
		limit = int(req.GetLimit())
	}
	out := make([]*cloudopsv1.ClusterEvent, 0, len(h.store.Events))
	for i := len(h.store.Events) - 1; i >= 0; i-- {
		ev := h.store.Events[i]
		if req != nil && req.Namespace != nil && ev.Namespace != req.GetNamespace() {
			continue
		}
		if req != nil && req.InvolvedObject != nil && ev.InvolvedObject != req.GetInvolvedObject() {
			continue
		}
		if req != nil && req.GetWarningsOnly() && ev.EventType != "Warning" {
			continue
		}
		out = append(out, proto.Clone(ev).(*cloudopsv1.ClusterEvent))
		if len(out) >= limit {
			break
		}
	}
	return &cloudopsv1.ListClusterEventsResponse{Events: out}, nil
}

func (h *DiagnosticsHandler) QueryMetricsSnapshot(_ context.Context, req *cloudopsv1.QueryMetricsSnapshotRequest) (*cloudopsv1.QueryMetricsSnapshotResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	target := req.GetTarget()
	if node, ok := h.store.Nodes[target]; ok {
		cpuPct := float64(node.Allocated.CpuMillicores) / float64(node.Capacity.CpuMillicores) * 100
		memPct := float64(node.Allocated.MemoryMib) / float64(node.Capacity.MemoryMib) * 100
		diskStatus := "ok"
		if node.DiskUsagePct >= 85 {
			diskStatus = "warning"
		}
		return &cloudopsv1.QueryMetricsSnapshotResponse{
			Target:      target,
			CollectedAt: timestamppb.Now(),
			Metrics: []*cloudopsv1.MetricSeriesPoint{
				{MetricName: "node_cpu_utilization", Value: cpuPct, Unit: "percent", Status: "ok"},
				{MetricName: "node_memory_utilization", Value: memPct, Unit: "percent", Status: "ok"},
				{MetricName: "node_root_disk_usage", Value: node.DiskUsagePct, Unit: "percent", Status: diskStatus},
			},
		}, nil
	}
	if dep, ok := h.store.Deployments[target]; ok {
		errRate := 0.05
		p99 := 24.0
		status := "ok"
		if dep.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_CRASH_LOOP {
			errRate = 5.8
			p99 = 840.0
			status = "critical"
		} else if dep.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_DEGRADED {
			errRate = 1.9
			p99 = 310.0
			status = "warning"
		}
		return &cloudopsv1.QueryMetricsSnapshotResponse{
			Target:      target,
			CollectedAt: timestamppb.Now(),
			Metrics: []*cloudopsv1.MetricSeriesPoint{
				{MetricName: "http_error_rate", Value: errRate, Unit: "percent", Status: status},
				{MetricName: "http_request_p99", Value: p99, Unit: "ms", Status: status},
				{MetricName: "ready_replicas", Value: float64(dep.ReadyReplicas), Unit: "count", Status: status},
			},
		}, nil
	}
	return nil, fmt.Errorf("metrics target %q not found (expected node name or namespace/workload)", target)
}

func (h *DiagnosticsHandler) CheckSLOBurnRate(_ context.Context, req *cloudopsv1.CheckSLOBurnRateRequest) (*cloudopsv1.CheckSLOBurnRateResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	keys := make([]string, 0, len(h.store.SLOs))
	for k := range h.store.SLOs {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	var out []*cloudopsv1.SLOBudget
	paging := false
	for _, k := range keys {
		b := h.store.SLOs[k]
		if req != nil && req.Service != nil && b.Service != req.GetService() {
			continue
		}
		if req != nil && req.MinBurnRate != nil && b.BurnRate_1H < req.GetMinBurnRate() {
			continue
		}
		if b.BurnRate_1H >= 14.4 {
			paging = true
		}
		out = append(out, proto.Clone(b).(*cloudopsv1.SLOBudget))
	}
	return &cloudopsv1.CheckSLOBurnRateResponse{Budgets: out, PagingAlertActive: paging}, nil
}

func (h *DiagnosticsHandler) TraceServiceDependency(_ context.Context, req *cloudopsv1.TraceServiceDependencyRequest) (*cloudopsv1.TraceServiceDependencyResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	root := store.DeploymentKey(req.GetNamespace(), req.GetWorkload())
	if _, ok := h.store.Deployments[root]; !ok {
		return nil, fmt.Errorf("workload %q not found", root)
	}

	var upstream, downstream []*cloudopsv1.DependencyEdge
	for _, edge := range h.store.Edges[root] {
		if edge.Target == root {
			upstream = append(upstream, proto.Clone(edge).(*cloudopsv1.DependencyEdge))
		} else if edge.Source == root {
			downstream = append(downstream, proto.Clone(edge).(*cloudopsv1.DependencyEdge))
		}
	}
	return &cloudopsv1.TraceServiceDependencyResponse{
		RootService: root,
		Upstream:    upstream,
		Downstream:  downstream,
	}, nil
}

func (h *DiagnosticsHandler) ListAuditEvents(_ context.Context, req *cloudopsv1.ListAuditEventsRequest) (*cloudopsv1.ListAuditEventsResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	matched := make([]*cloudopsv1.AuditEvent, 0, len(h.store.AuditTrail))
	for i := len(h.store.AuditTrail) - 1; i >= 0; i-- {
		ev := h.store.AuditTrail[i]
		if req != nil && req.Actor != nil && ev.Actor != req.GetActor() {
			continue
		}
		if req != nil && req.Action != nil && ev.Action != req.GetAction() {
			continue
		}
		matched = append(matched, proto.Clone(ev).(*cloudopsv1.AuditEvent))
	}

	limit := 50
	offset := 0
	if req != nil && req.Page != nil {
		if req.Page.Limit != nil && req.Page.GetLimit() > 0 {
			limit = int(req.Page.GetLimit())
		}
		if cur := req.Page.GetCursor(); strings.HasPrefix(cur, "offset:") {
			if n, err := strconv.Atoi(strings.TrimPrefix(cur, "offset:")); err == nil && n >= 0 {
				offset = n
			}
		}
	}
	total := len(matched)
	if offset > total {
		offset = total
	}
	end := min(offset+limit, total)
	pageInfo := &cloudopsv1.PageInfo{TotalCount: int32(total)}
	if end < total {
		pageInfo.NextCursor = proto.String(fmt.Sprintf("offset:%d", end))
	}
	return &cloudopsv1.ListAuditEventsResponse{
		Events:   matched[offset:end],
		PageInfo: pageInfo,
	}, nil
}

func toUnhealthySummary(d *cloudopsv1.DeploymentInfo) *cloudopsv1.UnhealthyWorkloadSummary {
	return &cloudopsv1.UnhealthyWorkloadSummary{
		Namespace:       d.Namespace,
		Name:            d.Meta.Name,
		Phase:           d.Phase,
		DesiredReplicas: d.DesiredReplicas,
		ReadyReplicas:   d.ReadyReplicas,
		RestartCount:    d.RestartCount,
		CurrentImage:    d.Image,
		LastError:       d.LastError,
	}
}
