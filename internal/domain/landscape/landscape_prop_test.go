package landscape_test

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func propSign(n int) int { return cmp.Compare(n, 0) }

// propVersion is a drawn MAJOR.MINOR.PATCH with an optional pre-release, kept as numbers for the reference.
type propVersion struct {
	nums [3]int
	pre  string
}

func (v propVersion) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.nums[0], v.nums[1], v.nums[2])
	if v.pre != "" {
		s += "-" + v.pre
	}
	return s
}

// propCompare is SemVer precedence restated: numbers, then a release above its pre-releases, then pre-releases
// in text order.
func propCompare(a, b propVersion) int {
	if c := slices.Compare(a.nums[:], b.nums[:]); c != 0 {
		return c
	}
	switch {
	case a.pre == b.pre:
		return 0
	case a.pre == "":
		return 1
	case b.pre == "":
		return -1
	}
	return strings.Compare(a.pre, b.pre)
}

func genVersion() *rapid.Generator[propVersion] {
	return rapid.Custom(func(t *rapid.T) propVersion {
		n := rapid.IntRange(0, 2) // small numbers: equal cores are common, so the pre-release rules are exercised
		return propVersion{nums: [3]int{n.Draw(t, "major"), n.Draw(t, "minor"), n.Draw(t, "patch")},
			pre: rapid.SampledFrom([]string{"", "", "rc1", "rc2", "alpha", "beta.1"}).Draw(t, "pre")}
	})
}

// TestCompareVersionsIsAnOrderProp: CompareVersions agrees with SemVer precedence, is reflexive, antisymmetric
// and transitive, ignores a leading v, and every drawn version is a version.
func TestCompareVersionsIsAnOrderProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		a, b, c := genVersion().Draw(rt, "a"), genVersion().Draw(rt, "b"), genVersion().Draw(rt, "c")
		for _, v := range []propVersion{a, b, c} {
			if !landscape.IsVersion(v.String()) || !landscape.IsVersion("v"+v.String()) {
				rt.Fatalf("%s is not a version", v)
			}
		}
		got := propSign(landscape.CompareVersions(a.String(), b.String()))
		if want := propSign(propCompare(a, b)); got != want {
			rt.Fatalf("CompareVersions(%s, %s) = %d, precedence says %d", a, b, got, want)
		}
		if landscape.CompareVersions(a.String(), a.String()) != 0 || got != -propSign(landscape.CompareVersions(b.String(), a.String())) {
			rt.Fatalf("CompareVersions is not reflexive/antisymmetric on %s, %s", a, b)
		}
		if landscape.CompareVersions("v"+a.String(), b.String()) != landscape.CompareVersions(a.String(), b.String()) {
			rt.Fatalf("a leading v changes the comparison of %s", a)
		}
		ab, bc, ac := landscape.CompareVersions(a.String(), b.String()), landscape.CompareVersions(b.String(), c.String()), landscape.CompareVersions(a.String(), c.String())
		if ab <= 0 && bc <= 0 && ac > 0 {
			rt.Fatalf("not transitive: %s <= %s <= %s but %s > %s", a, b, c, a, c)
		}
	})
}

// TestIsVersionRejectsMalformedProp: dropping or garbling a part of a valid version makes it not a version.
func TestIsVersionRejectsMalformedProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		v := genVersion().Draw(rt, "version")
		core := fmt.Sprintf("%d.%d.%d", v.nums[0], v.nums[1], v.nums[2])
		bad := rapid.SampledFrom([]string{
			strconv.Itoa(v.nums[0]) + "." + strconv.Itoa(v.nums[1]), core + ".0", "", ".", "1..2", "a.b.c", "1.2.x", " " + core, core + " ",
		}).Draw(rt, "bad")
		if landscape.IsVersion(bad) {
			rt.Fatalf("%q is not a version", bad)
		}
	})
}

// TestTypePartsRoundTripProp: a CloudEvents type built from its parts splits back into them, with or without
// the breaking-version suffix.
func TestTypePartsRoundTripProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		org := rapid.SampledFrom([]string{"warehouse", "retailnetwork"}).Draw(rt, "org")
		sub := rapid.StringMatching(`[a-z]{1,6}(-[a-z]{1,6})?`).Draw(rt, "subdomain")
		seg := rapid.StringMatching(`[a-z]{1,6}(-[a-z]{1,6})?`).Draw(rt, "segment")
		entity := rapid.StringMatching(`[a-z][a-zA-Z]{0,8}`).Draw(rt, "entity")
		name := rapid.StringMatching(`[A-Z][A-Za-z0-9]{1,10}`).Draw(rt, "name")
		typ := fmt.Sprintf("com.%s.%s.%s.%s.%s", org, sub, seg, entity, name)
		if rapid.Bool().Draw(rt, "versioned") {
			typ += fmt.Sprintf(".v%d", rapid.IntRange(2, 9).Draw(rt, "major"))
		}
		gotSeg, gotEntity, gotName, ok := landscape.TypeParts(typ)
		if !ok || gotSeg != seg || gotEntity != entity || gotName != name {
			rt.Fatalf("TypeParts(%q) = %q, %q, %q, %v", typ, gotSeg, gotEntity, gotName, ok)
		}
	})
}

// TestClassificationProp: the result is one of Core, Supporting, Generic or empty, it is the first recognised part
// of a compound value, ignores case and spaces, and normalising twice changes nothing.
func TestClassificationProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		parts := rapid.SliceOfN(rapid.SampledFrom([]string{"core", "SUPPORTING", " Generic ", "x", "", "Core2"}), 1, 3).Draw(rt, "parts")
		raw := strings.Join(parts, "/")
		got := landscape.Classification(raw)
		want := ""
		for _, p := range parts {
			if canon, ok := map[string]string{"core": "Core", "supporting": "Supporting", "generic": "Generic"}[strings.ToLower(strings.TrimSpace(p))]; ok {
				want = canon
				break
			}
		}
		if got != want || landscape.Classification(got) != got {
			rt.Fatalf("Classification(%q) = %q, want %q", raw, got, want)
		}
	})
}
