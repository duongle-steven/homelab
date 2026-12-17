# The egress policies in the app's namespace
kubectl -n excalidraw get networkpolicy
# expect: deny-all-egress
