package a2a

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
)

// TestCardShape pins the identity, interface and capability surface of the Agent Card: the discovery
// contract other contexts program against.
func TestCardShape(t *testing.T) {
	card := Card(Config{AgentURL: testAgentURL, Version: "1.0.0"})
	if card.Name != "iqvo-assets-control" || card.Version != "1.0.0" {
		t.Errorf("card name/version = %q %q", card.Name, card.Version)
	}
	if len(card.SupportedInterfaces) != 1 {
		t.Fatalf("card has %d interfaces, want 1", len(card.SupportedInterfaces))
	}
	if iface := card.SupportedInterfaces[0]; iface.URL != testAgentURL || iface.ProtocolBinding != a2a.TransportProtocolJSONRPC {
		t.Errorf("interface = %+v, want JSONRPC at the configured agent URL", iface)
	}
	if card.Capabilities.Streaming {
		t.Error("streaming must not be advertised: this is a message-only agent")
	}
	if card.SecuritySchemes != nil {
		t.Error("card must declare no security schemes: the surface is unauthenticated fleet-wide")
	}
	if card.Provider == nil || card.Provider.Org != "IQVO" {
		t.Errorf("provider = %+v, want IQVO", card.Provider)
	}
}

// TestCardSkillsAreCuratedReadOnlyAndTruthful: exactly the six goal-shaped skills (ADR 0010, 0015), each an
// L1 read, and every advertised example parses under the SAME strict decoder the executor uses, names its
// own skill and carries arguments that skill accepts.
func TestCardSkillsAreCuratedReadOnlyAndTruthful(t *testing.T) {
	card := Card(Config{AgentURL: testAgentURL, Version: "1.0.0"})
	want := map[string]bool{skillFindCapability: true, skillAssessChangeImpact: true, skillExplainElement: true,
		skillTraceConnection: true, skillPlanIntegration: true, skillSearchCatalog: true}
	if len(card.Skills) != len(want) {
		t.Fatalf("card has %d skills, want exactly %d (curated, goal-shaped)", len(card.Skills), len(want))
	}
	for i := range card.Skills {
		if !want[card.Skills[i].ID] {
			t.Errorf("unexpected skill %q on the card", card.Skills[i].ID)
			continue
		}
		checkSkill(t, &card.Skills[i])
	}
}

// checkSkill asserts one skill is described, an L1 read, and that its examples are truthful.
func checkSkill(t *testing.T, s *a2a.AgentSkill) {
	t.Helper()
	if s.Name == "" || s.Description == "" || len(s.Examples) == 0 {
		t.Errorf("skill %q lacks a name, description or example", s.ID)
	}
	for _, tag := range []string{"read", "authority:L1"} {
		if !containsTag(s.Tags, tag) {
			t.Errorf("skill %q must be tagged %q, tags = %v", s.ID, tag, s.Tags)
		}
	}
	if containsTag(s.Tags, "write") {
		t.Errorf("skill %q is tagged write: this agent is read-only", s.ID)
	}
	for _, ex := range s.Examples {
		var req skillRequest
		if err := decodeStrict([]byte(ex), &req); err != nil {
			t.Errorf("skill %q example is not valid under the strict decoder: %v", s.ID, err)
			continue
		}
		if req.Skill != s.ID {
			t.Errorf("skill %q example names skill %q", s.ID, req.Skill)
		}
		assertArgsAccepted(t, s.ID, req.Arguments)
	}
}

func assertArgsAccepted(t *testing.T, skill string, raw json.RawMessage) {
	t.Helper()
	var err error
	switch skill {
	case skillFindCapability:
		var args findCapabilityArgs
		if err = decodeStrict(raw, &args); err == nil && strings.TrimSpace(args.Q) == "" {
			err = errBlankExampleArgument
		}
	case skillAssessChangeImpact:
		var args assessImpactArgs
		if err = decodeStrict(raw, &args); err == nil && strings.TrimSpace(args.Target) == "" {
			err = errBlankExampleArgument
		}
	default:
		err = explorerArgsAccepted(skill, raw)
	}
	if err != nil {
		t.Errorf("skill %q example arguments are rejected by its own contract: %v", skill, err)
	}
}

// explorerArgsAccepted decodes an explorer skill's example arguments under its own contract.
func explorerArgsAccepted(skill string, raw json.RawMessage) error {
	var required []string
	switch skill {
	case skillExplainElement:
		var args explainElementArgs
		if err := decodeStrict(raw, &args); err != nil {
			return err
		}
		required = []string{args.Target}
	case skillTraceConnection:
		var args traceConnectionArgs
		if err := decodeStrict(raw, &args); err != nil {
			return err
		}
		required = []string{args.From, args.To}
	case skillPlanIntegration:
		var args planIntegrationArgs
		if err := decodeStrict(raw, &args); err != nil {
			return err
		}
		required = []string{args.Provider}
	case skillSearchCatalog:
		var args searchCatalogArgs
		if err := decodeStrict(raw, &args); err != nil {
			return err
		}
		required = []string{args.Q}
	default:
		return blankExample("no contract for skill " + skill)
	}
	for _, v := range required {
		if strings.TrimSpace(v) == "" {
			return errBlankExampleArgument
		}
	}
	return nil
}

type blankExample string

func (e blankExample) Error() string { return string(e) }

const errBlankExampleArgument = blankExample("an example omits a required argument")

func containsTag(tags []string, want string) bool {
	for _, tag := range tags {
		if tag == want {
			return true
		}
	}
	return false
}

// TestCardOffersOnlyTheCamelCaseVocabulary: the REST and MCP surfaces speak snake_case; the card must
// not teach those names, or an agent following the card would be refused as an unknown argument.
func TestCardOffersOnlyTheCamelCaseVocabulary(t *testing.T) {
	raw, err := json.Marshal(Card(Config{AgentURL: testAgentURL, Version: "1.0.0"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range snakeCaseKeys {
		if strings.Contains(string(raw), name) {
			t.Errorf("the Agent Card mentions %q, a name this surface does not accept", name)
		}
	}
}

// TestCardDoesNotPromiseWhatTheCharterForbids: a read-only agent says so and never claims a change.
func TestCardDoesNotPromiseWhatTheCharterForbids(t *testing.T) {
	card := Card(Config{AgentURL: testAgentURL, Version: "1.0.0"})
	if !strings.Contains(card.Description, "read-only") || !strings.Contains(card.Description, "never changes") {
		t.Errorf("the card description must say the agent is read-only: %q", card.Description)
	}
}

// TestCardSerializable proves the card marshals to JSON a client can parse back.
func TestCardSerializable(t *testing.T) {
	raw, err := json.Marshal(Card(Config{AgentURL: testAgentURL, Version: "1.0.0"}))
	if err != nil {
		t.Fatalf("marshal card: %v", err)
	}
	var back a2a.AgentCard
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("card JSON does not round-trip: %v", err)
	}
	if back.Name != "iqvo-assets-control" || len(back.Skills) != 6 {
		t.Errorf("round-tripped card = %q with %d skills", back.Name, len(back.Skills))
	}
}
