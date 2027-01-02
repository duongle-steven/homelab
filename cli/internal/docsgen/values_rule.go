package docsgen

import (
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// need is what the page and the check ask of a value (docs/how-to/extend/write-the-docs.md, "Generated pages")
type need int

const (
	// plain values are shown, and never asked for a reason
	plain need = iota
	// standard values are the house's security settings, which share one reason
	standard
	// choice values are ours to explain: numbers, switches, sizes, times, words that pick a behaviour, lists and texts
	choice
)

var (
	// standards are the security settings every workload sets, by the end of their path
	standards = map[string]string{
		"allowPrivilegeEscalation": "false",
		"privileged":               "false",
		"runAsNonRoot":             "true",
		"readOnlyRootFilesystem":   "true",
		"seccompProfile.type":      "RuntimeDefault",
		"capabilities.drop":        "ALL",
	}
	// plumbing keys name or connect things
	plumbing = []string{"name", "image", "repository", "registry", "tag", "digest", "port", "targetPort", "containerPort", "path",
		"mountPath", "subPath", "kind", "apiVersion", "protocol", "key", "accessMode", "defaultContainerOptionsStrategy"}
	// behaviour is a key whose word picks how something runs or what it allows
	behaviour = regexp.MustCompile(`(?i)(policy|mode|strategy|action|access|level|schedule)$`)
	// quantity is a number, a size, a percentage or a duration
	quantity = regexp.MustCompile(`^-?\d+(\.\d+)?([a-zA-Zµ]{1,2}|%)?$|^(\d+(\.\d+)?(ms|[smhdwy]))+$`)
)

func classify(e entry) need {
	last := lastKey(e.Path)
	if want, ok := standardFor(e.Path); ok {
		if isOnly(e.Node, want) {
			return standard
		}
		return choice // the opposite of a house setting is the first thing to explain
	}
	if slices.Contains(plumbing, last) {
		return plain
	}
	switch e.Node.Kind {
	case yaml.SequenceNode:
		if len(e.Node.Content) > 0 {
			return choice
		}
	case yaml.MappingNode:
		if len(e.Node.Content) > 0 {
			return choice // a resource of rawResources: the only mapping read as one value
		}
	case yaml.ScalarNode:
		v := e.Node.Value
		if v == "true" || v == "false" || quantity.MatchString(v) || strings.Contains(strings.TrimSpace(v), "\n") || v != "" && behaviour.MatchString(last) {
			return choice
		}
	}
	return plain
}

// standardFor is the house's value for a path that ends like one of standards
func standardFor(path string) (string, bool) {
	for end, want := range standards {
		if strings.HasSuffix("."+path, "."+end) {
			return want, true
		}
	}
	return "", false
}

// isOnly reports whether n is want, or a list of want alone
func isOnly(n *yaml.Node, want string) bool {
	if n.Kind == yaml.SequenceNode {
		return len(n.Content) == 1 && n.Content[0].Value == want
	}
	return n.Value == want
}
