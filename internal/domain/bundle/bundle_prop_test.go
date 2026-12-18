package bundle_test

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/IQVO/iqvo-assets-control/internal/domain/bundle"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

var propAt = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// genFiles draws a valid file set: the two mandatory descriptors plus up to a few clean relative paths
// (none starting with "..": the guard also refuses a harmless "..name", see PBT.md, observation O2).
func genFiles(t *rapid.T) map[string]string {
	files := map[string]string{
		landscape.BundleApplicationFile: rapid.String().Draw(t, "application.yaml"),
		landscape.BundleAssetsFile:      rapid.String().Draw(t, "system-assets.yaml"),
	}
	name := rapid.StringMatching(`[a-zA-Z0-9_.-]{1,8}(/[a-zA-Z0-9_-]{1,8}){0,2}`).Filter(func(s string) bool {
		return !strings.HasPrefix(s, "..") && s != "." && !strings.HasPrefix(s, "./")
	})
	for _, n := range rapid.SliceOfN(name, 0, 5).Draw(t, "names") {
		files[n] = rapid.String().Draw(t, "content")
	}
	return files
}

// TestNewAcceptsEveryValidBundleProp: a kebab-case application, a plain SemVer and clean relative UTF-8 files
// holding the two descriptors always make a bundle whose digest is the files' digest, stamped in UTC.
func TestNewAcceptsEveryValidBundleProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		app := rapid.StringMatching(`[a-z0-9][a-z0-9-]{0,20}`).Draw(rt, "app")
		version := rapid.StringMatching(`[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}(-[a-z0-9]{1,5})?`).Draw(rt, "version")
		files := genFiles(rt)
		in := time.FixedZone("z", rapid.IntRange(-12, 12).Draw(rt, "zone")*3600)
		b, err := bundle.New(app, version, files, propAt.In(in), "key")
		if err != nil {
			rt.Fatalf("New(%q, %q, %d files) refused a valid bundle: %v", app, version, len(files), err)
		}
		if b.Application != app || b.Version != version || b.SHA256 != bundle.Digest(files) || len(b.SHA256) != 64 ||
			!b.ReceivedAt.Equal(propAt) || b.ReceivedAt.Location() != time.UTC || b.IdempotencyKey != "key" {
			rt.Fatalf("bundle = %+v", b)
		}
	})
}

// TestNewRejectsEachBrokenRuleProp: from a valid bundle, breaking exactly one rule is refused with ErrInvalid.
func TestNewRejectsEachBrokenRuleProp(t *testing.T) {
	breaks := map[string]func(rt *rapid.T, app, version *string, files map[string]string){
		"upper-case application": func(_ *rapid.T, app, _ *string, _ map[string]string) { *app = strings.ToUpper(*app) + "X" },
		"empty application":      func(_ *rapid.T, app, _ *string, _ map[string]string) { *app = "" },
		"v-prefixed version":     func(_ *rapid.T, _, v *string, _ map[string]string) { *v = "v" + *v },
		"two-part version":       func(_ *rapid.T, _, v *string, _ map[string]string) { *v = "1.2" },
		"missing descriptor": func(_ *rapid.T, _, _ *string, f map[string]string) {
			delete(f, landscape.BundleAssetsFile)
		},
		"parent path": func(rt *rapid.T, _, _ *string, f map[string]string) {
			f["../"+rapid.StringMatching(`[a-z]{1,5}`).Draw(rt, "leaf")] = ""
		},
		"absolute path": func(rt *rapid.T, _, _ *string, f map[string]string) {
			f["/"+rapid.StringMatching(`[a-z]{1,5}`).Draw(rt, "leaf")] = ""
		},
		"unclean path": func(rt *rapid.T, _, _ *string, f map[string]string) {
			f[rapid.StringMatching(`[a-z]{1,5}`).Draw(rt, "dir")+"//x"] = ""
		},
		"invalid UTF-8": func(_ *rapid.T, _, _ *string, f map[string]string) { f["bad.txt"] = "ok\xff" },
		"oversized file": func(_ *rapid.T, _, _ *string, f map[string]string) {
			f["big.txt"] = strings.Repeat("x", bundle.MaxFileBytes+1)
		},
		"too many files": func(_ *rapid.T, _, _ *string, f map[string]string) {
			for i := range bundle.MaxFiles {
				f["f"+strings.Repeat("a", i+1)] = ""
			}
		},
	}
	names := make([]string, 0, len(breaks))
	for n := range breaks {
		names = append(names, n)
	}
	rapid.Check(t, func(rt *rapid.T) {
		app, version := "warehouse-planning", "1.2.3"
		files := genFiles(rt)
		rule := rapid.SampledFrom(names).Draw(rt, "rule")
		breaks[rule](rt, &app, &version, files)
		if _, err := bundle.New(app, version, files, propAt, ""); !errors.Is(err, bundle.ErrInvalid) {
			rt.Fatalf("%s: New(%q, %q, %d files) = %v, want ErrInvalid", rule, app, version, len(files), err)
		}
	})
}

// TestDigestIdentifiesTheFileSetProp: the digest ignores insertion order but changes with any file's
// content, any file's name and the set of files (names without a newline: see PBT.md, observation O1).
func TestDigestIdentifiesTheFileSetProp(t *testing.T) {
	name := rapid.StringMatching(`[a-z0-9./_-]{1,10}`)
	rapid.Check(t, func(rt *rapid.T) {
		files := rapid.MapOfN(name, rapid.String(), 1, 6).Draw(rt, "files")
		d := bundle.Digest(files)
		clone := maps.Clone(files)
		if bundle.Digest(clone) != d {
			rt.Fatalf("digest differs for an equal set")
		}
		key := rapid.SampledFrom(sortedKeys(files)).Draw(rt, "key")
		changed := maps.Clone(files)
		changed[key] += "x"
		if bundle.Digest(changed) == d {
			rt.Fatalf("digest ignores a change to the content of %q", key)
		}
		renamed := maps.Clone(files)
		delete(renamed, key)
		renamed[key+"-renamed"] = files[key]
		if bundle.Digest(renamed) == d {
			rt.Fatalf("digest ignores the rename of %q", key)
		}
		extra := maps.Clone(files)
		extra["zz-extra-file"] = ""
		if _, had := files["zz-extra-file"]; !had && bundle.Digest(extra) == d {
			rt.Fatalf("digest ignores an added file")
		}
	})
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// rapid needs a stable order to replay a draw
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

// TestNewFileCountBoundaryProp: a bundle holds 1 to MaxFiles files: exactly MaxFiles is accepted, one more is not.
func TestNewFileCountBoundaryProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(bundle.MaxFiles-3, bundle.MaxFiles+3).Draw(rt, "files")
		files := map[string]string{landscape.BundleApplicationFile: "a", landscape.BundleAssetsFile: "b"}
		for i := 0; len(files) < n; i++ {
			files[fmt.Sprintf("f%03d.yaml", i)] = ""
		}
		_, err := bundle.New("warehouse-planning", "1.2.3", files, propAt, "")
		if (err == nil) != (n <= bundle.MaxFiles) {
			rt.Fatalf("%d files: err %v (limit %d)", n, err, bundle.MaxFiles)
		}
	})
}
