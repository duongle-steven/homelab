# Pod Security Admission, Kubernetes' own layer: baseline on every managed namespace, holding while Kyverno is down
kubectl get namespace excalidraw -o jsonpath='{.metadata.labels.pod-security\.kubernetes\.io/enforce}'
# expect: baseline
