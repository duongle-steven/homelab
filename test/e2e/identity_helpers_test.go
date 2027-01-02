package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/webauthn"
	"github.com/chromedp/chromedp"
	"github.com/duongle-steven/homelab/test/internal/identity"
	"github.com/duongle-steven/homelab/test/internal/kube"
	"github.com/duongle-steven/homelab/test/internal/testenv"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var (
	kanidmURL     = "https://auth." + suiteDomain
	smokeRedirect = "https://smoke." + suiteDomain + "/callback"
)

const credentialsSecret = "identity-test-credentials"

type testAccount struct {
	name  string
	group string // empty: the account is in no homelab group
}

var testAccounts = []testAccount{
	{"dev-admin", "homelab-admins"},
	{"dev-editor", "homelab-editors"},
	{"dev-viewer", "homelab-users"},
	{"dev-outsider", ""},
}

// lookupGatewayAddress finds the address the environment's Gateway listens on once: the k3d node's IP in the sandbox,
// the Gateway's VIP on testbed (config.json's service_vips.gateway). An error fails the tests that need it, not the
// whole run. It runs once for the whole suite, so outside any spec's context, with its own minute.
var lookupGatewayAddress = sync.OnceValues(func() (string, error) {
	if os.Getenv("ENV") == "testbed" {
		return testbedGatewayVIP()
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := groupCommand(ctx, "docker", "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", testenv.K3dNode).Output()
	if err != nil {
		return "", fmt.Errorf("docker inspect %s: %w (is the sandbox running?)", testenv.K3dNode, err)
	}
	return testenv.NodeAddressFromInspect(string(out))
})

// gatewayAddress is the address the Gateway listens on, or fails the spec.
func gatewayAddress() string {
	addr, err := lookupGatewayAddress()
	Expect(err).NotTo(HaveOccurred())
	return addr
}

// dialGateway sends the environment's hosts (*.<suiteDomain>) to its Gateway (the sandbox's k3d node instead of the
// localhost proxy, which GitHub Actions does not run); other hosts are dialled as they are
func dialGateway(ctx context.Context, network, addr string) (net.Conn, error) {
	if host, port, err := net.SplitHostPort(addr); err == nil && strings.HasSuffix(host, "."+suiteDomain) {
		node, err := lookupGatewayAddress()
		if err != nil {
			return nil, err
		}
		addr = net.JoinHostPort(node, port)
	}
	return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, addr)
}

// The sandbox uses a local CA; these tests only ever run against it.
var insecureClient = &http.Client{
	Timeout: 30 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext:     dialGateway,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func randomPassword() string {
	const alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	var b strings.Builder
	for i := 0; i < 32; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		Expect(err).NotTo(HaveOccurred())
		b.WriteByte(alphabet[n.Int64()])
	}
	return b.String()
}

// ensureCredentials returns stored credentials, or enrols new ones with a reset token idm_admin issues: for a first
// enrolment too, since kaniop's TokenCreated event (its reset link) expires with an hour of events (the passkeys
// review). An entry still pending (its commit failed), or a password and TOTP from before passkeys, is enrolled again
func ensureCredentials(ctx context.Context, account string) identity.Credentials {
	stored, err := kube.Kubectl(ctx, "kanidm", "get", "secret", credentialsSecret, "-o", "jsonpath={.data."+account+"}")
	if err == nil && stored != "" {
		raw, err := base64.StdEncoding.DecodeString(stored)
		Expect(err).NotTo(HaveOccurred())
		var c identity.Credentials
		Expect(json.Unmarshal(raw, &c)).To(Succeed())
		if c.Usable() {
			return c
		}
	}
	return enrol(ctx, account, issueResetToken(ctx, account), func(c identity.Credentials) { storeCredentials(ctx, account, c) })
}

func storeCredentials(ctx context.Context, account string, c identity.Credentials) {
	encoded, err := json.Marshal(c)
	Expect(err).NotTo(HaveOccurred())
	if _, err := kube.Kubectl(ctx, "kanidm", "get", "secret", credentialsSecret); err != nil {
		_, err := kube.Kubectl(ctx, "kanidm", "create", "secret", "generic", credentialsSecret)
		Expect(err).NotTo(HaveOccurred())
	}
	patch, err := json.Marshal(map[string]any{"stringData": map[string]string{account: string(encoded)}})
	Expect(err).NotTo(HaveOccurred())
	// The patch carries credentials: an error names the command, not its output
	_, err = kube.Kubectl(ctx, "kanidm", "patch", "secret", credentialsSecret, "--type", "merge", "-p", string(patch))
	Expect(err != nil).To(BeFalse(), "kubectl patch secret %s failed", credentialsSecret)
}

