package http

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// Links (ADR 0006): every link this API writes (Location, self, next, successor-version) is an
// absolute path. Behind a gateway that strips a prefix (Kong, the Compose edge) the path carries
// the X-Forwarded-Prefix the gateway sends, so a link resolves from the client's side; a prefix
// that is not a plain path is ignored, never echoed.

var safePrefix = regexp.MustCompile(`^(/[A-Za-z0-9._~-]+){1,8}$`)

// linkBase is the path prefix of every link of the request ("" when none or unsafe).
func linkBase(r *http.Request) string {
	if p := strings.TrimSuffix(r.Header.Get("X-Forwarded-Prefix"), "/"); safePrefix.MatchString(p) {
		return p
	}
	return ""
}

// itemPath is the absolute path of one item of a collection.
func itemPath(r *http.Request, collection, id string) string {
	return linkBase(r) + "/v1/" + collection + "/" + url.PathEscape(id)
}

// refCollections maps a resource type to the collection that serves it.
var refCollections = map[string]string{fleet.TypeDomain: usecases.CollectionDomains,
	fleet.TypeSubdomain: usecases.CollectionDomains, fleet.TypeSystem: usecases.CollectionSystems,
	fleet.TypeService: usecases.CollectionServices, fleet.TypeEvent: usecases.CollectionMessages,
	fleet.TypeCommand: usecases.CollectionMessages, fleet.TypeQuery: usecases.CollectionMessages,
	"message": usecases.CollectionMessages, fleet.TypeChannel: usecases.CollectionChannels,
	fleet.TypeFlow: usecases.CollectionFlows, fleet.TypeEntity: usecases.CollectionEntities,
	fleet.TypeUser: usecases.CollectionOwners, fleet.TypeTeam: usecases.CollectionOwners,
	fleet.TypeContainer: usecases.CollectionContainers, fleet.TypeAgentSurface: usecases.CollectionAgentSurfaces,
	fleet.TypeJourney: usecases.CollectionJourneys, fleet.TypeDecision: usecases.CollectionDecisions}

// refPath is the path of the resource a Ref points at ("" for an actor: no actor collection).
func refPath(r *http.Request, typ, id string) string {
	if c, ok := refCollections[typ]; ok {
		return itemPath(r, c, id)
	}
	return ""
}

// selfOf builds the self link of a list item.
type selfOf[T any] func(r *http.Request, item *T) string

func byID[T any](collection string, id func(*T) string) selfOf[T] {
	return func(r *http.Request, item *T) string { return itemPath(r, collection, id(item)) }
}

// linked is a list item with its self link spliced in as the first member.
type linked[T any] struct {
	v    T
	self string
}

func (l linked[T]) MarshalJSON() ([]byte, error) {
	b, err := json.Marshal(l.v)
	if err != nil || l.self == "" || len(b) < 2 || b[0] != '{' {
		return b, err
	}
	self, _ := json.Marshal(l.self) // a string: Marshal cannot fail
	out := append([]byte(`{"self":`), self...)
	if string(b) != "{}" {
		out = append(out, ',')
	}
	return append(out, b[1:]...), nil
}

// listPage is a list whose items carry self links and whose page carries self and next links.
type listPage[T any] struct {
	usecases.List[linked[T]]
}

func (l listPage[T]) nextLink() string {
	if l.Page == nil {
		return ""
	}
	return l.Page.Next
}

// linkList adds the links to a (possibly paged) list.
func linkList[T any](r *http.Request, l usecases.List[T], self selfOf[T]) listPage[T] {
	items := make([]linked[T], len(l.Items))
	for i := range l.Items {
		items[i] = linked[T]{v: l.Items[i]}
		if self != nil {
			items[i].self = self(r, &l.Items[i])
		}
	}
	return listPage[T]{List: usecases.List[linked[T]]{Snapshot: l.Snapshot, Items: items, NextCursor: l.NextCursor,
		Page: pageLinks(r, l.Page, l.NextCursor, l.Snapshot.ID)}}
}

// pageLinks fills the self and next links of a page (nil when the request asked for none). The
// next link pins the snapshot the cursor pages, so the pages of one walk come from one snapshot
// (and are cacheable as immutable).
func pageLinks(r *http.Request, p *usecases.PageInfo, next, snapshotID string) *usecases.PageInfo {
	if p == nil {
		return nil
	}
	out := *p
	out.Self = linkBase(r) + r.URL.RequestURI()
	if next != "" {
		q := r.URL.Query()
		q.Set("cursor", next)
		q.Set("limit", itoa(p.Limit))
		if snapshotID != "" {
			q.Set("snapshot", snapshotID)
		}
		out.Next = linkBase(r) + r.URL.EscapedPath() + "?" + q.Encode()
	}
	return &out
}
