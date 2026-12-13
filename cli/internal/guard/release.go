package guard

import (
	"context"
	"fmt"
	"regexp"

	"github.com/duongle-steven/homelab/cli/internal/release"
)

// ReleaseWorkflow is the only workflow whose run proves a release: the whole sandbox on a candidate tag.
const ReleaseWorkflow = ".github/workflows/sandbox-rc.yaml"

// VerifyRelease returns HEAD when it is release v, published and proved, or why not. It never passes when it cannot
// tell: the checkout is clean and at the tag (locally and on GitHub), the GitHub Release is published (not a draft or
// a prerelease), a sandbox-rc run started by one of v's candidate tags succeeded on HEAD with its job sandbox, and
// checks succeeded on HEAD or on its second parent when the merge changed nothing.
func VerifyRelease(ctx context.Context, root, repository string, v release.Version, gh GitHub) (string, error) {
	if v.RC != 0 {
		return "", fmt.Errorf("%s is a candidate: production deploys only a release", v)
	}
	tag := v.String()
	head, err := Clean(root)
	if err != nil {
		return "", err
	}
	local, err := git(root, "rev-parse", "--verify", "--quiet", "refs/tags/"+tag+"^{commit}")
	if err != nil || local == "" {
		return "", fmt.Errorf("no local tag %s: git fetch --tags origin && git checkout %s", tag, tag)
	}
	if local != head {
		return "", fmt.Errorf("HEAD %.12s is not %s (%.12s): git checkout %s", head, tag, local, tag)
	}
	remote, err := gh.TagCommit(ctx, repository, tag)
	if err != nil {
		return "", err
	}
	switch {
	case remote == "":
		return "", fmt.Errorf("GitHub has no tag %s: only a promoted candidate is a release", tag)
	case remote != head:
		return "", fmt.Errorf("GitHub's %s is %.12s, the local tag %.12s: delete the local tag and fetch it again", tag, remote, head)
	}
	rel, err := gh.Release(ctx, repository, tag)
	if err != nil {
		return "", err
	}
	switch {
	case rel == nil:
		return "", fmt.Errorf("%s has no GitHub Release: sandbox-rc's promote publishes it", tag)
	case rel.Draft:
		return "", fmt.Errorf("%s's GitHub Release is a draft (%s)", tag, rel.URL)
	case rel.Prerelease:
		return "", fmt.Errorf("%s's GitHub Release is a prerelease (%s): only a promoted candidate is a release", tag, rel.URL)
	}
	if err := provedByCandidate(ctx, repository, head, v, gh); err != nil {
		return "", err
	}
	if err := checksOnTree(ctx, root, repository, head, gh); err != nil {
		return "", err
	}
	return head, nil
}

func provedByCandidate(ctx context.Context, repository, head string, v release.Version, gh GitHub) error {
	runs, err := gh.WorkflowRuns(ctx, repository, head)
	if err != nil {
		return err
	}
	candidate := regexp.MustCompile(`^` + regexp.QuoteMeta(v.String()) + `-rc\.[1-9][0-9]*$`)
	var seen *WorkflowRun
	for i, r := range runs {
		if r.Path != ReleaseWorkflow || r.Event != "push" || !candidate.MatchString(r.HeadBranch) {
			continue
		}
		seen = &runs[i]
		if r.Status != "completed" || r.Conclusion != "success" {
			continue
		}
		job, err := gh.JobConclusion(ctx, repository, r.ID, "sandbox")
		if err != nil {
			return err
		}
		if job == "success" {
			return nil
		}
	}
	if seen != nil {
		return fmt.Errorf("no sandbox-rc run of a %s candidate succeeded on %.12s with its job sandbox (newest seen: %s %s %s, %s)", v, head, seen.HeadBranch, seen.Status, seen.Conclusion, seen.URL)
	}
	return fmt.Errorf("no sandbox-rc run of a %s candidate on %.12s: a release's only proof is workflow sandbox-rc on its candidate tag", v, head)
}

// checksOnTree passes when checks succeeded on head or, head being a merge that changed nothing, on its second parent.
func checksOnTree(ctx context.Context, root, repository, head string, gh GitHub) error {
	err := succeeded(ctx, gh, repository, head, "checks")
	if err == nil {
		return nil
	}
	second, perr := git(root, "rev-parse", "--verify", "--quiet", head+"^2")
	if perr != nil || second == "" {
		return err
	}
	tree, terr := git(root, "rev-parse", head+"^{tree}")
	secondTree, serr := git(root, "rev-parse", second+"^{tree}")
	if terr != nil || serr != nil || tree != secondTree {
		return err
	}
	if serr := succeeded(ctx, gh, repository, second, "checks"); serr != nil {
		return fmt.Errorf("%w; on its second parent with the same tree: %v", err, serr)
	}
	return nil
}
