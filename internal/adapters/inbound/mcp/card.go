package mcp

import (
	"encoding/json"
	"net/http"
)

// The MCP Server Card (bex.co / SEP-2127 well-known discovery, fleet standard A.3.1): identity,
// remote transport and protocol versions, exactly that field set. MC-3: it lists NO tools,
// resources or prompts (those are discovered at runtime, tools/list), no credentials and no
// in-cluster host. MC-5: its version is MCP_SERVER_VERSION, the same string as serverInfo.version
// and the chart version. apis/mcp/server-card.json is the committed copy (card_test.go).
const (
	// CardName is the card's reverse-DNS name (MC-2).
	CardName = "com.iqvo.platform/iqvo-assets-control"
	// CardPath is where cmd/mcp serves the card (MC-1, RFC 8615).
	CardPath = "/.well-known/mcp-server-card"
	// protocolVersion is the MCP revision the SDK negotiates (MC-4).
	protocolVersion = "2026-07-28"
	// publicURL is the Agent Router URL of this server (ADR 0015), never the Service DNS (MC-4).
	publicURL = "http://localhost:8010/api/mcp/iqvo-assets-control"
)

// Card is the server card document.
type Card struct {
	Name        string     `json:"name"`
	Version     string     `json:"version"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	WebsiteURL  string     `json:"websiteUrl"`
	Repository  Repository `json:"repository"`
	Remotes     []Remote   `json:"remotes"`
}

// Repository is the card's source repository.
type Repository struct {
	URL    string `json:"url"`
	Source string `json:"source"`
}

// Remote is one transport endpoint of the card.
type Remote struct {
	Type             string   `json:"type"`
	URL              string   `json:"url"`
	ProtocolVersions []string `json:"protocolVersions"`
}

// ServerCard is this server's card at version.
func ServerCard(version string) Card {
	return Card{Name: CardName, Version: version, Title: "IQVO Assets Control MCP",
		Description: "Read the design-time architecture of the IQVO fleet in EventCatalog's terms: domains, systems, services, " +
			"messages, channels and flows, who produces and consumes each message, the provenance and evidence of every " +
			"relationship, drift findings and the impact of a change; and request a fresh import of the sources.",
		WebsiteURL: "https://iqvo.github.io/iqvo-assets-control/",
		Repository: Repository{URL: "https://github.com/IQVO/iqvo-assets-control", Source: "github"},
		Remotes:    []Remote{{Type: "streamable-http", URL: publicURL, ProtocolVersions: []string{protocolVersion}}}}
}

// CardHandler serves the card: a plain unauthenticated, cacheable GET (MC-1).
func CardHandler(version string) http.Handler {
	body, _ := json.MarshalIndent(ServerCard(version), "", "  ") // a fixed struct of strings: Marshal cannot fail
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write(append(body, '\n'))
	})
}
