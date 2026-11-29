package usecases

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// ErrSpecificationsUnavailable is a Reader wired over a model reader that stores no documents.
var ErrSpecificationsUnavailable = errors.New("the model reader serves no specification documents")

// SpecificationQuery selects one specification document of a system: the kind (required), the
// source ("" = bundle when the bundle declares one, else the ecosystem copy) and the path ("" =
// the primary document, `<kind>.yaml` before e.g. `openapi-reports.yaml`).
type SpecificationQuery struct{ Kind, Source, Path string }

// SpecificationDocument is one selected document and the snapshot it was read from.
type SpecificationDocument struct {
	Snapshot SnapshotRef
	// Pinned is true when the request named a snapshot id: the answer never changes.
	Pinned  bool
	Ref     fleet.SpecificationRef
	Content []byte
}

// ListSpecifications answers the specification documents of a system (ADR 0008).
func (s *Reader) ListSpecifications(ctx context.Context, sel, systemID string) (List[fleet.SpecificationRef], error) {
	snap, refs, err := s.systemSpecifications(ctx, sel, systemID)
	if err != nil {
		return List[fleet.SpecificationRef]{}, err
	}
	return List[fleet.SpecificationRef]{Snapshot: refOf(snap.snap), Items: refs}, nil
}

// GetSpecification answers one specification document of a system with its bytes.
func (s *Reader) GetSpecification(ctx context.Context, sel, systemID string, q SpecificationQuery) (SpecificationDocument, error) {
	if !slices.Contains(fleet.SpecificationKinds, q.Kind) {
		return SpecificationDocument{}, &InvalidParameterError{Name: "kind", Reason: "must be one of " + strings.Join(fleet.SpecificationKinds, ", ")}
	}
	if q.Source != "" && !slices.Contains(fleet.SpecificationSources, q.Source) {
		return SpecificationDocument{}, &InvalidParameterError{Name: "source", Reason: "must be one of " + strings.Join(fleet.SpecificationSources, ", ")}
	}
	snap, refs, err := s.systemSpecifications(ctx, sel, systemID)
	if err != nil {
		return SpecificationDocument{}, err
	}
	ref, ok := SelectSpecification(refs, q)
	if !ok {
		id := systemID + "/" + q.Kind
		if q.Source != "" {
			id += "?source=" + q.Source
		}
		return SpecificationDocument{}, notFound("specification", id)
	}
	doc, found, err := s.specs.ReadDocument(ctx, ref.SHA256)
	if err != nil {
		return SpecificationDocument{}, err
	}
	if !found {
		return SpecificationDocument{}, fmt.Errorf("document %s of %s is missing from the store", ref.SHA256, ref.Path)
	}
	return SpecificationDocument{Snapshot: refOf(snap.snap), Pinned: snap.pinned, Ref: ref, Content: doc.Content}, nil
}

// pinnedSnapshot is a resolved snapshot and whether the request named it.
type pinnedSnapshot struct {
	snap   *snapshot.Snapshot
	pinned bool
}

// systemSpecifications resolves the snapshot, checks the system and reads its references.
func (s *Reader) systemSpecifications(ctx context.Context, sel, systemID string) (pinnedSnapshot, []fleet.SpecificationRef, error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return pinnedSnapshot{}, nil, err
	}
	if _, ok := ix.System(systemID); !ok {
		return pinnedSnapshot{}, nil, notFound("system", systemID)
	}
	if s.specs == nil {
		return pinnedSnapshot{}, nil, ErrSpecificationsUnavailable
	}
	refs, err := s.specs.ListSpecifications(ctx, snap.ID(), systemID)
	if err != nil {
		return pinnedSnapshot{}, nil, err
	}
	if refs == nil {
		refs = []fleet.SpecificationRef{}
	}
	return pinnedSnapshot{snap: snap, pinned: sel != "" && sel != Latest}, refs, nil
}

// SelectSpecification picks the document a query names: of its kind, of its source when set
// (else the bundle's before the ecosystem's), at its path when set (else the primary document).
func SelectSpecification(refs []fleet.SpecificationRef, q SpecificationQuery) (fleet.SpecificationRef, bool) {
	var cands []fleet.SpecificationRef
	for _, r := range refs {
		if r.Kind == q.Kind && (q.Source == "" || r.Source == q.Source) && (q.Path == "" || r.Path == q.Path) {
			cands = append(cands, r)
		}
	}
	if len(cands) == 0 {
		return fleet.SpecificationRef{}, false
	}
	slices.SortStableFunc(cands, func(a, b fleet.SpecificationRef) int {
		if c := slices.Index(fleet.SpecificationSources, a.Source) - slices.Index(fleet.SpecificationSources, b.Source); c != 0 {
			return c
		}
		if pa, pb := isPrimary(a), isPrimary(b); pa != pb {
			if pa {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Path, b.Path)
	})
	return cands[0], true
}

// isPrimary reports whether the document is the kind's main file (`openapi.yaml`, not
// `openapi-reports.yaml`). Cards and primitives are always primary.
func isPrimary(r fleet.SpecificationRef) bool {
	if r.Kind != fleet.SpecOpenAPI && r.Kind != fleet.SpecAsyncAPI {
		return true
	}
	base := path.Base(r.Path)
	return strings.TrimSuffix(base, path.Ext(base)) == r.Kind
}

// SpecificationJSON is the document as JSON: a JSON document as stored, a YAML one converted (its
// keys as strings, HTML characters unescaped).
func SpecificationJSON(content []byte, mediaType string) ([]byte, error) {
	if strings.HasSuffix(mediaType, "json") {
		if !json.Valid(content) {
			return nil, errors.New("the stored JSON document is not valid JSON")
		}
		return content, nil
	}
	var v any
	if err := yaml.Unmarshal(content, &v); err != nil {
		return nil, fmt.Errorf("convert the YAML document to JSON: %w", err)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(jsonable(v)); err != nil {
		return nil, fmt.Errorf("convert the YAML document to JSON: %w", err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// jsonable turns YAML's map[any]any (integer keys such as response codes) into map[string]any.
func jsonable(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			t[k] = jsonable(e)
		}
		return t
	case map[any]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[fmt.Sprint(k)] = jsonable(e)
		}
		return out
	case []any:
		for i, e := range t {
			t[i] = jsonable(e)
		}
		return t
	}
	return v
}
