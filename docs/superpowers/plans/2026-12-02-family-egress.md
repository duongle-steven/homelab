# The nodes' egress to the family network Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every production node drops packets to the family network (`192.168.1.0/24`), from its own processes and from the pods it forwards.

**Architecture:** `config.json`'s `network.blocked_egress` (a CIDR list) reaches the node flake as the `network` special argument; `profiles/k3s-server.nix` adds a `raw`-table chain `homelab-egress`, jumped to first from `OUTPUT` and `PREROUTING`, holding one DROP per CIDR. An e2e spec proves it on production.

**Tech Stack:** NixOS firewall (`networking.firewall.extraCommands`, iptables), Go offline tests (`nix eval`), Ginkgo e2e.

**Spec:** `docs/superpowers/specs/2026-12-02-family-egress-design.md`

## Global Constraints

- The CIDRs live only in `infra/<env>/cluster/config.json` (`network.blocked_egress`); no address in the Nix files.
- Production: `["192.168.1.0/24"]`. Testbed and sandbox: no key (no rule).
- `raw` table, chain `homelab-egress`, DROP; a reload never duplicates rules (flush the chain, add each jump only if `-C` misses it).
- Stage files by name; commits end with the session's attribution lines.

## Review Focus

- A firewall reload (`systemctl reload firewall`, a `nixos-rebuild switch`) must leave exactly one jump from `OUTPUT` and from `PREROUTING`: the offline test asserts the `-C … || -I` form, Task 1.
- No `blocked_egress` key at all (the testbed): the evaluation must not fail and no `homelab-egress` text appears: Task 1's defaults test.
- An empty list: same as absent (`lib.optionals (cidrs != [])`): Task 1 asserts it through the defaults fixture's variant.
- The jump must come before anything kube-proxy or k3s adds to `raw` (`-I … 1`, not `-A`): Task 1 asserts `-I`.
- The e2e control: if the workstation cannot reach the modem either, the spec must fail as "no control", not pass: Task 2.

---

### Task 1: The rule on the nodes

**Files:**
- Modify: `infra/_modules/metal/flake/profiles/k3s-server.nix` (args gain `network`; `networking.firewall.extraCommands` gains the rules)
- Modify: `infra/production/cluster/config.json` (`network.blocked_egress`)
- Test: `test/offline/metal_test.go`

**Interfaces:**
- Produces: config key `network.blocked_egress` (list of CIDR strings); iptables chain `raw/homelab-egress`. Task 2 reads both.

- [ ] **Step 1: Failing tests.** In `metalEval`'s fixture `cluster` add `"blocked_egress": ["10.9.0.0/24", "10.8.0.0/16"]` under `network`. New `TestMetalFamilyEgress`: for every node, `n.Firewall.Extra` contains, in this order:
  - `iptables -t raw -N homelab-egress 2>/dev/null || true`
  - `iptables -t raw -F homelab-egress`
  - `iptables -t raw -C OUTPUT -j homelab-egress 2>/dev/null || iptables -t raw -I OUTPUT 1 -j homelab-egress`
  - the same for `PREROUTING`
  - `iptables -t raw -A homelab-egress -d 10.9.0.0/24 -j DROP` and the same for `10.8.0.0/16`

  `TestMetalDefaults`: extend its `--apply` with `extra = c.networking.firewall.extraCommands;` and assert it does not contain `homelab-egress`. Run it twice: once with its fixture as it is (no key) and once with `"blocked_egress": []` under `network`.
  `TestProductionConfig`: `Network.BlockedEgress` (`json:"blocked_egress"`) equals `[]string{"192.168.1.0/24"}`.
- [ ] **Step 2: Run, watch them fail.** `direnv exec . go -C test test ./offline -run 'TestMetalFamilyEgress|TestMetalDefaults|TestProductionConfig'`. Expected: FAIL. The rules and the production key are missing.
- [ ] **Step 3: Implement.**
  - `k3s-server.nix` takes `network`. Let `blocked = network.blocked_egress or [ ]`.
  - Append `lib.optionals (blocked != [ ])` with the four setup lines, then one DROP per CIDR (`map`).
  - Comment, in the file's voice: G5's family network, `raw` before every chain kube-proxy, flannel and the network policy controller add, DROP since `raw` cannot reject, the spec's path.
  - Add `"blocked_egress": ["192.168.1.0/24"]` to production's `network`.
