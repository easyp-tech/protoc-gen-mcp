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

// NodesHandler implements cloudopsv1.NodesAPIToolHandler.
type NodesHandler struct {
	store *store.ClusterStore
}

// NewNodesHandler creates a node lifecycle tool handler.
func NewNodesHandler(s *store.ClusterStore) *NodesHandler {
	return &NodesHandler{store: s}
}

func (h *NodesHandler) ListNodes(_ context.Context, req *cloudopsv1.ListNodesRequest) (*cloudopsv1.ListNodesResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	names := make([]string, 0, len(h.store.Nodes))
	for k := range h.store.Nodes {
		names = append(names, k)
	}
	slices.Sort(names)

	out := make([]*cloudopsv1.NodeInfo, 0, len(names))
	for _, name := range names {
		n := h.store.Nodes[name]
		if req != nil && req.PoolName != nil && n.PoolName != req.GetPoolName() {
			continue
		}
		if req != nil && req.Role != nil && n.Role != req.GetRole() {
			continue
		}
		if req != nil && req.Health != nil && n.Health != req.GetHealth() {
			continue
		}
		if req != nil && req.GetUnschedulableOnly() && !n.Unschedulable {
			continue
		}
		out = append(out, proto.Clone(n).(*cloudopsv1.NodeInfo))
	}
	return &cloudopsv1.ListNodesResponse{Nodes: out}, nil
}

func (h *NodesHandler) GetNode(_ context.Context, req *cloudopsv1.GetNodeRequest) (*cloudopsv1.GetNodeResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()

	n, ok := h.store.Nodes[req.GetName()]
	if !ok {
		return nil, fmt.Errorf("node %q not found", req.GetName())
	}
	return &cloudopsv1.GetNodeResponse{Node: proto.Clone(n).(*cloudopsv1.NodeInfo)}, nil
}

func (h *NodesHandler) ListNodePools(_ context.Context, req *cloudopsv1.ListNodePoolsRequest) (*cloudopsv1.ListNodePoolsResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()
	h.store.RecomputeLocked()

	names := make([]string, 0, len(h.store.NodePools))
	for k := range h.store.NodePools {
		names = append(names, k)
	}
	slices.Sort(names)

	out := make([]*cloudopsv1.NodePoolInfo, 0, len(names))
	for _, name := range names {
		p := h.store.NodePools[name]
		if req != nil && req.Role != nil && p.Role != req.GetRole() {
			continue
		}
		out = append(out, proto.Clone(p).(*cloudopsv1.NodePoolInfo))
	}
	return &cloudopsv1.ListNodePoolsResponse{Pools: out}, nil
}

func (h *NodesHandler) GetNodePool(_ context.Context, req *cloudopsv1.GetNodePoolRequest) (*cloudopsv1.GetNodePoolResponse, error) {
	h.store.Mu.RLock()
	defer h.store.Mu.RUnlock()
	h.store.RecomputeLocked()

	p, ok := h.store.NodePools[req.GetName()]
	if !ok {
		return nil, fmt.Errorf("node pool %q not found", req.GetName())
	}
	nodes := make([]*cloudopsv1.NodeInfo, 0, len(p.NodeNames))
	for _, name := range p.NodeNames {
		if n, exists := h.store.Nodes[name]; exists {
			nodes = append(nodes, proto.Clone(n).(*cloudopsv1.NodeInfo))
		}
	}
	return &cloudopsv1.GetNodePoolResponse{
		Pool:  proto.Clone(p).(*cloudopsv1.NodePoolInfo),
		Nodes: nodes,
	}, nil
}