func kanidmPost(ctx context.Context, path string, body any, out any) {
	status, raw := kanidmPostStatus(ctx, path, body, "")
	Expect(status).To(Equal(http.StatusOK), "POST %s: %s", path, raw)
	if out != nil {
		Expect(json.Unmarshal(raw, out)).To(Succeed(), "POST %s: %s", path, raw)
	}
}

// kanidmRequest sends a request to Kanidm's API, with a bearer token when one is given, and returns the status and body
func kanidmRequest(ctx context.Context, method, path string, body any, bearer string, header ...string) (int, []byte, http.Header) {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		Expect(err).NotTo(HaveOccurred())
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, kanidmURL+path, reader)
	Expect(err).NotTo(HaveOccurred())
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := insecureClient.Do(req)
	Expect(err).NotTo(HaveOccurred())
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	return resp.StatusCode, raw, resp.Header
}

func kanidmPostStatus(ctx context.Context, path string, body any, bearer string) (int, []byte) {
	status, raw, _ := kanidmRequest(ctx, http.MethodPost, path, body, bearer)
	return status, raw
}

// adminToken signs in to Kanidm's API as idm_admin with the password kaniop keeps, for what the tests' accounts cannot
// do themselves (new reset links, reading the groups' policy)
func adminToken(ctx context.Context) string {
	password, err := kube.Kubectl(ctx, "kanidm", "get", "secret", "kanidm-admin-passwords", "-o", "jsonpath={.data.IDM_ADMIN_PASSWORD}")
	Expect(err).NotTo(HaveOccurred(), "kubectl get secret kanidm-admin-passwords failed")
	decoded, err := base64.StdEncoding.DecodeString(password)
	Expect(err).NotTo(HaveOccurred())

	status, raw, header := kanidmRequest(ctx, http.MethodPost, "/v1/auth", map[string]any{"step": map[string]string{"init": "idm_admin"}}, "")
	Expect(status).To(Equal(http.StatusOK), "auth init: %s", raw)
	session := header.Get("X-Kanidm-Auth-Session-Id")
	Expect(session).NotTo(BeEmpty())
	step := func(body any) []byte {
		status, raw, _ := kanidmRequest(ctx, http.MethodPost, "/v1/auth", body, "", "X-Kanidm-Auth-Session-Id", session)
		Expect(status).To(Equal(http.StatusOK), "auth step: %s", raw)
		return raw
	}
	step(map[string]any{"step": map[string]string{"begin": "password"}})
	// The answer holds the token: a failure names the state, never the body
	var done struct {
		State struct {
			Success string `json:"success"`
		} `json:"state"`
	}
	Expect(json.Unmarshal(step(map[string]any{"step": map[string]any{"cred": map[string]string{"password": string(decoded)}}}), &done)).To(Succeed())
	Expect(done.State.Success != "").To(BeTrue(), "idm_admin's password was refused")
	return done.State.Success
}

