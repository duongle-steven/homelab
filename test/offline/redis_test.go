package offline

import (
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/render"
	"github.com/stretchr/testify/require"
)

// Redis refuses every write once a snapshot fails (stop-writes-on-bgsave-error). Its data directory belongs to the
// image's user redis, so root without capabilities cannot write there: paperless took no document an hour after each
// start, from v0.11.0 to v0.12.0. The queue lives as long as its container, so it snapshots nothing, as that user.
func TestPaperlessRedisNeverStopsWriting(t *testing.T) {
	container := `select(.kind == "Deployment") | .spec.template.spec.containers[] | select(.name == "redis") | `
	args := render.Yq(t, "apps/paperless.yaml", "prod", container+`.args | to_json(0)`)
	require.Equal(t, `["--save",""]`, strings.TrimSpace(args))
	user := render.Yq(t, "apps/paperless.yaml", "prod", container+`.securityContext | pick(["runAsNonRoot", "runAsUser", "runAsGroup"]) | to_json(0)`)
	require.Equal(t, `{"runAsNonRoot":true,"runAsUser":999,"runAsGroup":999}`, strings.TrimSpace(user))
}
