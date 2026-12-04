package service

import "testing"

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		left  string
		right string
		want  int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0.1", "1.0.0", 1},
		{"1.0.0", "1.0.1", -1},
		{"v0.2.0", "0.1.9", 1},
		{"2.0", "2.0.0", 0},
	}
	for _, item := range cases {
		if got := compareVersions(item.left, item.right); got != item.want {
			t.Fatalf("compare(%q,%q)=%d, want %d", item.left, item.right, got, item.want)
		}
	}
}