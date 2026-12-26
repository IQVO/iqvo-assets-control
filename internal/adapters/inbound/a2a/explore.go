package a2a

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The architecture explorer skills (ADR 0015): explain_element, trace_connection, plan_integration and
// search_catalog, each L1 and each the use case of an MCP tool (get_briefing, find_path,
// get_integration_options, search). Their data is the REST read model itself, so a client renders an
// agent answer and a REST answer with one renderer.

type explainElementArgs struct {
	Target   string `json:"target"`
	Snapshot string `json:"snapshot"`
}

type traceConnectionArgs struct {
	From     string `json:"from"`
	To       string `json:"to"`
	MaxHops  int    `json:"maxHops"`
	Snapshot string `json:"snapshot"`
}

type planIntegrationArgs struct {
	Provider string `json:"provider"`
	Consumer string `json:"consumer"`
	Snapshot string `json:"snapshot"`
}

type searchCatalogArgs struct {
	Q        string `json:"q"`
	Type     string `json:"type"`
	Limit    int    `json:"limit"`
	Snapshot string `json:"snapshot"`
}

// Bounds of search_catalog.
const (
	defaultSearchLimit = 10
	maxSearchLimit     = 50
)

// searchTypes are the types search_catalog filters on (`message` is any message kind, `owner` a user or
// a team).
var searchTypes = []string{fleet.TypeDomain, fleet.TypeSubdomain, fleet.TypeSystem, fleet.TypeService, fleet.TypeContainer,
	fleet.TypeEvent, fleet.TypeCommand, fleet.TypeQuery, fleet.TypeMessage, fleet.TypeChannel, fleet.TypeFlow, fleet.TypeJourney,
	fleet.TypeOwner, fleet.TypeUser, fleet.TypeTeam}

// decodeArgs decodes a skill's arguments strictly.
func decodeArgs(raw json.RawMessage, dst any) *problem {
	if err := decodeStrict(raw, dst); err != nil {
		return problemInvalidArgument(fmt.Sprintf("arguments: %v", err))
	}
	return nil
}

// explainElement is the briefing skill: what an element is and how it fits.
func (d Deps) explainElement(ctx context.Context, rawArgs json.RawMessage) (skillDTO, *problem) {
	var args explainElementArgs
	if prob := decodeArgs(rawArgs, &args); prob != nil {
		return skillDTO{}, prob
	}
	if prob := require("target", args.Target); prob != nil {
		return skillDTO{}, prob
	}
	typ, id, ok := fleet.ParseTarget(strings.TrimSpace(args.Target))
	if !ok || !slices.Contains(fleet.ExploreTypes, typ) {
		return skillDTO{}, problemInvalidArgument("target must be <type>:<id> with type one of " + strings.Join(fleet.ExploreTypes, ", "))
	}
	v, err := d.Reads.Briefing(ctx, strings.TrimSpace(args.Snapshot), typ, id)
	if err != nil {
		return skillDTO{}, problemFromUseCase(ctx, err)
	}
	return skillDTO{Briefing: &v, summary: v.Summary}, nil
}

// traceConnection is the path skill: how two elements are connected through their systems.
func (d Deps) traceConnection(ctx context.Context, rawArgs json.RawMessage) (skillDTO, *problem) {
	var args traceConnectionArgs
	if prob := decodeArgs(rawArgs, &args); prob != nil {
		return skillDTO{}, prob
	}
	for _, a := range [][2]string{{"from", args.From}, {"to", args.To}} {
		if prob := require(a[0], a[1]); prob != nil {
			return skillDTO{}, prob
		}
	}
	v, err := d.Reads.Paths(ctx, strings.TrimSpace(args.Snapshot), strings.TrimSpace(args.From), strings.TrimSpace(args.To), args.MaxHops)
	if err != nil {
		return skillDTO{}, problemFromUseCase(ctx, err)
	}
	return skillDTO{Paths: &v, summary: v.Summary}, nil
}

