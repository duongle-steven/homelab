package offline

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// serialSpecs are the containers that run by themselves in a parallel run (just test e2e --procs, 14i): each one
// restarts, cuts off or changes what other specs use at the same time. Every other container only reads, or writes in
// its own namespace or under its own names. The alone specs are Serial too (TestE2EAloneIsSerial)
var serialSpecs = map[string]string{
	"Policy":                        "makes Kyverno's admission unreachable (fail-closed: every pod creation fails meanwhile) and pauses Applications' auto-sync",
	"SecretsSurviveRestart":         "deletes openbao-0: every ExternalSecret and OpenBao caller fails until it unseals",
	"SecretsGeneratedOnlyInOpenBao": "restarts ci's Forgejo EventSource: CI's webhooks are lost meanwhile",
	"LogsResumeAfterRestart":        "restarts the log agents: other specs' lines and events would miss Loki",
	"LogsSurviveLokiOutage":         "cuts Loki off: other specs' lines, events and Loki-ruled alerts would be lost",
	"MonitoringHA":                  "deletes Alertmanager's pods: other specs' alerts would not be delivered",
	"ForgejoArgoCDSyncs":            "pushes ops/homelab as ForgejoDeploy does (a read, then a push: two at once make one push non-fast-forward) and runs lab infra forgejo sync beside the sign-ins",
	"BackstageRecovers":             "deletes Backstage's and its database's pods: the template and catalog specs need them",
}

type e2eContainer struct {
	name          string
	serial, alone bool
}

// e2eContainers reads test/e2e's top-level Describe calls: their text, whether they pass Serial and whether a Label
// holds "alone"
func e2eContainers(t *testing.T) []e2eContainer {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(repo.Root(), "test", "e2e", "*_test.go"))
	require.NoError(t, err)
	var containers []e2eContainer
	for _, path := range files {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		require.NoError(t, err)
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, s := range gen.Specs {
				for _, value := range s.(*ast.ValueSpec).Values {
					call, ok := value.(*ast.CallExpr)
					if !ok {
						continue
					}
					if fn, ok := call.Fun.(*ast.Ident); !ok || fn.Name != "Describe" || len(call.Args) == 0 {
						continue
					}
					lit, ok := call.Args[0].(*ast.BasicLit)
					require.True(t, ok, "%s: a Describe's text is a literal", path)
					name, err := strconv.Unquote(lit.Value)
					require.NoError(t, err)
					c := e2eContainer{name: name}
					for _, arg := range call.Args[1:] {
						switch a := arg.(type) {
						case *ast.Ident:
							c.serial = c.serial || a.Name == "Serial"
						case *ast.CallExpr:
							if fn, ok := a.Fun.(*ast.Ident); ok && fn.Name == "Label" {
								for _, l := range a.Args {
									if b, ok := l.(*ast.BasicLit); ok && b.Value == `"alone"` {
										c.alone = true
									}
								}
							}
						}
					}
					containers = append(containers, c)
				}
			}
		}
	}
	return containers
}

// A parallel run runs Serial containers by themselves after the others: exactly the alone ones and serialSpecs
func TestE2EAloneIsSerial(t *testing.T) {
	containers := e2eContainers(t)
	require.Greater(t, len(containers), 100)
	seen := map[string]bool{}
	for _, c := range containers {
		seen[c.name] = true
		_, listed := serialSpecs[c.name]
		if c.alone {
			assert.True(t, c.serial, "%s is labelled alone, so it must be Serial", c.name)
			continue
		}
		if c.name == "ProductionVIPMoves" || c.name == "ProductionPowerCut" || c.name == "ProductionPowerCutWithData" {
			continue // production's hardware proofs, Serial and never in a sandbox run
		}
		assert.Equal(t, listed, c.serial, "%s: Serial only with a reason in serialSpecs", c.name)
	}
	for name := range serialSpecs {
		assert.True(t, seen[name], "serialSpecs names %s, which test/e2e no longer has", name)
	}
}
