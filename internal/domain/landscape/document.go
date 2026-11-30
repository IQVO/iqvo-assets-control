package landscape

import (
	"regexp"
	"sort"
	"strings"
)

// Doc is a decoded YAML or JSON document: objects are map[string]any, arrays []any.
type Doc = map[string]any

// typeRE is the CloudEvents type shape the ecosystem orphan sensor accepts
// (scripts/check-orphan-events.mjs TYPE_RE): org, sub, context segment, entity, event, plus the
// fleet standard's breaking-version suffix (`.v2`, `.v3`, ...: a new type published next to the
// old one, never a mutation; event-standard-cloudevents.md). The suffix is part of the type (it
// is the message's id) and not part of the event's name.
var typeRE = regexp.MustCompile(`^com\.(warehouse|retailnetwork)\.([a-z-]+)\.([a-z-]+)\.([a-zA-Z]+)\.([A-Z][A-Za-z0-9]+)(\.v[0-9]+)?$`)

// TypeParts splits a CloudEvents type into its context segment, entity and event name; a
// versioned type (`...networkorder.NetworkOrderAcknowledged.v2`) is the event
// `NetworkOrderAcknowledged`, the same way the catalog files it under the unsuffixed page.
func TypeParts(t string) (segment, entity, name string, ok bool) {
	m := typeRE.FindStringSubmatch(t)
	if m == nil {
		return "", "", "", false
	}
	return m[3], m[4], m[5], true
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func obj(v any) Doc {
	d, _ := v.(map[string]any)
	return d
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func strs(v any) []string {
	var out []string
	for _, e := range list(v) {
		if s, ok := e.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func sortedKeys(d Doc) []string {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// resolveRef resolves a local `#/a/b` JSON pointer in doc.
func resolveRef(doc Doc, ref string) (any, bool) {
	if !strings.HasPrefix(ref, "#/") {
		return nil, false
	}
	var node any = doc
	for _, part := range strings.Split(ref[2:], "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		m, ok := node.(map[string]any)
		if !ok {
			return nil, false
		}
		node, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return node, true
}

// deref returns the object a `$ref` points to, or the object itself.
func deref(doc Doc, v any) Doc {
	o := obj(v)
	if ref, ok := o["$ref"].(string); ok {
		r, _ := resolveRef(doc, ref)
		return obj(r)
	}
	return o
}

// structuralTypes returns the CloudEvents types found in STRUCTURAL positions of node only:
// `type: <literal>`, `type: {const}` and `type: {enum}`; description, summary and title are
// skipped and every local $ref is followed once (mirrors structuralTypes in the orphan sensor).
func structuralTypes(node any, doc Doc) []string {
	w := typeWalker{doc: doc, found: map[string]bool{}, seen: map[string]bool{}}
	w.walk(node)
	return setToSorted(w.found)
}

type typeWalker struct {
	doc   Doc
	found map[string]bool
	seen  map[string]bool
}

func (w *typeWalker) walk(n any) {
	switch v := n.(type) {
	case []any:
		for _, e := range v {
			w.walk(e)
		}
	case map[string]any:
		w.walkObject(v)
	}
}

func (w *typeWalker) walkObject(v map[string]any) {
	if ref, ok := v["$ref"].(string); ok {
		if w.seen[ref] {
			return
		}
		w.seen[ref] = true
		r, _ := resolveRef(w.doc, ref)
		w.walk(r)
		return
	}
	for _, key := range sortedKeys(v) {
		if key == "description" || key == "summary" || key == "title" {
			continue
		}
		if key == "type" {
			collectTypeValue(v[key], w.found)
		}
		w.walk(v[key])
	}
}

func collectTypeValue(value any, found map[string]bool) {
	if s, ok := value.(string); ok && typeRE.MatchString(s) {
		found[s] = true
		return
	}
	o := obj(value)
	if c, ok := o["const"].(string); ok && typeRE.MatchString(c) {
		found[c] = true
	}
	for _, e := range strs(o["enum"]) {
		if typeRE.MatchString(e) {
			found[e] = true
		}
	}
}

// channelMessages returns the message objects declared on a channel, refs resolved: AsyncAPI 2.6
// hangs them off publish/subscribe `.message` (single or oneOf), AsyncAPI 3 off `messages`.
func channelMessages(body Doc, doc Doc) []Doc {
	var out []Doc
	var push func(m any)
	push = func(m any) {
		o := obj(m)
		if o == nil {
			return
		}
		if ref, ok := o["$ref"].(string); ok {
			r, _ := resolveRef(doc, ref)
			if ro := obj(r); ro != nil {
				out = append(out, ro)
			}
			return
		}
		if one := list(o["oneOf"]); one != nil {
			for _, e := range one {
				push(e)
			}
			return
		}
		out = append(out, o)
	}
	for _, op := range []string{"publish", "subscribe"} {
		push(obj(body[op])["message"])
	}
	msgs := obj(body["messages"])
	for _, k := range sortedKeys(msgs) {
		push(msgs[k])
	}
	return out
}

// channelAddress is the topic of a channel: the AsyncAPI 3 `address` when it is a string, else
// the channel key (AsyncAPI 2.6 keys channels by topic).
func channelAddress(key string, body Doc) string {
	if a, ok := body["address"].(string); ok {
		return a
	}
	return key
}

func setToSorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func uniqueSorted(in []string) []string {
	set := map[string]bool{}
	for _, s := range in {
		if s != "" {
			set[s] = true
		}
	}
	return setToSorted(set)
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}