// storeSignCount records the account's last sign count in its stored entry, and nothing else: a spec may sign in with
// a credential it changed on purpose (IdentityDeniedNeedsLogin's wrong key), which must never replace the stored one
func storeSignCount(ctx context.Context, account string, count uint32) {
	stored, err := kube.Kubectl(ctx, "kanidm", "get", "secret", credentialsSecret, "-o", "jsonpath={.data."+account+"}")
	if err != nil || stored == "" {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(stored)
	Expect(err).NotTo(HaveOccurred())
	var c identity.Credentials
	Expect(json.Unmarshal(raw, &c)).To(Succeed())
	c.SignCount = max(c.SignCount, count)
	storeCredentials(ctx, account, c)
}

// issueResetToken makes a new credential reset token for the account as idm_admin
func issueResetToken(ctx context.Context, account string) string {
	status, raw, _ := kanidmRequest(ctx, http.MethodGet, "/v1/person/"+account+"/_credential/_update_intent", nil, adminToken(ctx))
	Expect(status).To(Equal(http.StatusOK), "update intent for %s", account)
	var intent struct {
		Token string `json:"token"`
	}
	Expect(json.Unmarshal(raw, &intent)).To(Succeed())
	Expect(intent.Token).NotTo(BeEmpty())
	return intent.Token
}

type cuSession struct {
	Token string `json:"token"`
}

type cuStatus struct {
	MfaRegState json.RawMessage `json:"mfaregstate"`
}

func (s cuStatus) state() string {
	var name string
	if json.Unmarshal(s.MfaRegState, &name) == nil {
		return name
	}
	var tagged map[string]json.RawMessage
	if json.Unmarshal(s.MfaRegState, &tagged) == nil {
		for k := range tagged {
			return k
		}
	}
	return ""
}

// enrol replaces the account's credentials with a passkey through Kanidm's credential update API (Kanidm requires one
// for every homelab group). store runs before the commit, marked pending: if storing fails, the account keeps its old
// credentials and the next run enrols again, instead of leaving a passkey nobody holds; if the commit fails, the
// pending entry makes the next run enrol again, instead of signing in with a passkey Kanidm never registered. After
// the commit it is stored again, no longer pending.
func enrol(ctx context.Context, account, token string, store func(identity.Credentials)) identity.Credentials {
	var exchanged []json.RawMessage
	kanidmPost(ctx, "/v1/credential/_exchange_intent", token, &exchanged)
	Expect(exchanged).To(HaveLen(2))
	var session cuSession
	Expect(json.Unmarshal(exchanged[0], &session)).To(Succeed())
	var current struct {
		Primary json.RawMessage `json:"primary"`
	}
	Expect(json.Unmarshal(exchanged[1], &current)).To(Succeed())

	update := func(request any) cuStatus {
		var status cuStatus
		kanidmPost(ctx, "/v1/credential/_update", []any{request, session}, &status)
		return status
	}

	// A password and TOTP from before passkeys go: the policy would refuse them at sign-in anyway
	if len(current.Primary) > 0 && string(current.Primary) != "null" {
		update("primaryremove")
	}

	c := identity.NewPasskey()
	started := update("passkeyinit")
	var reg struct {
		Passkey json.RawMessage `json:"Passkey"`
	}
	Expect(json.Unmarshal(started.MfaRegState, &reg)).To(Succeed(), "mfaregstate: %s", started.MfaRegState)
	Expect(reg.Passkey).NotTo(BeEmpty(), "no passkey registration: %s", started.MfaRegState)
	attestation, err := c.Attest(reg.Passkey, kanidmURL)
	Expect(err).NotTo(HaveOccurred())
	finished := update(map[string][]any{"passkeyfinish": {"test-passkey", json.RawMessage(attestation)}})
	Expect(finished.state()).To(Equal("None"), "passkey not accepted: %s", finished.MfaRegState)

	c.Pending = true
	store(c)
	kanidmPost(ctx, "/v1/credential/_commit", session, nil)
	c.Pending = false
	store(c)
	return c
}

// signCounter gives each browser sign-in a sign count Kanidm has not seen
var signCounter = &identity.SignCounter{Now: time.Now}

// newBrowser starts headless chromium, bound to the spec's context, that resolves the environment's hosts to its
// Gateway.
func newBrowser(ctx context.Context) (context.Context, func()) {
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("ignore-certificate-errors", true),
		chromedp.Flag("host-resolver-rules", "MAP *."+suiteDomain+" "+gatewayAddress()),
		// NixOS-WSL exports an LD_LIBRARY_PATH built for a newer glibc than the dev shell's chromium
		chromedp.Env("LD_LIBRARY_PATH="),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx, opts...)
	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx)
	browserCtx, cancelTimeout := context.WithTimeout(browserCtx, 3*time.Minute)
	// Start the browser on the long-lived context; the first Run owns the browser's lifetime
	Expect(chromedp.Do(browserCtx, chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		_, err := cdp.Call(ctx, t, network.Enable, network.EnableParams{})
		return err
	}))).To(Succeed())
	return browserCtx, func() { cancelTimeout(); cancelBrowser(); cancelAlloc() }
}

// pageText is the text the page shows, at most limit characters of it (0: all); empty while the page has no body
func pageText(ctx context.Context, limit int) (string, error) {
	expression := `document.body ? document.body.innerText : ""`
	if limit > 0 {
		expression = fmt.Sprintf(`document.body ? document.body.innerText.slice(0, %d) : ""`, limit)
	}
	return chromedp.Run(ctx, chromedp.Evaluate[string](expression))
}

