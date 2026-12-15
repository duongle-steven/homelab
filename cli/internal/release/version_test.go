package release

import "testing"

func mustParse(t *testing.T, s string) Version {
	t.Helper()
	v, err := Parse(s)
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	return v
}

func TestParse(t *testing.T) {
	for _, s := range []string{"v0.8.0", "v0.8.0-rc.2", "v12.3.45", "v1.0.0-rc.10"} {
		if got := mustParse(t, s).String(); got != s {
			t.Errorf("Parse(%q).String() = %q", s, got)
		}
	}
	for _, s := range []string{"0.8.0", "v0.7", "v0.8.0-beta.1", "prod-2026.12.12", "v0.8.0-rc.0", "v01.2.3", "v0.8.0-rc.", ""} {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) accepted", s)
		}
	}
}

func TestLess(t *testing.T) {
	order := []string{"v0.8.0-rc.1", "v0.8.0-rc.2", "v0.8.0-rc.10", "v0.8.0", "v0.8.1", "v0.11.0", "v1.0.0-rc.1", "v1.0.0"}
	for i := range order {
		for j := range order {
			a, b := mustParse(t, order[i]), mustParse(t, order[j])
			if got := a.Less(b); got != (i < j) {
				t.Errorf("%s.Less(%s) = %v", a, b, got)
			}
		}
	}
	if got := mustParse(t, "v0.8.0-rc.3").Final().String(); got != "v0.8.0" {
		t.Errorf("Final = %s", got)
	}
}

func TestAllowed(t *testing.T) {
	if err := Allowed(nil, mustParse(t, "v0.10.4")); err != nil {
		t.Errorf("nothing deployed: %v", err)
	}
	for _, tc := range []struct {
		running, target string
		ok              bool
	}{
		{"v0.8.0", "v0.9.3", true},
		{"v0.8.0", "v0.8.5", true},
		{"v0.8.0", "v0.10.0", false},
		{"v0.9.0", "v0.8.5", false},
		{"v0.9.0", "v0.9.0", true},
		{"v0.9.2", "v0.9.1", false},
		{"v0.10.2", "v1.0.0", true},
		{"v0.10.2", "v1.0.3", true},
		{"v0.10.2", "v1.1.0", false},
		{"v1.4.0", "v2.1.0", false},
		{"v1.4.0", "v3.0.0", false},
		{"v1.4.0", "v2.0.0", true},
	} {
		running := mustParse(t, tc.running)
		err := Allowed(&running, mustParse(t, tc.target))
		if (err == nil) != tc.ok {
			t.Errorf("Allowed(%s, %s) = %v, want ok %v", tc.running, tc.target, err, tc.ok)
		}
	}
}
