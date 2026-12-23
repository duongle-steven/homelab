package identity

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// PendingClients lists the KanidmOAuth2Clients in `kubectl get kanidmoauth2clients -A -o json` that kaniop has not
// finished yet, sorted, as "namespace/name (the conditions still false)". On a fresh sandbox kaniop makes a client before
// Kanidm has the groups its scope map names, and retries later: until then Kanidm answers "Access Denied" to people the
// client admits, and an app Argo CD reports Healthy refuses its first sign-ins (#295's sandbox)
func PendingClients(raw []byte) ([]string, error) {
	var clients struct {
		Items []struct {
			Metadata struct {
				Name       string `json:"name"`
				Namespace  string `json:"namespace"`
				Generation int64  `json:"generation"`
			} `json:"metadata"`
			Status struct {
				Conditions []struct {
					Type               string `json:"type"`
					Status             string `json:"status"`
					ObservedGeneration int64  `json:"observedGeneration"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &clients); err != nil {
		return nil, err
	}
	var pending []string
	for _, c := range clients.Items {
		var missing []string
		for _, condition := range c.Status.Conditions {
			if condition.Status != "True" || condition.ObservedGeneration < c.Metadata.Generation {
				missing = append(missing, condition.Type)
			}
		}
		if len(c.Status.Conditions) == 0 {
			missing = []string{"no status yet"}
		}
		if len(missing) > 0 {
			pending = append(pending, fmt.Sprintf("%s/%s (%s)", c.Metadata.Namespace, c.Metadata.Name, strings.Join(missing, ", ")))
		}
	}
	sort.Strings(pending)
	return pending, nil
}
