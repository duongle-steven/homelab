# Tutorial part 3 (chapters 7–9) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tutorial chapters 7 Observability, 8 Storage and backups, 9 CI and delivery.

**Architecture:** Part 1's machinery, as part 2 used it. These chapters need groups beyond the core (the spec: only
chapters 1 to 6 share the core), so the core-only test covers chapters 0–6 and a new test requires a later chapter's
page to name every group its filter deploys. Branch on part 2 (`docs/tutorial-part-2`, #254); rebased on `master` once
it merges.

**Tech Stack:** mkdocs-material, pymdownx.snippets, Go (testify, Ginkgo), bash snippets.

**Spec:** `docs/superpowers/specs/2026-12-16-docs-design.md` (section 3 "Tutorial")

## Global Constraints

- Part 2's constraints (the five parts, `??? question` to records, read-only sandbox snippets, no real domain, no
  household choice, no open weakness).
- A chapter's filter must not select an `alone` spec: the Tutorial spec runs in the parallel main run.
- "See it run" names every group the filter deploys and the memory `lab test scope --groups --memory` prints.
- What disturbs the sandbox (a restore, a power cut) is named by its `alone` spec, never copied.

## Review Focus

1. A sandbox snippet reading what its chapter's groups do not deploy.
2. A filter that selects an `alone` spec (BackupRestore, NodePowerCut, Rotation, NodeRestart).
3. A memory figure or group list that `lab test scope --groups --memory` contradicts.
4. A snippet whose result depends on timing (a backup that has not run yet on a fresh sandbox): retried 10 minutes, so it must become true within that.
5. A new label (`storage`) missing from `labels:`, `full`, TestRepositoryMap's full filter or TestE2EKeepsSelection.

---

### Task 1: The tests for chapters beyond the core

**Files:** `test/offline/tutorial_test.go`.

- [ ] Rows `"7-observability": "monitoring || logs"`, `"8-storage-and-backups": "storage"`, `"9-ci-and-delivery": "ci"`.
- [ ] `TestTutorialChaptersCoreOnly` checks chapters whose number is 6 or less; `TestTutorialChaptersNameTheirGroups`
  (new) runs `lab test scope --groups --tests <filter>` for the others and requires each printed group in the page as
  `` `<group>` ``.
- [ ] Label `storage`: in `test/scopes.yaml`'s `labels:`, `full`, the backup group's `labels`, and
  `cli/internal/scope/repository_test.go`'s full filter; no spec yet but `TutorialStorage`.
- [ ] Run → RED on the three missing pages.

### Task 2: Chapter 7, Observability

Filter `monitoring || logs` (groups `metrics`, `observability`, about 6.3Gi); spec `TutorialObservability`, labels
`sandbox, tutorial, monitoring, logs`. Traces (`traces`) adds `ci`, `git`, `backstage`: named with its cost.
Snippets: offline a PrometheusRule's alert from `system/monitoring-system`, Loki's retention in `system/loki`, an alert
in `docs/reference/generated/alerts.md`; sandbox the Prometheus and Alertmanager pods, Loki's pod, Grafana's data
sources' ConfigMaps or Grafana's pod. Questions link `logs-and-traces`, `audit-logs-in-loki`, `kiali-read-only`.

### Task 3: Chapter 8, Storage and backups

Filter `storage` (group `backup` and its needs `git`, `ntfy`, measured); spec `TutorialStorage`, labels
`sandbox, tutorial, storage`. Snippets: offline every PVC's `homelab/backup` (`scripts/check-backup-groups`), a
Velero schedule in `system/velero`; sandbox the StorageClass (csi-hostpath default), the VolumeSnapshotClass, Velero's
schedules, the PVCs with `-L homelab/backup`. `BackupRestore` and `NodePowerCut` named as `alone` specs. Questions
link `velero-volume-backups`, `locked-backup-mirror`, `rook-ceph`, `power-without-ups`.

### Task 4: Chapter 9, CI and delivery

Filter `ci` (groups `ci`, `git`, `backstage`, measured); spec `TutorialCI`, labels `sandbox, tutorial, ci`.
Delivery (`delivery`) and the blog (`blog`) named with their groups and memory. Snippets: offline the golden path's
`WorkflowTemplate` `pipeline` in `platform/ci`, `.ci.yaml`'s keys, the signing role; sandbox the EventSource and
Sensor, the WorkflowTemplate, zot's pod. Questions link `argo-workflows-ci`, `signed-images`, `kargo-and-rollouts`,
`ci-on-github-actions`.

### Task 5: Proof and record

- [ ] `just dev --tests 'tutorial'` (now with the groups of chapters 7–9: check `--groups --memory` first; split the
  run if it passes 8Gi) → every `Tutorial*` spec passes; `just dev-stop`.
- [ ] `scripts/ci-check all` → exit 0; CLAUDE.md's line: chapters 0–9. Commit.
