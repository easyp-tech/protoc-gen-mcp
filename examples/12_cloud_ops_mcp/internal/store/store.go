// Package store holds the in-memory CloudOps fleet state shared across all six
// tool services, nine MCP resources, and six operational prompts.
package store

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	cloudopsv1 "github.com/easyp-tech/protoc-gen-mcp/examples/12_cloud_ops_mcp/proto/cloudops/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// DeploymentKey formats the canonical map key for a namespaced workload.
func DeploymentKey(namespace, name string) string {
	return namespace + "/" + name
}

// ClusterStore is a thread-safe in-memory simulation of a multi-AZ production
// cluster. Every read returns cloned protobuf messages so callers cannot mutate
// internal state without holding Mu.
type ClusterStore struct {
	Mu sync.RWMutex

	ClusterName     string
	Environment     cloudopsv1.Environment
	PlatformVersion string

	Namespaces  map[string]*cloudopsv1.NamespaceInfo
	NodePools   map[string]*cloudopsv1.NodePoolInfo
	Nodes       map[string]*cloudopsv1.NodeInfo
	Deployments map[string]*cloudopsv1.DeploymentInfo
	Revisions   map[string][]*cloudopsv1.RolloutRevision
	Logs        map[string][]string
	Events      []*cloudopsv1.ClusterEvent
	SLOs        map[string]*cloudopsv1.SLOBudget
	Edges       map[string][]*cloudopsv1.DependencyEdge
	Incidents   map[string]*cloudopsv1.IncidentRecord
	OnCall      []*cloudopsv1.OnCallResponder
	Releases    map[string]*cloudopsv1.PlatformRelease
	Policies    map[string]*cloudopsv1.GuardrailPolicy
	Windows     []*cloudopsv1.MaintenanceWindow
	AuditTrail  []*cloudopsv1.AuditEvent

	nextIncidentSeq int
	nextAuditSeq    int
	nextEventSeq    int
	nextWindowSeq   int
	nextNodeSeq     int
}

