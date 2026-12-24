# Each environment is a set of OpenTofu units: production adds the nodes and what reaches outside the home
for env in sandbox testbed production; do echo "$env: $(cd infra/$env && ls -d */ | tr -d / | tr '\n' ' ')"; done
# expect: sandbox: argocd cluster openbao secrets
# expect: metal
# expect: cloudflare
# expect: tailscale
