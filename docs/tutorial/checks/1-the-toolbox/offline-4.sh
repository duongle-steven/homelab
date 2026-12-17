# The generated reference pages match the repository (the basic check docs-generated)
go -C cli run ./cmd/lab docs check && echo "the generated pages are current"
# expect: the generated pages are current
