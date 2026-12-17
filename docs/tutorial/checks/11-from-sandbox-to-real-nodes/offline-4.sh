# Which environment must prove a release before production takes it
jq -r .release_proof infra/production/cluster/config.json
# expect: testbed
