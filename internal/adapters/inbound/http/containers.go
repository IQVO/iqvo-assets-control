package http

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ADR 0009: the containers of the services, the interfaces of a service, and the per-interface
// service ids of v1 answering 301 to the service they became an interface of.

var containerSelf = byID(usecases.CollectionContainers, func(x *fleet.Container) string { return x.ID })

// interfacePage is the interfaces of a service with their page links.
type interfacePage struct {
	Service fleet.Ref `json:"service"`
	listPage[fleet.Interface]
}

func containerFilter(r *http.Request) usecases.ContainerFilter {
	return usecases.ContainerFilter{System: q(r, "system"), Service: q(r, "service"), Kind: q(r, "kind")}
}

// containerRoutes are the routes of the containers and of a service's containers and interfaces.
func (h *Handler) containerRoutes() map[string]http.HandlerFunc {
	svc := h.svc
	return map[string]http.HandlerFunc{
		"GET /v1/containers": listRoute(h, func(r *http.Request) (usecases.List[fleet.Container], error) {
			return svc.ListContainers(r.Context(), snapshotParam(r), containerFilter(r))
		}, containerSelf),
		"GET /v1/containers/{containerId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetContainer(r.Context(), snapshotParam(r), r.PathValue("containerId"))
		}),
		"GET /v1/services/{serviceId}/containers": listRoute(h, func(r *http.Request) (usecases.List[fleet.Container], error) {
			return svc.ServiceContainers(r.Context(), snapshotParam(r), r.PathValue("serviceId"), usecases.ContainerFilter{Kind: q(r, "kind")})
		}, containerSelf),
		"GET /v1/services/{serviceId}/interfaces": h.read(func(r *http.Request) (any, error) {
			p, err := pageRequest(r)
			if err != nil {
				return nil, err
			}
			l, err := svc.ServiceInterfaces(r.Context(), snapshotParam(r), r.PathValue("serviceId"))
			if err != nil {
				return nil, err
			}
			page, err := usecases.PageList(l.List, p)
			if err != nil {
				return nil, err
			}
			return interfacePage{Service: l.Service, listPage: linkList(r, page, nil)}, nil
		}),
	}
}

// movedInterfaces answers every request on a former per-interface service id (an interface id that
// is not its service's own) with 301 to the same request on its service, deprecated until the
// Sunset; any other id (and any error resolving it) goes to next.
func (h *Handler) movedInterfaces(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("serviceId")
		to, found, err := h.svc.ServiceOfInterface(r.Context(), snapshotParam(r), id)
		if err != nil || !found {
			next(w, r)
			return
		}
		old := "/v1/services/" + url.PathEscape(id)
		location := linkBase(r) + strings.Replace(r.URL.EscapedPath(), old, "/v1/services/"+url.PathEscape(to), 1)
		if r.URL.RawQuery != "" {
			location += "?" + r.URL.RawQuery
		}
		hd := w.Header()
		hd.Set("Location", location)
		hd.Set("Deprecation", deprecatedAt)
		hd.Set("Sunset", sunsetAt)
		hd.Add("Link", "<"+location+`>; rel="successor-version"`)
		w.WriteHeader(http.StatusMovedPermanently)
	}
}

// withMovedInterfaces wraps every route below /v1/services/{serviceId}.
func (h *Handler) withMovedInterfaces(routes map[string]http.HandlerFunc) {
	for pattern, fn := range routes {
		if strings.Contains(pattern, "/v1/services/{serviceId}") {
			routes[pattern] = h.movedInterfaces(fn)
		}
	}
}
