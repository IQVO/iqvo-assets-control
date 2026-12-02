package usecases_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// ADR 0010: the agent surfaces of the registry, read through the SAME use cases by REST, MCP and A2A.

func surf(system, domain, kind, name, authority, description string, tags ...string) fleet.AgentSurface {
	if tags == nil {
		tags = []string{}
	}
	return fleet.AgentSurface{ID: fleet.SurfaceID(system, kind, name), Name: name, Kind: kind, Description: description, Authority: authority,
		Release: "1.0.0", Endpoint: "http://" + system + "/", Tags: tags,
		System: fleet.Ref{Type: fleet.TypeSystem, ID: system, Name: system}, Service: fleet.Ref{Type: fleet.TypeService, ID: system, Name: system},
		Domain: fleet.Ref{Type: fleet.TypeDomain, ID: domain, Name: domain}, Evidence: nil}
}

// surfaceModel is a registry of two agents: dock-scheduling (reads and one L3 write over MCP and
// A2A) and yard-management (a read, a write, and a tool that declares nothing).
func surfaceModel() *fleet.Model {
	m := &fleet.Model{AgentSurfaces: []fleet.AgentSurface{
		surf("dock-scheduling", "wms", fleet.SurfaceA2ASkill, "appointment_options", "L1", "Offer free dock appointment slots for a carrier.", "read", "authority:L1"),
		surf("dock-scheduling", "wms", fleet.SurfaceA2ASkill, "book_or_reschedule_appointment", "L3", "Book or reschedule a dock appointment.", "write"),
		surf("dock-scheduling", "wms", fleet.SurfaceMCPTool, "book_appointment", "L3", "Book a dock appointment for a carrier."),
		surf("dock-scheduling", "wms", fleet.SurfaceMCPTool, "list_appointments", "L1", "List dock appointments of a day."),
		surf("dock-scheduling", "wms", fleet.SurfaceMCPTool, "reschedule_appointment", "L3", "Move a booked dock appointment to another slot."),
		surf("yard-management", "wes", fleet.SurfaceMCPTool, "get_yard_status", "L1", "Read the yard: trailers, doors, moves."),
		surf("yard-management", "wes", fleet.SurfaceMCPTool, "request_move", "L3", "Request a trailer move in the yard."),
		surf("yard-management", "wes", fleet.SurfaceMCPTool, "mystery", "unknown", ""),
	}}
	slices.SortFunc(m.AgentSurfaces, func(a, b fleet.AgentSurface) int { return strings.Compare(a.ID, b.ID) }) // the model is in id order
	return m
}

func surfaceReader(t *testing.T) *usecases.Reader { return readerOf(t, surfaceModel()) }

