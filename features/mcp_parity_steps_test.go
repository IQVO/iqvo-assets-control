package features_test

import (
	"fmt"
	"strings"

	"github.com/cucumber/godog"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// registerMCPParitySteps binds the steps of mcp_parity.feature and the tool-surface steps of
// mcp.feature (ADR 0007).
func registerMCPParitySteps(sc *godog.ScenarioContext, m *mcpWorld) {
	sc.Step(`^every MCP tool but "([^"]*)" is read-only with authority "([^"]*)"$`, m.everyReadToolAt)
	sc.Step(`^"([^"]*)" is the one MCP write, with authority "([^"]*)"$`, m.theOneWrite)
	sc.Step(`^walking "([^"]*)" through list_resources (\d+) at a time answers what the REST use case lists$`, m.walkResources)
	sc.Step(`^the related items are "([^"]*)"$`, m.relatedItems)
	sc.Step(`^a pending snapshot is queued, attributed to "([^"]*)" via "([^"]*)"$`, m.queuedBy)
	sc.Step(`^the REST snapshot list shows it first$`, m.restShowsIt)
	sc.Step(`^the answer is the same snapshot, replayed$`, m.replayed)
}

func (m *mcpWorld) everyReadToolAt(write, level string) error {
	res, err := m.session.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	for _, t := range res.Tools {
		if t.Name == write {
			continue
		}
		if t.Annotations == nil || !t.Annotations.ReadOnlyHint || t.Meta["com.warehouse/authority"] != level {
			return fmt.Errorf("tool %s: %+v %v", t.Name, t.Annotations, t.Meta)
		}
	}
	return nil
}

func (m *mcpWorld) theOneWrite(name, level string) error {
	res, err := m.session.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	var writes []string
	for _, t := range res.Tools {
		a := t.Annotations
		if a == nil || a.ReadOnlyHint {
			continue
		}
		writes = append(writes, t.Name)
		if t.Meta["com.warehouse/authority"] != level || a.DestructiveHint == nil || *a.DestructiveHint || !a.IdempotentHint {
			return fmt.Errorf("the write %s: %+v %v", t.Name, a, t.Meta)
		}
	}
	return equal("write tools", strings.Join(writes, ","), name)
}

type toolPage struct {
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"nextCursor"`
}

func (m *mcpWorld) walkResources(collection string, size int) error {
	var got []string
	cursor := ""
	for {
		if err := m.callTool("list_resources", fmt.Sprintf(`{"collection":%q,"limit":%d,"cursor":%q}`, collection, size, cursor)); err != nil {
			return err
		}
		var p toolPage
		if err := m.answer(&p); err != nil {
			return err
		}
		if len(p.Items) > size {
			return fmt.Errorf("a page of %d holds %d", size, len(p.Items))
		}
		for _, it := range p.Items {
			got = append(got, fmt.Sprint(it["id"]))
		}
		if cursor = p.NextCursor; cursor == "" {
			break
		}
	}
	all, err := m.w.svc.ListMessages(ctx, "", usecases.MessageFilter{})
	if err != nil {
		return err
	}
	var want []string
	for _, x := range all.Items {
		want = append(want, x.ID)
	}
	return equal("walk", strings.Join(got, ","), strings.Join(want, ","))
}

func (m *mcpWorld) relatedItems(want string) error {
	var p toolPage
	if err := m.answer(&p); err != nil {
		return err
	}
	var got []string
	for _, it := range p.Items {
		got = append(got, fmt.Sprint(it["id"]))
	}
	return equal("related", strings.Join(got, ","), want)
}

type refreshAnswer struct {
	Snapshot struct {
		ID          string            `json:"id"`
		Status      string            `json:"status"`
		InitiatedBy map[string]string `json:"initiatedBy"`
	} `json:"snapshot"`
	Replayed bool   `json:"replayed"`
	Location string `json:"location"`
}

func (m *mcpWorld) queuedBy(name, via string) error {
	var a refreshAnswer
	if err := m.answer(&a); err != nil {
		return err
	}
	if a.Snapshot.Status != "pending" || a.Replayed || a.Snapshot.InitiatedBy["name"] != name || a.Snapshot.InitiatedBy["via"] != via ||
		a.Location != "/v1/snapshots/"+a.Snapshot.ID {
		return fmt.Errorf("refresh = %+v", a)
	}
	m.w.last = a.Snapshot.ID
	return nil
}

func (m *mcpWorld) restShowsIt() error {
	all, err := m.w.svc.ListSnapshots(ctx)
	if err != nil {
		return err
	}
	if len(all) == 0 || all[0].ID != m.w.last || all[0].InitiatedBy == nil || all[0].InitiatedBy.Via != "mcp" {
		return fmt.Errorf("snapshots = %+v", all)
	}
	return nil
}

func (m *mcpWorld) replayed() error {
	var a refreshAnswer
	if err := m.answer(&a); err != nil {
		return err
	}
	if !a.Replayed || a.Snapshot.ID != m.w.last {
		return fmt.Errorf("replay = %+v", a)
	}
	return nil
}
