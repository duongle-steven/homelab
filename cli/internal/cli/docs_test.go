package cli

import (
	"bytes"
	"testing"

	"github.com/duongle-steven/homelab/cli/internal/docsgen"
)

// The CLI's generated pages never depend on the environment that runs lab docs generate: a flag default read from it
// would leak a workstation's value (a Cloudflare account) into the public docs and fail docs-generated elsewhere
func TestCLIPagesIndependentOfEnvironment(t *testing.T) {
	gen := func() []docsgen.Page {
		pages, err := docsgen.CLIPages(newRootCmd())("")
		if err != nil {
			t.Fatal(err)
		}
		return pages
	}
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "")
	without := gen()
	t.Setenv("CLOUDFLARE_ACCOUNT_ID", "0123456789abcdef-test-account")
	with := gen()
	if len(with) != len(without) {
		t.Fatalf("page count differs: %d vs %d", len(with), len(without))
	}
	for i := range with {
		if !bytes.Equal(with[i].Content, without[i].Content) {
			t.Errorf("%s depends on the environment", with[i].Path)
		}
	}
}
