package reconcile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const root = "../../.."

type fakeStore struct {
	policies map[string]string
	roles    map[string]map[string]any
	data     map[string]map[string]string
	meta     map[string]map[string]string
	writes   []string
}

func (f *fakeStore) Policies(context.Context) ([]string, error) {
	return append(slices.Sorted(maps.Keys(f.policies)), "default", "root"), nil
}
func (f *fakeStore) Policy(_ context.Context, name string) (string, error) {
	return f.policies[name], nil
}
func (f *fakeStore) SetPolicy(_ context.Context, name, text string) error {
	f.policies[name] = text
	f.writes = append(f.writes, "policy "+name)
	return nil
}
func (f *fakeStore) Roles(context.Context) ([]string, error) {
	return slices.Sorted(maps.Keys(f.roles)), nil
}
func (f *fakeStore) Role(_ context.Context, name string) (map[string]any, error) {
	return f.roles[name], nil
}
func (f *fakeStore) SetRole(_ context.Context, name string, data map[string]any) error {
	f.roles[name] = data
	f.writes = append(f.writes, "role "+name)
	return nil
}
func (f *fakeStore) KubernetesAccessor(context.Context) (string, error) {
	return "auth_kubernetes_1", nil
}
func (f *fakeStore) Read(ctx context.Context, path string) (map[string]string, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return maps.Clone(f.data[path]), nil
}
func (f *fakeStore) Write(_ context.Context, path string, data map[string]string) error {
	if f.meta[path]["managed-by"] != "external-secrets" {
		return errors.New("written before its mark: an interrupted run would leave a path External Secrets refuses")
	}
	f.data[path] = data
	f.writes = append(f.writes, "secret "+path)
	return nil
}
func (f *fakeStore) SetMetadata(_ context.Context, path string, set map[string]string) error {
	f.meta[path] = set
	return nil
}

// inStep is an OpenBao initialised from this repository, its roles as the API answers them (seconds, lists)
func inStep(t *testing.T) (*fakeStore, *Config, []Generated) {
	t.Helper()
	config, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	generated, err := LoadGenerated(root, "production")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeStore{policies: map[string]string{}, roles: map[string]map[string]any{}, data: map[string]map[string]string{}, meta: map[string]map[string]string{}}
	policies, err := config.policies("auth_kubernetes_1")
	if err != nil {
		t.Fatal(err)
	}
	maps.Copy(f.policies, policies)
	for name, role := range config.Roles {
		answer := map[string]any{"token_max_ttl": json.Number("0")}
		for k, v := range role {
			answer[k] = v
		}
		answer["token_ttl"] = json.Number(map[string]string{"5m": "300", "10m": "600", "1h": "3600"}[role["token_ttl"].(string)])
		f.roles[name] = answer
	}
	for _, g := range generated {
		for _, d := range g.Destinations {
			f.data[d] = map[string]string{g.Key: "value of " + g.Name}
		}
	}
	return f, config, generated
}

func run(f *fakeStore, c *Config, g []Generated, check bool) (string, Result, error) {
	var out bytes.Buffer
	n, err := Run(context.Background(), f, c, g, Options{Check: check, Out: &out,
		Lock: func(ctx context.Context, _ string) (context.Context, func(), error) { return ctx, func() {}, nil }})
	return out.String(), n, err
}

func TestLoadConfigReadsThisRepository(t *testing.T) {
	c, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	policies, err := c.policies("auth_kubernetes_1")
	if err != nil {
		t.Fatal(err)
	}
	// OpenBao's template, evaluated as it does at first start
	want := `path "secret/data/{{identity.entity.aliases.auth_kubernetes_1.metadata.service_account_namespace}}/*" { capabilities = ["read"] }`
	if policies["apps"] != want {
		t.Errorf("apps = %q", policies["apps"])
	}
	if !strings.Contains(policies["rotator"], "\npath \"secret/metadata/zot/generated/ci\"") {
		t.Errorf("rotator = %q", policies["rotator"])
	}
	for _, name := range []string{"apps", "writer", "infra", "ci-signer", "ci-signing-publisher", "snapshot", "rotator", "admin"} {
		if policies[name] == "" || c.Roles[name]["audience"] != "openbao" {
			t.Errorf("%s: policy %q, role %v", name, policies[name], c.Roles[name])
		}
	}
}

