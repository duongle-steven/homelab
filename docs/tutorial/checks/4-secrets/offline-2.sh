# Every ExternalSecret reads its own namespace's branch through its own store, and every generated secret has a reader
scripts/check-secret-stores
# expect: 0 failures
