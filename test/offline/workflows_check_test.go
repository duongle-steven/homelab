package offline

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// workflows fails on a weakness zizmor knows (a pull_request_target checking out the head) and passes .github/
func TestCheckWorkflows(t *testing.T) {
	out, err := runCheck(t, "check-workflows", repo.Root())
	assert.NoError(t, err, out)
	out, err = runCheck(t, "check-workflows", repo.Root(), "WORKFLOWS_DIR=test/offline/fixtures/workflows/bad")
	assert.Error(t, err, out)
	assert.Contains(t, out, "dangerous-triggers")
}

// Every finding ignored in .github/zizmor.yml says why, on its line (a bare # is no reason), and so does an audit
// disabled whole (rules: <audit>: disable:), on its line or above it (15e)
func TestZizmorIgnoresHaveReasons(t *testing.T) {
	data, err := os.ReadFile(repo.Root() + "/.github/zizmor.yml")
	if os.IsNotExist(err) {
		return
	}
	require.NoError(t, err)
	for _, problem := range zizmorUnexplained(t, data) {
		t.Error(problem)
	}
}

// zizmorUnexplained lists the ignores and disabled audits of a zizmor config that carry no reason
func zizmorUnexplained(t *testing.T, data []byte) []string {
	t.Helper()
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal(data, &doc))
	reason := func(comments ...string) bool {
		for _, c := range comments {
			if strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(c), "#")) != "" {
				return true
			}
		}
		return false
	}
	get := func(m *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
		if m == nil || m.Kind != yaml.MappingNode {
			return nil, nil
		}
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == key {
				return m.Content[i], m.Content[i+1]
			}
		}
		return nil, nil
	}
	var problems []string
	if len(doc.Content) == 0 {
		return nil
	}
	_, rules := get(doc.Content[0], "rules")
	if rules == nil {
		return nil
	}
	for i := 0; i+1 < len(rules.Content); i += 2 {
		audit, config := rules.Content[i].Value, rules.Content[i+1]
		if _, ignore := get(config, "ignore"); ignore != nil {
			for _, item := range ignore.Content {
				if !reason(item.LineComment) {
					problems = append(problems, fmt.Sprintf("%s: ignored %s without a reason on its line", audit, item.Value))
				}
			}
		}
		if key, disable := get(config, "disable"); disable != nil && disable.Value == "true" {
			if !reason(key.HeadComment, key.LineComment, disable.LineComment) {
				problems = append(problems, fmt.Sprintf("%s: disabled without a reason", audit))
			}
		}
	}
	return problems
}

func TestZizmorUnexplained(t *testing.T) {
	assert.Equal(t, []string{
		"a: ignored x.yaml:1 without a reason on its line",
		"b: disabled without a reason",
	}, zizmorUnexplained(t, []byte(`rules:
  a:
    ignore:
      - x.yaml:1  #
      - y.yaml:2  # a reason
  b:
    disable: true
  c:
    # the reason
    disable: true
`)))
}

// Every bash step of the composite actions parses (bash -n): actionlint reads only workflows, and a quote in a comment
// inside a step's sh -c '...' block once ended the string early, so the sandbox's failure state was lost (2026-12-19)
func TestCompositeActionStepsParse(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join(repo.Root(), ".github/actions/*/action.yml"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		var action struct {
			Runs struct {
				Steps []struct {
					Name  string `yaml:"name"`
					Run   string `yaml:"run"`
					Shell string `yaml:"shell"`
				} `yaml:"steps"`
			} `yaml:"runs"`
		}
		require.NoError(t, yaml.Unmarshal(data, &action), file)
		for i, step := range action.Runs.Steps {
			if step.Run == "" || step.Shell != "bash" {
				continue
			}
			cmd := exec.Command("bash", "-n")
			cmd.Stdin = strings.NewReader(step.Run)
			out, err := cmd.CombinedOutput()
			assert.NoError(t, err, "%s step %d (%s): %s", file, i, step.Name, out)
		}
	}
}
