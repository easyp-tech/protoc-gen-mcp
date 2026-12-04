# CloudOps SRE Operational Playbook

Standard operating procedures for `prod-eu-central-1` managed by the CloudOps Fleet Control Plane MCP server.

## 1. Severity Classification

| Severity | Customer Impact | Response SLA | Upgrade Gate |
|---|---|---|---|
| **SEV1** | Revenue-impacting outage or >5% error rate on checkout/payments | Immediate (<5 min) | Blocks platform upgrades |
| **SEV2** | Single-node degradation, DiskPressure, or elevated tail latency | <15 min | Warns on platform upgrades |
| **SEV3** | Non-urgent capacity warning or single-pod restart | Next business day | Allowed |

## 2. CrashLoopBackOff Triage Checklist

1. Call `cloudops_diag_ListUnhealthyWorkloads` to identify affected namespaces and container restart counts.
2. Inspect recent container output via `cloudops_diag_GetWorkloadLogs` or read `cloudops://logs/{namespace}/{workload}`.
3. Compare current image against healthy revisions via `cloudops_workloads_GetRolloutHistory`.
4. If the crash started immediately after an image rollout, execute `cloudops_workloads_RollbackDeployment` (requires `cloudops:workloads:write`).
5. Record the mitigation in the active incident via `cloudops_incidents_AddIncidentNote` and close with `cloudops_incidents_ResolveIncident` once error budgets stabilize.

## 3. Node DiskPressure & Drain Procedure

1. Inspect node conditions and allocatable capacity via `cloudops_nodes_GetNode` or `cloudops://nodes/{name}`.
2. Cordon the node (`cloudops_nodes_CordonNode`) to prevent new workload placement.
3. Drain safely respecting PodDisruptionBudgets (`cloudops_nodes_DrainNode` with `ignore_daemonsets: true`).
4. If hardware or root volume errors persist, schedule replacement (`cloudops_nodes_ReplaceNode`) or scale the backing pool (`cloudops_nodes_ScaleNodePool`).

## 4. Platform Upgrade Readiness Gate

Before calling `cloudops_releases_ApprovePlatformRelease` (requires `cloudops:releases:approve`):
- Run `cloudops_releases_EvaluateUpgradeReadiness` for the target version.
- Confirm zero open **SEV1** incidents, zero `CrashLoopBackOff` workloads in critical namespaces (`checkout`, `payments`), and healthy quorum across all node pools.
- Confirm guardrail policies via `cloudops://policies/guardrails` and verify an active or upcoming maintenance window if operating outside standard rollout hours.
