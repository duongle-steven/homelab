// Package forgejo provisions the GitOps repository ops/homelab on Forgejo and deploys to it, and provisions org ci, the
// CI's (upstream nixos's lab infra forgejo; ci's teams live there, so no team grants anything on ops/homelab): its
// bot and its webhook to Argo Events (step 10f).
package forgejo

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	sdk "codeberg.org/mvdkleijn/forgejo-sdk/forgejo/v4"
)

const (
	Org        = "ops"
	Repo       = "homelab"
	Branch     = "master"
	DeployPath = "forgejo/deploy"

	// ReleasesRepo holds our apps' promoted versions (<app>/production.yaml), written only by Kargo (user Kargo, its
	// token at KargoPath) and read by Argo CD (docs/superpowers/specs/2026-11-18-app-delivery-design.md)
	ReleasesRepo   = "releases"
	ReleasesBranch = "main"
	Kargo          = "kargo"
	KargoPath      = "kargo/forgejo-token"
	ArgoCDPath     = "argocd/forgejo"

	// CIOrg holds the repositories the golden path builds (platform/ci); Forgejo's Kanidm login source maps
	// homelab-admins to its Owners and homelab-editors to CITeam
	CIOrg  = "ci"
	CITeam = "developers"
	// CIBot clones every repository of org ci and reports the golden path's commit statuses, through team CIBotTeam;
	// its token is namespace ci's (CIBotPath)
	CIBot     = "ci-bot"
	CIBotTeam = "pipeline"
	CIBotPath = "ci/forgejo-token"
	// Backstage reads ops/homelab (its catalog and docs) and creates org ci's repositories from its templates
	// (publish:gitea), through team BackstageTeam; its token is namespace backstage's (BackstagePath)
	Backstage     = "backstage"
	BackstageTeam = "templates"
	BackstagePath = "backstage/forgejo-token"
	// Renovate opens pull requests on org ci's repositories that hold a RenovateConfig on their default branch, through
	// team RenovateTeam, which sync gives a repository only once that branch is protected (ensureUpdates); its token is
	// namespace renovate's (docs/superpowers/specs/2026-12-30-renovate-apps-design.md)
	Renovate       = "renovate"
	RenovateTeam   = "updates"
	RenovatePath   = "renovate/forgejo-token"
	RenovateConfig = "renovate.json5"
	// CIStatus is the golden path's commit status (platform/ci's files/status.sh)
	CIStatus = "ci/pipeline"
	// WebhookPath holds org ci's webhook secret (platform/generated-secrets), WebhookAppliedPath which hook sync gave
	// which secret (Forgejo never shows a hook's authorization header)
	WebhookPath        = "ci/generated/webhook"
	WebhookAppliedPath = "ci/forgejo-webhook"
	// WebhookURL is Argo Events' EventSource (platform/ci's values.yaml: webhook.port and webhook.path)
	WebhookURL = "http://forgejo-eventsource-svc.ci:12000/forgejo"
)

// Tokens is where Sync keeps the accounts' tokens (OpenBao).
type Tokens interface {
	Read(ctx context.Context, path string) (map[string]string, error)
	Write(ctx context.Context, path string, data map[string]string) error
}

type account struct {
	name       string
	permission sdk.AccessMode
	token      string
	scopes     []sdk.AccessTokenScope
	path       string
	// check is a path a valid token reads (GET /user needs read:user, which no account's scope has)
	check string
}

var accounts = []account{
	{name: "deploy", permission: sdk.AccessModeWrite, token: "lab", scopes: []sdk.AccessTokenScope{sdk.AccessTokenScopeRepositoryWrite}, path: DeployPath, check: opsCheck},
	{name: "argocd", permission: sdk.AccessModeRead, token: "argocd", scopes: []sdk.AccessTokenScope{sdk.AccessTokenScopeRepositoryRead}, path: ArgoCDPath, check: opsCheck},
	// Read on ops/homelab; its token also creates org ci's repositories (write:organization) and pushes their first
	// commit (write:repository), which team BackstageTeam allows
	{name: Backstage, permission: sdk.AccessModeRead, token: "backstage", scopes: []sdk.AccessTokenScope{sdk.AccessTokenScopeOrganizationWrite, sdk.AccessTokenScopeRepositoryWrite}, path: BackstagePath, check: opsCheck},
}