func (h *NodesHandler) ScaleNodePool(_ context.Context, req *cloudopsv1.ScaleNodePoolRequest) (*cloudopsv1.ScaleNodePoolResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	p, ok := h.store.NodePools[req.GetPoolName()]
	if !ok {
		return nil, fmt.Errorf("node pool %q not found", req.GetPoolName())
	}
	if req.GetDesiredNodes() < p.MinNodes || req.GetDesiredNodes() > p.MaxNodes {
		return nil, fmt.Errorf("desired_nodes=%d outside bounds [%d, %d] for pool %q", req.GetDesiredNodes(), p.MinNodes, p.MaxNodes, p.Name)
	}
	prev := p.DesiredNodes
	p.DesiredNodes = req.GetDesiredNodes()

	h.store.RecomputeLocked()
	for len(p.NodeNames) < int(p.DesiredNodes) {
		seq := h.store.NextNodeSeqLocked()
		zone := p.Zones[seq%len(p.Zones)]
		name := fmt.Sprintf("%s-%d", p.Name[:3], seq)
		h.store.Nodes[name] = newHealthyNode(name, p.Name, zone, p.InstanceType, p.Role, h.store.PlatformVersion, seq)
		h.store.RecomputeLocked()
	}

	h.store.RecordAuditLocked("operator", "ScaleNodePool", p.Name, fmt.Sprintf("Scaled %s from %d to %d (%s)", p.Name, prev, p.DesiredNodes, req.GetReason()))
	return &cloudopsv1.ScaleNodePoolResponse{
		Pool:            proto.Clone(p).(*cloudopsv1.NodePoolInfo),
		PreviousDesired: prev,
	}, nil
}

func (h *NodesHandler) CordonNode(_ context.Context, req *cloudopsv1.CordonNodeRequest) (*cloudopsv1.CordonNodeResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	n, ok := h.store.Nodes[req.GetName()]
	if !ok {
		return nil, fmt.Errorf("node %q not found", req.GetName())
	}
	n.Unschedulable = true
	n.Meta.UpdatedAt = timestamppb.Now()
	h.store.RecomputeLocked()
	h.store.RecordAuditLocked("operator", "CordonNode", n.Meta.Name, fmt.Sprintf("Cordoned node %s (%s)", n.Meta.Name, req.GetReason()))
	h.store.RecordEventLocked("platform-system", n.Meta.Name, "Node", "Normal", "NodeNotSchedulable", "Node marked unschedulable by operator")
	return &cloudopsv1.CordonNodeResponse{Node: proto.Clone(n).(*cloudopsv1.NodeInfo)}, nil
}

func (h *NodesHandler) UncordonNode(_ context.Context, req *cloudopsv1.UncordonNodeRequest) (*cloudopsv1.UncordonNodeResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	n, ok := h.store.Nodes[req.GetName()]
	if !ok {
		return nil, fmt.Errorf("node %q not found", req.GetName())
	}
	n.Unschedulable = false
	n.Drained = false
	n.Meta.UpdatedAt = timestamppb.Now()
	h.store.RecomputeLocked()
	h.store.RecordAuditLocked("operator", "UncordonNode", n.Meta.Name, fmt.Sprintf("Uncordoned node %s", n.Meta.Name))
	return &cloudopsv1.UncordonNodeResponse{Node: proto.Clone(n).(*cloudopsv1.NodeInfo)}, nil
}

func (h *NodesHandler) DrainNode(_ context.Context, req *cloudopsv1.DrainNodeRequest) (*cloudopsv1.DrainNodeResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	n, ok := h.store.Nodes[req.GetName()]
	if !ok {
		return nil, fmt.Errorf("node %q not found", req.GetName())
	}
	evicted := slices.Clone(n.HostedWorkloads)
	n.Unschedulable = true
	n.Drained = true
	n.HostedWorkloads = nil
	n.Allocated.CpuMillicores = 200
	n.Allocated.MemoryMib = 512
	n.Meta.UpdatedAt = timestamppb.Now()

	h.store.RecomputeLocked()
	h.store.RecordAuditLocked("operator", "DrainNode", n.Meta.Name, fmt.Sprintf("Drained node %s (evicted %d workloads)", n.Meta.Name, len(evicted)))
	h.store.RecordEventLocked("platform-system", n.Meta.Name, "Node", "Normal", "NodeDrained", fmt.Sprintf("Evicted %d workloads safely", len(evicted)))
	return &cloudopsv1.DrainNodeResponse{
		Node:             proto.Clone(n).(*cloudopsv1.NodeInfo),
		EvictedWorkloads: evicted,
	}, nil
}

