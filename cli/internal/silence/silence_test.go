package silence

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Error(err)
	}
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

// alertmanager keeps silences as Alertmanager's API does: a POST with an ID updates that silence, a DELETE expires it
func alertmanager(t *testing.T, now *time.Time, held ...silence) (Client, func() []silence) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/silences":
			check(t, json.NewEncoder(w).Encode(held))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/silences":
			var s silence
			check(t, json.NewDecoder(r.Body).Decode(&s))
			if s.Status != nil {
				t.Error("a status was sent")
			}
			s.Status = &struct {
				State string `json:"state"`
			}{"active"}
			for i := range held {
				if held[i].ID == s.ID {
					held[i] = s
					return
				}
			}
			s.ID = fmt.Sprint("id-", len(held))
			held = append(held, s)
		case r.Method == http.MethodDelete:
			for i := range held {
				if "/api/v2/silence/"+held[i].ID == r.URL.Path {
					held[i].Status.State = "expired"
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	t.Cleanup(server.Close)
	return Client{URL: server.URL, Now: func() time.Time { return *now }}, func() []silence { return held }
}

func TestSilenceAroundAnUpgrade(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 22, 14, 32, 0, 0, time.UTC)
	other := silence{ID: "mine", CreatedBy: "a person", Comment: sets[0].comment, EndsAt: now.Add(24 * time.Hour)}
	other.Status = &struct {
		State string `json:"state"`
	}{"active"}
	client, held := alertmanager(t, &now, other)

	check(t, client.Start(ctx, io.Discard))
	if len(held()) != 3 {
		t.Fatalf("held %d silences, want a person's and two of ours", len(held()))
	}
	first := held()[1]
	same(t, "end", first.EndsAt, now.Add(Longest))
	same(t, "matchers", first.Matchers, []matcher{{Name: "alertname", Value: strings.Join(sets[0].alerts, "|"), IsRegex: true, IsEqual: true}})

	// A deploy run again after a cut renews them
	now = now.Add(10 * time.Minute)
	check(t, client.Start(ctx, io.Discard))
	same(t, "silences after a second start", len(held()), 3)
	same(t, "renewed end", held()[1].EndsAt, now.Add(Longest))
	same(t, "start kept", held()[1].StartsAt, first.StartsAt)

	now = now.Add(9 * time.Minute)
	check(t, client.End(ctx, false, io.Discard))
	same(t, "end after the upgrade", held()[1].EndsAt, now.Add(15*time.Minute))
	same(t, "EtcdLeaderChanges counts the last hour", held()[2].EndsAt, now.Add(65*time.Minute))
	same(t, "a person's silence", held()[0], other)
}

func TestSilenceEndsAtOnceAfterAFailure(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	client, held := alertmanager(t, &now)
	check(t, client.Start(ctx, io.Discard))
	check(t, client.End(ctx, true, io.Discard))
	for _, s := range held() {
		same(t, s.Comment, s.Status.State, "expired")
	}
	check(t, client.End(ctx, true, io.Discard)) // nothing left to end
	check(t, client.Start(ctx, io.Discard))
	same(t, "an expired silence is not renewed", len(held()), 4)
}

func TestSilenceNamesAlertmanagersError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "bad matcher", http.StatusBadRequest) }))
	defer server.Close()
	err := Client{URL: server.URL, Now: time.Now}.Start(context.Background(), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "bad matcher") {
		t.Errorf("got %v, want Alertmanager's own message", err)
	}
}
