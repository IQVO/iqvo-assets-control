package landscape

import (
	"cmp"
	"slices"
	"sort"
)

// Build derives the landscape of one import from its inputs (ADR 0002). Findings are not part of
// the derivation: package finding evaluates its rules over the result.
func Build(in Inputs) Landscape {
	domains := buildDomains(in)
	apps := map[string]*Application{}
	org := in.Ecosystem.Org()
	for _, c := range in.Ecosystem.Catalog.Contexts {
		apps[c.ID] = &Application{ID: c.ID, Name: titleCase(c.ID), Kind: KindBoundedContext, DomainID: c.Subdomain,
			Classification: Classification(c.Classification), Tier: c.Tier, Purpose: c.Purpose,
			Repository: "https://github.com/" + org + "/" + c.ID, Publishes: nonEmpty(c.Topics),
			Standard: Standard{Level: LevelCatalog}}
	}
	for _, r := range in.Registry.Applications {
		if _, ok := apps[r.ID]; ok {
			continue
		}
		repo := r.Repository
		if repo == "" {
			repo = "https://github.com/" + org + "/" + r.ID
		}
		name := r.Name
		if name == "" {
			name = titleCase(r.ID)
		}
		apps[r.ID] = &Application{ID: r.ID, Name: name, Kind: r.Kind, DomainID: r.DomainID, Purpose: r.Purpose,
			Repository: repo, Tags: r.Tags, Owners: nonEmpty(r.Owners), Standard: Standard{Level: LevelCatalog}}
	}
	bundles := pickBundles(in.Bundles)
	for id, b := range bundles {
		app, ok := apps[id]
		if !ok {
			app = &Application{ID: id, Name: titleCase(id), Kind: KindBoundedContext,
				Repository: "https://github.com/" + org + "/" + id}
			apps[id] = app
		}
		applyBundle(app, b)
	}
	publishes := map[string][]string{}
	for id, app := range apps {
		publishes[id] = app.Publishes
		if _, ok := bundles[id]; !ok {
			app.Assets = specAssets(id, in.Ecosystem, app.Publishes)
		}
	}
	domainOf := map[string]string{}
	for id, app := range apps {
		domainOf[id] = app.DomainID
		domains = ensureDomain(domains, app.DomainID)
	}
	derivation := deriveEvents(in.Ecosystem, publishes)
	rels := derivation.derivedRelations(in.Ecosystem)
	rels = append(rels, pinnedRelations(in.Pins, func(id string) bool { _, ok := apps[id]; return ok })...)
	for _, id := range sortedBundleIDs(bundles) {
		rels = append(rels, declaredRelations(bundles[id])...)
	}
	l := Landscape{Domains: domains, EventTypes: derivation.eventTypes(in.Ecosystem.NoConsumerReasons, domainOf),
		Relations: mergeRelations(rels), Declarations: derivation.declarations}
	for _, app := range apps {
		l.Applications = append(l.Applications, *app)
	}
	slices.SortFunc(l.Applications, func(a, b Application) int { return cmp.Compare(a.ID, b.ID) })
	fillConsumers(&l)
	return l
}

func buildDomains(in Inputs) []Domain {
	var out []Domain
	for _, d := range in.Ecosystem.Catalog.Domains {
		org := d.TypeOrg
		if org == "" {
			org = "warehouse" // com.warehouse.<subdomain>... is the catalog default
		}
		out = append(out, Domain{ID: d.ID, Name: d.Name, Summary: d.Summary, Description: d.Description, TypeOrg: org})
	}
	// A registry domain is taken as declared, owners included; one the catalog defines too keeps
	// the catalog's entry whole.
	for _, d := range in.Registry.Domains {
		if _, ok := findDomain(out, d.ID); !ok {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, byDomainID)
	return out
}

func byDomainID(a, b Domain) int { return cmp.Compare(a.ID, b.ID) }

func findDomain(ds []Domain, id string) (Domain, bool) {
	for _, d := range ds {
		if d.ID == id {
			return d, true
		}
	}
	return Domain{}, false
}

// ensureDomain adds a placeholder for a domain an application names but no source describes.
func ensureDomain(ds []Domain, id string) []Domain {
	if id == "" {
		return ds
	}
	if _, ok := findDomain(ds, id); ok {
		return ds
	}
	ds = append(ds, Domain{ID: id, Name: titleCase(id)})
	slices.SortFunc(ds, byDomainID)
	return ds
}

func sortedBundleIDs(m map[string]*Bundle) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// fillConsumers sets every event type's consumers from the subscriptions that carry it.
func fillConsumers(l *Landscape) {
	consumers := map[string][]string{}
	for _, r := range l.Relations {
		if r.Kind != RelationSubscription {
			continue
		}
		for _, t := range r.Operation.EventTypes {
			consumers[t] = append(consumers[t], r.To)
		}
	}
	for i := range l.EventTypes {
		e := &l.EventTypes[i]
		var ids []string
		for _, c := range consumers[e.Type] {
			if c != e.ProducerID {
				ids = append(ids, c)
			}
		}
		e.ConsumerIDs = uniqueSorted(ids)
	}
}

// nonEmpty is s, or nil when s holds nothing: an empty list and an absent one mean the same.
func nonEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}
