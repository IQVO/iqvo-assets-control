package github_test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
)

func chartByApp(charts []landscape.Chart, app string) *landscape.Chart {
	for i := range charts {
		if charts[i].Application == app {
			return &charts[i]
		}
	}
	return nil
}

// TestFetchChartsReadsEveryChartWithThePlatformValues: charts/<repo>/ of each repository that has
// one, at the release tag of its bundle, with the platform value files lowest precedence first.
func TestFetchChartsReadsEveryChartWithThePlatformValues(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	charts, err := client(fake, "").FetchCharts(ctx, map[string]string{"warehouse-planning": "2.0.5"})
	if err != nil {
		t.Fatal(err)
	}
	apps := []string{}
	for _, c := range charts {
		apps = append(apps, c.Application)
	}
	sort.Strings(apps)
	if !reflect.DeepEqual(apps, []string{"slotting-optimization", "warehouse-planning"}) {
		t.Fatalf("charts of %v", apps)
	}
	wp := chartByApp(charts, "warehouse-planning")
	files := []string{}
	for f := range wp.Files {
		files = append(files, f)
	}
	sort.Strings(files)
	if wp.Ref != "v2.0.5" || wp.Commit != fakegithub.Commit("IQVO/warehouse-planning") || wp.Path != "charts/warehouse-planning" ||
		wp.Error != "" || strings.Join(files, ",") != "Chart.yaml,templates/NOTES.txt,templates/_helpers.tpl,templates/agents.yaml,"+
		"templates/deployment.yaml,templates/httproute.yaml,templates/projector.yaml,values.yaml" {
		t.Fatalf("warehouse-planning chart = %s %s %s %q %v", wp.Ref, wp.Commit, wp.Path, wp.Error, files)
	}
	platformValues(t, wp)
	if so := chartByApp(charts, "slotting-optimization"); so.Ref != "develop" || len(so.Values) != 1 {
		t.Fatalf("slotting-optimization = %s %d values", so.Ref, len(so.Values))
	}
}

// platformValues: the platform value files of the chart, lowest precedence first.
func platformValues(t *testing.T, wp *landscape.Chart) {
	t.Helper()
	values := []string{}
	for _, v := range wp.Values {
		values = append(values, v.Repository+"@"+v.Ref+":"+v.Path)
		if v.Commit != fakegithub.Commit("IQVO/warehouse-infra") || len(v.Body) == 0 {
			t.Fatalf("value file %+v", v)
		}
	}
	if !reflect.DeepEqual(values, []string{"IQVO/warehouse-infra@develop:helm-values/_platform.yaml",
		"IQVO/warehouse-infra@develop:helm-values/warehouse-planning.yaml",
		"IQVO/warehouse-infra@develop:helm-values/kind-resources/warehouse-planning.yaml"}) {
		t.Fatalf("values = %v", values)
	}
}

// TestAChartThatCannotBeReadCarriesItsError: a missing platform repository or a failing raw read
// never fails the call; listing the repositories does.
func TestAChartThatCannotBeReadCarriesItsError(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	c := github.New(github.Config{APIBaseURL: fake.URL, RawBaseURL: fake.RawURL(), PlatformRepository: "IQVO/nope"})
	charts, err := c.FetchCharts(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if wp := chartByApp(charts, "warehouse-planning"); !strings.Contains(wp.Error, "platform values: resolve IQVO/nope@develop") {
		t.Fatalf("error = %q", wp.Error)
	}
	broken := httptest.NewServer(http.NotFoundHandler())
	defer broken.Close()
	c = github.New(github.Config{APIBaseURL: fake.URL, RawBaseURL: broken.URL})
	charts, _ = c.FetchCharts(ctx, nil)
	if wp := chartByApp(charts, "warehouse-planning"); !strings.Contains(wp.Error, "charts/warehouse-planning/Chart.yaml") {
		t.Fatalf("raw error = %q", wp.Error)
	}
	fake.RateLimited = true
	if _, err := client(fake, "").FetchCharts(ctx, nil); err == nil {
		t.Fatal("a rate limited listing fails")
	}
}
