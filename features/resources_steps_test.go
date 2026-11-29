package features_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/cucumber/godog"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// registerResourceSteps binds the steps of resources.feature (ADR 0006) to the use cases.
func registerResourceSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the relationships of "([^"/]*)/([^"]*)" are the Resources table of "([^"]*)"$`, w.relationshipsAre)
	sc.Step(`^the impact of "([^"/]*)/([^"]*)" at depth (\d+) is the impact of "([^"]*)" at depth (\d+)$`, w.impactIs)
	sc.Step(`^the services of system "([^"]*)" are "([^"]*)"$`, w.systemServices)
	sc.Step(`^the producers of message "([^"]*)" are "([^"]*)"$`, w.producers)
	sc.Step(`^the versions of message "([^"]*)" are "([^"]*)" with "([^"]*)" the latest$`, w.versions)
	sc.Step(`^walking the messages (\d+) at a time visits every message once, in order$`, w.walkMessages)
	sc.Step(`^listing the systems of scope "([^"]*)" is refused naming "([^"]*)"$`, w.refusedScope)
	sc.Step(`^listing the services of kind "([^"]*)" is refused naming "([^"]*)"$`, w.refusedKind)
}

func (w *world) relationshipsAre(collection, id, target string) error {
	got, err := w.svc.Relationships(ctx, "", collection, id)
	if err != nil {
		return err
	}
	typ, tid, _ := fleet.ParseTarget(target)
	want, err := w.svc.Resources(ctx, "", typ, tid)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(got, want) {
		return fmt.Errorf("relationships of %s/%s differ from the Resources table of %s", collection, id, target)
	}
	return nil
}

func (w *world) impactIs(collection, id string, depth int, target string, depth2 int) error {
	got, err := w.svc.ImpactOf(ctx, "", collection, id, depth)
	if err != nil {
		return err
	}
	want, err := w.svc.Impact(ctx, "", target, depth2)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(got, want) || len(got.Affected) == 0 {
		return fmt.Errorf("impact of %s/%s (%d affected) differs from %s (%d)", collection, id, len(got.Affected), target, len(want.Affected))
	}
	return nil
}

func (w *world) systemServices(id, want string) error {
	l, err := w.svc.SystemServices(ctx, "", id, usecases.ServiceFilter{})
	if err != nil {
		return err
	}
	var got []string
	for _, s := range l.Items {
		got = append(got, s.ID)
	}
	return equal("services of "+id, strings.Join(got, ","), want)
}

func (w *world) producers(id, want string) error {
	p, err := w.svc.MessageProducers(ctx, "", id)
	if err != nil {
		return err
	}
	var got []string
	for _, r := range p.Items {
		got = append(got, r.Key())
	}
	return equal("producers of "+id, strings.Join(got, ","), want)
}

func (w *world) versions(id, want, latest string) error {
	v, err := w.svc.MessageVersions(ctx, "", id)
	if err != nil {
		return err
	}
	var got, latests []string
	for _, x := range v.Items {
		got = append(got, x.Version)
		if x.Latest {
			latests = append(latests, x.Version)
		}
	}
	if err := equal("versions of "+id, strings.Join(got, ","), want); err != nil {
		return err
	}
	return equal("latest of "+id, strings.Join(latests, ","), latest)
}

func (w *world) walkMessages(size int) error {
	all, err := w.svc.ListMessages(ctx, "", usecases.MessageFilter{})
	if err != nil {
		return err
	}
	var seen []string
	cursor := ""
	for {
		p, err := usecases.NewPageRequest(size, cursor)
		if err != nil {
			return err
		}
		page, err := usecases.PageList(all, p)
		if err != nil {
			return err
		}
		if len(page.Items) > size {
			return fmt.Errorf("a page of %d holds %d", size, len(page.Items))
		}
		for _, m := range page.Items {
			seen = append(seen, m.ID)
		}
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	var want []string
	for _, m := range all.Items {
		want = append(want, m.ID)
	}
	return equal("walk", strings.Join(seen, ","), strings.Join(want, ","))
}

func refusedNaming(err error, param string) error {
	var ip *usecases.InvalidParameterError
	if !errors.As(err, &ip) || ip.Name != param {
		return fmt.Errorf("want invalid %s, got %v", param, err)
	}
	return nil
}

func (w *world) refusedScope(scope, param string) error {
	_, err := w.svc.ListSystems(ctx, "", usecases.SystemFilter{Scope: scope})
	return refusedNaming(err, param)
}

func (w *world) refusedKind(kind, param string) error {
	_, err := w.svc.ListServices(ctx, "", usecases.ServiceFilter{Kind: kind})
	return refusedNaming(err, param)
}

func equal(label, got, want string) error {
	if got != want {
		return fmt.Errorf("%s = %q, want %q", label, got, want)
	}
	return nil
}
