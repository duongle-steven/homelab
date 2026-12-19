package kube

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ServiceGet answers an HTTP GET of path on a Service's port, reached through a port-forward (kubectl port-forward
// svc/...) kept for the suite. Not the API server's service proxy: its plain connection from another node than the
// Service's pod is refused by the mesh's strict mTLS, so on several nodes (production) it answered only through the
// API server on that pod's node. A forward whose pod went (a restart, a power cut) is opened again once.
func ServiceGet(ctx context.Context, namespace, service string, port int, path string) (string, error) {
	return serviceRequest(ctx, namespace, service, port, http.MethodGet, path, "", "")
}

// ServicePost posts body (of contentType) to path on a Service's port through the same forward as ServiceGet: for an
// API whose image has no shell or HTTP client to exec (Alertmanager's distroless image). A forward renewed after a
// failed connection posts again, so the call must be idempotent
func ServicePost(ctx context.Context, namespace, service string, port int, path, contentType, body string) (string, error) {
	return serviceRequest(ctx, namespace, service, port, http.MethodPost, path, contentType, body)
}

func serviceRequest(ctx context.Context, namespace, service string, port int, method, path, contentType, payload string) (string, error) {
	body, err := serviceDo(ctx, namespace, service, port, method, path, contentType, payload, false)
	// Only a connection that failed renews the forward: an answer, even a 503 while the Service starts, proves it works
	var gone *forwardGone
	if errors.As(err, &gone) && ctx.Err() == nil {
		body, err = serviceDo(ctx, namespace, service, port, method, path, contentType, payload, true)
	}
	return body, err
}

// forwardGone is a request that reached no answer through the forward (its pod went, or kubectl ended)
type forwardGone struct{ err error }

func (e *forwardGone) Error() string { return e.err.Error() }
func (e *forwardGone) Unwrap() error { return e.err }

func serviceDo(ctx context.Context, namespace, service string, port int, method, path, contentType, payload string, renew bool) (string, error) {
	local, err := forwardTo(namespace, service, port, renew)
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, method, fmt.Sprintf("http://127.0.0.1:%d%s", local, path), strings.NewReader(payload))
	if err != nil {
		return "", err
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", &forwardGone{fmt.Errorf("%s %s/%s:%d%s: %w", method, namespace, service, port, path, stop(ctx, err))}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	if response.StatusCode/100 != 2 {
		return string(body), fmt.Errorf("%s %s/%s:%d%s: %s: %s", method, namespace, service, port, path, response.Status, body)
	}
	return string(body), nil
}

type forward struct {
	cmd   *exec.Cmd
	local int
	done  chan struct{}
}

var (
	forwardsMu sync.Mutex
	forwards   = map[string]*forward{}
	forwarding = regexp.MustCompile(`Forwarding from 127\.0\.0\.1:(\d+)`)
)

// forwardTo returns the local port of the suite's forward to namespace/service:port, opening one when there is none,
// it ended, or renew asks for a new one. The lock is held while kubectl starts (up to 30 s): specs needing a forward
// wait for each other then, which costs little against a forward opened once per Service
func forwardTo(namespace, service string, port int, renew bool) (int, error) {
	key := fmt.Sprintf("%s/%s:%d", namespace, service, port)
	forwardsMu.Lock()
	defer forwardsMu.Unlock()
	if f := forwards[key]; f != nil {
		select {
		case <-f.done:
		default:
			if !renew {
				return f.local, nil
			}
			_ = f.cmd.Process.Kill()
			<-f.done
		}
		delete(forwards, key)
	}
	// The suite's, not a spec's: it outlives the spec that opened it, and dies with the test binary
	cmd := exec.Command("kubectl", "--namespace", namespace, "port-forward", "svc/"+service, fmt.Sprintf(":%d", port),
		"--address", "127.0.0.1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("kubectl port-forward %s: %w", key, err)
	}
	f := &forward{cmd: cmd, done: make(chan struct{})}
	ready := make(chan int, 1)
	go func() {
		lines := bufio.NewScanner(stdout)
		for lines.Scan() {
			if m := forwarding.FindStringSubmatch(lines.Text()); m != nil {
				local, _ := strconv.Atoi(m[1])
				ready <- local
			}
		}
	}()
	go func() { _ = cmd.Wait(); close(f.done) }()
	select {
	case f.local = <-ready:
	case <-f.done:
		return 0, fmt.Errorf("kubectl port-forward %s ended before forwarding: %s", key, bytes.TrimSpace(stderr.Bytes()))
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		return 0, fmt.Errorf("kubectl port-forward %s did not forward within 30s", key)
	}
	forwards[key] = f
	return f.local, nil
}