// pageNow is the page's address and the start of its text, for a failure's message: whatever can be read
func pageNow(ctx context.Context) (location, text string) {
	location, _ = chromedp.Run(ctx, chromedp.Location())
	text, _ = pageText(ctx, 500)
	return location, text
}

// openPage navigates to a page, again when Chromium dropped the request because the workstation's own network changed
// (ERR_NETWORK_CHANGED: the address or link of one of its interfaces): that says nothing about the app. Every other
// error fails at once, and the step's timeout bounds the tries.
func openPage(pageURL string) chromedp.Action[chromedp.Void] {
	return chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		for {
			_, err := chromedp.Navigate(pageURL)(ctx, t)
			var load *chromedp.LoadError
			if !errors.As(err, &load) || load.ErrorText != "net::ERR_NETWORK_CHANGED" {
				return err
			}
			GinkgoWriter.Printf("the workstation's network changed while opening %s: opening it again\n", pageURL)
			select {
			case <-ctx.Done():
				return err
			case <-time.After(time.Second):
			}
		}
	})
}

// reopenDropped opens the page again when Chromium dropped it because the workstation's own network changed. openPage
// covers the pages the specs open; this one covers those a sign-in goes to by itself (Kanidm's pages, the way back to the
// app), so every wait for such a page calls it on each tick. A request the server had already answered may be refused the
// second time (a used code): the wait then fails with that page, as it would have.
func reopenDropped(ctx context.Context) {
	dropped, err := chromedp.Run(ctx, chromedp.Evaluate[bool](
		`location.protocol === "chrome-error:" && !!document.body && document.body.innerText.includes("ERR_NETWORK_CHANGED")`))
	if err != nil || !dropped {
		return // errors while the page is navigating are expected: the next tick asks again
	}
	GinkgoWriter.Println("the workstation's network changed during a sign-in: loading the dropped page again")
	reloadCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_ = chromedp.Do(reloadCtx, chromedp.Reload()) // a page dropped again is seen on the next tick
}

// browserStep runs actions with a 30 s timeout and reports the page on failure.
func browserStep(ctx context.Context, name, account string, actions ...chromedp.Action[chromedp.Void]) {
	stepCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := chromedp.Do(stepCtx, actions...); err != nil {
		location, text := pageNow(ctx)
		Expect(err).NotTo(HaveOccurred(), "login step %q for %s at %s:\n%s", name, account, location, text)
	}
}

// sendKeys types into the field selector matches, again when Kanidm replaced the field between the query and the
// typing (chromium's "Could not find node with given id"): a slow runner saw the password field swapped right after
// the TOTP step. The replaced field had received nothing, so typing again sends the keys once.
func sendKeys(selector, keys string) chromedp.Action[chromedp.Void] {
	return chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		for {
			_, err := chromedp.SendKeys(selector, keys)(ctx, t)
			if err == nil || !strings.Contains(err.Error(), "Could not find node with given id") || ctx.Err() != nil {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
		}
	})
}

// addCredential is WebAuthn.addCredential with only the fields the tests set: cdproto's own Credential always sends
// generateCmtgKeyOnNextOperation, and Chromium refuses it, even false, on an authenticator without CMTG keys ("CMTG is
// not supported by this authenticator")
var addCredential = cdp.Command[addCredentialParams, cdp.Empty]{Method: webauthn.CommandAddCredential}

type addCredentialParams struct {
	AuthenticatorID webauthn.AuthenticatorID `json:"authenticatorId"`
	Credential      passkeyCredential        `json:"credential"`
}

type passkeyCredential struct {
	CredentialID         []byte `json:"credentialId"` // []byte: standard base64, as CDP takes binary fields
	IsResidentCredential bool   `json:"isResidentCredential"`
	RpID                 string `json:"rpId"`
	PrivateKey           []byte `json:"privateKey"`
	SignCount            uint32 `json:"signCount"`
}

