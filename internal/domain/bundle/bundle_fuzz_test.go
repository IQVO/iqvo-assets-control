package bundle_test

import (
	"path"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/IQVO/iqvo-assets-control/internal/domain/bundle"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

var fuzzAppRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// FuzzBundleNew: any application, version and file never panic; an accepted bundle really satisfies the
// pushed-bundle invariants (kebab-case application, plain SemVer, clean relative UTF-8 paths, both
// descriptors) and a refusal is always ErrInvalid.
func FuzzBundleNew(f *testing.F) {
	f.Add("warehouse-planning", "2.0.5", "extra/file.yaml", "a: 1", "k")
	f.Add("Bad_App", "v1.0", "../x", "\xff", "")
	f.Add("a", "1.0.0", "a//b", "", "key")
	f.Add("a", "1.0.0-rc1", "/abs", "x", "k")
	f.Fuzz(func(t *testing.T, app, version, name, content, key string) {
		files := map[string]string{landscape.BundleApplicationFile: "a", landscape.BundleAssetsFile: "b", name: content}
		b, err := bundle.New(app, version, files, time.Unix(0, 0), key)
		if err != nil {
			if !strings.Contains(err.Error(), bundle.ErrInvalid.Error()) {
				t.Fatalf("a refusal that is not ErrInvalid: %v", err)
			}
			return
		}
		if !fuzzAppRE.MatchString(app) || !landscape.IsVersion(version) || strings.HasPrefix(version, "v") {
			t.Fatalf("accepted application %q / version %q", app, version)
		}
		for n, c := range b.Files {
			if n == "" || path.Clean(n) != n || path.IsAbs(n) || strings.HasPrefix(n, "..") || !utf8.ValidString(c) {
				t.Fatalf("accepted file %q (utf8 %v)", n, utf8.ValidString(c))
			}
		}
		if b.SHA256 != bundle.Digest(b.Files) {
			t.Fatalf("digest does not match the files")
		}
	})
}
