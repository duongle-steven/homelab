# Commands, not builds (docs/how-to/operate/sandbox-tests.md, docs/how-to/install/testbed.md): `just` lists them. Options
# are exported parameters ($name), so a regex or a reason reaches the shell as typed
set shell := ["bash", "-euo", "pipefail", "-c"]

mod infra
mod cli
mod test

just := just_executable()
lab := env("HOMELAB_LAB", "go -C cli run ./cmd/lab")
terragrunt := env("HOMELAB_TERRAGRUNT", "terragrunt")
terragrunt_apply := terragrunt + " run --all apply --non-interactive -- -auto-approve"
testbed_kubeconfig := justfile_directory() / "infra/testbed/kubeconfig.yaml"
# The power specs' labels, on a healthy testbed, one run each since each takes the whole cluster down
# (docs/how-to/operate/power.md): --tests runs others (cut-postgres). They do not count towards the mark
power_tests := "cut-every-node shutdown-startup node-not-returning vip-moves"

[private]
default:
    @{{ just }} --list

# The sandbox: the specs the branch's changes can affect (test/scopes.yaml), --full for all, --tests '<label filter>'
# for some. The sandbox syncs GitHub branch sandbox (system/argocd/values-dev.yaml): test the commit you are on;
# --revision <sha> syncs that commit instead and pushes nothing (GitHub Actions). Alone specs (label alone: NodeRestart
# restarts the node) run after the others, each in its own Ginkgo run (lab test scope --alone --each). The image caches
# are filled before a build and, after the specs, with what the node pulled without them (scripts/warm-image-cache);
# lab's image for the scheduled rotation is built from the checkout (scripts/build-lab-image)
[arg("apps", long)]
[arg("base", long)]
[arg("full", long, value="1")]
[arg("revision", long)]
[arg("tests", long)]
[doc("The sandbox's tests for this branch (--full, --tests, --apps, --revision, --base)")]
dev $full="" $tests="" $apps="" $revision="" $base="origin/master": sandbox-checkout (sandbox-clean revision)
    #!/usr/bin/env bash
    set -euo pipefail
    scripts/testbed-guard dev
    # The host first: what to fix, before a build fails late (docs/how-to/install/requirements.md)
    scripts/sandbox-preflight
    # A sandbox stopped for the testbed runs stale when started again hours later (timing-sensitive specs fail on it):
    # rebuild it instead
    if scripts/sandbox-stopped; then
        echo "just dev: the sandbox is stopped (the testbed ran?): rebuilding it from scratch" >&2
        {{ just }} dev-clean
    fi
    export KUBECONFIG="$PWD/infra/sandbox/kubeconfig.yaml" KUBE_CONFIG_PATH="$PWD/infra/sandbox/kubeconfig.yaml"
    if [ -n "$tests" ]; then sel=(--tests "$tests")
    elif [ -n "$full" ]; then sel=(--full)
    else git fetch -q origin master || echo "just dev: git fetch failed, comparing with the local $base" >&2; sel=(--base "$base"); fi
    main=$({{ lab }} test scope "${sel[@]}")
    alone=$({{ lab }} test scope "${sel[@]}" --alone --each)
    if [ -z "$main$alone" ]; then echo "just dev: nothing to test in the sandbox (no change outside test/scopes.yaml's skip)"; exit 0; fi
    echo "just dev: main run '$main', then alone '$(printf '%s' "$alone" | tr '\n' ' ')'"
    # The deploy groups (test/scopes.yaml deployGroups): those the selected specs and the branch's changes need, plus
    # --apps (group names, comma-separated, or all), each with what it needs; the others are removed. Groups whose
    # memory passes the sandbox's (test/scopes.yaml memory) get a warning proposing smaller runs
    every=$({{ lab }} test scope --full --groups | tr '\n' ' ')
    if [ "$apps" = all ]; then groups="$every"
    else groups=$({{ lab }} test scope "${sel[@]}" --groups --memory ${apps:+--add "$apps"} | tr '\n' ' '); fi
    echo "just dev: groups '$groups'"
    # A running sandbox gets the commit's CRDs before Argo CD can see the commit (infra/_modules/argocd/apply-crds.sh)
    if kubectl --request-timeout=10s get namespace argocd >/dev/null 2>&1; then infra/_modules/argocd/apply-crds.sh "$PWD" dev; fi
    # A group left out goes before the new ones deploy, so the two sets never share the node's memory: its label leaves
    # the cluster Secret (Argo CD deletes its Applications), then its namespaces (a component's or an app's name) go,
    # with the finalizers their own controllers can no longer remove
    left=$(for g in $every; do
        case " $groups " in *" $g "*) continue ;; esac
        yq ".deployGroups.$g.components[]" test/scopes.yaml | sed 's|.*/||; s|\.yaml$||'
    done)
    # A fresh build has no cluster yet: kubectl without its kubeconfig would dial localhost:8080, which WSL's mirrored
    # network leaves to time out (minutes per namespace) instead of refusing
    if [ -f "$KUBECONFIG" ]; then scripts/sandbox-drop-groups "$groups" $left; fi
    if [ -z "$revision" ]; then {{ just }} sandbox-push; fi
    HOMELAB_SANDBOX_GROUPS="$groups" scripts/warm-image-cache
    (cd infra/sandbox && HOMELAB_SANDBOX_REVISION="$([ -z "$revision" ] || git rev-parse HEAD)" HOMELAB_SANDBOX_GROUPS="$groups" {{ terragrunt_apply }})
    # The bootstrap writes the labels only when its inputs change: a run that failed after sandbox-drop-groups left its
    # state with labels the Secret no longer has, so the chosen groups' labels are written here too
    [ -z "$groups" ] || kubectl -n argocd label --overwrite secret in-cluster $(printf 'homelab/group-%s=true ' $groups) >/dev/null
    # The images only their groups run: lab's for the scheduled rotation and Renovate's watch, Backstage's
    case " $groups " in *" backup "*|*" renovate "*) scripts/build-lab-image ;; esac
    case " $groups " in *" backstage "*) scripts/build-backstage-image ;; esac
    export HOMELAB_SANDBOX_GROUPS="$groups"
    status=0
    if [ -n "$main" ]; then {{ just }} sandbox-refresh && {{ just }} test e2e --env sandbox --labels "$main" --procs "${HOMELAB_E2E_PROCS:-1}" || status=$?; fi
    if [ "$status" = 0 ] && [ -n "$alone" ]; then
        refresh=$([ -n "$main" ] || echo 1)
        while IFS= read -r f; do
            [ -n "$f" ] || continue
            if [ -n "$refresh" ]; then {{ just }} sandbox-refresh; refresh=; fi
            {{ just }} test e2e --env sandbox --labels "$f" </dev/null || status=1
        done <<<"$alone"
    fi
    scripts/warm-image-cache --node || true
    exit "$status"

