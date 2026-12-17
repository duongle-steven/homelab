# What `just dev --tests smoke` runs: the label filter its main run uses (the specs that run alone come after it)
go -C cli run ./cmd/lab test scope --tests smoke
# expect: smoke && !alone
