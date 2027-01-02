package offline

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Lock file maintenance (the nodes' flake.lock among them, G11) runs only inside its schedule, read by Renovate's own
// code at a Monday run's start and near its end: "before 5am on monday" never matched the 05:00 run, so no lock file
// pull request ever opened (G11's final review)
func TestRenovateLockMaintenanceInRun(t *testing.T) {
	minute, hours, loc := renovateLocalRuns(t)
	timezone := loc.String()
	script := `const path = require("path"), fs = require("fs");
const pkg = path.join(path.dirname(fs.realpathSync(process.argv[1])), "..", "lib", "node_modules", "renovate");
const json5 = require(require.resolve("json5", {paths: [pkg]}));
const schedule = json5.parse(fs.readFileSync("renovate.json5", "utf8")).lockFileMaintenance.schedule;
(async () => {
  const at = JSON.parse(process.argv[2]), timezone = process.argv[3], result = {};
  for (const iso of at) {
    Date.now = () => Date.parse(iso);
    const { isScheduledNow } = await import(path.join(pkg, "dist/workers/repository/update/branch/schedule.js"));
    result[iso] = isScheduledNow({ schedule, timezone });
  }
  console.log(JSON.stringify(result));
})();`
	bin, err := exec.LookPath("renovate")
	require.NoError(t, err)
	// 2026-11-30 is a Monday; a run ends within the workflow's timeout (55 minutes)
	var runs [][]string
	var at []string
	for _, hour := range hours {
		start := time.Date(2026, 11, 30, hour, minute, 0, 0, loc)
		var run []string
		for _, after := range []time.Duration{0, 30 * time.Minute, 54 * time.Minute} {
			run = append(run, start.Add(after).Format(time.RFC3339))
		}
		runs = append(runs, run)
		at = append(at, run...)
	}
	arg, err := json.Marshal(at)
	require.NoError(t, err)
	cmd := exec.Command("node", "-e", script, bin, string(arg), timezone)
	cmd.Dir = repo.Root()
	cmd.Env = append(os.Environ(), "LOG_LEVEL=fatal")
	out, err := cmd.Output()
	require.NoError(t, err, string(out))
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	result := map[string]bool{}
	require.NoError(t, json.Unmarshal([]byte(lines[len(lines)-1]), &result), string(out))
	// At least one Monday run lies wholly inside the window (the others may fall outside it)
	inside := 0
	for _, run := range runs {
		whole := true
		for _, iso := range run {
			whole = whole && result[iso]
		}
		if whole {
			inside++
		}
	}
	assert.Positive(t, inside, "no Monday run (%v) lies wholly inside lock file maintenance's window", hours)
}

// Each new pull request runs a GitHub Actions sandbox (about an hour): Renovate runs at night, at least two hours apart,
// so no two of its sandboxes start together, nor during the day's work (the limits: TestRenovateLimits)
func TestRenovateRunsSpaced(t *testing.T) {
	t.Parallel()
	_, local, _ := renovateLocalRuns(t)
	var hours []int
	for _, hour := range local {
		assert.True(t, hour >= 22 || hour < 6, "run at %d is not at night", hour)
		hours = append(hours, (hour+24-12)%24) // from noon, so the night's hours sort in order
	}
	slices.Sort(hours)
	for i := 1; i < len(hours); i++ {
		assert.GreaterOrEqual(t, hours[i]-hours[i-1], 2, "runs %v less than two hours apart", local)
	}
}

// Renovate finds what this repository pins: every app file's images (but our own registry's), the app-template chart in each of the root
// values files, and the flake's inputs (renovate --platform=local, extraction only: no network, no token)
func TestRenovateManagers(t *testing.T) {
	t.Parallel()
	report := filepath.Join(t.TempDir(), "extract.json")
	cmd := exec.Command("renovate", "--report-type=file", "--report-path="+report)
	cmd.Dir = repo.Root()
	cmd.Env = append(os.Environ(), "LOG_LEVEL=warn", "RENOVATE_PLATFORM=local", "RENOVATE_DRY_RUN=extract",
		"RENOVATE_ONBOARDING=false", "RENOVATE_REQUIRE_CONFIG=optional")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	raw, err := os.ReadFile(report)
	require.NoError(t, err)
	var extract struct {
		Repositories map[string]struct {
			PackageFiles map[string][]struct {
				PackageFile string `json:"packageFile"`
				Deps        []struct {
					DepName      string `json:"depName"`
					CurrentValue string `json:"currentValue"`
				} `json:"deps"`
			} `json:"packageFiles"`
		} `json:"repositories"`
	}
	require.NoError(t, json.Unmarshal(raw, &extract))
	deps := map[string]map[string]string{} // package file → dependency → version
	found := map[string]int{}              // package file and dependency → how many times
	managers := map[string]bool{}
	for _, repo := range extract.Repositories {
		for manager, files := range repo.PackageFiles {
			managers[manager] = true
			for _, f := range files {
				if deps[f.PackageFile] == nil {
					deps[f.PackageFile] = map[string]string{}
				}
				for _, d := range f.Deps {
					deps[f.PackageFile][d.DepName] = d.CurrentValue
					found[f.PackageFile+" "+d.DepName]++
				}
			}
		}
	}

	apps, err := filepath.Glob(repo.Root() + "/apps/*.yaml")
	require.NoError(t, err)
	for _, app := range apps {
		// A templated repository is our own registry (blog), which Renovate cannot look up
		images, err := exec.Command("yq", `[.. | select(has("repository") and has("tag")) | .repository | select(test("[{]") | not)] | .[]`, app).CombinedOutput()
		require.NoError(t, err, string(images))
		file := strings.TrimPrefix(app, repo.Root()+"/")
		for _, image := range strings.Fields(string(images)) {
			assert.Contains(t, deps[file], image, "%s: image %s is not managed", file, image)
		}
	}
	for _, file := range []string{"system/argocd/values.yaml", "system/argocd/values-dev.yaml"} {
		assert.Contains(t, deps[file], "app-template", "%s: the app-template pin is not managed", file)
	}
	assert.True(t, managers["nix"], "flake.lock is not managed")
	assert.Contains(t, deps["cli/go.mod"], "github.com/onsi/ginkgo/v2", "lab's Go modules are not managed")
	assert.Contains(t, deps["test/go.mod"], "github.com/onsi/ginkgo/v2", "the tests' Go modules are not managed (ignorePaths)")
	for file := range deps {
		assert.NotRegexp(t, `^test/.*(fixtures|testdata)/`, file, "a test's fixture is managed")
	}
	assert.Contains(t, deps, "infra/_modules/metal/flake/flake.nix", "the nodes' flake is not managed")
	// Renovate's own version, in the workflow that runs it, and the workflow's actions
	workflow := deps[".github/workflows/renovate.yaml"]
	assert.Contains(t, workflow, "ghcr.io/renovatebot/renovate", "Renovate's version is not managed")
	assert.Contains(t, deps["platform/renovate/values.yaml"], "ghcr.io/renovatebot/renovate", "our own apps' Renovate is not managed")
	assert.Contains(t, workflow, "renovatebot/github-action")
	assert.Contains(t, workflow, "actions/create-github-app-token")
	assert.Contains(t, deps["infra/_modules/k3d/k3d.yaml"], "rancher/k3s", "the sandbox's k3s is not managed")
	assert.Contains(t, deps["infra/_modules/k3d/main.tf"], "kubernetes-sigs/gateway-api", "the Gateway API CRDs are not managed")
	assert.Contains(t, deps["infra/_modules/k3d/main.tf"], "docker.io/library/registry", "the image caches' registry is not managed")
}

// A Renovate pull request labelled sandbox runs it again when Renovate pushes to it (a rebase, a newer version), so
// its result is never stale; anyone else's new commit still needs the label again. The bot is Renovate's gitAuthor.
func TestRenovateLabelRerun(t *testing.T) {
	types, err := exec.Command("yq", `.on.pull_request.types | join(",")`, repo.Root()+"/.github/workflows/sandbox-label.yaml").CombinedOutput()
	require.NoError(t, err, string(types))
	assert.Equal(t, "labeled,synchronize", strings.TrimSpace(string(types)))
	bot := strings.Fields(renovateGlobal(t)["gitAuthor"].(string))[0]
	workflow, err := os.ReadFile(repo.Root() + "/.github/workflows/sandbox-label.yaml")
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(string(workflow), "'"+bot+"'"), "the job's if and its concurrency group name the bot %s", bot)
}

