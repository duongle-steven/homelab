package release

import (
	"errors"
	"strings"
	"testing"
)

func commit(subject, body string) Commit {
	return Commit{SHA: "0123456789abcdef0123", Subject: subject, Body: body}
}

func TestNext(t *testing.T) {
	for _, tc := range []struct {
		last, want string
		commits    []Commit
	}{
		{"v0.7.0", "v0.7.1", []Commit{commit("fix(blog): typo", ""), commit("chore(deps): update x", "")}},
		{"v0.7.1", "v0.8.0", []Commit{commit("feat(apps): glance", "")}},
		{"v0.7.1", "v0.8.0", []Commit{commit("refactor!: rename", "Upgrade: delete Deployment x once")}},
		{"v0.7.1", "v0.8.0", []Commit{commit("chore(deps): update app-template to v6", ""), commit("chore: upgrade notes", "Upgrade: delete each Deployment once")}},
		{"v0.7.1", "v0.7.2", []Commit{commit("chore(deps): update chart to v3", ""), commit("chore: upgrade notes", "Upgrade: none")}},
		{"v1.2.3", "v2.0.0", []Commit{commit("fix: x", "BREAKING CHANGE: y\nUpgrade: z")}},
		{"v1.2.3", "v1.3.0", []Commit{commit("feat(a): b", ""), commit("fix: c", "")}},
		{"v1.2.3", "v1.2.4", []Commit{commit("Update README", "")}},
	} {
		got, err := Next(mustParse(t, tc.last), tc.commits)
		if err != nil {
			t.Errorf("Next(%s): %v", tc.last, err)
			continue
		}
		if got.String() != tc.want {
			t.Errorf("Next(%s, %v) = %s, want %s", tc.last, tc.commits, got, tc.want)
		}
	}
	if _, err := Next(mustParse(t, "v0.7.0"), nil); !errors.Is(err, ErrNothing) {
		t.Errorf("no commits: %v", err)
	}
	_, err := Next(mustParse(t, "v0.7.0"), []Commit{commit("feat!: drop dev", ""), commit("fix: y", "BREAKING-CHANGE: z")})
	var missing *MissingUpgrade
	if !errors.As(err, &missing) {
		t.Fatalf("breaking without Upgrade: %v", err)
	}
	if !strings.Contains(err.Error(), "feat!: drop dev (0123456789ab)") || !strings.Contains(err.Error(), "fix: y") {
		t.Errorf("error names neither commit: %v", err)
	}
}

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		c       Commit
		change  Change
		upgrade string
	}{
		{commit("fix: a", ""), Patch, ""},
		{commit("feat: a", ""), Minor, ""},
		{commit("feat(x)!: a", ""), Breaking, ""},
		{commit("fix: a", "text\n\nUpgrade: none"), Patch, "none"},
		{commit("fix: a", "Upgrade: run x\n  then y\nOther: z"), Breaking, "run x\nthen y"},
		{commit("fix: a", "this mentions Upgrade: in prose"), Patch, ""},
		{commit("fix: a", "BREAKING CHANGE: gone\nUpgrade: none"), Breaking, "none"},
	} {
		change, upgrade := Classify(tc.c)
		if change != tc.change || upgrade != tc.upgrade {
			t.Errorf("Classify(%q, %q) = %v %q, want %v %q", tc.c.Subject, tc.c.Body, change, upgrade, tc.change, tc.upgrade)
		}
	}
}

func TestUpgradeNotes(t *testing.T) {
	// newest first, as Commits lists them
	got := UpgradeNotes([]Commit{
		commit("chore: d", "Upgrade: restart z"),
		commit("fix: c", ""),
		commit("feat!: b", "Upgrade: delete x\n  and y"),
		commit("fix: a", "Upgrade: none"),
	})
	want := []string{"feat!: b (0123456789ab): delete x\nand y", "chore: d (0123456789ab): restart z"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("UpgradeNotes = %q, want %q", got, want)
	}
}

func TestPullProblems(t *testing.T) {
	bump := commit("chore(deps): update x to v2", "")
	if got := PullProblems([]Commit{bump}, []string{"sandbox", "major"}); len(got) != 1 {
		t.Errorf("major without Upgrade: %q", got)
	}
	if got := PullProblems([]Commit{bump, commit("chore: upgrade notes", "Upgrade: none")}, []string{"major"}); len(got) != 0 {
		t.Errorf("major with Upgrade: none: %q", got)
	}
	if got := PullProblems([]Commit{bump}, []string{"sandbox"}); len(got) != 0 {
		t.Errorf("no major label: %q", got)
	}
	if got := PullProblems([]Commit{commit("feat!: drop", "")}, nil); len(got) != 1 {
		t.Errorf("breaking without Upgrade: %q", got)
	}
}
