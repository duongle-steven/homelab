# Kyverno enforces the Pod Security Standards at restricted, and refuses at admission
grep -E 'podSecurityStandard|validationFailureAction' system/kyverno/values.yaml
# expect: podSecurityStandard: restricted
# expect: validationFailureAction: Enforce
