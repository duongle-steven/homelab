package e2e

import (
	"path"
	"time"

	"github.com/duongle-steven/homelab/test/internal/repo"
	"github.com/duongle-steven/homelab/test/internal/tutorial"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// tutorialChecks registers one It per sandbox snippet of a tutorial chapter (docs/tutorial/checks/<chapter>/): each
// only reads (test/offline's TestTutorialSandboxChecksRead), so the specs run in the parallel main run
func tutorialChecks(chapter string) {
	root := repo.Root()
	checks, err := tutorial.Load(root, "sandbox")
	if err != nil {
		panic(err)
	}
	for _, c := range checks {
		if path.Base(path.Dir(c.Path)) != chapter {
			continue
		}
		It(path.Base(c.Path), func(ctx SpecContext) {
			out, err := tutorial.Run(ctx, root, c)
			Expect(err).NotTo(HaveOccurred(), out)
		}, SpecTimeout(5*time.Minute))
	}
}

// The labels are the chapter's filter in test/offline/tutorial_test.go's tutorialChapters, plus tutorial
var _ = Describe("TutorialSandbox", Label("sandbox", "tutorial", "smoke"), func() {
	tutorialChecks("0-build-your-sandbox")
})

var _ = Describe("TutorialToolbox", Label("sandbox", "tutorial", "smoke"), func() {
	tutorialChecks("1-the-toolbox")
})

var _ = Describe("TutorialGitOps", Label("sandbox", "tutorial", "argocd"), func() {
	tutorialChecks("2-gitops")
})

var _ = Describe("TutorialNetwork", Label("sandbox", "tutorial", "gateway", "egress"), func() {
	tutorialChecks("3-network-and-mesh")
})

// The label secrets would pull groups observability, git and ci: chapter 4 reads what the core runs
var _ = Describe("TutorialSecrets", Label("sandbox", "tutorial", "smoke"), func() {
	tutorialChecks("4-secrets")
})

var _ = Describe("TutorialIdentity", Label("sandbox", "tutorial", "identity"), func() {
	tutorialChecks("5-identity")
})

var _ = Describe("TutorialPolicy", Label("sandbox", "tutorial", "policy"), func() {
	tutorialChecks("6-policy-and-security")
})
