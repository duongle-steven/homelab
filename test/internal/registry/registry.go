// Package registry picks where the specs take Docker Hub's official images from.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// hosts serve Docker Hub's official images: each refuses GitHub's shared addresses now and then (Docker Hub's anonymous
// limit, Amazon's data limit), seldom both at once. Only registries system/kyverno allows: a pod runs from one
var hosts = []struct{ api, prefix string }{
	{"https://public.ecr.aws", "public.ecr.aws/docker/library/"},
	{"https://registry-1.docker.io", "docker.io/library/"},
}

var parameter = regexp.MustCompile(`(\w+)="([^"]*)"`)

// Official returns the full reference of an official image (busybox:1.37.0) on the first registry that serves its
// manifest to this address now.
func Official(ctx context.Context, image string) (string, error) {
	name, tag, ok := strings.Cut(image, ":")
	if !ok {
		return "", fmt.Errorf("%s has no tag", image)
	}
	var refused []error
	for _, h := range hosts {
		_, repository, _ := strings.Cut(h.prefix, "/")
		err := serves(ctx, h.api+"/v2/"+repository+name+"/manifests/"+tag, "repository:"+repository+name+":pull")
		if err == nil {
			return h.prefix + image, nil
		}
		refused = append(refused, fmt.Errorf("%s: %w", h.prefix+image, err))
	}
	return "", fmt.Errorf("no registry serves %s: %w", image, errors.Join(refused...))
}

// serves asks for the manifest, with an anonymous token when the registry wants one (as every client does)
func serves(ctx context.Context, manifest, scope string) error {
	resp, err := get(ctx, manifest, "")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		challenge := map[string]string{}
		for _, m := range parameter.FindAllStringSubmatch(resp.Header.Get("WWW-Authenticate"), -1) {
			challenge[m[1]] = m[2]
		}
		token, err := anonymousToken(ctx, challenge["realm"], url.Values{"service": {challenge["service"]}, "scope": {scope}})
		if err != nil {
			return err
		}
		if resp, err = get(ctx, manifest, token); err != nil {
			return err
		}
		resp.Body.Close()
	}
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	return nil
}

func anonymousToken(ctx context.Context, realm string, query url.Values) (string, error) {
	resp, err := get(ctx, realm+"?"+query.Encode(), "")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token: %s", resp.Status)
	}
	var body struct{ Token string }
	// The body never goes into the error: it holds the token
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil || body.Token == "" {
		return "", errors.New("token: no token in the answer")
	}
	return body.Token, nil
}

func get(ctx context.Context, target, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return (&http.Client{Timeout: 30 * time.Second}).Do(req)
}