// NewSeeded returns a realistic multi-AZ cluster with an active CrashLoopBackOff
// checkout outage (INC-401), a degraded GPU node with DiskPressure (INC-402),
// and a pending platform release (v1.32.0) waiting on readiness checks.
func NewSeeded() *ClusterStore {
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	ts := func(offset time.Duration) *timestamppb.Timestamp {
		return timestamppb.New(base.Add(offset))
	}

	s := &ClusterStore{
		ClusterName:     "prod-eu-central-1",
		Environment:     cloudopsv1.Environment_ENVIRONMENT_PRODUCTION,
		PlatformVersion: "v1.31.6",
		Namespaces:      map[string]*cloudopsv1.NamespaceInfo{},
		NodePools:       map[string]*cloudopsv1.NodePoolInfo{},
		Nodes:           map[string]*cloudopsv1.NodeInfo{},
		Deployments:     map[string]*cloudopsv1.DeploymentInfo{},
		Revisions:       map[string][]*cloudopsv1.RolloutRevision{},
		Logs:            map[string][]string{},
		SLOs:            map[string]*cloudopsv1.SLOBudget{},
		Edges:           map[string][]*cloudopsv1.DependencyEdge{},
		Incidents:       map[string]*cloudopsv1.IncidentRecord{},
		Releases:        map[string]*cloudopsv1.PlatformRelease{},
		Policies:        map[string]*cloudopsv1.GuardrailPolicy{},
		nextIncidentSeq: 403,
		nextAuditSeq:    1003,
		nextEventSeq:    2005,
		nextWindowSeq:   302,
		nextNodeSeq:     3,
	}

	// Namespaces
	s.Namespaces["checkout"] = &cloudopsv1.NamespaceInfo{
		Name: "checkout", OwnerTeam: "commerce-core",
		Environment: cloudopsv1.Environment_ENVIRONMENT_PRODUCTION,
		QuotaLimit:  &cloudopsv1.ResourceQuantities{CpuMillicores: 16000, MemoryMib: 32768},
		QuotaUsed:   &cloudopsv1.ResourceQuantities{CpuMillicores: 6500, MemoryMib: 12288},
	}
	s.Namespaces["payments"] = &cloudopsv1.NamespaceInfo{
		Name: "payments", OwnerTeam: "finops-platform",
		Environment: cloudopsv1.Environment_ENVIRONMENT_PRODUCTION,
		QuotaLimit:  &cloudopsv1.ResourceQuantities{CpuMillicores: 12000, MemoryMib: 24576},
		QuotaUsed:   &cloudopsv1.ResourceQuantities{CpuMillicores: 4800, MemoryMib: 9216},
	}
	s.Namespaces["search"] = &cloudopsv1.NamespaceInfo{
		Name: "search", OwnerTeam: "discovery-ml",
		Environment: cloudopsv1.Environment_ENVIRONMENT_PRODUCTION,
		QuotaLimit:  &cloudopsv1.ResourceQuantities{CpuMillicores: 24000, MemoryMib: 65536, GpuCount: proto.Int32(4)},
		QuotaUsed:   &cloudopsv1.ResourceQuantities{CpuMillicores: 9200, MemoryMib: 24576, GpuCount: proto.Int32(2)},
	}
	s.Namespaces["platform-system"] = &cloudopsv1.NamespaceInfo{
		Name: "platform-system", OwnerTeam: "platform-sre",
		Environment: cloudopsv1.Environment_ENVIRONMENT_PRODUCTION,
		QuotaLimit:  &cloudopsv1.ResourceQuantities{CpuMillicores: 8000, MemoryMib: 16384},
		QuotaUsed:   &cloudopsv1.ResourceQuantities{CpuMillicores: 2600, MemoryMib: 4096},
	}

	// Node pools
	s.NodePools["system-arm64"] = &cloudopsv1.NodePoolInfo{
		Name: "system-arm64", Role: cloudopsv1.NodeRole_NODE_ROLE_SYSTEM,
		InstanceType: "c7g.2xlarge", Zones: []string{"eu-central-1a", "eu-central-1b"},
		MinNodes: 2, MaxNodes: 4, DesiredNodes: 2,
	}
	s.NodePools["general-amd64"] = &cloudopsv1.NodePoolInfo{
		Name: "general-amd64", Role: cloudopsv1.NodeRole_NODE_ROLE_WORKER,
		InstanceType: "m7i.4xlarge", Zones: []string{"eu-central-1a", "eu-central-1b", "eu-central-1c"},
		MinNodes: 2, MaxNodes: 12, DesiredNodes: 2,
	}
	s.NodePools["gpu-inference"] = &cloudopsv1.NodePoolInfo{
		Name: "gpu-inference", Role: cloudopsv1.NodeRole_NODE_ROLE_GPU,
		InstanceType: "g5.4xlarge", Zones: []string{"eu-central-1a", "eu-central-1b"},
		MinNodes: 1, MaxNodes: 6, DesiredNodes: 2,
	}

	// Nodes (6 total, 1 degraded with DiskPressure)
	addNode := func(name, pool, zone, ip, itype string, role cloudopsv1.NodeRole, health cloudopsv1.HealthStatus, disk float64, hosted []string, conds []*cloudopsv1.Condition, taints []*cloudopsv1.NodeTaint) {
		capRes := &cloudopsv1.ResourceQuantities{CpuMillicores: 16000, MemoryMib: 65536}
		allocRes := &cloudopsv1.ResourceQuantities{CpuMillicores: 6400, MemoryMib: 24576}
		if role == cloudopsv1.NodeRole_NODE_ROLE_GPU {
			capRes.GpuCount = proto.Int32(2)
			allocRes.GpuCount = proto.Int32(1)
		}
		s.Nodes[name] = &cloudopsv1.NodeInfo{
			Meta: &cloudopsv1.ResourceMeta{
				Name:      name,
				Labels:    map[string]string{"pool": pool, "topology.zone": zone},
				CreatedAt: ts(-72 * time.Hour),
				UpdatedAt: ts(-5 * time.Minute),
			},
			PoolName:        pool,
			Zone:            zone,
			InstanceType:    itype,
			InternalIp:      ip,
			KubeletVersion:  "v1.31.6",
			Role:            role,
			Health:          health,
			Capacity:        capRes,
			Allocated:       allocRes,
			DiskUsagePct:    disk,
			Taints:          taints,
			Conditions:      conds,
			HostedWorkloads: hosted,
		}
	}

	healthyConds := []*cloudopsv1.Condition{
		{Type: "Ready", Status: true, Reason: "KubeletReady", Message: "kubelet is posting ready status", LastTransitionAt: ts(-72 * time.Hour)},
		{Type: "DiskPressure", Status: false, Reason: "KubeletHasNoDiskPressure", Message: "kubelet has no disk pressure", LastTransitionAt: ts(-72 * time.Hour)},
	}
	diskPressureConds := []*cloudopsv1.Condition{
		{Type: "Ready", Status: true, Reason: "KubeletReady", Message: "kubelet is posting ready status", LastTransitionAt: ts(-72 * time.Hour)},
		{Type: "DiskPressure", Status: true, Reason: "KubeletHasDiskPressure", Message: "ephemeral storage usage at 93.4% on /var/lib/containerd", LastTransitionAt: ts(-18 * time.Minute)},
	}
	gpuTaints := []*cloudopsv1.NodeTaint{{Key: "nvidia.com/gpu", Value: proto.String("present"), Effect: "NoSchedule"}}

	addNode("sys-eu-1", "system-arm64", "eu-central-1a", "10.42.0.11", "c7g.2xlarge", cloudopsv1.NodeRole_NODE_ROLE_SYSTEM, cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY, 38.2, []string{"platform-system/ingress-controller"}, healthyConds, nil)
	addNode("sys-eu-2", "system-arm64", "eu-central-1b", "10.42.0.12", "c7g.2xlarge", cloudopsv1.NodeRole_NODE_ROLE_SYSTEM, cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY, 41.0, []string{"platform-system/metrics-collector"}, healthyConds, nil)
	addNode("wrk-eu-1", "general-amd64", "eu-central-1a", "10.42.1.21", "m7i.4xlarge", cloudopsv1.NodeRole_NODE_ROLE_WORKER, cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY, 54.6, []string{"checkout/checkout-api", "checkout/cart-service", "payments/payment-gateway"}, healthyConds, nil)
	addNode("wrk-eu-2", "general-amd64", "eu-central-1b", "10.42.1.22", "m7i.4xlarge", cloudopsv1.NodeRole_NODE_ROLE_WORKER, cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY, 59.1, []string{"payments/ledger-worker", "search/search-gateway"}, healthyConds, nil)
	addNode("gpu-eu-1", "gpu-inference", "eu-central-1a", "10.42.2.31", "g5.4xlarge", cloudopsv1.NodeRole_NODE_ROLE_GPU, cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY, 47.8, []string{"search/reranker-gpu"}, healthyConds, gpuTaints)
	addNode("gpu-eu-2", "gpu-inference", "eu-central-1b", "10.42.2.32", "g5.4xlarge", cloudopsv1.NodeRole_NODE_ROLE_GPU, cloudopsv1.HealthStatus_HEALTH_STATUS_DEGRADED, 93.4, []string{"search/reranker-gpu"}, diskPressureConds, gpuTaints)

	// Deployments (8 total: checkout/checkout-api CrashLoopBackOff, payments/ledger-worker Degraded)
	addDep := func(ns, name, image, pool string, rev, desired, ready, restarts int32, phase cloudopsv1.WorkloadPhase, lastErr string, revs []*cloudopsv1.RolloutRevision, logs []string) {
		k := DeploymentKey(ns, name)
		s.Deployments[k] = &cloudopsv1.DeploymentInfo{
			Meta: &cloudopsv1.ResourceMeta{
				Name:      name,
				Namespace: proto.String(ns),
				Labels:    map[string]string{"app": name, "tier": ns},
				CreatedAt: ts(-48 * time.Hour),
				UpdatedAt: ts(-10 * time.Minute),
			},
			Namespace:       ns,
			Image:           image,
			CurrentRevision: rev,
			DesiredReplicas: desired,
			ReadyReplicas:   ready,
			RestartCount:    restarts,
			Phase:           phase,
			TargetPool:      pool,
			Requests:        &cloudopsv1.ResourceQuantities{CpuMillicores: 500, MemoryMib: 1024},
			Limits:          &cloudopsv1.ResourceQuantities{CpuMillicores: 2000, MemoryMib: 4096},
			LastError:       lastErr,
			Conditions: []*cloudopsv1.Condition{
				{
					Type:             "Available",
					Status:           phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING,
					Reason:           phase.String(),
					Message:          lastErr,
					LastTransitionAt: ts(-10 * time.Minute),
				},
			},
		}
		s.Revisions[k] = revs
		s.Logs[k] = logs
	}

	addDep("checkout", "checkout-api", "registry.example.com/checkout-api:v2.14.0-rc3", "general-amd64", 12, 4, 1, 19,
		cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_CRASH_LOOP,
		"Back-off restarting failed container: panic: missing CHECKOUT_SIGNING_KEY_V2 env var",
		[]*cloudopsv1.RolloutRevision{
			{Revision: 10, Image: "registry.example.com/checkout-api:v2.13.7", ChangeCause: "Add idempotency header checks", DeployedBy: "ci-bot", DeployedAt: ts(-96 * time.Hour), KnownGood: true},
			{Revision: 11, Image: "registry.example.com/checkout-api:v2.13.8", ChangeCause: "Fix tax rounding edge case", DeployedBy: "ci-bot", DeployedAt: ts(-24 * time.Hour), KnownGood: true},
			{Revision: 12, Image: "registry.example.com/checkout-api:v2.14.0-rc3", ChangeCause: "Enable v2 token signing", DeployedBy: "release-bot", DeployedAt: ts(-22 * time.Minute), KnownGood: false},
		},
		[]string{
			"2026-12-04T09:42:01Z INFO checkout-api starting version=v2.14.0-rc3",
			"2026-12-04T09:42:02Z WARN config loader: CHECKOUT_SIGNING_KEY_V2 not mounted",
			"2026-12-04T09:42:02Z ERROR fatal panic: missing CHECKOUT_SIGNING_KEY_V2 env var; exiting code=2",
			"2026-12-04T09:45:11Z ERROR CrashLoopBackOff restart=19 pod=checkout-api-6d8f9c-7x2kp",
		},
	)
	addDep("checkout", "cart-service", "registry.example.com/cart-service:v1.9.4", "general-amd64", 7, 3, 3, 0,
		cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING, "",
		[]*cloudopsv1.RolloutRevision{
			{Revision: 7, Image: "registry.example.com/cart-service:v1.9.4", ChangeCause: "Redis pool tuning", DeployedBy: "ci-bot", DeployedAt: ts(-36 * time.Hour), KnownGood: true},
		},
		[]string{"2026-12-04T09:58:00Z INFO cart-service serving grpc on :8080 health=ok"},
	)
	addDep("payments", "payment-gateway", "registry.example.com/payment-gateway:v4.2.1", "general-amd64", 15, 4, 4, 0,
		cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING, "",
		[]*cloudopsv1.RolloutRevision{
			{Revision: 15, Image: "registry.example.com/payment-gateway:v4.2.1", ChangeCause: "TLS 1.3 cipher refresh", DeployedBy: "ci-bot", DeployedAt: ts(-48 * time.Hour), KnownGood: true},
		},
		[]string{"2026-12-04T09:59:12Z INFO payment-gateway p99=18ms errors=0.00%"},
	)
	addDep("payments", "ledger-worker", "registry.example.com/ledger-worker:v3.5.2", "general-amd64", 9, 3, 2, 4,
		cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_DEGRADED,
		"1 replica pending due to transient checkout-api timeout backlog",
		[]*cloudopsv1.RolloutRevision{
			{Revision: 8, Image: "registry.example.com/ledger-worker:v3.5.1", ChangeCause: "Batch commit optimization", DeployedBy: "ci-bot", DeployedAt: ts(-72 * time.Hour), KnownGood: true},
			{Revision: 9, Image: "registry.example.com/ledger-worker:v3.5.2", ChangeCause: "Increase consumer concurrency", DeployedBy: "ci-bot", DeployedAt: ts(-4 * time.Hour), KnownGood: true},
		},
		[]string{
			"2026-12-04T09:50:10Z WARN upstream checkout-api timeout after 2000ms",
			"2026-12-04T09:55:44Z INFO queue depth=412 workers_ready=2/3",
		},
	)
	addDep("search", "search-gateway", "registry.example.com/search-gateway:v2.4.0", "general-amd64", 5, 3, 3, 0,
		cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING, "",
		[]*cloudopsv1.RolloutRevision{
			{Revision: 5, Image: "registry.example.com/search-gateway:v2.4.0", ChangeCause: "Hybrid vector ranking", DeployedBy: "ci-bot", DeployedAt: ts(-18 * time.Hour), KnownGood: true},
		},
		[]string{"2026-12-04T09:59:30Z INFO search-gateway qps=480 p99=34ms"},
	)
	addDep("search", "reranker-gpu", "registry.example.com/reranker-gpu:v1.4.2", "gpu-inference", 4, 2, 2, 1,
		cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING, "",
		[]*cloudopsv1.RolloutRevision{
			{Revision: 4, Image: "registry.example.com/reranker-gpu:v1.4.2", ChangeCause: "FP16 tensor cores", DeployedBy: "ml-bot", DeployedAt: ts(-12 * time.Hour), KnownGood: true},
		},
		[]string{"2026-12-04T09:57:05Z WARN node gpu-eu-2 reporting disk pressure; cache cleanup triggered"},
	)
	addDep("platform-system", "ingress-controller", "registry.example.com/envoy-gateway:v1.2.5", "system-arm64", 3, 2, 2, 0,
		cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING, "",
		[]*cloudopsv1.RolloutRevision{
			{Revision: 3, Image: "registry.example.com/envoy-gateway:v1.2.5", ChangeCause: "HTTP/3 keepalive fix", DeployedBy: "sre-bot", DeployedAt: ts(-120 * time.Hour), KnownGood: true},
		},
		[]string{"2026-12-04T09:59:50Z INFO envoy-gateway active_connections=1240"},
	)
	addDep("platform-system", "metrics-collector", "registry.example.com/alloy:v1.8.1", "system-arm64", 2, 2, 2, 0,
		cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_RUNNING, "",
		[]*cloudopsv1.RolloutRevision{
			{Revision: 2, Image: "registry.example.com/alloy:v1.8.1", ChangeCause: "Reduce scrape cardinality", DeployedBy: "sre-bot", DeployedAt: ts(-90 * time.Hour), KnownGood: true},
		},
		[]string{"2026-12-04T09:59:55Z INFO metrics-collector scraped_targets=118"},
	)

	// Events
	s.Events = []*cloudopsv1.ClusterEvent{
		{Id: "evt-2001", Timestamp: ts(-20 * time.Minute), Namespace: "checkout", InvolvedObject: "checkout-api", Kind: "Deployment", EventType: "Warning", Reason: "BackOff", Message: "Back-off restarting failed container checkout-api (v2.14.0-rc3)", Count: 19},
		{Id: "evt-2002", Timestamp: ts(-18 * time.Minute), Namespace: "platform-system", InvolvedObject: "gpu-eu-2", Kind: "Node", EventType: "Warning", Reason: "DiskPressure", Message: "Node gpu-eu-2 crossed 90% containerd root disk usage (93.4%)", Count: 6},
		{Id: "evt-2003", Timestamp: ts(-11 * time.Minute), Namespace: "payments", InvolvedObject: "ledger-worker", Kind: "Deployment", EventType: "Warning", Reason: "UpstreamTimeout", Message: "Elevated checkout-api RPC timeouts causing replica backoff", Count: 4},
		{Id: "evt-2004", Timestamp: ts(-5 * time.Minute), Namespace: "search", InvolvedObject: "search-gateway", Kind: "Deployment", EventType: "Normal", Reason: "ScaledUp", Message: "All 3 replicas healthy", Count: 1},
	}

	// SLOs
	s.SLOs["checkout/checkout-api"] = &cloudopsv1.SLOBudget{
		Service: "checkout/checkout-api", TargetAvailabilityPct: 99.95,
		CurrentAvailabilityPct: 94.20, BurnRate_1H: 18.6, BudgetRemainingPct: 31.4,
	}
	s.SLOs["payments/payment-gateway"] = &cloudopsv1.SLOBudget{
		Service: "payments/payment-gateway", TargetAvailabilityPct: 99.99,
		CurrentAvailabilityPct: 99.995, BurnRate_1H: 0.4, BudgetRemainingPct: 88.2,
	}
	s.SLOs["search/search-gateway"] = &cloudopsv1.SLOBudget{
		Service: "search/search-gateway", TargetAvailabilityPct: 99.90,
		CurrentAvailabilityPct: 99.94, BurnRate_1H: 0.7, BudgetRemainingPct: 92.5,
	}

	// Dependency edges
	s.Edges["checkout/checkout-api"] = []*cloudopsv1.DependencyEdge{
		{Source: "platform-system/ingress-controller", Target: "checkout/checkout-api", RequestsPerSec: 320, ErrorRatePct: 5.8, P99LatencyMs: 840, Health: cloudopsv1.HealthStatus_HEALTH_STATUS_CRITICAL},
		{Source: "checkout/checkout-api", Target: "checkout/cart-service", RequestsPerSec: 290, ErrorRatePct: 0.1, P99LatencyMs: 12, Health: cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY},
		{Source: "checkout/checkout-api", Target: "payments/payment-gateway", RequestsPerSec: 185, ErrorRatePct: 0.05, P99LatencyMs: 19, Health: cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY},
		{Source: "payments/ledger-worker", Target: "checkout/checkout-api", RequestsPerSec: 45, ErrorRatePct: 7.2, P99LatencyMs: 1920, Health: cloudopsv1.HealthStatus_HEALTH_STATUS_DEGRADED},
	}

	// Incidents (2 open)
	s.Incidents["INC-401"] = &cloudopsv1.IncidentRecord{
		Id:               "INC-401",
		Title:            "Checkout API CrashLoopBackOff after v2.14.0-rc3 rollout",
		Summary:          "3 of 4 checkout-api replicas are crash-looping due to missing CHECKOUT_SIGNING_KEY_V2; 1h error budget burn rate at 18.6x.",
		Severity:         cloudopsv1.Severity_SEVERITY_SEV1,
		State:            cloudopsv1.IncidentState_INCIDENT_STATE_INVESTIGATING,
		Commander:        "elena.k",
		AffectedServices: []string{"checkout/checkout-api", "payments/ledger-worker"},
		OpenedAt:         ts(-21 * time.Minute),
		Timeline: []*cloudopsv1.IncidentTimelineEntry{
			{Timestamp: ts(-21 * time.Minute), Author: "alertmanager", Message: "Paged SEV1: checkout-api availability dropped below 95%."},
			{Timestamp: ts(-17 * time.Minute), Author: "elena.k", Message: "Correlated crash start with revision 12 image v2.14.0-rc3."},
		},
	}
	s.Incidents["INC-402"] = &cloudopsv1.IncidentRecord{
		Id:               "INC-402",
		Title:            "GPU node gpu-eu-2 experiencing DiskPressure (93.4%)",
		Summary:          "Root NVMe volume on gpu-eu-2 crossed 90% threshold; risk of image GC thrashing and reranker pod eviction.",
		Severity:         cloudopsv1.Severity_SEVERITY_SEV2,
		State:            cloudopsv1.IncidentState_INCIDENT_STATE_OPEN,
		Commander:        "david.m",
		AffectedServices: []string{"search/reranker-gpu"},
		AffectedNodes:    []string{"gpu-eu-2"},
		OpenedAt:         ts(-18 * time.Minute),
		Timeline: []*cloudopsv1.IncidentTimelineEntry{
			{Timestamp: ts(-18 * time.Minute), Author: "alertmanager", Message: "NodeDiskPressure firing on gpu-eu-2 (93.4% used)."},
		},
	}

	// On-call roster
	s.OnCall = []*cloudopsv1.OnCallResponder{
		{Team: "platform-sre", PrimaryEngineer: "elena.k", SecondaryEngineer: "david.m", EscalationChannel: "#sre-warroom", ShiftEndsAt: ts(8 * time.Hour)},
		{Team: "commerce-core", PrimaryEngineer: "mikhail.v", SecondaryEngineer: "anna.s", EscalationChannel: "#checkout-oncall", ShiftEndsAt: ts(6 * time.Hour)},
		{Team: "finops-platform", PrimaryEngineer: "olga.r", SecondaryEngineer: "timur.b", EscalationChannel: "#payments-oncall", ShiftEndsAt: ts(10 * time.Hour)},
	}

	// Releases
	s.Releases["v1.31.6"] = &cloudopsv1.PlatformRelease{
		Version: "v1.31.6", Channel: "stable",
		Phase: cloudopsv1.ReleasePhase_RELEASE_PHASE_DEPLOYED, RequiresApproval: false,
		ApprovedBy: proto.String("sre-automation"),
		Highlights: []string{"Containerd 2.0 security fixes", "Envoy Gateway 1.2.5"},
		PublishedAt: ts(-240 * time.Hour), DeployedAt: ts(-192 * time.Hour),
	}
	s.Releases["v1.32.0"] = &cloudopsv1.PlatformRelease{
		Version: "v1.32.0", Channel: "stable",
		Phase: cloudopsv1.ReleasePhase_RELEASE_PHASE_PENDING_APPROVAL, RequiresApproval: true,
		Highlights:      []string{"Kubernetes 1.32 control plane", "DRA GPU scheduling GA", "Improved eBPF conntrack GC"},
		BreakingNotices: []string{"Removed legacy v1beta2 FlowSchema API"},
		PublishedAt:     ts(-6 * time.Hour),
	}

	// Guardrail policies
	mustStruct := func(m map[string]any) *structpb.Struct {
		st, err := structpb.NewStruct(m)
		if err != nil {
			panic(err)
		}
		return st
	}
	s.Policies["pol-trusted-registry"] = &cloudopsv1.GuardrailPolicy{
		Id: "pol-trusted-registry", Title: "Require Trusted Image Registry",
		Description: "All production images must originate from registry.example.com/ and avoid mutable :latest tags.",
		Mode:        cloudopsv1.PolicyEnforcementMode_POLICY_ENFORCEMENT_MODE_ENFORCE,
		Parameters:  mustStruct(map[string]any{"allowedPrefix": "registry.example.com/", "forbidLatestTag": true}),
		UpdatedAt:   ts(-48 * time.Hour),
	}
	s.Policies["pol-ha-min-replicas"] = &cloudopsv1.GuardrailPolicy{
		Id: "pol-ha-min-replicas", Title: "Minimum High-Availability Replicas",
		Description:      "Critical checkout and payments services must run at least 2 replicas.",
		Mode:             cloudopsv1.PolicyEnforcementMode_POLICY_ENFORCEMENT_MODE_ENFORCE,
		TargetNamespaces: []string{"checkout", "payments"},
		Parameters:       mustStruct(map[string]any{"minReplicas": 2}),
		UpdatedAt:        ts(-48 * time.Hour),
	}
	s.Policies["pol-upgrade-gate"] = &cloudopsv1.GuardrailPolicy{
		Id: "pol-upgrade-gate", Title: "Zero SEV1 Upgrade Gate",
		Description: "Platform upgrades require zero open SEV1 incidents and healthy critical workloads.",
		Mode:        cloudopsv1.PolicyEnforcementMode_POLICY_ENFORCEMENT_MODE_ENFORCE,
		Parameters:  mustStruct(map[string]any{"blockOnSev1": true, "blockOnCrashLoop": true}),
		UpdatedAt:   ts(-24 * time.Hour),
	}
	s.Policies["pol-gpu-headroom"] = &cloudopsv1.GuardrailPolicy{
		Id: "pol-gpu-headroom", Title: "GPU Pool Headroom Advisory",
		Description:      "Warn when GPU node pools drop below 25% spare capacity.",
		Mode:             cloudopsv1.PolicyEnforcementMode_POLICY_ENFORCEMENT_MODE_WARN,
		TargetNamespaces: []string{"search"},
		Parameters:       mustStruct(map[string]any{"minHeadroomPct": 25}),
		UpdatedAt:        ts(-12 * time.Hour),
	}

	s.Windows = []*cloudopsv1.MaintenanceWindow{
		{
			Id: "mw-301", Title: "Weekly EU-Central Patch Window",
			StartsAt: ts(4 * time.Hour), Duration: durationpb.New(2 * time.Hour),
			AllowedActions: []string{"ApprovePlatformRelease", "ReplaceNode", "DrainNode"},
			CreatedBy:      "sre-admin",
		},
	}

	s.AuditTrail = []*cloudopsv1.AuditEvent{
		{Id: "aud-1001", Timestamp: ts(-24 * time.Hour), Actor: "ci-bot", Action: "UpdateDeploymentImage", Target: "checkout/checkout-api", Summary: "Deployed v2.13.8 (rev 11)"},
		{Id: "aud-1002", Timestamp: ts(-22 * time.Minute), Actor: "release-bot", Action: "UpdateDeploymentImage", Target: "checkout/checkout-api", Summary: "Deployed v2.14.0-rc3 (rev 12)"},
	}

	s.recomputeLocked()
	return s
}

