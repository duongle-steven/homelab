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
		// Retried: on a fresh sandbox the main run starts while operators still reconcile (kaniop's clients came up
		// minutes after Argo CD synced), and a reader runs the snippet on a settled one
		It(path.Base(c.Path), func(ctx SpecContext) {
			var out string
			Eventually(ctx, func() error {
				var err error
				out, err = tutorial.Run(ctx, root, c)
				return err
			}).WithTimeout(10*time.Minute).WithPolling(15*time.Second).Should(Succeed(), func() string { return out })
		}, SpecTimeout(12*time.Minute))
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

// The label secrets would pull groups metrics, observability, git and ci: chapter 4 reads what the core runs
var _ = Describe("TutorialSecrets", Label("sandbox", "tutorial", "smoke"), func() {
	tutorialChecks("4-secrets")
})

var _ = Describe("TutorialIdentity", Label("sandbox", "tutorial", "identity"), func() {
	tutorialChecks("5-identity")
})

var _ = Describe("TutorialPolicy", Label("sandbox", "tutorial", "policy"), func() {
	tutorialChecks("6-policy-and-security")
})

var _ = Describe("TutorialObservability", Label("sandbox", "tutorial", "monitoring", "logs"), func() {
	tutorialChecks("7-observability")
})

var _ = Describe("TutorialStorage", Label("sandbox", "tutorial", "storage"), func() {
	tutorialChecks("8-storage-and-backups")
})

var _ = Describe("TutorialCI", Label("sandbox", "tutorial", "ci"), func() {
	tutorialChecks("9-ci-and-delivery")
})

var _ = Describe("TutorialApps", Label("sandbox", "tutorial", "glance", "actual-budget"), func() {
	tutorialChecks("10-the-apps")
})
