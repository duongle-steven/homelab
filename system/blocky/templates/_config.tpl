{{/*
Blocky's config.yml (app-template's ConfigMap config, so a change restarts the pods by its checksum). Called from the
app-template values, in app-template's context: .Values is app-template's, which holds blocky (values.yaml)
*/}}
{{- define "blocky.config" -}}
{{- $b := .Values.blocky -}}
{{- $answer := $b.lanAddress | default .Values.global.addresses.gatewayVIP | required "global.addresses.gatewayVIP or app-template.blocky.lanAddress" -}}
{{- $mapping := dict -}}
{{- range $b.lanHosts }}
{{- $_ := set $mapping (printf "%s.%s" . $.Values.global.baseDomain) $answer }}
{{- end }}
{{- $allow := list }}
{{- range $b.allowlist }}
{{- $allow = append $allow .domain }}
{{- end }}
{{- /* config.json's network.dns_over_tls: without strict, no DoT (TCP 853) upstream and a DoH bootstrap */ -}}
{{- $upstreams := $b.upstreams -}}
{{- $bootstrap := $b.bootstrapDns -}}
{{- if ne (.Values.global.dnsOverTls | default "strict") "strict" }}
{{- $upstreams = list }}
{{- range $b.upstreams }}{{ if not (hasPrefix "tcp-tls:" .) }}{{ $upstreams = append $upstreams . }}{{ end }}{{ end }}
{{- $bootstrap = $b.bootstrapDoh }}
{{- end }}
{{- $config := dict
  "upstreams" (dict "groups" (dict "default" $upstreams) "strategy" "parallel_best" "timeout" "2s" "init" (dict "strategy" "fast"))
  "bootstrapDns" $bootstrap
  "customDNS" (dict "customTTL" "5m" "filterUnmappedTypes" true "mapping" $mapping)
  "blocking" (dict
    "denylists" (dict "default" $b.denylists)
    "clientGroupsBlock" (dict "default" (list "default"))
    "blockType" "zeroIp"
    "blockTTL" "1m"
    "loading" (dict "refreshPeriod" "24h" "strategy" "fast" "downloads" (dict "timeout" "60s" "attempts" 5 "cooldown" "10s")))
  "caching" (dict "prefetching" true "maxItemsCount" $b.cacheItems)
  "queryLog" (dict "type" "none")
  "prometheus" (dict "enable" true "path" "/metrics" "enableClientLabel" false)
  "ports" (dict "dns" 5353 "http" 4000)
  "log" (dict "level" "info" "format" "json" "privacy" true)
-}}
{{- if $allow }}
{{- $_ := set $config.blocking "allowlists" (dict "default" (list (printf "%s\n" (join "\n" $allow)))) }}
{{- end }}
{{- toYaml $config }}
{{- end }}