// planIntegration is the integration skill: how to integrate with a provider system.
func (d Deps) planIntegration(ctx context.Context, rawArgs json.RawMessage) (skillDTO, *problem) {
	var args planIntegrationArgs
	if prob := decodeArgs(rawArgs, &args); prob != nil {
		return skillDTO{}, prob
	}
	if prob := require("provider", args.Provider); prob != nil {
		return skillDTO{}, prob
	}
	v, err := d.Reads.IntegrationOptions(ctx, strings.TrimSpace(args.Snapshot), args.Provider, args.Consumer)
	if err != nil {
		return skillDTO{}, problemFromUseCase(ctx, err)
	}
	return skillDTO{Integration: &v, summary: v.Summary}, nil
}

// searchCatalog is the search skill: the elements whose id or name contains q, best first.
func (d Deps) searchCatalog(ctx context.Context, rawArgs json.RawMessage) (skillDTO, *problem) {
	var args searchCatalogArgs
	if prob := decodeArgs(rawArgs, &args); prob != nil {
		return skillDTO{}, prob
	}
	if prob := require("q", args.Q); prob != nil {
		return skillDTO{}, prob
	}
	typ := strings.TrimSpace(args.Type)
	if typ != "" && !slices.Contains(searchTypes, typ) {
		return skillDTO{}, problemInvalidArgument("type must be one of " + strings.Join(searchTypes, ", "))
	}
	if args.Limit < 0 || args.Limit > maxSearchLimit {
		return skillDTO{}, problemInvalidArgument(fmt.Sprintf("limit must be between 1 and %d", maxSearchLimit))
	}
	q := strings.TrimSpace(args.Q)
	l, err := d.Reads.Search(ctx, strings.TrimSpace(args.Snapshot), q)
	if err != nil {
		return skillDTO{}, problemFromUseCase(ctx, err)
	}
	r, summary := toSearch(q, typ, cmp.Or(args.Limit, defaultSearchLimit), l)
	return skillDTO{Search: &r, summary: summary}, nil
}

// searchResult is the DTO of search_catalog: total counts the hits of the type among the best 50 matches.
type searchResult struct {
	Snapshot string      `json:"snapshot"`
	Query    string      `json:"query"`
	Type     string      `json:"type,omitempty"`
	Total    int         `json:"total"`
	Hits     []searchHit `json:"hits"`
}

type searchHit struct {
	Type     string `json:"type"`
	ID       string `json:"id"`
	Label    string `json:"label"`
	DomainID string `json:"domainId"`
	SystemID string `json:"systemId,omitempty"`
}

// matchesType tells whether a hit of type hitType is of the requested type.
func matchesType(want, hitType string) bool {
	switch want {
	case "":
		return true
	case fleet.TypeMessage:
		return hitType == fleet.TypeEvent || hitType == fleet.TypeCommand || hitType == fleet.TypeQuery
	case fleet.TypeOwner:
		return hitType == fleet.TypeUser || hitType == fleet.TypeTeam
	}
	return want == hitType
}

// toSearch filters the hits by type, keeps the first limit and summarises them.
func toSearch(q, typ string, limit int, l usecases.List[fleet.SearchHit]) (searchResult, string) {
	out := searchResult{Snapshot: l.Snapshot.ID, Query: q, Type: typ, Hits: []searchHit{}}
	for _, h := range l.Items {
		if !matchesType(typ, h.Type) {
			continue
		}
		out.Total++
		if len(out.Hits) < limit {
			out.Hits = append(out.Hits, searchHit{Type: h.Type, ID: h.ID, Label: h.Label, DomainID: h.DomainID, SystemID: h.SystemID})
		}
	}
	of := ""
	if typ != "" {
		of = " of type " + typ
	}
	if out.Total == 0 {
		return out, fmt.Sprintf("no element%s matches %q", of, q)
	}
	best := out.Hits[0]
	return out, fmt.Sprintf("%d element(s)%s match %q, best %s (%s:%s)", out.Total, of, q, best.Label, best.Type, best.ID)
}