// readerOf is a Reader over a store holding one completed snapshot of m.
func readerOf(t *testing.T, m *fleet.Model) *usecases.Reader {
	t.Helper()
	store := memory.NewStore()
	sn, err := snapshot.Request("snap-1", t0, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := sn.Start(t0); err != nil {
		t.Fatal(err)
	}
	if err := sn.Complete(t0, []snapshot.Source{{Kind: snapshot.SourceEcosystem, Repository: "IQVO/ecosystem", Ref: "develop", Commit: "c"}}, snapshot.Stats{}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveCompleted(context.Background(), sn, m); err != nil {
		t.Fatal(err)
	}
	r, err := usecases.NewReader(store, store)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func surfaceIDs(items []fleet.AgentSurface) []string {
	return idsOf(items, func(s fleet.AgentSurface) string { return s.ID })
}

func TestListAgentSurfacesFilters(t *testing.T) {
	r := surfaceReader(t)
	all := surfaceIDs(surfaceModel().AgentSurfaces)
	cases := []struct {
		name string
		f    usecases.SurfaceFilter
		want []string
	}{
		{"all", usecases.SurfaceFilter{}, all},
		{"system", usecases.SurfaceFilter{System: "yard-management"}, []string{"yard-management:mcp-tool:get_yard_status", "yard-management:mcp-tool:mystery", "yard-management:mcp-tool:request_move"}},
		{"domain", usecases.SurfaceFilter{Domain: "wes"}, []string{"yard-management:mcp-tool:get_yard_status", "yard-management:mcp-tool:mystery", "yard-management:mcp-tool:request_move"}},
		{"kind", usecases.SurfaceFilter{Kind: "a2a-skill"}, []string{"dock-scheduling:a2a-skill:appointment_options", "dock-scheduling:a2a-skill:book_or_reschedule_appointment"}},
		{"authority", usecases.SurfaceFilter{Authority: "L3"}, []string{"dock-scheduling:a2a-skill:book_or_reschedule_appointment", "dock-scheduling:mcp-tool:book_appointment", "dock-scheduling:mcp-tool:reschedule_appointment", "yard-management:mcp-tool:request_move"}},
		{"unknown authority", usecases.SurfaceFilter{Authority: "unknown"}, []string{"yard-management:mcp-tool:mystery"}},
		{"q in the description", usecases.SurfaceFilter{Q: "trailer"}, []string{"yard-management:mcp-tool:get_yard_status", "yard-management:mcp-tool:request_move"}},
		{"q is case-insensitive", usecases.SurfaceFilter{Q: "RESCHEDULE"}, []string{"dock-scheduling:a2a-skill:book_or_reschedule_appointment", "dock-scheduling:mcp-tool:reschedule_appointment"}},
		{"filters combine", usecases.SurfaceFilter{System: "dock-scheduling", Kind: "mcp-tool", Authority: "L1"}, []string{"dock-scheduling:mcp-tool:list_appointments"}},
		{"no match", usecases.SurfaceFilter{System: "nope"}, []string{}},
	}
	for _, c := range cases {
		l, err := r.ListAgentSurfaces(ctx, "", c.f)
		same(t, c.name, []any{err, surfaceIDs(l.Items)}, []any{nil, c.want})
		same(t, c.name+" snapshot", l.Snapshot.ID, "snap-1")
	}
}

func TestListAgentSurfacesRefusesABadFilterValue(t *testing.T) {
	r := surfaceReader(t)
	for name, f := range map[string]usecases.SurfaceFilter{"kind": {Kind: "tool"}, "authority": {Authority: "L9"}} {
		_, err := r.ListAgentSurfaces(ctx, "", f)
		invalidParam(t, name, err, name)
	}
	_, err := r.ListAgentSurfaces(ctx, "nope", usecases.SurfaceFilter{})
	same(t, "unknown snapshot", err != nil, true)
}

func TestGetAgentSurface(t *testing.T) {
	r := surfaceReader(t)
	s, err := r.GetAgentSurface(ctx, "", "yard-management:mcp-tool:request_move")
	same(t, "found", []any{err, s.Authority, s.System.ID}, []any{nil, "L3", "yard-management"})
	_, err = r.GetAgentSurface(ctx, "", "yard-management:mcp-tool:nope")
	var nf *usecases.NotFoundError
	same(t, "not found", errors.As(err, &nf) && nf.Resource == "agent-surface", true)
	_, err = r.GetAgentSurface(ctx, "nope", "x")
	same(t, "unknown snapshot", err != nil, true)
}

func TestFindCapabilityRanksDeterministically(t *testing.T) {
	r := surfaceReader(t)
	cases := []struct {
		name string
		q    usecases.CapabilityQuery
		want []string
	}{
		// the question of the plan: which agent can reschedule a dock appointment
		{"reschedule a dock appointment", usecases.CapabilityQuery{Q: "which agent can reschedule a dock appointment"}, []string{
			"dock-scheduling:a2a-skill:book_or_reschedule_appointment", "dock-scheduling:mcp-tool:reschedule_appointment",
			"dock-scheduling:a2a-skill:appointment_options", "dock-scheduling:mcp-tool:book_appointment", "dock-scheduling:mcp-tool:list_appointments"}},
		{"a name token beats a description word, a whole word beats a part of one", usecases.CapabilityQuery{Q: "move"}, []string{
			"yard-management:mcp-tool:request_move", "dock-scheduling:mcp-tool:reschedule_appointment", "yard-management:mcp-tool:get_yard_status"}},
		{"kind filter", usecases.CapabilityQuery{Q: "reschedule appointment", Kind: "a2a-skill"}, []string{"dock-scheduling:a2a-skill:book_or_reschedule_appointment", "dock-scheduling:a2a-skill:appointment_options"}},
		{"max authority keeps the lower and drops unknown", usecases.CapabilityQuery{Q: "yard", MaxAuthority: "L1"}, []string{"yard-management:mcp-tool:get_yard_status"}},
		{"max authority L3 keeps L1-L3", usecases.CapabilityQuery{Q: "trailer yard", MaxAuthority: "L3"}, []string{"yard-management:mcp-tool:get_yard_status", "yard-management:mcp-tool:request_move"}},
		{"a system id matches its surfaces", usecases.CapabilityQuery{Q: "yard-management"}, []string{"yard-management:mcp-tool:get_yard_status", "yard-management:mcp-tool:request_move", "yard-management:mcp-tool:mystery"}},
		{"punctuation and case do not matter", usecases.CapabilityQuery{Q: "  Book,   DOCK-appointment!! "}, []string{
			"dock-scheduling:a2a-skill:book_or_reschedule_appointment", "dock-scheduling:mcp-tool:book_appointment",
			"dock-scheduling:mcp-tool:reschedule_appointment", "dock-scheduling:a2a-skill:appointment_options", "dock-scheduling:mcp-tool:list_appointments"}},
		{"no match", usecases.CapabilityQuery{Q: "teleport"}, []string{}},
	}
	for _, c := range cases {
		got, err := r.FindCapability(ctx, "", c.q)
		same(t, c.name, []any{err, surfaceIDs(got.Items)}, []any{nil, c.want})
		same(t, c.name+" total", got.Total, len(c.want))
		for i := 0; i < 5; i++ { // the same question, the same answer
			again, _ := r.FindCapability(ctx, "", c.q)
			same(t, c.name+" repeat", surfaceIDs(again.Items), surfaceIDs(got.Items))
		}
	}
}

func TestFindCapabilityLimitKeepsTheTotal(t *testing.T) {
	r := surfaceReader(t)
	got, err := r.FindCapability(ctx, "", usecases.CapabilityQuery{Q: "dock appointment", Limit: 2})
	same(t, "limited", []any{err, len(got.Items), got.Total}, []any{nil, 2, 5})
	same(t, "snapshot", got.Snapshot.ID, "snap-1")
	got, _ = r.FindCapability(ctx, "", usecases.CapabilityQuery{Q: "dock appointment"})
	same(t, "default limit keeps them all here", len(got.Items), 5)
}

func TestFindCapabilityRefusesBadInput(t *testing.T) {
	r := surfaceReader(t)
	for _, c := range []struct {
		param string
		q     usecases.CapabilityQuery
	}{
		{"q", usecases.CapabilityQuery{Q: ""}},
		{"q", usecases.CapabilityQuery{Q: " ?! "}},
		{"kind", usecases.CapabilityQuery{Q: "dock", Kind: "tool"}},
		{"max_authority", usecases.CapabilityQuery{Q: "dock", MaxAuthority: "unknown"}},
		{"max_authority", usecases.CapabilityQuery{Q: "dock", MaxAuthority: "L9"}},
		{"limit", usecases.CapabilityQuery{Q: "dock", Limit: -1}},
	} {
		_, err := r.FindCapability(ctx, "", c.q)
		invalidParam(t, c.param, err, c.param)
	}
	_, err := r.FindCapability(ctx, "", usecases.CapabilityQuery{Q: "dock", Limit: usecases.MaxCapabilityLimit + 1})
	invalidParam(t, "limit too large", err, "limit")
	_, err = r.FindCapability(ctx, "nope", usecases.CapabilityQuery{Q: "dock"})
	same(t, "unknown snapshot", err != nil, true)
}

func TestAgentSurfacePagesLikeEveryList(t *testing.T) {
	r := surfaceReader(t)
	l, _ := r.ListAgentSurfaces(ctx, "", usecases.SurfaceFilter{})
	p, err := usecases.PageList(l, pageReq(t, 3, ""))
	same(t, "page 1", []any{err, len(p.Items), p.NextCursor != ""}, []any{nil, 3, true})
	p2, err := usecases.PageList(l, pageReq(t, 3, p.NextCursor))
	same(t, "page 2 continues after the last id", []any{err, p2.Items[0].ID}, []any{nil, l.Items[3].ID})
}

func TestFindCapabilityWithOnlyFillerWordsStillSearchesThem(t *testing.T) {
	r := surfaceReader(t)
	got, err := r.FindCapability(ctx, "", usecases.CapabilityQuery{Q: "which agent"})
	same(t, "filler only", []any{err, len(got.Items)}, []any{nil, 0}) // no surface of the model says "agent" or "which"
}
