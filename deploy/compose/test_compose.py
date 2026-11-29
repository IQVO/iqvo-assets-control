#!/usr/bin/env python3
"""Contract test for docker-compose.yml: the Compose stack runs the same runtime the chart does.

- the five services, with every published port bound to 127.0.0.1 only;
- cmd/mcp gets exactly the env the chart's render test pins (the same four names);
- every api env name is one cmd/api actually reads (cmd/api/config.go), DATABASE_URL included;
- api and mcp run the same image (both binaries ship in it), web the -web image, all on IAC_VERSION;
- the defaults follow the chart: images "v" + Chart.yaml appVersion, MCP_SERVER_VERSION its appVersion;
- the edge serves the UI under /assets-control/ and the API under /api/iqvo-assets-control/ on one origin.
Run from the repo root: python3 deploy/compose/test_compose.py
"""
import pathlib
import re
import sys

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
MCP_ENV = {"DATABASE_URL", "MCP_ADDR", "MCP_SERVER_VERSION", "MIGRATIONS_DATABASE_URL"}


def main() -> int:
    compose = yaml.safe_load((ROOT / "docker-compose.yml").read_text())
    services = compose["services"]
    errors = []

    if set(services) != {"postgres", "api", "mcp", "web", "edge"}:
        errors.append(f"services {sorted(services)}")

    for name, svc in services.items():
        for port in svc.get("ports", []):
            if not str(port).startswith("127.0.0.1:"):
                errors.append(f"{name} publishes {port!r} beyond localhost")

    mcp_env = set(services["mcp"]["environment"])
    if mcp_env != MCP_ENV:
        errors.append(f"mcp env {sorted(mcp_env)}, want {sorted(MCP_ENV)} (charts/.../tests/render_test.sh)")
    if services["mcp"].get("entrypoint") != ["./mcp"]:
        errors.append(f"mcp entrypoint {services['mcp'].get('entrypoint')}")

    read = set(re.findall(r'getenv\("([A-Z_]+)"\)', (ROOT / "cmd/api/config.go").read_text()))
    api_env = set(services["api"]["environment"])
    if not read:
        errors.append("no getenv(...) names found in cmd/api/config.go: the test would pass vacuously")
    if unknown := api_env - read:
        errors.append(f"api env names cmd/api never reads: {sorted(unknown)}")
    if "DATABASE_URL" not in api_env:
        errors.append("api has no DATABASE_URL")

    image = "ghcr.io/iqvo/iqvo-assets-control:${IAC_VERSION:-"
    for name in ("api", "mcp"):
        if not services[name]["image"].startswith(image):
            errors.append(f"{name} image {services[name]['image']}")
    if not services["web"]["image"].startswith("ghcr.io/iqvo/iqvo-assets-control-web:${IAC_VERSION:-"):
        errors.append(f"web image {services['web']['image']}")
    if services["web"].get("build", {}).get("args", {}).get("VITE_BASE") != "/assets-control/":
        errors.append("web is not built with VITE_BASE=/assets-control/")

    # The defaults are the release of this checkout: "v" + the chart's appVersion for the images, the bare
    # appVersion for the MCP server card (cmd/mcp's MCP_SERVER_VERSION, the chart's mcp.serverVersion rule).
    app = re.search(r'^appVersion:\s*"?([^"\s]+)"?', (ROOT / "charts/iqvo-assets-control/Chart.yaml").read_text(), re.M)
    if not app:
        errors.append("no appVersion in charts/iqvo-assets-control/Chart.yaml")
    else:
        for name in ("api", "mcp", "web"):
            if not services[name]["image"].endswith(f"${{IAC_VERSION:-v{app[1]}}}"):
                errors.append(f"{name} image default {services[name]['image']}, want v{app[1]} (Chart.yaml appVersion)")
        mcp_version = services["mcp"]["environment"]["MCP_SERVER_VERSION"]
        if mcp_version != f"${{MCP_SERVER_VERSION:-{app[1]}}}":
            errors.append(f"mcp MCP_SERVER_VERSION default {mcp_version}, want {app[1]} (Chart.yaml appVersion)")

    edge = (ROOT / "deploy/compose/edge.conf").read_text()
    for needle in ("location /assets-control/", "location /api/iqvo-assets-control/", "$request_uri"):
        if needle not in edge:
            errors.append(f"edge.conf lacks {needle!r}")

    for e in errors:
        print("FAIL:", e)
    if not errors:
        print("compose contract: OK")
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
