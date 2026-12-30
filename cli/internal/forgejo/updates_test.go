package forgejo

import (
	"context"
	"reflect"
	"slices"
	"testing"
)

func updatesTeam(t *testing.T, f *fakeForgejo) *fakeTeam {
	t.Helper()
	for _, team := range f.orgTeams {
		if team.org == CIOrg && team.name == RenovateTeam {
			return team
		}
	}
	t.Fatalf("no team %s/%s", CIOrg, RenovateTeam)
	return nil
}

func mustSync(t *testing.T, f *fakeForgejo, ep Endpoint, tokens Tokens) {
	t.Helper()
	if err := Sync(context.Background(), ep, f.admin, tokens); err != nil {
		t.Fatal(err)
	}
}

// Renovate's user, alone in its team, which starts with no repository, and its token in OpenBao for namespace renovate
func TestSyncCreatesRenovate(t *testing.T) {
	f, ep := newFakeForgejo(t)
	tokens := ciTokens()
	mustSync(t, f, ep, tokens)
	if u := f.users[Renovate]; u == nil || !u.restricted || u.sourceID != 0 || u.fullName == "" {
		t.Fatalf("user %s: %+v", Renovate, u)
	}
	team := updatesTeam(t, f)
	units := map[string]string{"repo.code": "write", "repo.pulls": "write", "repo.issues": "write"}
	if team.includesAllRepositories || team.canCreateOrgRepo || len(team.repos) != 0 ||
		!reflect.DeepEqual(team.units, units) || !reflect.DeepEqual(team.members, []string{Renovate}) {
		t.Fatalf("team: %+v", team)
	}
	scopes := []string{"write:repository", "write:issue", "read:user", "read:organization"}
	found := false
	for _, tk := range f.users[Renovate].tokens {
		found = found || (tk.sha1 == tokens[RenovatePath]["token"] && reflect.DeepEqual(tk.scopes, scopes))
	}
	if !found {
		t.Fatalf("%s holds no token of %s with %v", RenovatePath, Renovate, scopes)
	}
	if f.collaborators[Renovate] != "" || f.releases.collaborators[Renovate] != "" {
		t.Fatal("renovate reaches org ops")
	}
}

// The default branch is protected before the token can reach the repository, and a refused protection gives nothing
func TestSyncProtectsBeforeGiving(t *testing.T) {
	f, ep := newFakeForgejo(t)
	f.ciRepos["app"] = &fakeCIRepo{branch: "trunk", files: []string{RenovateConfig}, refuses: true}
	if err := Sync(context.Background(), ep, f.admin, ciTokens()); err == nil {
		t.Fatal("a refused protection passed")
	}
	if len(updatesTeam(t, f).repos) != 0 {
		t.Fatal("given without its protection")
	}
	f.ciRepos["app"].refuses = false
	tokens := ciTokens()
	mustSync(t, f, ep, tokens)
	if want := []string{"protect app", "PUT updates app"}; !slices.Equal(f.changes, want) {
		t.Fatalf("changes %v, want %v", f.changes, want)
	}
	people := []any{"Owners", CITeam}
	p := f.ciRepos["app"].protection
	for key, want := range map[string]any{
		"rule_name": "trunk", "enable_push": true, "enable_push_whitelist": true, "push_whitelist_teams": people,
		"push_whitelist_deploy_keys": false, "enable_merge_whitelist": true, "merge_whitelist_teams": people,
		"enable_status_check": true, "status_check_contexts": []any{"ci/pipeline"},
	} {
		if !reflect.DeepEqual(p[key], want) {
			t.Errorf("%s = %v, want %v", key, p[key], want)
		}
	}
	if p["push_whitelist_usernames"] != nil || p["merge_whitelist_usernames"] != nil {
		t.Errorf("a user may push or merge: %v", p)
	}
	before := f.writes
	mustSync(t, f, ep, tokens)
	if f.writes != before {
		t.Fatalf("second Sync wrote %d times", f.writes-before)
	}
}

// Only a repository holding the file on its default branch; one that dropped it is taken back
func TestSyncGivesOnlyWhoAsked(t *testing.T) {
	f, ep := newFakeForgejo(t)
	tokens := ciTokens()
	f.ciRepos["asked"] = &fakeCIRepo{branch: "main", files: []string{"README.md", RenovateConfig}}
	f.ciRepos["silent"] = &fakeCIRepo{branch: "main", files: []string{"README.md"}}
	f.ciRepos["empty"] = &fakeCIRepo{branch: "main", empty: true}
	mustSync(t, f, ep, tokens)
	if got := updatesTeam(t, f).repos; !slices.Equal(got, []string{"asked"}) {
		t.Fatalf("team's repositories %v", got)
	}
	if f.ciRepos["silent"].protection != nil || f.ciRepos["empty"].protection != nil {
		t.Fatal("a repository that did not ask was protected")
	}
	f.ciRepos["asked"].files = nil
	mustSync(t, f, ep, tokens)
	if got := updatesTeam(t, f).repos; len(got) != 0 {
		t.Fatalf("still given: %v", got)
	}
	if f.ciRepos["asked"].protection == nil {
		t.Fatal("its protection went with it")
	}
}

func TestSyncRestoresAppProtection(t *testing.T) {
	for key, loose := range map[string]any{
		"enable_push_whitelist": false, "push_whitelist_usernames": []any{Renovate}, "push_whitelist_teams": []any{"Owners", CITeam, RenovateTeam},
		"push_whitelist_deploy_keys": true, "enable_merge_whitelist": false, "merge_whitelist_usernames": []any{Renovate},
		"merge_whitelist_teams": []any{RenovateTeam}, "enable_status_check": false, "status_check_contexts": []any{}, "unprotected_file_patterns": "**",
	} {
		t.Run(key, func(t *testing.T) {
			f, ep := newFakeForgejo(t)
			tokens := ciTokens()
			f.ciRepos["app"] = &fakeCIRepo{branch: "main", files: []string{RenovateConfig}}
			mustSync(t, f, ep, tokens)
			f.ciRepos["app"].protection[key] = loose
			mustSync(t, f, ep, tokens)
			if got := f.ciRepos["app"].protection[key]; reflect.DeepEqual(got, loose) {
				t.Fatalf("%s stays %v", key, got)
			}
		})
	}
}

func TestRotateRenovateToken(t *testing.T) {
	ctx := context.Background()
	f, ep := newFakeForgejo(t)
	tokens := ciTokens()
	mustSync(t, f, ep, tokens)
	old, err := RotateToken(ctx, ep, f.admin, tokens, Renovate, "renovate-1792800000")
	if err != nil || !slices.Equal(old, []string{"renovate"}) {
		t.Fatalf("old tokens %v, %v", old, err)
	}
	if ok, err := TokenValid(ctx, ep, Renovate, tokens[RenovatePath]["token"]); err != nil || !ok {
		t.Fatalf("the new token is not valid: %v %v", ok, err)
	}
}