// kanidmLogin completes Kanidm's login form, which the browser must already show, with the account's passkey: Chrome's
// virtual authenticator holds it and answers Kanidm's WebAuthn request by itself, user present and verified.
func kanidmLogin(ctx context.Context, account string, c identity.Credentials) {
	// Above the last count this passkey presented, whatever the clock says (WSL's steps back after the host sleeps),
	// in this process's lane, and kept for the next sign-in
	signCounter.Lane = GinkgoParallelProcess() - 1 // read here: Ginkgo knows its process only once the suite runs
	count := signCounter.Next(c.SignCount)
	storeSignCount(ctx, account, count)
	browserStep(ctx, "authenticator", account, chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		if _, err := cdp.Call(ctx, t, webauthn.Enable, webauthn.EnableParams{}); err != nil {
			return err
		}
		added, err := cdp.Call(ctx, t, webauthn.AddVirtualAuthenticator, webauthn.AddVirtualAuthenticatorParams{Options: &webauthn.VirtualAuthenticatorOptions{
			Protocol:                    webauthn.AuthenticatorProtocolCtap2,
			Transport:                   webauthn.AuthenticatorTransportInternal,
			HasResidentKey:              true,
			HasUserVerification:         true,
			IsUserVerified:              true,
			AutomaticPresenceSimulation: true,
		}})
		if err != nil {
			return err
		}
		credentialID, err := base64.RawURLEncoding.DecodeString(c.CredentialID)
		if err != nil {
			return fmt.Errorf("credential id: %w", err)
		}
		key, err := base64.RawURLEncoding.DecodeString(c.PrivateKey)
		if err != nil {
			return fmt.Errorf("private key: %w", err)
		}
		_, err = cdp.Call(ctx, t, addCredential, addCredentialParams{AuthenticatorID: added.AuthenticatorID, Credential: passkeyCredential{
			CredentialID: credentialID,
			RpID:         strings.TrimPrefix(kanidmURL, "https://"),
			PrivateKey:   key,
			SignCount:    count,
		}})
		return err
	}))
	// For an account with only a passkey, Kanidm 1.11 starts WebAuthn as soon as the username is in: no further field
	browserStep(ctx, "username", account, sendKeys(`input#username`, account+"\n"))
}

// browserAuthorize logs in to Kanidm with the account's passkey for the sandbox client smoke. It returns the
// code sent to the smoke client and the PKCE verifier, or an empty code and the text of the page the browser
// ended on.
func browserAuthorize(specCtx context.Context, account string, c identity.Credentials) (string, string, string) {
	ctx, cancel := newBrowser(specCtx)
	defer cancel()

	codes := make(chan string, 1)
	Expect(chromedp.Listen(ctx, func(ev any) {
		if e, ok := ev.(*network.EventRequestWillBeSent); ok && strings.HasPrefix(e.Request.URL, smokeRedirect) {
			if u, err := url.Parse(e.Request.URL); err == nil && u.Query().Get("code") != "" {
				select {
				case codes <- u.Query().Get("code"):
				default:
				}
			}
		}
	})).To(Succeed())

	verifier, challenge := identity.PKCEPair()
	authURL := kanidmURL + "/ui/oauth2?" + url.Values{
		"client_id":             {"smoke"},
		"redirect_uri":          {smokeRedirect},
		"response_type":         {"code"},
		"scope":                 {"openid email profile groups"},
		"state":                 {"identity-test"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}.Encode()
	browserStep(ctx, "open", account, openPage(authURL), chromedp.WaitVisible(`input#username`))
	kanidmLogin(ctx, account, c)

	// Stop at the code or at Kanidm's refusal or login failure page instead of always waiting 30 s
	deadline := time.After(30 * time.Second)
	for {
		select {
		case code := <-codes:
			return code, "", verifier
		case <-deadline:
			text, err := pageText(ctx, 0)
			Expect(err).NotTo(HaveOccurred())
			return "", text, verifier
		case <-time.After(250 * time.Millisecond):
			reopenDropped(ctx)
			// Errors while the page is navigating are expected; try again on the next tick
			if text, err := pageText(ctx, 0); err == nil && (strings.Contains(text, "Access Denied") || strings.Contains(text, "Login Failed")) {
				return "", text, verifier
			}
		}
	}
}

// openLogin opens an app's SSO entry point and waits for Kanidm's login form. Some apps (paperless through
// django-allauth) first show a confirmation page with a submit button; it is clicked when present.
func openLogin(ctx context.Context, account, startURL string) {
	browserStep(ctx, "open", account, openPage(startURL))
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if chromedp.Do(waitCtx, chromedp.WaitVisible(`input#username`)) == nil {
		return
	}
	// The click navigates without waiting for the load event: a node found before Kanidm's page has loaded
	// is gone when the document is replaced ("Could not find node with given id"), so wait for the load first
	browserStep(ctx, "confirm", account, chromedp.Click(`button[type=submit]`))
	Eventually(ctx, func() bool {
		reopenDropped(ctx)
		// Errors while the page is navigating are expected; try again on the next tick
		loaded, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`location.origin === "`+kanidmURL+`" && document.readyState === "complete"`))
		return err == nil && loaded
	}).WithTimeout(30*time.Second).WithPolling(100*time.Millisecond).Should(BeTrue(), "%s: Kanidm's login page never loaded", account)
	browserStep(ctx, "login form", account, chromedp.WaitVisible(`input#username`))
}

