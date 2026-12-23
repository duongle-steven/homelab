package state

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Cloudflare calls the few endpoints of Cloudflare's API that lab needs, without its SDK: v7 holds the whole API in one
// package, which took longer to build than lab itself (132 s and 1.5 GB of memory, 2026-12-23)
type Cloudflare struct {
	Token   string
	BaseURL string
	Client  *http.Client
	Retries int           // more attempts after a 429, a 5xx or a lost connection
	Backoff time.Duration // before the first one, doubled for each next
}

// NewCloudflare is Cloudflare's API with token, three retries, as the SDK did
func NewCloudflare(token string) *Cloudflare {
	return &Cloudflare{Token: token, BaseURL: "https://api.cloudflare.com/client/v4", Client: http.DefaultClient, Retries: 3, Backoff: time.Second}
}

// cloudflareError is an answer that is not a success. It never holds the request, whose header has the token
type cloudflareError struct {
	Status   int
	Messages []string
}

func (e *cloudflareError) Error() string {
	if len(e.Messages) == 0 {
		return fmt.Sprintf("Cloudflare answered HTTP %d", e.Status)
	}
	return fmt.Sprintf("Cloudflare answered HTTP %d: %s", e.Status, strings.Join(e.Messages, "; "))
}

func isNotFound(err error) bool {
	var e *cloudflareError
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

// call sends body (nil for none) as JSON and decodes the answer's result into result (nil to ignore it)
func (c *Cloudflare) call(ctx context.Context, method, path string, body, result any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	wait := c.Backoff
	for attempt := 0; ; attempt++ {
		err := c.once(ctx, method, path, payload, result)
		var answer *cloudflareError
		if err == nil || ctx.Err() != nil || attempt >= c.Retries ||
			errors.As(err, &answer) && answer.Status != http.StatusTooManyRequests && answer.Status < 500 {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(wait):
			wait *= 2
		}
	}
}

func (c *Cloudflare) once(ctx context.Context, method, path string, payload []byte, result any) error {
	request, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.Token)
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.Client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	var answer struct {
		Success bool
		Errors  []struct {
			Code    int
			Message string
		}
		Result json.RawMessage
	}
	decodeErr := json.Unmarshal(raw, &answer)
	if response.StatusCode < 200 || response.StatusCode > 299 || decodeErr == nil && !answer.Success {
		failure := &cloudflareError{Status: response.StatusCode}
		for _, e := range answer.Errors {
			failure.Messages = append(failure.Messages, fmt.Sprintf("%s (%d)", e.Message, e.Code))
		}
		return failure
	}
	if decodeErr != nil {
		return fmt.Errorf("Cloudflare's answer is not JSON: %w", decodeErr)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(answer.Result, result)
}

// The account token API's objects, as far as lab reads and writes them
type apiToken struct {
	ID        string           `json:"id,omitempty"`
	Name      string           `json:"name,omitempty"`
	Value     string           `json:"value,omitempty"`
	ExpiresOn *time.Time       `json:"expires_on,omitempty"`
	Policies  []apiTokenPolicy `json:"policies,omitempty"`
}

type apiTokenPolicy struct {
	Effect           string               `json:"effect"`
	Resources        map[string]any       `json:"resources"`
	PermissionGroups []apiPermissionGroup `json:"permission_groups"`
}

type apiPermissionGroup struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}
