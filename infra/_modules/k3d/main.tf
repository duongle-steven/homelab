# The k3d sandbox: one k3s server (k3d.yaml), the latest Gateway API CRDs in k3s's auto-deploy manifests (k3s's
# packaged ones are disabled), and a localhost proxy: under WSL mirrored networking Windows cannot reach ports
# Docker publishes, so a host-network socat forwards 127.0.0.1:80/443/22 to the node (ServiceLB serves the Gateway).
# The node pulls through pull-through caches, one per registry (k3d registries outside the cluster, with their own
# volumes): deleting the cluster keeps them, so a rebuilt sandbox downloads nothing it pulled before. An image from
# another registry, or a cache that fails, is pulled from its registry directly.
terraform {
  required_version = ">= 1.13"
  required_providers {
    external = {
      source  = "hashicorp/external"
      version = "2.4.2"
    }
  }
}

variable "kubeconfig" {
  type = string
}

variable "name" {
  type    = string
  default = "homelab-dev"
}

variable "gateway_api_version" {
  type    = string
  default = "v1.7.1"
}

variable "audit_policy" {
  type        = string
  description = "The API server's audit policy (infra/_modules/metal/flake/audit-policy.yaml, shared with the nodes), outside Terragrunt's cache: k3d mounts it into the node"
}

variable "seccomp_profiles" {
  type        = string
  description = "The Localhost seccomp profiles (infra/_modules/metal/flake/seccomp, shared with the nodes): k3d mounts them under the kubelet's seccomp root"
}

variable "manifest_dir" {
  type        = string
  description = "Where the Gateway API manifest is kept: k3d mounts it into the node, so it must outlive Terragrunt's cache"
}

variable "proxy_bind" {
  type    = string
  default = "127.0.0.1"
}

variable "proxy" {
  type        = bool
  default     = true
  description = "Forward 127.0.0.1:80/443/22 to the node (the browser under WSL); GitHub Actions turns it off, the tests dial the node"
}

variable "cache" {
  type        = bool
  default     = true
  description = "Pull through the caches below; GitHub Actions turns it off (a new runner each time: an empty cache only adds a hop)"
}

variable "registry" {
  type        = string
  description = "zot's name (registry.<domain>): the node reaches it on its own loopback (the domain is *.127-0-0-1.nip.io), and the Gateway's certificate is the local CA's, made after the cluster, so containerd skips its verification for this one host"
}

variable "caches" {
  type = map(object({ remote = string, port = number }))
  default = {
    "docker.io"        = { remote = "https://registry-1.docker.io", port = 5101 }
    "ghcr.io"          = { remote = "https://ghcr.io", port = 5102 }
    "quay.io"          = { remote = "https://quay.io", port = 5103 }
    "registry.k8s.io"  = { remote = "https://registry.k8s.io", port = 5104 }
    "code.forgejo.org" = { remote = "https://code.forgejo.org", port = 5105 }
  }
  description = "Pull-through caches by registry; the host port is only k3d's (WSL cannot reach published ports), the node uses port 5000"
}

locals {
  # k3d names the containers k3d-<name>
  cache_names = var.cache ? { for host, _ in var.caches : host => "homelab-cache-${replace(host, ".", "-")}" } : {}
  registries = yamlencode({
    mirrors = { for host, name in local.cache_names : host => { endpoint = ["http://k3d-${name}:5000"] } }
    # Our images in zot (docs/how-to/operate/app-delivery.md): pods pull them with their namespace's zot-pull Secret
    configs = { (var.registry) = { tls = { insecure_skip_verify = true } } }
  })
  registries_file = "${var.manifest_dir}/registries.yaml"
  cache_image     = "docker.io/library/registry:3.1.2"
  config          = abspath("${path.module}/k3d.yaml")
  manifest        = "${var.manifest_dir}/gateway-api-${var.gateway_api_version}.yaml"
  node            = "k3d-${var.name}-server-0"
  proxy           = "${var.name}-proxy"
}

