package github

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// maxFrontMatterBytes bounds the front matter of one catalog file; the body is never read.
const maxFrontMatterBytes = 1 << 20

// collections maps an EventCatalog folder name to the kind of the resources inside it.
var collections = map[string]string{
	"services": landscape.EntryService, "events": landscape.EntryEvent, "queries": landscape.EntryQuery,
	"commands": landscape.EntryCommand, "channels": landscape.EntryChannel, "flows": landscape.EntryFlow,
	"entities": landscape.EntryEntity, "subdomains": landscape.EntrySubdomain, "domains": landscape.EntryDomain,
}

// ClassifyCatalogPath tells whether name (relative to the repository root) is an EventCatalog
// resource file and where it sits: `<collection>/<id>/index.mdx`, nested under domains/<d>/ and
// services/<s>/, a `versioned/<v>/index.mdx` copy, or `users/<id>.mdx` / `teams/<id>.mdx`.
func ClassifyCatalogPath(name string) (landscape.CatalogEntry, bool) {
	segs := strings.Split(name, "/")
	if len(segs) == 2 && (segs[0] == "users" || segs[0] == "teams") && isMarkdown(segs[1]) {
		return landscape.CatalogEntry{Kind: strings.TrimSuffix(segs[0], "s"), Path: name}, true
	}
	last := segs[len(segs)-1]
	if last != "index.mdx" && last != "index.md" {
		return landscape.CatalogEntry{}, false
	}
	e := landscape.CatalogEntry{Path: name}
	segs = segs[:len(segs)-1]
	if n := len(segs); n >= 2 && segs[n-2] == "versioned" {
		e.Versioned, segs = segs[n-1], segs[:n-2]
	}
	for i := 0; i+1 < len(segs); i += 2 {
		kind, ok := collections[segs[i]]
		if !ok {
			return landscape.CatalogEntry{}, false
		}
		if i+2 == len(segs) {
			e.Kind = kind
			return e, true
		}
		if !within(&e, kind, segs[i+1]) {
			return landscape.CatalogEntry{}, false
		}
	}
	return landscape.CatalogEntry{}, false
}

// within records the folder a resource file sits in: domains/<d>/ and subdomains/<s>/ name its
// domain (a subdomain's resources belong to the subdomain), services/<s>/ its service; any other
// collection does not nest resources.
func within(e *landscape.CatalogEntry, kind, id string) bool {
	switch kind {
	case landscape.EntryDomain, landscape.EntrySubdomain:
		e.DomainID = id
	case landscape.EntryService:
		e.ServiceID = id
	default:
		return false
	}
	return true
}

func isMarkdown(name string) bool {
	return strings.HasSuffix(name, ".mdx") || strings.HasSuffix(name, ".md")
}

// errNoFrontMatter is a catalog file that does not start with a `---` front matter block.
var errNoFrontMatter = errors.New("no front matter")

// ReadFrontMatter reads the YAML front matter of a Markdown stream, stopping at its closing
// `---`: the rest of the file is never read.
func ReadFrontMatter(r io.Reader) ([]byte, error) {
	sc := bufio.NewScanner(io.LimitReader(r, maxFrontMatterBytes+8))
	sc.Buffer(make([]byte, 0, 64<<10), maxFrontMatterBytes)
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "---" {
		return nil, errNoFrontMatter
	}
	var buf bytes.Buffer
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "---" {
			return buf.Bytes(), nil
		}
		buf.Write(sc.Bytes())
		buf.WriteByte('\n')
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("unterminated front matter")
}

// readEntry decodes the front matter of one catalog file; a file without one is skipped.
func readEntry(e landscape.CatalogEntry, r io.Reader) (landscape.CatalogEntry, bool, error) {
	front, err := ReadFrontMatter(r)
	if errors.Is(err, errNoFrontMatter) {
		return e, false, nil
	}
	if err != nil {
		return e, false, fmt.Errorf("read front matter of %s: %w", e.Path, err)
	}
	doc, err := Decoder{}.Decode(e.Path+".yaml", front)
	if err != nil {
		return e, false, fmt.Errorf("decode front matter: %w", err)
	}
	e.Front = doc
	return e, true, nil
}
