package offline

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/test/internal/identity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// docs/superpowers/specs/2026-12-02-kanidm-passkey-design.md: the tests' software passkey
func TestNewPasskey(t *testing.T) {
	c := identity.NewPasskey()
	der, err := base64.RawURLEncoding.DecodeString(c.PrivateKey)
	require.NoError(t, err)
	key, err := x509.ParsePKCS8PrivateKey(der)
	require.NoError(t, err)
	ec, ok := key.(*ecdsa.PrivateKey)
	require.True(t, ok, "an ECDSA key")
	assert.Equal(t, elliptic.P256(), ec.Curve)
	id, err := base64.RawURLEncoding.DecodeString(c.CredentialID)
	require.NoError(t, err)
	assert.Len(t, id, 32)
	assert.True(t, c.IsPasskey())
	other := identity.NewPasskey()
	assert.NotEqual(t, c.CredentialID, other.CredentialID)
	assert.NotEqual(t, c.PrivateKey, other.PrivateKey)
}

// A sandbox built before passkeys stored a password and a TOTP secret: those must read as no passkey, so they are replaced
func TestOldCredentialsAreNotPasskeys(t *testing.T) {
	var c identity.Credentials
	require.NoError(t, json.Unmarshal([]byte(`{"password":"x","totpSecret":"Y","algorithm":"sha1","digits":6,"period":30}`), &c))
	assert.False(t, c.IsPasskey())
}

func TestAttest(t *testing.T) {
	c := identity.NewPasskey()
	options := `{"rp":{"id":"idm.example","name":"x"},"user":{"id":"dXNlcg","name":"u","displayName":"u"},"challenge":"Y2hhbGxlbmdl","pubKeyCredParams":[{"type":"public-key","alg":-7}]}`
	raw, err := c.Attest([]byte(options), "https://idm.example")
	require.NoError(t, err)
	var got struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Response struct {
			ClientDataJSON string `json:"clientDataJSON"`
		} `json:"response"`
	}
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, c.CredentialID, got.ID)
	assert.Equal(t, "public-key", got.Type)
	clientData, err := base64.RawURLEncoding.DecodeString(got.Response.ClientDataJSON)
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"webauthn.create","challenge":"Y2hhbGxlbmdl","origin":"https://idm.example"}`, string(clientData))

	_, err = c.Attest([]byte(`{"rp":{"id":"idm.example"}}`), "https://idm.example")
	assert.Error(t, err, "options without a challenge")
}

// Kanidm refuses a counter that does not grow: browsers started in the same second, on later days, or on another
// Ginkgo process (14i runs three) still present counts nobody presented before
func TestSignCounter(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	clock := func() time.Time { return now }
	first := &identity.SignCounter{Now: clock, Lane: 0}
	second := &identity.SignCounter{Now: clock, Lane: 1}
	a, b := first.Next(0), second.Next(0)
	assert.NotEqual(t, a, b, "two processes in the same second")
	assert.Greater(t, first.Next(0), a, "grows within a second")
	now = now.Add(10 * time.Second)
	later := first.Next(0)
	assert.Greater(t, later, a)
	// Another process stored a higher count: the next is above it, still in this process's own lane
	floor := second.Next(0) + 100
	above := first.Next(floor)
	assert.Greater(t, above, floor)
	assert.NotEqual(t, above, second.Next(floor), "both lanes above the same floor")
	assert.Equal(t, above%identity.SignLanes, uint32(0))
	// Counts stored before lanes (the clock's seconds) stay below
	assert.Greater(t, (&identity.SignCounter{Now: clock, Lane: 2}).Next(1_797_316_539), uint32(1_797_316_539))
	// A lane past the processes there are room for wraps instead of colliding with nothing
	assert.Equal(t, (&identity.SignCounter{Now: clock, Lane: identity.SignLanes + 3}).Next(0)%identity.SignLanes, uint32(3))
}

func TestIdentityPKCE(t *testing.T) {
	verifier, challenge := identity.PKCEPair()
	assert.Regexp(t, `^[A-Za-z0-9_-]{43,128}$`, verifier)
	sum := sha256.Sum256([]byte(verifier))
	assert.Equal(t, base64.RawURLEncoding.EncodeToString(sum[:]), challenge)
	other, _ := identity.PKCEPair()
	assert.NotEqual(t, verifier, other)
}
