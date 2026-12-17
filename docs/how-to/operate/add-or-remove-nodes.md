# Add or remove nodes

Or how to scale horizontally. To replace the same node with a clean OS, remove it and add it again.

## Add new nodes

!!! tip

    You can add multiple nodes at the same time

Add its details to the inventory:

```diff title="infra/production/metal/hosts.json"
 {
   "homelab-1": {"ip": "192.168.0.110", "mac_address": "02:00:00:00:00:01", "machine_id_hash": "…"},
   "homelab-2": {"ip": "192.168.0.111", "mac_address": "02:00:00:00:00:02", "machine_id_hash": "…"},
   "homelab-3": {"ip": "192.168.0.112", "mac_address": "02:00:00:00:00:03", "machine_id_hash": "…"},
+  "homelab-4": {"ip": "192.168.0.113", "mac_address": "02:00:00:00:00:04"},
 }
```

A new machine gets only its address and MAC: `nixie` adds `machine_id_hash` once it installed it, and never installs a
recorded machine again. The deploy first rebuilds the installed nodes with the new address (their firewall admits only
the nodes), then installs the OS (`nixie`) and joins the cluster (`lab cluster enroll`):

```
just infra deploy production
```

Then verify the new node:

```sh
export KUBECONFIG="$PWD/infra/production/kubeconfig.yaml"
kubectl get nodes
```


## Remove a node

!!! warning

    It is recommended to remove nodes one at a time

Use the environment's kubeconfig:

```sh
export KUBECONFIG="$PWD/infra/production/kubeconfig.yaml"
```

Drain the node:

```sh
kubectl drain ${NODE_NAME} --delete-emptydir-data --ignore-daemonsets --force
```

Remove the node from the cluster

```sh
kubectl delete node ${NODE_NAME}
```

Shutdown the node:

```
ssh root@${NODE_IP} poweroff
```

Remove it from the inventory:

```diff title="infra/production/metal/hosts.json"
 {
   "homelab-1": {"ip": "192.168.0.110", "mac_address": "02:00:00:00:00:01", "machine_id_hash": "…"},
   "homelab-2": {"ip": "192.168.0.111", "mac_address": "02:00:00:00:00:02", "machine_id_hash": "…"},
   "homelab-3": {"ip": "192.168.0.112", "mac_address": "02:00:00:00:00:03", "machine_id_hash": "…"},
-  "homelab-4": {"ip": "192.168.0.113", "mac_address": "02:00:00:00:00:04", "machine_id_hash": "…"},
 }
```

Reapply the environment with `just infra deploy production`.
Don't remove the initializer (`init_host` in `infra/production/cluster/config.json`) and add a fresh server in its
place in an existing cluster: a fresh initializer starts a new cluster instead of joining.

Optionally, after Ceph finishes recovering, clean up the removed node's OSD records using the [Rook guide](https://rook.io/docs/rook/latest/Storage-Configuration/Advanced/ceph-osd-mgmt/#remove-an-osd).

Testbed is the same with `infra/testbed/metal/hosts.json` and `just testbed`, which also creates the VM.
