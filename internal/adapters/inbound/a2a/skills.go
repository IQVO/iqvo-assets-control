package a2a

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// tracerName is the OTel instrumentation scope for A2A skill spans, mirroring the MCP adapter's
// mcp.tool spans.
const tracerName = "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/a2a"

// Skill ids advertised on the Agent Card (see Card). All six are authority L1.
const (
	skillFindCapability     = "find_capability"
	skillAssessChangeImpact = "assess_change_impact"
	skillExplainElement     = "explain_element"
	skillTraceConnection    = "trace_connection"
	skillPlanIntegration    = "plan_integration"
	skillSearchCatalog      = "search_catalog"
	authorityL1             = "L1"
)

// skillRequest is the wire contract of every skill call: the first message part carries (as a Data
// part, or a Text part holding the same JSON) the skill id and its arguments. Strict on purpose: an
// agent client is machine-to-machine, so unknown fields are rejected, never ignored.
type skillRequest struct {
	Skill     string          `json:"skill"`
	Arguments json.RawMessage `json:"arguments"`
}

// findCapabilityArgs and assessImpactArgs are the per-skill argument shapes. Names are camelCase; the
// snake_case names of the REST and MCP surfaces are deliberately not accepted here.
type findCapabilityArgs struct {
	Q            string `json:"q"`
	Kind         string `json:"kind"`
	MaxAuthority string `json:"maxAuthority"`
	Limit        int    `json:"limit"`
	Snapshot     string `json:"snapshot"`
}

type assessImpactArgs struct {
	Target   string `json:"target"`
	Depth    int    `json:"depth"`
	Snapshot string `json:"snapshot"`
}

// answer maps one incoming message to a skill and returns the agent's reply Message. It is the whole
// executor body: a message-only agent, one request mapped to one answer.
func answer(ctx context.Context, deps Deps, ec *a2asrv.ExecutorContext) a2a.Event {
	req, prob := parseSkillRequest(ec)
	if prob != nil {
		return reply(ec, envelope{Problem: prob}, prob.summary())
	}
	skill := spanSkill(req.Skill)
	ctx, span := otel.Tracer(tracerName).Start(ctx, "a2a.skill "+skill)
	defer span.End()
	span.SetAttributes(attribute.String("a2a.skill", skill), attribute.String("warehouse.authority", authorityL1))

	dto, prob := run(ctx, deps, req)
	if prob != nil {
		span.SetStatus(codes.Error, prob.Type)
		return reply(ec, envelope{Skill: req.Skill, Problem: prob}, prob.summary())
	}
	return reply(ec, envelope{Skill: req.Skill, Data: dto}, dto.Summary())
}

// spanSkill is the skill id a span may carry: the client chooses the id, so an unknown one is
// never part of a span name or attribute.
func spanSkill(id string) string {
	switch id {
	case skillFindCapability, skillAssessChangeImpact, skillExplainElement, skillTraceConnection, skillPlanIntegration,
		skillSearchCatalog:
		return id
	}
	return "unknown"
}

// run dispatches one validated request to its skill.
func run(ctx context.Context, deps Deps, req skillRequest) (skillDTO, *problem) {
	switch req.Skill {
	case skillFindCapability:
		return deps.findCapability(ctx, req.Arguments)
	case skillAssessChangeImpact:
		return deps.assessChangeImpact(ctx, req.Arguments)
	case skillExplainElement:
		return deps.explainElement(ctx, req.Arguments)
	case skillTraceConnection:
		return deps.traceConnection(ctx, req.Arguments)
	case skillPlanIntegration:
		return deps.planIntegration(ctx, req.Arguments)
	case skillSearchCatalog:
		return deps.searchCatalog(ctx, req.Arguments)
	}
	return skillDTO{}, problemUnknownSkill(req.Skill)
}

// reply builds the agent Message for one skill run: a Data part carrying the structured envelope and a
// Text part carrying the one-line summary, bound to the caller's context (and task, when referenced).
func reply(ec *a2asrv.ExecutorContext, env envelope, summary string) a2a.Event {
	return a2a.NewMessageForTask(a2a.MessageRoleAgent, ec, a2a.NewDataPart(env), a2a.NewTextPart(summary))
}

