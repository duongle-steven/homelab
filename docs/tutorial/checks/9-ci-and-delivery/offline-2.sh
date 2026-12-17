# What OpenBao lets the CI do with its transit key: sign, read the key, export its public half for Kyverno; never export the private key
grep -o 'path \\"transit/[a-z/-]*' platform/openbao/values.yaml | sort -u
# expect: transit/sign/ci-signing
# expect: transit/keys/ci-signing
