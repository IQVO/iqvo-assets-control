package landscape

import "testing"

// A decision record's path: docs/adr/NNNN-slug.md, optionally under a folder and in a Docusaurus
// docs/docs tree; anything else is not one.
func TestDecisionPath(t *testing.T) {
	cases := []struct {
		path, folder, number, slug string
		ok                         bool
	}{
		{"docs/adr/0008-specification-documents.md", "", "0008", "specification-documents", true},
		{"docs/docs/adr/0001-x.md", "", "0001", "x", true},
		{"network/docs/adr/0001-n.md", "network", "0001", "n", true},
		{"a/b/docs/adr/0002-y.md", "a/b", "0002", "y", true},
		{"docs/adr/README.md", "", "", "", false},
		{"docs/adr/008-short.md", "", "", "", false},
		{"docs/adr/0008-x.txt", "", "", "", false},
		{"adr/0008-x.md", "", "", "", false},
	}
	for _, c := range cases {
		folder, number, slug, ok := DecisionPath(c.path)
		if folder != c.folder || number != c.number || slug != c.slug || ok != c.ok {
			t.Errorf("DecisionPath(%q) = %q %q %q %v, want %q %q %q %v", c.path, folder, number, slug, ok, c.folder, c.number, c.slug, c.ok)
		}
	}
}