resource "terraform_data" "cluster" {
  triggers_replace = [filesha1(local.config), filesha1(var.audit_policy), filesha1("${var.seccomp_profiles}/buildah.json"), local.manifest, var.name, local.registries]
  input            = { name = var.name, kubeconfig = var.kubeconfig }

  provisioner "local-exec" {
    command = <<-EOT
      set -eu
      [ -s "${local.manifest}" ] || curl -fsSL -o "${local.manifest}" \
        https://github.com/kubernetes-sigs/gateway-api/releases/download/${var.gateway_api_version}/standard-install.yaml
      # The caches outlive the cluster: created once, never deleted here (k3d registry delete <name> empties one)
%{for host, name in local.cache_names~}
      k3d registry list ${name} >/dev/null 2>&1 || k3d registry create ${name} --image ${local.cache_image} \
        --proxy-remote-url ${var.caches[host].remote} --volume ${name}:/var/lib/registry --port 127.0.0.1:${var.caches[host].port} --no-help
%{endfor~}
      echo '${base64encode(local.registries)}' | base64 -d > "${local.registries_file}"
      k3d cluster list ${var.name} >/dev/null 2>&1 || k3d cluster create --config "${local.config}" \
%{for host, name in local.cache_names~}
        --registry-use k3d-${name}:${var.caches[host].port} \
%{endfor~}
        --volume "${local.manifest}:/var/lib/rancher/k3s/server/manifests/gateway-api.yaml@server:*" \
        --volume "${var.audit_policy}:/etc/rancher/k3s/audit-policy.yaml@server:*" \
        --volume "${var.seccomp_profiles}/buildah.json:/var/lib/kubelet/seccomp/homelab/buildah.json@server:*" \
        --registry-config "${local.registries_file}"
      # Docker gives a restarted container any free address (a WSL restart restarts them all), and k3s's etcd then
      # refuses to start: its member address is the old one. Each container on the network keeps the address it has
      # now, made static while it is stopped. GitHub Actions' runners never restart them: not there (tens of seconds)
      net=k3d-${var.name}
      [ -n "$${GITHUB_ACTIONS:-}" ] ||
      for c in $(docker ps -a --filter network=$net --format '{{.Names}}'); do
        # A static address shows in IPAMConfig.IPv4Address; a dynamic one leaves it empty
        [ -z "$(docker inspect -f "{{with (index .NetworkSettings.Networks \"$net\").IPAMConfig}}{{.IPv4Address}}{{end}}" "$c")" ] || continue
        ip=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$net\").IPAddress}}" "$c")
        case $ip in *.*.*.*) ;; *) continue ;; esac # a stopped container has none ("invalid IP")
        docker stop "$c" >/dev/null
        docker network disconnect "$net" "$c"
        docker network connect --ip "$ip" "$net" "$c"
        docker start "$c" >/dev/null
      done
      k3d kubeconfig get ${var.name} > "${var.kubeconfig}"
      timeout 300 sh -c 'until kubectl --kubeconfig "$1" get --raw /readyz >/dev/null 2>&1; do sleep 5; done' sh "${var.kubeconfig}"
    EOT
  }

  provisioner "local-exec" {
    when = destroy
    # A cluster already gone is not an error; a delete that fails is, so the state keeps it
    command = "if k3d cluster list ${self.input.name} >/dev/null 2>&1; then k3d cluster delete ${self.input.name}; fi && rm -f '${self.input.kubeconfig}'"
  }
}

# The node's address (it can change when the cluster is recreated)
data "external" "node" {
  depends_on = [terraform_data.cluster]
  program    = ["sh", "-c", "printf '{\"ip\":\"%s\"}' \"$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' ${local.node} 2>/dev/null)\""]
}

resource "terraform_data" "proxy" {
  count            = var.proxy ? 1 : 0
  triggers_replace = [data.external.node.result.ip, var.proxy_bind]
  input            = { name = local.proxy }

  provisioner "local-exec" {
    command = <<-EOT
      set -eu
      node="${data.external.node.result.ip}"
      [ -n "$node" ] || { echo "the k3d node ${local.node} is not running"; exit 1; }
      docker rm -f ${local.proxy} >/dev/null 2>&1 || true
      if ss -ltnH '( sport = :80 or sport = :443 or sport = :22 )' | grep -q .; then
        echo "ports 80/443/22 are already in use on this host:"; ss -ltnp '( sport = :80 or sport = :443 or sport = :22 )'; exit 1
      fi
      docker run -d --name ${local.proxy} --network host --restart unless-stopped \
        --entrypoint sh alpine/socat:1.8.1.3 -c "\
          socat TCP-LISTEN:80,bind=${var.proxy_bind},fork,reuseaddr TCP:$node:80 & \
          socat TCP-LISTEN:22,bind=${var.proxy_bind},fork,reuseaddr TCP:$node:22 & \
          exec socat TCP-LISTEN:443,bind=${var.proxy_bind},fork,reuseaddr TCP:$node:443" >/dev/null
    EOT
  }

  provisioner "local-exec" {
    when    = destroy
    command = "docker rm -f ${self.input.name} >/dev/null 2>&1 || true"
  }
}

moved {
  from = terraform_data.proxy
  to   = terraform_data.proxy[0]
}

# Changes whenever the cluster is recreated: the argocd unit bootstraps again
output "cluster_id" {
  value = terraform_data.cluster.id
}

output "kubeconfig" {
  value      = var.kubeconfig
  depends_on = [terraform_data.cluster]
}
