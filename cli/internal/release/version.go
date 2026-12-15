// Package release holds the rules of a release: its version from conventional commits and Upgrade: footers, its
// candidates, their promotion, and which version may follow which in production.
package release

import (
	"fmt"
	"regexp"
	"strconv"
)

// Version is vMAJOR.MINOR.PATCH, or its candidate -rc.RC when RC is above 0.
type Version struct{ Major, Minor, Patch, RC int }

// First is the first release by tag: deploys 1–7 (prod-2026.12.10 to prod-2026.12.15) count as 0.1–0.7.
var First = Version{0, 8, 0, 0}

var versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-rc\.([1-9][0-9]*))?$`)

// Parse reads a tag: vX.Y.Z or vX.Y.Z-rc.N with N from 1.
func Parse(tag string) (Version, error) {
	m := versionPattern.FindStringSubmatch(tag)
	if m == nil {
		return Version{}, fmt.Errorf("%q is not a release tag (vX.Y.Z or vX.Y.Z-rc.N)", tag)
	}
	n := func(s string) int {
		if s == "" {
			return 0
		}
		i, _ := strconv.Atoi(s)
		return i
	}
	return Version{n(m[1]), n(m[2]), n(m[3]), n(m[4])}, nil
}

func (v Version) String() string {
	s := fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.RC > 0 {
		s += fmt.Sprintf("-rc.%d", v.RC)
	}
	return s
}

// Final is the release a candidate becomes.
func (v Version) Final() Version { v.RC = 0; return v }

// Less orders versions as semver does: a candidate is below its final.
func (v Version) Less(o Version) bool {
	for _, d := range [][2]int{{v.Major, o.Major}, {v.Minor, o.Minor}, {v.Patch, o.Patch}} {
		if d[0] != d[1] {
			return d[0] < d[1]
		}
	}
	switch {
	case v.RC == o.RC:
		return false
	case v.RC == 0:
		return false
	case o.RC == 0:
		return true
	}
	return v.RC < o.RC
}

// Allowed says whether target may follow running in production (running nil: nothing deployed by tag yet): the same
// version again (a re-run), the same minor, the next minor of the same major, or the next major's first minor. A lower
// version is refused: a rollback is a new release.
func Allowed(running *Version, target Version) error {
	if running == nil {
		return nil
	}
	r := *running
	switch {
	case target.Less(r):
		return fmt.Errorf("%s is below the running %s: a rollback is a new release", target, r)
	case target.Major == r.Major && target.Minor <= r.Minor+1:
		return nil
	case target.Major == r.Major+1 && target.Minor == 0:
		return nil
	case target.Major == r.Major:
		return fmt.Errorf("%s skips a minor after the running %s: deploy v%d.%d.x first (one minor at a time)", target, r, r.Major, r.Minor+1)
	}
	return fmt.Errorf("%s skips a major after the running %s: deploy v%d.0.x first (one major at a time)", target, r, r.Major+1)
}
