package github

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Limits of one ecosystem tarball.
const (
	maxFileBytes    = 16 << 20
	maxTarballBytes = 256 << 20
)

var (
	asyncapiRE = regexp.MustCompile(`^specs/([^/]+)/asyncapi\.ya?ml$`)
	openapiRE  = regexp.MustCompile(`^specs/([^/]+)/openapi[^/]*\.ya?ml$`)
	// serviceSpecRE is a specification document of a catalog service's current version.
	serviceSpecRE = regexp.MustCompile(`^domains/(?:[^/]+/)*services/([^/]+)/(?:openapi|asyncapi)[^/]*\.ya?ml$`)
)

// ErrNoCatalog is returned for an ecosystem tarball without catalog.contexts.mjs.
var ErrNoCatalog = errors.New("the ecosystem tarball has no catalog.contexts.mjs")

// ReadEcosystem reads an ecosystem repository tarball (GitHub's tar.gz with one top-level folder)
// into the decoded inputs of an import: the evaluated catalog, every spec copy, the no-consumer
// allowlist and the front matter of every EventCatalog resource file (read as a stream; the
// Markdown bodies and the schema files next to them are skipped).
func ReadEcosystem(r io.Reader, repository, ref, commit string) (landscape.Ecosystem, error) {
	eco := landscape.Ecosystem{Repository: repository, Ref: ref, Commit: commit,
		AsyncAPI: map[string]landscape.SpecFile{}, OpenAPI: map[string][]landscape.SpecFile{},
		NoConsumerReasons: map[string]string{}}
	gz, err := gzip.NewReader(io.LimitReader(r, maxTarballBytes))
	if err != nil {
		return eco, fmt.Errorf("open ecosystem tarball: %w", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	var catalog []byte
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return eco, fmt.Errorf("read ecosystem tarball: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		body, err := readMember(&eco, stripTop(h.Name), tr)
		if err != nil {
			return eco, err
		}
		if body != nil {
			catalog = body
		}
	}
	if catalog == nil {
		return eco, ErrNoCatalog
	}
	for ctx := range eco.OpenAPI {
		specs := eco.OpenAPI[ctx]
		sort.Slice(specs, func(i, j int) bool { return specs[i].Path < specs[j].Path })
	}
	sort.Slice(eco.ServiceSpecs, func(i, j int) bool { return eco.ServiceSpecs[i].Path < eco.ServiceSpecs[j].Path })
	eco.Catalog, err = EvaluateCatalog(catalog)
	return eco, err
}

// readMember reads one regular file of the tarball into eco: the front matter of a catalog
// resource file (streamed: the body is never read), a spec copy or the no-consumer allowlist; it
// answers the content of catalog.contexts.mjs (nil for any other file).
func readMember(eco *landscape.Ecosystem, name string, r io.Reader) ([]byte, error) {
	if entry, ok := ClassifyCatalogPath(name); ok {
		entry, ok, err := readEntry(entry, r)
		if ok {
			eco.Entries = append(eco.Entries, entry)
		}
		return nil, err
	}
	if m := serviceSpecRE.FindStringSubmatch(name); m != nil {
		body, err := io.ReadAll(io.LimitReader(r, maxFileBytes))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		eco.ServiceSpecs = append(eco.ServiceSpecs, landscape.ServiceSpec{ServiceID: m[1], Path: name, Raw: body})
		return nil, nil
	}
	if !wanted(name) {
		return nil, nil
	}
	body, err := io.ReadAll(io.LimitReader(r, maxFileBytes))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if name == "catalog.contexts.mjs" {
		return body, nil
	}
	return nil, addSpec(eco, name, body)
}

func stripTop(name string) string {
	if _, rest, ok := strings.Cut(name, "/"); ok {
		return rest
	}
	return name
}

func wanted(name string) bool {
	return name == "catalog.contexts.mjs" || name == "specs/no-consumer-reasons.yaml" ||
		asyncapiRE.MatchString(name) || openapiRE.MatchString(name)
}

func addSpec(eco *landscape.Ecosystem, name string, body []byte) error {
	if name == "specs/no-consumer-reasons.yaml" {
		return readReasons(eco, body)
	}
	doc, err := Decoder{}.Decode(name, body)
	if err != nil {
		return fmt.Errorf("decode ecosystem spec: %w", err)
	}
	spec := landscape.SpecFile{Path: name, Doc: doc}
	if m := asyncapiRE.FindStringSubmatch(name); m != nil {
		eco.AsyncAPI[m[1]] = spec
		return nil
	}
	ctx := path.Base(path.Dir(name))
	eco.OpenAPI[ctx] = append(eco.OpenAPI[ctx], spec)
	return nil
}

// readReasons reads the allowlist; a comments-only file (empty by design) is no allowlist.
func readReasons(eco *landscape.Ecosystem, body []byte) error {
	hasEntries := false
	for _, l := range strings.Split(string(body), "\n") {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
			hasEntries = true
			break
		}
	}
	if !hasEntries {
		return nil
	}
	doc, err := Decoder{}.Decode("no-consumer-reasons.yaml", body)
	if err != nil {
		return fmt.Errorf("decode specs/no-consumer-reasons.yaml: %w", err)
	}
	for t, v := range doc {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			eco.NoConsumerReasons[t] = strings.TrimSpace(s)
		}
	}
	return nil
}
