# The groups, declared in git; every one requires a passkey to sign in
grep -E 'range \$group|credentialTypeMinimum' platform/kanidm/templates/groups.yaml
# expect: homelab-admins
# expect: credentialTypeMinimum: passkey
