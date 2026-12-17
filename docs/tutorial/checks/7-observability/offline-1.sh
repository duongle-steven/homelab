# How long Loki keeps logs: 30 days in production, 7 in the sandbox
grep -h 'retention_period' system/loki/values.yaml system/loki/values-dev.yaml
# expect: retention_period: 720h
# expect: retention_period: 168h