// recomputeLocked refreshes derived node-pool counts and namespace health metrics.
func (s *ClusterStore) recomputeLocked() {
	// Reset pools
	for _, pool := range s.NodePools {
		pool.NodeNames = nil
		pool.ReadyNodes = 0
		pool.Health = cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY
	}
	nodeNames := s.sortedNodeNamesLocked()
	for _, name := range nodeNames {
		n := s.Nodes[name]
		pool, ok := s.NodePools[n.PoolName]
		if !ok {
			continue
		}
		pool.NodeNames = append(pool.NodeNames, name)
		if n.Health == cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY && !n.Unschedulable {
			pool.ReadyNodes++
		} else if n.Health == cloudopsv1.HealthStatus_HEALTH_STATUS_DEGRADED || n.Health == cloudopsv1.HealthStatus_HEALTH_STATUS_CRITICAL {
			pool.Health = cloudopsv1.HealthStatus_HEALTH_STATUS_DEGRADED
		}
	}

	// Reset namespaces
	for _, ns := range s.Namespaces {
		ns.WorkloadCount = 0
		ns.UnhealthyWorkloadCount = 0
		ns.Health = cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY
	}
	for _, d := range s.Deployments {
		ns, ok := s.Namespaces[d.Namespace]
		if !ok {
			continue
		}
		ns.WorkloadCount++
		switch d.Phase {
		case cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_CRASH_LOOP:
			ns.UnhealthyWorkloadCount++
			ns.Health = cloudopsv1.HealthStatus_HEALTH_STATUS_CRITICAL
		case cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_DEGRADED:
			ns.UnhealthyWorkloadCount++
			if ns.Health != cloudopsv1.HealthStatus_HEALTH_STATUS_CRITICAL {
				ns.Health = cloudopsv1.HealthStatus_HEALTH_STATUS_DEGRADED
			}
		}
	}
}

