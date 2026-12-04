package identity

import "testing"

func TestGetPrefersHostname(t *testing.T) {
	for _, hostname := range []string{"nginx-01", "  Nginx-01  ", "node-a"} {
		value, err := Get(hostname)
		if err != nil {
			t.Fatalf("Get(%q) error: %v", hostname, err)
		}
		if value != normalize(hostname) {
			t.Fatalf("Get(%q) = %q, want %q", hostname, value, normalize(hostname))
		}
	}
}

func TestGetFallsBackWhenHostnameEmpty(t *testing.T) {
	value, _ := Get("   ")
	if value == "" {
		t.Fatal("empty hostname should fall back to a non-empty identifier")
	}
}
