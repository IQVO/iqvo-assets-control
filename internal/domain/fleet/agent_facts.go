package fleet

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// ADR 0011: what the AC-F2 rules judge besides the AgentSurface record. The reader notes it while it
// reads the descriptors, so a finding can point at the exact field (a JSON pointer) it is about.

// mcpToolMetaKey is the A2A skill metadata key naming the MCP tool(s) the skill wraps; the tag form
// is mcpToolTagPrefix + name.
const (
	mcpToolMetaKey    = "com.warehouse/mcpTool"
	mcpToolTagPrefix  = "mcpTool:"
	writeTag, readTag = "write", "read"
)

// surfaceFact is what one tool or skill declares, with where it declared it.
type surfaceFact struct {
	evidence landscape.Evidence
	// pointer is the object of the tool or skill (/tools/1, /skills/0).
	pointer string
	// authorityField is where the level is (or would be) declared.
	authorityField string
	// readOnly and destructive are an MCP tool's annotation hints, nil when absent.
	readOnly, destructive *bool
	// tagWrite and tagRead are an A2A skill's `write` and `read` tags.
	tagWrite, tagRead bool
	// mcpTools are the MCP tools a skill declares it wraps, declaredAt the field that says so.
	mcpTools   []string
	declaredAt string
}

// cardFact is the agent card of a system: the descriptor and how many skills it lists.
type cardFact struct {
	evidence landscape.Evidence
	release  string
	skills   int
}

// assetFact is the bundle's declaration of an mcp or a2a asset (its place in system-assets.yaml).
type assetFact struct {
	evidence landscape.Evidence
	release  string
	id       string
}

// agentFacts are the facts of every surface, card and asset read for the model.
type agentFacts struct {
	surface map[string]surfaceFact
	cards   map[string]cardFact
	mcp     map[string]assetFact
	a2a     map[string]assetFact
}

func newAgentFacts() *agentFacts {
	return &agentFacts{surface: map[string]surfaceFact{}, cards: map[string]cardFact{}, mcp: map[string]assetFact{}, a2a: map[string]assetFact{}}
}

// noteAsset records the mcp or a2a asset i of the system's system-assets.yaml.
func (f *agentFacts) noteAsset(svc *Service, bun *landscape.Bundle, i int, entry landscape.Doc, a2a bool) {
	fact := assetFact{id: str(entry["id"]), release: bun.Version, evidence: landscape.Evidence{Repository: bun.Repository, Commit: bun.Commit,
		Path: path.Join(bun.Path, landscape.BundleAssetsFile), Field: "/assets/" + strconv.Itoa(i)}}
	into := f.mcp
	if a2a {
		into = f.a2a
	}
	if _, seen := into[svc.System.ID]; !seen {
		into[svc.System.ID] = fact
	}
}

// noteCard records the skills a system's agent card lists (distinct, named).
func (f *agentFacts) noteCard(system, release string, ev landscape.Evidence, skills []any) {
	var names []string
	for _, s := range skills {
		if id := str(obj(s)["id"]); id != "" && !slices.Contains(names, id) {
			names = append(names, id)
		}
	}
	if _, seen := f.cards[system]; !seen {
		f.cards[system] = cardFact{evidence: ev, release: release, skills: len(names)}
	}
}

// ptr escapes one reference token of a JSON pointer (RFC 6901).
func ptr(token string) string {
	return strings.ReplaceAll(strings.ReplaceAll(token, "~", "~0"), "/", "~1")
}

// hint reads an MCP annotation hint: nil unless the descriptor holds a boolean.
func hint(annotations landscape.Doc, key string) *bool {
	if b, ok := annotations[key].(bool); ok {
		return &b
	}
	return nil
}

// toolFact reads the signals of tool i of a primitives manifest.
func toolFact(tool landscape.Doc, i int) surfaceFact {
	base := "/tools/" + strconv.Itoa(i)
	ann := obj(tool["annotations"])
	return surfaceFact{pointer: base, authorityField: base + "/_meta/" + ptr(authorityMetaKey),
		readOnly: hint(ann, "readOnlyHint"), destructive: hint(ann, "destructiveHint")}
}

// skillFact reads the signals of skill i of an agent card. The level field is the metadata key when
// the skill declares one there, else its tags; the wrapped MCP tools are the metadata key or the
// `mcpTool:<name>` tags.
func skillFact(skill landscape.Doc, tags []string, i int) surfaceFact {
	base := "/skills/" + strconv.Itoa(i)
	meta := obj(skill["metadata"])
	f := surfaceFact{pointer: base, authorityField: base + "/tags", declaredAt: base + "/tags",
		tagWrite: slices.Contains(tags, writeTag), tagRead: slices.Contains(tags, readTag)}
	if str(meta[authorityMetaKey]) != "" {
		f.authorityField = base + "/metadata/" + ptr(authorityMetaKey)
	}
	f.mcpTools = metaTools(meta[mcpToolMetaKey])
	if len(f.mcpTools) > 0 {
		f.declaredAt = base + "/metadata/" + ptr(mcpToolMetaKey)
	}
	for _, tag := range tags {
		if v, ok := strings.CutPrefix(tag, mcpToolTagPrefix); ok && strings.TrimSpace(v) != "" {
			f.mcpTools = append(f.mcpTools, strings.TrimSpace(v))
		}
	}
	return f
}

// metaTools reads a metadata value that is one tool name or a list of them.
func metaTools(v any) []string {
	if s := str(v); s != "" && list(v) == nil {
		return []string{s}
	}
	return strs(v)
}
