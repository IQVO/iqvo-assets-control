package fleet

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Specification document kinds (ADR 0008).
const (
	SpecOpenAPI       = "openapi"
	SpecAsyncAPI      = "asyncapi"
	SpecMCPServerCard = "mcp-server-card"
	SpecMCPPrimitives = "mcp-primitives"
	SpecA2AAgentCard  = "a2a-agent-card"
)

// SpecificationKinds lists every kind, in display order.
var SpecificationKinds = []string{SpecOpenAPI, SpecAsyncAPI, SpecMCPServerCard, SpecMCPPrimitives, SpecA2AAgentCard}

// Sources of a specification document: the System Assets bundle declares it, the ecosystem's
// EventCatalog carries a copy next to a catalog service.
const (
	SourceBundle    = "bundle"
	SourceEcosystem = "ecosystem"
)

// SpecificationSources lists every source, the declared one first (the default).
var SpecificationSources = []string{SourceBundle, SourceEcosystem}

// Integrity of a stored document against its bundle's SHA256SUMS.
const (
	// IntegrityVerified: SHA256SUMS lists the document with the digest of its bytes.
	IntegrityVerified = "verified"
	// IntegrityMismatch: SHA256SUMS lists the document with another digest.
	IntegrityMismatch = "mismatch"
	// IntegrityUnlisted: the bundle has a SHA256SUMS that does not list the document.
	IntegrityUnlisted = "unlisted"
	// IntegrityUnchecked: nothing to check against (an ecosystem copy, or a bundle without SHA256SUMS).
	IntegrityUnchecked = "unchecked"
)

// SpecificationDigestMismatch is the finding of a bundle document SHA256SUMS does not vouch for.
const SpecificationDigestMismatch = "SPECIFICATION_DIGEST_MISMATCH"

// SpecificationRef is one specification document of a system in one snapshot: where it comes
// from and the digest of its bytes (the document itself is stored once per digest).
type SpecificationRef struct {
	System      string `json:"system"`
	Service     string `json:"service,omitempty"`
	Interface   string `json:"interface,omitempty"`
	Kind        string `json:"kind"`
	Source      string `json:"source"`
	Path        string `json:"path"`
	Version     string `json:"version,omitempty"`
	SpecVersion string `json:"specVersion,omitempty"`
	MediaType   string `json:"mediaType"`
	SHA256      string `json:"sha256"`
	Size        int    `json:"size"`
	Integrity   string `json:"integrity"`
	Repository  string `json:"repository"`
	Commit      string `json:"commit,omitempty"`
}

// SpecificationDocument is the bytes of one document, addressed by their sha256.
type SpecificationDocument struct {
	SHA256  string
	Content []byte
}

