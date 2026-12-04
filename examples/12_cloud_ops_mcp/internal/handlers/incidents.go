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

// IncidentsHandler implements cloudopsv1.IncidentsAPIToolHandler.
type IncidentsHandler struct {
	store *store.ClusterStore
}

// NewIncidentsHandler creates an incident management tool handler.
func NewIncidentsHandler(s *store.ClusterStore) *IncidentsHandler {
	return &IncidentsHandler{store: s}
}

func (h *IncidentsHandler) ListIncidents(_ context.Context, req *cloudopsv1.ListIncidentsRequest) (*cloudopsv1.ListIncidentsResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	ids := make([]string, 0, len(h.store.Incidents))
	for id := range h.store.Incidents {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	out := make([]*cloudopsv1.IncidentRecord, 0, len(ids))
	for _, id := range ids {
		inc := h.store.Incidents[id]
		if req != nil && req.State != nil && inc.State != req.GetState() {
			continue
		}
		if req != nil && req.Severity != nil && inc.Severity != req.GetSeverity() {
			continue
		}
		if req != nil && req.GetOpenOnly() && inc.State == cloudopsv1.IncidentState_INCIDENT_STATE_RESOLVED {
			continue
		}
		out = append(out, proto.Clone(inc).(*cloudopsv1.IncidentRecord))
	}
	return &cloudopsv1.ListIncidentsResponse{Incidents: out}, nil
}

func (h *IncidentsHandler) GetIncident(_ context.Context, req *cloudopsv1.GetIncidentRequest) (*cloudopsv1.GetIncidentResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	inc, ok := h.store.Incidents[req.GetId()]
	if !ok {
		return nil, fmt.Errorf("incident %q not found", req.GetId())
	}
	return &cloudopsv1.GetIncidentResponse{Incident: proto.Clone(inc).(*cloudopsv1.IncidentRecord)}, nil
}

func (h *IncidentsHandler) GetOnCallRoster(_ context.Context, req *cloudopsv1.GetOnCallRosterRequest) (*cloudopsv1.GetOnCallRosterResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	out := make([]*cloudopsv1.OnCallResponder, 0, len(h.store.OnCall))
	for _, r := range h.store.OnCall {
		if req != nil && req.Team != nil && r.Team != req.GetTeam() {
			continue
		}
		out = append(out, proto.Clone(r).(*cloudopsv1.OnCallResponder))
	}
	return &cloudopsv1.GetOnCallRosterResponse{Responders: out}, nil
}

func (h *IncidentsHandler) DeclareIncident(_ context.Context, req *cloudopsv1.DeclareIncidentRequest) (*cloudopsv1.DeclareIncidentResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	id := h.store.NextIncidentIDLocked()
	commander := "elena.k"
	if req.Commander != nil && req.GetCommander() != "" {
		commander = req.GetCommander()
	}
	now := timestamppb.Now()
	rec := &cloudopsv1.IncidentRecord{
		Id:               id,
		Title:            req.GetTitle(),
		Summary:          req.GetSummary(),
		Severity:         req.GetSeverity(),
		State:            cloudopsv1.IncidentState_INCIDENT_STATE_OPEN,
		Commander:        commander,
		AffectedServices: slices.Clone(req.GetAffectedServices()),
		AffectedNodes:    slices.Clone(req.GetAffectedNodes()),
		OpenedAt:         now,
		Timeline: []*cloudopsv1.IncidentTimelineEntry{
			{Timestamp: now, Author: commander, Message: "Incident declared: " + req.GetSummary()},
		},
	}
	h.store.Incidents[id] = rec
	h.store.RecordAuditLocked("operator", "DeclareIncident", id, fmt.Sprintf("Declared %s (%s): %s", id, rec.Severity, rec.Title))
	return &cloudopsv1.DeclareIncidentResponse{Incident: proto.Clone(rec).(*cloudopsv1.IncidentRecord)}, nil
}

func (h *IncidentsHandler) AddIncidentNote(_ context.Context, req *cloudopsv1.AddIncidentNoteRequest) (*cloudopsv1.AddIncidentNoteResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	inc, ok := h.store.Incidents[req.GetId()]
	if !ok {
		return nil, fmt.Errorf("incident %q not found", req.GetId())
	}
	now := timestamppb.Now()
	inc.Timeline = append(inc.Timeline, &cloudopsv1.IncidentTimelineEntry{
		Timestamp: now,
		Author:    "operator",
		Message:   req.GetMessage(),
	})
	if req.NewState != nil && req.GetNewState() != cloudopsv1.IncidentState_INCIDENT_STATE_UNSPECIFIED {
		inc.State = req.GetNewState()
		if inc.State == cloudopsv1.IncidentState_INCIDENT_STATE_RESOLVED {
			inc.ResolvedAt = now
		}
	}
	h.store.RecordAuditLocked("operator", "AddIncidentNote", inc.Id, req.GetMessage())
	return &cloudopsv1.AddIncidentNoteResponse{Incident: proto.Clone(inc).(*cloudopsv1.IncidentRecord)}, nil
}

func (h *IncidentsHandler) ResolveIncident(_ context.Context, req *cloudopsv1.ResolveIncidentRequest) (*cloudopsv1.ResolveIncidentResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	inc, ok := h.store.Incidents[req.GetId()]
	if !ok {
		return nil, fmt.Errorf("incident %q not found", req.GetId())
	}
	now := timestamppb.Now()
	inc.State = cloudopsv1.IncidentState_INCIDENT_STATE_RESOLVED
	inc.ResolvedAt = now
	inc.RootCause = proto.String(req.GetRootCause())
	inc.ResolutionSummary = proto.String(req.GetResolutionSummary())
	inc.Timeline = append(inc.Timeline, &cloudopsv1.IncidentTimelineEntry{
		Timestamp: now,
		Author:    "operator",
		Message:   fmt.Sprintf("Resolved: %s (root cause: %s)", req.GetResolutionSummary(), req.GetRootCause()),
	})
	h.store.RecordAuditLocked("operator", "ResolveIncident", inc.Id, req.GetResolutionSummary())
	return &cloudopsv1.ResolveIncidentResponse{Incident: proto.Clone(inc).(*cloudopsv1.IncidentRecord)}, nil
}
