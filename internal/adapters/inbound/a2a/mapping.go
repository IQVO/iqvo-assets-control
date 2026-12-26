package a2a

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/errdesc"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// problemBaseURI is the namespace of this service's RFC 9457 "type" URIs. It is the SAME namespace the
// REST adapter uses, so a delegating agent sees the identical type for the identical rejection whichever
// protocol it came through.
const problemBaseURI = "https://errors.iqvo-assets-control.iqvo.dev/"

// problem is the RFC 9457-shaped rejection an agent client receives instead of a result: rejections and
// request-shape failures are business answers, not transport errors, so they travel in the envelope.
type problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Status int    `json:"status"`
}

// summary renders the one-line form used for the reply's text part.
func (p *problem) summary() string {
	return fmt.Sprintf("%s (%d): %s", p.Title, p.Status, p.Detail)
}

func newProblem(status int, slug, title, detail string) *problem {
	return &problem{Type: problemBaseURI + slug, Title: title, Detail: detail, Status: status}
}

func problemMalformedRequest(detail string) *problem {
	return newProblem(http.StatusBadRequest, "malformed-skill-request", "Malformed skill request", detail)
}

func problemUnknownSkill(skill string) *problem {
	return newProblem(http.StatusBadRequest, "unknown-skill", "Unknown skill",
		fmt.Sprintf("skill %q is not offered by this agent; the Agent Card lists the supported skills", skill))
}

func problemInvalidArgument(detail string) *problem {
	return newProblem(http.StatusBadRequest, "invalid-argument", "Invalid skill argument", detail)
}

// argumentNames maps the snake_case parameter names the use cases report to this surface's camelCase
// ones, so an answer never teaches a name this surface would refuse.
var argumentNames = map[string]string{"max_authority": "maxAuthority"}

// problemFromUseCase maps a use-case error to a problem answer with the SAME classification as the REST
// adapter (400 invalid-parameter, 404 <resource>-not-found, 404 snapshot-not-found, 409
// snapshot-not-completed), so a delegating agent sees the outcome a REST caller would. Anything
// unrecognised is an internal failure, still answered as a problem (500, infrastructure text withheld).
func problemFromUseCase(ctx context.Context, err error) *problem {
	var nf *usecases.NotFoundError
	var ip *usecases.InvalidParameterError
	switch {
	case errors.Is(err, usecases.ErrSnapshotNotFound):
		return newProblem(http.StatusNotFound, "snapshot-not-found", "Snapshot not found",
			"no completed snapshot matches the request; omit snapshot to read the latest")
	case errors.Is(err, usecases.ErrSnapshotNotCompleted):
		return newProblem(http.StatusConflict, "snapshot-not-completed", "The snapshot is not completed", err.Error())
	case errors.As(err, &nf):
		return newProblem(http.StatusNotFound, strings.ReplaceAll(nf.Resource, " ", "-")+"-not-found", "Resource not found", err.Error())
	case errors.As(err, &ip):
		name := ip.Name
		if camel, ok := argumentNames[name]; ok {
			name = camel
		}
		return newProblem(http.StatusBadRequest, "invalid-parameter", "Parameter is invalid", name+": "+ip.Reason)
	}
	slog.ErrorContext(ctx, "a2a skill failed with an unexpected error", "error", logReplacer.Replace(errdesc.Safe(err)))
	return newProblem(http.StatusInternalServerError, "internal-error", "An unexpected internal error occurred",
		"the skill failed; see server logs")
}

// envelope is the structured payload of every skill answer: exactly one of Data (a skill DTO) or Problem
// (why there is no result), plus the skill id the answer belongs to.
type envelope struct {
	Skill   string   `json:"skill"`
	Data    skillDTO `json:"data,omitempty"`
	Problem *problem `json:"problem,omitempty"`
}

// skillDTO is the union of the skill result DTOs: each skill fills its own field and summary.
type skillDTO struct {
	Capability *capability `json:"capability,omitempty"`
	Impact     *impact     `json:"impact,omitempty"`
	// the explorer skills (ADR 0015) answer the REST read model of their read.
	Briefing    *usecases.BriefingView    `json:"briefing,omitempty"`
	Paths       *usecases.PathsView       `json:"paths,omitempty"`
	Integration *usecases.IntegrationView `json:"integration,omitempty"`
	Search      *searchResult             `json:"search,omitempty"`
	summary     string
}

// Summary is the human-readable one-liner for the reply's text part.
func (s skillDTO) Summary() string { return s.summary }

// capability is the DTO of find_capability: the matches, best first. Domain types never cross the boundary.
type capability struct {
	Snapshot string  `json:"snapshot"`
	Query    string  `json:"query"`
	Total    int     `json:"total"`
	Matches  []match `json:"matches"`
}

type match struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Authority   string `json:"authority"`
	System      string `json:"system"`
	Release     string `json:"release"`
	Endpoint    string `json:"endpoint,omitempty"`
	Description string `json:"description,omitempty"`
}

// toCapability maps the matches of a question to the DTO and its one-line summary.
func toCapability(q string, m usecases.CapabilityMatches) (capability, string) {
	out := capability{Snapshot: m.Snapshot.ID, Query: q, Total: m.Total, Matches: make([]match, 0, len(m.Items))}
	for i := range m.Items {
		s := &m.Items[i]
		out.Matches = append(out.Matches, match{ID: s.ID, Name: s.Name, Kind: s.Kind, Authority: s.Authority, System: s.System.ID,
			Release: s.Release, Endpoint: s.Endpoint, Description: s.Description})
	}
	if len(out.Matches) == 0 {
		return out, fmt.Sprintf("no agent surface matches %q", q)
	}
	best := out.Matches[0]
	endpoint := best.Endpoint
	if endpoint == "" {
		endpoint = "no declared endpoint"
	}
	return out, fmt.Sprintf("%d match(es) for %q, best %s (%s) at %s", m.Total, q, best.ID, best.Authority, endpoint)
}

// impact is the DTO of assess_change_impact: the dependents of the target with distance and proof.
type impact struct {
	Snapshot string     `json:"snapshot"`
	Target   string     `json:"target"`
	Depth    int        `json:"depth"`
	Affected []affected `json:"affected"`
}

type affected struct {
	Type         string   `json:"type"`
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Distance     int      `json:"distance"`
	Technologies []string `json:"technologies"`
	Path         []string `json:"path"`
}

// defaultImpactDepth is the depth the use case follows when asked for none.
const defaultImpactDepth = 3

// toImpact maps an impact analysis to the DTO and its one-line summary.
func toImpact(target string, depth int, v usecases.ImpactView) (impact, string) {
	if depth < 1 {
		depth = defaultImpactDepth
	}
	out := impact{Snapshot: v.Snapshot.ID, Target: target, Depth: depth, Affected: make([]affected, 0, len(v.Affected))}
	direct := 0
	for _, a := range v.Affected {
		path := make([]string, 0, len(a.Path))
		for _, p := range a.Path {
			path = append(path, p.Key())
		}
		out.Affected = append(out.Affected, affected{Type: a.Resource.Type, ID: a.Resource.ID, Name: a.Resource.Name, Distance: a.Distance,
			Technologies: nonNilStrings(a.Technologies), Path: path})
		if a.Distance == 1 {
			direct++
		}
	}
	return out, fmt.Sprintf("%s: %d system(s) depend on it, %d directly", target, len(out.Affected), direct)
}

// nonNilStrings returns s, or an empty (non-nil) slice, so a list field always serializes as [].
func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
