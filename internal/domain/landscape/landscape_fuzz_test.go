package landscape_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

var fuzzTypeRE = regexp.MustCompile(`^com\.(warehouse|retailnetwork)\.[a-z-]+\.[a-z-]+\.[a-zA-Z]+\.[A-Z][A-Za-z0-9]+(\.v[0-9]+)?$`)

// FuzzTypeParts: any string never panics; an accepted type has the documented shape and its parts are in it.
func FuzzTypeParts(f *testing.F) {
	for _, s := range []string{"com.warehouse.wms.alpha.item.ItemCreated", "com.retailnetwork.rn.x.o.OrderPlaced.v2", "", "com.", "com.warehouse.a.b.c.D\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		seg, entity, name, ok := landscape.TypeParts(s)
		if !ok {
			return
		}
		if !fuzzTypeRE.MatchString(s) || !strings.Contains(s, "."+seg+"."+entity+"."+name) {
			t.Fatalf("TypeParts(%q) = %q, %q, %q", s, seg, entity, name)
		}
	})
}

// FuzzVersions: any two strings never panic; comparing is antisymmetric and a version equals itself.
func FuzzVersions(f *testing.F) {
	for _, s := range [][2]string{{"1.2.3", "1.2.3-rc1"}, {"v2.0.0", "1.9.9"}, {"+1.2.3", "1.2.3"}, {"", "x"}} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		if landscape.IsVersion(a) && landscape.IsVersion(b) {
			ab, ba := landscape.CompareVersions(a, b), landscape.CompareVersions(b, a)
			if (ab < 0) != (ba > 0) || (ab == 0) != (ba == 0) {
				t.Fatalf("CompareVersions(%q, %q) = %d but reversed %d", a, b, ab, ba)
			}
			if landscape.CompareVersions(a, a) != 0 {
				t.Fatalf("CompareVersions(%q, itself) != 0", a)
			}
		}
		_ = landscape.Classification(a)
		if owner := landscape.AssetOwner(a); strings.Contains(owner, "/") || !strings.HasPrefix(a, owner) {
			t.Fatalf("AssetOwner(%q) = %q", a, owner)
		}
		if s := landscape.StreamOf(a); s != landscape.StreamAnalytics && s != landscape.StreamEvents {
			t.Fatalf("StreamOf(%q) = %q", a, s)
		}
	})
}
