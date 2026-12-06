package features_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cucumber/godog"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// registerExplorerSteps binds the steps of explorer.feature (ADR 0015) to the use cases.
func registerExplorerSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the briefing of "([^"]*)" says "([^"]*)"$`, w.briefingSays)
	sc.Step(`^the briefing of "([^"]*)" lists "([^"]*)" (upstream|downstream)$`, w.briefingLists)
	sc.Step(`^the briefing of "([^"]*)" counts (\d+) dependents within 2 hops$`, w.briefingDependents)
	sc.Step(`^the briefing of "([^"]*)" suggests "([^"]*)"$`, w.briefingSuggests)
	sc.Step(`^"([^"]*)" reaches "([^"]*)" in (\d+) hops through "([^"]*)"$`, w.reaches)
	sc.Step(`^the first hop from "([^"]*)" to "([^"]*)" is "([^"]*)"$`, w.firstHop)
	sc.Step(`^"([^"]*)" does not reach "([^"]*)" within (\d+) hops?$`, w.doesNotReach)
	sc.Step(`^the paths from "([^"]*)" to "([^"]*)" are of kind "([^"]*)"$`, w.pathKind)
	sc.Step(`^integrating "([^"]*)" with "([^"]*)" is already done over "([^"]*)"$`, w.alreadyIntegrated)
	sc.Step(`^the first recommendation for "([^"]*)" integrating with "([^"]*)" starts with "([^"]*)"$`, w.firstRecommendation)
	sc.Step(`^exploring "([^"]*)" with "([^"]*)" is refused with "([^"]*)"$`, w.exploreRefused)
}

func (w *world) briefing(target string) (usecases.BriefingView, error) {
	typ, id, _ := fleet.ParseTarget(target)
	return w.svc.Briefing(ctx, "", typ, id)
}

func (w *world) briefingSays(target, text string) error {
	b, err := w.briefing(target)
	if err != nil {
		return err
	}
	if !strings.Contains(b.Summary, text) {
		return fmt.Errorf("summary %q lacks %q", b.Summary, text)
	}
	return nil
}

func (w *world) briefingLists(target, system, side string) error {
	b, err := w.briefing(target)
	if err != nil {
		return err
	}
	list := b.Downstream
	if side == "upstream" {
		list = b.Upstream
	}
	if !slices.ContainsFunc(list, func(d fleet.DependencySummary) bool { return d.System.ID == system }) {
		return fmt.Errorf("%s of %s = %+v, want %s", side, target, list, system)
	}
	return nil
}

func (w *world) briefingDependents(target string, n int) error {
	b, err := w.briefing(target)
	if err != nil {
		return err
	}
	return equal("dependents of "+target, fmt.Sprint(b.Impact.Dependents), fmt.Sprint(n))
}

func (w *world) briefingSuggests(target, skills string) error {
	b, err := w.briefing(target)
	if err != nil {
		return err
	}
	got := []string{}
	for _, s := range b.Suggestions {
		got = append(got, s.Skill)
	}
	return equal("suggestions of "+target, strings.Join(got, ","), skills)
}

func (w *world) reaches(from, to string, hops int, through string) error {
	p, err := w.svc.Paths(ctx, "", from, to, 0)
	if err != nil {
		return err
	}
	if !p.Connected || len(p.Paths) == 0 || p.Paths[0].Length != hops || p.Paths[0].Hops[0].To.ID != through {
		return fmt.Errorf("paths %s -> %s = %+v", from, to, p)
	}
	return nil
}

func (w *world) firstHop(from, to, direction string) error {
	p, err := w.svc.Paths(ctx, "", from, to, 0)
	if err != nil {
		return err
	}
	if len(p.Paths) == 0 {
		return fmt.Errorf("%s and %s are not connected", from, to)
	}
	return equal("first hop", p.Paths[0].Hops[0].Direction, direction)
}

func (w *world) doesNotReach(from, to string, hops int) error {
	p, err := w.svc.Paths(ctx, "", from, to, hops)
	if err != nil {
		return err
	}
	if p.Connected {
		return fmt.Errorf("%s reaches %s within %d hops: %+v", from, to, hops, p.Paths)
	}
	return nil
}

func (w *world) alreadyIntegrated(consumer, provider, technology string) error {
	o, err := w.svc.IntegrationOptions(ctx, "", provider, consumer)
	if err != nil {
		return err
	}
	if o.Existing == nil || !slices.Contains(o.Existing.Technologies, technology) {
		return fmt.Errorf("existing = %+v, want over %s", o.Existing, technology)
	}
	return nil
}

func (w *world) firstRecommendation(consumer, provider, prefix string) error {
	o, err := w.svc.IntegrationOptions(ctx, "", provider, consumer)
	if err != nil {
		return err
	}
	if len(o.Recommendations) == 0 || !strings.HasPrefix(o.Recommendations[0], prefix) {
		return fmt.Errorf("recommendations = %q, want the first to start with %q", o.Recommendations, prefix)
	}
	return nil
}

// exploreRefused: want is a <resource>-not-found or the name of the refused parameter.
func (w *world) exploreRefused(read, arguments, want string) error {
	args := strings.Fields(arguments)
	var err error
	switch read {
	case "briefing":
		_, err = w.briefing(args[0])
	case "paths":
		_, err = w.svc.Paths(ctx, "", args[0], args[1], 0)
	default:
		consumer := ""
		if len(args) > 1 {
			consumer = args[1]
		}
		_, err = w.svc.IntegrationOptions(ctx, "", args[0], consumer)
	}
	var nf *usecases.NotFoundError
	var ip *usecases.InvalidParameterError
	if errors.As(err, &nf) && nf.Resource+"-not-found" == want || errors.As(err, &ip) && ip.Name == want {
		return nil
	}
	return fmt.Errorf("%s %s answered %v, want %s", read, arguments, err, want)
}

func (w *world) pathKind(from, to, kind string) error {
	p, err := w.svc.Paths(ctx, "", from, to, fleet.MaxHops)
	if err != nil {
		return err
	}
	if len(p.Paths) == 0 {
		return fmt.Errorf("%s and %s are not connected", from, to)
	}
	for _, x := range p.Paths {
		if x.Kind != kind {
			return fmt.Errorf("paths %s -> %s are %q, want %q: %s", from, to, x.Kind, kind, p.Summary)
		}
	}
	if kind == fleet.PathRelated && !strings.HasPrefix(p.Summary, "No dependency chain links") {
		return fmt.Errorf("summary %q does not say no dependency chain links them", p.Summary)
	}
	return nil
}
