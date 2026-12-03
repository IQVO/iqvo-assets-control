package fleet

import (
	"path"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// ADR 0010: the registry is the estate's agent registry. Every MCP tool and every A2A skill a
// release bundle declares is one first-class record, an agent surface, with the authority level
// the bundle declares for it (never inferred).

// TypeAgentSurface is the resource type of an agent surface.
const TypeAgentSurface = "agent-surface"

// Agent surface kinds.
const (
	SurfaceMCPTool  = "mcp-tool"
	SurfaceA2ASkill = "a2a-skill"
)

// Authority levels of the fleet rule (agent-authority.md), and the level of a surface that
// declares none (or one this registry does not know).
const (
	AuthorityL1      = "L1"
	AuthorityL2      = "L2"
	AuthorityL3      = "L3"
	AuthorityL4      = "L4"
	AuthorityUnknown = "unknown"
)

// authorityMetaKey is the MCP tool _meta key (and the A2A skill metadata key) carrying the level;
// authorityTagPrefix is the A2A skill tag form (`authority:L1`).
const (
	authorityMetaKey   = "com.warehouse/authority"
	authorityTagPrefix = "authority:"
)

// AuthorityLevels lists every authority a surface can have, least to most powerful, unknown last.
var AuthorityLevels = []string{AuthorityL1, AuthorityL2, AuthorityL3, AuthorityL4, AuthorityUnknown}

// SurfaceKinds lists every agent surface kind.
var SurfaceKinds = []string{SurfaceMCPTool, SurfaceA2ASkill}

// AuthorityRank orders the levels (L1 lowest); unknown has no rank (-1).
func AuthorityRank(level string) int {
	switch level {
	case AuthorityL1:
		return 1
	case AuthorityL2:
		return 2
	case AuthorityL3:
		return 3
	case AuthorityL4:
		return 4
	}
	return -1
}

// AgentSurface is one MCP tool or A2A skill of a system's release, as the bundle declares it.
type AgentSurface struct {
	// ID is `<system>:<kind>:<name>`.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is mcp-tool or a2a-skill.
	Kind        string `json:"kind"`
	Description string `json:"description,omitempty"`
	// Authority is L1..L4 as declared, or unknown.
	Authority string `json:"authority"`
	// Release is the version of the bundle the record was read from.
	Release string `json:"release"`
	// Endpoint is the address the bundle's card declares for the surface (the MCP server card's
	// first remote, the agent card's first supported interface), verbatim; empty when none.
	Endpoint string `json:"endpoint,omitempty"`
	// Tags are an A2A skill's tags (none for a tool).
	Tags []string `json:"tags"`
	// System is the system (bounded context), Service its one service (same id), Interface the id
	// of the interface that carries the surface (<system>-mcp, <system>-a2a).
	System    Ref                  `json:"system"`
	Service   Ref                  `json:"service"`
	Interface string               `json:"interface,omitempty"`
	Domain    Ref                  `json:"domain"`
	Evidence  []landscape.Evidence `json:"evidence"`
}

// Ref points at the surface.
func (s *AgentSurface) Ref() Ref { return Ref{Type: TypeAgentSurface, ID: s.ID, Name: s.Name} }

// SurfaceID is the id of a system's surface of a kind.
func SurfaceID(system, kind, name string) string { return system + ":" + kind + ":" + name }

// buildAgentSurfaces reads the MCP tools and A2A skills of the bundle each service's system was
// built from. A system without a bundle (catalog level) has none: nothing is read from a live agent.
func (b *builder) buildAgentSurfaces(m *Model) {
	m.AgentSurfaces = []AgentSurface{}
	seen := map[string]bool{}
	facts := newAgentFacts()
	for i := range m.Services { // ordered by id: the records come out sorted by system
		svc := &m.Services[i]
		bun := b.bundleOf(svc.System.ID)
		if bun == nil {
			continue
		}
		rd := surfaceReader{svc: svc, bun: bun, seen: seen, out: &m.AgentSurfaces, facts: facts}
		for i, e := range list(bun.Files[landscape.BundleAssetsFile]["assets"]) {
			entry := obj(e)
			switch str(entry["kind"]) {
			case landscape.AssetMCP:
				docs := obj(entry["documents"])
				facts.noteAsset(svc, bun, i, entry, false)
				rd.mcp(str(docs["primitives"]), str(docs["serverCard"]))
			case landscape.AssetA2A:
				facts.noteAsset(svc, bun, i, entry, true)
				rd.a2a(str(entry["path"]))
			}
		}
	}
	sortBy(m.AgentSurfaces, func(s AgentSurface) string { return s.ID })
	m.Findings = sortFindings(dedupe(append(m.Findings, b.agentFindings(m, facts)...)))
}

type surfaceReader struct {
	svc  *Service
	bun  *landscape.Bundle
	seen map[string]bool
	out  *[]AgentSurface
	// facts record where each surface was read from and the signals the AC-F2 rules judge.
	facts *agentFacts
}

// doc is a document of the bundle by its path relative to the version folder.
func (r surfaceReader) doc(rel string) (landscape.Doc, string) {
	if rel == "" {
		return nil, ""
	}
	rel = path.Clean(rel)
	return r.bun.Files[rel], path.Join(r.bun.Path, rel)
}

func (r surfaceReader) iface(kind string) string {
	for _, i := range r.svc.Interfaces {
		if i.Kind == kind {
			return i.ID
		}
	}
	return ""
}

func (r surfaceReader) add(kind, name, authority, endpoint string, primitive landscape.Doc, tags []string, evidencePath string, fact surfaceFact) {
	id := SurfaceID(r.svc.System.ID, kind, name)
	if name == "" || r.seen[id] {
		return
	}
	r.seen[id] = true
	fact.evidence = landscape.Evidence{Repository: r.bun.Repository, Commit: r.bun.Commit, Path: evidencePath}
	r.facts.surface[id] = fact
	ifaceKind := InterfaceMCP
	if kind == SurfaceA2ASkill {
		ifaceKind = InterfaceA2A
	}
	if tags == nil {
		tags = []string{}
	}
	*r.out = append(*r.out, AgentSurface{ID: id, Name: name, Kind: kind, Description: str(primitive["description"]),
		Authority: authority, Release: r.bun.Version, Endpoint: endpoint, Tags: tags, System: r.svc.System,
		Service:   Ref{Type: TypeService, ID: r.svc.ID, Version: r.svc.Version, Name: r.svc.Name},
		Interface: r.iface(ifaceKind), Domain: r.svc.Domain,
		Evidence: []landscape.Evidence{{Repository: r.bun.Repository, Commit: r.bun.Commit, Path: evidencePath}}})
}

// mcp reads the tools of a primitives manifest (warehouse/mcp-primitives/v1) and the first remote
// of the server card.
func (r surfaceReader) mcp(primitives, serverCard string) {
	doc, evidence := r.doc(primitives)
	card, _ := r.doc(serverCard)
	endpoint := ""
	if remotes := list(card["remotes"]); len(remotes) > 0 {
		endpoint = str(obj(remotes[0])["url"])
	}
	for i, t := range list(doc["tools"]) {
		tool := obj(t)
		r.add(SurfaceMCPTool, str(tool["name"]), normalizeAuthority(str(obj(tool["_meta"])[authorityMetaKey])), endpoint, tool, nil, evidence,
			toolFact(tool, i))
	}
}

// a2a reads the skills of an agent card; the level is the skill's metadata key, else its
// `authority:Lx` tag.
func (r surfaceReader) a2a(card string) {
	doc, evidence := r.doc(card)
	endpoint := str(doc["url"])
	if ifaces := list(doc["supportedInterfaces"]); len(ifaces) > 0 {
		endpoint = str(obj(ifaces[0])["url"])
	}
	r.facts.noteCard(r.svc.System.ID, r.bun.Version, landscape.Evidence{Repository: r.bun.Repository, Commit: r.bun.Commit, Path: evidence}, list(doc["skills"]))
	for i, s := range list(doc["skills"]) {
		skill := obj(s)
		tags := strs(skill["tags"])
		level := normalizeAuthority(str(obj(skill["metadata"])[authorityMetaKey]))
		for _, tag := range tags {
			if v, ok := strings.CutPrefix(tag, authorityTagPrefix); ok && level == AuthorityUnknown {
				level = normalizeAuthority(v)
			}
		}
		r.add(SurfaceA2ASkill, str(skill["id"]), level, endpoint, skill, tags, evidence, skillFact(skill, tags, i))
	}
}

// normalizeAuthority maps a declared level to L1..L4, anything else (absent, malformed) to unknown.
func normalizeAuthority(v string) string {
	v = strings.ToUpper(strings.TrimSpace(v))
	if AuthorityRank(v) > 0 {
		return v
	}
	return AuthorityUnknown
}
