# Our images signed and verified; every image scanned

The images this repository builds are signed with an SBOM attested: Kyverno verifies those GitHub Actions build before
their pods run, Kargo checks the in-cluster CI's before promoting them, and the Trivy Operator scans every running image.
Replaces: unsigned images and no scanning.

## Context

A compromised dependency or a pushed image is the realistic supply-chain risk. Signing says who built an image; an SBOM
says what is in it; scanning says what known vulnerabilities it carries, which changes after it was built.

## Decision

- GitHub Actions sign `lab`'s, Backstage's and the OCR data's images keyless (Sigstore) and attest their SPDX SBOMs;
  Kyverno's `ImageValidatingPolicy` checks them at admission (`Deny`, fail-closed, pods only).
- The in-cluster CI signs what it builds with OpenBao's transit key `ci-signing` (no public transparency log), and
  Kargo admits an image to production only after checking that signature.
- The basic checks scan Dockerfiles and OpenTofu (`iac`), the images new in a change (`images`) and the Go code
  (`code`); in the cluster the Trivy Operator scans running images for HIGH and CRITICAL vulnerabilities and secrets.
- Accepted findings are listed with a reason, CVEs with an expiry.

## Alternatives considered

- **Notary v2:** less tooling around it than cosign.
- **Scanning in CI only:** misses vulnerabilities published after the build.

## Consequences

- `ImageCriticalVulnerability` means bump; `ImageCriticalVulnerabilityUnfixed` means accept with a reason and an
  expiry, or replace the app.
- `OwnImageHighVulnerability` holds our own CI's images to HIGH too: their fix is a rebuild of ours.
- A verification at admission takes seconds, so those pods start a little slower.
- Images from upstream projects are not verified by signature; they are pinned and scanned.

## What would change it

Upstream projects signing their images widely enough to verify them too.

## Sources

- [Detection](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-27-detection-design.md)
- [Supply chain](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-10-29-supply-chain-design.md)
- [Go SAST](https://github.com/duongle-steven/homelab/blob/master/docs/superpowers/specs/2026-12-03-go-sast-design.md)
