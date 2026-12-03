// Package identity: Kanidm logins for the tests (passkeys, PKCE pairs)
package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/descope/virtualwebauthn"
)

// Credentials of a sandbox test account, stored in a Secret so reruns can log in again: a passkey, since Kanidm
// requires one for every homelab group (docs/superpowers/specs/2026-12-02-kanidm-passkey-design.md)
type Credentials struct {
	CredentialID string `json:"credentialId"` // base64url without padding
	PrivateKey   string `json:"privateKey"`   // PKCS8, base64url without padding
	// Pending: stored before Kanidm's commit, cleared after it; one still pending was never registered
	Pending bool `json:"pending,omitempty"`
	// SignCount is the last sign count a sign-in presented: the next is above it whatever the clock says
	SignCount uint32 `json:"signCount,omitempty"`
}

// IsPasskey reports whether c holds a passkey; a sandbox built before passkeys stored a password and a TOTP secret
func (c Credentials) IsPasskey() bool { return c.CredentialID != "" && c.PrivateKey != "" }

// Usable reports whether c is a passkey Kanidm registered (its enrolment committed)
func (c Credentials) Usable() bool { return c.IsPasskey() && !c.Pending }

// NewPasskey makes a P-256 key and a random credential id
func NewPasskey() Credentials {
	cred := virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2)
	return Credentials{
		CredentialID: base64.RawURLEncoding.EncodeToString(cred.ID),
		PrivateKey:   base64.RawURLEncoding.EncodeToString(cred.Key.Data),
	}
}

// Attest answers Kanidm's passkey registration (the publicKey creation options it sent) as an authenticator holding c
// would: user present and verified, self attestation. It returns the RegisterPublicKeyCredential JSON for passkeyfinish.
func (c Credentials) Attest(creationOptions []byte, origin string) (raw []byte, err error) {
	options, err := virtualwebauthn.ParseAttestationOptions(string(creationOptions))
	if err != nil {
		return nil, err
	}
	id, err := base64.RawURLEncoding.DecodeString(c.CredentialID)
	if err != nil {
		return nil, fmt.Errorf("credential id: %w", err)
	}
	key, err := base64.RawURLEncoding.DecodeString(c.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("private key: %w", err)
	}
	if _, err := x509.ParsePKCS8PrivateKey(key); err != nil {
		return nil, fmt.Errorf("private key: %w", err) // the library panics on a key it cannot parse
	}
	cred := virtualwebauthn.NewCredentialWithImportedKey(virtualwebauthn.KeyTypeEC2, key)
	cred.ID = id
	rp := virtualwebauthn.RelyingParty{ID: options.RelyingPartyID, Name: options.RelyingPartyName, Origin: origin}
	return []byte(virtualwebauthn.CreateAttestationResponse(rp, virtualwebauthn.NewAuthenticator(), cred, *options)), nil
}

// SignCounter gives each browser sign-in the passkey's sign count: Kanidm refuses a count that does not grow, and every
// browser starts from the stored key, so the count follows the clock and grows by one within a second
type SignCounter struct {
	Now  func() time.Time
	last uint32
}

func (s *SignCounter) Next() uint32 {
	s.last = max(uint32(s.Now().Unix()), s.last+1)
	return s.last
}

// PKCEPair returns a random PKCE verifier and its S256 challenge; Kanidm requires PKCE for every client.
func PKCEPair() (string, string) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		panic(err)
	}
	verifier := base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}
