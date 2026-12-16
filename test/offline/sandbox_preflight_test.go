package offline

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/duongle-steven/homelab/test/internal/repo"
)

// preflightHost is what the fake commands report: one field per check of scripts/sandbox-preflight
type preflightHost struct {
	arch      string
	dockerUp  bool
	memGiB    int
	freeGiB   int
	networks  map[string]string // name -> subnet
	origin    string
	dnsOK     bool
	httpsCode string
}

func goodHost() preflightHost {
	return preflightHost{
		arch: "x86_64", dockerUp: true, memGiB: 16, freeGiB: 100,
		networks: map[string]string{"bridge": "172.17.0.0/16"},
		origin:   "https://github.com/duongle-steven/homelab", dnsOK: true, httpsCode: "401",
	}
}

func writeFake(t *testing.T, dir, name, body string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755))
}

// runPreflight runs scripts/sandbox-preflight from the repository root with fakes first on PATH
func runPreflight(t *testing.T, h preflightHost) (int, string) {
	t.Helper()
	bin := t.TempDir()
	writeFake(t, bin, "uname", fmt.Sprintf(`[ "$1" = -m ] && echo %s`, h.arch))
	var names, inspect strings.Builder
	for name, subnet := range h.networks {
		names.WriteString(name + "\n")
		fmt.Fprintf(&inspect, `[ "$NAME" = %q ] && echo %q`+"\n", name, subnet)
	}
	docker := `case "$1" in
info)
  [ %t = true ] || exit 1
  case "$*" in
  *MemTotal*) echo %d ;;
  *DockerRootDir*) echo /var/lib/docker ;;
  esac ;;
network)
  case "$2" in
  ls) printf %q ;;
  inspect) NAME="$5"
%s ;;
  esac ;;
esac`
	writeFake(t, bin, "docker", fmt.Sprintf(docker, h.dockerUp, int64(h.memGiB)<<30, names.String(), inspect.String()))
	writeFake(t, bin, "df", fmt.Sprintf(`echo "Filesystem 1024-blocks Used Available Capacity Mounted"; echo "/dev/x 999999999 1 %d 1%% /"`, int64(h.freeGiB)<<20))
	writeFake(t, bin, "git", fmt.Sprintf(`[ "$1 $2 $3" = "remote get-url origin" ] && echo %q`, h.origin))
	writeFake(t, bin, "getent", fmt.Sprintf(`[ %t = true ] && echo "140.82.112.33 ghcr.io" || exit 2`, h.dnsOK))
	writeFake(t, bin, "curl", fmt.Sprintf(`printf %%s %s`, h.httpsCode))
	cmd := exec.Command(filepath.Join(repo.Root(), "scripts/sandbox-preflight"))
	cmd.Dir = repo.Root()
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else {
		require.NoError(t, err)
	}
	return code, stderr.String()
}

// just dev's preflight fails fast with what to fix, instead of an unclear error halfway through a build (18a-1,
// docs/superpowers/specs/2026-12-16-docs-design.md: a fork's sandbox on any x86_64 Linux with Docker)
func TestSandboxPreflight(t *testing.T) {
	cases := []struct {
		name   string
		change func(*preflightHost)
		code   int
		stderr []string
	}{
		{"all good", func(*preflightHost) {}, 0, nil},
		{"arm64", func(h *preflightHost) { h.arch = "aarch64" }, 1, []string{"x86_64"}},
		{"docker down", func(h *preflightHost) { h.dockerUp = false }, 1, []string{"Docker"}},
		{"small memory", func(h *preflightHost) { h.memGiB = 6 }, 1, []string{"8 GiB"}},
		{"medium memory", func(h *preflightHost) { h.memGiB = 10 }, 0, []string{"12 GiB"}},
		{"small disk", func(h *preflightHost) { h.freeGiB = 20 }, 1, []string{"30 GiB"}},
		{"subnet taken", func(h *preflightHost) { h.networks["other"] = "172.28.0.0/16" }, 1, []string{"other"}},
		{"own network", func(h *preflightHost) { h.networks["k3d-homelab-dev"] = "172.28.0.0/16" }, 0, nil},
		{"ssh origin", func(h *preflightHost) { h.origin = "git@github.com:duongle-steven/homelab.git" }, 0, nil},
		{".git origin", func(h *preflightHost) { h.origin = "https://github.com/duongle-steven/homelab.git" }, 0, nil},
		{"upper-case host", func(h *preflightHost) { h.origin = "https://GitHub.com/duongle-steven/homelab/" }, 0, nil},
		{"fork", func(h *preflightHost) { h.origin = "https://github.com/someone/homelab" }, 1, []string{"seed_repository", "infra/sandbox/cluster/config.json"}},
		{"no DNS", func(h *preflightHost) { h.dnsOK = false }, 1, []string{"DNS"}},
		{"no HTTPS", func(h *preflightHost) { h.httpsCode = "000" }, 1, []string{"HTTPS"}},
		{"every failure at once", func(h *preflightHost) { h.arch, h.memGiB, h.dnsOK = "aarch64", 6, false }, 1, []string{"x86_64", "8 GiB", "DNS"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := goodHost()
			c.change(&h)
			code, stderr := runPreflight(t, h)
			assert.Equal(t, c.code, code, stderr)
			if c.stderr == nil && c.code == 0 {
				assert.Empty(t, stderr)
			}
			for _, want := range c.stderr {
				assert.Contains(t, stderr, want)
			}
		})
	}
}
