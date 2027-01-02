package docsgen

import "testing"

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want need
	}{
		{"replicas: 2", choice}, {"ratio: 0.5", choice}, {"enabled: false", choice}, {"NTFY_ENABLE_SIGNUP: \"false\"", choice}, {"cacheItems: \"20000\"", choice},
		{"memory: 256Mi", choice}, {"cpu: 50m", choice}, {"retention: 30d", choice}, {"retentionSize: 16GB", choice},
		{"timeout: 1h30m", choice}, {"maxUnavailable: 50%", choice},
		{`schedule: "0 2 * * *"`, choice}, {"failurePolicy: Fail", choice}, {"NTFY_AUTH_DEFAULT_ACCESS: deny-all", choice},
		{"strategy: RollingUpdate", choice}, {"logLevel: info", choice}, {"action: ALLOW", choice}, {"mode: STRICT", choice},
		{"args: [--x]", choice}, {"allowlist: []", plain}, {"env: {}", plain}, {"script: |\n  a\n  b\n", choice},
		{"port: 80", plain}, {"name: web", plain}, {"tag: 1.2.3", plain}, {"host: example", plain}, {"lanAddress: \"\"", plain},
		{"nothing:", plain}, {"accessMode: ReadWriteOnce", plain}, {"defaultContainerOptionsStrategy: merge", plain},
		{"strategy: \"\"", plain}, {"rawResources: {a: {kind: X}}", choice},
		{"securityContext: {allowPrivilegeEscalation: false}", standard}, {"securityContext: {allowPrivilegeEscalation: true}", choice},
		{"securityContext: {runAsNonRoot: true}", standard}, {"securityContext: {runAsNonRoot: false}", choice},
		{"securityContext: {privileged: false}", standard}, {"securityContext: {privileged: true}", choice},
		{"securityContext: {runAsUser: 1000}", choice}, {"securityContext: {readOnlyRootFilesystem: true}", standard},
		{"capabilities: {drop: [ALL]}", standard}, {"capabilities: {add: [NET_ADMIN]}", choice}, {"capabilities: {drop: [NET_RAW]}", choice},
		{"seccompProfile: {type: RuntimeDefault}", standard}, {"seccompProfile: {type: Unconfined}", choice},
		{"volume: {type: emptyDir}", plain},
	} {
		t.Run(tc.in, func(t *testing.T) {
			if got := classify(readOne(t, tc.in)); got != tc.want {
				t.Errorf("got %d, want %d", got, tc.want)
			}
		})
	}
}
