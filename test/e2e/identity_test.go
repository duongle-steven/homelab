package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/duongle-steven/homelab/test/internal/identity"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// waitForIdentity is the identity and SSO containers' BeforeEach: a fresh sandbox syncs Kanidm and the smoke client
// late, and these specs run before the smoke specs that would otherwise wait for them
func waitForIdentity() {
	BeforeEach(func(ctx SpecContext) { waitForIdentityStack(ctx) }, NodeTimeout(25*time.Minute))
}

var _ = Describe("IdentityLogin", Label("sandbox", "testbed", "identity"), func() {
	waitForIdentity()

	for _, account := range testAccounts {
		if account.group == "" {
			continue
		}
		It(account.name, func(ctx SpecContext) {
			secret := smokeClientSecret(ctx)
			c := ensureCredentials(ctx, account.name)

			code, page, verifier := browserAuthorize(ctx, account.name, c)
			Expect(code).NotTo(BeEmpty(), "no authorization code for %s; page:\n%s", account.name, page)

			claims := exchangeCode(ctx, code, secret, verifier)
			GinkgoWriter.Printf("homelab_groups claim for %s: %v\n", account.name, claims["homelab_groups"])
			Expect(claims["email"]).To(Equal(account.name + "@example.com"))
			Expect(claims["homelab_groups"]).To(Equal([]any{account.group}))
			Expect(claims["preferred_username"]).To(Equal(account.name))
		}, SpecTimeout(15*time.Minute))
	}
})

var _ = Describe("IdentityDenied", Label("sandbox", "testbed", "identity"), func() {
	waitForIdentity()

	It("refuses an account in no homelab group after its login", func(ctx SpecContext) {
		c := ensureCredentials(ctx, "dev-outsider")

		code, page, _ := browserAuthorize(ctx, "dev-outsider", c)

		// Refused after a successful login, not because the login itself failed
		Expect(code).To(BeEmpty(), "an account in no homelab group must not get an authorization code")
		Expect(page).To(ContainSubstring("Access Denied"))
		Expect(page).NotTo(ContainSubstring("Login Failed"))
	}, SpecTimeout(15*time.Minute))
})

// IdentityDeniedNeedsLogin guards IdentityDenied: a failed login must not look like a refusal.
var _ = Describe("IdentityDeniedNeedsLogin", Label("sandbox", "testbed", "identity"), func() {
	waitForIdentity()

	It("does not show a failed login as a refusal", func(ctx SpecContext) {
		// The registered credential's id with another key: the authenticator answers, and Kanidm refuses the signature
		wrong := ensureCredentials(ctx, "dev-outsider")
		wrong.PrivateKey = identity.NewPasskey().PrivateKey
		code, page, _ := browserAuthorize(ctx, "dev-outsider", wrong)

		Expect(code).To(BeEmpty())
		Expect(page).To(ContainSubstring("invalid webauthn authentication"), "Kanidm must refuse the signature itself")
		Expect(page).NotTo(ContainSubstring("Access Denied"))
	}, SpecTimeout(15*time.Minute))
})

// IdentityPasskeyPolicy (docs/superpowers/specs/2026-12-02-kanidm-passkey-design.md): every homelab group requires a
// passkey, so Kanidm refuses a password to their members; an account in no group (Kanidm's default policy) may still
// have one, which shows the refusal is the groups' policy
var _ = Describe("IdentityPasskeyPolicy", Label("sandbox", "testbed", "identity"), func() {
	waitForIdentity()

	It("requires passkeys on every homelab group", func(ctx SpecContext) {
		admin := adminToken(ctx)
		for _, group := range []string{"homelab-admins", "homelab-editors", "homelab-users", "homelab-budget", "homelab-documents", "homelab-files"} {
			Eventually(ctx, func() string {
				status, raw, _ := kanidmRequest(ctx, http.MethodGet, "/v1/group/"+group+"/_attr/credential_type_minimum", nil, admin)
				return fmt.Sprintf("%d %s", status, raw)
			}).WithTimeout(5*time.Minute).WithPolling(10*time.Second).Should(Equal(`200 ["passkey"]`), group)
		}
	}, SpecTimeout(10*time.Minute))

	// Kanidm refuses the password at the request itself (403 "accessdenied"), and the session reports why
	// (primary_state PolicyDeny); the session is cancelled, so the account keeps its passkey
	session := func(ctx context.Context, account string) (cuSession, string) {
		var exchanged []json.RawMessage
		kanidmPost(ctx, "/v1/credential/_exchange_intent", issueResetToken(ctx, account), &exchanged)
		Expect(exchanged).To(HaveLen(2))
		var s cuSession
		Expect(json.Unmarshal(exchanged[0], &s)).To(Succeed())
		var status struct {
			PrimaryState string `json:"primary_state"`
		}
		Expect(json.Unmarshal(exchanged[1], &status)).To(Succeed())
		DeferCleanup(func(ctx SpecContext) { kanidmPost(ctx, "/v1/credential/_cancel", s, nil) }, NodeTimeout(time.Minute))
		return s, status.PrimaryState
	}

	for _, account := range []string{"dev-admin", "dev-viewer"} {
		It("refuses a password to "+account, func(ctx SpecContext) {
			// On a sandbox built before passkeys, the account's password and TOTP go first: Kanidm reports those as
			// removable, not as refused
			ensureCredentials(ctx, account)
			s, state := session(ctx, account)
			Expect(state).To(Equal("PolicyDeny"))
			status, raw := kanidmPostStatus(ctx, "/v1/credential/_update", []any{map[string]string{"password": randomPassword()}, s}, "")
			Expect(status).To(Equal(http.StatusForbidden), "%s", raw)
			Expect(string(raw)).To(Equal(`"accessdenied"`))
		}, SpecTimeout(5*time.Minute))
	}

	It("leaves a password possible outside the homelab groups", func(ctx SpecContext) {
		_, state := session(ctx, "dev-outsider")
		Expect(state).To(Equal("Modifiable"))
	}, SpecTimeout(5*time.Minute))

	It("still signs a member in with the passkey afterwards", func(ctx SpecContext) {
		code, page, _ := browserAuthorize(ctx, "dev-viewer", ensureCredentials(ctx, "dev-viewer"))
		Expect(code).NotTo(BeEmpty(), "no authorization code; page:\n%s", page)
	}, SpecTimeout(15*time.Minute))
})
