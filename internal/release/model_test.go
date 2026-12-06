package release

import "testing"

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		left  string
		right string
		want  int
	}{
		{"1.2.0", "1.10.0", -1},
		{"v2.0", "2.0.0", 0},
		{"1.4.0", "1.4.0-beta.1", 1},
		{"1.4.0-beta.2", "1.4.0-beta.10", -1},
		{"1.4.0-alpha", "1.4.0-beta", -1},
	}
	for _, test := range tests {
		got, err := CompareVersions(test.left, test.right)
		if err != nil {
			t.Fatalf("CompareVersions(%q, %q): %v", test.left, test.right, err)
		}
		if got != test.want {
			t.Fatalf("CompareVersions(%q, %q) = %d, want %d", test.left, test.right, got, test.want)
		}
	}
}
