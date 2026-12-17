# The apps a sandbox can run are deploy groups: it builds one when a spec needs it, the branch changes it, or --apps asks
awk '/^deployGroups:/,0' test/scopes.yaml | grep -E 'components: \[apps/'
# expect: apps/actualbudget.yaml
# expect: apps/glance.yaml
