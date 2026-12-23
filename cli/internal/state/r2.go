package state

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

// R2Credentials implements the AWS SDK credential_process response protocol.
type R2Credentials struct {
	Version         int
	AccessKeyID     string `json:"AccessKeyId"`
	SecretAccessKey string
	Expiration      time.Time
}

// CreateR2Credentials grants one hour of object access to one state bucket.
// The account token expires directly, so no permanent parent token is needed.
func CreateR2Credentials(ctx context.Context, api *Cloudflare, client *http.Client, account, bucket string) (R2Credentials, error) {
	endpoint := "/accounts/" + account + "/tokens"
	var groups []apiPermissionGroup
	if err := api.call(ctx, http.MethodGet, endpoint+"/permission_groups", nil, &groups); err != nil {
		return R2Credentials{}, fmt.Errorf("list account token permissions: %w", err)
	}
	var permission apiPermissionGroup
	for _, group := range groups {
		if group.Name == "Workers R2 Storage Bucket Item Write" {
			permission = group
			break
		}
	}
	if permission.ID == "" {
		return R2Credentials{}, errors.New("cf OAuth login cannot grant R2 object access; run cf auth login --force and enable Account API Tokens on the consent page")
	}
	name := "terraform-" + bucket
	resource := "com.cloudflare.edge.r2.bucket." + account + "_default_" + bucket
	expires := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	grant := apiToken{
		Name:      name,
		ExpiresOn: &expires,
		Policies: []apiTokenPolicy{{
			Effect:           "allow",
			Resources:        map[string]any{resource: "*"},
			PermissionGroups: []apiPermissionGroup{{ID: permission.ID}},
		}},
	}
	if err := pruneR2Credentials(ctx, api, endpoint, grant); err != nil {
		return R2Credentials{}, err
	}
	var token apiToken
	if err := api.call(ctx, http.MethodPost, endpoint, grant, &token); err != nil {
		return R2Credentials{}, fmt.Errorf("create expiring R2 state token: %w", err)
	}
	if token.ID == "" || token.Value == "" {
		return R2Credentials{}, errors.New("account token response has no valid R2 credentials")
	}
	secret := sha256.Sum256([]byte(token.Value))
	credentials := R2Credentials{Version: 1, AccessKeyID: token.ID, SecretAccessKey: hex.EncodeToString(secret[:]), Expiration: expires}
	if err := waitForR2Credentials(ctx, client, account, bucket, credentials); err != nil {
		return R2Credentials{}, err
	}
	return credentials, nil
}

// r2ConsecutiveOK is how many probes in a row must pass before a new token is used: R2's nodes learn it unevenly, and
// one passed probe was followed by OpenTofu's 401 (the production deploy of 2026-12-16)
const r2ConsecutiveOK = 3

func waitForR2Credentials(ctx context.Context, client *http.Client, account, bucket string, credentials R2Credentials) error {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	probeClient := *client
	probeClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	endpoint := url.URL{Scheme: "https", Host: account + ".r2.cloudflarestorage.com", Path: "/" + bucket}
	identity := aws.Credentials{AccessKeyID: credentials.AccessKeyID, SecretAccessKey: credentials.SecretAccessKey}
	payload := sha256.Sum256(nil)
	signer := v4.NewSigner()
	answered := 0
	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodHead, endpoint.String(), nil)
		if err != nil {
			return errors.New("construct R2 bucket access probe failed")
		}
		request.Header.Set("X-Amz-Content-Sha256", hex.EncodeToString(payload[:]))
		if err := signer.SignHTTP(ctx, identity, request, hex.EncodeToString(payload[:]), "s3", "auto", time.Now()); err != nil {
			return errors.New("sign R2 bucket access probe failed")
		}
		response, err := probeClient.Do(request)
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("wait for R2 bucket access: %w", ctx.Err())
			}
			return errors.New("R2 bucket access probe transport failed")
		}
		_ = response.Body.Close()
		switch response.StatusCode {
		case http.StatusOK:
			answered++
			if answered >= r2ConsecutiveOK {
				return nil
			}
		case http.StatusUnauthorized, http.StatusForbidden:
			answered = 0
		default:
			return fmt.Errorf("R2 bucket access probe returned HTTP %d", response.StatusCode)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for R2 bucket access: %w", ctx.Err())
		case <-time.After(time.Second):
		}
	}
}

func pruneR2Credentials(ctx context.Context, api *Cloudflare, endpoint string, grant apiToken) error {
	var expired []string
	for page := 1; ; page++ {
		var tokens []apiToken
		if err := api.call(ctx, http.MethodGet, fmt.Sprintf("%s?include_expired=true&per_page=50&page=%d", endpoint, page), nil, &tokens); err != nil {
			return fmt.Errorf("list expired R2 state tokens: %w", err)
		}
		for _, token := range tokens {
			if expiredR2Credential(token, grant) {
				expired = append(expired, token.ID)
			}
		}
		if len(tokens) < 50 {
			break
		}
	}
	for _, id := range expired {
		if err := api.call(ctx, http.MethodDelete, endpoint+"/"+id, nil, nil); err != nil && !isNotFound(err) {
			return fmt.Errorf("delete expired R2 state token: %w", err)
		}
	}

	return nil
}

func expiredR2Credential(token, grant apiToken) bool {
	if token.ID == "" || token.Name != grant.Name || token.ExpiresOn == nil || !token.ExpiresOn.Before(time.Now()) || len(token.Policies) != 1 {
		return false
	}
	policy, expected := token.Policies[0], grant.Policies[0]
	return policy.Effect == expected.Effect && maps.Equal(policy.Resources, expected.Resources) && len(policy.PermissionGroups) == 1 && policy.PermissionGroups[0].ID == expected.PermissionGroups[0].ID
}

// EnsureR2Bucket creates a missing bucket and rechecks after a failed create.
// Inspection errors other than not-found never trigger creation.
func EnsureR2Bucket(ctx context.Context, api *Cloudflare, account, bucket string) error {
	buckets := "/accounts/" + account + "/r2/buckets"
	err := api.call(ctx, http.MethodGet, buckets+"/"+bucket, nil, nil)
	if err == nil {
		return nil
	}
	if !isNotFound(err) {
		return fmt.Errorf("inspect state bucket %q: %w", bucket, err)
	}
	if err := api.call(ctx, http.MethodPost, buckets, map[string]string{"name": bucket}, nil); err != nil {
		// A competing provisioner or a lost response can leave the bucket ready.
		if api.call(ctx, http.MethodGet, buckets+"/"+bucket, nil, nil) == nil {
			return nil
		}
		return fmt.Errorf("create state bucket %q: %w", bucket, err)
	}
	return nil
}
