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

// ReleasesHandler implements cloudopsv1.ReleasesAPIToolHandler.
type ReleasesHandler struct {
	store *store.ClusterStore
}

// NewReleasesHandler creates a platform release management tool handler.
func NewReleasesHandler(s *store.ClusterStore) *ReleasesHandler {
	return &ReleasesHandler{store: s}
}

func (h *ReleasesHandler) ListPlatformReleases(_ context.Context, req *cloudopsv1.ListPlatformReleasesRequest) (*cloudopsv1.ListPlatformReleasesResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	versions := make([]string, 0, len(h.store.Releases))
	for v := range h.store.Releases {
		versions = append(versions, v)
	}
	slices.Sort(versions)

	out := make([]*cloudopsv1.PlatformRelease, 0, len(versions))
	for _, v := range versions {
		r := h.store.Releases[v]
		if req != nil && req.Phase != nil && r.Phase != req.GetPhase() {
			continue
		}
		out = append(out, proto.Clone(r).(*cloudopsv1.PlatformRelease))
	}
	return &cloudopsv1.ListPlatformReleasesResponse{
		CurrentVersion: h.store.PlatformVersion,
		Releases:       out,
	}, nil
}

func (h *ReleasesHandler) GetPlatformRelease(_ context.Context, req *cloudopsv1.GetPlatformReleaseRequest) (*cloudopsv1.GetPlatformReleaseResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	r, ok := h.store.Releases[req.GetVersion()]
	if !ok {
		return nil, fmt.Errorf("platform release %q not found", req.GetVersion())
	}
	return &cloudopsv1.GetPlatformReleaseResponse{Release: proto.Clone(r).(*cloudopsv1.PlatformRelease)}, nil
}

func (h *ReleasesHandler) EvaluateUpgradeReadiness(_ context.Context, req *cloudopsv1.EvaluateUpgradeReadinessRequest) (*cloudopsv1.EvaluateUpgradeReadinessResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()
	return h.store.EvaluateUpgradeReadinessLocked(req.GetTargetVersion())
}

func (h *ReleasesHandler) ApprovePlatformRelease(_ context.Context, req *cloudopsv1.ApprovePlatformReleaseRequest) (*cloudopsv1.ApprovePlatformReleaseResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	readiness, err := h.store.EvaluateUpgradeReadinessLocked(req.GetVersion())
	if err != nil {
		return nil, err
	}
	if !readiness.ReadyToApprove && !req.GetForceOverride() {
		return nil, fmt.Errorf("upgrade readiness gate blocked approval for %s: %s", req.GetVersion(), strings.Join(readiness.Blockers, "; "))
	}

	rel := h.store.Releases[req.GetVersion()]
	prev := h.store.PlatformVersion
	now := timestamppb.Now()
	rel.Phase = cloudopsv1.ReleasePhase_RELEASE_PHASE_DEPLOYED
	rel.ApprovedBy = proto.String("sre-admin")
	rel.DeployedAt = now
	h.store.PlatformVersion = rel.Version
	for _, n := range h.store.Nodes {
		n.KubeletVersion = rel.Version
	}

	h.store.RecordAuditLocked("sre-admin", "ApprovePlatformRelease", rel.Version, fmt.Sprintf("Approved %s from %s: %s", rel.Version, prev, req.GetApprovalNote()))
	h.store.RecordEventLocked("platform-system", rel.Version, "PlatformRelease", "Normal", "ReleaseDeployed", fmt.Sprintf("Upgraded platform from %s to %s", prev, rel.Version))
	return &cloudopsv1.ApprovePlatformReleaseResponse{
		Release:         proto.Clone(rel).(*cloudopsv1.PlatformRelease),
		PreviousVersion: prev,
	}, nil
}

func (h *ReleasesHandler) AbortPlatformRelease(_ context.Context, req *cloudopsv1.AbortPlatformReleaseRequest) (*cloudopsv1.AbortPlatformReleaseResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	rel, ok := h.store.Releases[req.GetVersion()]
	if !ok {
		return nil, fmt.Errorf("platform release %q not found", req.GetVersion())
	}
	if rel.Phase == cloudopsv1.ReleasePhase_RELEASE_PHASE_DEPLOYED {
		return nil, fmt.Errorf("cannot abort already deployed release %q", rel.Version)
	}
	rel.Phase = cloudopsv1.ReleasePhase_RELEASE_PHASE_ABORTED
	h.store.RecordAuditLocked("sre-admin", "AbortPlatformRelease", rel.Version, req.GetReason())
	return &cloudopsv1.AbortPlatformReleaseResponse{Release: proto.Clone(rel).(*cloudopsv1.PlatformRelease)}, nil
}
