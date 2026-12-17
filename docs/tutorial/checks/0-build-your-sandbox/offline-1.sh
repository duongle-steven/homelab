# What the sandbox is told about where it runs: its domain, addresses and the repository Argo CD syncs
jq -r 'keys[]' infra/sandbox/cluster/config.json
# expect: domain
# expect: seed_repository
