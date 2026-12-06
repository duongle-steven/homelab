package scope

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// memoryConfig is deployConfig with estimates: the core 1Gi, metrics 2Gi, the others 1Gi each, and a budget of 5Gi
func memoryConfig() Config {
	c := deployConfig()
	c.Memory = Memory{Budget: "5Gi", Core: "1Gi"}
	for name, g := range c.DeployGroups {
		g.Memory = "1Gi"
		if name == "metrics" {
			g.Memory = "2Gi"
		}
		c.DeployGroups[name] = g
	}
	return c
}

func TestEstimate(t *testing.T) {
	c := memoryConfig()
	if got, want := c.Estimate([]string{"metrics", "observability"}), int64(4<<30); got != want {
		t.Fatalf("Estimate = %d, want %d", got, want)
	}
	if got := GiB(c.Estimate(nil)); got != "1.0Gi" {
		t.Fatalf("the core alone = %s, want 1.0Gi", got)
	}
}

// The logs specs (metrics and observability: 4Gi) and BackupRestore (backup and git: 3Gi) together pass 5Gi: two runs;
// logs alone also selects SecurityLogsK3sExec (security-logs && logs)
func TestSplit(t *testing.T) {
	got := memoryConfig().Split("logs || security-logs || backup-restore", testSpecs(), nil)
	want := []Batch{
		{Filter: "logs", Groups: []string{"metrics", "observability"}, Bytes: 4 << 30},
		{Filter: "backup-restore", Groups: []string{"backup", "git"}, Bytes: 3 << 30},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Split = %+v, want %+v", got, want)
	}
}

// Every run carries the base groups (a changed component's, --apps)
func TestSplitBase(t *testing.T) {
	for _, b := range memoryConfig().Split("logs || backup-restore", testSpecs(), []string{"ntfy"}) {
		if !strings.Contains(" "+strings.Join(b.Groups, " ")+" ", " ntfy ") {
			t.Errorf("run %q lacks the base group ntfy: %v", b.Filter, b.Groups)
		}
	}
}

// A spec over the budget gets a run of its own, which a spec adding nothing to it joins
func TestSplitOverBudget(t *testing.T) {
	c := memoryConfig()
	c.Memory.Budget = "3Gi"
	got := c.Split("logs || security-logs || backup-restore", testSpecs(), nil)
	if len(got) != 2 || got[0].Filter != "logs" || got[0].Bytes <= c.Budget() {
		t.Fatalf("Split = %+v, want the logs specs together over the budget, then backup-restore", got)
	}
}

func TestLoadRejectsMemory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scopes.yaml")
	body := "labels: [smoke]\nfull: smoke\nmemory:\n  budget: lots\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), `"lots" is no quantity`) {
		t.Fatalf("Load = %v, want the budget refused", err)
	}
}

func TestCheckGroupsUnmeasured(t *testing.T) {
	c := memoryConfig()
	g := c.DeployGroups["ntfy"]
	g.Memory = ""
	c.DeployGroups["ntfy"] = g
	if problems := strings.Join(c.CheckGroups(testSpecs()), "\n"); !strings.Contains(problems, "ntfy: no memory estimate") {
		t.Errorf("CheckGroups misses an unmeasured group:\n%s", problems)
	}
	if problems := memoryConfig().CheckGroups(testSpecs()); len(problems) > 0 {
		t.Errorf("measured map: %v", problems)
	}
	// No budget: nothing to measure
	if problems := deployConfig().CheckGroups(testSpecs()); len(problems) > 0 {
		t.Errorf("map without a budget: %v", problems)
	}
}