// parseSkillRequest extracts the skillRequest from the message's first part. A Data part (or a Text part
// holding the same JSON object) is accepted; anything else is a request-shape problem, answered, not
// raised: a malformed delegation is a business answer for the calling agent, not a transport failure.
func parseSkillRequest(ec *a2asrv.ExecutorContext) (skillRequest, *problem) {
	msg := ec.Message
	if msg == nil || len(msg.Parts) == 0 {
		return skillRequest{}, problemMalformedRequest("the message carries no parts")
	}
	raw, err := partJSON(msg.Parts[0])
	if err != nil {
		return skillRequest{}, problemMalformedRequest(fmt.Sprintf("the first message part is not a skill request: %v", err))
	}
	var req skillRequest
	if err := decodeStrict(raw, &req); err != nil {
		return skillRequest{}, problemMalformedRequest(fmt.Sprintf("the skill request is not valid: %v", err))
	}
	if req.Skill == "" {
		return skillRequest{}, problemMalformedRequest(`the skill request carries no "skill" field`)
	}
	return req, nil
}

// partJSON renders one part's content as the JSON bytes of a skill request.
func partJSON(part *a2a.Part) ([]byte, error) {
	switch content := part.Content.(type) {
	case a2a.Data:
		return json.Marshal(content.Value)
	case a2a.Text:
		return []byte(string(content)), nil
	default:
		return nil, errors.New("expected a data part (or a text part holding the skill JSON)")
	}
}

// decodeStrict decodes one JSON document into dst, rejecting unknown fields and trailing data. Absent
// arguments decode as the empty object so each skill's own required-argument checks answer specifically.
func decodeStrict(raw []byte, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = []byte("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("unexpected data after the JSON document")
	}
	return nil
}

// require answers a 400 naming the required argument that is absent or blank.
func require(name, value string) *problem {
	if strings.TrimSpace(value) == "" {
		return problemInvalidArgument(name + " is required")
	}
	return nil
}

// findCapability is the discovery skill: which tool or skill can do something, at what authority,
// behind which declared address. It is the use case of the MCP tool find_capability and persists nothing.
func (d Deps) findCapability(ctx context.Context, rawArgs json.RawMessage) (skillDTO, *problem) {
	var args findCapabilityArgs
	if err := decodeStrict(rawArgs, &args); err != nil {
		return skillDTO{}, problemInvalidArgument(fmt.Sprintf("arguments: %v", err))
	}
	if prob := require("q", args.Q); prob != nil {
		return skillDTO{}, prob
	}
	m, err := d.Reads.FindCapability(ctx, strings.TrimSpace(args.Snapshot), usecases.CapabilityQuery{Q: strings.TrimSpace(args.Q),
		Kind: strings.TrimSpace(args.Kind), MaxAuthority: strings.TrimSpace(args.MaxAuthority), Limit: args.Limit})
	if err != nil {
		return skillDTO{}, problemFromUseCase(ctx, err)
	}
	c, summary := toCapability(strings.TrimSpace(args.Q), m)
	return skillDTO{Capability: &c, summary: summary}, nil
}

// assessChangeImpact is the impact skill: the dependents of a target, with distance and proof. It is the
// use case of the MCP tool get_impact (and of the assess_change_impact prompt's procedure).
func (d Deps) assessChangeImpact(ctx context.Context, rawArgs json.RawMessage) (skillDTO, *problem) {
	var args assessImpactArgs
	if err := decodeStrict(rawArgs, &args); err != nil {
		return skillDTO{}, problemInvalidArgument(fmt.Sprintf("arguments: %v", err))
	}
	if prob := require("target", args.Target); prob != nil {
		return skillDTO{}, prob
	}
	target := strings.TrimSpace(args.Target)
	v, err := d.Reads.Impact(ctx, strings.TrimSpace(args.Snapshot), target, args.Depth)
	if err != nil {
		return skillDTO{}, problemFromUseCase(ctx, err)
	}
	im, summary := toImpact(target, args.Depth, v)
	return skillDTO{Impact: &im, summary: summary}, nil
}
