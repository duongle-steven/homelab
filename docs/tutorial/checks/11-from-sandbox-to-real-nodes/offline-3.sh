# What Argo CD passes every chart from that file, as an offline render sees it (the names only)
scripts/env-values prod root | cut -d= -f1
# expect: global.baseDomain
# expect: global.addresses.gatewayVIP
