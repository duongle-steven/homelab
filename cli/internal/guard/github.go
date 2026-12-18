package guard

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// GitHub reads check runs and pull requests from GitHub's REST API. The repository is public, so a token is optional:
// it only raises the limit from 60 requests an hour per address to 5000.
type GitHub struct {
	BaseURL string // https://api.github.com
	HTTP    *http.Client
	Token   string // optional
}

// Run is one check run.
type Run struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"html_url"`
}

func (g GitHub) get(ctx context.Context, path string, query url.Values, into any) error {
	_, err := g.getOptional(ctx, path, query, into, 0)
	return err
}

// getOptional is get, except that a response with status missing (404, or 422 for an unknown ref) is found == false.
func (g GitHub) getOptional(ctx context.Context, path string, query url.Values, into any, missing ...int) (bool, error) {
	u := g.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if g.Token != "" {
		req.Header.Set("Authorization", "Bearer "+g.Token)
	}
	resp, err := g.HTTP.Do(req)
	if err != nil {
		return false, fmt.Errorf("GitHub API: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	for _, m := range missing {
		if m != 0 && resp.StatusCode == m {
			return false, nil
		}
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return false, fmt.Errorf("GitHub API %s: %s: %s", path, resp.Status, body)
	}
	return true, json.NewDecoder(resp.Body).Decode(into)
}

// LatestRun is the newest check run named name on commit sha (the highest ID: a rerun or a second workflow
// reporting the same name lists several), or nil when none ran.
func (g GitHub) LatestRun(ctx context.Context, repository, sha, name string) (*Run, error) {
	var page struct {
		Runs []Run `json:"check_runs"`
	}
	if err := g.get(ctx, "/repos/"+repository+"/commits/"+sha+"/check-runs", url.Values{"check_name": {name}, "per_page": {"100"}}, &page); err != nil {
		return nil, err
	}
	var latest *Run
	for i := range page.Runs {
		if latest == nil || page.Runs[i].ID > latest.ID {
			latest = &page.Runs[i]
		}
	}
	return latest, nil
}

// MergedPullHead is the head commit of the pull request merged into master as sha, or "" when none was.
func (g GitHub) MergedPullHead(ctx context.Context, repository, sha string) (string, error) {
	var pulls []struct {
		MergedAt       *string `json:"merged_at"`
		MergeCommitSHA string  `json:"merge_commit_sha"`
		Base           struct {
			Ref string `json:"ref"`
		} `json:"base"`
		Head struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	if err := g.get(ctx, "/repos/"+repository+"/commits/"+sha+"/pulls", nil, &pulls); err != nil {
		return "", err
	}
	for _, p := range pulls {
		if p.MergedAt != nil && *p.MergedAt != "" && p.Base.Ref == "master" && p.MergeCommitSHA == sha {
			return p.Head.SHA, nil
		}
	}
	return "", nil
}

// Release is a GitHub Release.
type Release struct {
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	URL        string `json:"html_url"`
}

// Release is the GitHub Release of tag, nil when there is none.
func (g GitHub) Release(ctx context.Context, repository, tag string) (*Release, error) {
	var r Release
	found, err := g.getOptional(ctx, "/repos/"+repository+"/releases/tags/"+url.PathEscape(tag), nil, &r, http.StatusNotFound)
	if err != nil || !found {
		return nil, err
	}
	return &r, nil
}

// TagCommit is the commit GitHub's tag names, "" when GitHub has no such ref.
func (g GitHub) TagCommit(ctx context.Context, repository, tag string) (string, error) {
	var c struct {
		SHA string `json:"sha"`
	}
	found, err := g.getOptional(ctx, "/repos/"+repository+"/commits/"+url.PathEscape(tag), nil, &c, http.StatusNotFound, http.StatusUnprocessableEntity)
	if err != nil || !found {
		return "", err
	}
	return c.SHA, nil
}

// WorkflowRun is one workflow run; its status and conclusion are its newest attempt's.
type WorkflowRun struct {
	ID         int64  `json:"id"`
	HeadBranch string `json:"head_branch"` // the tag's name for a run a tag push started
	Event      string `json:"event"`
	Path       string `json:"path"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Attempt    int    `json:"run_attempt"`
	URL        string `json:"html_url"`
}

// WorkflowRuns are the runs a push started on sha.
func (g GitHub) WorkflowRuns(ctx context.Context, repository, sha string) ([]WorkflowRun, error) {
	var page struct {
		Runs []WorkflowRun `json:"workflow_runs"`
	}
	err := g.get(ctx, "/repos/"+repository+"/actions/runs", url.Values{"head_sha": {sha}, "event": {"push"}, "per_page": {"100"}}, &page)
	return page.Runs, err
}

// JobConclusion is the conclusion of the job named name in a run's newest attempt, "" when it has none.
func (g GitHub) JobConclusion(ctx context.Context, repository string, runID int64, name string) (string, error) {
	var page struct {
		Jobs []struct {
			Name       string `json:"name"`
			Conclusion string `json:"conclusion"`
		} `json:"jobs"`
	}
	if err := g.get(ctx, fmt.Sprintf("/repos/%s/actions/runs/%d/jobs", repository, runID), url.Values{"per_page": {"100"}}, &page); err != nil {
		return "", err
	}
	for _, j := range page.Jobs {
		if j.Name == name {
			return j.Conclusion, nil
		}
	}
	return "", nil
}

// WorkflowState is a workflow's state: active, or why it is not (disabled_manually, disabled_inactivity, ...).
// file is the workflow's file name, e.g. renovate.yaml.
func (g GitHub) WorkflowState(ctx context.Context, repository, file string) (string, error) {
	var w struct {
		State string `json:"state"`
	}
	if err := g.get(ctx, "/repos/"+repository+"/actions/workflows/"+file, nil, &w); err != nil {
		return "", err
	}
	return w.State, nil
}

// LastJobSuccess is when the newest of the workflow's last completed runs started by event whose job named job
// succeeded; found is false when none of them did. A run can succeed with that job skipped (a gate said no), so the
// run's own conclusion is not enough.
func (g GitHub) LastJobSuccess(ctx context.Context, repository, file, event, job string, runs int) (started time.Time, found bool, err error) {
	var page struct {
		Runs []struct {
			ID      int64     `json:"id"`
			Started time.Time `json:"run_started_at"`
		} `json:"workflow_runs"`
	}
	q := url.Values{"event": {event}, "status": {"completed"}, "per_page": {fmt.Sprint(runs)}}
	if err := g.get(ctx, "/repos/"+repository+"/actions/workflows/"+file+"/runs", q, &page); err != nil {
		return time.Time{}, false, err
	}
	for _, r := range page.Runs {
		conclusion, err := g.JobConclusion(ctx, repository, r.ID, job)
		if err != nil {
			return time.Time{}, false, err
		}
		if conclusion == "success" {
			return r.Started, true, nil
		}
	}
	return time.Time{}, false, nil
}
