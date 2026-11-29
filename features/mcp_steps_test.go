package features_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/cucumber/godog"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	inboundmcp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// mcpWorld is the MCP half of a scenario: an in-memory client session on the real MCP server over
// the scenario's Reader (the read side the REST adapter reads through), and the last tool result.
type mcpWorld struct {
	w       *world
	session *sdk.ClientSession
	last    *sdk.CallToolResult
}

func (m *mcpWorld) connect() error {
	clientTransport, serverTransport := sdk.NewInMemoryTransports()
	refresh, err := usecases.NewSnapshotRequester(m.w.store, system.Clock{}, system.IDs{})
	if err != nil {
		return err
	}
	server := inboundmcp.NewServer(inboundmcp.Deps{Reads: m.w.svc.Reader, Refresh: refresh, Version: "0.1.0-bdd"})
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		return err
	}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "bdd", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	m.session = session
	return err
}

func (m *mcpWorld) close() {
	if m.session != nil {
		_ = m.session.Close()
	}
}

func (m *mcpWorld) callTool(name, args string) error {
	res, err := m.session.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: json.RawMessage(args)})
	m.last = res
	return err
}

// answer decodes the last successful result.
func (m *mcpWorld) answer(out any) error {
	if m.last == nil || m.last.IsError {
		return fmt.Errorf("the last call failed: %v", m.text())
	}
	raw, err := json.Marshal(m.last.StructuredContent)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func (m *mcpWorld) text() string {
	if m.last == nil || len(m.last.Content) == 0 {
		return ""
	}
	if tc, ok := m.last.Content[0].(*sdk.TextContent); ok {
		return tc.Text
	}
	return ""
}

func (m *mcpWorld) listsTools(csv string) error {
	res, err := m.session.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	names := []string{}
	for _, t := range res.Tools {
		names = append(names, t.Name)
	}
	slices.Sort(names)
	if strings.Join(names, ",") != csv {
		return fmt.Errorf("tools = %s", strings.Join(names, ","))
	}
	return nil
}

func (m *mcpWorld) everyToolReadOnly(level string) error {
	res, err := m.session.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	for _, t := range res.Tools {
		if t.Annotations == nil || !t.Annotations.ReadOnlyHint || t.Meta["com.warehouse/authority"] != level {
			return fmt.Errorf("tool %s: %+v %v", t.Name, t.Annotations, t.Meta)
		}
	}
	return nil
}

func (m *mcpWorld) callForMessage(tool, id string) error {
	return m.callTool(tool, `{"message_id":"`+id+`"}`)
}

func (m *mcpWorld) answerNames(key string) error {
	var out map[string]any
	if err := m.answer(&out); err != nil {
		return err
	}
	raw, _ := json.Marshal(out)
	typ, id, _ := strings.Cut(key, ":")
	if !strings.Contains(string(raw), `"id":"`+id+`"`) || !strings.Contains(string(raw), `"type":"`+typ+`"`) {
		return fmt.Errorf("the answer %s does not name %s", raw, key)
	}
	return nil
}

func (m *mcpWorld) impact(target string, depth int) error {
	return m.callTool("get_impact", fmt.Sprintf(`{"target":%q,"depth":%d}`, target, depth))
}

func (m *mcpWorld) affected(csv string) error {
	var out fleet.Impact
	if err := m.answer(&out); err != nil {
		return err
	}
	got := []string{}
	for _, a := range out.Affected {
		got = append(got, a.Resource.ID)
	}
	if strings.Join(got, ",") != csv {
		return fmt.Errorf("affected = %v", got)
	}
	return nil
}

func (m *mcpWorld) callWithID(tool, id string) error {
	return m.callTool(tool, `{"id":"`+id+`"}`)
}

func (m *mcpWorld) sameAsREST(id string) error {
	var viaMCP fleet.System
	if err := m.answer(&viaMCP); err != nil {
		return err
	}
	viaREST, err := m.w.svc.GetSystem(ctx, "", id)
	if err != nil {
		return err
	}
	a, _ := json.Marshal(viaMCP)
	b, _ := json.Marshal(viaREST)
	if !reflect.DeepEqual(a, b) {
		return fmt.Errorf("MCP %s\nREST %s", a, b)
	}
	return nil
}

func (m *mcpWorld) failsWith(slug string) error {
	if m.last == nil || !m.last.IsError || !strings.HasPrefix(m.text(), slug+": ") {
		return fmt.Errorf("the call answered %v %q, want %s", m.last != nil && m.last.IsError, m.text(), slug)
	}
	return nil
}

// registerMCPSteps adds the steps of mcp.feature.
func registerMCPSteps(sc *godog.ScenarioContext, w *world) {
	m := &mcpWorld{w: w}
	sc.After(func(c context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		m.close()
		return c, err
	})
	sc.Step(`^an MCP client connected to the read-only server$`, m.connect)
	sc.Step(`^the MCP server lists the tools "([^"]*)"$`, m.listsTools)
	sc.Step(`^every MCP tool is read-only with authority "([^"]*)"$`, m.everyToolReadOnly)
	sc.Step(`^the agent calls "([^"]*)" for message "([^"]*)"$`, m.callForMessage)
	sc.Step(`^the answer names "([^"]*)"$`, m.answerNames)
	sc.Step(`^the agent asks the impact of "([^"]*)" up to depth (\d+)$`, m.impact)
	sc.Step(`^the affected systems are "([^"]*)"$`, m.affected)
	sc.Step(`^the agent calls "([^"]*)" with id "([^"]*)"$`, m.callWithID)
	sc.Step(`^the MCP answer equals what the REST use case answers for system "([^"]*)"$`, m.sameAsREST)
	sc.Step(`^the agent calls "([^"]*)" with arguments '([^']*)'$`, m.callTool)
	registerMCPParitySteps(sc, m)
	sc.Step(`^the call fails with "([^"]*)"$`, m.failsWith)
	registerSpecificationSteps(sc, m)
}
