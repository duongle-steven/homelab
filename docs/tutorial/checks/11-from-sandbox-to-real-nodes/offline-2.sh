# Where production lives is configuration: its settings' names (their values are the home's, in git but never needed here)
jq -r 'keys[]' infra/production/cluster/config.json
# expect: service_vips
# expect: release_proof
