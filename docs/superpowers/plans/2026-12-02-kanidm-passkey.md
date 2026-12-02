# Passkeys for every person Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every person in a homelab group signs in to Kanidm with a passkey only, in every environment, and the sandbox's identity and SSO specs prove it by signing in with a software passkey.

**Architecture:** kaniop's `KanidmGroup.spec.accountPolicy.credentialTypeMinimum: passkey` on the six groups. The tests make a P-256 passkey in Go (`virtualwebauthn`), register it through Kanidm's credential update API, store it in Secret `kanidm/identity-test-credentials`, and load it into headless Chrome's CDP virtual authenticator for each browser sign-in.

**Tech Stack:** Helm template (kaniop CRD), Go (`github.com/descope/virtualwebauthn` v1.0.5, chromedp's `cdproto/webauthn`), Ginkgo e2e, testify offline tests.

**Spec:** `docs/superpowers/specs/2026-12-02-kanidm-passkey-design.md`

## Global Constraints

- `credentialTypeMinimum: passkey` on exactly `homelab-admins`, `homelab-editors`, `homelab-users`, `homelab-budget`, `homelab-documents`, `homelab-files`. Every environment, no values switch. `idm_all_persons`, `admin` and `idm_admin` untouched.
- `github.com/descope/virtualwebauthn` pinned at v1.0.5. Should it fall short, a repository of our own for the authenticator is allowed *(user)*. Rule it in the ledger first.
- A private key or reset token never reaches an error message or GinkgoWriter (the existing "an error names the command, not its output" rule).
- Production's `KanidmGroup`s still set no `members`.
- Stage files by name. Commits end with the session's attribution lines.

## Review Focus

- A sandbox built before this step: the Secret holds a password and TOTP. The helpers must replace it with a passkey (reset token as `idm_admin`), not fail or loop. Task 3, Step 5 runs on the existing sandbox first, before any fresh rebuild.
- The sign count: several browsers in one run, and runs on later days, present the same credential. Kanidm must never see a counter that does not grow. `SignCounter` is pinned by Task 2's test (same second twice → strictly greater).
- A wrong passkey must read as a failed login, not "Access Denied" (`IdentityDeniedNeedsLogin`, Task 3).
- The policy proof must fail if Kanidm accepts a password for a group member. It must not pass on a request that failed for another reason (Task 4 asserts the refusal's reason).
- `dev-outsider` (no group) under Kanidm's default `mfa` still registers a passkey-only credential: Task 3 enrols it like the others.

---

### Task 1: The policy

**Files:**
- Modify: `platform/kanidm/templates/groups.yaml`
- Test: `test/offline/kanidm_test.go` (create)

**Interfaces:**
- Produces: each rendered `KanidmGroup` carries `spec.accountPolicy.credentialTypeMinimum: passkey`. Task 4 reads it in Kanidm as `credential_type_minimum`.

- [ ] **Step 1: Failing test.** `TestKanidmGroupsRequirePasskeys`. For env `""` and `dev`, render `platform/kanidm` (a `renderKanidm(t, env, expr)` like `renderKiali`). Assert that `[select(.kind == "KanidmGroup")] | map(.metadata.name + "=" + .spec.accountPolicy.credentialTypeMinimum) | join(",")` equals `homelab-admins=passkey,homelab-editors=passkey,homelab-users=passkey,homelab-budget=passkey,homelab-documents=passkey,homelab-files=passkey`. For env `""` only, assert no group has `.spec.members`.
- [ ] **Step 2: Run.** `direnv exec . go -C test test ./offline -run TestKanidmGroupsRequirePasskeys`. Expected: FAIL, `=null` per group.
- [ ] **Step 3: Implement.** In the template's spec: `accountPolicy: {credentialTypeMinimum: passkey}`, with a one-line comment pointing to the threat model's G3 and the spec.
- [ ] **Step 4: Run** (same command). Expected: PASS.
- [ ] **Step 5: Commit** `feat(kanidm): passkeys for every homelab group`.

### Task 2: The software passkey

**Files:**
- Modify: `test/internal/identity/identity.go`, `test/go.mod`, `test/go.sum`
- Test: `test/offline/identity_test.go`

**Interfaces:**
- Produces, in package `identity`:
  - `type Credentials struct { CredentialID string \`json:"credentialId"\`; PrivateKey string \`json:"privateKey"\` }`. Both are base64url without padding; the key is PKCS8. The password and TOTP fields go.
  - `func (c Credentials) IsPasskey() bool`: both fields set. A Secret entry of the old shape decodes to `false`.
  - `func NewPasskey() Credentials`: a new P-256 key and a random 32-byte credential id.
  - `func (c Credentials) Attest(creationOptions []byte, origin string) ([]byte, error)`. It takes the `publicKey` options Kanidm sent and returns the `RegisterPublicKeyCredential` JSON for `passkeyfinish`: attestation `none`, user present and verified, the rp id from the options.
  - `type SignCounter struct { Now func() time.Time; last uint32 }` with `func (s *SignCounter) Next() uint32`: `max(uint32(Now().Unix()), last+1)`.
  - Kept: `PKCEPair`. Removed: `TOTPCode`, `TOTPClock`, and `pquerna/otp` if nothing else uses it.

- [ ] **Step 1: Failing tests** in `test/offline/identity_test.go`. Replace the TOTP tests.
  - `TestNewPasskey`: `PrivateKey` decodes and `x509.ParsePKCS8PrivateKey` gives an `*ecdsa.PrivateKey` on P-256. `CredentialID` decodes to 32 bytes. Two calls differ.
  - `TestOldCredentialsAreNotPasskeys`: `json.Unmarshal` of `{"password":"x","totpSecret":"Y","algorithm":"sha1","digits":6,"period":30}` gives `IsPasskey() == false`.
  - `TestAttest`: options `{"rp":{"id":"idm.example","name":"x"},"user":{"id":"dXNlcg","name":"u","displayName":"u"},"challenge":"Y2hhbGxlbmdl","pubKeyCredParams":[{"type":"public-key","alg":-7}]}` (the shape Kanidm sends; check it against a real `passkeyinit` in Task 3 and fix the fixture if it differs). The result's `id` equals `CredentialID`. Its `type` is `public-key`. Its decoded `clientDataJSON` has type `webauthn.create`, the challenge, and origin `https://idm.example`.
  - `TestSignCounter`: with a fixed `Now`, `Next()` twice gives `t` then `t+1`. With `Now` moved forward 10 s, it gives `t+10`.
- [ ] **Step 2: Run.** `direnv exec . go -C test test ./offline -run 'TestNewPasskey|TestOldCredentials|TestAttest|TestSignCounter'`. Expected: FAIL to compile.
- [ ] **Step 3: Implement** with `virtualwebauthn` (`go get github.com/descope/virtualwebauthn@v1.0.5`). Use `NewCredentialWithImportedKey(KeyTypeEC2, pkcs8)` with the stored id, `ParseAttestationOptions`, `CreateAttestationResponse`, and an authenticator with `UserVerified: true`. If the library cannot set the stored id or the rp id, rule it and write the minimum yourself in `identity.go`.
- [ ] **Step 4: Run** (same command) plus `direnv exec . go -C test vet ./...`. Expected: PASS. Vet fails only in `test/e2e`, where the old fields are still used; Task 3 fixes that. Do not commit a broken vet. Fold the commit into Task 3's if vet fails.
- [ ] **Step 5: Commit** (with Task 3's if vet fails) `test(identity): a software passkey`.

### Task 3: The helpers sign in with the passkey

**Files:**
- Modify: `test/e2e/identity_helpers_test.go`, `test/e2e/identity_test.go`, `test/e2e/matrix_test.go`

**Interfaces:**
- Consumes: Task 2's `Credentials`, `NewPasskey`, `Attest`, `IsPasskey`, `SignCounter`.
- Produces:
  - `kanidmLogin(ctx, account string, c identity.Credentials)`
  - `browserAuthorize(ctx, account string, c identity.Credentials) (code, page, verifier string)`
  - `adminToken(ctx) string`: a bearer for `idm_admin`, from `/v1/auth` with the password in `kanidm/kanidm-admin-passwords` key `IDM_ADMIN_PASSWORD`.
  - `issueResetToken(ctx, account string) string`
  - `kanidmPostStatus(ctx, path string, body any, bearer string) (int, []byte)`. `kanidmPost` keeps its signature and calls it.
  - Task 4 uses all of these.

- [ ] **Step 1: Enrolment.** `enrol(ctx, account, token, store)` replaces the session's credentials with a passkey:
  - Exchange the token.
  - If the account has a primary credential (password or TOTP, from the session's status), send `primaryremove`.
  - `passkeyinit`, then `Attest` on the `Passkey` registration's `publicKey` (origin `kanidmURL`).
  - `{"passkeyfinish": ["test-passkey", <attestation>]}`.
  - Expect state `None`, `store`, then `_commit`.
  - Comment: Kanidm requires a passkey for the homelab groups.
- [ ] **Step 2: Old credentials.** `ensureCredentials`: if the stored entry is not `IsPasskey()`, enrol with `issueResetToken`, not kaniop's event. kaniop's token is for a first enrolment only. `issueResetToken` calls `GET /v1/person/<account>/_credential/_update_intent` with `adminToken`. Check the path against Kanidm 1.11's API and rule if it differs.
- [ ] **Step 3: Browser.** In `newBrowser`, run `webauthn.Enable()` and `webauthn.AddVirtualAuthenticator` with protocol `ctap2`, transport `internal`, `HasResidentKey`, `HasUserVerification`, `IsUserVerified`, `AutomaticPresenceSimulation`. Keep its id on the browser context. `kanidmLogin`:
  - `webauthn.AddCredential`: id, rp id `strings.TrimPrefix(kanidmURL, "https://")`, the PKCS8 key, `SignCount` from a package `signCounter` (`identity.SignCounter{Now: time.Now}`), `IsResidentCredential: true`.
  - Type the username.
  - Follow Kanidm 1.11's passkey step. Find its selectors on the sandbox's login page and write them in a comment.
  - Wait for the page to leave the login form.
  - Drop the password argument everywhere, including `matrix_test.go` and `identity_test.go`.
- [ ] **Step 4: The wrong key.** `IdentityDeniedNeedsLogin` signs in as `dev-outsider` with `identity.NewPasskey()`, which Kanidm never registered. It still expects no code and no "Access Denied".
- [ ] **Step 5: Compile, then the existing sandbox.**
  - `direnv exec . go -C test vet ./...` and the offline tests. Expected: PASS.
  - Commit `test(e2e): the identity helpers sign in with a passkey`.
  - Then, on the sandbox as it is (a Secret with old credentials), run `just dev --tests 'identity'`. Expected: every identity spec passes, and the Secret's entries now hold `credentialId`.
  - Then run the SSO specs in batches by app label: check `go -C cli run ./cmd/lab test scope --groups` first, and keep each batch to a few apps for 12 GB. Expected: PASS.

### Task 4: The proof, and the docs

**Files:**
- Modify: `test/e2e/identity_test.go` (new `Describe("IdentityPasskeyPolicy", Label("sandbox", "testbed", "identity"))`)
- Modify: `scripts/onboard-user` (a `--reset <username>` mode: log in as `idm_admin`, then `kanidm person credential create-reset-token <username>`)
- Modify: `docs/getting-started/user-onboarding.md`, `docs/superpowers/specs/2026-11-14-threat-model-design.md` (G3), `CLAUDE.md` (the 12b-3a item: done, with the spec's path, in the style of its neighbours)

**Interfaces:**
- Consumes: Task 3's `adminToken`, `issueResetToken`, `kanidmPostStatus`, and Task 1's policy.

- [ ] **Step 1: The spec.**
  - It "requires passkeys on every homelab group": `GET /v1/group/<name>/_attr/credential_type_minimum` as `idm_admin` returns `["passkey"]` for each of the six groups.
  - It "refuses a password to a group member", for `dev-admin` and `dev-viewer`:
    - Open a credential update session with `issueResetToken`.
    - Send `{"password": <random>}`.
    - Assert Kanidm refuses at that request, or at `_commit` if that is where it refuses. Assert the reason names the credential policy, which Kanidm returns as a status warning or error, not a 5xx.
    - Then `_cancel`. The account's passkey stays: sign in with `ensureCredentials` afterwards and expect a code.
  - Record the observed refusal point in a comment.
- [ ] **Step 2: Run it.** `just dev --tests 'identity'`. Expected: PASS. To see it go red: comment out Task 1's line, `just dev --tests 'identity'`, watch the password refusal fail, restore, and record that in the PR.
- [ ] **Step 3: Docs.**
  - Onboarding: passkey only; the person uses the reset link on their phone or laptop; register a second passkey (another device or a security key); a lost device → `scripts/onboard-user --reset <username>`.
  - Threat model G3: today's passkey policy, and what it leaves (sessions already open, `admin`/`idm_admin` inside the cluster).
  - `CLAUDE.md`: the item done.
  - Leave `deferred-minors.md` alone unless something is deferred.
- [ ] **Step 4: Basic checks.** `direnv exec . scripts/ci-check all`. Expected: exit 0, shellcheck included.
- [ ] **Step 5: Commit** `test(e2e): IdentityPasskeyPolicy, and the docs`.
