# The only apps the public Gateway admits, and their host names: everything else stays on the LAN Gateway
grep -A4 '^public:' system/istio-system/values.yaml
# expect: excalidraw: [draw]
