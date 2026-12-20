package offline

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const renovateWorkflow = ".github/workflows/renovate.yaml"

func renovateWorkflowYq(t *testing.T, expr string) string {
	t.Helper()
	out, err := exec.Command("yq", "-N", expr, filepath.Join(repo.Root(), renovateWorkflow)).CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

// renovateLocalRuns is the workflow's schedule in the homelab's time zone (config.json): the minute, the hours in the
// cron's order, and the zone. GitHub reads a cron in UTC
func renovateLocalRuns(t *testing.T) (int, []int, *time.Location) {
	t.Helper()
	cron := strings.Fields(renovateWorkflowYq(t, `.on.schedule[0].cron`))
	require.Len(t, cron, 5)
	require.Equal(t, []string{"*", "*", "*"}, cron[2:], "a daily schedule")
	zone, err := exec.Command("jq", "-r", ".timezone", filepath.Join(repo.Root(), "infra/production/cluster/config.json")).CombinedOutput()
	require.NoError(t, err, string(zone))
	loc, err := time.LoadLocation(strings.TrimSpace(string(zone)))
	require.NoError(t, err)
	minute, err := strconv.Atoi(cron[0])
	require.NoError(t, err)
	var hours []int
	for _, h := range strings.Split(cron[1], ",") {
		hour, err := strconv.Atoi(h)
		require.NoError(t, err)
		hours = append(hours, time.Date(2026, 11, 30, hour, minute, 0, 0, time.UTC).In(loc).Hour())
	}
	return minute, hours, loc
}

// Renovate runs from GitHub Actions (docs/superpowers/specs/2026-12-18-renovate-actions-design.md): on a schedule, by
// hand, and when a Dependency Dashboard box is ticked; one run at a time, never cancelled; its token from the App's key
// in environment renovate (master only); every action pinned by SHA
func TestRenovateWorkflowTriggers(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "17 16,19,22 * * *", renovateWorkflowYq(t, `.on.schedule[0].cron`))
	assert.Equal(t, "true", renovateWorkflowYq(t, `.on | has("workflow_dispatch")`))
	assert.Equal(t, "edited", renovateWorkflowYq(t, `.on.issues.types | join(",")`))
	// The queue holds Renovate's job only: at workflow level every issue edit's gate-only run (Renovate's own dashboard
	// rewrite among them) would replace a real run waiting behind a running one, GitHub keeping one pending run per
	// group (the final review)
	assert.Equal(t, "false", renovateWorkflowYq(t, `has("concurrency")`))
	assert.Equal(t, "false", renovateWorkflowYq(t, `.jobs.gate | has("concurrency")`))
	assert.Equal(t, "renovate false", renovateWorkflowYq(t, `.jobs.renovate.concurrency.group + " " + (.jobs.renovate.concurrency."cancel-in-progress" | tostring)`))
	assert.Equal(t, "renovate", renovateWorkflowYq(t, `.jobs.renovate.environment`))
	assert.Equal(t, "gate", renovateWorkflowYq(t, `.jobs.renovate.needs`))
	assert.Contains(t, renovateWorkflowYq(t, `.jobs.renovate.if`), "needs.gate.outputs.run == 'true'")
	uses := strings.Fields(renovateWorkflowYq(t, `.. | select(has("uses")) | .uses`))
	require.NotEmpty(t, uses)
	for _, u := range uses {
		assert.Regexp(t, `^[^@]+@[0-9a-f]{40}$`, u, "an action pinned by SHA")
	}
	// The token: this repository only, today's permissions
	token := `.jobs.renovate.steps[] | select(.uses | test("create-github-app-token")) | .with`
	assert.Equal(t, "write write write write read read", renovateWorkflowYq(t, token+` | [."permission-contents", ."permission-pull-requests", ."permission-workflows", ."permission-issues", ."permission-checks", ."permission-statuses"] | join(" ")`))
	assert.Equal(t, "${{ secrets.RENOVATE_APP_PRIVATE_KEY }}", renovateWorkflowYq(t, token+` | ."private-key"`))
	assert.NotEmpty(t, renovateWorkflowYq(t, token+` | .repositories`))
	// Renovate's global settings come from one file, its time zone from config.json
	assert.Equal(t, ".github/renovate-global.json5", renovateWorkflowYq(t, `.jobs.renovate.steps[] | select(.uses | test("renovatebot/github-action")) | .with.configurationFile`))
	assert.Contains(t, renovateWorkflowYq(t, `.jobs.renovate.steps[] | select(has("run")) | .run`), "infra/production/cluster/config.json")
}