const opsCheck = "/api/v1/repos/" + Org + "/" + Repo

// releaseAccounts are ops/releases' collaborators: Kargo writes, Argo CD reads (its token is argocd's on ops/homelab)
var releaseAccounts = []account{
	{name: Kargo, permission: sdk.AccessModeWrite, token: "kargo", scopes: []sdk.AccessTokenScope{sdk.AccessTokenScopeRepositoryWrite}, path: KargoPath, check: "/api/v1/repos/" + Org + "/" + ReleasesRepo},
	{name: "argocd", permission: sdk.AccessModeRead},
}

// ciBot's token writes the commit statuses of org ci's repositories (Forgejo asks for write on code)
var ciBot = account{name: CIBot, token: "pipeline", scopes: []sdk.AccessTokenScope{sdk.AccessTokenScopeRepositoryWrite}, path: CIBotPath, check: "/api/v1/repos/search?limit=1"}

// renovate's scopes are those Renovate's documentation asks for on Forgejo: branches and pull requests, its dashboard's
// issue, who it is, and the org's labels and teams
var renovate = account{name: Renovate, token: "renovate", scopes: []sdk.AccessTokenScope{sdk.AccessTokenScopeRepositoryWrite,
	sdk.AccessTokenScopeIssueWrite, sdk.AccessTokenScopeUserRead, sdk.AccessTokenScopeOrganizationRead}, path: RenovatePath, check: "/api/v1/user"}

// Sync makes orgs ops and ci match the design: what is right is kept, what is wrong is fixed, what is missing is
// created. It waits for Forgejo, and for the webhook's secret in
// OpenBao, until ctx ends.
func Sync(ctx context.Context, ep Endpoint, adminPassword string, tokens Tokens) error {
	if err := waitReady(ctx, ep); err != nil {
		return err
	}
	admin, err := newClient(ctx, ep, sdk.SetBasicAuth("forgejo_admin", adminPassword))
	if err != nil {
		return err
	}
	if err := ensureRepository(admin); err != nil {
		return err
	}
	for _, a := range accounts {
		if err := ensureUser(admin, a.name); err != nil {
			return err
		}
		if err := ensureCollaborator(admin, Repo, a); err != nil {
			return err
		}
	}
	if err := ensureProtection(admin, Repo, Branch, "deploy"); err != nil {
		return err
	}
	if err := ensureTagProtection(admin, Repo, ReleaseTags, "deploy"); err != nil {
		return err
	}
	for _, a := range accounts {
		if err := ensureToken(ctx, ep, admin, tokens, a); err != nil {
			return err
		}
	}
	if err := ensureRepo(admin, ReleasesRepo, ReleasesBranch, true); err != nil {
		return err
	}
	for _, a := range releaseAccounts {
		if err := ensureUser(admin, a.name); err != nil {
			return err
		}
		if err := ensureCollaborator(admin, ReleasesRepo, a); err != nil {
			return err
		}
	}
	if err := ensureProtection(admin, ReleasesRepo, ReleasesBranch, Kargo); err != nil {
		return err
	}
	if err := ensureToken(ctx, ep, admin, tokens, releaseAccounts[0]); err != nil {
		return err
	}
	developers, err := ensureCIOrg(admin)
	if err != nil {
		return err
	}
	if err := ensureUser(admin, CIBot); err != nil {
		return err
	}
	if _, err := ensureBotTeam(admin, CIBotTeam, CIBot, false, true, codeWrite); err != nil {
		return err
	}
	if _, err := ensureBotTeam(admin, BackstageTeam, Backstage, true, false, codeWrite); err != nil {
		return err
	}
	if err := ensureToken(ctx, ep, admin, tokens, ciBot); err != nil {
		return err
	}
	if err := ensureUser(admin, Renovate); err != nil {
		return err
	}
	// One app's repository that fails fails the sync, once the rest is right
	updates := ensureUpdates(admin, developers)
	if err := ensureToken(ctx, ep, admin, tokens, renovate); err != nil {
		return errors.Join(updates, err)
	}
	return errors.Join(updates, ensureCIWebhook(ctx, admin, tokens))
}

func newClient(ctx context.Context, ep Endpoint, auth sdk.ClientOption) (*sdk.Client, error) {
	client, err := sdk.NewClient(ep.URL, auth, sdk.SetContext(ctx), sdk.SetHTTPClient(ep.HTTP))
	if err != nil {
		return nil, fmt.Errorf("Forgejo client: %w", err)
	}
	return client, nil
}