// Our images in zot (registry.{{ .Values.global.baseDomain }}/<app>) move on Kargo's road, not Renovate's
// (docs/superpowers/specs/2026-11-18-app-delivery-design.md): a rule turns them off, matching the name as app files
// write it, so no domain is needed
func TestRenovateSkipsOurRegistry(t *testing.T) {
	script := `const path = require("path"), fs = require("fs");
const pkg = path.join(path.dirname(fs.realpathSync(process.argv[1])), "..", "lib", "node_modules", "renovate");
const json5 = require(require.resolve("json5", {paths: [pkg]}));
console.log(JSON.stringify(json5.parse(fs.readFileSync("renovate.json5", "utf8")).packageRules || []));`
	bin, err := exec.LookPath("renovate")
	require.NoError(t, err)
	cmd := exec.Command("node", "-e", script, bin)
	cmd.Dir = repo.Root()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	var rules []struct {
		MatchPackageNames []string `json:"matchPackageNames"`
		Enabled           *bool    `json:"enabled"`
	}
	require.NoError(t, json.Unmarshal(out, &rules))
	// lab's image too: pinned by digest alone and bumped by hand, its lookup of `latest` failed at every run
	for _, ours := range []string{"registry.{{ .Values.global.baseDomain }}/blog", "ghcr.io/duongle-steven/homelab-lab"} {
		matched := false
		for _, r := range rules {
			for _, name := range r.MatchPackageNames {
				if strings.HasPrefix(name, "/") && strings.HasSuffix(name, "/") &&
					regexp.MustCompile(strings.Trim(name, "/")).MatchString(ours) && r.Enabled != nil && !*r.Enabled {
					matched = true
				}
				assert.NotContains(t, name, "hoangduong", "no domain in Renovate's config")
			}
		}
		assert.True(t, matched, "no rule disables %s", ours)
	}
	assert.False(t, regexp.MustCompile(`^registry\.\{\{`).MatchString("ghcr.io/renovatebot/renovate"))
}