// RecordAuditLocked appends an audit entry; caller must hold s.Mu.Lock().
func (s *ClusterStore) RecordAuditLocked(actor, action, target, summary string) {
	if actor == "" {
		actor = "operator"
	}
	s.AuditTrail = append(s.AuditTrail, &cloudopsv1.AuditEvent{
		Id:        fmt.Sprintf("aud-%d", s.nextAuditSeq),
		Timestamp: timestamppb.Now(),
		Actor:     actor,
		Action:    action,
		Target:    target,
		Summary:   summary,
	})
	s.nextAuditSeq++
}

// RecordEventLocked appends a cluster event; caller must hold s.Mu.Lock().
func (s *ClusterStore) RecordEventLocked(namespace, obj, kind, eventType, reason, msg string) {
	s.Events = append(s.Events, &cloudopsv1.ClusterEvent{
		Id:             fmt.Sprintf("evt-%d", s.nextEventSeq),
		Timestamp:      timestamppb.Now(),
		Namespace:      namespace,
		InvolvedObject: obj,
		Kind:           kind,
		EventType:      eventType,
		Reason:         reason,
		Message:        msg,
		Count:          1,
	})
	s.nextEventSeq++
}

// NextIncidentIDLocked allocates the next incident identifier.
func (s *ClusterStore) NextIncidentIDLocked() string {
	id := fmt.Sprintf("INC-%d", s.nextIncidentSeq)
	s.nextIncidentSeq++
	return id
}