func waitReady(ctx context.Context, ep Endpoint) error {
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep.URL+"/api/healthz", nil)
		if err != nil {
			return err
		}
		if resp, err := ep.HTTP.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("Forgejo at %s is not ready: %w", ep.URL, ctx.Err())
		case <-time.After(5 * time.Second):
		}
	}
}

func notFound(resp *sdk.Response) bool { return resp != nil && resp.StatusCode == http.StatusNotFound }

// ensureOrg creates org name private, or makes it private again (someone changed its visibility in Forgejo)
func ensureOrg(c *sdk.Client, name string) error {
	org, resp, err := c.GetOrg(name)
	if err != nil {
		if !notFound(resp) {
			return fmt.Errorf("org %s: %w", name, err)
		}
		if _, _, err := c.CreateOrg(sdk.CreateOrgOption{Name: name, Visibility: sdk.VisibleTypePrivate}); err != nil {
			return fmt.Errorf("create org %s: %w", name, err)
		}
		return nil
	}
	if org.Visibility == string(sdk.VisibleTypePrivate) {
		return nil
	}
	if _, err := c.EditOrg(name, sdk.EditOrgOption{Visibility: sdk.VisibleTypePrivate}); err != nil {
		return fmt.Errorf("make org %s private: %w", name, err)
	}
	return nil
}

func ensureRepository(c *sdk.Client) error {
	if err := ensureOrg(c, Org); err != nil {
		return err
	}
	// Empty: lab infra forgejo push gives it its first commit
	return ensureRepo(c, Repo, Branch, false)
}

// ensureRepo creates org ops' private repository name on branch; initialised, the branch exists before anyone pushes
func ensureRepo(c *sdk.Client, name, branch string, initialised bool) error {
	if _, resp, err := c.GetRepo(Org, name); err != nil {
		if !notFound(resp) {
			return fmt.Errorf("repository %s/%s: %w", Org, name, err)
		}
		if _, _, err := c.CreateOrgRepo(Org, sdk.CreateRepoOption{Name: name, Private: true, DefaultBranch: branch, AutoInit: initialised}); err != nil {
			return fmt.Errorf("create repository %s/%s: %w", Org, name, err)
		}
	}
	return nil
}

func randomPassword() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// ensureUser creates a restricted local user (it sees only the repositories it collaborates on) with a password
// nobody keeps: ensureToken sets a new one whenever it needs to log in as the user.
func ensureUser(c *sdk.Client, name string) error {
	// The SDK returns an empty value, not nil, with a 404: the status decides
	user, resp, err := c.GetUserInfo(name)
	if err != nil && !notFound(resp) {
		return fmt.Errorf("user %s: %w", name, err)
	}
	if notFound(resp) {
		password, err := randomPassword()
		if err != nil {
			return err
		}
		never := false
		private := sdk.VisibleTypePrivate
		if _, _, err := c.AdminCreateUser(sdk.CreateUserOption{
			Username: name, LoginName: name, FullName: name, Email: name + "@noreply.invalid", Password: password,
			MustChangePassword: &never, Visibility: &private,
		}); err != nil {
			return fmt.Errorf("create user %s: %w", name, err)
		}
	} else if user.SourceID != 0 {
		// Someone signed in with Kanidm under this name before sync created it: never turn that person into the
		// deploy account (their Kanidm login would keep working)
		return fmt.Errorf("user %s exists and is not a local account (authentication source %d): rename or delete it in Forgejo, then run sync again", name, user.SourceID)
	} else if user.Restricted {
		return nil
	}
	restricted := true
	if _, err := c.AdminEditUser(name, sdk.EditUserOption{LoginName: name, Restricted: &restricted}); err != nil {
		return fmt.Errorf("restrict user %s: %w", name, err)
	}
	return nil
}

