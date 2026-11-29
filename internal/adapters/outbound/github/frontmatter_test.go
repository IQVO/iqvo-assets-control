package github_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func TestClassifyCatalogPath(t *testing.T) {
	cases := map[string]*landscape.CatalogEntry{
		"domains/wms/index.mdx": {Kind: landscape.EntryDomain, Path: "domains/wms/index.mdx"},
		"domains/wms/subdomains/storage/index.mdx": {Kind: landscape.EntrySubdomain, Path: "domains/wms/subdomains/storage/index.mdx",
			DomainID: "wms"},
		"domains/wms/services/a-api/index.mdx": {Kind: landscape.EntryService, Path: "domains/wms/services/a-api/index.mdx", DomainID: "wms"},
		"domains/wms/services/a/versioned/1.0.0/index.mdx": {Kind: landscape.EntryService,
			Path: "domains/wms/services/a/versioned/1.0.0/index.mdx", DomainID: "wms", Versioned: "1.0.0"},
		"domains/wms/subdomains/s/services/a/events/a-E/index.md": {Kind: landscape.EntryEvent,
			Path: "domains/wms/subdomains/s/services/a/events/a-E/index.md", DomainID: "s", ServiceID: "a"},
		"domains/wms/services/a/queries/a-q/versioned/0.1.0/index.mdx": {Kind: landscape.EntryQuery,
			Path: "domains/wms/services/a/queries/a-q/versioned/0.1.0/index.mdx", DomainID: "wms", ServiceID: "a", Versioned: "0.1.0"},
		"services/a/commands/c/index.mdx":       {Kind: landscape.EntryCommand, Path: "services/a/commands/c/index.mdx", ServiceID: "a"},
		"channels/warehouse.x.events/index.mdx": {Kind: landscape.EntryChannel, Path: "channels/warehouse.x.events/index.mdx"},
		"flows/f/index.mdx":                     {Kind: landscape.EntryFlow, Path: "flows/f/index.mdx"},
		"entities/e/index.mdx":                  {Kind: landscape.EntryEntity, Path: "entities/e/index.mdx"},
		"users/claudioed.mdx":                   {Kind: landscape.EntryUser, Path: "users/claudioed.mdx"},
		"teams/core.md":                         {Kind: landscape.EntryTeam, Path: "teams/core.md"},
		"users/claudioed.png":                   nil,
		"domains/wms/services/a/schema.json":    nil,
		"domains/wms/services/a/openapi.yaml":   nil,
		"docs/x/index.mdx":                      nil,
		"channels/x/events/e/index.mdx":         nil,
		"domains/wms/services/index.mdx":        nil,
		"index.mdx":                             nil,
	}
	for path, want := range cases {
		got, ok := github.ClassifyCatalogPath(path)
		if want == nil {
			if ok {
				t.Fatalf("%s is not a catalog resource: %+v", path, got)
			}
			continue
		}
		if !ok || !reflect.DeepEqual(got, *want) {
			t.Fatalf("%s:\n got %+v %v\nwant %+v", path, got, ok, *want)
		}
	}
}

func TestReadFrontMatterStopsAtItsEnd(t *testing.T) {
	body := "---\nid: a\nname: A\n---\n# Title\n" + strings.Repeat("x", 1<<12)
	// the reader fails after the front matter: the body is never read
	r := iotest.TimeoutReader(strings.NewReader(body))
	front, err := github.ReadFrontMatter(iotest.HalfReader(r))
	if err != nil || string(front) != "id: a\nname: A\n" {
		t.Fatalf("front = %q %v", front, err)
	}
	for _, bad := range []string{"no front matter", "---\nid: a\n", ""} {
		if _, err := github.ReadFrontMatter(strings.NewReader(bad)); err == nil {
			t.Fatalf("%q has no complete front matter", bad)
		}
	}
	if _, err := github.ReadFrontMatter(iotest.ErrReader(errors.New("boom"))); err == nil {
		t.Fatal("a read error is answered")
	}
}
