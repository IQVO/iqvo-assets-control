package landscape

import "testing"

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0},
		{"v1.2.3", "1.2.3", 0},
		{"1.10.0", "1.9.9", 1},
		{"1.9.9", "1.10.0", -1},
		{"2.0.0", "1.99.99", 1},
		{"1.2.4", "1.2.3", 1},
		{"1.2.3", "1.2.3-rc.1", 1},
		{"1.2.3-rc.1", "1.2.3", -1},
		{"1.2.3-rc.1", "1.2.3-rc.2", -1},
		{"1.2.3-rc.2", "1.2.3-rc.1", 1},
		{"1.2.3-rc.1", "1.2.3-rc.1", 0},
	}
	for _, tc := range cases {
		got := CompareVersions(tc.a, tc.b)
		if (got > 0) != (tc.want > 0) || (got < 0) != (tc.want < 0) {
			t.Fatalf("CompareVersions(%q, %q) = %d, want sign of %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestIsVersion(t *testing.T) {
	for v, want := range map[string]bool{
		"1.2.3": true, "v1.2.3": true, "0.0.1-rc.1": true, "10.20.30": true,
		"1.2": false, "1.2.3.4": false, "1.x.3": false, "": false, "1..3": false, "latest": false,
	} {
		if got := IsVersion(v); got != want {
			t.Fatalf("IsVersion(%q) = %v", v, got)
		}
	}
}

func TestTitleCaseAndOrg(t *testing.T) {
	if got := titleCase("inventory-storage"); got != "Inventory Storage" {
		t.Fatalf("titleCase = %q", got)
	}
	if got := titleCase("a--b"); got != "A  B" {
		t.Fatalf("titleCase with an empty word = %q", got)
	}
	if got := (Ecosystem{Repository: "ACME/ecosystem"}).Org(); got != "ACME" {
		t.Fatalf("Org = %q", got)
	}
	for _, repo := range []string{"", "ecosystem", "/x"} {
		if got := (Ecosystem{Repository: repo}).Org(); got != "IQVO" {
			t.Fatalf("Org(%q) = %q", repo, got)
		}
	}
}

func TestStableID(t *testing.T) {
	a := stableID("rel-", "x", "y")
	if a != stableID("rel-", "x", "y") || a == stableID("rel-", "xy") || a == stableID("rel-", "y", "x") || len(a) != 20 {
		t.Fatalf("stableID is not stable and part-sensitive: %s", a)
	}
}