// appLogin opens an app's SSO entry point, logs in through Kanidm, waits until the browser is back
// on appHost (outside any callback or login path) and returns the cookies the app set.
func appLogin(specCtx context.Context, account string, c identity.Credentials, startURL, appHost string) []*http.Cookie {
	ctx, cancel := newBrowser(specCtx)
	defer cancel()

	openLogin(ctx, account, startURL)
	kanidmLogin(ctx, account, c)

	var location string
	Eventually(ctx, func() bool {
		reopenDropped(ctx)
		var err error
		if location, err = chromedp.Run(ctx, chromedp.Location()); err != nil {
			return false
		}
		if acceptConsent(ctx) {
			return false
		}
		u, err := url.Parse(location)
		return err == nil && u.Host == appHost && !strings.Contains(u.Path, "callback") && !strings.Contains(u.Path, "/login")
	}).WithTimeout(30*time.Second).WithPolling(500*time.Millisecond).Should(BeTrue(), func() string {
		_, text := pageNow(ctx)
		return fmt.Sprintf("did not return to app: %s did not return to %s; last at %s:\n%s", account, appHost, location, text)
	})

	var cookies []*http.Cookie
	Expect(chromedp.Do(ctx, chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
		// The start URL too: an app under a path (Kiali's /kiali) scopes its cookies to it
		got, err := cdp.Call(ctx, t, network.GetCookies, network.GetCookiesParams{URLs: []string{"https://" + appHost + "/", startURL}})
		if err != nil {
			return err
		}
		for _, c := range got.Cookies {
			cookies = append(cookies, &http.Cookie{Name: c.Name, Value: c.Value})
		}
		return nil
	}))).To(Succeed())
	Expect(cookies).NotTo(BeEmpty(), "no session cookies from %s", appHost)
	return cookies
}

// acceptConsent clicks "Proceed" on Kanidm's consent page, which public clients (zot, OpenCloud) cannot skip,
// like a user would; it reports whether the page was there.
func acceptConsent(ctx context.Context) bool {
	consented, _ := chromedp.Run(ctx, chromedp.Evaluate[bool](`(() => {
		if (!document.body || !document.body.innerText.includes("Consent to Proceed")) return false;
		const b = [...document.querySelectorAll("button")].find(b => b.innerText.trim() === "Proceed");
		if (b) b.click();
		return !!b;
	})()`))
	return consented
}

// waitForPage polls the page text until it contains one of the markers (30 s) and returns it.
func waitForPage(ctx context.Context, markers ...string) string {
	var text string
	Eventually(ctx, func() bool {
		reopenDropped(ctx)
		var err error
		if text, err = pageText(ctx, 0); err != nil {
			return false
		}
		for _, m := range markers {
			if strings.Contains(text, m) {
				return true
			}
		}
		return false
	}).WithTimeout(30*time.Second).WithPolling(250*time.Millisecond).Should(BeTrue(), func() string {
		location, text := pageNow(ctx)
		return fmt.Sprintf("page never showed %v; last at %s:\n%s", markers, location, text)
	})
	return text
}

// browserDenied opens an app's SSO entry point, logs in to Kanidm and returns the page Kanidm ends on
// (expected: "Access Denied" for an account outside the app's access group).
func browserDenied(specCtx context.Context, account string, c identity.Credentials, startURL string) string {
	ctx, cancel := newBrowser(specCtx)
	defer cancel()
	openLogin(ctx, account, startURL)
	kanidmLogin(ctx, account, c)
	return waitForPage(ctx, "Access Denied", "Login Failed")
}

