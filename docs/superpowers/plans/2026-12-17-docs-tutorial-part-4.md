# Tutorial part 4 (chapters 10–11) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The tutorial's last chapters: 10 The apps, 11 From sandbox to real nodes.

**Architecture:** Part 1's machinery. Chapter 10 is a chapter beyond the core (filter `glance || actual-budget`, groups
`actualbudget`, `glance`). Chapter 11 is a read-through (the spec): no sandbox snippets, no spec, no scope group; its
row in `tutorialChapters` is the empty filter, which the tests read as "offline only". Branch on part 3
(`docs/tutorial-part-3`, #255); rebased on `master` once it merges.

**Tech Stack:** mkdocs-material, pymdownx.snippets, Go (testify, Ginkgo), bash snippets.

**Spec:** `docs/superpowers/specs/2026-12-16-docs-design.md` (section 3 "Tutorial": chapter 11 by roles and features)

## Global Constraints

- Parts 2 and 3's constraints.
- The public repository is a catalog: chapter 10 never says which apps a household runs.
- Chapter 11 is written by roles (sandbox required; testbed or staging optional; production on hardware) and features
  (public path, remote access, off-site backups, alerts outside), each "required today; step 16 makes it optional"
  where the code requires it.

## Review Focus

1. A read-through chapter that still asks the reader to run `just dev` or a cluster command.
2. A feature called optional that the code requires today (Cloudflare, Tailscale, R2, B2 in `just infra deploy production`).
3. Chapter 10 naming which apps run in a real home, or a real host name.
4. The empty filter slipping past a test meant for a filter (scope group, spec, core-only, named groups).
5. An offline snippet reading production's state or secrets (only files in git).

---

### Task 1: Tests for a read-through chapter
`test/offline/tutorial_test.go`: rows `"10-the-apps": "glance || actual-budget"`, `"11-from-sandbox-to-real-nodes": ""`.
A chapter with the empty filter: no `just dev --tests`, no `checks/<chapter>/sandbox-*.sh`, no scope group; the other
tests skip it. RED on the two missing pages.

### Task 2: Chapter 10, The apps
Spec `TutorialApps` (`sandbox, tutorial, glance, actual-budget`), scope group. Offline: an app file's rendered kinds
(`apps/actualbudget.yaml`: `KanidmOAuth2Client`, `HTTPRoute`, its claim's `homelab/backup`), `lab catalog check`, the
justfile's optional apps. Sandbox: Actual Budget's client and route, Glance's pod. Questions link
`apps-as-app-template-values`, `kanidm-oidc` (access groups), `backstage-portal` (the catalog). Name `--apps`.

### Task 3: Chapter 11, From sandbox to real nodes
Offline only: `infra/production/cluster/config.json`'s keys, `ls infra/production` (the units), `scripts/env-values prod
root`, `release_proof`. Roles and features as the spec says. Questions link `three-environments`, `nixos-base-os`,
`nixie-install`, `k3s-servers-and-kube-vip`, `public-path-through-cloudflare`, `tailnet-for-remote-access`,
`releases-by-tag`.

### Task 4: Proof and record
`just dev --tests 'tutorial && (glance || actual-budget)'`, `just dev-stop`; `scripts/ci-check all`; CLAUDE.md: the
tutorial done (chapters 0–11).