// NextWindowIDLocked allocates the next maintenance window identifier.
func (s *ClusterStore) NextWindowIDLocked() string {
	id := fmt.Sprintf("mw-%d", s.nextWindowSeq)
	s.nextWindowSeq++
	return id
}

// NextNodeSeqLocked allocates a sequence suffix for newly provisioned nodes.
func (s *ClusterStore) NextNodeSeqLocked() int {
	n := s.nextNodeSeq
	s.nextNodeSeq++
	return n
}

// RecomputeLocked refreshes pool and namespace rollups after mutations.
func (s *ClusterStore) RecomputeLocked() {
	s.recomputeLocked()
}

func (s *ClusterStore) sortedNodeNamesLocked() []string {
	keys := make([]string, 0, len(s.Nodes))
	for k := range s.Nodes {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// ComputeOverviewLocked builds a fresh GetClusterOverviewResponse snapshot.
func (s *ClusterStore) ComputeOverviewLocked(includeSLOs bool) *cloudopsv1.GetClusterOverviewResponse {
	s.recomputeLocked()
	var readyNodes, unhealthyWorkloads, openIncidents, sev1Incidents, pendingReleases int32
	for _, n := range s.Nodes {
		if n.Health == cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY || n.Drained {
			readyNodes++
		}
	}
	for _, d := range s.Deployments {
		if d.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_CRASH_LOOP || d.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_DEGRADED {
			unhealthyWorkloads++
		}
	}
	for _, inc := range s.Incidents {
		if inc.State != cloudopsv1.IncidentState_INCIDENT_STATE_RESOLVED {
			openIncidents++
			if inc.Severity == cloudopsv1.Severity_SEVERITY_SEV1 {
				sev1Incidents++
			}
		}
	}
	for _, rel := range s.Releases {
		if rel.Phase == cloudopsv1.ReleasePhase_RELEASE_PHASE_PENDING_APPROVAL {
			pendingReleases++
		}
	}

	health := cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY
	if sev1Incidents > 0 || unhealthyWorkloads > 0 {
		health = cloudopsv1.HealthStatus_HEALTH_STATUS_CRITICAL
	} else if openIncidents > 0 || int(readyNodes) < len(s.Nodes) {
		health = cloudopsv1.HealthStatus_HEALTH_STATUS_DEGRADED
	}

	var slos []*cloudopsv1.SLOBudget
	if includeSLOs {
		keys := make([]string, 0, len(s.SLOs))
		for k := range s.SLOs {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			slos = append(slos, proto.Clone(s.SLOs[k]).(*cloudopsv1.SLOBudget))
		}
	}

	return &cloudopsv1.GetClusterOverviewResponse{
		Cluster:            s.ClusterName,
		Environment:        s.Environment,
		PlatformVersion:    s.PlatformVersion,
		Health:             health,
		TotalNodes:         int32(len(s.Nodes)),
		ReadyNodes:         readyNodes,
		TotalWorkloads:     int32(len(s.Deployments)),
		UnhealthyWorkloads: unhealthyWorkloads,
		OpenIncidents:      openIncidents,
		Sev1Incidents:      sev1Incidents,
		PendingReleases:    pendingReleases,
		SloBudgets:         slos,
		ObservedAt:         timestamppb.Now(),
	}
}

// EvaluateUpgradeReadinessLocked runs live preflight checks against current state.
func (s *ClusterStore) EvaluateUpgradeReadinessLocked(targetVersion string) (*cloudopsv1.EvaluateUpgradeReadinessResponse, error) {
	rel, ok := s.Releases[targetVersion]
	if !ok {
		return nil, fmt.Errorf("platform release %q not found", targetVersion)
	}

	var sev1IDs, crashLoopDeps, degradedNodes []string
	for _, inc := range s.Incidents {
		if inc.State != cloudopsv1.IncidentState_INCIDENT_STATE_RESOLVED && inc.Severity == cloudopsv1.Severity_SEVERITY_SEV1 {
			sev1IDs = append(sev1IDs, inc.Id)
		}
	}
	slices.Sort(sev1IDs)

	for k, d := range s.Deployments {
		if d.Phase == cloudopsv1.WorkloadPhase_WORKLOAD_PHASE_CRASH_LOOP {
			crashLoopDeps = append(crashLoopDeps, k)
		}
	}
	slices.Sort(crashLoopDeps)

	for name, n := range s.Nodes {
		if n.Health != cloudopsv1.HealthStatus_HEALTH_STATUS_HEALTHY && !n.Drained {
			degradedNodes = append(degradedNodes, name)
		}
	}
	slices.Sort(degradedNodes)

	checks := []*cloudopsv1.ReadinessCheckItem{
		{
			CheckName: "release_phase_pending",
			Passed:    rel.Phase == cloudopsv1.ReleasePhase_RELEASE_PHASE_PENDING_APPROVAL,
			Blocking:  true,
			Detail:    fmt.Sprintf("release %s current phase is %s", rel.Version, rel.Phase),
		},
		{
			CheckName: "zero_open_sev1_incidents",
			Passed:    len(sev1IDs) == 0,
			Blocking:  true,
			Detail:    checkListDetail("no open SEV1 incidents", "open SEV1 incidents", sev1IDs),
		},
		{
			CheckName: "zero_crashloop_workloads",
			Passed:    len(crashLoopDeps) == 0,
			Blocking:  true,
			Detail:    checkListDetail("no CrashLoopBackOff workloads", "workloads in CrashLoopBackOff", crashLoopDeps),
		},
		{
			CheckName: "all_degraded_nodes_drained_or_healthy",
			Passed:    len(degradedNodes) == 0,
			Blocking:  true,
			Detail:    checkListDetail("all nodes healthy or safely drained", "undrained degraded nodes", degradedNodes),
		},
	}

	var blockers []string
	for _, c := range checks {
		if c.Blocking && !c.Passed {
			blockers = append(blockers, fmt.Sprintf("%s: %s", c.CheckName, c.Detail))
		}
	}

	return &cloudopsv1.EvaluateUpgradeReadinessResponse{
		CurrentVersion: s.PlatformVersion,
		TargetVersion:  targetVersion,
		ReadyToApprove: len(blockers) == 0,
		Checks:         checks,
		Blockers:       blockers,
	}, nil
}

func checkListDetail(okMsg, failPrefix string, items []string) string {
	if len(items) == 0 {
		return okMsg
	}
	return fmt.Sprintf("%s: %s", failPrefix, strings.Join(items, ", "))
}
