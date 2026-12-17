# A generated secret: one Password generator, its value pushed to both namespaces that read it, never to a Secret here
grep -A2 -- '- name: argocd.backstage-password' platform/generated-secrets/values.yaml
# expect: argocd/generated/backstage-password
# expect: backstage/generated/argocd-password
