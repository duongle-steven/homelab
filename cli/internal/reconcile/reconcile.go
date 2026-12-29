// Package reconcile brings a running OpenBao in step with git: OpenBao reads its initialize stanzas
// (platform/openbao/values.yaml) only on an empty storage, and External Secrets would give a destination added to an
// existing generated secret (platform/generated-secrets/values.yaml) a value of its own.
package reconcile

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/hashicorp/hcl"
	"go.yaml.in/yaml/v4"
)

const (
	policyPath = "sys/policies/acl/"
	rolePath   = "auth/kubernetes/role/"
)

// firstStart are the requests only an empty OpenBao needs: a running one has them, and nothing here changes them. A new
// path under initialize needs a decision here, or a running OpenBao would miss it in silence.
var firstStart = []string{"sys/mounts/secret", "sys/mounts/transit", "transit/keys/ci-signing", "sys/auth/kubernetes", "auth/kubernetes/config"}

// Store is what Run needs of OpenBao (secrets.Store).
type Store interface {
	Policies(ctx context.Context) ([]string, error)
	Policy(ctx context.Context, name string) (string, error)
	SetPolicy(ctx context.Context, name, text string) error
	Roles(ctx context.Context) ([]string, error)
	Role(ctx context.Context, name string) (map[string]any, error)
	SetRole(ctx context.Context, name string, data map[string]any) error
	KubernetesAccessor(ctx context.Context) (string, error)
	Read(ctx context.Context, path string) (map[string]string, error)
	Write(ctx context.Context, path string, data map[string]string) error
	SetMetadata(ctx context.Context, path string, set map[string]string) error
}

// Config is what git declares: the policies (text, or OpenBao's template of one) and the Kubernetes roles.
type Config struct {
	Texts, Templates map[string]string
	Roles            map[string]map[string]any
}

