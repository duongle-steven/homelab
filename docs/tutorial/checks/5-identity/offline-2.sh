# Argo CD's OAuth2 client: its redirect, and the claim homelab_groups carrying the role groups' short names
scripts/render-chart system/argocd-config dev | grep -A30 '^kind: KanidmOAuth2Client' | grep -E 'kind:|origin:|- name: homelab_groups|group:'
# expect: kind: KanidmOAuth2Client
# expect: homelab_groups