// The Nix example in the docs moves by hand: its nixpkgs and home-manager releases go in pairs, and the Intel Macs' stay
// at 26.05, the last release that supports them (docs/how-to/install/machines-with-nix.md)
func TestRenovateLeavesNixExample(t *testing.T) {
	script := `const path = require("path"), fs = require("fs");
const pkg = path.join(path.dirname(fs.realpathSync(process.argv[1])), "..", "lib", "node_modules", "renovate");
const json5 = require(require.resolve("json5", {paths: [pkg]}));
console.log(JSON.stringify(json5.parse(fs.readFileSync("renovate.json5", "utf8")).packageRules || []));`
	bin, err := exec.LookPath("renovate")
	require.NoError(t, err)
	cmd := exec.Command("node", "-e", script, bin)
	cmd.Dir = repo.Root()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	var rules []struct {
		MatchFileNames []string `json:"matchFileNames"`
		Enabled        *bool    `json:"enabled"`
	}
	require.NoError(t, json.Unmarshal(out, &rules))
	off := false
	for _, r := range rules {
		if len(r.MatchFileNames) == 1 && r.MatchFileNames[0] == "docs/how-to/install/nix-example/**" {
			off = r.Enabled != nil && !*r.Enabled
		}
	}
	assert.True(t, off, "no rule turns Renovate off for the example")
	assert.DirExists(t, repo.Root()+"/docs/how-to/install/nix-example", "the rule's directory")
}

// The nodes' flake lock is bumped in a pull request of its own (G11, docs/superpowers/specs/2026-11-27-node-patches-design.md):
// a node bump that breaks holds no other lock file back, and it takes no sandbox label, since the sandbox runs no node
func TestRenovateNodeLockApart(t *testing.T) {
	script := `const path = require("path"), fs = require("fs");
const pkg = path.join(path.dirname(fs.realpathSync(process.argv[1])), "..", "lib", "node_modules", "renovate");
const json5 = require(require.resolve("json5", {paths: [pkg]}));
console.log(JSON.stringify(json5.parse(fs.readFileSync("renovate.json5", "utf8")).packageRules || []));`
	bin, err := exec.LookPath("renovate")
	require.NoError(t, err)
	cmd := exec.Command("node", "-e", script, bin)
	cmd.Dir = repo.Root()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	var rules []struct {
		MatchFileNames   []string  `json:"matchFileNames"`
		MatchUpdateTypes []string  `json:"matchUpdateTypes"`
		BranchTopic      string    `json:"branchTopic"`
		Labels           *[]string `json:"labels"`
		AddLabels        []string  `json:"addLabels"`
	}
	require.NoError(t, json.Unmarshal(out, &rules))
	found := false
	for _, r := range rules {
		if len(r.MatchFileNames) == 1 && r.MatchFileNames[0] == "infra/_modules/metal/flake/**" {
			found = true
			assert.Equal(t, []string{"lockFileMaintenance"}, r.MatchUpdateTypes)
			assert.Equal(t, "lock-file-maintenance-nodes", r.BranchTopic, "a branch of its own")
			require.NotNil(t, r.Labels, "labels: [] drops the global sandbox label")
			assert.Empty(t, *r.Labels)
			assert.Empty(t, r.AddLabels)
		}
	}
	assert.True(t, found, "no rule for infra/_modules/metal/flake/**")
}