// Its runs fall at 23:17, 02:17 and 05:17 in the homelab's time zone, off the hour (ghcr.io refused on the hour) and
// three hours apart, so its sandboxes run at night (TestRenovateLimits)
func TestRenovateWorkflowRunsAtNight(t *testing.T) {
	t.Parallel()
	minute, hours, _ := renovateLocalRuns(t)
	assert.Equal(t, 17, minute)
	assert.Equal(t, []int{23, 2, 5}, hours)
}

// The gate decides whether a run may start: by hand and on schedule always; a dashboard edit only when someone with
// write access ticked a box. Renovate's own edit of the dashboard (a bot, with the App's token, which triggers
// workflows) never runs it again. No switch: the changeover's RENOVATE_ON_ACTIONS went with the cluster's CronJob
func TestRenovateGate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		event, payload, permission, want string
	}{
		{"workflow_dispatch", "dispatch.json", "", "run=true"},
		{"schedule", "schedule.json", "", "run=true"},
		{"issues", "ticked.json", "write", "run=true"},
		{"issues", "ticked.json", "admin", "run=true"},
		{"issues", "ticked.json", "maintain", "run=true"},
		{"issues", "ticked.json", "read", "run=false"},
		{"issues", "ticked.json", "none", "run=false"},
		{"issues", "unticked.json", "admin", "run=false"},
		{"issues", "bot.json", "admin", "run=false"},
		{"issues", "other-issue.json", "admin", "run=false"},
		{"issues", "title-only.json", "admin", "run=false"},
		{"pull_request", "dispatch.json", "admin", "run=false"},
	}
	for _, c := range cases {
		cmd := exec.Command(filepath.Join(repo.Root(), ".github/scripts/renovate-gate"), c.event, filepath.Join(repo.Root(), "test/offline/testdata/renovate-gate", c.payload))
		cmd.Env = append(os.Environ(), "RENOVATE_SENDER_PERMISSION="+c.permission)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		assert.Equal(t, c.want, strings.TrimSpace(string(out)), "%s %s permission=%q", c.event, c.payload, c.permission)
	}
	for _, f := range []string{".github/workflows/renovate.yaml", ".github/scripts/renovate-gate"} {
		raw, err := os.ReadFile(filepath.Join(repo.Root(), f))
		require.NoError(t, err)
		assert.NotContains(t, string(raw), "RENOVATE_ON_ACTIONS", f)
	}
	// The gate matches the dashboard by Renovate's default title
	assert.NotContains(t, renovateJSON5(t), "dependencyDashboardTitle", "renovate-gate's title")
}

// Renovate's global settings: GitHub, this repository only (the workflow names it), no onboarding, a config required,
// tools installed when needed (the nodes' flake.lock needs nix), the repository cache kept between runs, commits as the App
func TestRenovateGlobalConfig(t *testing.T) {
	t.Parallel()
	global := renovateGlobal(t)
	for key, want := range map[string]any{
		"platform": "github", "onboarding": false, "requireConfig": "required", "forkProcessing": "enabled",
		"binarySource": "install", "repositoryCache": "enabled",
	} {
		assert.Equal(t, want, global[key], key)
	}
	assert.Regexp(t, regexp.MustCompile(`^duongle-lab-renovate\[bot\] <\d+\+duongle-lab-renovate\[bot\]@users\.noreply\.github\.com>$`), global["gitAuthor"])
	assert.NotContains(t, global, "autodiscover", "the workflow names the repository")
	assert.Equal(t, "${{ github.repository }}", renovateWorkflowYq(t, `.jobs.renovate.steps[] | select(.uses | test("renovatebot/github-action")) | .env.RENOVATE_REPOSITORIES`))
}

func renovateGlobal(t *testing.T) map[string]any {
	t.Helper()
	return readJSON5(t, ".github/renovate-global.json5")
}
