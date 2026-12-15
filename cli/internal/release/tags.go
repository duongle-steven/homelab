package release

import (
	"errors"
	"fmt"
	"strings"
)

// ErrSuperseded and ErrReleased are why Promotable stops a candidate that is not a failure: a newer candidate promotes
// itself, or the release exists.
var (
	ErrSuperseded = errors.New("superseded by a newer candidate")
	ErrReleased   = errors.New("already released")
)

// versions parses tags, dropping those that are not release tags and finals below First (upstream's v0.0.x).
func versions(tags []string) []Version {
	var vs []Version
	for _, t := range tags {
		v, err := Parse(strings.TrimSpace(t))
		if err != nil || v.Final().Less(First) {
			continue
		}
		vs = append(vs, v)
	}
	return vs
}

func tagList(root string, args ...string) ([]string, error) {
	out, err := gitOut(root, append([]string{"tag"}, args...)...)
	if err != nil || out == "" {
		return nil, err
	}
	return strings.Split(out, "\n"), nil
}

// LastFinal is the highest final v* tag merged into HEAD, "" when none.
func LastFinal(root string) (string, error) {
	tags, err := tagList(root, "--merged", "HEAD", "--list", "v*")
	if err != nil {
		return "", err
	}
	var last *Version
	for _, v := range versions(tags) {
		if v.RC == 0 && (last == nil || last.Less(v)) {
			v := v
			last = &v
		}
	}
	if last == nil {
		return "", nil
	}
	return last.String(), nil
}

// Base is where the next release's commits start: the last final tag, else the newest prod-* tag merged into HEAD
// (last nil: the next release is First), else every commit ("", nil).
func Base(root string) (string, *Version, error) {
	final, err := LastFinal(root)
	if err != nil {
		return "", nil, err
	}
	if final != "" {
		v, err := Parse(final)
		return final, &v, err
	}
	if prods, err := tagList(root, "--merged", "HEAD", "--list", "prod-*"); err != nil || len(prods) == 0 {
		return "", nil, err
	}
	prod, err := gitOut(root, "describe", "--tags", "--abbrev=0", "--match", "prod-*", "HEAD")
	if err != nil {
		return "", nil, err
	}
	return prod, nil, nil
}

// Candidate is v's next candidate: one above its existing -rc tags. It refuses when HEAD already carries one of v's
// candidates: re-run that candidate's failed jobs instead.
func Candidate(root string, v Version) (Version, error) {
	final := v.Final()
	here, err := tagList(root, "--points-at", "HEAD")
	if err != nil {
		return Version{}, err
	}
	for _, t := range versions(here) {
		if t.RC > 0 && t.Final() == final {
			return Version{}, fmt.Errorf("HEAD already carries %s: re-run its failed jobs instead of cutting another candidate", t)
		}
	}
	all, err := tagList(root, "--list", final.String()+"-rc.*")
	if err != nil {
		return Version{}, err
	}
	next := final
	next.RC = 1
	for _, t := range versions(all) {
		if t.Final() == final && t.RC >= next.RC {
			next.RC = t.RC + 1
		}
	}
	return next, nil
}

// Promotable refuses a candidate whose final exists or that a higher candidate of the same final supersedes.
func Promotable(tags []string, rc Version) error {
	if rc.RC == 0 {
		return fmt.Errorf("%s is not a candidate", rc)
	}
	final := rc.Final()
	vs := versions(tags)
	for _, t := range vs {
		if t == final {
			return fmt.Errorf("%s exists: %s is not promoted again: %w", final, rc, ErrReleased)
		}
	}
	for _, t := range vs {
		if t.Final() == final && rc.Less(t) {
			return fmt.Errorf("%s supersedes %s: only the newest candidate is promoted: %w", t, rc, ErrSuperseded)
		}
	}
	return nil
}