func ensureCollaborator(c *sdk.Client, repo string, a account) error {
	permission := func() (sdk.AccessMode, error) {
		result, resp, err := c.CollaboratorPermission(Org, repo, a.name)
		if err != nil && !notFound(resp) {
			return "", fmt.Errorf("%s's permission on %s/%s: %w", a.name, Org, repo, err)
		}
		if notFound(resp) || result == nil {
			return sdk.AccessModeNone, nil
		}
		return result.Permission, nil
	}
	current, err := permission()
	if err != nil || current == a.permission {
		return err
	}
	desired := a.permission
	if _, err := c.AddCollaborator(Org, repo, a.name, sdk.AddCollaboratorOption{Permission: &desired}); err != nil {
		return fmt.Errorf("make %s a %s collaborator on %s/%s: %w", a.name, a.permission, Org, repo, err)
	}
	// Forgejo reports the highest grant: more than the collaborator's comes from a team (sync owns org ops; none
	// should grant anything)
	if current, err = permission(); err != nil {
		return err
	}
	if current != a.permission {
		return fmt.Errorf("%s has %s on %s/%s through a team or the org, not only %s as a collaborator: remove that grant in Forgejo", a.name, current, Org, repo, a.permission)
	}
	return nil
}

// ensureProtection lets only pusher push to repo's branch (deploy to ops/homelab's master, kargo to ops/releases'
// main); a protected branch cannot be deleted, and Forgejo refuses force pushes to it (the sandbox tests prove both).
func ensureProtection(c *sdk.Client, repo, branch, pusher string) error {
	allow := []string{pusher}
	current, resp, err := c.GetBranchProtection(Org, repo, branch)
	if err != nil && !notFound(resp) {
		return fmt.Errorf("protection of %s/%s: %w", repo, branch, err)
	}
	if notFound(resp) {
		_, _, err := c.CreateBranchProtection(Org, repo, sdk.CreateBranchProtectionOption{
			RuleName: branch, EnablePush: true, EnablePushWhitelist: true, PushWhitelistUsernames: allow,
		})
		if err != nil {
			return fmt.Errorf("protect %s/%s: %w", repo, branch, err)
		}
		return nil
	}
	if current.EnablePush && current.EnablePushWhitelist && reflect.DeepEqual(current.PushWhitelistUsernames, allow) &&
		len(current.PushWhitelistTeams) == 0 && !current.PushWhitelistDeployKeys &&
		current.ProtectedFilePatterns == "" && current.UnprotectedFilePatterns == "" {
		return nil
	}
	// Unprotected file patterns let any writer push matching files outside the allowlist
	on, off, none := true, false, ""
	_, _, err = c.EditBranchProtection(Org, repo, branch, sdk.EditBranchProtectionOption{
		EnablePush: &on, EnablePushWhitelist: &on, PushWhitelistUsernames: allow, PushWhitelistTeams: []string{}, PushWhitelistDeployKeys: &off,
		ProtectedFilePatterns: &none, UnprotectedFilePatterns: &none,
	})
	if err != nil {
		return fmt.Errorf("restore the protection of %s/%s: %w", repo, branch, err)
	}
	return nil
}

// ReleaseTags is the pattern of the release tags only deploy pushes to ops/homelab.
const ReleaseTags = "v*"

// ensureTagProtection lets only pusher create or delete repo's tags matching pattern: one rule, its allowlist pusher
// alone and no team; a changed rule is edited back. Rules with other patterns are left alone.
func ensureTagProtection(c *sdk.Client, repo, pattern, pusher string) error {
	allow := []string{pusher}
	rules, _, err := c.ListTagProtections(Org, repo, sdk.ListTagProtectionsOptions{})
	if err != nil {
		return fmt.Errorf("tag protections of %s: %w", repo, err)
	}
	for _, r := range rules {
		if r.NamePattern != pattern {
			continue
		}
		if reflect.DeepEqual(r.WhitelistUsernames, allow) && len(r.WhitelistTeams) == 0 {
			return nil
		}
		if _, _, err := c.EditTagProtection(Org, repo, r.ID, sdk.EditTagProtectionOption{WhitelistUsernames: allow, WhitelistTeams: []string{}}); err != nil {
			return fmt.Errorf("restore the tag protection %s of %s: %w", pattern, repo, err)
		}
		return nil
	}
	if _, _, err := c.CreateTagProtection(Org, repo, sdk.CreateTagProtectionOption{NamePattern: pattern, WhitelistUsernames: allow, WhitelistTeams: []string{}}); err != nil {
		return fmt.Errorf("protect the tags %s of %s: %w", pattern, repo, err)
	}
	return nil
}

