package identity

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPendingClients(t *testing.T) {
	pending, err := PendingClients([]byte(`{"items": [
		{"metadata": {"name": "zot", "namespace": "zot", "generation": 1}, "status": {"conditions": [
			{"type": "Exists", "status": "True", "observedGeneration": 1}, {"type": "ScopeMapUpdated", "status": "True", "observedGeneration": 1}]}},
		{"metadata": {"name": "paperless", "namespace": "paperless", "generation": 1}, "status": {"conditions": [
			{"type": "Exists", "status": "True", "observedGeneration": 1}, {"type": "ScopeMapUpdated", "status": "False", "observedGeneration": 1}]}},
		{"metadata": {"name": "grafana", "namespace": "grafana", "generation": 2}, "status": {"conditions": [
			{"type": "ScopeMapUpdated", "status": "True", "observedGeneration": 1}]}},
		{"metadata": {"name": "matrix", "namespace": "matrix", "generation": 1}}]}`))
	require.NoError(t, err)
	assert.Equal(t, []string{"grafana/grafana (ScopeMapUpdated)", "matrix/matrix (no status yet)", "paperless/paperless (ScopeMapUpdated)"}, pending)

	pending, err = PendingClients([]byte(`{"items": []}`))
	require.NoError(t, err)
	assert.Empty(t, pending, "no client: a run without Kanidm's apps has nothing to wait for")
}
