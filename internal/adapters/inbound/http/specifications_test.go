package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3filter"
)

func init() {
	// the stored YAML media types decode like application/yaml for the contract check
	for _, media := range []string{"application/vnd.oai.openapi", "application/vnd.aai.asyncapi+yaml"} {
		openapi3filter.RegisterBodyDecoder(media, openapi3filter.YamlBodyDecoder)
	}
}

// raw performs a GET, validates the answer against the contract and returns its headers and body.
func (a *api) raw(path string, header map[string]string, wantStatus int) (http.Header, []byte) {
	a.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, a.srv.URL+path, nil)
	if err != nil {
		a.t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		a.t.Fatalf("GET %s = %d, want %d: %s", path, resp.StatusCode, wantStatus, body)
	}
	if resp.StatusCode != http.StatusNotModified {
		a.validate(req, resp, body, nil)
	}
	return resp.Header, body
}

type specList struct {
	Snapshot struct{ ID string }
	Items    []struct {
		System, Service, Interface, Kind, Source, Path, MediaType, SHA256, Integrity string
		Size                                                                         int
		Links                                                                        struct{ Self string }
	}
}

func TestSpecificationsOfASystem(t *testing.T) {
	a := newAPI(t)
	a.call(http.MethodGet, "/v1/systems/warehouse-planning/specifications", nil, nil, http.StatusNotFound, nil)
	id := a.importNow()

	var list specList
	h := a.call(http.MethodGet, "/v1/systems/warehouse-planning/specifications", nil, nil, http.StatusOK, &list)
	if h.Get("Cache-Control") != "no-cache" || !strings.HasPrefix(h.Get("ETag"), `"`) || list.Snapshot.ID != id {
		t.Fatalf("headers %v, snapshot %s", h, list.Snapshot.ID)
	}
	kinds := []string{}
	for _, it := range list.Items {
		kinds = append(kinds, it.Kind+"/"+it.Source+"/"+it.Integrity)
		if it.Size == 0 || len(it.SHA256) != 64 || it.Links.Self != "/v1/systems/warehouse-planning/specifications/"+it.Kind+"?source=bundle" {
			t.Fatalf("item %+v", it)
		}
	}
	if got := strings.Join(kinds, ","); got != "a2a-agent-card/bundle/verified,asyncapi/bundle/verified,"+
		"mcp-primitives/bundle/verified,mcp-server-card/bundle/verified,openapi/bundle/verified" {
		t.Fatalf("documents %s", got)
	}

	a.raw("/v1/systems/warehouse-planning/specifications", map[string]string{"If-None-Match": h.Get("ETag")}, http.StatusNotModified)
	pinned := a.call(http.MethodGet, "/v1/systems/warehouse-planning/specifications?snapshot="+id, nil, nil, http.StatusOK, &list)
	if pinned.Get("Cache-Control") != "public, max-age=31536000, immutable" || !strings.Contains(list.Items[0].Links.Self, "snapshot="+id) {
		t.Fatalf("pinned: %v %s", pinned, list.Items[0].Links.Self)
	}
	a.call(http.MethodGet, "/v1/systems/no-such-system/specifications", nil, nil, http.StatusNotFound, nil)

	ecosystemCopies(t, a)
}

// ecosystemCopies: a system with no bundle answers the ecosystem's copies, each naming its
// service and the interface it describes (ADR 0009).
func ecosystemCopies(t *testing.T, a *api) {
	t.Helper()
	var eco specList
	a.call(http.MethodGet, "/v1/systems/product-master/specifications", nil, nil, http.StatusOK, &eco)
	if len(eco.Items) != 2 || eco.Items[0].Source != "ecosystem" || eco.Items[0].Integrity != "unchecked" || eco.Items[0].Service != "product-master" ||
		eco.Items[0].Interface != "product-master-api" {
		t.Fatalf("ecosystem copies %+v", eco.Items)
	}
}

