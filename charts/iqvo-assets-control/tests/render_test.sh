#!/usr/bin/env bash
# Chart render assertions. Run: bash charts/iqvo-assets-control/tests/render_test.sh (needs helm and python3 + PyYAML)
#
# The env contract is scanned from the Go code: every variable cmd/api (cmd/mcp and cmd/a2a) reads is
# rendered for that binary, and nothing else. Until a binary is on the branch, the rendered env is compared with
# the contract the plan declares (API_CONTRACT / MCP_CONTRACT below) and a NOTE says so; the scan takes over
# automatically when the code lands. IAC_REPO_DIR=<checkout> scans another checkout (e.g. a feature branch).
set -euo pipefail
chart_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
repo_dir="${IAC_REPO_DIR:-$(cd "$chart_dir/../.." && pwd)}"
fail() { echo "FAIL: $*" >&2; exit 1; }
vals=(--set database.url=postgres://x)
render() { helm template iqvo-assets-control "$chart_dir" "${vals[@]}" "$@"; }
all_file="$chart_dir/ci/all-components-values.yaml"
# Every optional value set, so every env var a binary can read is rendered.
everything=(-f "$all_file" --set config.githubApiUrl=http://gh.invalid --set config.githubRawUrl=http://raw.invalid)

# Telemetry (ADR 0017). ENVIRONMENT is read inside the telemetry adapter, so the cmd/ scan cannot see it.
TELEMETRY="ENVIRONMENT"
API_CONTRACT="DATABASE_URL ECOSYSTEM_REF ECOSYSTEM_REPOSITORY GITHUB_API_URL GITHUB_ORG GITHUB_RAW_URL GITHUB_TOKEN
HTTP_ADDR IMPORT_INTERVAL IMPORT_POLL_INTERVAL MIGRATIONS_DATABASE_URL PLATFORM_REF PLATFORM_REPOSITORY SNAPSHOT_RETENTION"
MCP_CONTRACT="DATABASE_URL MCP_ADDR MCP_SERVER_VERSION MIGRATIONS_DATABASE_URL"
A2A_CONTRACT="A2A_ADDR A2A_AGENT_URL DATABASE_URL MIGRATIONS_DATABASE_URL SERVICE_VERSION"

# The env names a cmd/<binary> reads: getenv/Getenv/LookupEnv literals in its non-test Go files.
scan() {
  local dir="$repo_dir/cmd/$1"
  find "$dir" -maxdepth 1 -name '*.go' ! -name '*_test.go' -print0 \
    | xargs -0 grep -ohE '([Gg]etenv|LookupEnv)\("[A-Z0-9_]+"' | grep -oE '"[A-Z0-9_]+"' | tr -d '"' | sort -u
}
# want <binary> <floor> <declared>: the scanned names when cmd/<binary> exists, else the declared contract.
want() {
  if [ -d "$repo_dir/cmd/$1" ]; then
    local got; got="$(scan "$1")"
    [ "$(grep -c . <<<"$got")" -ge "$2" ] || fail "found only $(grep -c . <<<"$got") env names in cmd/$1: the scan is looking in the wrong place (extend the pattern, never lower the floor)"
    printf "%s\n%s\n" "$got" "$TELEMETRY" | sort -u
  else
    echo "NOTE: cmd/$1 is not on this branch yet: asserting the declared contract" >&2
    tr ' ' '\n' <<<"$3" | grep . | sort -u
  fi
}

# --- api: ConfigMap (envFrom) + Secret env == what cmd/api reads ----------------------------------------------
deployment="$(helm template iqvo-assets-control "$chart_dir" "${everything[@]}" --show-only templates/deployment.yaml)"
configmap="$(helm template iqvo-assets-control "$chart_dir" "${everything[@]}" --show-only templates/configmap.yaml)"
api_want="$(want api 12 "$API_CONTRACT")"
api_rendered="$( (grep -oE '^  [A-Z][A-Z0-9_]+:' <<<"$configmap" | tr -d ' :'; grep -oE 'name: [A-Z][A-Z0-9_]+$' <<<"$deployment" | awk '{print $2}') | sort -u)"
diff <(echo "$api_want") <(echo "$api_rendered") || fail "the api env differs from what cmd/api reads (left: read, right: rendered)"
grep -q 'configMapRef:' <<<"$deployment" || fail "the api does not mount its ConfigMap with envFrom"
grep -qE '_MODE$' <<<"$api_rendered" && fail "a *_MODE variable is rendered (real wiring only)"
# Defaults: optional GitHub endpoints and the token are not rendered; the binary defaults apply.
default_cm="$(render --show-only templates/configmap.yaml)"
grep -qE 'GITHUB_(API|RAW)_URL' <<<"$default_cm" && fail "empty config.githubApiUrl/githubRawUrl rendered"
render --show-only templates/deployment.yaml | grep -q 'GITHUB_TOKEN' && fail "GITHUB_TOKEN rendered without github.existingSecret"
python3 - "$default_cm" "$(grep '^appVersion' "$chart_dir/Chart.yaml" | tr -d '"' | awk '{print $2}')" <<'PY' || fail "api ConfigMap defaults"
import sys, yaml
d = yaml.safe_load(sys.argv[1])["data"]
want = {"HTTP_ADDR": ":8080", "LOG_LEVEL": "info", "ENVIRONMENT": "local", "SERVICE_VERSION": sys.argv[2],
        "OTEL_EXPORTER_OTLP_ENDPOINT": "http://otel-collector.observability.svc.cluster.local:4317", "OTEL_SERVICE_NAME": "iqvo-assets-control", "ECOSYSTEM_REPOSITORY": "IQVO/ecosystem", "ECOSYSTEM_REF": "develop", "GITHUB_ORG": "IQVO",
        "PLATFORM_REPOSITORY": "IQVO/warehouse-infra", "PLATFORM_REF": "develop",
        "IMPORT_INTERVAL": "1h", "IMPORT_POLL_INTERVAL": "5s", "SNAPSHOT_RETENTION": "50"}
assert d == want, f"ConfigMap data {d}, want {want}"
PY
# Secrets: the database URLs and the token come from secretKeyRefs, never a literal.
for secret in "" existing-db; do
  extra=(); [ -n "$secret" ] && extra=(--set database.url= --set database.existingSecret="$secret")
  d_file="$(mktemp)"
  helm template iqvo-assets-control "$chart_dir" "${everything[@]}" ${extra[@]+"${extra[@]}"} --show-only templates/deployment.yaml > "$d_file"
  python3 - "$d_file" "${secret:-iqvo-assets-control-db}" <<'PY' || { rm -f "$d_file"; fail "api secret env (secret ${secret:-chart})"; }
import sys, yaml
d = yaml.safe_load(open(sys.argv[1]))
env = {e["name"]: e for e in d["spec"]["template"]["spec"]["containers"][0]["env"]}
for name, secret, optional in (("DATABASE_URL", sys.argv[2], None), ("MIGRATIONS_DATABASE_URL", sys.argv[2], True),
                               ("GITHUB_TOKEN", "iqvo-assets-control-github", True)):
    ref = env[name].get("valueFrom", {}).get("secretKeyRef", {})
    assert ref.get("name") == secret and ref.get("key") == name, f"{name} is {env[name]}, want secretKeyRef {secret}/{name}"
    assert ref.get("optional") == optional, f"{name} optional={ref.get('optional')}, want {optional}"
    assert "value" not in env[name], f"{name} has a literal value"
PY
  rm -f "$d_file"
done
# Probes: /healthz (startup, liveness), /readyz (readiness).
python3 - "$deployment" <<'PY' || fail "api probes"
import sys, yaml
c = yaml.safe_load(sys.argv[1])["spec"]["template"]["spec"]["containers"][0]
got = {p: c[p]["httpGet"]["path"] for p in ("startupProbe", "livenessProbe", "readinessProbe")}
assert got == {"startupProbe": "/healthz", "livenessProbe": "/healthz", "readinessProbe": "/readyz"}, got
assert c["securityContext"]["readOnlyRootFilesystem"] is True and c["securityContext"]["allowPrivilegeEscalation"] is False, c["securityContext"]
assert c["resources"]["requests"] and c["resources"]["limits"]["memory"], c["resources"]
PY

# --- guards ---------------------------------------------------------------------------------------------------
helm template iqvo-assets-control "$chart_dir" >/dev/null 2>&1 && fail "rendered without a database"
render --set terminationGracePeriodSeconds=29 >/dev/null 2>&1 && fail "terminationGracePeriodSeconds=29 rendered"
render --set replicaCount=0 >/dev/null 2>&1 && fail "replicaCount=0 rendered"
render --set web.enabled=true --set web.config.apiBaseUrl= >/dev/null 2>&1 && fail "web enabled without apiBaseUrl rendered"
render --set kongPlugins.cors.enabled=true >/dev/null 2>&1 && fail "cors enabled without an origin rendered"
render --set kongPlugins.cors.enabled=true --set kongPlugins.cors.origin='*' >/dev/null 2>&1 && fail "cors origin '*' rendered"
render --set kongPlugins.opentelemetry.enabled=true >/dev/null 2>&1 && fail "opentelemetry enabled without tracesEndpoint rendered"
render --set kongPlugins.cors.enabled=true --set 'kongPlugins.cors.origins={http://a.invalid,*}' >/dev/null 2>&1 \
  && fail "cors origins list with '*' rendered"
cors="$(render --set kongPlugins.cors.enabled=true --set 'kongPlugins.cors.origins={http://a.invalid,http://b.invalid}' \
  --show-only templates/kong-plugins.yaml)"
python3 -c 'import sys, yaml; o = yaml.safe_load(sys.stdin)["config"]["origins"]; assert o == ["http://a.invalid", "http://b.invalid"], o' \
  <<<"$cors" || fail "cors origins list"
render --set replicaCount=2 >/dev/null 2>&1 || fail "replicaCount=2 refused (the import worker is multi-replica safe)"
grace="$(grep -oE 'terminationGracePeriodSeconds: [0-9]+' <<<"$deployment" | awk '{print $2}')"
[ "${grace:-0}" -ge 40 ] || fail "api terminationGracePeriodSeconds is ${grace:-unset}, want >= 40"

# The a2a route never falls back to gatewayApi.parentRefs (Kong's): enabled without its own parentRefs must not render.
helm template iqvo-assets-control "$chart_dir" --set database.url=postgres://x --set gatewayApi.enabled=true \
  --set 'gatewayApi.parentRefs[0].name=kong' --set a2a.enabled=true --set a2a.route.enabled=true >/dev/null 2>&1 \
  && fail "an a2a route without a2a.route.parentRefs rendered (it must not fall back to the Kong Gateway)"

# --- default render: the api only, no route, no plugin --------------------------------------------------------
default="$(render)"
for kind in HTTPRoute KongPlugin Ingress; do grep -q "^kind: $kind" <<<"$default" && fail "default render has a $kind"; done
grep -qE 'component: (mcp|a2a|frontend)' <<<"$default" && fail "default render has the mcp, a2a or web component"

# --- image tags: the default is "v" + appVersion, the tag the release job gives both images -------------------------
# ghcr.io/iqvo/iqvo-assets-control:<version> WITHOUT the "v" is the Helm chart itself (the release job pushes it to
# oci://ghcr.io/iqvo under the image's name), so a default of the bare appVersion would deploy the chart manifest.
app_version="$(grep '^appVersion' "$chart_dir/Chart.yaml" | tr -d '"' | awk '{print $2}')"
image_of() { grep -E '^\s+image: ' | awk '{print $2}' | tr -d '"'; }
api_img="$(render --show-only templates/deployment.yaml | image_of)"
[ "$api_img" = "ghcr.io/iqvo/iqvo-assets-control:v$app_version" ] || fail "default api image is $api_img, want :v$app_version (the image, not the chart)"
mcp_img="$(helm template iqvo-assets-control "$chart_dir" -f "$all_file" --show-only templates/mcp-deployment.yaml | image_of)"
[ "$mcp_img" = "ghcr.io/iqvo/iqvo-assets-control:v$app_version" ] || fail "default mcp image is $mcp_img, want :v$app_version"
a2a_img="$(helm template iqvo-assets-control "$chart_dir" -f "$all_file" --show-only templates/a2a-deployment.yaml | image_of)"
[ "$a2a_img" = "ghcr.io/iqvo/iqvo-assets-control:v$app_version" ] || fail "default a2a image is $a2a_img, want :v$app_version"
pinned="$(render --set image.tag=ab270b6 --show-only templates/deployment.yaml | image_of)"
[ "$pinned" = "ghcr.io/iqvo/iqvo-assets-control:ab270b6" ] || fail "image.tag is not used verbatim: $pinned"
web_pinned="$(helm template iqvo-assets-control "$chart_dir" -f "$all_file" --set web.config.apiBaseUrl=http://localhost:8000/api/iqvo-assets-control \
  --set web.image.tag=ab270b6 --show-only templates/web-deployment.yaml | image_of)"
[ "$web_pinned" = "ghcr.io/iqvo/iqvo-assets-control-web:ab270b6" ] || fail "web.image.tag is not used verbatim: $web_pinned"

# --- all components: api + mcp routes (no UI route), three plugins ---------------------------------------------
all="$(helm template iqvo-assets-control "$chart_dir" -f "$all_file")"
[ "$(grep -c '^kind: HTTPRoute' <<<"$all")" = 3 ] || fail "want 3 HTTPRoutes (api on Kong, mcp and a2a on the Agent Router)"
[ "$(grep -c '^kind: KongPlugin' <<<"$all")" = 3 ] || fail "want 3 KongPlugins"
grep -q '^kind: Ingress' <<<"$all" && fail "the chart renders an Ingress"

# --- mcp: exactly its env contract, read-only (no importer configuration, no token) ----------------------------
mcp_file="$(mktemp)"; trap 'rm -f "$mcp_file"' EXIT
helm template iqvo-assets-control "$chart_dir" -f "$all_file" --show-only templates/mcp-deployment.yaml > "$mcp_file"
mcp_want="$(want mcp 4 "$MCP_CONTRACT")"
python3 - "$mcp_file" "$mcp_want" "$(grep '^appVersion' "$chart_dir/Chart.yaml" | tr -d '"' | awk '{print $2}')" <<'PY' || fail "mcp Deployment"
import sys, yaml
d = yaml.safe_load(open(sys.argv[1]))
want, app_version = sys.argv[2].split(), sys.argv[3]
c = d["spec"]["template"]["spec"]["containers"][0]
env = {e["name"]: e for e in c["env"]}
assert sorted(env) == sorted(want), f"mcp renders {sorted(env)}, cmd/mcp reads {sorted(want)}"
assert c["command"] == ["/app/mcp"], c["command"]
assert "envFrom" not in c, "the mcp container mounts the api ConfigMap"
assert env["MCP_ADDR"]["value"] == ":8090", env["MCP_ADDR"]
assert env["MCP_SERVER_VERSION"]["value"] == app_version, f"MCP_SERVER_VERSION {env['MCP_SERVER_VERSION']}, want {app_version}"
for name in ("DATABASE_URL", "MIGRATIONS_DATABASE_URL"):
    ref = env[name]["valueFrom"]["secretKeyRef"]
    assert ref["name"] == "iqvo-assets-control-db" and ref["key"] == name, env[name]
assert c["ports"][0]["containerPort"] == 8090, c["ports"]
assert c["lifecycle"]["preStop"]["sleep"]["seconds"] == 10, c.get("lifecycle")
assert d["spec"]["template"]["spec"]["terminationGracePeriodSeconds"] > 10 + 20, "grace <= preStop sleep + HTTP drain"
PY
v="$(helm template iqvo-assets-control "$chart_dir" -f "$all_file" --set mcp.serverVersion=9.9.9 --show-only templates/mcp-deployment.yaml)"
grep -A1 'name: MCP_SERVER_VERSION' <<<"$v" | grep -q '"9.9.9"' || fail "mcp.serverVersion does not reach MCP_SERVER_VERSION"

# --- a2a: exactly its env contract, read-only (ADR 0010): no importer configuration, no token, no auth ------------
a2a_file="$(mktemp)"
helm template iqvo-assets-control "$chart_dir" -f "$all_file" --show-only templates/a2a-deployment.yaml > "$a2a_file"
a2a_want="$(want a2a 5 "$A2A_CONTRACT")"
python3 - "$a2a_file" "$a2a_want" "$(grep '^appVersion' "$chart_dir/Chart.yaml" | tr -d '"' | awk '{print $2}')" <<'PY' || { rm -f "$a2a_file"; fail "a2a Deployment"; }
import sys, yaml
d = yaml.safe_load(open(sys.argv[1]))
want, app_version = sys.argv[2].split(), sys.argv[3]
c = d["spec"]["template"]["spec"]["containers"][0]
env = {e["name"]: e for e in c["env"]}
assert sorted(env) == sorted(want), f"a2a renders {sorted(env)}, cmd/a2a reads {sorted(want)}"
assert c["command"] == ["/app/a2a"], c["command"]
assert "envFrom" not in c, "the a2a container mounts the api ConfigMap"
assert not any(n.startswith(("GITHUB_", "KAFKA_", "AUTH")) for n in env), f"a2a renders a write/auth variable: {sorted(env)}"
assert env["A2A_ADDR"]["value"] == ":8093", env["A2A_ADDR"]
assert env["SERVICE_VERSION"]["value"] == app_version, f"SERVICE_VERSION {env['SERVICE_VERSION']}, want {app_version}"
url = env["A2A_AGENT_URL"]["value"]
assert url == "http://iqvo-assets-control-a2a.default.svc.cluster.local:8093/", f"A2A_AGENT_URL {url}: absolute, the in-cluster Service by default"
for name in ("DATABASE_URL", "MIGRATIONS_DATABASE_URL"):
    ref = env[name]["valueFrom"]["secretKeyRef"]
    assert ref["name"] == "iqvo-assets-control-db" and ref["key"] == name, env[name]
assert c["ports"][0]["containerPort"] == 8093, c["ports"]
assert c["lifecycle"]["preStop"]["sleep"]["seconds"] == 10, c.get("lifecycle")
assert d["spec"]["template"]["spec"]["terminationGracePeriodSeconds"] > 10 + 20, "grace <= preStop sleep + HTTP drain"
PY
rm -f "$a2a_file"
v="$(helm template iqvo-assets-control "$chart_dir" -f "$all_file" --set a2a.serverVersion=9.9.9 --set a2a.agentUrl=http://gw.invalid/api/a2a/x/ --show-only templates/a2a-deployment.yaml)"
grep -A1 'name: SERVICE_VERSION' <<<"$v" | grep -q '"9.9.9"' || fail "a2a.serverVersion does not reach SERVICE_VERSION"
grep -A1 'name: A2A_AGENT_URL' <<<"$v" | grep -q '"http://gw.invalid/api/a2a/x/"' || fail "a2a.agentUrl does not reach A2A_AGENT_URL"

# --- web: its own nginx workload, config.json from a ConfigMap, never routed by this chart ---------------------
web_file="$(mktemp)"
helm template iqvo-assets-control "$chart_dir" -f "$all_file" --set web.config.apiBaseUrl=http://localhost:8000/api/iqvo-assets-control \
  --show-only templates/web-deployment.yaml --show-only templates/web-service.yaml --show-only templates/web-configmap.yaml > "$web_file"
python3 - "$web_file" "$(grep '^appVersion' "$chart_dir/Chart.yaml" | tr -d '"' | awk '{print $2}')" <<'PY' || { rm -f "$web_file"; fail "web component"; }
import json, sys, yaml
app_version = sys.argv[2]
docs = {d["kind"]: d for d in yaml.safe_load_all(open(sys.argv[1])) if d}
dep, svc, cm = docs["Deployment"], docs["Service"], docs["ConfigMap"]
assert dep["metadata"]["name"] == svc["metadata"]["name"] == "iqvo-assets-control-frontend", "web objects must be <fullname>-frontend (the web gateway proxies only to *-frontend Services)"
c = dep["spec"]["template"]["spec"]["containers"][0]
assert c["image"] == f"ghcr.io/iqvo/iqvo-assets-control-web:v{app_version}", c["image"]  # "v" + appVersion: the image; :<appVersion> (no v) is the chart
assert not c.get("env") and not c.get("envFrom"), "the web pod gets no env (it serves static bytes)"
assert c["ports"][0]["containerPort"] == 8080, c["ports"]
assert c["securityContext"]["readOnlyRootFilesystem"] is True, c["securityContext"]
assert dep["spec"]["template"]["spec"]["securityContext"]["runAsUser"] == 101
mounts = {m["mountPath"]: m for m in c["volumeMounts"]}
assert mounts["/usr/share/nginx/html/config.json"]["subPath"] == "config.json", mounts
for p in ("/var/cache/nginx", "/var/run", "/tmp"):
    assert p in mounts, f"{p} is not writable"
vols = {v["name"]: v for v in dep["spec"]["template"]["spec"]["volumes"]}
assert vols["config"]["configMap"]["name"] == cm["metadata"]["name"], vols["config"]
assert json.loads(cm["data"]["config.json"]) == {"apiBaseUrl": "http://localhost:8000/api/iqvo-assets-control"}, cm["data"]
assert dep["spec"]["template"]["metadata"]["annotations"].get("checksum/config"), "no checksum/config: a config.json change would never roll"
assert svc["spec"]["type"] == "ClusterIP", "the web Service must stay ClusterIP"
assert svc["spec"]["ports"][0]["port"] == 80, svc["spec"]["ports"]
PY
rm -f "$web_file"
# The Agent console (ADR 0014): a2aBaseUrl reaches config.json and its origin connect-src; empty leaves both alone.
a2a_cm="$(helm template iqvo-assets-control "$chart_dir" -f "$all_file" --set web.config.apiBaseUrl=http://localhost:8000/api/iqvo-assets-control \
  --set web.config.a2aBaseUrl=http://localhost:8010/api/a2a --show-only templates/web-configmap.yaml)"
python3 -c '
import json, sys, yaml
cm = yaml.safe_load(sys.stdin)
cfg = json.loads(cm["data"]["config.json"])
assert cfg == {"apiBaseUrl": "http://localhost:8000/api/iqvo-assets-control", "a2aBaseUrl": "http://localhost:8010/api/a2a"}, cfg
csp = next(l for l in cm["data"]["security-headers.conf"].splitlines() if "Content-Security-Policy" in l)
assert "connect-src '"'"'self'"'"' http://localhost:8000 http://localhost:8010;" in csp, csp
' <<<"$a2a_cm" || fail "web.config.a2aBaseUrl (config.json + connect-src)"
same="$(helm template iqvo-assets-control "$chart_dir" -f "$all_file" --set web.config.apiBaseUrl=http://localhost:8000/api/iqvo-assets-control \
  --set web.config.a2aBaseUrl=http://localhost:8000/api/a2a --show-only templates/web-configmap.yaml)"
grep -q "connect-src 'self' http://localhost:8000;" <<<"$same" || fail "an a2a origin equal to the API origin is listed twice in connect-src"
python3 - "$all" <<'PY' || fail "UI routing"
import sys, yaml
for d in (x for x in yaml.safe_load_all(sys.argv[1]) if x):
    if d["kind"] in ("HTTPRoute", "Ingress"):
        for rule in d["spec"].get("rules", []):
            for ref in rule.get("backendRefs", []):
                assert not ref["name"].endswith("-frontend"), f"{d['kind']} {d['metadata']['name']} routes the UI (html/css/js never go through Kong)"
PY

# --- platform-shaped render (ArgoCD layering: _platform.yaml, then the app file) -------------------------------
fx="$chart_dir/tests/fixtures"
p_file="$(mktemp)"
helm template iqvo-assets-control "$chart_dir" -f "$fx/platform-values.yaml" -f "$fx/app-values.yaml" > "$p_file" \
  || { rm -f "$p_file"; fail "the platform-shaped values do not render"; }
python3 - "$fx/platform-values.yaml" "$p_file" <<'PY' || { rm -f "$p_file"; fail "platform-shaped render"; }
import sys, yaml
platform = yaml.safe_load(open(sys.argv[1]))
docs = [d for d in yaml.safe_load_all(open(sys.argv[2])) if d]
plugins = {d["plugin"]: d for d in docs if d.get("kind") == "KongPlugin"}
assert sorted(plugins) == ["cors", "opentelemetry", "prometheus"], f"KongPlugins {sorted(plugins)}"
origin = platform["kongPlugins"]["cors"]["origin"]
assert plugins["cors"]["config"]["origins"] == [origin], f"cors origins {plugins['cors']['config']['origins']}, want [{origin!r}]"
traces = platform["kongPlugins"]["opentelemetry"]["tracesEndpoint"]
assert plugins["opentelemetry"]["config"]["traces_endpoint"] == traces
routes = {d["metadata"]["name"]: d for d in docs if d.get("kind") == "HTTPRoute"}
want_refs = {"iqvo-assets-control": platform["gatewayApi"]["parentRefs"],
             "iqvo-assets-control-mcp": platform["mcp"]["route"]["parentRefs"],
             "iqvo-assets-control-a2a": platform["a2a"]["route"]["parentRefs"]}
assert sorted(routes) == sorted(want_refs), f"HTTPRoutes {sorted(routes)}"
for name, refs in want_refs.items():
    assert routes[name]["spec"]["parentRefs"] == refs, f"{name} parentRefs {routes[name]['spec']['parentRefs']}, want {refs}"
assert routes["iqvo-assets-control-mcp"]["spec"]["parentRefs"][0]["name"] == "agent-router"
a2a_route = routes["iqvo-assets-control-a2a"]
assert a2a_route["spec"]["parentRefs"][0]["name"] == "agent-router"
assert not any(k.startswith("konghq.com/") for k in (a2a_route["metadata"].get("annotations") or {})), "the a2a route carries a Kong annotation"
assert a2a_route["spec"]["rules"][0]["timeouts"]["request"] == "0s", a2a_route["spec"]["rules"][0].get("timeouts")
deps = sorted(d["metadata"]["name"] for d in docs if d.get("kind") == "Deployment")
assert deps == ["iqvo-assets-control", "iqvo-assets-control-a2a", "iqvo-assets-control-frontend", "iqvo-assets-control-mcp"], deps
PY
rm -f "$p_file"

# The UI's CSP connect-src: 'self' plus the API origin when apiBaseUrl is absolute, 'self' only when relative;
# and the security headers file is mounted where nginx.conf includes it.
csp_of() { helm template iqvo-assets-control "$chart_dir" -f "$fx/platform-values.yaml" -f "$fx/app-values.yaml" \
  --set web.enabled=true --set "web.config.apiBaseUrl=$1" --show-only templates/web-configmap.yaml \
  | grep "add_header Content-Security-Policy" | grep -o "connect-src [^;]*"; }
[ "$(csp_of http://localhost:8000/api/iqvo-assets-control)" = "connect-src 'self' http://localhost:8000" ] \
  || fail "absolute apiBaseUrl: $(csp_of http://localhost:8000/api/iqvo-assets-control)"
[ "$(csp_of /api/iqvo-assets-control)" = "connect-src 'self'" ] || fail "relative apiBaseUrl: $(csp_of /api/iqvo-assets-control)"
helm template iqvo-assets-control "$chart_dir" -f "$fx/platform-values.yaml" -f "$fx/app-values.yaml" --set web.enabled=true \
  --show-only templates/web-deployment.yaml | grep -q "mountPath: /etc/nginx/security-headers.conf" \
  || fail "security-headers.conf is not mounted at /etc/nginx/security-headers.conf"
# The chart's copy keeps the image's style nonce (ADR 0008): style-src names the per-request nonce,
# sub_filter writes the same value into index.html, and neither 'unsafe-inline' nor 'unsafe-eval' appears.
web_cm=$(helm template iqvo-assets-control "$chart_dir" -f "$fx/platform-values.yaml" -f "$fx/app-values.yaml" \
  --set web.enabled=true --show-only templates/web-configmap.yaml)
grep -q "style-src 'self' 'nonce-\$request_id';" <<<"$web_cm" || fail "web CSP style-src lacks the per-request nonce"
grep -q "sub_filter '__CSP_NONCE__' '\$request_id';" <<<"$web_cm" || fail "web security headers do not substitute the nonce into index.html"
grep -q "sub_filter_once off;" <<<"$web_cm" || fail "web security headers: sub_filter_once must be off"
! grep -q "unsafe-inline\|unsafe-eval" <<<"$web_cm" || fail "web CSP must not allow unsafe-inline or unsafe-eval"
# ... and matches the image's copy (web/security-headers.conf) except for connect-src.
img_csp=$(grep "add_header Content-Security-Policy" "$chart_dir/../../web/security-headers.conf" | sed "s/connect-src [^;]*//")
cm_csp=$(grep "add_header Content-Security-Policy" <<<"$web_cm" | sed "s/connect-src [^;]*//; s/^ *//")
[ "$img_csp" = "$cm_csp" ] || fail "chart CSP drifted from web/security-headers.conf: $cm_csp vs $img_csp"
# --- telemetry (ADR 0017): every Go component, its own service name; otel.enabled=false renders no OTEL_* -------
for on in true false; do
  tel_file="$(mktemp)"
  helm template iqvo-assets-control "$chart_dir" -f "$all_file" --set otel.enabled=$on >"$tel_file"
  python3 - "$tel_file" "$on" <<'PY' || { rm -f "$tel_file"; fail "telemetry env (otel.enabled=$on)"; }
import sys, yaml
docs = [d for d in yaml.safe_load_all(open(sys.argv[1])) if d]
on = sys.argv[2] == "true"
api_cm = next(d for d in docs if d["kind"] == "ConfigMap" and d["metadata"]["name"] == "iqvo-assets-control")["data"]
envs = {"iqvo-assets-control": api_cm}
for d in docs:
    if d["kind"] == "Deployment" and d["metadata"]["name"].endswith(("-mcp", "-a2a")):
        c = d["spec"]["template"]["spec"]["containers"][0]
        envs[d["metadata"]["name"]] = {e["name"]: e.get("value") for e in c["env"]}
assert len(envs) == 3, sorted(envs)
for name, env in envs.items():
    assert env.get("LOG_LEVEL") == "info", (name, env)
    otel = {k: v for k, v in env.items() if k.startswith("OTEL_") or k == "ENVIRONMENT"}
    if not on:
        assert not otel, (name, otel)
        continue
    assert env["OTEL_SERVICE_NAME"] == name, (name, env["OTEL_SERVICE_NAME"])
    assert env["OTEL_EXPORTER_OTLP_ENDPOINT"] and env["ENVIRONMENT"] and env["SERVICE_VERSION"], (name, env)
PY
  rm -f "$tel_file"
done
echo "render_test: OK"