func (h *NodesHandler) SetNodeTaint(_ context.Context, req *cloudopsv1.SetNodeTaintRequest) (*cloudopsv1.SetNodeTaintResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	n, ok := h.store.Nodes[req.GetName()]
	if !ok {
		return nil, fmt.Errorf("node %q not found", req.GetName())
	}
	if req.GetTaint() == nil {
		return nil, fmt.Errorf("taint is required")
	}

	t := req.GetTaint()
	filtered := make([]*cloudopsv1.NodeTaint, 0, len(n.Taints)+1)
	for _, existing := range n.Taints {
		if existing.Key == t.Key && existing.Effect == t.Effect {
			continue
		}
		filtered = append(filtered, existing)
	}
	if !req.GetRemove() {
		filtered = append(filtered, proto.Clone(t).(*cloudopsv1.NodeTaint))
	}
	n.Taints = filtered
	n.Meta.UpdatedAt = timestamppb.Now()
	h.store.RecordAuditLocked("operator", "SetNodeTaint", n.Meta.Name, fmt.Sprintf("Updated taint %s:%s (remove=%v)", t.Key, t.Effect, req.GetRemove()))
	return &cloudopsv1.SetNodeTaintResponse{Node: proto.Clone(n).(*cloudopsv1.NodeInfo)}, nil
}

func (h *NodesHandler) ReplaceNode(_ context.Context, req *cloudopsv1.ReplaceNodeRequest) (*cloudopsv1.ReplaceNodeResponse, error) {
	h.store.Mu.Lock()
	defer h.store.Mu.Unlock()

	old, ok := h.store.Nodes[req.GetName()]
	if !ok {
		return nil, fmt.Errorf("node %q not found", req.GetName())
	}
	migrated := slices.Clone(old.HostedWorkloads)
	seq := h.store.NextNodeSeqLocked()
	newName := fmt.Sprintf("%s-repl-%d", old.PoolName[:3], seq)
	replacement := newHealthyNode(newName, old.PoolName, old.Zone, old.InstanceType, old.Role, h.store.PlatformVersion, seq)
	replacement.Taints = slices.Clone(old.Taints)
	replacement.HostedWorkloads = migrated

	delete(h.store.Nodes, old.Meta.Name)
	h.store.Nodes[newName] = replacement
	h.store.RecomputeLocked()
	h.store.RecordAuditLocked("operator", "ReplaceNode", old.Meta.Name, fmt.Sprintf("Replaced %s with %s (%s)", old.Meta.Name, newName, req.GetReason()))
	return &cloudopsv1.ReplaceNodeResponse{
		DecommissionedNode: old.Meta.Name,
		ReplacementNode:    proto.Clone(replacement).(*cloudopsv1.NodeInfo),
		MigratedWorkloads:  migrated,
	}, nil
}

func newHealthyNode(name, pool, zone, itype string, role cloudopsv1.NodeRole, version string, seq int) *cloudopsv1.NodeInfo {
	capRes := &cloudopsv1.ResourceQuantities{CpuMillicores: 16000, MemoryMib: 65536}
	allocRes := &cloudopsv1.ResourceQuantities{CpuMillicores: 1200, MemoryMib: 2048}
	if role == cloudopsv1.NodeRole_NODE_ROLE_GPU {
		capRes.GpuCount = proto.Int32(2)
	}
	now := timestamppb.Now()
	return &cloudopsv1.NodeInfo{
		Meta: &cloudopsv1.ResourceMeta{
			Name:      name,
			Labels:    map[string]string{"pool": pool, "topology.zone": zone},
			CreatedAt: now,
			UpdatedAt: now,
		},
		PoolName:       pool,
		Zone:           zone,
		InstanceType:   itype,
		InternalIp:     fmt.Sprintf("10.42.9.%d", 10+seq),
		KubeletVersion: version,
		Role:           role,
		Health:         cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY,
		Capacity:       capRes,
		Allocated:      allocRes,
		DiskUsagePct:   22.5,
		Conditions: []*cloudopsv1.Condition{
			{Type: "Ready", Status: true, Reason: "KubeletReady", Message: "kubelet is posting ready status", LastTransitionAt: now},
			{Type: "DiskPressure", Status: false, Reason: "KubeletHasNoDiskPressure", Message: "kubelet has no disk pressure", LastTransitionAt: now},
		},
	}
}
