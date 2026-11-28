package usecases

import (
	"context"
	"sort"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// ApplicationFilter filters ListApplications.
type ApplicationFilter struct{ Domain, Kind, Q string }

// EventFilter filters ListEvents.
type EventFilter struct{ Domain, Producer, Consumer, Stream, Q string }

// RelationFilter filters ListRelations.
type RelationFilter struct{ From, To, Technology, Provenance string }

// FindingFilter filters ListFindings.
type FindingFilter struct{ Severity, Code, Application string }

func matchQ(q string, fields ...string) bool {
	if q == "" {
		return true
	}
	q = strings.ToLower(q)
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

func eq(want, got string) bool { return want == "" || want == got }

// ListDomains answers every domain with its counts.
func (s *Service) ListDomains(ctx context.Context, sel string) (List[DomainView], error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[DomainView]{}, err
	}
	items := make([]DomainView, 0, len(ix.l.Domains))
	for _, d := range ix.l.Domains {
		items = append(items, domainView(ix, d))
	}
	return List[DomainView]{Snapshot: refOf(snap), Items: items}, nil
}

func domainView(ix *indexed, d landscape.Domain) DomainView {
	v := DomainView{ID: d.ID, Name: d.Name, Summary: d.Summary, Description: d.Description, TypeOrg: d.TypeOrg}
	for i := range ix.l.Applications {
		if ix.l.Applications[i].DomainID == d.ID {
			v.ApplicationCount++
		}
	}
	for i := range ix.l.EventTypes {
		if ix.l.EventTypes[i].DomainID == d.ID {
			v.EventTypeCount++
		}
	}
	return v
}

// GetDomain answers one domain with its applications and boundary-crossing relations.
func (s *Service) GetDomain(ctx context.Context, sel, id string) (DomainDetail, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return DomainDetail{}, err
	}
	d, ok := ix.l.Domain(id)
	if !ok {
		return DomainDetail{}, &NotFoundError{Resource: "domain", ID: id}
	}
	out := DomainDetail{DomainView: domainView(ix, d), Applications: []ApplicationSummary{}}
	domainOf := map[string]string{}
	for i := range ix.l.Applications {
		a := &ix.l.Applications[i]
		domainOf[a.ID] = a.DomainID
		if a.DomainID == id {
			out.Applications = append(out.Applications, ix.summaries[a.ID])
		}
	}
	for _, r := range ix.l.Relations {
		from, to := domainOf[r.From], domainOf[r.To]
		switch {
		case from == to:
		case to == id:
			out.Inbound++
		case from == id:
			out.Outbound++
		}
	}
	return out, nil
}

// ListApplications answers the applications matching f.
func (s *Service) ListApplications(ctx context.Context, sel string, f ApplicationFilter) (List[ApplicationSummary], error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[ApplicationSummary]{}, err
	}
	items := []ApplicationSummary{}
	for i := range ix.l.Applications {
		a := &ix.l.Applications[i]
		if eq(f.Domain, a.DomainID) && eq(f.Kind, a.Kind) &&
			matchQ(f.Q, append([]string{a.ID, a.Name, a.Purpose, a.Description}, a.Tags...)...) {
			items = append(items, ix.summaries[a.ID])
		}
	}
	return List[ApplicationSummary]{Snapshot: refOf(snap), Items: items}, nil
}

// GetApplication answers one application with its assets, relations, events and findings.
func (s *Service) GetApplication(ctx context.Context, sel, id string) (ApplicationDetail, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return ApplicationDetail{}, err
	}
	a, ok := ix.l.Application(id)
	if !ok {
		return ApplicationDetail{}, &NotFoundError{Resource: "application", ID: id}
	}
	d := ApplicationDetail{ApplicationSummary: ix.summaries[id], Description: a.Description, Owners: a.Owners,
		Publishes: a.Publishes, Assets: a.Assets, Outbound: []landscape.Relation{}, Inbound: []landscape.Relation{},
		EventsPublished: []EventSummary{}, EventsConsumed: []EventSummary{}, Findings: []landscape.Finding{}}
	for _, r := range ix.l.Relations {
		switch {
		case r.From == id:
			d.Outbound = append(d.Outbound, r)
		case r.To == id:
			d.Inbound = append(d.Inbound, r)
		}
	}
	for i := range ix.l.EventTypes {
		if e := &ix.l.EventTypes[i]; e.ProducerID == id {
			d.EventsPublished = append(d.EventsPublished, eventSummary(e))
		}
	}
	for _, t := range ix.consumed[id] {
		if e, ok := ix.l.EventType(t); ok {
			d.EventsConsumed = append(d.EventsConsumed, eventSummary(&e))
		}
	}
	for _, f := range ix.l.Findings {
		if f.ApplicationID == id {
			d.Findings = append(d.Findings, f)
		}
	}
	return d, nil
}

