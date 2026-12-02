package mcp

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

func (d Deps) listDomains(ctx context.Context, in snapshotInput) (usecases.List[fleet.Domain], error) {
	sel, err := snapshotOf(in.Snapshot)
	if err != nil {
		return usecases.List[fleet.Domain]{}, err
	}
	return answer(d.Reads.ListDomains(ctx, sel))(ctx)
}

func (d Deps) listSystems(ctx context.Context, in listSystemsInput) (usecases.List[fleet.System], error) {
	var zero usecases.List[fleet.System]
	sel, err := snapshotOf(in.Snapshot)
	if err != nil {
		return zero, err
	}
	f := usecases.SystemFilter{Domain: strings.TrimSpace(in.Domain), Scope: strings.TrimSpace(in.Scope), Q: strings.TrimSpace(in.Q)}
	if err := oneOf("scope", f.Scope, fleet.ScopeInternal, fleet.ScopeExternal); err != nil {
		return zero, err
	}
	if err := optionalID("domain", f.Domain); err != nil {
		return zero, err
	}
	if f.Domain != "" { // an unknown domain is a not-found, never an empty list
		if _, err := d.Reads.GetDomain(ctx, sel, f.Domain); err != nil {
			return zero, mapError(ctx, err)
		}
	}
	return answer(d.Reads.ListSystems(ctx, sel, f))(ctx)
}

func (d Deps) getSystem(ctx context.Context, in systemInput) (fleet.System, error) {
	sel, id, err := selectorAndID(in.Snapshot, "id", in.ID)
	if err != nil {
		return fleet.System{}, err
	}
	return answer(d.Reads.GetSystem(ctx, sel, id))(ctx)
}

func (d Deps) getService(ctx context.Context, in serviceInput) (fleet.Service, error) {
	sel, id, err := selectorAndID(in.Snapshot, "id", in.ID)
	if err != nil {
		return fleet.Service{}, err
	}
	return answer(d.Reads.GetService(ctx, sel, id))(ctx)
}

func (d Deps) getMessage(ctx context.Context, in messageInput) (fleet.Message, error) {
	sel, id, err := selectorAndID(in.Snapshot, "id", in.ID)
	if err != nil {
		return fleet.Message{}, err
	}
	version := strings.TrimSpace(in.Version)
	if err := optionalID("version", version); err != nil {
		return fleet.Message{}, err
	}
	return answer(d.Reads.GetMessage(ctx, sel, id, version))(ctx)
}

func (d Deps) listChannels(ctx context.Context, in snapshotInput) (usecases.List[fleet.Channel], error) {
	sel, err := snapshotOf(in.Snapshot)
	if err != nil {
		return usecases.List[fleet.Channel]{}, err
	}
	return answer(d.Reads.ListChannels(ctx, sel))(ctx)
}

func (d Deps) getFlow(ctx context.Context, in flowInput) (fleet.Flow, error) {
	sel, id, err := selectorAndID(in.Snapshot, "id", in.ID)
	if err != nil {
		return fleet.Flow{}, err
	}
	return answer(d.Reads.GetFlow(ctx, sel, id))(ctx)
}

// message reads the message a find_* tool names.
func (d Deps) message(ctx context.Context, in messageRefInput) (fleet.Message, error) {
	sel, id, err := selectorAndID(in.Snapshot, "message_id", in.MessageID)
	if err != nil {
		return fleet.Message{}, err
	}
	return answer(d.Reads.GetMessage(ctx, sel, id, ""))(ctx)
}

func (d Deps) findProducers(ctx context.Context, in messageRefInput) (producersPayload, error) {
	m, err := d.message(ctx, in)
	if err != nil {
		return producersPayload{}, err
	}
	return producersPayload{Message: m.Ref(), Producers: nonNil(m.Producers)}, nil
}

func (d Deps) findConsumers(ctx context.Context, in messageRefInput) (consumersPayload, error) {
	m, err := d.message(ctx, in)
	if err != nil {
		return consumersPayload{}, err
	}
	return consumersPayload{Message: m.Ref(), Consumers: nonNil(m.Consumers)}, nil
}

// resourceTypes are the types get_resources resolves (`message` is any message kind).
var resourceTypes = []string{fleet.TypeDomain, fleet.TypeSubdomain, fleet.TypeSystem, fleet.TypeService, fleet.TypeEvent,
	fleet.TypeCommand, fleet.TypeQuery, "message", fleet.TypeChannel, fleet.TypeFlow, fleet.TypeEntity, fleet.TypeUser,
	fleet.TypeTeam, fleet.TypeActor}

func (d Deps) getResources(ctx context.Context, in resourcesInput) (usecases.ResourcesView, error) {
	typ := strings.TrimSpace(in.Type)
	if typ == "" {
		return usecases.ResourcesView{}, invalid("type", "is required")
	}
	if err := oneOf("type", typ, resourceTypes...); err != nil {
		return usecases.ResourcesView{}, err
	}
	sel, id, err := selectorAndID(in.Snapshot, "id", in.ID)
	if err != nil {
		return usecases.ResourcesView{}, err
	}
	return answer(d.Reads.Resources(ctx, sel, typ, id))(ctx)
}

