package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// mimeTypeJSON is the MIME type of every resource this server serves.
const mimeTypeJSON = "application/json"

// systemURIPrefix and systemURITemplate are the ONE resource template this server offers (Agentic
// Standard v2, AS-3): a system of the latest snapshot, loadable without a tool call.
const (
	systemURIPrefix   = "iqvo-assets-control://systems/"
	systemURITemplate = systemURIPrefix + "{systemId}"
)

// registerResources adds the system and specification resource templates (reads; resources
// cannot write).
func (d Deps) registerResources(server *mcp.Server) {
	d.registerSpecificationResource(server)
	server.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: systemURITemplate,
		Name:        "system",
		Description: "One system of the latest snapshot (what get_system answers): domain, scope, owners, services and the systems it depends on and that depend on it.",
		MIMEType:    mimeTypeJSON,
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		id, ok := parseSystemURI(req.Params.URI)
		if !ok {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		s, err := d.Reads.GetSystem(ctx, usecases.Latest, id)
		var nf *usecases.NotFoundError
		if errors.As(err, &nf) || errors.Is(err, usecases.ErrSnapshotNotFound) {
			return nil, resourceNotFound(req.Params.URI, mapError(ctx, err))
		}
		if err != nil {
			return nil, mapError(ctx, err)
		}
		encoded, err := json.Marshal(s)
		if err != nil {
			return nil, mapError(ctx, err)
		}
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: req.Params.URI, MIMEType: mimeTypeJSON, Text: string(encoded)}}}, nil
	})
}

// parseSystemURI reads <systemId> off iqvo-assets-control://systems/<id>.
func parseSystemURI(uri string) (id string, ok bool) {
	rest, found := strings.CutPrefix(uri, systemURIPrefix)
	if !found || rest == "" || strings.Contains(rest, "/") || optionalID("systemId", rest) != nil {
		return "", false
	}
	return rest, true
}

// resourceNotFound is the protocol's resource-not-found for uri, its message keeping the REST slug
// (system-not-found, snapshot-not-found) so both surfaces share one vocabulary.
func resourceNotFound(uri string, slugged error) error {
	nf := mcp.ResourceNotFoundError(uri)
	var werr *jsonrpc.Error
	if errors.As(nf, &werr) {
		werr.Message = slugged.Error()
	}
	return nf
}
