package usecases

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The agent surfaces of the registry (ADR 0010): every MCP tool and A2A skill of the release
// bundles, with the authority level each declares. REST, MCP and A2A read them through these.

// CollectionAgentSurfaces is the REST collection of the agent surfaces.
const CollectionAgentSurfaces = "agent-surfaces"

const (
	// DefaultCapabilityLimit is how many matches FindCapability answers when asked for no limit.
	DefaultCapabilityLimit = 20
	// MaxCapabilityLimit is the most matches FindCapability answers.
	MaxCapabilityLimit = 100
)

// SurfaceFilter filters ListAgentSurfaces. System is the bounded context (the system id).
type SurfaceFilter struct{ System, Domain, Kind, Authority, Q string }

func (f SurfaceFilter) valid() error {
	if err := oneOf("kind", f.Kind, fleet.SurfaceKinds...); err != nil {
		return err
	}
	return oneOf("authority", f.Authority, fleet.AuthorityLevels...)
}

// ListAgentSurfaces answers the agent surfaces that match f, in id order.
func (s *Reader) ListAgentSurfaces(ctx context.Context, sel string, f SurfaceFilter) (List[fleet.AgentSurface], error) {
	if err := f.valid(); err != nil {
		return List[fleet.AgentSurface]{}, err
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.AgentSurface]{}, err
	}
	items := filter(ix.M.AgentSurfaces, func(a *fleet.AgentSurface) bool {
		return eq(f.System, a.System.ID) && eq(f.Domain, a.Domain.ID) && eq(f.Kind, a.Kind) && eq(f.Authority, a.Authority) &&
			matchQ(f.Q, a.ID, a.Name, a.Description)
	})
	return List[fleet.AgentSurface]{Snapshot: refOf(snap), Items: items}, nil
}

// GetAgentSurface answers one agent surface.
func (s *Reader) GetAgentSurface(ctx context.Context, sel, id string) (fleet.AgentSurface, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.AgentSurface{}, err
	}
	if a, ok := ix.AgentSurface(id); ok {
		return *a, nil
	}
	return fleet.AgentSurface{}, notFound("agent-surface", id)
}

// CapabilityQuery asks which agent surface can do something: free text, optionally one kind and
// the most powerful authority the caller accepts. Limit 0 is DefaultCapabilityLimit.
type CapabilityQuery struct {
	Q            string
	Kind         string
	MaxAuthority string
	Limit        int
}

// CapabilityMatches are the surfaces that matched, best first, and how many matched in all.
type CapabilityMatches struct {
	Snapshot SnapshotRef          `json:"snapshot"`
	Total    int                  `json:"total"`
	Items    []fleet.AgentSurface `json:"items"`
}

// stopwords are the words of a question that say nothing about the capability asked for.
var stopwords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an the to of for and or in on at by with from is are be can could do does i me my we our you your
		which who what how where when that this it its please find need want agent agents tool tools skill skills`) {
		stopwords[w] = true
	}
}

// words lowercases text and splits it on everything that is not a letter or a digit, so
// `book_or_reschedule-appointment` and `Book, or reschedule` are the same words.
func words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// keywords are the distinct words of a question without its filler (the filler itself when that
// is all there is, so a question of one stopword still searches).
func keywords(q string) []string {
	var all, kept []string
	for _, w := range words(q) {
		if slices.Contains(all, w) {
			continue
		}
		all = append(all, w)
		if !stopwords[w] {
			kept = append(kept, w)
		}
	}
	if len(kept) > 0 {
		return kept
	}
	return all
}

// Score weights: where a keyword is found says how well the surface answers it.
const (
	scoreNameWord   = 10 // the name has the word
	scoreNamePart   = 5  // the name has it inside a word
	scoreSystemWord = 4  // the system (bounded context) id has the word
	scoreSystemPart = 2
	scoreTagWord    = 3
	scoreDescWord   = 2 // the description has the word
	scoreDescPart   = 1
)

// scoreOf sums, over the keywords, the best place each is found: the name, the system id, the
// tags, the description.
func scoreOf(a *fleet.AgentSurface, keys []string) int {
	name, system, tags, desc := words(a.Name), words(a.System.ID), words(strings.Join(a.Tags, " ")), words(a.Description)
	total := 0
	for _, k := range keys {
		total += positional(k, name, a.Name, scoreNameWord, scoreNamePart) +
			positional(k, system, a.System.ID, scoreSystemWord, scoreSystemPart) +
			positional(k, tags, "", scoreTagWord, 0) +
			positional(k, desc, a.Description, scoreDescWord, scoreDescPart)
	}
	return total
}

// positional is whole when the word is one of the field's words, else part when it is inside the
// raw field text, else 0.
func positional(key string, fieldWords []string, raw string, whole, part int) int {
	switch {
	case slices.Contains(fieldWords, key):
		return whole
	case part > 0 && strings.Contains(strings.ToLower(raw), key):
		return part
	}
	return 0
}

// FindCapability answers the agent surfaces that can do what the question says, best first: the
// score above, then the id, so the same question always gets the same answer. With MaxAuthority
// only surfaces that declare a level up to it are answered (one that declares none is unknown, and
// unknown vouches for nothing).
func (s *Reader) FindCapability(ctx context.Context, sel string, q CapabilityQuery) (CapabilityMatches, error) {
	keys := keywords(q.Q)
	switch {
	case len(keys) == 0:
		return CapabilityMatches{}, &InvalidParameterError{Name: "q", Reason: "must hold at least one word to search for"}
	case q.Limit < 0 || q.Limit > MaxCapabilityLimit:
		return CapabilityMatches{}, &InvalidParameterError{Name: "limit", Reason: "must be between 1 and 100"}
	}
	if err := oneOf("kind", q.Kind, fleet.SurfaceKinds...); err != nil {
		return CapabilityMatches{}, err
	}
	if err := oneOf("max_authority", q.MaxAuthority, fleet.AuthorityL1, fleet.AuthorityL2, fleet.AuthorityL3, fleet.AuthorityL4); err != nil {
		return CapabilityMatches{}, err
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return CapabilityMatches{}, err
	}
	type hit struct {
		a     *fleet.AgentSurface
		score int
	}
	var hits []hit
	ceiling := fleet.AuthorityRank(q.MaxAuthority)
	for i := range ix.M.AgentSurfaces {
		a := &ix.M.AgentSurfaces[i]
		if !eq(q.Kind, a.Kind) || (ceiling > 0 && (fleet.AuthorityRank(a.Authority) < 1 || fleet.AuthorityRank(a.Authority) > ceiling)) {
			continue
		}
		if score := scoreOf(a, keys); score > 0 {
			hits = append(hits, hit{a, score})
		}
	}
	slices.SortFunc(hits, func(x, y hit) int { return cmp.Or(cmp.Compare(y.score, x.score), strings.Compare(x.a.ID, y.a.ID)) })
	limit := cmp.Or(q.Limit, DefaultCapabilityLimit)
	out := CapabilityMatches{Snapshot: refOf(snap), Total: len(hits), Items: []fleet.AgentSurface{}}
	for _, h := range hits[:min(limit, len(hits))] {
		out.Items = append(out.Items, *h.a)
	}
	return out, nil
}
