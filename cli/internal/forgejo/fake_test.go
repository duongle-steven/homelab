package forgejo

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
)

type fakeUser struct {
	loginName  string
	sourceID   int64
	password   string
	restricted bool
	fullName   string
	tokens     map[int64]fakeToken
}

type fakeTeam struct {
	org                     string
	name, permission        string
	canCreateOrgRepo        bool
	includesAllRepositories bool
	units                   map[string]string
	members                 []string
	repos                   []string
}

// fakeHook is an org's webhook; Forgejo stores its authorization header but never shows it
type fakeHook struct {
	org, url, kind, contentType, header string
	events                              []string
	active                              bool
}

type fakeApp struct {
	name, clientID, secret string
	confidential           bool
	redirects              []string
}

type fakeToken struct {
	name, sha1 string
	scopes     []string
}

// fakeForgejo implements the API calls Sync makes, in memory; writes counts every mutating request.
type fakeForgejo struct {
	mu    sync.Mutex
	admin string
	// orgs holds each org's visibility
	orgs          map[string]string
	repo          bool
	users         map[string]*fakeUser
	collaborators map[string]string
	// teams grants a permission through a team (Forgejo reports the higher one)
	teams      map[string]string
	protection map[string]any
	// tagProtections are ops/homelab's protected tags by id
	tagProtections map[int64]map[string]any
	// releases is ops/releases (Kargo's versions): its own collaborators and protection
	releases fakeRepo
	orgTeams map[int64]*fakeTeam
	// ciRepos are org ci's repositories; changes lists what was written to them and to teams' repositories, in order
	ciRepos map[string]*fakeCIRepo
	changes []string
	apps    map[int64]*fakeApp
	hooks   map[int64]*fakeHook
	writes  int
	nextID  int64
}

type fakeRepo struct {
	exists        bool
	branch        string
	autoInit      bool
	collaborators map[string]string
	protection    map[string]any
}

type fakeCIRepo struct {
	branch     string
	empty      bool
	files      []string
	protection map[string]any
	archived   bool
	// refuses answers 500 to a new protection, raced is one another sync makes first (403), deleted is gone once listed
	refuses, deleted bool
	raced            map[string]any
}

// accessible keeps the teams of a protection's lists that reach org ci's repository name, as Forgejo does without a word
func (f *fakeForgejo) accessible(name string, body map[string]any) {
	for _, key := range []string{"push_whitelist_teams", "merge_whitelist_teams"} {
		asked, ok := body[key].([]any)
		if !ok {
			continue
		}
		body[key] = slices.DeleteFunc(asked, func(team any) bool {
			for _, t := range f.orgTeams {
				if t.org == CIOrg && t.name == team && (t.includesAllRepositories || slices.Contains(t.repos, name)) {
					return false
				}
			}
			return team != "Owners"
		})
	}
}

func (r *fakeCIRepo) json(name string) map[string]any {
	return map[string]any{"id": crc32.ChecksumIEEE([]byte(name)), "name": name, "default_branch": r.branch, "empty": r.empty, "archived": r.archived}
}

func newFakeForgejo(t *testing.T) (*fakeForgejo, Endpoint) {
	f := &fakeForgejo{admin: "admin-password", orgs: map[string]string{}, ciRepos: map[string]*fakeCIRepo{}, orgTeams: map[int64]*fakeTeam{}, apps: map[int64]*fakeApp{}, hooks: map[int64]*fakeHook{}, users: map[string]*fakeUser{}, collaborators: map[string]string{}, teams: map[string]string{},
		releases: fakeRepo{collaborators: map[string]string{}}}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	return f, Endpoint{URL: server.URL, HTTP: server.Client()}
}

func (f *fakeForgejo) who(r *http.Request) string {
	if user, password, ok := r.BasicAuth(); ok {
		if user == "forgejo_admin" && password == f.admin {
			return "forgejo_admin"
		}
		if u := f.users[user]; u != nil && u.password == password {
			return user
		}
		return ""
	}
	if token := strings.TrimPrefix(r.Header.Get("Authorization"), "token "); token != "" {
		for name, u := range f.users {
			for _, tk := range u.tokens {
				if tk.sha1 == token {
					return name
				}
			}
		}
	}
	return ""
}

