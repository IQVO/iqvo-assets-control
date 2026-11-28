package features_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/cucumber/godog"

	"github.com/IQVO/iqvo-assets-control/config"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
)

var ctx = context.Background()

// world is one scenario: the use cases over the memory double, fed by the real GitHub adapter
// talking to the fixture fake.
type world struct {
	fake *fakegithub.Server
	svc  *usecases.Service
	last string
}

func (w *world) fleet() error {
	w.fake = fakegithub.New(fakegithub.Dir())
	reg, err := appconfig.Parse(config.Applications)
	if err != nil {
		return err
	}
	store := memory.NewStore()
	w.svc, err = usecases.New(usecases.DefaultConfig(), usecases.Deps{Snapshots: store, Landscapes: store,
		Fetcher: github.New(github.Config{APIBaseURL: w.fake.URL, RawBaseURL: w.fake.RawURL()}), Registry: reg,
		Bundles: &memory.Bundles{}, Decoder: github.Decoder{}, Clock: system.Clock{}, IDs: system.IDs{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	return err
}

func (w *world) importRun() error {
	v, _, err := w.svc.RequestImport(ctx, "")
	if err != nil {
		return err
	}
	w.last = v.ID
	if _, err = w.svc.RunNextImport(ctx); err != nil {
		// a failed import is a recorded outcome, asserted by the steps that follow
		if got, getErr := w.svc.GetSnapshot(ctx, v.ID); getErr != nil || got.Status != "failed" {
			return err
		}
	}
	return nil
}

// latest is the newest completed snapshot.
func (w *world) latest() (usecases.SnapshotView, error) {
	all, err := w.svc.ListSnapshots(ctx)
	if err != nil {
		return usecases.SnapshotView{}, err
	}
	for _, v := range all {
		if v.Status == "completed" {
			return v, nil
		}
	}
	return usecases.SnapshotView{}, errors.New("no completed snapshot")
}

func (w *world) rateLimited() error {
	w.fake.RateLimited = true
	return nil
}

func (w *world) latestCompleted() error {
	v, err := w.latest()
	if err != nil {
		return err
	}
	if v.Stats == nil || v.Stats.Applications == 0 {
		return fmt.Errorf("latest snapshot = %s", v.Status)
	}
	return nil
}

func (w *world) newestFailed(reason string) error {
	v, err := w.svc.GetSnapshot(ctx, w.last)
	if err != nil {
		return err
	}
	if v.Status != "failed" || !strings.Contains(v.FailureReason, reason) {
		return fmt.Errorf("snapshot %s = %s %q", v.ID, v.Status, v.FailureReason)
	}
	return nil
}

func (w *world) builtFrom(eco string, n int, kind string, m int, kind2 string) error {
	v, err := w.latest()
	if err != nil {
		return err
	}
	got := map[string]int{}
	for _, s := range v.Sources {
		got[s.Kind]++
	}
	if got[eco] != 1 || got[kind] != n || got[kind2] != m {
		return fmt.Errorf("sources = %v", got)
	}
	return nil
}

func (w *world) domains(catalogued int, a, b string) error {
	l, err := w.svc.ListDomains(ctx, "")
	if err != nil {
		return err
	}
	var ids []string
	for _, d := range l.Items {
		ids = append(ids, d.ID)
	}
	if len(ids) != catalogued+2 || !slices.Contains(ids, a) || !slices.Contains(ids, b) {
		return fmt.Errorf("domains = %v", ids)
	}
	return nil
}

func (w *world) level(app, level, version string) error {
	a, err := w.svc.GetApplication(ctx, "", app)
	if err != nil {
		return err
	}
	if a.Standard != (landscape.Standard{Level: level, BundleVersion: version}) {
		return fmt.Errorf("%s standard = %+v", app, a.Standard)
	}
	return nil
}

func (w *world) catalogLevel(app, level string) error { return w.level(app, level, "") }

func (w *world) relation(provenance, technology, from, to string) error {
	l, err := w.svc.ListRelations(ctx, "", usecases.RelationFilter{From: from, To: to, Technology: technology, Provenance: provenance})
	if err != nil {
		return err
	}
	if len(l.Items) == 0 {
		return fmt.Errorf("no %s %s relation %s -> %s", provenance, technology, from, to)
	}
	return nil
}

func (w *world) graph(p usecases.GraphParams) (usecases.GraphView, error) {
	return w.svc.Graph(ctx, "", p)
}

func (w *world) edge(technology, from, to, provenances string) error {
	g, err := w.graph(usecases.GraphParams{})
	if err != nil {
		return err
	}
	for _, e := range g.Edges {
		if e.From == from && e.To == to && e.Technology == technology {
			if got := strings.Join(e.Provenance, ","); got != provenances {
				return fmt.Errorf("edge provenance = %s", got)
			}
			return nil
		}
	}
	return fmt.Errorf("no %s edge %s -> %s", technology, from, to)
}

func (w *world) focused(focus string, depth int, want string) error {
	g, err := w.graph(usecases.GraphParams{Focus: focus, Depth: depth})
	if err != nil {
		return err
	}
	var apps []string
	for _, n := range g.Nodes {
		if n.Type == landscape.NodeApplication {
			apps = append(apps, n.ID)
		}
	}
	sort.Strings(apps)
	if strings.Join(apps, ",") != want {
		return fmt.Errorf("focused graph = %v", apps)
	}
	return nil
}

func (w *world) eventGraph(producer, eventType string) error {
	g, err := w.graph(usecases.GraphParams{Granularity: landscape.GranularityEvent})
	if err != nil {
		return err
	}
	for _, e := range g.Edges {
		if e.From == producer && e.To == "event:"+eventType {
			return nil
		}
	}
	return fmt.Errorf("no producer link %s -> %s", producer, eventType)
}

func (w *world) affected(target string, depth int) ([]landscape.Affected, error) {
	im, err := w.svc.Impact(ctx, "", target, depth)
	return im.Affected, err
}

func (w *world) affects(app, other string, distance int, technology string) error {
	aff, err := w.affected("application:"+app, 3)
	if err != nil {
		return err
	}
	for _, a := range aff {
		if a.ApplicationID == other {
			if a.Distance != distance || !slices.Contains(a.Technologies, technology) {
				return fmt.Errorf("%s affected = %+v", other, a)
			}
			return nil
		}
	}
	return fmt.Errorf("%s is not affected: %+v", other, aff)
}

func (w *world) notAffectedAt(app string, depth int, other string) error {
	aff, err := w.affected("application:"+app, depth)
	if err != nil {
		return err
	}
	for _, a := range aff {
		if a.ApplicationID == other {
			return fmt.Errorf("%s is affected at depth %d", other, depth)
		}
	}
	return nil
}

func (w *world) eventAffects(eventType, other string) error {
	aff, err := w.affected("event:"+eventType, 3)
	if err != nil {
		return err
	}
	for _, a := range aff {
		if a.ApplicationID == other {
			return nil
		}
	}
	return fmt.Errorf("%s is not affected: %+v", other, aff)
}

func (w *world) findings(code, app string) ([]landscape.Finding, error) {
	l, err := w.svc.ListFindings(ctx, "", usecases.FindingFilter{Code: code, Application: app})
	return l.Items, err
}

func (w *world) finding(code, app string) error {
	f, err := w.findings(code, app)
	if err == nil && len(f) == 0 {
		err = fmt.Errorf("no %s finding for %s", code, app)
	}
	return err
}

func (w *world) noFinding(code, app string) error {
	f, err := w.findings(code, app)
	if err == nil && len(f) > 0 {
		err = fmt.Errorf("unexpected %s finding for %s: %+v", code, app, f)
	}
	return err
}

func (w *world) findingAbout(code, app, subject string) error {
	f, err := w.findings(code, app)
	if err != nil {
		return err
	}
	for _, x := range f {
		if x.SubjectID == subject {
			return nil
		}
	}
	return fmt.Errorf("no %s finding for %s about %s", code, app, subject)
}

func (w *world) countFindings(n int, code string) error {
	f, err := w.findings(code, "")
	if err == nil && len(f) != n {
		err = fmt.Errorf("%s findings = %d", code, len(f))
	}
	return err
}

func (w *world) push(app, version string) error {
	dir := filepath.Join(fakegithub.Dir(), "IQVO", app, "system", "2.0.5")
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p) //nolint:gosec // a test fixture
		rel, _ := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		return err
	}
	_, _, err = w.svc.PushBundle(ctx, app, version, files, "")
	return err
}

func (w *world) emptyDiff() error {
	d, err := w.svc.Diff(ctx, w.last, "")
	if err != nil {
		return err
	}
	changes := len(d.Applications.Added) + len(d.Applications.Removed) + len(d.Applications.Changed) +
		len(d.EventTypes.Added) + len(d.EventTypes.Removed) + len(d.Relations.Added) + len(d.Relations.Removed) +
		len(d.Findings.Opened) + len(d.Findings.Resolved)
	if changes != 0 {
		return fmt.Errorf("diff = %+v", d)
	}
	return nil
}

func initializeScenario(sc *godog.ScenarioContext) {
	w := &world{}
	sc.After(func(c context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if w.fake != nil {
			w.fake.Close()
		}
		return c, err
	})
	sc.Step(`^the fixture fleet on GitHub$`, w.fleet)
	sc.Step(`^an import is requested and run$`, w.importRun)
	sc.Step(`^GitHub rate-limits every call$`, w.rateLimited)
	sc.Step(`^the latest snapshot is completed$`, w.latestCompleted)
	sc.Step(`^the newest snapshot failed with a reason mentioning "([^"]*)"$`, w.newestFailed)
	sc.Step(`^it was built from the "([^"]*)" source and (\d+) "([^"]*)" and (\d+) "([^"]*)" sources$`, w.builtFrom)
	sc.Step(`^the landscape holds (\d+) catalogued domains plus "([^"]*)" and "([^"]*)"$`, w.domains)
	sc.Step(`^application "([^"]*)" is described at the "([^"]*)" level with version "([^"]*)"$`, w.level)
	sc.Step(`^application "([^"]*)" is described at the "([^"]*)" level$`, w.catalogLevel)
	sc.Step(`^there is a "([^"]*)" "([^"]*)" relation from "([^"]*)" to "([^"]*)"$`, w.relation)
	sc.Step(`^the application graph has an "([^"]*)" edge from "([^"]*)" to "([^"]*)" seen as "([^"]*)"$`, w.edge)
	sc.Step(`^the graph focused on "([^"]*)" at depth (\d+) holds exactly "([^"]*)"$`, w.focused)
	sc.Step(`^the event graph links "([^"]*)" to event type "([^"]*)"$`, w.eventGraph)
	sc.Step(`^changing application "([^"]*)" affects "([^"]*)" at distance (\d+) over "([^"]*)"$`, w.affects)
	sc.Step(`^changing application "([^"]*)" at depth (\d+) does not affect "([^"]*)"$`, w.notAffectedAt)
	sc.Step(`^changing event type "([^"]*)" affects "([^"]*)"$`, w.eventAffects)
	sc.Step(`^there is an? "([^"]*)" finding for "([^"]*)"$`, w.finding)
	sc.Step(`^there is no "([^"]*)" finding for "([^"]*)"$`, w.noFinding)
	sc.Step(`^there is an? "([^"]*)" finding for "([^"]*)" about "([^"]*)"$`, w.findingAbout)
	sc.Step(`^there are (\d+) "([^"]*)" findings$`, w.countFindings)
	sc.Step(`^"([^"]*)" pushes its bundle as version "([^"]*)"$`, w.push)
	sc.Step(`^the diff against the previous snapshot is empty$`, w.emptyDiff)
}

func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{ScenarioInitializer: initializeScenario,
		Options: &godog.Options{Format: "pretty", Paths: []string{"."}, Strict: true, TestingT: t}}
	if suite.Run() != 0 {
		t.Fatal(errors.New("the godog suite failed"))
	}
}
