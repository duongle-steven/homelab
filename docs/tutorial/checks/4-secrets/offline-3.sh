# Every secret the repository makes is in the rotation catalog: where it lives, who reads it, how it is replaced
go -C cli run ./cmd/lab secrets check --root "$PWD"
# expect: all secrets are in the catalog
