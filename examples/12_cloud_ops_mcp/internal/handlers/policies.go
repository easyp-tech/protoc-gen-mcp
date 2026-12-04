package handlers

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/internal/store"
	cloudopsv1 "github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/proto/cloudops/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// PoliciesHandler implements cloudopsv1.PoliciesAPIToolHandler.
type PoliciesHandler struct {
	store *store.ClusterStore
}

// NewPoliciesHandler creates a guardrail policy and maintenance window handler.
func NewPoliciesHandler(s *store.ClusterStore) *PoliciesHandler {
	return &PoliciesHandler{store: s}
}

func (h *PoliciesHandler) ListGuardrailPolicies(_ context.Context, req *cloudopsv1.ListGuardrailPoliciesRequest) (*cloudopsv1.ListGuardrailPoliciesResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	ids := make([]string, 0, len(h.store.Policies))
	for id := range h.store.Policies {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	policies := make([]*cloudopsv1.GuardrailPolicy, 0, len(ids))
	for _, id := range ids {
		p := h.store.Policies[id]
		if req != nil && req.Mode != nil && p.Mode != req.GetMode() {
			continue
		}
		if req != nil && req.Namespace != nil && len(p.TargetNamespaces) > 0 && !slices.Contains(p.TargetNamespaces, req.GetNamespace()) {
			continue
		}
		policies = append(policies, proto.Clone(p).(*cloudopsv1.GuardrailPolicy))
	}
	windows := make([]*cloudopsv1.MaintenanceWindow, 0, len(h.store.Windows))
	for _, w := range h.store.Windows {
		windows = append(windows, proto.Clone(w).(*cloudopsv1.MaintenanceWindow))
	}
	return &cloudopsv1.ListGuardrailPoliciesResponse{
		Policies:           policies,
		MaintenanceWindows: windows,
	}, nil
}

func (h *PoliciesHandler) SimulatePolicyCheck(_ context.Context, req *cloudopsv1.SimulatePolicyCheckRequest) (*cloudopsv1.SimulatePolicyCheckResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	ids := make([]string, 0, len(h.store.Policies))
	for id := range h.store.Policies {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	allowed := true
	findings := make([]*cloudopsv1.PolicyFinding, 0, len(ids))
	for _, id := range ids {
		p := h.store.Policies[id]
		if len(p.TargetNamespaces) > 0 && !slices.Contains(p.TargetNamespaces, req.GetNamespace()) {
			continue
		}
		passed := true
		msg := "compliant"

		if p.Parameters != nil {
			fields := p.Parameters.AsMap()
			if req.Image != nil {
				img := req.GetImage()
				if prefix, ok := fields["allowedPrefix"].(string); ok && !strings.HasPrefix(img, prefix) {
					passed = false
					msg = fmt.Sprintf("image %q must start with trusted prefix %q", img, prefix)
				}
				if forbid, ok := fields["forbidLatestTag"].(bool); ok && forbid && strings.HasSuffix(img, ":latest") {
					passed = false
					msg = fmt.Sprintf("image %q uses forbidden mutable :latest tag", img)
				}
			}
			if req.DesiredReplicas != nil {
				if minRep, ok := fields["minReplicas"].(float64); ok && float64(req.GetDesiredReplicas()) < minRep {
					passed = false
					msg = fmt.Sprintf("desired_replicas=%d is below HA minimum %.0f", req.GetDesiredReplicas(), minRep)
				}
			}
		}

		if !passed && p.Mode == cloudopsv1.PolicyEnforcementMode_POLICY_ENFORCEMENT_MODE_ENFORCE {
			allowed = false
		}
		findings = append(findings, &cloudopsv1.PolicyFinding{
			PolicyId: p.Id,
			Mode:     p.Mode,
			Passed:   passed,
			Message:  msg,
		})
	}
	return &cloudopsv1.SimulatePolicyCheckResponse{
		Allowed:  allowed,
		Findings: findings,
	}, nil
}

func (h *PoliciesHandler) UpsertGuardrailPolicy(_ context.Context, req *cloudopsv1.UpsertGuardrailPolicyRequest) (*cloudopsv1.UpsertGuardrailPolicyResponse, error) {
	if req.GetPolicy() == nil || req.GetPolicy().GetId() == "" {
		return nil, fmt.Errorf("policy with non-empty id is required")
	}
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	incoming := proto.Clone(req.GetPolicy()).(*cloudopsv1.GuardrailPolicy)
	now := timestamppb.Now()
	existing, exists := h.store.Policies[incoming.Id]
	if !exists || req.UpdateMask == nil || len(req.UpdateMask.Paths) == 0 {
		incoming.UpdatedAt = now
		h.store.Policies[incoming.Id] = incoming
		h.store.RecordAuditLocked("sre-admin", "UpsertGuardrailPolicy", incoming.Id, fmt.Sprintf("Upserted policy %s (mode=%s)", incoming.Id, incoming.Mode))
		return &cloudopsv1.UpsertGuardrailPolicyResponse{
			Policy:  proto.Clone(incoming).(*cloudopsv1.GuardrailPolicy),
			Created: !exists,
		}, nil
	}

	// Partial update honoring google.protobuf.FieldMask paths.
	for _, path := range req.UpdateMask.Paths {
		switch path {
		case "title":
			existing.Title = incoming.Title
		case "description":
			existing.Description = incoming.Description
		case "mode":
			existing.Mode = incoming.Mode
		case "target_namespaces":
			existing.TargetNamespaces = slices.Clone(incoming.TargetNamespaces)
		case "parameters":
			existing.Parameters = incoming.Parameters
		}
	}
	existing.UpdatedAt = now
	h.store.RecordAuditLocked("sre-admin", "UpsertGuardrailPolicy", existing.Id, fmt.Sprintf("Patched policy %s (%s)", existing.Id, strings.Join(req.UpdateMask.Paths, ",")))
	return &cloudopsv1.UpsertGuardrailPolicyResponse{
		Policy:  proto.Clone(existing).(*cloudopsv1.GuardrailPolicy),
		Created: false,
	}, nil
}

func (h *PoliciesHandler) ScheduleMaintenanceWindow(_ context.Context, req *cloudopsv1.ScheduleMaintenanceWindowRequest) (*cloudopsv1.ScheduleMaintenanceWindowResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	w := &cloudopsv1.MaintenanceWindow{
		Id:             h.store.NextWindowIDLocked(),
		Title:          req.GetTitle(),
		StartsAt:       req.GetStartsAt(),
		Duration:       req.GetDuration(),
		AllowedActions: slices.Clone(req.GetAllowedActions()),
		CreatedBy:      "sre-admin",
	}
	h.store.Windows = append(h.store.Windows, w)
	h.store.RecordAuditLocked("sre-admin", "ScheduleMaintenanceWindow", w.Id, fmt.Sprintf("Scheduled window %s: %s", w.Id, w.Title))
	return &cloudopsv1.ScheduleMaintenanceWindowResponse{Window: proto.Clone(w).(*cloudopsv1.MaintenanceWindow)}, nil
}
