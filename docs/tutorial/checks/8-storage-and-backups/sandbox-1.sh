# The sandbox's default StorageClass: csi-driver-host-path, which snapshots like Ceph in production
kubectl get storageclass
# expect: csi-hostpath (default)
