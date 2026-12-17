# Each app describes itself once; Backstage's catalog and Glance's bookmarks are generated from it
grep -A5 '^homelab:' apps/actualbudget.yaml
go -C cli run ./cmd/lab catalog check && echo "the catalog and the bookmarks are current"
# expect: description: "Personal budgeting"
# expect: the catalog and the bookmarks are current