# From scratch, the whole suite: before a dev → master PR and a release (--tests runs those instead)
[arg("apps", long)]
[arg("tests", long)]
[doc("Rebuild the sandbox from scratch and run the whole suite")]
dev-fresh $apps="" $tests="":
    {{ just }} dev-clean
    {{ just }} dev --full ${apps:+--apps "$apps"} ${tests:+--tests "$tests"}

# Stopped, the sandbox stays stopped across WSL restarts (Docker would start it again otherwise); the next just dev
# rebuilds it from scratch (scripts/sandbox-stopped)
[doc("Stop the sandbox until the next just dev")]
dev-stop: sandbox-checkout
    k3d cluster stop homelab-dev
    docker stop homelab-dev-proxy >/dev/null 2>&1 || true

[doc("Remove the sandbox")]
dev-clean: sandbox-checkout
    cd infra/sandbox && {{ terragrunt }} run --all destroy --non-interactive -- -auto-approve

# kubescape on the running sandbox, against .cluster-scan-accepted.yaml, by hand (docs/how-to/operate/cluster-scan.md)
[doc("kubescape on the running sandbox")]
dev-scan: sandbox-checkout
    scripts/testbed-guard dev
    {{ just }} test e2e --env sandbox --labels scan --verbose

# The sandbox's OpenTofu state is .state/ in this checkout (git-ignored): a git worktree has none, and running the
# sandbox from it would put a new OpenBao key over the running cluster's
[private]
sandbox-checkout:
    #!/usr/bin/env bash
    set -euo pipefail
    common=$(git rev-parse --path-format=absolute --git-common-dir)
    if [ "$(git rev-parse --path-format=absolute --git-dir)" != "$common" ]; then
        echo "just: run the sandbox from the main checkout ($(dirname "$common")), not a git worktree" >&2
        exit 1
    fi