func TestASpecificationDocumentIsNegotiated(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	want := readFile(t, fakegithubDir()+"/IQVO/warehouse-planning/system/2.0.5/openapi/openapi.yaml")
	const doc = "/v1/systems/warehouse-planning/specifications/openapi"

	h, body := a.raw(doc, nil, http.StatusOK)
	if string(body) != want || h.Get("Content-Type") != "application/vnd.oai.openapi" || h.Get("Vary") != "Accept" ||
		h.Get("Cache-Control") != "no-cache" || !strings.HasPrefix(h.Get("Repr-Digest"), "sha-256=:") ||
		h.Get("Content-Disposition") != `inline; filename="openapi.yaml"` {
		t.Fatalf("stored representation: %v", h)
	}
	etag := h.Get("ETag")
	if len(etag) != 66 {
		t.Fatalf("the ETag is the quoted sha256: %s", etag)
	}
	a.raw(doc, map[string]string{"If-None-Match": `"other", W/` + etag}, http.StatusNotModified)
	a.raw(doc, map[string]string{"If-None-Match": "*"}, http.StatusNotModified)

}

func TestASpecificationDocumentConvertsToJSON(t *testing.T) {
	a := newAPI(t)
	id := a.importNow()
	const doc = "/v1/systems/warehouse-planning/specifications/openapi"
	h, _ := a.raw(doc, nil, http.StatusOK)
	etag := h.Get("ETag")
	h, body := a.raw(doc+"?snapshot="+id, map[string]string{"Accept": "application/json"}, http.StatusOK)
	var asJSON map[string]any
	if err := json.Unmarshal(body, &asJSON); err != nil || asJSON["openapi"] == nil || h.Get("ETag") != strings.TrimSuffix(etag, `"`)+`+json"` ||
		h.Get("Cache-Control") != "public, max-age=31536000, immutable" || h.Get("Repr-Digest") != "" {
		t.Fatalf("converted: %v %v", h, err)
	}
	h, body = a.raw("/v1/systems/warehouse-planning/specifications/a2a-agent-card", map[string]string{"Accept": "application/json"}, http.StatusOK)
	if h.Get("Content-Type") != "application/json" || !json.Valid(body) || h.Get("Repr-Digest") == "" {
		t.Fatalf("a JSON card is served as stored: %v", h)
	}
}

func TestASpecificationDocumentHonoursAcceptRanges(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	want := readFile(t, fakegithubDir()+"/IQVO/warehouse-planning/system/2.0.5/openapi/openapi.yaml")
	const doc = "/v1/systems/warehouse-planning/specifications/openapi"
	h, body := a.raw(doc, map[string]string{"Accept": "text/html, application/yaml;q=0.9, */*;q=0.1"}, http.StatusOK)
	if h.Get("Content-Type") != "application/yaml" || string(body) != want {
		t.Fatalf("yaml alias: %v", h)
	}
	h, _ = a.raw(doc, map[string]string{"Accept": "text/*"}, http.StatusOK)
	if h.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("text: %v", h)
	}
	h, _ = a.raw(doc, map[string]string{"Accept": "application/json;q=0, */*"}, http.StatusOK)
	if h.Get("Content-Type") != "application/vnd.oai.openapi" {
		t.Fatalf("q=0 refuses JSON: %v", h)
	}
	_, body = a.raw(doc, map[string]string{"Accept": "image/png, application/json;q=0"}, http.StatusNotAcceptable)
	if !bytes.Contains(body, []byte(`"code":"not-acceptable"`)) {
		t.Fatalf("406 %s", body)
	}

	h, _ = a.raw("/v1/systems/product-master/specifications/asyncapi?source=ecosystem", nil, http.StatusOK)
	if h.Get("Content-Type") != "application/vnd.aai.asyncapi+yaml" {
		t.Fatalf("ecosystem copy: %v", h)
	}
}

func TestSpecificationProblems(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	for path, code := range map[string]string{
		"/v1/systems/warehouse-planning/specifications/wsdl":                     "invalid-parameter",
		"/v1/systems/warehouse-planning/specifications/openapi?source=git":       "invalid-parameter",
		"/v1/systems/product-master/specifications/a2a-agent-card":               "specification-not-found",
		"/v1/systems/warehouse-planning/specifications/openapi?source=ecosystem": "specification-not-found",
		"/v1/systems/no-such-system/specifications/openapi":                      "system-not-found",
		"/v1/systems/warehouse-planning/specifications/openapi?snapshot=nope":    "snapshot-not-found",
	} {
		status := http.StatusNotFound
		if code == "invalid-parameter" {
			status = http.StatusBadRequest
		}
		_, body := a.raw(path, nil, status)
		if !bytes.Contains(body, []byte(`"code":"`+code+`"`)) {
			t.Errorf("%s: %s, want %s", path, body, code)
		}
	}
}