func TestInStepWritesNothing(t *testing.T) {
	f, c, g := inStep(t)
	out, n, err := run(f, c, g, false)
	if err != nil || n != (Result{}) || len(f.writes) != 0 {
		t.Fatalf("%v differences, writes %v, %v\n%s", n, f.writes, err, out)
	}
}

func TestWritesWhatGitChanged(t *testing.T) {
	f, c, g := inStep(t)
	f.policies["rotator"] = strings.Replace(f.policies["rotator"], "path \"secret/data/blog/", "path \"secret/data/old/", 1)
	delete(f.policies, "snapshot")
	f.roles["writer"]["token_ttl"] = json.Number("60")
	delete(f.roles, "infra")
	delete(f.data, "football-club/generated/zot-puller")
	before := maps.Clone(f.policies)

	out, n, err := run(f, c, g, true)
	if err != nil || n != (Result{Differs: 5}) || len(f.writes) != 0 || !maps.Equal(before, f.policies) {
		t.Fatalf("--check: %v differences, writes %v, %v\n%s", n, f.writes, err, out)
	}
	for _, want := range []string{`+ path "secret/data/blog/`, `- path "secret/data/old/`, "football-club/generated/zot-puller"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	out, n, err = run(f, c, g, false)
	if err != nil || n != (Result{Differs: 5}) || len(f.writes) != 5 {
		t.Fatalf("%v differences, writes %v, %v\n%s", n, f.writes, err, out)
	}
	if got := f.data["football-club/generated/zot-puller"]["password"]; got != "value of registry.puller" {
		t.Errorf("copied %q", got)
	}
	if strings.Contains(out, "value of ") {
		t.Errorf("a secret's value was printed:\n%s", out)
	}
	if _, n, err := run(f, c, g, false); err != nil || n != (Result{}) {
		t.Errorf("a second run found %v differences, %v", n, err)
	}
}

// A new entry has no value anywhere: the push generates it
func TestLeavesANewEntryToThePush(t *testing.T) {
	f, c, g := inStep(t)
	delete(f.data, "zot/generated/ci")
	delete(f.data, "ci/generated/registry")
	if out, n, err := run(f, c, g, false); err != nil || n != (Result{}) || len(f.writes) != 0 {
		t.Fatalf("%v, %v, %v\n%s", n, f.writes, err, out)
	}
}

// Nothing to copy: a deploy goes on, the difference named
func TestWarnsOfDestinationsThatDisagree(t *testing.T) {
	f, c, g := inStep(t)
	f.data["blog/generated/zot-puller"]["password"] = "other"
	if out, n, err := run(f, c, g, false); err != nil || n != (Result{ByHand: 1}) || len(f.writes) != 0 || !strings.Contains(out, "warning: registry.puller") {
		t.Fatalf("%v, %v, %v\n%s", n, f.writes, err, out)
	}
}

// Which of two values is right is a person's call: nothing is copied
func TestRefusesToCopyFromDestinationsThatDisagree(t *testing.T) {
	f, c, g := inStep(t)
	f.data["blog/generated/zot-puller"]["password"] = "other"
	delete(f.data, "football-club/generated/zot-puller")
	out, _, err := run(f, c, g, false)
	if err == nil || !strings.Contains(err.Error(), "registry.puller") || len(f.writes) != 0 {
		t.Fatalf("writes %v, %v\n%s", f.writes, err, out)
	}
	if strings.Contains(out+err.Error(), "value of") {
		t.Error("a value was printed")
	}
}

func TestRefusesToCopyDuringARotation(t *testing.T) {
	f, c, g := inStep(t)
	delete(f.data, "football-club/generated/zot-puller")
	_, err := Run(context.Background(), f, c, g, Options{Out: &bytes.Buffer{},
		Lock: func(_ context.Context, name string) (context.Context, func(), error) {
			return nil, nil, errors.New(name + " is being rotated")
		}})
	if err == nil || !strings.Contains(err.Error(), "registry.puller is being rotated") || len(f.writes) != 0 {
		t.Fatalf("writes %v, %v", f.writes, err)
	}
}

// A rotation that ended just before the lock was taken left a new value: that one is copied, beside what the destination holds
func TestCopiesTheValueReadUnderTheLock(t *testing.T) {
	f, c, g := inStep(t)
	const missing = "football-club/generated/zot-puller"
	f.data[missing] = map[string]string{"username": "puller"}
	_, err := Run(context.Background(), f, c, g, Options{Out: &bytes.Buffer{},
		Lock: func(ctx context.Context, name string) (context.Context, func(), error) {
			for _, e := range g {
				if e.Name == name {
					for _, d := range e.Destinations {
						if d != missing {
							f.data[d] = map[string]string{e.Key: "rotated"}
						}
					}
				}
			}
			return ctx, func() {}, nil
		}})
	if err != nil || f.data[missing]["password"] != "rotated" || f.data[missing]["username"] != "puller" {
		t.Fatalf("%v, %v", f.data[missing], err)
	}
}

// The lock was lost (a workstation asleep past its end): another rotation may be writing
func TestStopsWhenTheLockIsLost(t *testing.T) {
	f, c, g := inStep(t)
	delete(f.data, "football-club/generated/zot-puller")
	_, err := Run(context.Background(), f, c, g, Options{Out: &bytes.Buffer{},
		Lock: func(ctx context.Context, _ string) (context.Context, func(), error) {
			held, lost := context.WithCancel(ctx)
			lost()
			return held, func() {}, nil
		}})
	if !errors.Is(err, context.Canceled) || len(f.writes) != 0 {
		t.Fatalf("writes %v, %v", f.writes, err)
	}
}

// A wrong admin policy or role would lock everyone out, this command included
func TestNeverWritesAdmin(t *testing.T) {
	f, c, g := inStep(t)
	f.policies["admin"] = "old"
	f.roles["admin"]["token_ttl"] = json.Number("60")
	out, n, err := run(f, c, g, false)
	if err != nil || n != (Result{ByHand: 2}) || len(f.writes) != 0 || strings.Count(out, "by hand") != 2 {
		t.Fatalf("%v, writes %v, %v\n%s", n, f.writes, err, out)
	}
}

func TestNamesWhatGitDoesNotKnow(t *testing.T) {
	f, c, g := inStep(t)
	f.policies["extra"] = "x"
	f.roles["old"] = map[string]any{}
	out, n, err := run(f, c, g, false)
	if err != nil || n != (Result{}) || !strings.Contains(out, "policy extra is not in git") || !strings.Contains(out, "role old is not in git") {
		t.Fatalf("%v, %v\n%s", n, err, out)
	}
}

func TestLoadGeneratedFollowsTheEnvironment(t *testing.T) {
	has := func(env, name, destination string) bool {
		g, err := LoadGenerated(root, env)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(g, func(e Generated) bool { return e.Name == name && slices.Contains(e.Destinations, destination) })
	}
	if !has("sandbox", "registry.puller", "delivery-test/generated/zot-puller") || !has("sandbox", "velero.s3", "velero/generated/s3") {
		t.Error("the sandbox misses its own destinations")
	}
	if has("production", "registry.puller", "delivery-test/generated/zot-puller") || !has("production", "registry.puller", "blog/generated/zot-puller") {
		t.Error("production has the sandbox's destinations, or misses its own")
	}
}

// A stanza of another kind (a mount, an audit device) would be skipped in silence on a running OpenBao
func TestLoadConfigRefusesAnUnknownRequest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "platform", "openbao")
	if err := os.MkdirAll(path, 0o750); err != nil {
		t.Fatal(err)
	}
	values := "openbao:\n  server:\n    standalone:\n      config: |\n        initialize \"mounts\" {\n          request \"new\" {\n" +
		"            operation = \"update\"\n            path = \"sys/mounts/new\"\n            data = { type = \"kv\" }\n          }\n        }\n"
	if err := os.WriteFile(filepath.Join(path, "values.yaml"), []byte(values), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(dir); err == nil || !strings.Contains(err.Error(), "sys/mounts/new") {
		t.Fatalf("LoadConfig() = %v", err)
	}
}
