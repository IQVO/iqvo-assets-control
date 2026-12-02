#!/usr/bin/env python3
"""Assert every Service selects exactly one Deployment, of its own component.

`app.kubernetes.io/name` + `instance` are identical on every pod of a release, so a Service must also pin
`app.kubernetes.io/component`. Rendered twice: the defaults (the api only) and ci/all-components-values.yaml
(api, mcp, a2a and the web UI's frontend component). The web Service must stay ClusterIP and no route of this chart may
target it (warehouse-infra's Nginx web gateway owns the UI's routing; html/css/js never go through Kong).

Run: python3 charts/iqvo-assets-control/tests/test_service_selectors.py
Needs: helm, PyYAML.
"""

from __future__ import annotations

import subprocess
import sys
from pathlib import Path

CHART_DIR = Path(__file__).resolve().parents[1]


def render(values: str) -> list[dict]:
    cmd = ["helm", "template", "iqvo-assets-control", str(CHART_DIR), "-f", str(CHART_DIR / "ci" / values)]
    result = subprocess.run(cmd, capture_output=True, text=True)
    if result.returncode != 0:
        raise SystemExit(f"FAIL: helm template ({values}):\n{result.stderr}")
    try:
        import yaml  # type: ignore
    except ModuleNotFoundError:
        print("FAIL: PyYAML not available; a selector test must not pass vacuously", file=sys.stderr)
        raise SystemExit(1)
    return [d for d in yaml.safe_load_all(result.stdout) if d]


def matches(selector: dict, labels: dict) -> bool:
    return bool(selector) and all(labels.get(k) == v for k, v in selector.items())


def check(values: str, components: set[str]) -> list[str]:
    docs = render(values)
    deployments = [d for d in docs if d["kind"] == "Deployment"]
    services = [d for d in docs if d["kind"] == "Service"]
    failures: list[str] = []
    got = {d["spec"]["selector"]["matchLabels"].get("app.kubernetes.io/component") for d in deployments}
    if got != components or len(deployments) != len(components):
        failures.append(f"{values}: Deployments of components {sorted(got)}, want {sorted(components)}")
    if len(services) != len(components):
        failures.append(f"{values}: want {len(components)} Services, got {len(services)}")
    # One Service per component: two Services selecting the same component means one component has no Service.
    svc_components = sorted(s["spec"]["selector"].get("app.kubernetes.io/component") or "" for s in services)
    if svc_components != sorted(components):
        failures.append(f"{values}: Services select components {svc_components}, want one each of {sorted(components)}")
    for svc in services:
        name, comp = svc["metadata"]["name"], svc["spec"]["selector"].get("app.kubernetes.io/component")
        suffix = {"api": "", "mcp": "-mcp", "a2a": "-a2a", "frontend": "-frontend"}.get(comp)
        if suffix is None or name != f"iqvo-assets-control{suffix}":
            failures.append(f"{values}: Service {name} selects component {comp!r}")
    for svc in services:
        sel = svc["spec"]["selector"]
        comp = sel.get("app.kubernetes.io/component")
        if comp not in components:
            failures.append(f"{values}: Service {svc['metadata']['name']} does not pin a component")
        hit = [d for d in deployments if matches(sel, d["spec"]["template"]["metadata"]["labels"])]
        if len(hit) != 1 or hit[0]["spec"]["selector"]["matchLabels"].get("app.kubernetes.io/component") != comp:
            failures.append(f"{values}: Service {svc['metadata']['name']} selects {[d['metadata']['name'] for d in hit]}")
        if svc["spec"].get("type", "ClusterIP") != "ClusterIP":
            failures.append(f"{values}: Service {svc['metadata']['name']} is {svc['spec']['type']}, want ClusterIP")
        for port in svc["spec"].get("ports", []):
            named = port.get("targetPort")
            if isinstance(named, str) and len(hit) == 1:
                ports = [p for c in hit[0]["spec"]["template"]["spec"]["containers"] for p in c.get("ports", []) if p.get("name") == named]
                if len(ports) != 1:
                    failures.append(f"{values}: Service {svc['metadata']['name']} targetPort {named!r} resolves to {len(ports)} containerPorts")
    for d in docs:
        if d["kind"] in ("HTTPRoute", "Ingress"):
            for rule in d["spec"].get("rules", []):
                for ref in rule.get("backendRefs", []):
                    if ref.get("name", "").endswith("-frontend"):
                        failures.append(f"{values}: {d['kind']} {d['metadata']['name']} routes the web UI; the web gateway owns it")
    return failures


def main() -> None:
    failures = check("default-values.yaml", {"api"}) + check("all-components-values.yaml", {"api", "mcp", "a2a", "frontend"})
    if failures:
        raise SystemExit("FAIL:\n  " + "\n  ".join(failures))
    print("ok: every Service selects exactly its own component's Deployment (api; api, mcp, a2a, frontend); all ClusterIP; no UI route")


if __name__ == "__main__":
    main()