// valid tells whether token still reads what its account reads (account.check).
func valid(ctx context.Context, ep Endpoint, token, check string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep.URL+check, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "token "+token)
	resp, err := ep.HTTP.Do(req)
	if err != nil {
		return false, fmt.Errorf("check a token against Forgejo: %w", err)
	}
	_ = resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("check a token against Forgejo: %s", resp.Status)
}

func ensureToken(ctx context.Context, ep Endpoint, admin *sdk.Client, tokens Tokens, a account) error {
	stored, err := tokens.Read(ctx, a.path)
	if err != nil {
		return err
	}
	if token := stored["token"]; token != "" {
		ok, err := valid(ctx, ep, token, a.check)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
	}
	password, err := randomPassword()
	if err != nil {
		return err
	}
	never := false
	if _, err := admin.AdminEditUser(a.name, sdk.EditUserOption{LoginName: a.name, Password: password, MustChangePassword: &never}); err != nil {
		return fmt.Errorf("reset %s's password: %w", a.name, err)
	}
	user, err := newClient(ctx, ep, sdk.SetBasicAuth(a.name, password))
	if err != nil {
		return err
	}
	existing, _, err := user.ListAccessTokens(a.name, sdk.ListAccessTokensOptions{})
	if err != nil {
		return fmt.Errorf("list %s's tokens: %w", a.name, err)
	}
	for _, t := range existing {
		if t.Name == a.token {
			if _, err := user.DeleteAccessTokenByID(ctx, a.name, t.ID); err != nil {
				return fmt.Errorf("delete %s's old token: %w", a.name, err)
			}
		}
	}
	created, _, err := user.CreateAccessToken(a.name, sdk.CreateAccessTokenOption{Name: a.token, Scopes: a.scopes})
	if err != nil {
		return fmt.Errorf("create %s's token: %w", a.name, err)
	}
	if created.Token == "" {
		return fmt.Errorf("Forgejo returned an empty token for %s", a.name)
	}
	return tokens.Write(ctx, a.path, map[string]string{"username": a.name, "token": created.Token})
}

// ensureCIOrg creates org ci and its team developers: write on code and pull requests of the repositories it is given
// or creates, never all of the org's; it returns the team's id
func ensureCIOrg(c *sdk.Client) (int64, error) {
	if err := ensureOrg(c, CIOrg); err != nil {
		return 0, err
	}
	return ensureTeam(c, CITeam, true, false, map[string]string{"repo.code": "write", "repo.pulls": "write"})
}

// codeWrite is a bot's team that only touches code
var codeWrite = map[string]string{"repo.code": "write"}

// ensureBotTeam keeps org ci's team name with write on units and bot its only member, and returns its id: pipeline (ci-bot) on every
// repository of the org (clones, commit statuses), creating none; templates (backstage) creating repositories, of
// which Forgejo makes the creator an admin collaborator (the threat model's G7)
func ensureBotTeam(c *sdk.Client, name, bot string, canCreate, all bool, units map[string]string) (int64, error) {
	id, err := ensureTeam(c, name, canCreate, all, units)
	if err != nil {
		return 0, err
	}
	var members []*sdk.User
	for page := 1; ; page++ {
		list, _, err := c.ListTeamMembers(id, sdk.ListTeamMembersOptions{ListOptions: sdk.ListOptions{Page: page, PageSize: 50}})
		if err != nil {
			return 0, fmt.Errorf("members of team %s/%s: %w", CIOrg, name, err)
		}
		members = append(members, list...)
		if len(list) < 50 {
			break
		}
	}
	present := false
	for _, m := range members {
		if m.UserName == bot {
			present = true
			continue
		}
		if _, err := c.RemoveTeamMember(id, m.UserName); err != nil {
			return 0, fmt.Errorf("remove %s from team %s/%s: %w", m.UserName, CIOrg, name, err)
		}
	}
	if !present {
		if _, err := c.AddTeamMember(id, bot); err != nil {
			return 0, fmt.Errorf("add %s to team %s/%s: %w", bot, CIOrg, name, err)
		}
	}
	return id, nil
}

