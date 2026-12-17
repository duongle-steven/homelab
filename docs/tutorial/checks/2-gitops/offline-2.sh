# Where the apps ApplicationSet finds its apps: one Application per file, its values the file itself
grep -n -e '- path: apps/\*.yaml' -e "valueFiles" -A1 system/argocd/values.yaml | head -6
# expect: apps/*.yaml
# expect: $values/{{ .path.path }}/{{ .path.filename }}
