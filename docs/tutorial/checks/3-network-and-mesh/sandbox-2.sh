# The app's namespace joined the ambient mesh: ztunnel carries its traffic with mutual TLS
kubectl get namespace excalidraw -o jsonpath='{.metadata.labels.istio\.io/dataplane-mode}'
# expect: ambient