// actualOpenIDLogin follows Actual Budget's OpenID login from the IdP URL that /account/login returned. It
// returns the Actual session token from the /openid-cb redirect, or an empty token and Kanidm's page.
func actualOpenIDLogin(specCtx context.Context, account string, c identity.Credentials, idpURL, appBase string) (string, string) {
	ctx, cancel := newBrowser(specCtx)
	defer cancel()
	tokens := make(chan string, 1)
	Expect(chromedp.Listen(ctx, func(ev any) {
		if e, ok := ev.(*network.EventRequestWillBeSent); ok && strings.HasPrefix(e.Request.URL, appBase+"/openid-cb") {
			if u, err := url.Parse(e.Request.URL); err == nil && u.Query().Get("token") != "" {
				select {
				case tokens <- u.Query().Get("token"):
				default:
				}
			}
		}
	})).To(Succeed())
	openLogin(ctx, account, idpURL)
	kanidmLogin(ctx, account, c)
	deadline := time.After(30 * time.Second)
	for {
		select {
		case token := <-tokens:
			return token, ""
		case <-deadline:
			return "", waitForPage(ctx, "")
		case <-time.After(250 * time.Millisecond):
			reopenDropped(ctx)
			if text, err := pageText(ctx, 0); err == nil && strings.Contains(text, "Access Denied") {
				return "", text
			}
		}
	}
}

// openCloudLogin opens OpenCloud's web UI, logs in through Kanidm (accepting the consent page of the public
// client) and returns the bearer token the web UI then sends to the Graph API. The web UI keeps its tokens in
// the browser, so there are no session cookies to reuse.
func openCloudLogin(specCtx context.Context, account string, c identity.Credentials, appBase string) string {
	return browserBearer(specCtx, account, c, appBase, appBase+"/graph/", "OpenCloud")
}

// browserBearer signs account in to a single-page app at appBase through Kanidm in a browser and returns the bearer
// token the app then sends to its API (requests under apiPrefix): public clients doing PKCE in the browser
func browserBearer(specCtx context.Context, account string, c identity.Credentials, appBase, apiPrefix, app string) string {
	ctx, cancel := newBrowser(specCtx)
	defer cancel()
	tokens := make(chan string, 1)
	Expect(chromedp.Listen(ctx, func(ev any) {
		e, ok := ev.(*network.EventRequestWillBeSent)
		if !ok || !strings.HasPrefix(e.Request.URL, apiPrefix) {
			return
		}
		for name, value := range e.Request.Headers {
			if s, ok := value.(string); ok && strings.EqualFold(name, "Authorization") && strings.HasPrefix(s, "Bearer ") {
				select {
				case tokens <- strings.TrimPrefix(s, "Bearer "):
				default:
				}
			}
		}
	})).To(Succeed())

	browserStep(ctx, "open", account, openPage(appBase+"/"))
	// The web UI either redirects to Kanidm or first shows its own login button. A page that lost one of its first
	// requests stays on its error (OpenCloud asks for its configuration once), so it is opened again, as a person would
	opened, page := time.Now(), ""
	Eventually(ctx, func() bool {
		if time.Since(opened) > 20*time.Second {
			location, text := pageNow(ctx)
			page = fmt.Sprintf("; reopened from %s:\n%s", location, text)
			GinkgoWriter.Printf("%s: no login form after 20 s, opening %s again%s\n", account, app, page)
			browserStep(ctx, "open again", account, openPage(appBase+"/"))
			opened = time.Now()
		}
		reopenDropped(ctx)
		ready, _ := chromedp.Run(ctx, chromedp.Evaluate[bool](`(() => {
			if (document.querySelector("input#username")) return true;
			const b = [...document.querySelectorAll("button, a")].find(b => /^(log ?in|sign in|.*\bsso\b.*)$/i.test(b.innerText.trim()));
			if (b) b.click();
			return false;
		})()`))
		return ready
	}).WithTimeout(60*time.Second).WithPolling(500*time.Millisecond).Should(BeTrue(), func() string {
		return fmt.Sprintf("%s: Kanidm's login form never showed%s", account, page)
	})
	kanidmLogin(ctx, account, c)

	deadline := time.After(60 * time.Second)
	for {
		select {
		case token := <-tokens:
			return token
		case <-deadline:
			location, text := pageNow(ctx)
			Fail(fmt.Sprintf("no %s token: %s: the web UI sent no bearer token to %s; last at %s:\n%s", app, account, apiPrefix, location, text))
		case <-time.After(500 * time.Millisecond):
			reopenDropped(ctx)
			acceptConsent(ctx)
		}
	}
}