// ensureUpdates gives Renovate's team exactly org ci's repositories that ask for it, each only after its default
// branch is protected: its token cannot write one, and a repository sync has not seen yet is invisible to it. One that
// fails is taken back, and the others go on. developers is team CITeam's id
func ensureUpdates(c *sdk.Client, developers int64) error {
	team, err := ensureBotTeam(c, RenovateTeam, Renovate, false, false,
		map[string]string{"repo.code": "write", "repo.pulls": "write", "repo.issues": "write"})
	if err != nil {
		return err
	}
	repos, err := allRepos(func(o sdk.ListOptions) ([]*sdk.Repository, *sdk.Response, error) {
		return c.ListOrgRepos(CIOrg, sdk.ListOrgReposOptions{ListOptions: o})
	})
	if err != nil {
		return fmt.Errorf("repositories of org %s: %w", CIOrg, err)
	}
	given, err := teamRepos(c, team, RenovateTeam)
	if err != nil {
		return err
	}
	developed, err := teamRepos(c, developers, CITeam)
	if err != nil {
		return err
	}
	var failed []error
	for _, r := range repos {
		people := []string{"Owners"}
		if developed[r.Name] {
			people = append(people, CITeam)
		}
		err := ensureUpdated(c, team, r, given[r.Name], people)
		if err == nil {
			continue
		}
		if _, resp, _ := c.GetRepo(CIOrg, r.Name); notFound(resp) {
			continue // deleted since it was listed
		}
		failed = append(failed, err)
		if given[r.Name] {
			failed = append(failed, takeBack(c, team, r.Name))
		}
	}
	return errors.Join(failed...)
}

// ensureUpdated protects r and gives it to Renovate's team when it asks, and takes it back when it no longer does
func ensureUpdated(c *sdk.Client, team int64, r *sdk.Repository, given bool, people []string) error {
	asked, err := asksForRenovate(c, r)
	if err != nil {
		return err
	}
	if !asked {
		if given {
			return takeBack(c, team, r.Name)
		}
		return nil
	}
	if err := ensureAppProtection(c, r.Name, r.DefaultBranch, people); err != nil {
		return err
	}
	if !given {
		if _, err := c.AddTeamRepository(team, CIOrg, r.Name); err != nil {
			return fmt.Errorf("give %s/%s to team %s: %w", CIOrg, r.Name, RenovateTeam, err)
		}
	}
	return nil
}

// takeBack removes repo from Renovate's team; one already gone from it is what was asked
func takeBack(c *sdk.Client, team int64, repo string) error {
	if resp, err := c.RemoveTeamRepository(team, CIOrg, repo); err != nil && !notFound(resp) {
		return fmt.Errorf("take %s/%s from team %s: %w", CIOrg, repo, RenovateTeam, err)
	}
	return nil
}

// teamRepos names the repositories org ci's team id holds
func teamRepos(c *sdk.Client, id int64, name string) (map[string]bool, error) {
	repos, err := allRepos(func(o sdk.ListOptions) ([]*sdk.Repository, *sdk.Response, error) {
		return c.ListTeamRepositories(id, sdk.ListTeamRepositoriesOptions{ListOptions: o})
	})
	if err != nil {
		return nil, fmt.Errorf("repositories of team %s/%s: %w", CIOrg, name, err)
	}
	held := map[string]bool{}
	for _, r := range repos {
		held[r.Name] = true
	}
	return held, nil
}

func allRepos(list func(sdk.ListOptions) ([]*sdk.Repository, *sdk.Response, error)) ([]*sdk.Repository, error) {
	var all []*sdk.Repository
	for page := 1; ; page++ {
		repos, _, err := list(sdk.ListOptions{Page: page, PageSize: 50})
		if err != nil {
			return nil, err
		}
		all = append(all, repos...)
		if len(repos) < 50 {
			return all, nil
		}
	}
}

// asksForRenovate tells whether r holds RenovateConfig on its default branch; an empty repository has none yet
func asksForRenovate(c *sdk.Client, r *sdk.Repository) (bool, error) {
	if r.Empty || r.Archived || r.DefaultBranch == "" {
		return false, nil
	}
	_, resp, err := c.GetContents(CIOrg, r.Name, r.DefaultBranch, RenovateConfig)
	if notFound(resp) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%s of %s/%s: %w", RenovateConfig, CIOrg, r.Name, err)
	}
	return true, nil
}

