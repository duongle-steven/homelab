# 0. Build your sandbox

## What this layer does

The sandbox is the whole homelab on one machine: a k3d cluster (one k3s server in a Docker container) with the same
Argo CD, mesh, secrets, identity and policy as production. Every later chapter looks at a part of it, so this chapter
only builds it and makes sure it answers.

`just dev` builds it in four steps, each a Terragrunt unit in `infra/sandbox/`:

1. `cluster`: the k3d cluster, its pull-through image caches and a localhost proxy for your browser;
2. `openbao`: OpenBao's unseal key;
3. `secrets`: what OpenTofu itself makes (here only the WireGuard key);
4. `argocd`: Argo CD and its cluster Secret; from there Argo CD syncs everything else from git.

It then runs the specs you asked for. A sandbox builds only what those specs need: the core (Argo CD, Istio,
cert-manager, OpenBao, External Secrets, Kanidm, Kyverno and a sample app) plus the groups the specs name. Each chapter's
"See it run" builds the core only, unless it says which group it adds.

## Where it lives

Open these in order:

1. `infra/sandbox/cluster/config.json`: the sandbox's settings (domain, addresses, the repository Argo CD syncs).
   Every environment has one; nothing else in the repository names an address or a domain.
2. `infra/sandbox/`: the four units, and `infra/_modules/k3d/k3d.yaml`, the cluster itself.
3. `justfile`: the recipe `dev`, which runs the units and then `just test e2e`.
4. `test/scopes.yaml`: the core (`core:`) and the groups (`deployGroups:`) a run may deploy.

## See it run

First check your machine against [Requirements](../how-to/install/requirements.md): x86_64 Linux with Docker (WSL 2
included), Nix, 8 GiB of memory for Docker and 30 GiB of disk. From a fork, set `seed_repository` first
([Development sandbox](../how-to/install/sandbox.md#from-a-fork)).

```sh
nix develop                 # or let direnv load the dev shell
just dev --tests 'smoke'    # about 25 minutes the first time, a minute or two after
export KUBECONFIG=$PWD/infra/sandbox/kubeconfig.yaml
```

A plain `just dev` tests what your branch changed, so on an unchanged `master` it builds nothing: name the specs with
`--tests`. When you are done for the day, `just dev-stop` stops the sandbox until the next `just dev`.

## Check yourself

??? question "Why a k3d sandbox, and not only VMs like the testbed?"

    It is the one environment everyone can run: a laptop, a workstation, a CI runner. The testbed's VMs need libvirt
    and a lot more memory, and prove what needs several nodes. See
    [Three environments](../reference/decisions/three-environments.md).

??? question "Why does the sandbox's domain live in a JSON file and not in the charts?"

    So the same charts deploy anywhere: Argo CD passes `config.json`'s values to every chart as `global.*`, and a
    check fails any chart that writes an address or a domain itself. See
    [Settings in config.json](../reference/decisions/settings-in-config-json.md).

??? question "Why does OpenTofu build a local cluster at all?"

    The sandbox and production share the same bootstrap (Argo CD, its cluster Secret, OpenBao's key), so the sandbox
    proves the path production takes. See [OpenTofu and Terragrunt](../reference/decisions/opentofu-and-terragrunt.md).

Without a cluster, from the repository root:

```sh
--8<-- "docs/tutorial/checks/0-build-your-sandbox/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/0-build-your-sandbox/offline-2.sh"
```

On your sandbox:

```sh
--8<-- "docs/tutorial/checks/0-build-your-sandbox/sandbox-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/0-build-your-sandbox/sandbox-2.sh"
```

Each `# expect:` line is what the output contains when all is well; a test runs these same files, so they stay true.

## Next

[1. The toolbox](1-the-toolbox.md): the commands every later chapter uses. The sandbox's addresses and sign-ins:
[Development sandbox](../how-to/install/sandbox.md#explore).
