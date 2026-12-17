package docsgen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/duongle-steven/homelab/cli/internal/rotate"
)

// Secrets is docs/reference/generated/secrets.md, from cli/internal/rotate/catalog.yaml
func Secrets(string) ([]Page, error) {
	entries, err := rotate.Load()
	if err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(a, b rotate.Entry) int { return strings.Compare(a.Name, b.Name) })
	var rows [][]string
	for _, e := range entries {
		period, from := "by command", "—"
		if e.Period > 0 {
			period = fmt.Sprintf("%d days", int(e.Period.Hours()/24))
			from = "CronJob"
			if rotate.FromWorkstation(e) {
				from = "workstation"
			}
		}
		envs := "every one"
		if len(e.Envs) > 0 {
			envs = strings.Join(e.Envs, ", ")
		}
		var readers []string
		for _, r := range e.Readers {
			if r.Namespace != "" {
				readers = append(readers, r.Namespace)
			}
			if r.People {
				readers = append(readers, "people")
			}
		}
		rows = append(rows, []string{e.Name, string(e.Kind), fmt.Sprint(e.Class), period, envs,
			strings.Join(e.Paths, ", "), strings.Join(readers, ", "), from, e.Reason})
	}
	var b strings.Builder
	b.WriteString(Header)
	b.WriteString("# Secrets\n\n")
	b.WriteString("Every secret the homelab holds, from `cli/internal/rotate/catalog.yaml`: how `lab secrets rotate` replaces it " +
		"(kind), what a rotation costs (class: 0 both values work for a while, 1 nobody notices, 2 a person retries, " +
		"3 loses data), how often the scheduled run replaces it and from where. " +
		"See [secrets rotation](../../how-to/operate/secrets-rotation.md).\n\n")
	b.WriteString(table([]string{"Name", "Kind", "Class", "Period", "Environments", "OpenBao paths", "Readers", "Rotated from", "Reason"}, rows))
	return []Page{{Path: Dir + "/secrets.md", Content: []byte(b.String())}}, nil
}
