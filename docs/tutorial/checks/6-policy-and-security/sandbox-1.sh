# Kyverno's policies in the cluster: the Pod Security Standards and the repository's two image rules
kubectl get validatingpolicies.policies.kyverno.io
# expect: restrict-seccomp
# expect: require-pinned-images
# expect: allowed-registries
