package features_test

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cucumber/godog"
)

// registerSpecificationSteps adds the specification steps of mcp.feature (ADR 0008).
func registerSpecificationSteps(sc *godog.ScenarioContext, m *mcpWorld) {
	sc.Step(`^the answer lists the "([^"]*)" document from the "([^"]*)" as "([^"]*)"$`, m.listsDocument)
	sc.Step(`^the specification document is whole JSON naming "([^"]*)"$`, m.wholeDocument)
}

func (m *mcpWorld) listsDocument(kind, source, integrity string) error {
	var out struct {
		Items []struct{ Kind, Source, Integrity, SHA256, URI string }
	}
	if err := m.answer(&out); err != nil {
		return err
	}
	for _, it := range out.Items {
		if it.Kind == kind && it.Source == source {
			if it.Integrity != integrity || len(it.SHA256) != 64 || !strings.HasSuffix(it.URI, "/specifications/"+kind) {
				return fmt.Errorf("%s from %s: %+v", kind, source, it)
			}
			return nil
		}
	}
	return fmt.Errorf("no %s document from the %s in %+v", kind, source, out.Items)
}

func (m *mcpWorld) wholeDocument(name string) error {
	var out struct {
		Document  string
		Truncated bool
	}
	if err := m.answer(&out); err != nil {
		return err
	}
	if out.Truncated || !json.Valid([]byte(out.Document)) || !strings.Contains(out.Document, name) {
		return fmt.Errorf("document (truncated %v) is not whole JSON naming %s: %.200s", out.Truncated, name, out.Document)
	}
	return nil
}