func (d Deps) getImpact(ctx context.Context, in impactInput) (usecases.ImpactView, error) {
	sel, target, err := selectorAndID(in.Snapshot, "target", in.Target)
	if err != nil {
		return usecases.ImpactView{}, err
	}
	if in.Depth < 0 || in.Depth > 6 {
		return usecases.ImpactView{}, invalid("depth", "must be between 1 and 6")
	}
	return answer(d.Reads.Impact(ctx, sel, target, in.Depth))(ctx)
}

func (d Deps) listFindings(ctx context.Context, in findingsInput) (usecases.List[fleet.Finding], error) {
	var zero usecases.List[fleet.Finding]
	sel, err := snapshotOf(in.Snapshot)
	if err != nil {
		return zero, err
	}
	f := usecases.FindingFilter{Severity: strings.TrimSpace(in.Severity), Code: strings.TrimSpace(in.Code), System: strings.TrimSpace(in.System), Rule: strings.TrimSpace(in.Rule)}
	if err := oneOf("severity", f.Severity, fleet.SeverityError, fleet.SeverityWarning, fleet.SeverityInfo); err != nil {
		return zero, err
	}
	if err := validCode(f.Code); err != nil {
		return zero, err
	}
	if err := optionalID("system", f.System); err != nil {
		return zero, err
	}
	if f.System != "" { // an unknown system is a not-found, never an empty list
		if _, err := d.Reads.GetSystem(ctx, sel, f.System); err != nil {
			return zero, mapError(ctx, err)
		}
	}
	return answer(d.Reads.ListFindings(ctx, sel, f))(ctx)
}

func (d Deps) search(ctx context.Context, in searchInput) (usecases.List[fleet.SearchHit], error) {
	sel, q, err := selectorAndID(in.Snapshot, "q", in.Q)
	if err != nil {
		return usecases.List[fleet.SearchHit]{}, err
	}
	return answer(d.Reads.Search(ctx, sel, q))(ctx)
}

// answer passes a read's value through, its error mapped to the tool error the model sees.
func answer[T any](v T, err error) func(context.Context) (T, error) {
	return func(ctx context.Context) (T, error) {
		if err != nil {
			var zero T
			return zero, mapError(ctx, err)
		}
		return v, nil
	}
}

func nonNil(refs []fleet.Ref) []fleet.Ref {
	if refs == nil {
		return []fleet.Ref{}
	}
	return refs
}

// maxArgument bounds every id-like argument (model input is untrusted).
const maxArgument = 512

// requiredArg trims a required argument; blank, too long or holding a control character is invalid.
func requiredArg(name, v string) (string, error) {
	if v = strings.TrimSpace(v); v == "" {
		return "", invalid(name, "is required")
	}
	return v, optionalID(name, v)
}

// optionalID refuses an over-long argument or one holding a control character ("" is fine).
func optionalID(name, v string) error {
	if len(v) > maxArgument {
		return invalid(name, "is longer than 512 characters")
	}
	if strings.ContainsFunc(v, unicode.IsControl) {
		return invalid(name, "holds a control character")
	}
	return nil
}

// snapshotOf is the snapshot selector of a call: "" (the latest), latest or a snapshot id.
func snapshotOf(v string) (string, error) {
	v = strings.TrimSpace(v)
	return v, optionalID("snapshot", v)
}

func selectorAndID(snapshot, name, v string) (sel, id string, err error) {
	if sel, err = snapshotOf(snapshot); err != nil {
		return "", "", err
	}
	id, err = requiredArg(name, v)
	return sel, id, err
}

// oneOf refuses a value outside allowed ("" is fine: the filter is off). Unknown enum values are
// rejected, never defaulted.
func oneOf(name, v string, allowed ...string) error {
	if v == "" || slices.Contains(allowed, v) {
		return nil
	}
	return invalid(name, "must be one of "+strings.Join(allowed, ", "))
}

// validCode accepts a finding code shape (UPPER_SNAKE), "" included.
func validCode(v string) error {
	if strings.ContainsFunc(v, func(r rune) bool { return (r < 'A' || r > 'Z') && r != '_' }) || len(v) > 64 {
		return invalid("code", "must be a finding code such as ORPHAN_EVENT")
	}
	return nil
}

// tracerName is the instrumentation scope of the tool spans ("mcp.tool <name>").
const tracerName = "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"

// addTool registers handle under tool: every call runs in one "mcp.tool <name>" span carrying
// gen_ai.operation.name=execute_tool, the tool name and its declared authority; a failed call
// records the mapped tool error (never raw input or SQL) and marks the span Error.
func addTool[In, Out any](server *mcp.Server, tool *mcp.Tool, handle func(context.Context, In) (Out, error)) {
	level, _ := tool.Meta[authorityMetaKey].(string)
	name := tool.Name
	mcp.AddTool(server, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		ctx, span := otel.Tracer(tracerName).Start(ctx, "mcp.tool "+name, trace.WithAttributes(
			attribute.String("gen_ai.operation.name", "execute_tool"), attribute.String("gen_ai.tool.name", name),
			attribute.String("warehouse.authority", level)))
		defer span.End()
		out, err := handle(ctx, in)
		if err != nil {
			slug, _, _ := strings.Cut(err.Error(), ":")
			span.RecordError(err)
			span.SetStatus(codes.Error, slug)
			var zero Out
			return nil, zero, err
		}
		return nil, out, nil
	})
}