func (f *fakeForgejo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	if r.Method != http.MethodGet {
		f.writes++
	}
	reply := func(code int, body any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if body != nil {
			_ = json.NewEncoder(w).Encode(body)
		}
	}
	var body map[string]any
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	if r.URL.Path == "/api/healthz" {
		reply(http.StatusOK, map[string]string{"status": "pass"})
		return
	}
	if path == "/version" {
		reply(http.StatusOK, map[string]string{"version": "16.0.6"})
		return
	}
	if r.URL.Path == "/login/oauth/access_token" && r.Method == http.MethodPost {
		// As Forgejo with a code it never issued: refused either way, "invalid client secret" for a wrong secret.
		// It changes nothing, so it is no write
		f.writes--
		_ = r.ParseForm()
		description := "client is not authorized"
		for _, app := range f.apps {
			if app.clientID == r.PostForm.Get("client_id") && app.secret != r.PostForm.Get("client_secret") {
				description = "invalid client secret"
			}
		}
		reply(http.StatusBadRequest, map[string]string{"error": "unauthorized_client", "error_description": description})
		return
	}
	who := f.who(r)
	if who == "" {
		reply(http.StatusUnauthorized, map[string]string{"message": "unauthorized"})
		return
	}
	admin := who == "forgejo_admin"
	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch {
	case len(parts) == 2 && parts[0] == "orgs" && r.Method == http.MethodGet && admin:
		if _, ok := f.orgs[parts[1]]; !ok {
			reply(http.StatusNotFound, nil)
			return
		}
		reply(http.StatusOK, map[string]any{"username": parts[1], "visibility": f.orgs[parts[1]]})
	case len(parts) == 2 && parts[0] == "orgs" && r.Method == http.MethodPatch && admin:
		if visibility, ok := body["visibility"].(string); ok {
			f.orgs[parts[1]] = visibility
		}
		reply(http.StatusOK, map[string]any{"username": parts[1], "visibility": f.orgs[parts[1]]})
	case path == "/orgs" && r.Method == http.MethodPost && admin:
		name := body["username"].(string)
		visibility, _ := body["visibility"].(string)
		f.orgs[name] = visibility
		reply(http.StatusCreated, map[string]any{"username": name, "visibility": visibility})
	case len(parts) == 3 && parts[0] == "orgs" && parts[2] == "teams" && admin:
		if _, ok := f.orgs[parts[1]]; !ok {
			reply(http.StatusNotFound, nil)
			return
		}
		if r.Method == http.MethodPost {
			f.nextID++
			f.orgTeams[f.nextID] = &fakeTeam{org: parts[1]}
			f.orgTeams[f.nextID].edit(body)
			reply(http.StatusCreated, f.orgTeams[f.nextID].json(f.nextID))
			return
		}
		list := []map[string]any{}
		for id, team := range f.orgTeams {
			if team.org == parts[1] {
				list = append(list, team.json(id))
			}
		}
		reply(http.StatusOK, page(r, list))
	case len(parts) == 2 && parts[0] == "teams" && r.Method == http.MethodPatch && admin:
		var id int64
		_, _ = fmt.Sscan(parts[1], &id)
		team := f.orgTeams[id]
		if team == nil {
			reply(http.StatusNotFound, nil)
			return
		}
		team.edit(body)
		reply(http.StatusOK, team.json(id))
	case len(parts) == 4 && parts[0] == "teams" && parts[2] == "members" && admin:
		var id int64
		_, _ = fmt.Sscan(parts[1], &id)
		team := f.orgTeams[id]
		if team == nil {
			reply(http.StatusNotFound, nil)
			return
		}
		switch r.Method {
		case http.MethodPut:
			if !slices.Contains(team.members, parts[3]) {
				team.members = append(team.members, parts[3])
			}
		case http.MethodDelete:
			team.members = slices.DeleteFunc(team.members, func(m string) bool { return m == parts[3] })
		}
		reply(http.StatusNoContent, nil)
	case len(parts) == 3 && parts[0] == "teams" && parts[2] == "members" && r.Method == http.MethodGet && admin:
		var id int64
		_, _ = fmt.Sscan(parts[1], &id)
		list := []map[string]any{}
		if team := f.orgTeams[id]; team != nil {
			for i, m := range team.members {
				list = append(list, map[string]any{"id": i, "login": m})
			}
		}
		reply(http.StatusOK, page(r, list))
	case len(parts) == 3 && parts[0] == "orgs" && parts[2] == "hooks" && admin:
		if r.Method == http.MethodPost {
			f.nextID++
			f.hooks[f.nextID] = &fakeHook{org: parts[1]}
			f.hooks[f.nextID].edit(body)
			reply(http.StatusCreated, f.hooks[f.nextID].json(f.nextID))
			return
		}
		list := []map[string]any{}
		for id, h := range f.hooks {
			if h.org == parts[1] {
				list = append(list, h.json(id))
			}
		}
		reply(http.StatusOK, page(r, list))
	case len(parts) == 4 && parts[0] == "orgs" && parts[2] == "hooks" && admin:
		var id int64
		_, _ = fmt.Sscan(parts[3], &id)
		h := f.hooks[id]
		if h == nil || h.org != parts[1] {
			reply(http.StatusNotFound, nil)
			return
		}
		if r.Method == http.MethodDelete {
			delete(f.hooks, id)
			reply(http.StatusNoContent, nil)
			return
		}
		h.edit(body)
		reply(http.StatusOK, h.json(id))
	case strings.HasPrefix(path, "/user/applications/oauth2/") && r.Method == http.MethodDelete && admin:
		var id int64
		_, _ = fmt.Sscan(parts[len(parts)-1], &id)
		delete(f.apps, id)
		reply(http.StatusNoContent, nil)
	case path == "/user" && r.Method == http.MethodGet:
		reply(http.StatusOK, map[string]any{"login": who})
	case path == "/orgs/ci/repos" && r.Method == http.MethodGet && admin:
		list := []map[string]any{}
		for _, name := range slices.Sorted(maps.Keys(f.ciRepos)) {
			list = append(list, f.ciRepos[name].json(name))
		}
		reply(http.StatusOK, page(r, list))
	case len(parts) >= 3 && parts[0] == "teams" && parts[2] == "repos" && admin:
		var id int64
		_, _ = fmt.Sscan(parts[1], &id)
		team := f.orgTeams[id]
		if team == nil {
			reply(http.StatusNotFound, nil)
			return
		}
		if r.Method == http.MethodGet {
			list := []map[string]any{}
			for _, name := range team.repos {
				list = append(list, f.ciRepos[name].json(name))
			}
			reply(http.StatusOK, page(r, list))
			return
		}
		f.changes = append(f.changes, r.Method+" "+team.name+" "+parts[4])
		team.repos = slices.DeleteFunc(team.repos, func(n string) bool { return n == parts[4] })
		if r.Method == http.MethodPut {
			team.repos = append(team.repos, parts[4])
		}
		reply(http.StatusNoContent, nil)
	case len(parts) == 3 && parts[0] == "repos" && parts[1] == "ci" && r.Method == http.MethodGet && f.ciRepos[parts[2]] != nil && !f.ciRepos[parts[2]].deleted && admin:
		reply(http.StatusOK, f.ciRepos[parts[2]].json(parts[2]))
	case len(parts) >= 4 && parts[0] == "repos" && parts[1] == "ci" && f.ciRepos[parts[2]] != nil && admin:
		repo := f.ciRepos[parts[2]]
		switch {
		case parts[3] == "contents" && r.Method == http.MethodGet && slices.Contains(repo.files, parts[4]) && r.URL.Query().Get("ref") == repo.branch:
			reply(http.StatusOK, map[string]any{"name": parts[4]})
		case parts[3] == "branch_protections" && r.Method == http.MethodPost && repo.raced != nil:
			repo.protection, repo.raced = repo.raced, nil
			reply(http.StatusForbidden, nil)
		case parts[3] == "branch_protections" && r.Method == http.MethodPost && !repo.refuses:
			f.accessible(parts[2], body)
			f.changes = append(f.changes, "protect "+parts[2])
			repo.protection = body
			reply(http.StatusCreated, body)
		case parts[3] == "branch_protections" && r.Method == http.MethodPost:
			reply(http.StatusInternalServerError, nil)
		case parts[3] == "branch_protections" && repo.protection != nil && repo.protection["rule_name"] == parts[4]:
			if r.Method == http.MethodPatch {
				f.accessible(parts[2], body)
				for k, v := range body {
					if v != nil {
						repo.protection[k] = v
					}
				}
			}
			reply(http.StatusOK, repo.protection)
		default:
			reply(http.StatusNotFound, nil)
		}
	case path == "/repos/search" && r.Method == http.MethodGet:
		reply(http.StatusOK, map[string]any{"ok": true, "data": []any{}})
	case path == "/user/applications/oauth2" && r.Method == http.MethodGet && admin:
		// As Forgejo: the list never holds a secret
		list := []map[string]any{}
		for id, app := range f.apps {
			list = append(list, map[string]any{"id": id, "name": app.name, "client_id": app.clientID,
				"confidential_client": app.confidential, "redirect_uris": app.redirects})
		}
		reply(http.StatusOK, page(r, list))
	case strings.HasPrefix(path, "/user/applications/oauth2") && (r.Method == http.MethodPost || r.Method == http.MethodPatch) && admin:
		var id int64
		if r.Method == http.MethodPost {
			f.nextID++
			id = f.nextID
			f.apps[id] = &fakeApp{clientID: fmt.Sprintf("client-%d", id)}
		} else if _, err := fmt.Sscan(parts[len(parts)-1], &id); err != nil || f.apps[id] == nil {
			reply(http.StatusNotFound, nil)
			return
		}
		app := f.apps[id]
		app.name, _ = body["name"].(string)
		app.confidential, _ = body["confidential_client"].(bool)
		app.redirects = nil
		for _, u := range body["redirect_uris"].([]any) {
			app.redirects = append(app.redirects, u.(string))
		}
		// As Forgejo: creating or updating an application issues a new secret
		f.nextID++
		app.secret = fmt.Sprintf("oauth-secret-%d", f.nextID)
		reply(http.StatusCreated, map[string]any{"id": id, "name": app.name, "client_id": app.clientID, "client_secret": app.secret,
			"confidential_client": app.confidential, "redirect_uris": app.redirects})
	case path == "/repos/ops/homelab" && r.Method == http.MethodGet:
		if !f.repo || (!admin && f.collaborators[who] == "") {
			reply(http.StatusNotFound, nil)
			return
		}
		reply(http.StatusOK, map[string]any{"name": "homelab", "private": true, "default_branch": "master"})
	case path == "/repos/ops/releases" && r.Method == http.MethodGet:
		if !f.releases.exists || (!admin && f.releases.collaborators[who] == "") {
			reply(http.StatusNotFound, nil)
			return
		}
		reply(http.StatusOK, map[string]any{"name": "releases", "private": true, "default_branch": f.releases.branch})
	case (path == "/orgs/ops/repos" || path == "/org/ops/repos") && r.Method == http.MethodPost && admin && body["name"] == "releases":
		if body["private"] != true {
			reply(http.StatusUnprocessableEntity, map[string]any{"message": fmt.Sprint(body)})
			return
		}
		f.releases.exists, f.releases.branch = true, fmt.Sprint(body["default_branch"])
		f.releases.autoInit, _ = body["auto_init"].(bool)
		reply(http.StatusCreated, map[string]any{"name": "releases"})
	case (path == "/orgs/ops/repos" || path == "/org/ops/repos") && r.Method == http.MethodPost && admin:
		if body["private"] != true || body["default_branch"] != "master" {
			reply(http.StatusUnprocessableEntity, map[string]any{"message": fmt.Sprint(body)})
			return
		}
		f.repo = true
		reply(http.StatusCreated, map[string]any{"name": "homelab"})
	case len(parts) == 2 && parts[0] == "users" && r.Method == http.MethodGet && admin:
		u := f.users[parts[1]]
		if u == nil {
			reply(http.StatusNotFound, nil)
			return
		}
		reply(http.StatusOK, map[string]any{"login": parts[1], "login_name": u.loginName, "source_id": u.sourceID, "restricted": u.restricted})
	case path == "/admin/users" && r.Method == http.MethodPost && admin:
		name := body["username"].(string)
		login, _ := body["login_name"].(string)
		f.users[name] = &fakeUser{loginName: login, password: body["password"].(string), tokens: map[int64]fakeToken{}}
		f.users[name].fullName, _ = body["full_name"].(string)
		reply(http.StatusCreated, map[string]any{"login": name})
	case len(parts) == 3 && parts[0] == "admin" && parts[1] == "users" && r.Method == http.MethodPatch && admin:
		u := f.users[parts[2]]
		if p, _ := body["password"].(string); p != "" {
			u.password = p
		}
		if restricted, ok := body["restricted"].(bool); ok {
			u.restricted = restricted
		}
		reply(http.StatusOK, map[string]any{"login": parts[2]})
	case len(parts) == 6 && parts[3] == "collaborators" && parts[5] == "permission" && admin:
		// As Forgejo: 200 "none" for a user without access, the highest of collaborator and team otherwise
		rank := map[string]int{"": 0, "none": 0, "read": 1, "write": 2, "admin": 3}
		permission := f.collaboratorsOf(parts[2])[parts[4]]
		if rank[f.teams[parts[4]]] > rank[permission] {
			permission = f.teams[parts[4]]
		}
		if permission == "" {
			permission = "none"
		}
		reply(http.StatusOK, map[string]any{"permission": permission})
	case len(parts) == 5 && parts[3] == "collaborators" && r.Method == http.MethodPut && admin:
		f.collaboratorsOf(parts[2])[parts[4]] = body["permission"].(string)
		reply(http.StatusNoContent, nil)
	case path == "/repos/ops/releases/branch_protections/main" && r.Method == http.MethodGet && admin:
		if f.releases.protection == nil {
			reply(http.StatusNotFound, nil)
			return
		}
		reply(http.StatusOK, f.releases.protection)
	case path == "/repos/ops/releases/branch_protections" && r.Method == http.MethodPost && admin:
		f.releases.protection = body
		reply(http.StatusCreated, body)
	case path == "/repos/ops/releases/branch_protections/main" && r.Method == http.MethodPatch && admin:
		for k, v := range body {
			if v != nil {
				f.releases.protection[k] = v
			}
		}
		reply(http.StatusOK, f.releases.protection)
	case path == "/repos/ops/homelab/tag_protections" && r.Method == http.MethodGet && admin:
		list := []map[string]any{}
		ids := make([]int64, 0, len(f.tagProtections))
		for id := range f.tagProtections {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			list = append(list, f.tagProtections[id])
		}
		reply(http.StatusOK, list)
	case path == "/repos/ops/homelab/tag_protections" && r.Method == http.MethodPost && admin:
		if f.tagProtections == nil {
			f.tagProtections = map[int64]map[string]any{}
		}
		f.nextID++
		body["id"] = f.nextID
		f.tagProtections[f.nextID] = body
		reply(http.StatusCreated, body)
	case len(parts) == 5 && path[:len("/repos/ops/homelab/tag_protections/")] == "/repos/ops/homelab/tag_protections/" && r.Method == http.MethodPatch && admin:
		var id int64
		_, _ = fmt.Sscan(parts[4], &id)
		tp := f.tagProtections[id]
		if tp == nil {
			reply(http.StatusNotFound, nil)
			return
		}
		for k, v := range body {
			if v != nil {
				tp[k] = v
			}
		}
		reply(http.StatusOK, tp)
	case path == "/repos/ops/homelab/branch_protections/master" && r.Method == http.MethodGet && admin:
		if f.protection == nil {
			reply(http.StatusNotFound, nil)
			return
		}
		reply(http.StatusOK, f.protection)
	case path == "/repos/ops/homelab/branch_protections" && r.Method == http.MethodPost && admin:
		f.protection = body
		reply(http.StatusCreated, body)
	case path == "/repos/ops/homelab/branch_protections/master" && r.Method == http.MethodPatch && admin:
		// As Forgejo: a null field is left unchanged
		for k, v := range body {
			if v != nil {
				f.protection[k] = v
			}
		}
		reply(http.StatusOK, f.protection)
	case len(parts) >= 3 && parts[0] == "users" && parts[2] == "tokens" && who == parts[1]:
		u := f.users[who]
		switch r.Method {
		case http.MethodGet:
			list := []map[string]any{}
			for id, tk := range u.tokens {
				list = append(list, map[string]any{"id": id, "name": tk.name})
			}
			reply(http.StatusOK, list)
		case http.MethodPost:
			f.nextID++
			scopes := []string{}
			for _, s := range body["scopes"].([]any) {
				scopes = append(scopes, s.(string))
			}
			tk := fakeToken{name: body["name"].(string), sha1: fmt.Sprintf("token-%s-%d", who, f.nextID), scopes: scopes}
			u.tokens[f.nextID] = tk
			reply(http.StatusCreated, map[string]any{"id": f.nextID, "name": tk.name, "sha1": tk.sha1})
		case http.MethodDelete:
			var id int64
			_, _ = fmt.Sscan(parts[3], &id)
			delete(u.tokens, id)
			reply(http.StatusNoContent, nil)
		}
	default:
		reply(http.StatusNotFound, map[string]string{"message": r.Method + " " + path + " as " + who})
	}
}