// renovateJSON5 is renovate.json5 parsed with Renovate's own json5
func renovateJSON5(t *testing.T) map[string]any {
	t.Helper()
	return readJSON5(t, "renovate.json5")
}

// readJSON5 parses a JSON5 file of the repository with Renovate's own json5
func readJSON5(t *testing.T, file string) map[string]any {
	t.Helper()
	script := `const path = require("path"), fs = require("fs");
const pkg = path.join(path.dirname(fs.realpathSync(process.argv[1])), "..", "lib", "node_modules", "renovate");
const json5 = require(require.resolve("json5", {paths: [pkg]}));
console.log(JSON.stringify(json5.parse(fs.readFileSync(process.argv[2], "utf8"))));`
	bin, err := exec.LookPath("renovate")
	require.NoError(t, err)
	cmd := exec.Command("node", "-e", script, bin, file)
	cmd.Dir = repo.Root()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	config := map[string]any{}
	require.NoError(t, json.Unmarshal(out, &config))
	return config
}

// Each Renovate pull request runs a GitHub Actions sandbox (label sandbox), and GitHub disabled this fork's workflows
// once: three open (the nodes' lock and the areas' groups), one new a run, the runs three hours apart at night
// (TestRenovateRunsSpaced), so its sandboxes run at night and seldom together. The nodes' lock goes first (NodePackagesStale
// fires after 14 days), then the group of minors and patches, then the majors
func TestRenovateLimits(t *testing.T) {
	config := renovateJSON5(t)
	assert.EqualValues(t, 3, config["prConcurrentLimit"])
	assert.EqualValues(t, 1, config["prHourlyLimit"])
	priority := map[string]float64{}
	rules, _ := config["packageRules"].([]any)
	for _, r := range rules {
		rule, _ := r.(map[string]any)
		if p, ok := rule["prPriority"].(float64); ok {
			if topic, _ := rule["branchTopic"].(string); topic != "" {
				priority[topic] = p
			}
			if slug, _ := rule["groupSlug"].(string); slug != "" {
				priority[slug] = p
			}
		}
	}
	require.Contains(t, priority, "lock-file-maintenance-nodes")
	require.Contains(t, priority, "all-minor-patch")
	assert.Greater(t, priority["lock-file-maintenance-nodes"], priority["all-minor-patch"])
	assert.Greater(t, priority["all-minor-patch"], 0.0, "majors keep the default 0")
}

// ghcr.io answered Renovate's anonymous tag lookups with 429 on every run after the first deploy (2026-12-11 to 13), and
// a 429 on an image's auth probe aborts the whole repository (no pull request at all): Renovate asks ghcr.io two at a
// time, two a second. Not with the App's token (RENOVATE_X_GITHUB_HOST_RULES): Renovate's own docs keep it
// experimental because it fails with App tokens, and a refused token silently drops every ghcr.io image's updates
func TestRenovateGHCR(t *testing.T) {
	config := renovateJSON5(t)
	rules, _ := config["hostRules"].([]any)
	var ghcr map[string]any
	for _, r := range rules {
		if rule, ok := r.(map[string]any); ok && rule["matchHost"] == "ghcr.io" {
			ghcr = rule
		}
	}
	require.NotNil(t, ghcr, "no hostRule for ghcr.io")
	assert.EqualValues(t, 2, ghcr["concurrentRequestLimit"])
	assert.EqualValues(t, 2, ghcr["maxRequestsPerSecond"])
	assert.Nil(t, ghcr["password"], "no credential in the repository")
}

