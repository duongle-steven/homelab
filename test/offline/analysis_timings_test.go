package offline

import (
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// renderField renders a chart for env ("" is production) and returns the yq expression's lines
func renderField(t *testing.T, chart, env, expr string) []string {
	t.Helper()
	cmd := exec.Command("bash", "-o", "pipefail", "-c", `scripts/render-chart "$1" $2 | yq -N "$0"`, expr, chart, env)
	cmd.Dir = repo.Root()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	return strings.Fields(strings.TrimSpace(string(out)))
}

func duration(t *testing.T, s string) time.Duration {
	t.Helper()
	d, err := time.ParseDuration(s)
	require.NoError(t, err, s)
	return d
}

// gateway-success-rate judges a canary from rate() over the Gateways' scrapes: rate() needs two samples inside its
// window, and the first measurement must wait for a full window, or it reads nothing, which passes (AppDelivery
// 2026-11-20). The sandbox shortens all three (14i); production keeps 30 s scrapes, a 1 m window and a 45 s delay
func TestAnalysisTimingsSampleTwice(t *testing.T) {
	window := regexp.MustCompile(`\[([0-9]+[smh])\]`)
	for _, env := range []string{"", "dev"} {
		scrape := renderField(t, "system/istio-system", env,
			`select(.kind == "PodMonitor" and .metadata.name == "gateways") | .spec.podMetricsEndpoints[].interval`)
		require.Len(t, scrape, 1, "env=%q", env)
		metric := func(field string) []string {
			return renderField(t, "system/argo-rollouts", env, `select(.kind == "ClusterAnalysisTemplate" and .metadata.name == "gateway-success-rate") | .spec.metrics[] | select(.name != "canary-responds") | .`+field)
		}
		delays, counts, limits := metric("initialDelay"), metric("count"), metric("failureLimit")
		queries := strings.Join(metric("provider.prometheus.query"), " ")
		windows := window.FindAllStringSubmatch(queries, -1)
		require.NotEmpty(t, windows, "env=%q", env)
		for _, w := range windows {
			assert.GreaterOrEqual(t, duration(t, w[1]), 2*duration(t, scrape[0]), "env=%q: two scrapes inside the rate window", env)
			// Production's 45 s predates the rule and was measured (2026-11-20): only its first measurement can read one
			// scrape, and failureLimit 1 needs two failures, so it stays as it is
			if env == "" {
				continue
			}
			for _, d := range delays {
				assert.GreaterOrEqual(t, duration(t, d), duration(t, w[1]), "env=%q: the first measurement waits a full window", env)
			}
		}
		assert.Equal(t, []string{"4", "4"}, counts, "env=%q: four measurements decide", env)
		assert.Equal(t, []string{"1", "1"}, limits, "env=%q: two failures abort", env)
		if env == "" {
			assert.Equal(t, "30s", scrape[0])
			assert.Equal(t, []string{"45s", "45s"}, delays)
			assert.Equal(t, []string{"20s", "20s"}, metric("interval"))
			assert.Equal(t, "1m", windows[0][1])
		}
	}
}

// delivery-test's canary pauses until the sandbox's background analysis has its verdict, with 30 s to spare: a shorter
// pause would let a failing canary reach 100% before the analysis aborts it (AppDelivery's abort spec)
func TestDeliveryTestPausesOutlastAnalysis(t *testing.T) {
	var paused time.Duration
	for _, p := range renderField(t, "test/fixtures/apps/delivery-test.yaml", "dev",
		`select(.kind == "Rollout") | .spec.strategy.canary.steps[] | select(has("pause")) | .pause.duration`) {
		paused += duration(t, p)
	}
	metric := func(field string) []string {
		return renderField(t, "system/argo-rollouts", "dev", `select(.kind == "ClusterAnalysisTemplate" and .metadata.name == "gateway-success-rate") | .spec.metrics[] | select(.name != "canary-responds") | .`+field)
	}
	count, err := strconv.Atoi(metric("count")[0])
	require.NoError(t, err)
	verdict := duration(t, metric("initialDelay")[0]) + time.Duration(count-1)*duration(t, metric("interval")[0])
	assert.GreaterOrEqual(t, paused, verdict+30*time.Second, "the canary's pauses end before the analysis decides")
}