// LoadConfig reads the initialize stanzas of OpenBao's configuration in the repository at root.
func LoadConfig(root string) (*Config, error) {
	file := filepath.Join(root, "platform", "openbao", "values.yaml")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var values struct {
		OpenBao struct {
			Server struct {
				Standalone struct {
					Config string `yaml:"config"`
				} `yaml:"standalone"`
			} `yaml:"server"`
		} `yaml:"openbao"`
	}
	if err := yaml.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	// The chart passes the text through Helm's tpl, where OpenBao's own template is quoted: a plain template unquotes it
	text, err := render(values.OpenBao.Server.Standalone.Config, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var parsed struct {
		Initialize []struct {
			Name    string `hcl:",key"`
			Request []struct {
				Name      string         `hcl:",key"`
				Operation string         `hcl:"operation"`
				Path      string         `hcl:"path"`
				Data      map[string]any `hcl:"data"`
			} `hcl:"request"`
		} `hcl:"initialize"`
	}
	if err := hcl.Decode(&parsed, text); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	c := &Config{Texts: map[string]string{}, Templates: map[string]string{}, Roles: map[string]map[string]any{}}
	for _, stanza := range parsed.Initialize {
		for _, r := range stanza.Request {
			policy, isPolicy := strings.CutPrefix(r.Path, policyPath)
			role, isRole := strings.CutPrefix(r.Path, rolePath)
			switch {
			case isPolicy:
				if text, ok := r.Data["policy"].(string); ok {
					c.Texts[policy] = text
					continue
				}
				source, _ := r.Data["policy"].([]map[string]any)
				if len(source) != 1 || source[0]["eval_source"] != "template" {
					return nil, fmt.Errorf("%s: policy %s is neither text nor a template", file, policy)
				}
				c.Templates[policy], _ = source[0]["template"].(string)
			case isRole:
				c.Roles[role] = r.Data
			case !slices.Contains(firstStart, r.Path):
				return nil, fmt.Errorf("%s: request %s (%s) reaches a running OpenBao only by hand: teach "+
					"cli/internal/reconcile to write it, or add it to firstStart", file, r.Name, r.Path)
			}
		}
	}
	if len(c.Texts) == 0 || len(c.Roles) == 0 {
		return nil, fmt.Errorf("%s: no policies or no roles under initialize", file)
	}
	return c, nil
}

func render(text string, data any) (string, error) {
	t, err := template.New("").Option("missingkey=error").Parse(text)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	if err := t.Execute(&out, data); err != nil {
		return "", err
	}
	return out.String(), nil
}

// policies are the policies' texts, the templates evaluated as OpenBao does at its first start: they read the answer of
// the request mounts/kubernetes-read, of which only the accessor is given here
func (c *Config) policies(accessor string) (map[string]string, error) {
	texts := maps.Clone(c.Texts)
	answers := map[string]any{"responses": map[string]any{"mounts": map[string]any{
		"kubernetes-read": map[string]any{"data": map[string]any{"accessor": accessor}}}}}
	for name, source := range c.Templates {
		text, err := render(source, answers)
		if err != nil {
			return nil, fmt.Errorf("policy %s: %w", name, err)
		}
		texts[name] = text
	}
	return texts, nil
}

// Generated is a generated secret: one value, under Key, at every destination.
type Generated struct {
	Name         string   `yaml:"name"`
	Key          string   `yaml:"key"`
	Destinations []string `yaml:"destinations"`
}

// LoadGenerated reads the generated secrets environment env pushes, its values files merged as Helm does.
func LoadGenerated(root, env string) ([]Generated, error) {
	files := []string{"values.yaml"}
	if env != "production" {
		files = append(files, "values-local.yaml")
	}
	if env == "sandbox" {
		files = append(files, "values-dev.yaml")
	}
	var merged struct {
		Secrets           []Generated         `yaml:"secrets"`
		ExtraSecrets      []Generated         `yaml:"extraSecrets"`
		ExtraDestinations map[string][]string `yaml:"extraDestinations"`
	}
	for _, name := range files {
		file := filepath.Join(root, "platform", "generated-secrets", name)
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var one struct {
			Secrets           []Generated         `yaml:"secrets"`
			ExtraSecrets      []Generated         `yaml:"extraSecrets"`
			ExtraDestinations map[string][]string `yaml:"extraDestinations"`
		}
		if err := yaml.Unmarshal(data, &one); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if one.Secrets != nil {
			merged.Secrets = one.Secrets
		}
		if one.ExtraSecrets != nil {
			merged.ExtraSecrets = one.ExtraSecrets
		}
		if merged.ExtraDestinations == nil {
			merged.ExtraDestinations = map[string][]string{}
		}
		maps.Copy(merged.ExtraDestinations, one.ExtraDestinations)
	}
	all := slices.Concat(merged.Secrets, merged.ExtraSecrets)
	for i := range all {
		all[i].Destinations = slices.Concat(all[i].Destinations, merged.ExtraDestinations[all[i].Name])
	}
	return all, nil
}

// Options of a Run.
type Options struct {
	// Check only reports
	Check bool
	Out   io.Writer
	// Lock takes a secret's rotation lock, so no value is copied while it is being replaced. The context it returns
	// ends when the lock is lost
	Lock func(ctx context.Context, name string) (held context.Context, release func(), err error)
}

// Result counts the differences between a running OpenBao and git.
type Result struct {
	// Differs are those a Run writes (or, checking, would)
	Differs int
	// ByHand are those it only reports: admin's policy and role, destinations that hold different values
	ByHand int
}

// Run writes what differs and returns the differences it found. The policies and roles named admin are only
// reported: a wrong one would lock everyone out, this command included. What git does not know stays and is named.
// A role's field git no longer declares keeps its value: OpenBao answers defaults and set fields alike.
func Run(ctx context.Context, store Store, config *Config, generated []Generated, o Options) (Result, error) {
	var found Result
	accessor, err := store.KubernetesAccessor(ctx)
	if err != nil {
		return found, err
	}
	policies, err := config.policies(accessor)
	if err != nil {
		return found, err
	}
	// apply reports one difference and writes it, unless checking or admin's
	apply := func(kind, name, detail string, write func() error) error {
		fmt.Fprintf(o.Out, "%s %s differs from git\n%s", kind, name, detail)
		if name == "admin" {
			fmt.Fprintf(o.Out, "  warning: write it by hand (docs/how-to/operate/secrets.md, Emergency access)\n")
			found.ByHand++
			return nil
		}
		found.Differs++
		if o.Check {
			return nil
		}
		if err := write(); err != nil {
			return err
		}
		fmt.Fprintf(o.Out, "  written\n")
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(policies)) {
		running, err := store.Policy(ctx, name)
		if err != nil {
			return found, err
		}
		if strings.TrimSpace(running) == strings.TrimSpace(policies[name]) {
			continue
		}
		if err := apply("policy", name, lines(running, policies[name]), func() error { return store.SetPolicy(ctx, name, policies[name]) }); err != nil {
			return found, err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(config.Roles)) {
		running, err := store.Role(ctx, name)
		if err != nil {
			return found, err
		}
		detail := ""
		for _, field := range slices.Sorted(maps.Keys(config.Roles[name])) {
			if was, is := normal(running[field]), normal(config.Roles[name][field]); was != is {
				detail += fmt.Sprintf("  %s: %s → %s\n", field, cmp.Or(was, "none"), is)
			}
		}
		if detail == "" {
			continue
		}
		if err := apply("role", name, detail, func() error { return store.SetRole(ctx, name, config.Roles[name]) }); err != nil {
			return found, err
		}
	}
	if err := unknown(ctx, store, policies, config, o.Out); err != nil {
		return found, err
	}
	for _, g := range generated {
		n, err := copyValue(ctx, store, g, o)
		found.Differs += n.Differs
		found.ByHand += n.ByHand
		if err != nil {
			return found, err
		}
	}
	return found, nil
}

// unknown names the policies and roles git does not declare
func unknown(ctx context.Context, store Store, policies map[string]string, config *Config, out io.Writer) error {
	names, err := store.Policies(ctx)
	if err != nil {
		return err
	}
	for _, name := range names {
		if _, ok := policies[name]; !ok && name != "default" && name != "root" {
			fmt.Fprintf(out, "policy %s is not in git: left as it is\n", name)
		}
	}
	if names, err = store.Roles(ctx); err != nil {
		return err
	}
	for _, name := range names {
		if _, ok := config.Roles[name]; !ok {
			fmt.Fprintf(out, "role %s is not in git: left as it is\n", name)
		}
	}
	return nil
}

// copyValue gives a secret's missing destinations the value its others hold. With none yet, the push generates it.
func copyValue(ctx context.Context, store Store, g Generated, o Options) (Result, error) {
	if len(g.Destinations) < 2 {
		return Result{}, nil
	}
	disagree := fmt.Sprintf("%s: its destinations hold different values: lab secrets rotate %s gives them one", g.Name, g.Name)
	read := func() (value string, missing []string, same bool, err error) {
		same = true
		for _, d := range g.Destinations {
			data, err := store.Read(ctx, d)
			switch {
			case err != nil:
				return "", nil, false, err
			case data[g.Key] == "":
				missing = append(missing, d)
			case value == "":
				value = data[g.Key]
			case value != data[g.Key]:
				same = false
			}
		}
		return value, missing, same, nil
	}
	value, missing, same, err := read()
	switch {
	case err != nil || value == "":
		return Result{}, err
	case !same && len(missing) > 0:
		// Which of them is right is a person's call
		return Result{}, errors.New(disagree)
	case !same:
		fmt.Fprintln(o.Out, "warning:", disagree)
		return Result{ByHand: 1}, nil
	case len(missing) == 0:
		return Result{}, nil
	}
	fmt.Fprintf(o.Out, "secret %s is missing at %s\n", g.Name, strings.Join(missing, ", "))
	if o.Check {
		return Result{Differs: len(missing)}, nil
	}
	ctx, release, err := o.Lock(ctx, g.Name)
	if err != nil {
		return Result{}, err
	}
	defer release()
	// Again under the lock: a rotation may have ended meanwhile
	if value, missing, same, err = read(); err != nil {
		return Result{}, err
	}
	if !same {
		return Result{}, errors.New(disagree)
	}
	if value == "" {
		return Result{}, errors.New(g.Name + ": its value disappeared while it was being copied")
	}
	for _, d := range missing {
		data, err := store.Read(ctx, d)
		if err != nil {
			return Result{}, err
		}
		if data == nil {
			data = map[string]string{}
		}
		data[g.Key] = value
		// The mark first: External Secrets refuses a path without it, and a run cut in between starts over
		if err := store.SetMetadata(ctx, d, map[string]string{"managed-by": "external-secrets"}); err != nil {
			return Result{}, err
		}
		if err := store.Write(ctx, d, data); err != nil {
			return Result{}, err
		}
	}
	fmt.Fprintf(o.Out, "  copied from its other destinations\n")
	return Result{Differs: len(missing)}, nil
}

// lines are the policy lines only one side has: - the running OpenBao's, + git's
func lines(running, git string) string {
	was, is := strings.Split(strings.TrimSpace(running), "\n"), strings.Split(strings.TrimSpace(git), "\n")
	var out strings.Builder
	for _, l := range was {
		if l != "" && !slices.Contains(is, l) {
			out.WriteString("  - " + l + "\n")
		}
	}
	for _, l := range is {
		if !slices.Contains(was, l) {
			out.WriteString("  + " + l + "\n")
		}
	}
	return out.String()
}

// normal writes a role's field the same way from HCL (durations as "10m") and from OpenBao's answer (seconds)
func normal(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		if d, err := time.ParseDuration(v); err == nil {
			return fmt.Sprint(int(d.Seconds()))
		}
		return v
	case []any:
		items := make([]string, len(v))
		for i, item := range v {
			items[i] = fmt.Sprint(item)
		}
		slices.Sort(items)
		return strings.Join(items, ",")
	}
	return fmt.Sprint(v)
}