// Digest is the lowercase hex sha256 of content.
func Digest(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// MediaType is the media type a document of kind is served as by default.
func MediaType(kind, name string) string {
	json := strings.EqualFold(path.Ext(name), ".json")
	switch {
	case kind == SpecOpenAPI && json:
		return "application/vnd.oai.openapi+json"
	case kind == SpecOpenAPI:
		return "application/vnd.oai.openapi"
	case kind == SpecAsyncAPI && json:
		return "application/vnd.aai.asyncapi+json"
	case kind == SpecAsyncAPI:
		return "application/vnd.aai.asyncapi+yaml"
	case json:
		return "application/json"
	}
	return "application/yaml"
}

// specs accumulates the specification documents of one model.
type specs struct {
	refs     []SpecificationRef
	docs     map[string]*SpecificationDocument
	seen     map[string]bool
	findings []Finding
}

// buildSpecifications records the declared documents of every system's bundle (verified against
// its SHA256SUMS) and the ecosystem copies of every catalog service of a known system.
func (b *builder) buildSpecifications() {
	sp := &specs{docs: map[string]*SpecificationDocument{}, seen: map[string]bool{}}
	picked := landscape.PickBundles(b.in.Bundles)
	apps := make([]string, 0, len(picked))
	for app := range picked {
		apps = append(apps, app)
	}
	slices.Sort(apps)
	for _, app := range apps {
		if _, ok := b.systems[app]; ok {
			b.bundleSpecifications(sp, picked[app])
		}
	}
	for _, s := range b.in.Ecosystem.ServiceSpecs {
		svc, ok := b.services[s.ServiceID]
		if !ok {
			continue
		}
		kind := SpecOpenAPI
		if strings.HasPrefix(path.Base(s.Path), SpecAsyncAPI) {
			kind = SpecAsyncAPI
		}
		specVersion, version := documentHeader(s.Raw)
		sp.add(SpecificationRef{System: svc.System.ID, Service: svc.ID, Kind: kind, Source: SourceEcosystem, Path: s.Path,
			Version: version, SpecVersion: specVersion, MediaType: MediaType(kind, s.Path), Integrity: IntegrityUnchecked,
			Repository: b.in.Ecosystem.Repository, Commit: b.in.Ecosystem.Commit}, s.Raw)
	}
	slices.SortStableFunc(sp.refs, func(a, c SpecificationRef) int {
		return strings.Compare(a.System+"\x00"+a.Source+"\x00"+a.Path, c.System+"\x00"+c.Source+"\x00"+c.Path)
	})
	b.specs = sp
}

// bundleAssetKinds maps a single-document system-assets.yaml asset kind to its specification kind.
var bundleAssetKinds = map[string]string{landscape.AssetOpenAPI: SpecOpenAPI, landscape.AssetAsyncAPI: SpecAsyncAPI,
	landscape.AssetA2A: SpecA2AAgentCard}

func (b *builder) bundleSpecifications(sp *specs, bun *landscape.Bundle) {
	sums, hasSums := parseSums(bun.Raw[landscape.BundleSumsFile])
	sys := b.systemRef(bun.Application)
	ev := landscape.Evidence{Repository: bun.Repository, Commit: bun.Commit, Path: path.Join(bun.Path, landscape.BundleSumsFile)}
	stored := 0
	for _, e := range list(bun.Files[landscape.BundleAssetsFile]["assets"]) {
		entry := obj(e)
		files := assetFiles(entry)
		for _, kind := range SpecificationKinds {
			rel := path.Clean(files[kind])
			raw, read := bun.Raw[rel]
			if files[kind] == "" || !read {
				continue
			}
			ref := SpecificationRef{System: bun.Application, Service: serviceID(bun.Application, assetServiceKind[str(entry["kind"])]),
				Kind: kind, Source: SourceBundle, Path: path.Join(bun.Path, rel), Version: str(entry["version"]),
				SpecVersion: str(obj(entry["spec"])["version"]), MediaType: MediaType(kind, rel),
				SHA256: Digest(raw), Size: len(raw), Repository: bun.Repository, Commit: bun.Commit}
			ref.Integrity = integrity(sums, hasSums, rel, ref.SHA256)
			if !sp.add(ref, raw) {
				continue
			}
			stored++
			if ref.Integrity == IntegrityMismatch || ref.Integrity == IntegrityUnlisted {
				sp.findings = append(sp.findings, digestFinding(sys, ref, sums[rel], ev))
			}
		}
	}
	if stored > 0 && !hasSums {
		sp.findings = append(sp.findings, newFinding(SpecificationDigestMismatch, SeverityError, sys, &sys,
			bun.Application+" "+bun.Version+" publishes no "+landscape.BundleSumsFile+": its specification documents are unverified",
			[]landscape.Evidence{ev}))
	}
}

// assetFiles maps the specification kinds of one system-assets.yaml asset to their paths: the
// asset's `path`, or an MCP asset's `documents.serverCard` and `documents.primitives`.
func assetFiles(entry landscape.Doc) map[string]string {
	asset := str(entry["kind"])
	if asset == landscape.AssetMCP {
		docs := obj(entry["documents"])
		return map[string]string{SpecMCPServerCard: str(docs["serverCard"]), SpecMCPPrimitives: str(docs["primitives"])}
	}
	if k, ok := bundleAssetKinds[asset]; ok {
		return map[string]string{k: str(entry["path"])}
	}
	return nil
}

// add records a document once per source and path; it reports whether it was new.
func (sp *specs) add(ref SpecificationRef, raw []byte) bool {
	key := ref.Source + "|" + ref.Path
	if sp.seen[key] {
		return false
	}
	sp.seen[key] = true
	ref.SHA256, ref.Size = Digest(raw), len(raw)
	if _, ok := sp.docs[ref.SHA256]; !ok {
		sp.docs[ref.SHA256] = &SpecificationDocument{SHA256: ref.SHA256, Content: raw}
	}
	sp.refs = append(sp.refs, ref)
	return true
}

// documents lists the distinct documents ordered by digest.
func (sp *specs) documents() []SpecificationDocument {
	out := make([]SpecificationDocument, 0, len(sp.docs))
	for _, d := range sp.docs {
		out = append(out, *d)
	}
	slices.SortFunc(out, func(a, c SpecificationDocument) int { return strings.Compare(a.SHA256, c.SHA256) })
	return out
}

// linkMessageSpecs resolves every message's specification hint to the document the snapshot
// lists for its system, so a message page can link the contract it was read from. A hint no
// listed document matches (a system with no stored document of the kind) is kept as read.
func (b *builder) linkMessageSpecs() {
	for _, m := range b.messages {
		if m.Spec == nil {
			continue
		}
		if ref := b.specRefFor(m); ref != nil {
			m.Spec.Path, m.Spec.Source, m.Spec.Repository = ref.Path, ref.Source, ref.Repository
		}
	}
}

// specRefFor picks the listed document of the message's system and kind that best matches the
// message's hint: the exact path first, then a document of the same name, preferring the
// bundle's declared (and SHA256SUMS-verified) document over the ecosystem copy.
func (b *builder) specRefFor(m *Message) *SpecificationRef {
	var best *SpecificationRef
	bestScore := -1
	for i := range b.specs.refs {
		r := &b.specs.refs[i]
		if r.System != m.System.ID || r.Kind != m.Spec.Kind {
			continue
		}
		score := 0
		if m.Spec.Path != "" && r.Path == m.Spec.Path {
			score += 8
		}
		if m.Spec.Path != "" && path.Base(r.Path) == path.Base(m.Spec.Path) {
			score += 4
		}
		if r.Source == SourceBundle {
			score += 2
		}
		if r.Source == m.Spec.Source {
			score++
		}
		if score > bestScore {
			best, bestScore = r, score
		}
	}
	return best
}

func integrity(sums map[string]string, hasSums bool, rel, digest string) string {
	want, listed := sums[rel]
	switch {
	case !hasSums:
		return IntegrityUnchecked
	case !listed:
		return IntegrityUnlisted
	case want != digest:
		return IntegrityMismatch
	}
	return IntegrityVerified
}

func digestFinding(sys Ref, ref SpecificationRef, want string, ev landscape.Evidence) Finding {
	msg := ref.Path + " is not listed in " + landscape.BundleSumsFile + ": its bytes are unverified"
	ev.Note = "sha256 " + ref.SHA256
	if ref.Integrity == IntegrityMismatch {
		msg = ref.Path + " does not match its " + landscape.BundleSumsFile + " digest: the bundle was changed after it was sealed"
		ev.Note = "sha256 " + ref.SHA256 + ", " + landscape.BundleSumsFile + " " + want
	}
	return newFinding(SpecificationDigestMismatch, SeverityError, sys, &sys, msg, []landscape.Evidence{ev})
}
