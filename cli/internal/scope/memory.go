package scope

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/onsi/ginkgo/v2/types"
	"k8s.io/apimachinery/pkg/api/resource"
)

// Memory is what the sandbox's node holds: Budget, the pods' working sets a run may reach before the API server times
// out (12 GB under WSL, with k3s and the page cache beside them), and Core, the core's own; each group's is its
// DeployGroup.Memory. All are measured on the sandbox (kubectl top pods, summed by namespace) and only estimates.
type Memory struct {
	Budget string `yaml:"budget"`
	Core   string `yaml:"core"`
}

// Batch is one run of a split: the label filter selecting its specs, the groups it deploys and their estimate.
type Batch struct {
	Filter string
	Groups []string
	Bytes  int64
}

// Estimate returns the core's and groups' memory in bytes.
func (c Config) Estimate(groups []string) int64 {
	total := quantity(c.Memory.Core)
	for _, g := range groups {
		total += quantity(c.DeployGroups[g].Memory)
	}
	return total
}

// Budget returns the memory a run may reach in bytes, 0 when the map sets none.
func (c Config) Budget() int64 {
	return quantity(c.Memory.Budget)
}

// Split proposes runs whose groups fit the budget for the sandbox specs filter selects (alone specs included, as just
// dev deploys for them too), each also deploying base (the branch's changed components' groups, --apps): the specs
// with the most memory first, each into the first run it still fits or adds nothing to, a spec over the budget in a run of its own. A
// run's filter names its specs by their labels, so it may also select a spec of another run that carries them: its
// groups and estimate are what that filter deploys.
func (c Config) Split(filter string, specs []Spec, base []string) []Batch {
	selected := types.MustParseLabelFilter(filter)
	type need struct {
		expr   string
		groups []string
		bytes  int64
	}
	var needs []need
	seen := map[string]bool{}
	for _, spec := range specs {
		if !slices.Contains(spec.Labels, sandbox) || !selected(spec.Labels) {
			continue
		}
		var labels []string
		for _, l := range spec.Labels {
			if !envLabels[l] && l != AloneLabel {
				labels = append(labels, l)
			}
		}
		expr := strings.Join(labels, " && ")
		if expr == "" || seen[expr] {
			continue
		}
		seen[expr] = true
		groups := c.WithNeeds(append(c.GroupsFor(expr, []Spec{spec}, nil), base...))
		needs = append(needs, need{expr, groups, c.Estimate(groups)})
	}
	sort.SliceStable(needs, func(i, j int) bool {
		if needs[i].bytes != needs[j].bytes {
			return needs[i].bytes > needs[j].bytes
		}
		return needs[i].expr < needs[j].expr
	})
	type run struct {
		exprs  []string
		groups []string
	}
	var runs []run
	budget := c.Budget()
	for _, n := range needs {
		placed := false
		for i := range runs {
			merged := c.WithNeeds(append(slices.Clone(runs[i].groups), n.groups...))
			// It fits, or adds nothing to a run already over the budget
			if c.Estimate(merged) <= budget || c.Estimate(merged) == c.Estimate(runs[i].groups) {
				runs[i].exprs = append(runs[i].exprs, n.expr)
				runs[i].groups = merged
				placed = true
				break
			}
		}
		if !placed {
			runs = append(runs, run{[]string{n.expr}, n.groups})
		}
	}
	batches := make([]Batch, 0, len(runs))
	for _, r := range runs {
		// A label the run selects by itself already selects every spec carrying it
		single := map[string]bool{}
		for _, e := range r.exprs {
			if !strings.Contains(e, " ") {
				single[e] = true
			}
		}
		var terms []string
		for _, e := range r.exprs {
			if strings.Contains(e, " ") && slices.ContainsFunc(strings.Split(e, " && "), func(l string) bool { return single[l] }) {
				continue
			}
			terms = append(terms, enclose(e))
		}
		// What just dev --tests deploys for the filter, which may also select another run's spec
		f := strings.Join(terms, " || ")
		groups := c.WithNeeds(append(c.GroupsFor(f, specs, nil), base...))
		batches = append(batches, Batch{Filter: f, Groups: groups, Bytes: c.Estimate(groups)})
	}
	return batches
}

// GiB formats bytes for a person, to a tenth of a GiB.
func GiB(bytes int64) string {
	return fmt.Sprintf("%.1fGi", float64(bytes)/(1<<30))
}

func quantity(s string) int64 {
	if s == "" {
		return 0
	}
	q := resource.MustParse(s) // Load validated it
	return q.Value()
}

// parseMemory returns an error for an estimate that is no quantity (Load).
func (c Config) parseMemory() error {
	values := map[string]string{"budget": c.Memory.Budget, "core": c.Memory.Core}
	for name, g := range c.DeployGroups {
		values["deployGroups."+name] = g.Memory
	}
	for _, where := range keysOf(values) {
		if s := values[where]; s != "" {
			if _, err := resource.ParseQuantity(s); err != nil {
				return fmt.Errorf("memory of %s: %q is no quantity", where, s)
			}
		}
	}
	return nil
}

// unmeasured lists, once the map sets a budget, the core or a group without an estimate (CheckGroups).
func (c Config) unmeasured() []string {
	if c.Memory.Budget == "" {
		return nil
	}
	var problems []string
	if c.Memory.Core == "" {
		problems = append(problems, "memory: the core has no estimate (memory.core)")
	}
	for _, name := range c.AllGroups() {
		if c.DeployGroups[name].Memory == "" {
			problems = append(problems, fmt.Sprintf("%s: no memory estimate (deployGroups.%s.memory)", name, name))
		}
	}
	return problems
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
