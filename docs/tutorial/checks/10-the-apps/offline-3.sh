# The apps a sandbox can run are deploy groups: it builds one only when a spec needs it or just dev --apps asks
awk '/^deployGroups:/,0' test/scopes.yaml | grep -E 'components: \[apps/'
# expect: apps/actualbudget.yaml
# expect: apps/glance.yaml
