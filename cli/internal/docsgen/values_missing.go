package docsgen

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// missingFile lists the choices that had no reason when the check came (step 18a-2), one "<file> <path>" a line. It may
// only shrink, and goes with the last of them
const missingFile = "cli/internal/docsgen/values_missing.txt"

// unexplained are the choices of every values file without a comment that covers them, by "<file> <path>", with the line
func unexplained(root string) (map[string]string, error) {
	out := map[string]string{}
	for _, glob := range []string{"system/*/values*.yaml", "platform/*/values*.yaml", "apps/*.yaml"} {
		files, err := filepath.Glob(filepath.Join(root, glob))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if filepath.Base(f) == "values-seed.yaml" {
				continue // the first install's: no page shows it
			}
			rel, err := filepath.Rel(root, f)
			if err != nil {
				return nil, err
			}
			rel = filepath.ToSlash(rel)
			entries, err := readValues(f)
			if err != nil {
				return nil, err
			}
			for _, e := range entries {
				if e.Reason == "" && classify(e) == choice {
					out[rel+" "+e.Path] = fmt.Sprintf("%s:%d %s", rel, e.Line, e.Path)
				}
			}
		}
	}
	return out, nil
}

// Missing is missingFile's content as the values files stand (lab docs missing)
func Missing(root string) (string, error) {
	found, err := unexplained(root)
	if err != nil {
		return "", err
	}
	lines := make([]string, 0, len(found))
	for l := range found {
		lines = append(lines, l+"\n")
	}
	slices.Sort(lines)
	return strings.Join(lines, ""), nil
}

// checkReasons fails on a choice with no reason that listed does not hold, and on a line of listed that is no longer one
func checkReasons(root string, listed []byte) error {
	found, err := unexplained(root)
	if err != nil {
		return err
	}
	var problems []string
	for _, l := range strings.Split(string(listed), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if _, ok := found[l]; !ok {
			problems = append(problems, "delete from "+missingFile+": "+l)
		}
		delete(found, l)
	}
	for _, at := range found {
		problems = append(problems, at+": say why in a comment")
	}
	if len(problems) == 0 {
		return nil
	}
	slices.Sort(problems)
	return errors.New("values without a reason (docs/how-to/extend/write-the-docs.md, Generated pages):\n" + strings.Join(problems, "\n"))
}

// CheckReasons is checkReasons against missingFile; a repository without the file has nothing left to explain
func CheckReasons(root string) error {
	listed, err := os.ReadFile(filepath.Join(root, missingFile))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return checkReasons(root, listed)
}
