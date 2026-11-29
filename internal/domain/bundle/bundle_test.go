package bundle

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

var t0 = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func valid() map[string]string {
	return map[string]string{"application.yaml": "application: {id: a}", "system-assets.yaml": "assets: []", "SHA256SUMS": "x"}
}

func TestNew(t *testing.T) {
	b, err := New("warehouse-planning", "2.0.5", valid(), t0.In(time.FixedZone("x", 3600)), "k")
	if err != nil {
		t.Fatal(err)
	}
	if b.Application != "warehouse-planning" || b.Version != "2.0.5" || b.IdempotencyKey != "k" || !b.ReceivedAt.Equal(t0) ||
		b.ReceivedAt.Location() != time.UTC || b.SHA256 != Digest(valid()) || len(b.SHA256) != 64 {
		t.Fatalf("bundle = %+v", b)
	}
}

func TestNewRejects(t *testing.T) {
	big := valid()
	big["big.yaml"] = strings.Repeat("x", MaxFileBytes+1)
	many := valid()
	for i := 0; i < MaxFiles; i++ {
		many[strings.Repeat("f", i+1)] = ""
	}
	total := valid()
	for i := 0; i < 5; i++ {
		total[strings.Repeat("t", i+1)] = strings.Repeat("x", MaxFileBytes)
	}
	cases := []struct {
		name, app, version string
		files              map[string]string
		want               string
	}{
		{"application", "Bad_App", "1.0.0", valid(), "kebab-case"},
		{"empty application", "", "1.0.0", valid(), "kebab-case"},
		{"version", "a", "1.0", valid(), "MAJOR.MINOR.PATCH"},
		{"v prefix", "a", "v1.0.0", valid(), "MAJOR.MINOR.PATCH"},
		{"no files", "a", "1.0.0", map[string]string{}, "1 to 64"},
		{"too many files", "a", "1.0.0", many, "1 to 64"},
		{"absolute path", "a", "1.0.0", merge(valid(), "/etc/passwd", ""), "clean relative path"},
		{"parent path", "a", "1.0.0", merge(valid(), "../x", ""), "clean relative path"},
		{"unclean path", "a", "1.0.0", merge(valid(), "a//b", ""), "clean relative path"},
		{"empty path", "a", "1.0.0", merge(valid(), "", ""), "clean relative path"},
		{"file size", "a", "1.0.0", big, "exceeds"},
		{"total size", "a", "1.0.0", total, "the files exceed"},
		{"utf-8", "a", "1.0.0", merge(valid(), "x.yaml", "\xff"), "not UTF-8"},
		{"application.yaml", "a", "1.0.0", map[string]string{"system-assets.yaml": ""}, "application.yaml is required"},
		{"system-assets.yaml", "a", "1.0.0", map[string]string{"application.yaml": ""}, "system-assets.yaml is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := New(tc.app, tc.version, tc.files, t0, "")
			if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func merge(m map[string]string, k, v string) map[string]string {
	m[k] = v
	return m
}

func TestDigest(t *testing.T) {
	a := Digest(map[string]string{"a": "1", "b": "2"})
	if a != Digest(map[string]string{"b": "2", "a": "1"}) {
		t.Fatal("digest depends on map order")
	}
	if a == Digest(map[string]string{"a": "1", "b": "3"}) || a == Digest(map[string]string{"a": "1", "c": "2"}) {
		t.Fatal("digest ignores content or names")
	}
}

func TestDecodeKeepsEveryFilesBytes(t *testing.T) {
	b, _ := New("a", "1.2.3", valid(), t0, "")
	lb, err := b.Decode(func(string, []byte) (landscape.Doc, error) { return landscape.Doc{}, nil })
	if err != nil || len(lb.Raw) != len(b.Files) || string(lb.Raw["application.yaml"]) != b.Files["application.yaml"] {
		t.Fatalf("every file keeps its bytes, SHA256SUMS included: %v %v", lb.Raw, err)
	}
}

func TestDecode(t *testing.T) {
	b, _ := New("a", "1.2.3", valid(), t0, "")
	var decoded []string
	lb, err := b.Decode(func(name string, _ []byte) (landscape.Doc, error) {
		decoded = append(decoded, name)
		return landscape.Doc{"name": name}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if lb.Application != "a" || lb.Version != "1.2.3" || !lb.Pushed || lb.Path != "system/1.2.3" || lb.Repository != "pushed:a" ||
		lb.Commit != b.SHA256 || len(lb.Files) != 2 || lb.Files["application.yaml"]["name"] != "application.yaml" {
		t.Fatalf("decoded = %+v", lb)
	}
	if len(decoded) != 2 {
		t.Fatalf("SHA256SUMS is not decoded: %v", decoded)
	}
	_, err = b.Decode(func(string, []byte) (landscape.Doc, error) { return nil, errors.New("bad yaml") })
	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "bad yaml") {
		t.Fatalf("err = %v", err)
	}
	j, _ := New("a", "1.2.3", merge(valid(), "a2a/card.JSON", "{}"), t0, "")
	n := 0
	_, _ = j.Decode(func(string, []byte) (landscape.Doc, error) { n++; return landscape.Doc{}, nil })
	if n != 3 {
		t.Fatalf("json files are decoded too: %d", n)
	}
}
