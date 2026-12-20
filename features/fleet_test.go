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
	"strconv"
	"strings"
	"testing"

	"github.com/cucumber/godog"

	"github.com/IQVO/iqvo-assets-control/config"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/helm"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
)

var ctx = context.Background()

// world is one scenario: the use cases over the memory double, fed by the real GitHub adapter
// talking to the fixture fake.
type world struct {
	fake *fakegithub.Server
	svc  *usecases.Service
	// store is the scenario's snapshot store (the MCP refresh tool's import queue writes to it).
	store *memory.Store
	last  string
	// msg is the message the previous step talked about.
	msg fleet.Message
}

func (w *world) fleet() error {
	w.fake = fakegithub.New(fakegithub.Dir())
	reg, err := appconfig.Parse(config.Applications)
	if err != nil {
		return err
	}
	store := memory.NewStore()
	w.store = store
	gh := github.New(github.Config{APIBaseURL: w.fake.URL, RawBaseURL: w.fake.RawURL()})
	w.svc, err = usecases.New(usecases.DefaultConfig(), usecases.Deps{Snapshots: store, Models: store,
		Fetcher: gh, Charts: gh, Decisions: gh, Renderer: helm.Renderer{}, Registry: reg,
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
	if v.Stats == nil || v.Stats.Systems == 0 {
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

func (w *world) domains(n int, a, b string) error {
	l, err := w.svc.ListDomains(ctx, "")
	if err != nil {
		return err
	}
	var ids []string
	for _, d := range l.Items {
		ids = append(ids, d.ID)
	}
	if len(ids) != n || !slices.Contains(ids, a) || !slices.Contains(ids, b) {
		return fmt.Errorf("domains = %v", ids)
	}
	return nil
}

func (w *world) level(id, level, version string) error {
	s, err := w.svc.GetSystem(ctx, "", id)
	if err != nil {
		return err
	}
	if s.Standard != (landscape.Standard{Level: level, BundleVersion: version}) {
		return fmt.Errorf("standard = %+v", s.Standard)
	}
	return nil
}

func (w *world) catalogLevel(id, level string) error { return w.level(id, level, "") }

func (w *world) contains(id, services string) error {
	s, err := w.svc.GetSystem(ctx, "", id)
	if err != nil {
		return err
	}
	var got []string
	for _, r := range s.Services {
		got = append(got, r.ID)
	}
	if strings.Join(got, ",") != services {
		return fmt.Errorf("services of %s = %v", id, got)
	}
	return nil
}

func (w *world) serviceKinds(a, kindA, b, kindB string) error {
	for id, kind := range map[string]string{a: kindA, b: kindB} {
		s, err := w.svc.GetService(ctx, "", id)
		if err != nil {
			return err
		}
		if s.Kind != kind {
			return fmt.Errorf("service %s is %s", id, s.Kind)
		}
	}
	return nil
}

func (w *world) catalogPage(id, url string) error {
	s, err := w.svc.GetService(ctx, "", id)
	if err == nil && s.CatalogURL != url {
		err = fmt.Errorf("catalogUrl = %s", s.CatalogURL)
	}
	return err
}

func (w *world) interfaces(id, want string) error {
	l, err := w.svc.ServiceInterfaces(ctx, "", id)
	if err != nil {
		return err
	}
	got := []string{}
	for _, i := range l.Items {
		got = append(got, i.ID+":"+i.Kind)
	}
	if strings.Join(got, ",") != want {
		return fmt.Errorf("interfaces of %s = %v", id, got)
	}
	return nil
}

func (w *world) containers(id, want string) error {
	l, err := w.svc.ServiceContainers(ctx, "", id, usecases.ContainerFilter{})
	if err != nil {
		return err
	}
	got := []string{}
	for _, c := range l.Items {
		got = append(got, c.ID+":"+c.Kind)
	}
	if strings.Join(got, ",") != want {
		return fmt.Errorf("containers of %s = %v", id, got)
	}
	return nil
}

func (w *world) serves(id, want string) error {
	c, err := w.svc.GetContainer(ctx, "", id)
	if err == nil && strings.Join(c.Serves, ",") != want {
		err = fmt.Errorf("%s serves %v", id, c.Serves)
	}
	return err
}

func (w *world) byMethod(service, method, kind string) error {
	l, err := w.svc.ListMessages(ctx, "", usecases.MessageFilter{Service: service})
	if err != nil {
		return err
	}
	n := 0
	for _, m := range l.Items {
		if m.HTTP != nil && m.HTTP.Method == method {
			n++
			if m.Kind != kind {
				return fmt.Errorf("%s (%s) is a %s", m.ID, method, m.Kind)
			}
		}
	}
	if n == 0 {
		return fmt.Errorf("no %s message on %s", method, service)
	}
	return nil
}

func (w *world) filedAs(id, kind, catalogKind string) error {
	m, err := w.svc.GetMessage(ctx, "", id, "")
	if err == nil && (m.Kind != kind || m.CatalogKind != catalogKind) {
		err = fmt.Errorf("%s: kind %s, catalogKind %s", id, m.Kind, m.CatalogKind)
	}
	return err
}

func (w *world) catalogIdentity(id, catalogID, versions string) error {
	m, err := w.svc.GetMessage(ctx, "", id, "")
	if err != nil {
		return err
	}
	w.msg = m
	if m.CatalogID != catalogID || strings.Join(m.Versions, ",") != versions {
		return fmt.Errorf("%s: catalogId %s, versions %v", id, m.CatalogID, m.Versions)
	}
	return nil
}

func (w *world) travelsOn(channels string) error {
	var got []string
	for _, c := range w.msg.Channels {
		got = append(got, c.ID)
	}
	if strings.Join(got, ",") != channels {
		return fmt.Errorf("channels = %v", got)
	}
	return nil
}

// relationship finds an outbound row of the Resources table of from: a service's sends are its
// "Produces" rows, a message's receivers its "Consumes" rows.
func (w *world) relationship(label, from, to, provenance string) error {
	t, id, _ := fleet.ParseTarget(from)
	r, err := w.svc.Resources(ctx, "", t, id)
	if err != nil {
		return err
	}
	for _, row := range r.Items {
		if row.Resource.Key() == to && row.Relationship == label && row.Direction == fleet.Outbound {
			if strings.Join(row.Provenance, ",") != provenance {
				return fmt.Errorf("%s %s %s seen as %v", from, label, to, row.Provenance)
			}
			return nil
		}
	}
	return fmt.Errorf("no %q row from %s to %s in %v", label, from, to, r.Items)
}

func (w *world) sends(from, to, provenance string) error {
	return w.relationship("Produces", from, to, provenance)
}

func (w *world) receivedBy(msg, svc, provenance string) error {
	return w.relationship("Consumes", msg, svc, provenance)
}

func (w *world) dependsOn(from, to, provenance string) error {
	s, err := w.svc.GetSystem(ctx, "", from)
	if err != nil {
		return err
	}
	for _, d := range s.DependsOn {
		if d.System.ID == to {
			if strings.Join(d.Provenance, ",") != provenance {
				return fmt.Errorf("%s depends on %s seen as %v", from, to, d.Provenance)
			}
			return nil
		}
	}
	return fmt.Errorf("%s does not depend on %s", from, to)
}

func (w *world) resources(key string, table *godog.Table) error {
	t, id, _ := fleet.ParseTarget(key)
	r, err := w.svc.Resources(ctx, "", t, id)
	if err != nil {
		return err
	}
	var got, want []string
	for _, row := range r.Items {
		got = append(got, row.Relationship+"|"+row.Direction+"|"+row.Resource.Key())
	}
	for _, row := range table.Rows[1:] {
		want = append(want, row.Cells[0].Value+"|"+row.Cells[1].Value+"|"+row.Cells[2].Value)
	}
	if !slices.Equal(got, want) {
		return fmt.Errorf("resources of %s:\n got %v\nwant %v", key, got, want)
	}
	return nil
}

func (w *world) lensEdge(lens string, detail int, typ, from, to string) error {
	g, err := w.svc.Graph(ctx, "", usecases.GraphParams{Lens: lens, Detail: fmt.Sprint(detail)})
	if err != nil {
		return err
	}
	for _, e := range g.Edges {
		if e.Type == typ && e.From == from && e.To == to {
			return nil
		}
	}
	return fmt.Errorf("no %s edge %s -> %s on the %s lens", typ, from, to, lens)
}

func (w *world) lensFocus(lens, focus, node, breadcrumb string) error {
	g, err := w.svc.Graph(ctx, "", usecases.GraphParams{Lens: lens, Focus: focus})
	if err != nil {
		return err
	}
	var crumbs []string
	for _, r := range g.Breadcrumb {
		crumbs = append(crumbs, r.Key())
	}
	if strings.Join(crumbs, ",") != breadcrumb {
		return fmt.Errorf("breadcrumb = %v", crumbs)
	}
	for _, n := range g.Nodes {
		if n.ID == node {
			return nil
		}
	}
	return fmt.Errorf("%s is not shown around %s", node, focus)
}

func (w *world) onlyDomains(lens string) error {
	g, err := w.svc.Graph(ctx, "", usecases.GraphParams{Lens: lens})
	if err != nil {
		return err
	}
	for _, n := range g.Nodes {
		if n.Ref.Type != fleet.TypeDomain && n.Ref.Type != fleet.TypeSubdomain {
			return fmt.Errorf("the %s lens shows %s", lens, n.ID)
		}
	}
	if len(g.Nodes) == 0 {
		return errors.New("no domain shown")
	}
	return nil
}

func (w *world) contextMap(system, other, side, label string) error {
	cm, err := w.svc.ContextMap(ctx, "", system)
	if err != nil {
		return err
	}
	rels := cm.Downstream
	if side == "upstream" {
		rels = cm.Upstream
	}
	for _, r := range rels {
		if r.System.ID == other && (label == "" || r.Label == label) {
			return nil
		}
	}
	return fmt.Errorf("%s is not %s of %s (%s)", other, side, system, label)
}

func (w *world) downstream(system, other string) error {
	return w.contextMap(system, other, "downstream", "")
}

func (w *world) upstream(system, other, label string) error {
	return w.contextMap(system, other, "upstream", label)
}

func (w *world) impact(target string, depth int) ([]fleet.Affected, error) {
	im, err := w.svc.Impact(ctx, "", target, depth)
	return im.Affected, err
}

func (w *world) affects(target, other string, distance int, technology string) error {
	affected, err := w.impact(target, 3)
	if err != nil {
		return err
	}
	for _, a := range affected {
		if a.Resource.ID == other {
			if a.Distance != distance || !slices.Contains(a.Technologies, technology) {
				return fmt.Errorf("%s at %d over %v", other, a.Distance, a.Technologies)
			}
			return nil
		}
	}
	return fmt.Errorf("%s is not affected by %s", other, target)
}

func (w *world) notAffectedAt(target string, depth int, other string) error {
	affected, err := w.impact(target, depth)
	if err != nil {
		return err
	}
	for _, a := range affected {
		if a.Resource.ID == other {
			return fmt.Errorf("%s is affected at depth %d", other, depth)
		}
	}
	return nil
}

func (w *world) derivedFlows(n int) error {
	l, err := w.svc.ListFlows(ctx, "")
	if err != nil {
		return err
	}
	got := 0
	for _, f := range l.Items {
		if f.Source == "derived" {
			got++
		}
	}
	if got != n {
		return fmt.Errorf("derived flows = %d", got)
	}
	return nil
}

func (w *world) flowSteps(id string, steps, systems int) error {
	f, err := w.svc.GetFlow(ctx, "", id)
	if err == nil && (len(f.Steps) != steps || len(f.Systems) != systems) {
		err = fmt.Errorf("flow %s: %d steps, %d systems", id, len(f.Steps), len(f.Systems))
	}
	return err
}

// flowStep: the flow has a step with that business-language title and that many next steps.
func (w *world) flowStep(id, title, next string) error {
	f, err := w.svc.GetFlow(ctx, "", id)
	if err != nil {
		return err
	}
	var titles []string
	for _, s := range f.Steps {
		if s.Title == title {
			if got := strconv.Itoa(len(s.Next)); got != next && (next != "" || got != "0") {
				return fmt.Errorf("step %q leads to %s steps", title, got)
			}
			return nil
		}
		titles = append(titles, s.Title)
	}
	return fmt.Errorf("flow %s has no step %q: %q", id, title, titles)
}

func (w *world) findings(code, subject string) ([]fleet.Finding, error) {
	l, err := w.svc.ListFindings(ctx, "", usecases.FindingFilter{Code: code})
	var out []fleet.Finding
	for _, f := range l.Items {
		if subject == "" || f.Subject.Key() == subject {
			out = append(out, f)
		}
	}
	return out, err
}

func (w *world) finding(code, subject string) error {
	f, err := w.findings(code, subject)
	if err == nil && len(f) == 0 {
		err = fmt.Errorf("no %s finding about %s", code, subject)
	}
	return err
}

func (w *world) noFinding(code, subject string) error {
	f, err := w.findings(code, subject)
	if err == nil && len(f) != 0 {
		err = fmt.Errorf("%s finding about %s: %s", code, subject, f[0].Message)
	}
	return err
}

func (w *world) exactlyOne(n int, code, subject string) error {
	f, err := w.findings(code, "")
	if err == nil && (len(f) != n || f[0].Subject.Key() != subject) {
		err = fmt.Errorf("%s findings = %v", code, f)
	}
	return err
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
	changes := len(d.Relationships.Added) + len(d.Relationships.Removed) + len(d.Findings.Opened) + len(d.Findings.Resolved)
	for _, c := range []fleet.Changes{d.Domains, d.Systems, d.Services, d.Messages, d.Channels, d.Flows} {
		changes += len(c.Added) + len(c.Removed) + len(c.Changed)
	}
	if changes != 0 {
		return fmt.Errorf("diff = %+v", d)
	}
	return nil
}

func steps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the fixture fleet on GitHub$`, w.fleet)
	sc.Step(`^an import is requested and run$`, w.importRun)
	sc.Step(`^GitHub rate-limits every call$`, w.rateLimited)
	sc.Step(`^the latest snapshot is completed$`, w.latestCompleted)
	sc.Step(`^the newest snapshot failed with a reason mentioning "([^"]*)"$`, w.newestFailed)
	sc.Step(`^it was built from the "([^"]*)" source and (\d+) "([^"]*)" and (\d+) "([^"]*)" sources$`, w.builtFrom)
	sc.Step(`^the snapshot holds (\d+) domains, among them "([^"]*)" and "([^"]*)"$`, w.domains)
	sc.Step(`^system "([^"]*)" is described at the "([^"]*)" level with version "([^"]*)"$`, w.level)
	sc.Step(`^system "([^"]*)" is described at the "([^"]*)" level$`, w.catalogLevel)
	sc.Step(`^system "([^"]*)" contains the services "([^"]*)"$`, w.contains)
	sc.Step(`^service "([^"]*)" is of kind "([^"]*)" and service "([^"]*)" of kind "([^"]*)"$`, w.serviceKinds)
	sc.Step(`^service "([^"]*)" links to the catalog page "([^"]*)"$`, w.catalogPage)
	sc.Step(`^service "([^"]*)" has the interfaces "([^"]*)"$`, w.interfaces)
	sc.Step(`^service "([^"]*)" runs the containers "([^"]*)"$`, w.containers)
	sc.Step(`^container "([^"]*)" serves "([^"]*)"$`, w.serves)
	sc.Step(`^every message of service "([^"]*)" with method "([^"]*)" is a "([^"]*)"$`, w.byMethod)
	sc.Step(`^message "([^"]*)" is a "([^"]*)" the catalog files as a "([^"]*)"$`, w.filedAs)
	sc.Step(`^there is exactly (\d+) "([^"]*)" finding, about "([^"]*)"$`, w.exactlyOne)
	sc.Step(`^message "([^"]*)" has the catalog id "([^"]*)" and the versions "([^"]*)"$`, w.catalogIdentity)
	sc.Step(`^it travels on the channels "([^"]*)"$`, w.travelsOn)
	sc.Step(`^"([^"]*)" sends "([^"]*)" seen as "([^"]*)"$`, w.sends)
	sc.Step(`^"([^"]*)" is received by "([^"]*)" seen as "([^"]*)"$`, w.receivedBy)
	sc.Step(`^system "([^"]*)" depends on "([^"]*)" seen as "([^"]*)"$`, w.dependsOn)
	sc.Step(`^the resources of "([^"]*)" are$`, w.resources)
}

func moreSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the "([^"]*)" lens at detail (\d+) has a "([^"]*)" edge from "([^"]*)" to "([^"]*)"$`, w.lensEdge)
	sc.Step(`^the "([^"]*)" lens focused on "([^"]*)" shows "([^"]*)" under the breadcrumb "([^"]*)"$`, w.lensFocus)
	sc.Step(`^the "([^"]*)" lens shows only domains$`, w.onlyDomains)
	sc.Step(`^the context map of "([^"]*)" has "([^"]*)" downstream$`, w.downstream)
	sc.Step(`^the context map of "([^"]*)" has "([^"]*)" upstream labelled "([^"]*)"$`, w.upstream)
	sc.Step(`^changing "([^"]*)" affects "([^"]*)" at distance (\d+) over "([^"]*)"$`, w.affects)
	sc.Step(`^changing "([^"]*)" at depth (\d+) does not affect "([^"]*)"$`, w.notAffectedAt)
	sc.Step(`^there are (\d+) flows derived from the bundles$`, w.derivedFlows)
	sc.Step(`^flow "([^"]*)" has (\d+) steps across (\d+) systems?$`, w.flowSteps)
	sc.Step(`^flow "([^"]*)" has the step "([^"]*)" leading (?:to (\d+) steps?|nowhere)$`, w.flowStep)
	sc.Step(`^there is an? "([^"]*)" finding about "([^"]*)"$`, w.finding)
	sc.Step(`^there is no "([^"]*)" finding about "([^"]*)"$`, w.noFinding)
	sc.Step(`^there are (\d+) "([^"]*)" findings$`, w.countFindings)
	sc.Step(`^"([^"]*)" pushes its bundle as version "([^"]*)"$`, w.push)
	sc.Step(`^the diff against the previous snapshot is empty$`, w.emptyDiff)
}

func initializeScenario(sc *godog.ScenarioContext) {
	w := &world{}
	sc.After(func(c context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if w.fake != nil {
			w.fake.Close()
		}
		return c, err
	})
	steps(sc, w)
	moreSteps(sc, w)
	registerMCPSteps(sc, w)
	registerResourceSteps(sc, w)
	registerExplorerSteps(sc, w)
}

func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{ScenarioInitializer: initializeScenario,
		Options: &godog.Options{Format: "pretty", Paths: []string{"."}, Strict: true, TestingT: t}}
	if suite.Run() != 0 {
		t.Fatal(errors.New("the godog suite failed"))
	}
}
