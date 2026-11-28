// Package github is the outbound adapter that reads every import source from GitHub over HTTPS
// (ADR 0002): the ecosystem tarball (catalog.contexts.mjs evaluated with goja, spec copies), each
// repository's highest SemVer `system/<version>/` bundle and its contracts/pinned.json, every one
// resolved to a commit SHA. GITHUB_TOKEN is optional.
package github

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Decoder decodes YAML and JSON documents into landscape.Doc. It implements ports.DocumentDecoder.
type Decoder struct{}

// Decode decodes content by the extension of name (.json is JSON, anything else YAML) into an
// object whose nested objects are map[string]any (YAML integer keys such as response codes
// become strings).
func (Decoder) Decode(name string, content []byte) (landscape.Doc, error) {
	var raw any
	if strings.EqualFold(path.Ext(name), ".json") {
		dec := json.NewDecoder(bytes.NewReader(content))
		dec.UseNumber()
		if err := dec.Decode(&raw); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	} else if err := yaml.Unmarshal(content, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	doc, ok := normalize(raw).(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: the document is not an object", name)
	}
	return doc, nil
}

// normalize turns map[any]any into map[string]any recursively and json.Number into float64 or
// int64 so the document is plain JSON-compatible data.
func normalize(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			t[k] = normalize(e)
		}
		return t
	case map[any]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[fmt.Sprint(k)] = normalize(e)
		}
		return out
	case []any:
		for i, e := range t {
			t[i] = normalize(e)
		}
		return t
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
		f, _ := t.Float64()
		return f
	}
	return v
}