// backstage/.yarnrc.yml's npmMinimalAgeGate quarantines a version younger than the gate (its preapproved packages
// excepted), so yarn refuses a Renovate update to it and the lock file error aborts the whole run: no other pull
// request, no Dependency Dashboard (2026-12-18). Renovate waits as long for the same packages
func TestRenovateFollowsYarnAgeGate(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(repo.Root(), "backstage", ".yarnrc.yml"))
	require.NoError(t, err)
	var yarnrc struct {
		Gate        string   `yaml:"npmMinimalAgeGate"`
		Preapproved []string `yaml:"npmPreapprovedPackages"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &yarnrc))
	days, ok := strings.CutSuffix(yarnrc.Gate, "d")
	require.True(t, ok, "npmMinimalAgeGate in days: %q", yarnrc.Gate)

	script := `const path = require("path"), fs = require("fs");
const pkg = path.join(path.dirname(fs.realpathSync(process.argv[1])), "..", "lib", "node_modules", "renovate");
const json5 = require(require.resolve("json5", {paths: [pkg]}));
console.log(JSON.stringify(json5.parse(fs.readFileSync("renovate.json5", "utf8"))));`
	bin, err := exec.LookPath("renovate")
	require.NoError(t, err)
	cmd := exec.Command("node", "-e", script, bin)
	cmd.Dir = repo.Root()
	out, err := cmd.Output()
	require.NoError(t, err, string(out))
	var config struct {
		PackageRules []struct {
			MatchFileNames    []string `json:"matchFileNames"`
			MatchManagers     []string `json:"matchManagers"`
			MatchPackageNames []string `json:"matchPackageNames"`
			MinimumReleaseAge string   `json:"minimumReleaseAge"`
		} `json:"packageRules"`
	}
	require.NoError(t, json.Unmarshal(out, &config))
	var excluded []string
	for _, p := range yarnrc.Preapproved {
		excluded = append(excluded, "!"+p)
	}
	found := false
	for _, r := range config.PackageRules {
		if r.MinimumReleaseAge == "" || !slices.Contains(r.MatchFileNames, "backstage/**") {
			continue
		}
		found = true
		assert.Equal(t, days+" days", r.MinimumReleaseAge, "Renovate waits as long as yarn's gate")
		assert.Equal(t, []string{"npm"}, r.MatchManagers)
		assert.ElementsMatch(t, excluded, r.MatchPackageNames, "yarn's preapproved packages wait for nothing")
	}
	assert.True(t, found, "a packageRule on backstage/** sets minimumReleaseAge")
}

// The GitHub App reads commit statuses and cannot write them (its token lives in a pod, and a release's proof is a
// commit status), so Renovate sets none: a refused status aborted the whole run (renovate/stability-days, 2026-12-18). An artifact error
// still shows in its pull request's comment
func TestRenovateSetsNoStatus(t *testing.T) {
	t.Parallel()
	script := `const path = require("path"), fs = require("fs");
const pkg = path.join(path.dirname(fs.realpathSync(process.argv[1])), "..", "lib", "node_modules", "renovate");
const json5 = require(require.resolve("json5", {paths: [pkg]}));
console.log(JSON.stringify(json5.parse(fs.readFileSync("renovate.json5", "utf8")).statusCheckWhen ?? {}));`
	bin, err := exec.LookPath("renovate")
	require.NoError(t, err)
	cmd := exec.Command("node", "-e", script, bin)
	cmd.Dir = repo.Root()
	out, err := cmd.Output()
	require.NoError(t, err, string(out))
	var when map[string]string
	require.NoError(t, json.Unmarshal(out, &when))
	for _, check := range []string{"artifactError", "configValidation", "mergeConfidence", "minimumReleaseAge"} {
		assert.Equal(t, "never", when[check], "statusCheckWhen.%s", check)
	}
}

// Every pull request runs a GitHub Actions sandbox (label sandbox): digest-only bumps ride in the minors' group
// rather than one pull request each (three on 2026-12-18)
func TestRenovateGroupsDigests(t *testing.T) {
	t.Parallel()
	script := `const path = require("path"), fs = require("fs");
const pkg = path.join(path.dirname(fs.realpathSync(process.argv[1])), "..", "lib", "node_modules", "renovate");
const json5 = require(require.resolve("json5", {paths: [pkg]}));
const rules = json5.parse(fs.readFileSync("renovate.json5", "utf8")).packageRules;
console.log(JSON.stringify(rules.find((r) => r.groupSlug === "all-minor-patch")?.matchUpdateTypes ?? []));`
	bin, err := exec.LookPath("renovate")
	require.NoError(t, err)
	cmd := exec.Command("node", "-e", script, bin)
	cmd.Dir = repo.Root()
	out, err := cmd.Output()
	require.NoError(t, err, string(out))
	var types []string
	require.NoError(t, json.Unmarshal(out, &types))
	assert.ElementsMatch(t, []string{"minor", "patch", "digest"}, types)
}

// renovateRuleUpdate is one update as Renovate's package rules see it
type renovateRuleUpdate struct {
	PackageFile string `json:"packageFile"`
	Manager     string `json:"manager"`
	DepName     string `json:"depName"`
	UpdateType  string `json:"updateType"`
}

// renovateRules runs Renovate's own applyPackageRules on renovate.json5 for each update and returns what it sets
func renovateRules(t *testing.T, updates []renovateRuleUpdate) []map[string]any {
	t.Helper()
	in, err := json.Marshal(updates)
	require.NoError(t, err)
	script := `const path = require("path"), fs = require("fs");
const pkg = path.join(path.dirname(fs.realpathSync(process.argv[1])), "..", "lib", "node_modules", "renovate");
const json5 = require(require.resolve("json5", {paths: [pkg]}));
const config = json5.parse(fs.readFileSync("renovate.json5", "utf8"));
(async () => {
  const { applyPackageRules } = await import(path.join(pkg, "dist/util/package-rules/index.js"));
  const out = [];
  for (const u of JSON.parse(process.argv[2])) {
    const r = await applyPackageRules({ ...config, ...u, packageName: u.depName });
    out.push({ groupSlug: r.groupSlug ?? "", dependencyDashboardApproval: !!r.dependencyDashboardApproval,
      minimumReleaseAge: r.minimumReleaseAge ?? "", labels: [...(r.labels ?? []), ...(r.addLabels ?? [])],
      commands: r.postUpgradeTasks?.commands ?? [], fileFilters: r.postUpgradeTasks?.fileFilters ?? [],
      executionMode: r.postUpgradeTasks?.executionMode ?? "", enabled: r.enabled !== false });
  }
  console.log(JSON.stringify(out));
})();`
	bin, err := exec.LookPath("renovate")
	require.NoError(t, err)
	cmd := exec.Command("node", "-e", script, bin, string(in))
	cmd.Dir = repo.Root()
	cmd.Env = append(os.Environ(), "LOG_LEVEL=fatal")
	out, err := cmd.Output()
	require.NoError(t, err, string(out))
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var got []map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[len(lines)-1]), &got), string(out))
	require.Len(t, got, len(updates))
	return got
}

// Renovate's own package rules (applyPackageRules) put each minor, patch and digest in its area's group, so a failure
// holds back only its area (the one group of 2026-12-18 failed five checks at once); a major opens only once its box is
// ticked in the Dependency Dashboard (it needs work by hand, and would hold a slot failing until then)
func TestRenovateGroupsByArea(t *testing.T) {
	t.Parallel()
	type result struct {
		GroupSlug                   string
		DependencyDashboardApproval bool
		MinimumReleaseAge           string
	}
	type update = renovateRuleUpdate
	cases := []struct {
		update update
		want   result
	}{
		{update{"backstage/package.json", "npm", "@opentelemetry/sdk-node", "minor"}, result{GroupSlug: "backstage", MinimumReleaseAge: "3 days"}},
		{update{"backstage/packages/app/package.json", "npm", "@backstage/cli", "patch"}, result{GroupSlug: "backstage"}},
		{update{"platform/backstage/Chart.yaml", "helmv3", "backstage", "minor"}, result{GroupSlug: "backstage"}},
		{update{"cli/go.mod", "gomod", "github.com/spf13/cobra", "minor"}, result{GroupSlug: "go-modules"}},
		{update{"test/go.mod", "gomod", "k8s.io/utils", "digest"}, result{GroupSlug: "go-modules"}},
		{update{"infra/_modules/backup/versions.tf", "terraform", "cloudflare", "minor"}, result{GroupSlug: "opentofu"}},
		{update{"infra/production/argocd/terragrunt.hcl", "terragrunt", "argocd", "patch"}, result{GroupSlug: "opentofu"}},
		{update{"system/kyverno/Chart.yaml", "helmv3", "kyverno-policies", "minor"}, result{GroupSlug: "kyverno"}},
		{update{"system/cert-manager/Chart.yaml", "helmv3", "cert-manager", "minor"}, result{GroupSlug: "charts"}},
		{update{"platform/forgejo/values.yaml", "helm-values", "code.forgejo.org/forgejo/forgejo", "patch"}, result{GroupSlug: "charts"}},
		{update{"apps/ntfy.yaml", "helm-values", "docker.io/binwiederhier/ntfy", "minor"}, result{GroupSlug: "all-minor-patch"}},
		{update{".github/workflows/checks.yaml", "github-actions", "cachix/install-nix-action", "patch"}, result{GroupSlug: "all-minor-patch"}},
		{update{"cli/Dockerfile", "dockerfile", "docker.io/library/golang", "digest"}, result{GroupSlug: "all-minor-patch"}},
		{update{"infra/_modules/k3d/k3d.yaml", "regex", "rancher/k3s", "patch"}, result{GroupSlug: "k3s"}},
		{update{"backstage/package.json", "npm", "react", "major"}, result{GroupSlug: "backstage-runtime-majors", DependencyDashboardApproval: true, MinimumReleaseAge: "3 days"}},
		{update{"system/loki/Chart.yaml", "helmv3", "loki", "major"}, result{DependencyDashboardApproval: true}},
	}
	var updates []update
	for _, c := range cases {
		updates = append(updates, c.update)
	}
	got := renovateRules(t, updates)
	for i, c := range cases {
		r := result{
			GroupSlug:                   got[i]["groupSlug"].(string),
			DependencyDashboardApproval: got[i]["dependencyDashboardApproval"].(bool),
			MinimumReleaseAge:           got[i]["minimumReleaseAge"].(string),
		}
		assert.Equal(t, c.want, r, "%s %s (%s) in %s", c.update.UpdateType, c.update.DepName, c.update.Manager, c.update.PackageFile)
	}
}

// Majors one proof covers come as one Dependency Dashboard box and one pull request; every other major stays alone, and
// all of them still wait for their box
func TestRenovateGroupsMajors(t *testing.T) {
	t.Parallel()
	type update = renovateRuleUpdate
	cases := []struct {
		update update
		group  string
	}{
		{update{".github/workflows/checks.yaml", "github-actions", "cachix/install-nix-action", "major"}, "ci-majors"},
		{update{".github/workflows/checks.yaml", "github-actions", "ubuntu", "major"}, "ci-majors"},
		{update{"backstage/package.json", "npm", "prettier", "major"}, "backstage-tooling-majors"},
		{update{"backstage/packages/app/package.json", "npm", "@testing-library/react", "major"}, "backstage-tooling-majors"},
		{update{"backstage/package.json", "npm", "typescript", "major"}, ""},
		{update{"backstage/package.json", "npm", "jsdom", "major"}, "backstage-runtime-majors"},
		{update{"backstage/packages/app/package.json", "npm", "react", "major"}, "backstage-runtime-majors"},
		{update{"backstage/packages/app/package.json", "npm", "@mui/material", "major"}, "backstage-runtime-majors"},
		{update{"backstage/packages/backend/package.json", "npm", "@backstage/plugin-catalog-node", "major"}, "backstage-runtime-majors"},
		{update{"backstage/Dockerfile", "dockerfile", "node", "major"}, "backstage-runtime-majors"},
		{update{"backstage/package.json", "npm", "node", "major"}, "backstage-runtime-majors"},
		// Alone: a data migration, a chart's own breaking changes, an API rewrite, the nodes' NixOS
		{update{"platform/cloudnative-pg/values.yaml", "helm-values", "ghcr.io/cloudnative-pg/postgresql", "major"}, ""},
		{update{"system/loki/Chart.yaml", "helmv3", "loki", "major"}, ""},
		{update{"cli/go.mod", "gomod", "github.com/bmatcuk/doublestar/v4", "major"}, ""},
		{update{"infra/_modules/metal/flake/flake.nix", "nix", "nixpkgs", "major"}, ""},
	}
	var updates []update
	for _, c := range cases {
		updates = append(updates, c.update)
	}
	got := renovateRules(t, updates)
	for i, c := range cases {
		desc := fmt.Sprintf("major %s (%s) in %s", c.update.DepName, c.update.Manager, c.update.PackageFile)
		assert.Equal(t, c.group, got[i]["groupSlug"], desc)
		assert.Equal(t, true, got[i]["dependencyDashboardApproval"], desc+": waits for its box")
	}
}

// HCL 2 is another language than the HCL 1 OpenBao's configuration is written in: its major is never offered, and the
// 1.x releases are
func TestRenovateKeepsHCL1(t *testing.T) {
	t.Parallel()
	got := renovateRules(t, []renovateRuleUpdate{
		{"cli/go.mod", "gomod", "github.com/hashicorp/hcl", "major"},
		{"cli/go.mod", "gomod", "github.com/hashicorp/hcl", "minor"},
	})
	assert.Equal(t, false, got[0]["enabled"])
	assert.Equal(t, true, got[1]["enabled"])
}

// A major's pull request runs the basic checks (they list what breaks) but no sandbox until someone, having read its
// changelog and fixed what it needs, adds the label; minors and patches keep the label, so their sandbox runs at once
func TestRenovateMajorsWaitForSandbox(t *testing.T) {
	t.Parallel()
	got := renovateRules(t, []renovateRuleUpdate{
		{"system/loki/Chart.yaml", "helmv3", "loki", "major"},
		{"system/loki/Chart.yaml", "helmv3", "loki", "minor"},
	})
	assert.ElementsMatch(t, []any{"major"}, got[0]["labels"], "a major: no sandbox label")
	assert.Contains(t, got[1]["labels"], "sandbox", "a minor keeps its sandbox")
}

// A pull request that bumps a chart arrives with what the basic checks would fail on (the check crds,
// TestTrivyOperatorRender): Renovate runs scripts/renovate-post-upgrade on the branch and commits its files. Only
// that command is allowed, and it pins the tools Renovate's image lacks to the dev shell's versions
func TestRenovatePostUpgradeTasks(t *testing.T) {
	t.Parallel()
	got := renovateRules(t, []renovateRuleUpdate{
		{"system/cert-manager/Chart.yaml", "helmv3", "cert-manager", "minor"},
		{"system/trivy-operator/values.yaml", "helm-values", "aquasec/trivy", "patch"},
		{"platform/forgejo/Chart.yaml", "helmv3", "forgejo", "major"},
		{"apps/ntfy.yaml", "helm-values", "docker.io/binwiederhier/ntfy", "minor"},
		{"cli/go.mod", "gomod", "github.com/spf13/cobra", "minor"},
	})
	for i, want := range []bool{true, true, true, false, false} {
		cmds, _ := got[i]["commands"].([]any)
		if !want {
			assert.Empty(t, cmds, "update %d runs no task", i)
			continue
		}
		assert.Equal(t, []any{"scripts/renovate-post-upgrade"}, cmds, "update %d", i)
		assert.ElementsMatch(t, []any{"system/crds/**", "system/trivy-operator/values*.yaml",
			"docs/reference/generated/alerts.md", "docs/reference/generated/values/**"}, got[i]["fileFilters"], "update %d", i)
		assert.Equal(t, "branch", got[i]["executionMode"], "update %d", i)
	}
	assert.Equal(t, []any{"^scripts/renovate-post-upgrade$"}, renovateGlobal(t)["allowedCommands"])
	// The script's Helm is the dev shell's (nix/helm.nix: Argo CD's), its yq the dev shell's
	script, err := os.ReadFile(filepath.Join(repo.Root(), "scripts/renovate-post-upgrade"))
	require.NoError(t, err)
	helm, err := os.ReadFile(filepath.Join(repo.Root(), "nix/helm.nix"))
	require.NoError(t, err)
	helmVersion := regexp.MustCompile(`version = "([^"]+)"`).FindSubmatch(helm)
	require.NotNil(t, helmVersion)
	assert.Contains(t, string(script), "helm_version="+string(helmVersion[1]))
	yq, err := exec.Command("yq", "--version").CombinedOutput()
	require.NoError(t, err, string(yq))
	assert.Contains(t, string(script), "yq_version="+regexp.MustCompile(`\d+\.\d+\.\d+`).FindString(string(yq)))
	// Its Go too, which runs lab for the CRD lists and the pages read from charts
	goVersion, err := exec.Command("go", "env", "GOVERSION").CombinedOutput()
	require.NoError(t, err, string(goVersion))
	assert.Contains(t, string(script), "go_version="+strings.TrimPrefix(strings.TrimSpace(string(goVersion)), "go")+"\n")
	assert.Contains(t, string(script), "lab crds generate\n")
	assert.Contains(t, string(script), "lab docs generate --only values,alerts\n")
}