// openCloudAuthorizeURL is the authorization request OpenCloud's web UI sends to Kanidm, with a throwaway
// PKCE challenge: Kanidm refuses accounts outside homelab-files before redirecting back.
func openCloudAuthorizeURL(appBase string) string {
	_, challenge := identity.PKCEPair()
	return kanidmURL + "/ui/oauth2?" + url.Values{
		"client_id":             {"opencloud"},
		"redirect_uri":          {appBase + "/oidc-callback.html"},
		"response_type":         {"code"},
		"scope":                 {"openid profile email"},
		"state":                 {"denied-test"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}.Encode()
}

// getJSON sends a request with cookies or basic auth and optional header name/value pairs, decodes a
// JSON body into out (if not nil) and returns the status.
func getJSON(ctx context.Context, method, target string, cookies []*http.Cookie, user, pass string, body any, out any, headers ...string) int {
	status, err := getJSONE(ctx, method, target, cookies, user, pass, body, out, headers...)
	Expect(err).NotTo(HaveOccurred())
	return status
}

// getJSONE is getJSON returning its error, for conditions inside Eventually (a transport error there must retry)
func getJSONE(ctx context.Context, method, target string, cookies []*http.Cookie, user, pass string, body any, out any, headers ...string) (int, error) {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := insecureClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, err
	}
	// A server error's body is its only trace once the run ends (a release's Kargo answered 500 with nothing logged)
	if resp.StatusCode >= 500 {
		fmt.Fprintf(GinkgoWriter, "%s %s: %d: %.2000s\n", method, target, resp.StatusCode, raw)
	}
	_, refused := out.(*refusal)
	if out != nil && (resp.StatusCode < 300) != refused {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, fmt.Errorf("%s %s: %w: %s", method, target, err, raw)
		}
	}
	return resp.StatusCode, nil
}

// refusal is what getJSON reads from an answer that is not a success: why the API refused
type refusal struct {
	Message string `json:"message"`
}

// waitForIdentityStack blocks until a fresh sandbox has synced Kanidm and the smoke client, because the
// identity tests run before the smoke tests that would otherwise wait for them.
func waitForIdentityStack(ctx context.Context) {
	Eventually(ctx, func() bool {
		_, err := kube.Kubectl(ctx, "kanidm", "get", "secret", "smoke-kanidm-oauth2-credentials", "-o", "name")
		return err == nil && getOK(ctx, insecureClient, kanidmURL+"/oauth2/openid/smoke/.well-known/openid-configuration") == nil
	}).WithTimeout(20*time.Minute).WithPolling(15*time.Second).Should(BeTrue(), "Kanidm is not ready")
}

func smokeClientSecret(ctx context.Context) string {
	return string(waitForSecret(ctx, "kanidm", "smoke-kanidm-oauth2-credentials")["CLIENT_SECRET"])
}

// waitForSecret waits for a Secret that an operator creates (kaniop client credentials) and returns its data.
func waitForSecret(ctx context.Context, namespace, name string) map[string][]byte {
	var secret struct {
		Data map[string][]byte `json:"data"`
	}
	Eventually(ctx, func() error {
		return kube.GetJSON(ctx, namespace, &secret, "secret", name)
	}).WithTimeout(20*time.Minute).WithPolling(15*time.Second).Should(Succeed(), "Secret %s/%s does not exist", namespace, name)
	return secret.Data
}

// exchangeCode trades the code for tokens at Kanidm (with the PKCE verifier) and returns the ID token claims.
func exchangeCode(ctx context.Context, code, secret, verifier string) map[string]any {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {smokeRedirect}, "code_verifier": {verifier}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, kanidmURL+"/oauth2/token", strings.NewReader(form.Encode()))
	Expect(err).NotTo(HaveOccurred())
	req.SetBasicAuth("smoke", secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := insecureClient.Do(req)
	Expect(err).NotTo(HaveOccurred())
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	Expect(resp.StatusCode).To(Equal(http.StatusOK), "token exchange: %s", raw)

	var tokens struct {
		IDToken string `json:"id_token"`
	}
	Expect(json.Unmarshal(raw, &tokens)).To(Succeed())
	parts := strings.Split(tokens.IDToken, ".")
	Expect(parts).To(HaveLen(3))
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	Expect(err).NotTo(HaveOccurred())
	var claims map[string]any
	Expect(json.Unmarshal(payload, &claims)).To(Succeed())
	return claims
}
