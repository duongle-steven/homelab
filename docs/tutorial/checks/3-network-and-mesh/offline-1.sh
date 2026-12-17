# The mesh's default: an AuthorizationPolicy with no rules in Istio's root namespace denies every call in the mesh
scripts/render-chart system/istio-system dev | grep -B2 -A1 'name: deny-all'
# expect: kind: AuthorizationPolicy
# expect: spec: {}