// ListEvents answers the event types matching f.
func (s *Service) ListEvents(ctx context.Context, sel string, f EventFilter) (List[EventSummary], error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[EventSummary]{}, err
	}
	items := []EventSummary{}
	for i := range ix.l.EventTypes {
		e := &ix.l.EventTypes[i]
		if eq(f.Domain, e.DomainID) && eq(f.Producer, e.ProducerID) && eq(f.Stream, e.Stream) &&
			(f.Consumer == "" || contains(e.ConsumerIDs, f.Consumer)) && matchQ(f.Q, e.Type, e.Name, e.Summary) {
			items = append(items, eventSummary(e))
		}
	}
	return List[EventSummary]{Snapshot: refOf(snap), Items: items}, nil
}

// GetEvent answers one event type with its schema and subscriptions.
func (s *Service) GetEvent(ctx context.Context, sel, eventType string) (EventDetail, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return EventDetail{}, err
	}
	e, ok := ix.l.EventType(eventType)
	if !ok {
		return EventDetail{}, &NotFoundError{Resource: "event type", ID: eventType}
	}
	d := EventDetail{EventSummary: eventSummary(&e), Version: e.Version, Description: e.Description, Schema: e.Schema,
		Subscriptions: []landscape.Relation{}}
	for _, r := range ix.l.Relations {
		whole := len(r.Operation.EventTypes) == 0 && r.Operation.AssetID == e.ProducerID+"/"+landscape.AssetAsyncAPI
		if r.Kind == landscape.RelationSubscription && (contains(r.Operation.EventTypes, e.Type) || whole) {
			d.Subscriptions = append(d.Subscriptions, r)
		}
	}
	return d, nil
}

// ListRelations answers the relations matching f.
func (s *Service) ListRelations(ctx context.Context, sel string, f RelationFilter) (List[landscape.Relation], error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[landscape.Relation]{}, err
	}
	items := []landscape.Relation{}
	for _, r := range ix.l.Relations {
		if eq(f.From, r.From) && eq(f.To, r.To) && eq(f.Technology, r.Technology) && eq(f.Provenance, r.Provenance) {
			items = append(items, r)
		}
	}
	return List[landscape.Relation]{Snapshot: refOf(snap), Items: items}, nil
}

// ListFindings answers the findings matching f.
func (s *Service) ListFindings(ctx context.Context, sel string, f FindingFilter) (List[landscape.Finding], error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[landscape.Finding]{}, err
	}
	items := []landscape.Finding{}
	for _, x := range ix.l.Findings {
		if eq(f.Severity, x.Severity) && eq(f.Code, x.Code) && eq(f.Application, x.ApplicationID) {
			items = append(items, x)
		}
	}
	return List[landscape.Finding]{Snapshot: refOf(snap), Items: items}, nil
}

// maxSearchHits bounds a search answer.
const maxSearchHits = 50

// Search answers the domains, applications, event types and operations matching q.
func (s *Service) Search(ctx context.Context, sel, q string) (List[SearchHit], error) {
	if strings.TrimSpace(q) == "" {
		return List[SearchHit]{}, &InvalidParameterError{Name: "q", Reason: "is required"}
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[SearchHit]{}, err
	}
	var hits []SearchHit
	for _, d := range ix.l.Domains {
		if matchQ(q, d.ID, d.Name) {
			hits = append(hits, SearchHit{Type: "domain", ID: d.ID, Label: d.Name, DomainID: d.ID})
		}
	}
	for i := range ix.l.Applications {
		a := &ix.l.Applications[i]
		if matchQ(q, a.ID, a.Name) {
			hits = append(hits, SearchHit{Type: "application", ID: a.ID, Label: a.Name, DomainID: a.DomainID})
		}
	}
	for i := range ix.l.EventTypes {
		if e := &ix.l.EventTypes[i]; matchQ(q, e.Type, e.Name) {
			hits = append(hits, SearchHit{Type: "event", ID: e.Type, Label: e.Name, DomainID: e.DomainID})
		}
	}
	hits = append(hits, operationHits(ix, q)...)
	sort.SliceStable(hits, func(i, j int) bool { return exactFirst(hits[i], q) && !exactFirst(hits[j], q) })
	if len(hits) > maxSearchHits {
		hits = hits[:maxSearchHits]
	}
	return List[SearchHit]{Snapshot: refOf(snap), Items: nonNil(hits)}, nil
}

func operationHits(ix *indexed, q string) []SearchHit {
	var hits []SearchHit
	for i := range ix.l.Applications {
		a := &ix.l.Applications[i]
		for _, as := range a.Assets {
			for _, op := range as.Operations {
				if matchQ(q, op.ID, op.Path) {
					label := op.ID
					if op.Method != "" {
						label += " (" + op.Method + " " + op.Path + ")"
					}
					hits = append(hits, SearchHit{Type: "operation", ID: as.ID + "#" + op.ID, Label: label, DomainID: a.DomainID})
				}
			}
		}
	}
	return hits
}

func exactFirst(h SearchHit, q string) bool {
	return strings.EqualFold(h.ID, q) || strings.EqualFold(h.Label, q)
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}
