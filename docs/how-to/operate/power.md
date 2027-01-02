# Power

The homelab comes back by itself after losing power, with nobody home. Why it works this way (no UPS, the shutdown's
marker): [Nodes and power](../../explanation/nodes-and-power.md#power).

## After an outage

Set each node's BIOS "Restore on AC power loss" to **Last State**: a node running when the power went comes back, and one
turned off on purpose stays off, even through an outage.

The nodes boot, k3s and etcd form a cluster again, then Ceph and the mesh follow. On the [testbed](../install/testbed.md)
this takes about 3 minutes from the VMs starting, with only Ceph and the mesh on it. The whole platform takes longer: on the
one-node sandbox a cut took from 5.5 to 23 minutes, the mesh's restart deadlock accounting for the slowest
(`docs/reference/architecture/networking.md`), so wait that long before going home to look. Hardware has its own numbers: the
testbed's VMs do not prove a real disk keeps what it acknowledged.

## Turning the homelab off

```sh
go -C cli run ./cmd/lab cluster shutdown --environment production
```

In order:

1. It writes the marker, ConfigMap `kube-system/cluster-shutdown`, naming what it is about to change.
2. It stops Argo CD's application controller, which would undo the next step.
3. It suspends every CronJob that is not already suspended, except those labelled `homelab/power-keep: "true"` (the mesh's
   `istio-cni-watchdog`).
4. It waits for running Jobs, at most `--job-wait` (5 minutes), and names those it left.
5. It sets Ceph's `noout`.
6. It powers off every node at once, without draining.

Velero's `Schedule` is left alone: a backup the shutdown cuts ends `Failed` and the next one runs.

A node's poweroff can hang: one holding a Ceph volume waits for OSDs that are gone. A unit started with the poweroff
(`poweroff-deadline`) cuts its power after 180 seconds without syncing. For what was left to write that is a sudden cut, which the
power tests prove survivable. On the testbed a node with no volume is off in 20 to 90 seconds.

Running it again after a partial run finishes the job and keeps what the first run recorded. If it fails with the nodes up, it says
to run `lab cluster startup`.

## Turning it on

Power on the nodes (Wake-on-LAN or the button). Nobody needs to run anything: the unit `cluster-startup` runs on every node at boot.

- No marker: it does nothing, as after a sudden cut.
- A marker, with most of its nodes still on the boot it recorded: it does nothing yet, so one node rebooting during a shutdown does
  not resume what is being stopped.
- A marker, with most of its nodes on a new boot: it waits for the API, resumes the CronJobs the marker names and starts Argo CD's
  controller. It then takes `noout` off and removes the marker.

To run it by hand and wait for it, whatever the boot IDs say:

```sh
go -C cli run ./cmd/lab cluster startup --environment production
```

## A node that does not return

Two nodes are enough. CronJobs and Argo CD come back without the third, so backups and rotation do not stay off.

`noout` stays until every OSD answers, or for 30 minutes from startup's first run. After that Ceph copies what the dead node held
rather than staying short of a replica. The marker goes last, so it lasts as long as `noout`.

## One node lost while the others run

A node that loses power or hangs while the rest of the cluster runs (its power button pressed, a kernel panic, a dead
disk) is a different case from an outage: the other two carry on, and most of the platform moves to them by itself.

What happens, measured on 2026-12-14:

- **About a minute:** the node turns `NotReady`. On production its pods' traffic is gone at once; etcd and the API
  keep their quorum on two servers, and the API's VIP moves.
- **About five minutes:** Kubernetes evicts the node's pods and starts them on the other two. Stateless pods run
  again there.
- **Never, by itself: a pod with a Ceph volume** (`ReadWriteOnce`). Ceph's volumes are not tied to a node, but
  Kubernetes will not detach one from a node it cannot reach, since that node may still be writing to it:
  - a Deployment's new pod waits in `ContainerCreating` (`Multi-Attach error`, "waiting for detach");
  - a StatefulSet makes no new pod at all: its old one stays `Terminating` on the dead node, so that two pods never
    hold the same identity.

  On the testbed neither moved in 12 to 15 minutes. On production, the apps with a volume on it stopped for the 12
  minutes a node was off, and came back only when it did. OpenBao, Loki, Prometheus and Alertmanager are
  StatefulSets: a lost node would hold whichever of them ran there.
- **The two nodes left** ran at 70 to 90% CPU and up to 91 °C (throttling) for about ten minutes, while Ceph
  re-replicated and the moved pods started, then settled at their usual 35%. Memory kept 4.6 GB free on each.

**A frozen node resets itself.** systemd feeds the chipset's watchdog (`iTCO_wdt`, two minutes,
`infra/_modules/metal/flake/configuration.nix`): a node whose kernel or systemd stops is reset before Kubernetes gives its
pods up, and `NodeRebootedUnexpectedly` tells you. It does not see a node that only lost its network, nor one that
stops before systemd runs (at the BIOS screen). If a node stays dark with its power LED on: connect a screen and take a
picture, press the power button briefly (a node that only lost its network then shuts down by itself), and only then
hold it for ten seconds.

To try it on a node you can spare (it is a sudden restart; drain it first on production):

```sh
ssh root@<node> kill -SEGV 1   # systemd crashes and stops: the node answers again after 4 to 5 minutes
```

If the node comes back, nothing is needed: its pods end, the volumes detach, and everything runs again within minutes.

If it will not come back soon, tell Kubernetes it is off. **Only once you are sure it is powered off** (unplugged,
or its power LED off): a node still running would write to the volumes Kubernetes hands to another pod.

```sh
kubectl taint node <node> node.kubernetes.io/out-of-service=nodeshutdown:NoExecute
```

Kubernetes then deletes the node's pods at once and detaches their volumes (Non-Graceful Node Shutdown). On the
testbed the Deployment ran again 64 s after the taint and the StatefulSet 54 s after, each on another node with its
data. What a pod wrote without flushing it (`fsync`) before the cut is lost: databases flush, so they keep what they
acknowledged.

When the node is back and `Ready`, remove the taint, or nothing will be scheduled on it:

```sh
kubectl taint node <node> node.kubernetes.io/out-of-service-
```

## When the marker stays

The alert `ClusterShutdownMarkerStuck` fires when the marker is over two hours old: what the shutdown stopped may still be stopped.

```sh
ssh root@<node> journalctl -u cluster-startup
kubectl -n kube-system get configmap cluster-shutdown -o yaml
go -C cli run ./cmd/lab cluster startup --environment production
```

## With a UPS

A separate step, when a UPS is bought. An ordered shutdown leaves the last state "off", so Last State would never bring the nodes
back. That step sets the BIOS to **Power On** and has NUT tell the UPS to cut and restore its output (`shutdown.return`), which also
covers the power returning during a shutdown. The cost: a node turned off on purpose comes back after an outage. Choose a UPS that
NUT drives with that command.
