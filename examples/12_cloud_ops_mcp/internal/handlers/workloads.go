package handlers

import (
	"context"
	"fmt"
	"slices"

	"github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/internal/store"
	cloudopsv1 "github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/proto/cloudops/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// WorkloadsHandler implements cloudopsv1.WorkloadsAPIToolHandler.
type WorkloadsHandler struct {
	store *store.ClusterStore
}

// NewWorkloadsHandler creates a deployment and rollout management tool handler.
func NewWorkloadsHandler(s *store.ClusterStore) *WorkloadsHandler {
	return &WorkloadsHandler{store: s}
}

func (h *WorkloadsHandler) ListDeployments(_ context.Context, req *cloudopsv1.ListDeploymentsRequest) (*cloudopsv1.ListDeploymentsResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	keys := make([]string, 0, len(h.store.Deployments))
	for k := range h.store.Deployments {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	out := make([]*cloudopsv1.DeploymentInfo, 0, len(keys))
	for _, k := range keys {
		d := h.store.Deployments[k]
		if req != nil && req.Namespace != nil && d.Namespace != req.GetNamespace() {
			continue
		}
		if req != nil && req.Phase != nil && d.Phase != req.GetPhase() {
			continue
		}
		out = append(out, proto.Clone(d).(*cloudopsv1.DeploymentInfo))
	}
	return &cloudopsv1.ListDeploymentsResponse{Deployments: out}, nil
}

func (h *WorkloadsHandler) GetDeployment(_ context.Context, req *cloudopsv1.GetDeploymentRequest) (*cloudopsv1.GetDeploymentResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	key := store.DeploymentKey(req.GetNamespace(), req.GetName())
	d, ok := h.store.Deployments[key]
	if !ok {
		return nil, fmt.Errorf("deployment %q not found", key)
	}
	return &cloudopsv1.GetDeploymentResponse{Deployment: proto.Clone(d).(*cloudopsv1.DeploymentInfo)}, nil
}

func (h *WorkloadsHandler) GetRolloutHistory(_ context.Context, req *cloudopsv1.GetRolloutHistoryRequest) (*cloudopsv1.GetRolloutHistoryResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	key := store.DeploymentKey(req.GetNamespace(), req.GetName())
	d, ok := h.store.Deployments[key]
	if !ok {
		return nil, fmt.Errorf("deployment %q not found", key)
	}
	revs := make([]*cloudopsv1.RolloutRevision, 0, len(h.store.Revisions[key]))
	for _, r := range h.store.Revisions[key] {
		revs = append(revs, proto.Clone(r).(*cloudopsv1.RolloutRevision))
	}
	return &cloudopsv1.GetRolloutHistoryResponse{
		Namespace:       d.Namespace,
		Name:            d.Meta.Name,
		CurrentRevision: d.CurrentRevision,
		Revisions:       revs,
	}, nil
}

func (h *WorkloadsHandler) ScaleDeployment(_ context.Context, req *cloudopsv1.ScaleDeploymentRequest) (*cloudopsv1.ScaleDeploymentResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	key := store.DeploymentKey(req.GetNamespace(), req.GetName())
	d, ok := h.store.Deployments[key]
	if !ok {
		return nil, fmt.Errorf("deployment %q not found", key)
	}
	prev := d.DesiredReplicas
	d.DesiredReplicas = req.GetReplicas()
	if d.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING {
		d.ReadyReplicas = d.DesiredReplicas
	}
	d.Meta.UpdatedAt = timestamppb.Now()
	h.store.RecomputeLocked()
	h.store.RecordAuditLocked("operator", "ScaleDeployment", key, fmt.Sprintf("Scaled %s from %d to %d (%s)", key, prev, d.DesiredReplicas, req.GetReason()))
	return &cloudopsv1.ScaleDeploymentResponse{
		Deployment:       proto.Clone(d).(*cloudopsv1.DeploymentInfo),
		PreviousReplicas: prev,
	}, nil
}

func (h *WorkloadsHandler) RestartDeployment(_ context.Context, req *cloudopsv1.RestartDeploymentRequest) (*cloudopsv1.RestartDeploymentResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	key := store.DeploymentKey(req.GetNamespace(), req.GetName())
	d, ok := h.store.Deployments[key]
	if !ok {
		return nil, fmt.Errorf("deployment %q not found", key)
	}
	now := timestamppb.Now()
	d.Meta.UpdatedAt = now
	if d.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_DEGRADED {
		d.Phase = cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING
		d.ReadyReplicas = d.DesiredReplicas
		d.LastError = ""
	}
	h.store.Logs[key] = append(h.store.Logs[key], fmt.Sprintf("%s INFO rolling restart completed by operator", now.AsTime().UTC().Format("2006-01-02T15:04:05Z")))
	h.store.RecomputeLocked()
	h.store.RecordAuditLocked("operator", "RestartDeployment", key, fmt.Sprintf("Restarted %s (%s)", key, req.GetReason()))
	return &cloudopsv1.RestartDeploymentResponse{
		Deployment:  proto.Clone(d).(*cloudopsv1.DeploymentInfo),
		RestartedAt: now,
	}, nil
}

func (h *WorkloadsHandler) UpdateDeploymentImage(_ context.Context, req *cloudopsv1.UpdateDeploymentImageRequest) (*cloudopsv1.UpdateDeploymentImageResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	key := store.DeploymentKey(req.GetNamespace(), req.GetName())
	d, ok := h.store.Deployments[key]
	if !ok {
		return nil, fmt.Errorf("deployment %q not found", key)
	}
	now := timestamppb.Now()
	d.CurrentRevision++
	d.Image = req.GetImage()
	d.Phase = cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING
	d.ReadyReplicas = d.DesiredReplicas
	d.LastError = ""
	d.Meta.UpdatedAt = now
	h.store.Revisions[key] = append(h.store.Revisions[key], &cloudopsv1.RolloutRevision{
		Revision:    d.CurrentRevision,
		Image:       d.Image,
		ChangeCause: req.GetChangeCause(),
		DeployedBy:  "operator",
		DeployedAt:  now,
		KnownGood:   true,
	})
	h.store.Logs[key] = append(h.store.Logs[key], fmt.Sprintf("%s INFO rolled out image %s (rev %d) health=ok", now.AsTime().UTC().Format("2006-01-02T15:04:05Z"), d.Image, d.CurrentRevision))
	h.store.RecomputeLocked()
	h.store.RecordAuditLocked("operator", "UpdateDeploymentImage", key, fmt.Sprintf("Updated image to %s (rev %d)", d.Image, d.CurrentRevision))
	return &cloudopsv1.UpdateDeploymentImageResponse{
		Deployment:  proto.Clone(d).(*cloudopsv1.DeploymentInfo),
		NewRevision: d.CurrentRevision,
	}, nil
}

func (h *WorkloadsHandler) RollbackDeployment(_ context.Context, req *cloudopsv1.RollbackDeploymentRequest) (*cloudopsv1.RollbackDeploymentResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	key := store.DeploymentKey(req.GetNamespace(), req.GetName())
	d, ok := h.store.Deployments[key]
	if !ok {
		return nil, fmt.Errorf("deployment %q not found", key)
	}
	revs := h.store.Revisions[key]
	var chosen *cloudopsv1.RolloutRevision
	if req.TargetRevision != nil {
		for _, r := range revs {
			if r.Revision == req.GetTargetRevision() {
				chosen = r
				break
			}
		}
	} else {
		for i := len(revs) - 1; i >= 0; i-- {
			if revs[i].Revision != d.CurrentRevision && revs[i].KnownGood {
				chosen = revs[i]
				break
			}
		}
	}
	if chosen == nil {
		return nil, fmt.Errorf("no matching rollback revision found for %q", key)
	}

	prevRev := d.CurrentRevision
	now := timestamppb.Now()
	d.CurrentRevision = chosen.Revision
	d.Image = chosen.Image
	d.Phase = cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING
	d.ReadyReplicas = d.DesiredReplicas
	d.RestartCount = 0
	d.LastError = ""
	d.Meta.UpdatedAt = now
	d.Conditions = []*cloudopsv1.Condition{
		{Type: "Available", Status: true, Reason: "MinimumReplicasAvailable", Message: fmt.Sprintf("rolled back to revision %d (%s)", chosen.Revision, chosen.Image), LastTransitionAt: now},
	}

	// Recover SLO burn rate and dependent ledger-worker when checkout-api is restored.
	if slo, exists := h.store.SLOs[key]; exists {
		slo.CurrentAvailabilityPct = 99.97
		slo.BurnRate_1H = 0.3
		slo.BudgetRemainingPct = 74.0
	}
	if key == "checkout/checkout-api" {
		if lw, exists := h.store.Deployments["payments/ledger-worker"]; exists && lw.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_DEGRADED {
			lw.Phase = cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING
			lw.ReadyReplicas = lw.DesiredReplicas
			lw.LastError = ""
			lw.Meta.UpdatedAt = now
		}
	}

	h.store.Logs[key] = append(h.store.Logs[key], fmt.Sprintf("%s INFO rolled back from rev=%d to rev=%d image=%s health=ok", now.AsTime().UTC().Format("2006-01-02T15:04:05Z"), prevRev, chosen.Revision, chosen.Image))
	h.store.RecomputeLocked()
	h.store.RecordAuditLocked("operator", "RollbackDeployment", key, fmt.Sprintf("Rolled back %s from rev %d to rev %d (%s)", key, prevRev, chosen.Revision, req.GetReason()))
	h.store.RecordEventLocked(d.Namespace, d.Meta.Name, "Deployment", "Normal", "DeploymentRollback", fmt.Sprintf("Restored revision %d (%s)", chosen.Revision, chosen.Image))
	return &cloudopsv1.RollbackDeploymentResponse{
		Deployment:             proto.Clone(d).(*cloudopsv1.DeploymentInfo),
		RolledBackFromRevision: prevRev,
		RestoredRevision:       chosen.Revision,
	}, nil
}

func (h *WorkloadsHandler) TuneWorkloadResources(_ context.Context, req *cloudopsv1.TuneWorkloadResourcesRequest) (*cloudopsv1.TuneWorkloadResourcesResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	key := store.DeploymentKey(req.GetNamespace(), req.GetName())
	d, ok := h.store.Deployments[key]
	if !ok {
		return nil, fmt.Errorf("deployment %q not found", key)
	}

	var mode string
	switch sizing := req.GetSizing().(type) {
	case *cloudopsv1.TuneWorkloadResourcesRequest_Preset:
		switch sizing.Preset {
		case "small":
			d.Requests = &cloudopsv1.ResourceQuantities{CpuMillicores: 250, MemoryMib: 512}
			d.Limits = &cloudopsv1.ResourceQuantities{CpuMillicores: 1000, MemoryMib: 2048}
		case "medium":
			d.Requests = &cloudopsv1.ResourceQuantities{CpuMillicores: 500, MemoryMib: 1024}
			d.Limits = &cloudopsv1.ResourceQuantities{CpuMillicores: 2000, MemoryMib: 4096}
		case "large":
			d.Requests = &cloudopsv1.ResourceQuantities{CpuMillicores: 2000, MemoryMib: 4096}
			d.Limits = &cloudopsv1.ResourceQuantities{CpuMillicores: 6000, MemoryMib: 12288}
		default:
			return nil, fmt.Errorf("unsupported preset %q", sizing.Preset)
		}
		mode = "preset:" + sizing.Preset
	case *cloudopsv1.TuneWorkloadResourcesRequest_Explicit:
		if sizing.Explicit == nil || sizing.Explicit.Requests == nil || sizing.Explicit.Limits == nil {
			return nil, fmt.Errorf("explicit sizing requires both requests and limits")
		}
		d.Requests = proto.Clone(sizing.Explicit.Requests).(*cloudopsv1.ResourceQuantities)
		d.Limits = proto.Clone(sizing.Explicit.Limits).(*cloudopsv1.ResourceQuantities)
		mode = "explicit"
	default:
		return nil, fmt.Errorf("sizing is required: specify either preset or explicit")
	}

	d.Meta.UpdatedAt = timestamppb.Now()
	h.store.RecordAuditLocked("operator", "TuneWorkloadResources", key, fmt.Sprintf("Applied resource sizing %s", mode))
	return &cloudopsv1.TuneWorkloadResourcesResponse{
		Deployment:  proto.Clone(d).(*cloudopsv1.DeploymentInfo),
		AppliedMode: mode,
	}, nil
}

func (h *WorkloadsHandler) PauseRollout(_ context.Context, req *cloudopsv1.PauseRolloutRequest) (*cloudopsv1.PauseRolloutResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	key := store.DeploymentKey(req.GetNamespace(), req.GetName())
	d, ok := h.store.Deployments[key]
	if !ok {
		return nil, fmt.Errorf("deployment %q not found", key)
	}
	d.Paused = req.GetPaused()
	if d.Paused {
		d.Phase = cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_PAUSED
	} else if d.ReadyReplicas == d.DesiredReplicas {
		d.Phase = cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING
	}
	d.Meta.UpdatedAt = timestamppb.Now()
	h.store.RecordAuditLocked("operator", "PauseRollout", key, fmt.Sprintf("Set paused=%v on %s", d.Paused, key))
	return &cloudopsv1.PauseRolloutResponse{Deployment: proto.Clone(d).(*cloudopsv1.DeploymentInfo)}, nil
}