# just dev tests the checkout (the tests and their scope come from it): the commit at HEAD, which --revision must name
[private]
sandbox-clean $revision="":
    #!/usr/bin/env bash
    set -euo pipefail
    if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
        echo "commit your changes first: just dev tests the commit at HEAD"
        git status --short --untracked-files=no; exit 1
    fi
    if [ -n "$revision" ] && [ "$(git rev-parse --verify -q "$revision^{commit}")" != "$(git rev-parse HEAD)" ]; then
        echo "just dev: --revision $revision is not HEAD: check that commit out (the tests and their scope come from the checkout)"
        exit 1
    fi

[private]
sandbox-push: sandbox-clean
    git push --force origin HEAD:sandbox

# An existing sandbox picks up the new commit now instead of at the next poll; on a fresh one there is nothing yet
[private]
sandbox-refresh:
    -@kubectl --kubeconfig infra/sandbox/kubeconfig.yaml -n argocd annotate applicationsets --all argocd.argoproj.io/application-set-refresh=true --overwrite >/dev/null 2>&1
    -@kubectl --kubeconfig infra/sandbox/kubeconfig.yaml -n argocd annotate applications --all argocd.argoproj.io/refresh=normal --overwrite >/dev/null 2>&1

# Testbed: three NixOS VMs in WSL (infra/testbed, docs/how-to/install/testbed.md), never beside the sandbox: what needs
# several nodes. The commit at HEAD goes to GitHub branch testbed, which its Argo CD syncs; infra/testbed installs the
# VMs nixie has not (PXE), enrolls them, upgrades the others in place and bootstraps Argo CD; then the tests. Main
# checkout only: its state is .state/testbed. The commit it started from is the one it marks: it refuses another (a git
# pull during the run)
[doc("Build or update the testbed's VMs and run its tests (the mark)")]
testbed: sandbox-checkout sandbox-clean
    #!/usr/bin/env bash
    set -euo pipefail
    proof_commit=$(git rev-parse HEAD)
    scripts/testbed-guard testbed
    scripts/ssh-key-loaded testbed
    gh auth status >/dev/null || { echo "just testbed: gh is not logged in, so the mark could not be written" >&2; exit 1; }
    # A running testbed gets the commit's CRDs before its Argo CD can see the commit (infra/_modules/argocd/apply-crds.sh)
    if kubectl --kubeconfig {{ testbed_kubeconfig }} --request-timeout=10s get namespace argocd >/dev/null 2>&1; then
        KUBECONFIG={{ testbed_kubeconfig }} infra/_modules/argocd/apply-crds.sh "$PWD" testbed
    fi
    git push --force origin "$proof_commit:refs/heads/testbed"
    (cd infra/testbed && {{ terragrunt_apply }})
    kubectl --kubeconfig {{ testbed_kubeconfig }} -n argocd annotate applicationsets --all argocd.argoproj.io/application-set-refresh=true --overwrite >/dev/null 2>&1 || true
    kubectl --kubeconfig {{ testbed_kubeconfig }} -n argocd annotate applications --all argocd.argoproj.io/refresh=normal --overwrite >/dev/null 2>&1 || true
    {{ just }} test e2e --env testbed --labels proof
    test "$(git rev-parse HEAD)" = "$proof_commit" || { echo "just testbed: HEAD moved from $proof_commit during the run: no mark" >&2; exit 1; }
    scripts/mark-proof testbed "$proof_commit"

