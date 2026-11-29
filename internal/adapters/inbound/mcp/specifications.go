package mcp

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// maxSpecificationText caps the JSON text get_specification hands the model (128 KiB); the REST
// resource serves the whole document. A var only so a test can lower it.
var maxSpecificationText = 128 << 10

// specificationURISuffix and specificationURITemplate are the specification resource template.
const (
	specificationURISuffix   = "/specifications/"
	specificationURITemplate = systemURIPrefix + "{systemId}" + specificationURISuffix + "{kind}"
)

type listSpecificationsInput struct {
	SystemID string `json:"system_id" jsonschema:"the system id (the repository name), e.g. inventory-storage"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type getSpecificationInput struct {
	SystemID string `json:"system_id" jsonschema:"the system id (the repository name), e.g. inventory-storage"`
	Kind     string `json:"kind" jsonschema:"the document kind: openapi, asyncapi, mcp-server-card, mcp-primitives or a2a-agent-card"`
	Source   string `json:"source,omitempty" jsonschema:"optional: bundle (the System Assets bundle, the default when it declares one) or ecosystem (the EventCatalog copy)"`
	Path     string `json:"path,omitempty" jsonschema:"optional: the exact path list_specifications names, when a system has several documents of one kind"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

// specificationItem is one listed document with the resource URI that reads it.
type specificationItem struct {
	fleet.SpecificationRef
	URI string `json:"uri"`
}

type specificationsPayload struct {
	Snapshot usecases.SnapshotRef `json:"snapshot"`
	Items    []specificationItem  `json:"items"`
}

// specificationPayload answers get_specification: the document as JSON text, capped.
type specificationPayload struct {
	Snapshot      usecases.SnapshotRef   `json:"snapshot"`
	Specification fleet.SpecificationRef `json:"specification"`
	// Document is the document as JSON text (YAML converted); cut at the cap when Truncated.
	Document  string `json:"document"`
	Truncated bool   `json:"truncated"`
	Notice    string `json:"notice,omitempty"`
}

// registerSpecificationTools adds the two specification reads (L1, read-only).
func (d Deps) registerSpecificationTools(server *mcp.Server) {
	closedWorld := false
	addTool(server, &mcp.Tool{Name: "list_specifications",
		Description: "List the specification documents of a system: its OpenAPI, AsyncAPI, MCP server card, MCP primitives and " +
			"A2A agent card, each with source (bundle = declared in its System Assets bundle, ecosystem = the EventCatalog " +
			"copy), path, version, media type, sha256, size and integrity against the bundle's SHA256SUMS (verified, " +
			"mismatch, unlisted, unchecked). An unknown id fails with system-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.listSpecifications)
	addTool(server, &mcp.Tool{Name: "get_specification",
		Description: "Read one specification document of a system as JSON text (YAML converted): kind openapi, asyncapi, " +
			"mcp-server-card, mcp-primitives or a2a-agent-card; source bundle (default) or ecosystem. A document over " +
			"128 KiB is cut, with truncated true and a notice naming the REST resource that serves it whole. An unknown " +
			"kind or source is invalid-parameter; a system without that document fails with specification-not-found. " +
			"Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getSpecification)
}

func (d Deps) listSpecifications(ctx context.Context, in listSpecificationsInput) (specificationsPayload, error) {
	sel, id, err := selectorAndID(in.Snapshot, "system_id", in.SystemID)
	if err != nil {
		return specificationsPayload{}, err
	}
	list, err := d.Reads.ListSpecifications(ctx, sel, id)
	if err != nil {
		return specificationsPayload{}, mapError(ctx, err)
	}
	out := specificationsPayload{Snapshot: list.Snapshot, Items: make([]specificationItem, 0, len(list.Items))}
	for _, r := range list.Items {
		out.Items = append(out.Items, specificationItem{SpecificationRef: r, URI: systemURIPrefix + r.System + specificationURISuffix + r.Kind})
	}
	return out, nil
}

func (d Deps) getSpecification(ctx context.Context, in getSpecificationInput) (specificationPayload, error) {
	sel, id, err := selectorAndID(in.Snapshot, "system_id", in.SystemID)
	if err != nil {
		return specificationPayload{}, err
	}
	q := usecases.SpecificationQuery{Kind: strings.TrimSpace(in.Kind), Source: strings.TrimSpace(in.Source), Path: strings.TrimSpace(in.Path)}
	if q.Kind == "" {
		return specificationPayload{}, invalid("kind", "is required")
	}
	if err := optionalID("path", q.Path); err != nil {
		return specificationPayload{}, err
	}
	doc, text, err := d.specificationJSON(ctx, sel, id, q)
	if err != nil {
		return specificationPayload{}, err
	}
	out := specificationPayload{Snapshot: doc.Snapshot, Specification: doc.Ref, Document: string(text)}
	if len(text) > maxSpecificationText {
		cut := maxSpecificationText
		for cut > 0 && !utf8.RuneStart(text[cut]) { // never split a character
			cut--
		}
		out.Document, out.Truncated = string(text[:cut]), true
		out.Notice = "truncated: the first " + strconv.Itoa(maxSpecificationText) + " of " + strconv.Itoa(len(text)) +
			" bytes of JSON text (not valid JSON on its own); GET /v1/systems/" + id + "/specifications/" + q.Kind +
			" (REST) or the resource " + systemURIPrefix + id + specificationURISuffix + q.Kind + " serves the whole document"
	}
	return out, nil
}

// specificationJSON reads a document and converts it to JSON text, errors mapped to tool errors.
func (d Deps) specificationJSON(ctx context.Context, sel, id string, q usecases.SpecificationQuery) (usecases.SpecificationDocument, []byte, error) {
	doc, err := d.Reads.GetSpecification(ctx, sel, id, q)
	if err != nil {
		return usecases.SpecificationDocument{}, nil, mapError(ctx, err)
	}
	text, err := usecases.SpecificationJSON(doc.Content, doc.Ref.MediaType)
	if err != nil {
		return usecases.SpecificationDocument{}, nil, mapError(ctx, err)
	}
	return doc, text, nil
}

// registerSpecificationResource adds the specification resource template: the whole document of
// the latest snapshot as JSON (a read; resources cannot write).
func (d Deps) registerSpecificationResource(server *mcp.Server) {
	server.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: specificationURITemplate,
		Name:        "specification",
		Description: "One specification document of a system in the latest snapshot, as JSON (what get_specification answers, whole): " +
			"kind openapi, asyncapi, mcp-server-card, mcp-primitives or a2a-agent-card, from the bundle when it declares one.",
		MIMEType: mimeTypeJSON,
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		id, kind, ok := parseSpecificationURI(req.Params.URI)
		if !ok {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		doc, err := d.Reads.GetSpecification(ctx, usecases.Latest, id, usecases.SpecificationQuery{Kind: kind})
		var nf *usecases.NotFoundError
		var ip *usecases.InvalidParameterError
		if errors.As(err, &nf) || errors.As(err, &ip) || errors.Is(err, usecases.ErrSnapshotNotFound) {
			return nil, resourceNotFound(req.Params.URI, mapError(ctx, err))
		}
		if err != nil {
			return nil, mapError(ctx, err)
		}
		text, err := usecases.SpecificationJSON(doc.Content, doc.Ref.MediaType)
		if err != nil {
			return nil, mapError(ctx, err)
		}
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: req.Params.URI, MIMEType: mimeTypeJSON, Text: string(text)}}}, nil
	})
}

// parseSpecificationURI reads <systemId> and <kind> off
// iqvo-assets-control://systems/<id>/specifications/<kind>.
func parseSpecificationURI(uri string) (id, kind string, ok bool) {
	rest, found := strings.CutPrefix(uri, systemURIPrefix)
	if !found {
		return "", "", false
	}
	id, kind, found = strings.Cut(rest, specificationURISuffix)
	if !found || id == "" || kind == "" || strings.Contains(id, "/") || strings.Contains(kind, "/") ||
		optionalID("systemId", id) != nil || optionalID("kind", kind) != nil {
		return "", "", false
	}
	return id, kind, true
}
