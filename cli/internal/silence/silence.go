// Package silence quiets the alerts an upgrade causes, and only those, while it runs: just infra deploy production
// drains and reboots one node after another, and each takes its Ceph mon and OSD, its etcd member and an Alertmanager
// down for minutes. An alert outside the lists rings as always. The silences live in Alertmanager and end by
// themselves, so a deploy cut off (a closed terminal, WSL gone) leaves none behind.
package silence

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	createdBy = "lab cluster silence"
	// Longest is how long a silence lasts when nothing ends it: an upgrade of three nodes takes about 30 minutes, and
	// one still running after this is worth hearing about
	Longest = time.Hour
)

// set is one silence: the alerts it holds and how long after a successful upgrade it stays
type set struct {
	comment string
	alerts  []string
	settle  time.Duration
}

// The alerts seen firing in the deploys of v0.11.0, v0.12.0 and v0.13.1 with nothing wrong. An alert joins only after an
// upgrade was seen to cause it, and never one whose cause outlives the upgrade (KubeJobFailed, RolloutAborted)
var sets = []set{
	{
		comment: "Upgrade: each node takes its Ceph daemons, etcd member and Alertmanager down while it is drained and reboots",
		alerts: []string{
			"CephMonDown", "CephMonDownQuorumAtRisk", "CephOSDDown", "CephOSDDownHigh", "CephOSDHostDown",
			"AlertmanagerFailedToSendAlerts", "AlertmanagerClusterFailedToSendAlerts", "AlertmanagerClusterFailedPeers",
			"PrometheusOperatorResourceError",
			// WireGuard counts what it sends to a node that is rebooting as errors
			"CephNodeNetworkPacketErrors",
			// Its metrics restart with the Trivy Operator
			"ImageScanMissing",
			// Each etcd member that restarts can move the leader
			"EtcdLeaderChanges",
		},
		// v0.12.0's last one resolved seven minutes after the deploy, and EtcdLeaderChanges counts 15 minutes; one still
		// firing then is real, and is sent
		settle: 15 * time.Minute,
	},
}

type matcher struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	IsRegex bool   `json:"isRegex"`
	IsEqual bool   `json:"isEqual"`
}

type silence struct {
	ID        string    `json:"id,omitempty"`
	Matchers  []matcher `json:"matchers"`
	StartsAt  time.Time `json:"startsAt"`
	EndsAt    time.Time `json:"endsAt"`
	CreatedBy string    `json:"createdBy"`
	Comment   string    `json:"comment"`
	Status    *struct {
		State string `json:"state"`
	} `json:"status,omitempty"`
}

// Client talks to one Alertmanager replica at URL; the others learn of a silence from it
type Client struct {
	URL string
	// Now is the clock (tests replace it)
	Now func() time.Time
}

// Start silences the upgrade's alerts for Longest. A silence an earlier run left is renewed, not doubled.
func (c Client) Start(ctx context.Context, out io.Writer) error {
	ours, err := c.ours(ctx)
	if err != nil {
		return err
	}
	now := c.Now()
	for _, s := range sets {
		next := silence{
			Matchers: []matcher{{Name: "alertname", Value: strings.Join(s.alerts, "|"), IsRegex: true, IsEqual: true}},
			StartsAt: now, EndsAt: now.Add(Longest), CreatedBy: createdBy, Comment: s.comment,
		}
		// Alertmanager replaces the silence of that ID when its matchers changed
		if old, ok := ours[s.comment]; ok {
			next.ID, next.StartsAt = old.ID, old.StartsAt
		}
		if err := c.call(ctx, http.MethodPost, "/silences", next, nil); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(out, "Silenced until %s at the latest: %s\n", next.EndsAt.Format("15:04 MST"), strings.Join(s.alerts, ", "))
	}
	return nil
}

// End ends them: after an upgrade that succeeded each stays only as long as its alerts take to resolve, then
// Alertmanager sends what still fires; after one that failed (now) they end at once.
func (c Client) End(ctx context.Context, now bool, out io.Writer) error {
	ours, err := c.ours(ctx)
	if err != nil {
		return err
	}
	for _, s := range sets {
		old, ok := ours[s.comment]
		if !ok {
			continue
		}
		if now {
			if err := c.call(ctx, http.MethodDelete, "/silence/"+old.ID, nil, nil); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(out, "No longer silenced: %s\n", strings.Join(s.alerts, ", "))
			continue
		}
		old.EndsAt, old.Status = c.Now().Add(s.settle), nil
		if err := c.call(ctx, http.MethodPost, "/silences", old, nil); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(out, "Silenced until %s, then sent if still firing: %s\n", old.EndsAt.Format("15:04 MST"), strings.Join(s.alerts, ", "))
	}
	return nil
}

// ours is the silences of this package that still hold, by comment
func (c Client) ours(ctx context.Context) (map[string]silence, error) {
	var all []silence
	if err := c.call(ctx, http.MethodGet, "/silences", nil, &all); err != nil {
		return nil, err
	}
	ours := map[string]silence{}
	for _, s := range all {
		if s.CreatedBy == createdBy && s.Status != nil && s.Status.State != "expired" {
			ours[s.Comment] = s
		}
	}
	return ours, nil
}

func (c Client) call(ctx context.Context, method, path string, body, into any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.URL+"/api/v2"+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("alertmanager: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		return fmt.Errorf("alertmanager: %w", err)
	}
	if response.StatusCode/100 != 2 {
		return fmt.Errorf("alertmanager: %s %s: %s: %s", method, path, response.Status, strings.TrimSpace(string(answer)))
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(answer, into)
}