# Reinstalls the VMs from empty disks (nixie), then the tests
[doc("Reinstall the testbed's VMs from empty disks, then its tests")]
testbed-fresh: sandbox-checkout sandbox-clean
    scripts/testbed-guard testbed
    {{ just }} testbed-clean
    {{ just }} testbed

# Removes the VMs, their disks and network, nixie's install record and their host keys. argocd holds only what is in
# the cluster, which goes with the disks: its state is dropped, since destroying it asks a cluster that may not answer
[doc("Remove the testbed's VMs, disks and records")]
testbed-clean: sandbox-checkout
    rm -rf .state/testbed/argocd
    cd infra/testbed/metal && {{ terragrunt }} destroy --non-interactive -- -auto-approve
    cd infra/testbed/vms && {{ terragrunt }} destroy --non-interactive -- -auto-approve
    rm -f .state/testbed/metal/nixie-hosts.json
    for ip in $(jq -r '.[].ip' infra/testbed/metal/hosts.json); do ssh-keygen -R "$ip" >/dev/null 2>&1 || true; done

[arg("tests", long)]
[doc("The power specs on the testbed, one run each (--tests: labels, space-separated)")]
testbed-power $tests="": sandbox-checkout
    #!/usr/bin/env bash
    set -euo pipefail
    scripts/testbed-guard testbed
    for t in ${tests:-{{ power_tests }}}; do
        {{ just }} test e2e --env testbed --labels "$t" --verbose
    done

# kube-bench on every node, against .cluster-scan-accepted.yaml, by hand (docs/how-to/operate/cluster-scan.md): not part
# of the mark
[doc("kube-bench on the testbed's nodes")]
testbed-scan: sandbox-checkout
    scripts/testbed-guard testbed
    {{ just }} test e2e --env testbed --labels scan --verbose

# Shuts the VMs down (they keep their disks: just testbed starts them again), to run the sandbox
[doc("Shut the testbed's VMs down")]
testbed-stop:
    for name in $(jq -r 'keys[]' infra/testbed/metal/hosts.json); do virsh -c qemu:///system shutdown "$name" || true; done

[doc("Serve the documentation locally")]
docs:
    mkdocs serve

# Cuts a release candidate from master's HEAD on GitHub (workflow release, the release App's token): sandbox-rc proves
# it with the whole suite and promotes it to vX.Y.Z (docs/how-to/operate/releases.md). --dry-run prints the version,
# the candidate and the notes locally, tagging nothing.
[arg("dry_run", long="dry-run", value="1")]
[doc("Cut a release candidate on GitHub (--dry-run: print its plan)")]
release $dry_run="":
    #!/usr/bin/env bash
    set -euo pipefail
    if [ -n "$dry_run" ]; then exec {{ lab }} release plan; fi
    since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    gh workflow run release.yaml --ref master
    run=""
    for _ in $(seq 60); do
        run=$(gh run list --workflow release.yaml --event workflow_dispatch --limit 1 --json databaseId,createdAt \
            --jq ".[] | select(.createdAt >= \"$since\") | .databaseId")
        [ -n "$run" ] && break
        sleep 2
    done
    if [ -z "$run" ]; then echo "the release run did not start within two minutes: gh run list --workflow release.yaml" >&2; exit 1; fi
    gh run watch "$run" --exit-status
    # gh release list has no url field: read the newest tag, then view it.
    tag=$(gh release list --limit 1 --json tagName --jq '.[0].tagName')
    gh release view "$tag" --json tagName,url --jq '"Candidate \(.tagName): \(.url) (sandbox-rc proves it: gh run list --workflow sandbox-rc.yaml)"'