// ensureAppProtection lets only the teams people push to branch of org ci's repo and merge into it, a merge only once
// the golden path passed; Forgejo refuses force pushes to a protected branch and its deletion. It also drops a team
// without access to the repository from the lists without a word, so people holds only teams that have it
func ensureAppProtection(c *sdk.Client, repo, branch string, people []string) error {
	checks, nobody := []string{CIStatus}, []string{}
	current, resp, err := c.GetBranchProtection(CIOrg, repo, branch)
	if err != nil && !notFound(resp) {
		return fmt.Errorf("protection of %s/%s@%s: %w", CIOrg, repo, branch, err)
	}
	if notFound(resp) {
		_, resp, err := c.CreateBranchProtection(CIOrg, repo, sdk.CreateBranchProtectionOption{
			RuleName: branch, EnablePush: true, EnablePushWhitelist: true, PushWhitelistTeams: people,
			EnableMergeWhitelist: true, MergeWhitelistTeams: people, EnableStatusCheck: true, StatusCheckContexts: checks,
		})
		if err == nil {
			return nil
		}
		// 403: the rule exists by now (another sync made it), so it is checked like any other
		if resp == nil || resp.StatusCode != http.StatusForbidden {
			return fmt.Errorf("protect %s/%s@%s: %w", CIOrg, repo, branch, err)
		}
		var again error
		if current, _, again = c.GetBranchProtection(CIOrg, repo, branch); again != nil {
			return fmt.Errorf("protect %s/%s@%s: %w", CIOrg, repo, branch, errors.Join(err, again))
		}
	}
	same := func(got, want []string) bool {
		got, want = slices.Clone(got), slices.Clone(want)
		slices.Sort(got)
		slices.Sort(want)
		return slices.Equal(got, want)
	}
	if current.EnablePush && current.EnablePushWhitelist && same(current.PushWhitelistTeams, people) && len(current.PushWhitelistUsernames) == 0 &&
		!current.PushWhitelistDeployKeys && current.EnableMergeWhitelist && same(current.MergeWhitelistTeams, people) &&
		len(current.MergeWhitelistUsernames) == 0 && current.EnableStatusCheck && same(current.StatusCheckContexts, checks) &&
		current.UnprotectedFilePatterns == "" {
		return nil
	}
	on, off, none := true, false, ""
	if _, _, err := c.EditBranchProtection(CIOrg, repo, branch, sdk.EditBranchProtectionOption{
		EnablePush: &on, EnablePushWhitelist: &on, PushWhitelistTeams: people, PushWhitelistUsernames: nobody, PushWhitelistDeployKeys: &off,
		EnableMergeWhitelist: &on, MergeWhitelistTeams: people, MergeWhitelistUsernames: nobody,
		EnableStatusCheck: &on, StatusCheckContexts: checks, UnprotectedFilePatterns: &none,
	}); err != nil {
		return fmt.Errorf("restore the protection of %s/%s@%s: %w", CIOrg, repo, branch, err)
	}
	return nil
}

// ensureTeam keeps org ci's team name with write on units, creating org repositories or not, on all of the org's
// repositories or only those it is given; it returns the team's id
func ensureTeam(c *sdk.Client, name string, canCreate, all bool, units map[string]string) (int64, error) {
	var team *sdk.Team
	for page := 1; team == nil; page++ {
		teams, _, err := c.ListOrgTeams(CIOrg, sdk.ListTeamsOptions{ListOptions: sdk.ListOptions{Page: page, PageSize: 50}})
		if err != nil {
			return 0, fmt.Errorf("teams of org %s: %w", CIOrg, err)
		}
		for _, t := range teams {
			if t.Name == name {
				team = t
			}
		}
		if len(teams) < 50 {
			break
		}
	}
	if team == nil {
		created, _, err := c.CreateTeam(CIOrg, sdk.CreateTeamOption{Name: name, Permission: sdk.AccessModeWrite, CanCreateOrgRepo: canCreate,
			IncludesAllRepositories: all, UnitsMap: units})
		if err != nil {
			return 0, fmt.Errorf("create team %s/%s: %w", CIOrg, name, err)
		}
		return created.ID, nil
	}
	if team.Permission == sdk.AccessModeWrite && team.CanCreateOrgRepo == canCreate && team.IncludesAllRepositories == all && reflect.DeepEqual(team.UnitsMap, units) {
		return team.ID, nil
	}
	if _, err := c.EditTeam(team.ID, sdk.EditTeamOption{Name: name, Permission: sdk.AccessModeWrite, CanCreateOrgRepo: &canCreate,
		IncludesAllRepositories: &all, UnitsMap: units}); err != nil {
		return 0, fmt.Errorf("restore team %s/%s: %w", CIOrg, name, err)
	}
	return team.ID, nil
}

