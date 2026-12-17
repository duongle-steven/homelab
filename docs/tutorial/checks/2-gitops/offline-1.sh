# Both ApplicationSets read only the cluster Secret the bootstrap labels homelab/bootstrap
grep -n 'homelab/bootstrap' system/argocd/values.yaml
# expect: homelab/bootstrap: "true"
