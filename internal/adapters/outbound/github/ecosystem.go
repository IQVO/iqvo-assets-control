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
)

// ErrNoCatalog is returned for an ecosystem tarball without catalog.contexts.mjs.
var ErrNoCatalog = errors.New("the ecosystem tarball has no catalog.contexts.mjs")

// ReadEcosystem reads an ecosystem repository tarball (GitHub's tar.gz with one top-level folder)
// into the decoded inputs of an import: the evaluated catalog, every spec copy and the
// no-consumer allowlist.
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
		name := stripTop(h.Name)
		if !wanted(name) {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(tr, maxFileBytes))
		if err != nil {
			return eco, fmt.Errorf("read %s: %w", name, err)
		}
		if name == "catalog.contexts.mjs" {
			catalog = body
			continue
		}
		if err := addSpec(&eco, name, body); err != nil {
			return eco, err
		}
	}
	if catalog == nil {
		return eco, ErrNoCatalog
	}
	for ctx := range eco.OpenAPI {
		specs := eco.OpenAPI[ctx]
		sort.Slice(specs, func(i, j int) bool { return specs[i].Path < specs[j].Path })
	}
	eco.Catalog, err = EvaluateCatalog(catalog)
	return eco, err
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
