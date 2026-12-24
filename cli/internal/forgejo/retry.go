package forgejo

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// answerTimeout is how long Forgejo may take to answer one request
	answerTimeout = 30 * time.Second
	// unavailableLimit is how long a request waits for Forgejo to come back. Its one pod out of the Gateway's endpoints
	// (missed probes on a busy node, a restart) is back within a few probes, 10 seconds apart
	unavailableLimit = time.Minute
	clientTimeout    = unavailableLimit + 2*answerTimeout
)

// retryUnavailable sends a request again while the Gateway answers for Forgejo that it is away, so one missed probe
// does not end a sync half way (v0.13.0-rc.1's sandbox: 503 "no healthy upstream"). A read goes again after 502, 503 and
// 504; a write only when the Gateway says it had nowhere to send it, since Forgejo may have acted on any other.
type retryUnavailable struct {
	next         http.RoundTripper
	every, limit time.Duration
}

func (r retryUnavailable) RoundTrip(req *http.Request) (*http.Response, error) {
	end := time.Now().Add(r.limit)
	for {
		resp, err := r.next.RoundTrip(req)
		if err != nil || !again(req, resp) || time.Now().Add(r.every).After(end) {
			return resp, err
		}
		next := req.Clone(req.Context())
		if req.Body != nil && req.Body != http.NoBody {
			if req.GetBody == nil {
				return resp, nil
			}
			if next.Body, err = req.GetBody(); err != nil {
				_ = resp.Body.Close()
				return nil, err
			}
		}
		_ = resp.Body.Close()
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(r.every):
		}
		req = next
	}
}

// again says whether the request can be sent again; it leaves the answer's body whole for the caller.
func again(req *http.Request, resp *http.Response) bool {
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
	default:
		return false
	}
	if req.Method == http.MethodGet || req.Method == http.MethodHead {
		return true
	}
	if resp.StatusCode != http.StatusServiceUnavailable {
		return false
	}
	start, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	resp.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(start), resp.Body), resp.Body}
	return strings.HasPrefix(string(start), "no healthy upstream")
}

// newHTTP is the client for Forgejo's API over transport.
func newHTTP(transport *http.Transport) *http.Client {
	transport.ResponseHeaderTimeout = answerTimeout
	return &http.Client{Timeout: clientTimeout, Transport: retryUnavailable{next: transport, every: 3 * time.Second, limit: unavailableLimit}}
}