// ensureCIWebhook keeps org ci's webhook to Argo Events (WebhookURL): push and pull request events as JSON, with
// Authorization: Bearer <WebhookPath's secret>, which the EventSource checks. Forgejo never shows the header, so
// WebhookAppliedPath records which hook got which secret's hash: the hook is rewritten only when the secret or the
// hook changed. Other hooks are left alone; a second hook to the same URL is deleted.
func ensureCIWebhook(ctx context.Context, c *sdk.Client, tokens Tokens) error {
	secret, err := webhookSecret(ctx, tokens)
	if err != nil {
		return err
	}
	header := "Bearer " + secret
	sum := sha256.Sum256([]byte(header))
	hash := hex.EncodeToString(sum[:])
	events := []string{"push", "pull_request"}
	config := map[string]string{"url": WebhookURL, "content_type": "json"}

	var ours []*sdk.Hook
	for page := 1; ; page++ {
		hooks, _, err := c.ListOrgHooks(CIOrg, sdk.ListHooksOptions{ListOptions: sdk.ListOptions{Page: page, PageSize: 50}})
		if err != nil {
			return fmt.Errorf("webhooks of org %s: %w", CIOrg, err)
		}
		for _, h := range hooks {
			if h.Config["url"] == WebhookURL {
				ours = append(ours, h)
			}
		}
		if len(hooks) < 50 {
			break
		}
	}
	for _, extra := range ours[min(1, len(ours)):] {
		if _, err := c.DeleteOrgHook(CIOrg, extra.ID); err != nil {
			return fmt.Errorf("delete a second webhook of org %s to %s: %w", CIOrg, WebhookURL, err)
		}
	}
	applied, err := tokens.Read(ctx, WebhookAppliedPath)
	if err != nil {
		return err
	}
	var id int64
	if len(ours) == 0 {
		created, _, err := c.CreateOrgHook(CIOrg, sdk.CreateHookOption{Type: sdk.HookTypeForgejo, Config: config, Events: events, Active: true,
			AuthorizationHeader: header})
		if err != nil {
			return fmt.Errorf("create org %s's webhook: %w", CIOrg, err)
		}
		id = created.ID
	} else {
		hook := ours[0]
		id = hook.ID
		right := hook.Type == string(sdk.HookTypeForgejo) && hook.Active && ciHookEvents(hook.Events) &&
			hook.Config["content_type"] == "json" && applied["id"] == fmt.Sprint(id) && applied["header_sha256"] == hash
		if right {
			return nil
		}
		active := true
		if _, err := c.EditOrgHook(CIOrg, id, sdk.EditHookOption{Config: config, Events: events, Active: &active, AuthorizationHeader: header}); err != nil {
			return fmt.Errorf("restore org %s's webhook: %w", CIOrg, err)
		}
	}
	return tokens.Write(ctx, WebhookAppliedPath, map[string]string{"id": fmt.Sprint(id), "header_sha256": hash})
}

// ciHookEvents reports whether a hook's events are the ones ensureCIWebhook sets as Forgejo returns them: it expands
// pull_request into its whole group (assign, label, review, sync…), so the list is compared as that group and push,
// with pull_request_sync (a pushed pull request's synchronized) required and nothing outside them
func ciHookEvents(events []string) bool {
	for _, e := range events {
		if e != "push" && e != "pull_request" && !strings.HasPrefix(e, "pull_request_") {
			return false
		}
	}
	return slices.Contains(events, "push") && slices.Contains(events, "pull_request") && slices.Contains(events, "pull_request_sync")
}

// webhookSecret waits for platform/generated-secrets to push the webhook's secret (a first install), until ctx ends
func webhookSecret(ctx context.Context, tokens Tokens) (string, error) {
	for {
		stored, err := tokens.Read(ctx, WebhookPath)
		if err != nil {
			return "", err
		}
		if secret := stored["token"]; secret != "" {
			return secret, nil
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("%s is not in OpenBao (platform/generated-secrets pushes it): %w", WebhookPath, ctx.Err())
		case <-time.After(5 * time.Second):
		}
	}
}