func (t *fakeTeam) edit(body map[string]any) {
	t.name, _ = body["name"].(string)
	t.permission, _ = body["permission"].(string)
	t.canCreateOrgRepo, _ = body["can_create_org_repo"].(bool)
	t.includesAllRepositories, _ = body["includes_all_repositories"].(bool)
	t.units = map[string]string{}
	units, _ := body["units_map"].(map[string]any)
	for k, v := range units {
		t.units[k] = v.(string)
	}
}

// pullRequestGroup is what Forgejo adds to a hook created with event pull_request
var pullRequestGroup = []string{"pull_request_assign", "pull_request_label", "pull_request_milestone", "pull_request_comment",
	"pull_request_review_approved", "pull_request_review_rejected", "pull_request_review_comment", "pull_request_sync",
	"pull_request_review_request"}

func (h *fakeHook) edit(body map[string]any) {
	if kind, ok := body["type"].(string); ok {
		h.kind = kind
	}
	if config, ok := body["config"].(map[string]any); ok {
		h.url, _ = config["url"].(string)
		h.contentType, _ = config["content_type"].(string)
	}
	if events, ok := body["events"].([]any); ok {
		h.events = nil
		for _, e := range events {
			h.events = append(h.events, e.(string))
			// Forgejo expands pull_request into its group, and returns the group
			if e == "pull_request" {
				h.events = append(h.events, pullRequestGroup...)
			}
		}
	}
	if active, ok := body["active"].(bool); ok {
		h.active = active
	}
	if header, ok := body["authorization_header"].(string); ok && header != "" {
		h.header = header
	}
}

