# Single node cluster adjustments

!!! danger

    This repository never tests a single node in production: run three nodes. Ceph's replicas are what keep the
    data when a disk dies ([Storage and backups](../../explanation/storage-and-backups.md#three-layers)).

    Using a single node could lead to data loss unless your backup strategy is rock solid,
    make sure you are **ABSOLUTELY CERTAIN** this is what you want.

Update the following changes, then commit and push.

## Remove storage redundancy

Set pod counts and number of data copies to `1`:

```yaml title="system/rook-ceph/values.yaml" hl_lines="4 6 11 12 18 22 25"
rook-ceph-cluster:
  cephClusterSpec:
    mon:
      count: 1
    mgr:
      count: 1
  cephBlockPools:
    - name: standard-rwo
      spec:
        replicated:
          size: 1
          requireSafeReplicaSize: false
  cephFileSystems:
    - name: standard-rwx
      spec:
        metadataPool:
          replicated:
            size: 1
        dataPools:
          - name: data0
            replicated:
              size: 1
        metadataServer:
          activeCount: 1
          activeStandby: false
```

