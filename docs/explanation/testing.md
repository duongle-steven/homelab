# Testing

What proves a change before it reaches production, and where each proof runs. The steps are in
[Sandbox tests](../how-to/operate/sandbox-tests.md), [CI](../how-to/operate/ci.md) and the
[testbed's guide](../how-to/install/testbed.md).

## Three environments

- **The sandbox** is one k3d node on the workstation (and on GitHub's runners). It runs the platform and the end-to-end
  suite; every developer has one.
- **The testbed** is three NixOS VMs on the workstation, for what needs several real nodes: Ceph, etcd, the VIPs, a
  power cut of every node, the node scans.
- **Production** is the three machines at home. A release names what proves it (the testbed today), and the deploy
  refuses a release nothing proved.

A staging on its own hardware can replace the testbed for whoever has one.
Why: [Three environments](../reference/decisions/three-environments.md).

## Offline tests and cluster specs

Two kinds of test, split by whether they need a cluster:

- **Offline tests** (`test/offline`, plain `go test`) render charts and app files, run the scripts and read the
  repository. They run in the basic checks, on every pull request, in minutes.
- **Cluster specs** (`test/e2e`, Ginkgo) run against an environment's API and apps. Each carries labels: its
  environment, its family (`logs`, `sso`, `ci` and so on), and `alone` when it disturbs everything else (restarting
  the node, cutting its power, restoring a backup).

A test that needs no cluster belongs offline. A spec that needs a cluster is selected by label.
Why: [Ginkgo specs on a cluster, selected by what changed](../reference/decisions/ginkgo-e2e-with-scopes.md).

## Selected by what changed

The whole suite takes about an hour on GitHub's runners, more on a workstation, so `just dev` runs only the specs the
branch's changes can affect. `test/scopes.yaml` maps paths to labels: a change to a component selects its family, a
change to shared machinery (the bootstrap, the mesh) selects everything, and a change to docs or comments selects
nothing. A release candidate always runs the whole suite on a fresh sandbox, so what scopes skip is caught before
production.

## The sandbox deploys what the specs need

A sandbox with the whole platform does not fit the workstation's memory: the node ran out, re-read its files without
pause and lost its leases. So a run deploys only a core (identity, secrets, the mesh, policy, every CRD) and the
groups its selected specs need, plus those the branch changes, and removes the rest. `test/scopes.yaml` estimates each
group's memory and warns when a run would not fit, proposing smaller runs. The release candidate's sandbox, on
GitHub's larger runners, deploys every group.
