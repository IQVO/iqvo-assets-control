package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	archgo "github.com/arch-go/arch-go/api"
	"github.com/arch-go/arch-go/api/configuration"
)

// TestA2AAdapterDependencyRule encodes ADR 0010 (and the fleet a2a rule): the A2A inbound adapter is
// additive, never load-bearing. It may depend only on the application and domain layers (never on an
// outbound adapter, a sibling inbound adapter or cmd), and nothing else in this codebase may depend on
// it: cmd/a2a wires it and nothing else touches it.
func TestA2AAdapterDependencyRule(t *testing.T) {
	moduleInfo := configuration.Load(modulePath)

	t.Run("a2a adapter depends only on application and domain", func(t *testing.T) {
		result := archgo.CheckArchitecture(moduleInfo, configuration.Config{
			DependenciesRules: []*configuration.DependenciesRule{{
				Package: "**.internal.adapters.inbound.a2a.**",
				ShouldOnlyDependsOn: &configuration.Dependencies{Internal: []string{
					"**.internal.adapters.inbound.a2a.**",
					"**.internal.application.**",
					"**.internal.domain.**",
				}},
			}},
		})
		assertArchGoPasses(t, result)
	})

	t.Run("nothing else depends on the a2a adapter", func(t *testing.T) {
		result := archgo.CheckArchitecture(moduleInfo, configuration.Config{
			DependenciesRules: []*configuration.DependenciesRule{{
				Package:            "**.internal.**",
				ShouldNotDependsOn: &configuration.Dependencies{Internal: []string{"**.internal.adapters.inbound.a2a.**"}},
			}},
		})
		assertArchGoPasses(t, result)
	})
}

// TestNoOutboundA2AClient: this context only answers over A2A. No production source imports the SDK's
// client package (a delegation OUT is a decision with its own ADR; AC-F3's outbound reads of live cards
// will be one). Test files may drive the agent through the SDK client.
func TestNoOutboundA2AClient(t *testing.T) {
	var offenders []string
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git" || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); strings.Contains(p, "a2a-go/v2/a2aclient") {
				offenders = append(offenders, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(offenders) > 0 {
		t.Fatalf("production sources import the A2A client (no outbound A2A without an ADR): %v", offenders)
	}
}
