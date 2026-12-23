package offline

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The image caches keep no blob descriptors in memory: they outlived the files, and a layer two images share, expired
// with the first, was then answered with 200 and no body
func TestImageCachesLookOnDisk(t *testing.T) {
	const config = "infra/_modules/k3d/cache.yml"
	assert.Equal(t, "null", yqFile(t, config, ".storage.cache"))
	assert.Equal(t, "/var/lib/registry", yqFile(t, config, ".storage.filesystem.rootdirectory"), "the caches' volume")
	assert.Equal(t, "null", yqFile(t, config, ".proxy"), "k3d gives each cache its registry (REGISTRY_PROXY_REMOTEURL)")
}
