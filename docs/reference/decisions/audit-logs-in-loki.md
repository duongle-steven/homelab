# The API server's and OpenBao's audit logs in Loki, alerted by its ruler

k3s's API audit log and OpenBao's audit device go into Loki, kept 60 days, and Loki's ruler alerts on what a person
should not do quietly. Replaces: no audit trail.

## Context

Detection needs to know who read a Secret, opened a shell in a pod, bound cluster-admin or changed an exception, and who
used OpenBao's root token or failed to sign in to it. Those records must outlive the pod that made them.

## Decision

- One audit policy (`infra/_modules/metal/flake/audit-policy.yaml`) for the nodes and k3d: `Metadata` for Secrets,
  tokens and exec, the request body for RBAC, Kyverno, webhooks, namespaces and CRDs; service accounts' ordinary reads
  are not logged.
- OpenBao's audit device writes to stdout with values HMACed.
- Both reach Loki as `job="audit/k3s"` and `job="audit/openbao"`; the ruler alerts on exec or Secret reads by a
  person, cluster-admin bindings and exception changes outside Argo CD, anonymous success, many 401 or 403, OpenBao's
  root token, failed logins and config changes, and an audit trail gone quiet.

## Alternatives considered

- **A SIEM (Wazuh, Elastic):** more than three home nodes can carry.
- **Logs on the nodes only:** lost with a node, and nobody reads them.

## Consequences

- Admins using the admin kubeconfig for routine work trigger the same alerts; accepted.
- 60 days fit Loki's volume by an estimate from the sandbox; production's numbers may shorten it.

## What would change it

A person's `kubectl` through Kanidm (named users instead of the admin certificate) would make the alerts name people.

## Sources

- [Security logs](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-28-security-logs-design.md)
