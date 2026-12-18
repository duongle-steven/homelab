package offline

import (
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/stretchr/testify/assert"
)

// Kanidm accepts only an exact redirect URL, and tuwunel 2.1 sends its identity provider's callback to
// /_tuwunel/sso/callback/<client_id> (MSC2324): the client registers that path, or every sign-in ends in Kanidm's
// InvalidState (the sandbox, 2026-12-18)
func TestMatrixRedirectURL(t *testing.T) {
	q := func(expr string) string { return render.Yq(t, "apps/matrix.yaml", "", expr) }
	assert.Equal(t, "/_tuwunel/sso/callback/matrix",
		q(`select(.kind == "KanidmOAuth2Client") | .spec.redirectUrl[] | sub("^https://matrix\\.[^/]+", "")`))
}