// As Forgejo: the header is not in the answer
func (h *fakeHook) json(id int64) map[string]any {
	return map[string]any{"id": id, "type": h.kind, "events": h.events, "active": h.active,
		"config": map[string]string{"url": h.url, "content_type": h.contentType}}
}

func (t *fakeTeam) json(id int64) map[string]any {
	return map[string]any{"id": id, "name": t.name, "permission": t.permission, "can_create_org_repo": t.canCreateOrgRepo,
		"includes_all_repositories": t.includesAllRepositories, "units_map": t.units}
}

// page serves one page of list (Forgejo's page and limit), so callers must follow pages
func page(r *http.Request, list []map[string]any) []map[string]any {
	sort.Slice(list, func(i, j int) bool { return fmt.Sprint(list[i]["id"]) < fmt.Sprint(list[j]["id"]) })
	n, size := 1, 50
	_, _ = fmt.Sscan(r.URL.Query().Get("page"), &n)
	_, _ = fmt.Sscan(r.URL.Query().Get("limit"), &size)
	start := (n - 1) * size
	if start >= len(list) {
		return []map[string]any{}
	}
	return list[start:min(start+size, len(list))]
}

type memoryTokens map[string]map[string]string

func (m memoryTokens) Read(_ context.Context, path string) (map[string]string, error) {
	return m[path], nil
}
func (m memoryTokens) Write(_ context.Context, path string, data map[string]string) error {
	m[path] = data
	return nil
}

// collaboratorsOf is the collaborator map of ops/<repo>
func (f *fakeForgejo) collaboratorsOf(repo string) map[string]string {
	if repo == "releases" {
		return f.releases.collaborators
	}
	return f.collaborators
}
