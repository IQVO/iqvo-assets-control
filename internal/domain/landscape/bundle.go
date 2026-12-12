package landscape

import (
	"path"
	"strings"
)

// Bundle file names (standard Part D).
const (
	BundleApplicationFile  = "application.yaml"
	BundleAssetsFile       = "system-assets.yaml"
	BundleInteractionsFile = "interactions.yaml"
	BundleSumsFile         = "SHA256SUMS"
)

// applyBundle overrides the catalog facts of app with its bundle's application.yaml (standard
// P-4 ownership flip: name, kind, classification, tier, purpose, publishes, tags, owners) and replaces
// its assets with the bundle's system-assets.yaml.
//
// It never overrides the DOMAIN (ADR 0002, section 3, amended 2026-12-12): a context's domain is its
// ecosystem `subdomain` and any other application's is its registry entry. A bundle's own `subdomain`
// block is bootstrapped from that same catalog entry (standard 0.3), so a bundle that names another
// domain is stale, not deciding; letting it win kept a context in the domain it had left until every
// bundle was rebuilt. The block names the domain only for an application neither the catalog nor the
// registry knows (a pushed bundle).
func applyBundle(app *Application, b *Bundle) {
	desc := b.Files[BundleApplicationFile]
	a := obj(desc["application"])
	setIf(&app.Name, str(a["name"]))
	setIf(&app.Kind, str(a["kind"]))
	setIf(&app.Description, strings.TrimSpace(str(a["description"])))
	setIf(&app.Repository, str(a["repository"]))
	if owners := strs(a["owners"]); owners != nil {
		app.Owners = owners
	}
	if app.DomainID == "" {
		setIf(&app.DomainID, str(obj(desc["subdomain"])["id"]))
	}
	bc := obj(desc["boundedContext"])
	setIf(&app.Classification, Classification(str(bc["classification"])))
	setIf(&app.Tier, str(bc["tier"]))
	setIf(&app.Purpose, strings.TrimSpace(str(bc["purpose"])))
	if pub := strs(bc["publishes"]); pub != nil { // an explicit empty list overrides the catalogue topics
		app.Publishes = nonEmpty(pub)
	}
	if tags := strs(desc["tags"]); tags != nil {
		app.Tags = tags
	}
	app.Standard = Standard{Level: LevelBundle, BundleVersion: b.Version}
	app.Assets = bundleAssets(b, app.Publishes)
}

func setIf(dst *string, v string) {
	if v != "" {
		*dst = v
	}
}

// bundleAssets reads system-assets.yaml and the asset documents it lists.
func bundleAssets(b *Bundle, owned []string) []Asset {
	var assets []Asset
	for _, e := range list(b.Files[BundleAssetsFile]["assets"]) {
		entry := obj(e)
		kind := str(entry["kind"])
		asset := Asset{ID: str(entry["id"]), Kind: kind, Version: str(entry["version"]),
			SpecVersion: str(obj(entry["spec"])["version"]), Exposure: str(entry["exposure"]), Documents: []string{}}
		var primary string
		if p := str(entry["path"]); p != "" {
			primary = p
			asset.Documents = append(asset.Documents, path.Join(b.Path, p))
		}
		docs := obj(entry["documents"])
		for _, k := range sortedKeys(docs) {
			asset.Documents = append(asset.Documents, path.Join(b.Path, str(docs[k])))
		}
		if kind == AssetMCP {
			primary = str(docs["primitives"])
		}
		asset.Operations = bundleOperations(kind, b.Files[primary], owned)
		assets = append(assets, asset)
	}
	return assets
}

func bundleOperations(kind string, doc Doc, owned []string) []Operation {
	if doc == nil {
		return nil
	}
	switch kind {
	case AssetOpenAPI:
		return openAPIOperations(doc)
	case AssetAsyncAPI:
		return asyncAPIOperations(doc, owned)
	case AssetMCP:
		return mcpOperations(doc)
	case AssetA2A:
		return a2aOperations(doc)
	}
	return nil
}

// declaredRelations turns a bundle's interactions.yaml into declared relations with their
// business facets: interactions (caller -> provider, event.publish -> own asset) and
// subscriptions (producer -> this application).
func declaredRelations(b *Bundle) []Relation {
	doc := b.Files[BundleInteractionsFile]
	ev := Evidence{Repository: b.Repository, Commit: b.Commit, Path: path.Join(b.Path, BundleInteractionsFile)}
	var out []Relation
	for _, e := range list(doc["interactions"]) {
		in := obj(e)
		op := obj(in["operation"])
		tech := str(in["technology"])
		if tech == "event.publish" {
			tech = TechEvent
		}
		ref := OperationRef{AssetID: str(op["asset"]), OperationID: str(op["id"]),
			Method: str(obj(op["rest"])["method"]), Path: str(obj(op["rest"])["path"]),
			Channel: str(obj(op["event"])["channel"])}
		if t := str(obj(op["event"])["type"]); t != "" {
			ref.EventTypes = []string{t}
		}
		out = append(out, declared(b, RelationInteraction, tech, b.Application, AssetOwner(ref.AssetID), ref,
			str(in["id"]), obj(in["business"]), ev))
	}
	for _, e := range list(doc["subscriptions"]) {
		sub := obj(e)
		op := obj(sub["operation"])
		event := obj(op["event"])
		ref := OperationRef{AssetID: str(op["asset"]), OperationID: str(op["id"]), Channel: str(event["channel"]),
			EventTypes: uniqueSorted(strs(event["types"]))}
		out = append(out, declared(b, RelationSubscription, TechEvent, AssetOwner(ref.AssetID), b.Application, ref,
			str(sub["id"]), obj(sub["business"]), ev))
	}
	return out
}

func declared(b *Bundle, kind, tech, from, to string, ref OperationRef, id string, business Doc, ev Evidence) Relation {
	ev.Note = kind + " " + id
	return Relation{
		ID:   stableID("rel-", ProvenanceDeclared, kind, tech, from, to, ref.AssetID, id),
		Kind: kind, Technology: tech, From: from, To: to, Operation: ref, Provenance: ProvenanceDeclared,
		Business: parseBusiness(business), Evidence: []Evidence{ev},
	}
}

func parseBusiness(d Doc) *Business {
	if d == nil {
		return nil
	}
	b := &Business{Capability: str(d["capability"]), Process: str(d["process"]), UseCase: str(d["useCase"]),
		UseCases: strs(d["useCases"]), Projection: str(d["projection"]), Purpose: strings.TrimSpace(str(d["purpose"])),
		Criticality: str(d["criticality"]), OnFailure: str(d["onFailure"])}
	for _, t := range list(d["triggers"]) {
		tr := obj(t)
		b.Triggers = append(b.Triggers, Trigger{Kind: str(tr["kind"]), Via: str(tr["via"]), Ref: str(tr["ref"]),
			Actor: str(tr["actor"])})
	}
	return b
}

// PickBundles is the bundle of each application the landscape is built from (pickBundles).
func PickBundles(bundles []Bundle) map[string]*Bundle { return pickBundles(bundles) }

// pickBundles keeps one bundle per application: the highest version; on a tie the GitHub bundle
// wins over a pushed one.
func pickBundles(bundles []Bundle) map[string]*Bundle {
	best := map[string]*Bundle{}
	for i := range bundles {
		b := &bundles[i]
		cur, ok := best[b.Application]
		if !ok {
			best[b.Application] = b
			continue
		}
		c := CompareVersions(b.Version, cur.Version)
		if c > 0 || (c == 0 && cur.Pushed && !b.Pushed) {
			best[b.Application] = b
		}
	}
	return best
}
