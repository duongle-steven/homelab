# 6. Policy and security

## What this layer does

What a workload may be, and what watches it once it runs. Several layers, each holding on its own:

- **Pod Security Admission**, part of Kubernetes, enforces `baseline` on every namespace Argo CD manages, and holds
  even while Kyverno is down. A namespace whose pods need the node is `privileged`.
- **Kyverno** (`system/kyverno`) enforces the Pod Security Standards at `restricted`, plus two rules of this
  repository: every image pinned, every image from an allowed registry. It refuses a breaking pod at admission and
  fails closed. The same policies run on the renders before merge (the basic check `policy`), which is where the
  controllers are judged.
- **An exception** is a `PolicyException` beside its workload, in git, with a `homelab/reason` and a sync wave before
  it. Only Argo CD and an admin kubeconfig may create one.
- **Seccomp:** every pod gets the kubelet's `RuntimeDefault` profile unless it names another.
- **Our images are signed** where they are built, and verified at admission in production; the Trivy Operator scans
  every running image.
- **Falco** watches every node's system calls and alerts on what should not happen in a container.

It needs chapter 2's Argo CD (the only way an exception gets in) and judges everything the later chapters run.

## Where it lives

1. `system/kyverno/values.yaml`: `kyverno-policies` (the standard, Enforce, fail closed, pods only) and `registries`.
2. `system/kyverno/templates/images.yaml`: the two image rules, as Kyverno `ValidatingPolicy`s.
3. `system/kyverno/templates/exception-admission.yaml`: who may create a `PolicyException`.
4. An exception: `apps/excalidraw.yaml`'s `rawResources` (its image is nginx running as root).
5. `system/argocd/values.yaml`: the Pod Security label of each namespace, `baseline` from the shared
   `managedNamespaceMetadata` and `privileged` from the `templatePatch`.
6. `scripts/check-policy`: the basic check, running the policies on every render.

## See it run

```sh
just dev --tests 'policy'
```

The spec `Policy` (`test/e2e/policy_test.go`) shows the rest: Kyverno refusing a breaking pod, failing closed, the
policy reports with no repository workload failing, and who may create an exception. It creates pods and exceptions,
so it is named here rather than copied as a command.

Two parts of this layer are in groups beyond the core. Falco: `just dev --tests 'falco'` adds the groups `metrics`,
`observability` and `security` (about 6.6Gi of the sandbox's 8Gi). The supply chain (signing and verifying an image):
`just dev --tests 'supply-chain'` adds `ci` and `git` (about 3.2Gi).

## Check yourself

??? question "Why does Kyverno refuse from the first deploy, rather than audit first?"

    An audit nobody reads protects nothing, and the first deploys can be wiped: refusing from day one means no
    workload ever depends on breaking a rule. Pods only, so Argo CD's syncs survive a Kyverno outage. See
    [Kyverno enforcing at admission from the first deploy](../reference/decisions/kyverno-enforce.md).

??? question "Why does every pod get a seccomp profile by default?"

    A profile limits the system calls a compromised container can make; making it the default means a chart that
    forgets one is still covered. See [RuntimeDefault seccomp for every pod](../reference/decisions/seccomp-default.md).

??? question "Why are our images signed, when Kyverno already pins them?"

    A pinned tag says which image, not who built it: a signature proves it came from this repository's own build
    (GitHub Actions on `master`, or the in-cluster CI with OpenBao's key). See [Our images signed and verified at admission](../reference/decisions/signed-images.md).

??? question "Why does Falco only alert, and never block?"

    A blocking rule that misfires stops a healthy workload; responses come later, for a short list of near-certain
    rules, once production's numbers say which. See
    [Falco detects at runtime and alerts](../reference/decisions/runtime-detection-falco.md).

Without a cluster:

```sh
--8<-- "docs/tutorial/checks/6-policy-and-security/offline-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/6-policy-and-security/offline-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/6-policy-and-security/offline-3.sh"
```

On your sandbox:

```sh
--8<-- "docs/tutorial/checks/6-policy-and-security/sandbox-1.sh"
```

```sh
--8<-- "docs/tutorial/checks/6-policy-and-security/sandbox-2.sh"
```

```sh
--8<-- "docs/tutorial/checks/6-policy-and-security/sandbox-3.sh"
```

## Next

The next chapters (observability, storage and backups, CI and delivery) come with the tutorial's third part; until
then, the whole picture of this one is [Policy and security](../explanation/policy-and-security.md), and the steps
(an exception, a refused pod) are in [Policy](../how-to/operate/policy.md).
