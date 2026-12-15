package release

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// Commit is one non-merge commit.
type Commit struct{ SHA, Subject, Body string }

func (c Commit) short() string {
	if len(c.SHA) > 12 {
		return c.SHA[:12]
	}
	return c.SHA
}

// Commits lists the non-merge commits in from..to, newest first (from "" means every commit of to). A merge commit is
// not counted; its branch's commits are.
func Commits(root, from, to string) ([]Commit, error) {
	rng := to
	if from != "" {
		rng = from + ".." + to
	}
	out, err := gitOut(root, "log", "--no-merges", "--format=%H%x00%s%x00%b%x1e", rng)
	if err != nil {
		return nil, err
	}
	var commits []Commit
	for _, record := range strings.Split(out, "\x1e") {
		record = strings.TrimLeft(record, "\n")
		if record == "" {
			continue
		}
		f := strings.SplitN(record, "\x00", 3)
		if len(f) != 3 {
			return nil, fmt.Errorf("git log: unexpected record %q", record)
		}
		commits = append(commits, Commit{SHA: f[0], Subject: f[1], Body: strings.TrimSpace(f[2])})
	}
	return commits, nil
}

func gitOut(root string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(exit.Stderr)))
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Change is what a commit does to the version.
type Change int

const (
	Patch Change = iota
	Minor
	Breaking
)

func (c Change) String() string { return [...]string{"patch", "minor", "breaking"}[c] }

var (
	bangSubject = regexp.MustCompile(`^[A-Za-z]+(\([^)]*\))?!:`)
	featSubject = regexp.MustCompile(`^feat(\([^)]*\))?:`)
	footer      = regexp.MustCompile(`^(Upgrade|BREAKING[ -]CHANGE): ?(.*)$`)
	anyFooter   = regexp.MustCompile(`^[A-Za-z][A-Za-z-]*( [A-Za-z][A-Za-z-]*)?: `)
)

// Classify reads a commit's change and its Upgrade: footer's value ("" when it has none; continuation lines, indented,
// joined by newlines). An Upgrade: footer other than "none" is breaking: a major means manual steps.
func Classify(c Commit) (Change, string) {
	change := Patch
	switch {
	case bangSubject.MatchString(c.Subject):
		change = Breaking
	case featSubject.MatchString(c.Subject):
		change = Minor
	}
	upgrade, found := "", false
	lines := strings.Split(c.Body, "\n")
	for i := 0; i < len(lines); i++ {
		m := footer.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		if m[1] != "Upgrade" {
			change = Breaking
			continue
		}
		value := []string{strings.TrimSpace(m[2])}
		for i+1 < len(lines) && strings.TrimLeft(lines[i+1], " \t") != lines[i+1] && strings.TrimSpace(lines[i+1]) != "" && !anyFooter.MatchString(lines[i+1]) {
			i++
			value = append(value, strings.TrimSpace(lines[i]))
		}
		upgrade, found = strings.Join(value, "\n"), true
	}
	if found && upgrade != "none" {
		change = Breaking
	}
	return change, upgrade
}

// ErrNothing: no commit since the last release.
var ErrNothing = errors.New("nothing changed since the last release")

// MissingUpgrade lists breaking commits without an Upgrade: footer.
type MissingUpgrade struct{ Commits []Commit }

func (m *MissingUpgrade) Error() string {
	names := make([]string, len(m.Commits))
	for i, c := range m.Commits {
		names[i] = fmt.Sprintf("%s (%s)", c.Subject, c.short())
	}
	return "a breaking commit needs an Upgrade: footer (what a running cluster must do, or none): " + strings.Join(names, ", ")
}

// Next is the version after last for these commits: a breaking change bumps the minor while the version is 0.x and
// the major from 1.0.0, a feat the minor, anything else the patch.
func Next(last Version, commits []Commit) (Version, error) {
	if len(commits) == 0 {
		return Version{}, ErrNothing
	}
	if missing := missingUpgrade(commits); missing != nil {
		return Version{}, missing
	}
	most := Patch
	for _, c := range commits {
		if change, _ := Classify(c); change > most {
			most = change
		}
	}
	next := last.Final()
	if most == Breaking && next.Major == 0 {
		most = Minor
	}
	switch most {
	case Breaking:
		return Version{next.Major + 1, 0, 0, 0}, nil
	case Minor:
		return Version{next.Major, next.Minor + 1, 0, 0}, nil
	}
	return Version{next.Major, next.Minor, next.Patch + 1, 0}, nil
}

// missingUpgrade is the breaking commits (by subject or BREAKING CHANGE footer) without an Upgrade: footer, or nil.
func missingUpgrade(commits []Commit) *MissingUpgrade {
	var missing []Commit
	for _, c := range commits {
		if change, upgrade := Classify(c); change == Breaking && upgrade == "" {
			missing = append(missing, c)
		}
	}
	if missing == nil {
		return nil
	}
	return &MissingUpgrade{missing}
}

// UpgradeNotes is "<subject> (<sha12>): <upgrade>" for each Upgrade: footer other than none, oldest first.
func UpgradeNotes(commits []Commit) []string {
	var notes []string
	for i := len(commits) - 1; i >= 0; i-- {
		if _, upgrade := Classify(commits[i]); upgrade != "" && upgrade != "none" {
			notes = append(notes, fmt.Sprintf("%s (%s): %s", commits[i].Subject, commits[i].short(), upgrade))
		}
	}
	return notes
}

// PullProblems is why a pull request may not merge yet: breaking commits without Upgrade:, and a major bump (label
// major, Renovate's) with no commit carrying Upgrade:.
func PullProblems(commits []Commit, labels []string) []string {
	var problems []string
	if missing := missingUpgrade(commits); missing != nil {
		problems = append(problems, missing.Error())
	}
	for _, l := range labels {
		if strings.TrimSpace(l) != "major" {
			continue
		}
		has := false
		for _, c := range commits {
			if _, upgrade := Classify(c); upgrade != "" {
				has = true
			}
		}
		if !has {
			problems = append(problems, "a major bump needs a commit with Upgrade: <what to do> or Upgrade: none")
		}
	}
	return problems
}