- [ ] **Step 4: Run, watch them pass** (same command). Expected: PASS. Then run `TestMetalClusterPortsFromNodes`: its accept-source check must still pass, since DROP lines are not accepts.
- [ ] **Step 5: Commit** `feat(metal): the nodes drop packets to the family network`.

### Task 2: The proof and the docs

**Files:**
- Create: `test/e2e/node_egress_test.go`
- Modify: `test/scopes.yaml` (only if a new label needs a group; reuse the labels `production`, `proof` as `NodePorts` does, no new label expected)
- Modify: `docs/reference/architecture/networking.md`, `docs/superpowers/specs/2026-11-14-threat-model-design.md` (G5), `CLAUDE.md` (12b-3a line: mark this step done with the spec path), `docs/installation/production/deployment.md` (the network section, if it lists what nodes reach)

**Interfaces:**
- Consumes: `network.blocked_egress` and chain `homelab-egress` from Task 1; helpers `metalHosts()`, `testbedSSH(ctx, ip, cmd)`, `kube.CreateNamespace`, `kube.Apply`, `kube.Kubectl` (see `test/e2e/node_ports_test.go`).
- Produces: Ginkgo spec `NodeEgressFamily`, `Label("production", "proof")`, `Ordered`, `ContinueOnFailure`.

- [ ] **Step 1: The spec.**
  - Read production's `config.json` (the e2e suite's environment config reader if one exists, else `os.ReadFile` from `repo.Root()`). Probe address: the first CIDR's network address + 1 (`192.168.1.1`, the modem). Skip the spec when the list is empty.
  - **It "is reachable from the workstation" (the control):** a TCP dial from the test process to the probe on 80 or 443 (either succeeds), 5 s timeout. Fail with "no control: the workstation cannot reach <probe> either" when both fail.
  - **It "is dropped from every node":** over SSH, `curl -s --connect-timeout 5 -o /dev/null http://<probe>/` must fail (non-zero exit). `iptables -t raw -S homelab-egress` must list `-A homelab-egress -d <cidr> -j DROP`. `iptables -t raw -S OUTPUT` and `-S PREROUTING` must contain `-j homelab-egress` exactly once each.
  - **It "still reaches the internet from every node":** `curl -sI --max-time 10 https://cloudflare.com` succeeds.
  - **It "is dropped from a pod":** namespace `node-egress-test` (not managed by Argo CD, so no egress policy). One restricted curl pod per node (`nodeName`, the same pod as in `NodePorts`). `kubectl exec … curl --connect-timeout 5 http://<probe>/` must fail. `kubectl exec … curl -sI --max-time 10 https://cloudflare.com` must succeed, which proves the pod has egress at all. `DeferCleanup` deletes the namespace.
- [ ] **Step 2: Compile and list it.** `direnv exec . go -C test vet ./e2e`. Then `just test e2e --env production --labels proof --dry-run`, or the suite's `--focus NodeEgressFamily` with Ginkgo's `--dry-run`. Expected: it compiles and the spec is listed. It runs on the hardware only at 12b-3b's deploy, so no run now; record that in the PR.
- [ ] **Step 3: Docs.**
  - `networking.md`: one paragraph. The nodes drop everything to `network.blocked_egress`, and why `raw`.
  - Threat model G5: what this closes (a compromised pod or unprivileged process on a node) and what it does not (root on a node, other Archer devices).
  - `CLAUDE.md`: the 12b-3a item gets its spec path and "(done)" wording like its neighbours.
  - Remove nothing from `deferred-minors.md` unless a line names this.
- [ ] **Step 4: Basic checks.** `direnv exec . scripts/ci-check all`. Expected: exit 0. A sandbox run is not needed: `test/scopes.yaml` skips `infra/_modules/metal` for the sandbox. Check with `go -C cli run ./cmd/lab test scope --base origin/dev`, which should say there is nothing to test.
- [ ] **Step 5: Commit** `test(e2e): NodeEgressFamily, and the docs`.
