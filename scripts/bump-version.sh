#!/usr/bin/env bash
# Declare the next release on develop: Chart.yaml version + appVersion and docker-compose.yml's defaults
# (images "v<version>", MCP_SERVER_VERSION and A2A_SERVICE_VERSION "<version>"). The release job on main tags exactly this version.
#
#     scripts/bump-version.sh 0.1.4
set -euo pipefail
new="${1:?usage: scripts/bump-version.sh <major.minor.patch>}"
[[ "$new" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "not a version: $new" >&2; exit 2; }
root="$(cd "$(dirname "$0")/.." && pwd)"
chart="$root/charts/iqvo-assets-control/Chart.yaml"
compose="$root/docker-compose.yml"
sed -i.bak -E "s/^version: .*/version: $new/; s/^appVersion: .*/appVersion: \"$new\"/" "$chart"
sed -i.bak -E "s/\\$\\{IAC_VERSION:-v[0-9.]+\\}/\${IAC_VERSION:-v$new}/g; s/\\$\\{MCP_SERVER_VERSION:-[0-9.]+\\}/\${MCP_SERVER_VERSION:-$new}/; s/\\$\\{A2A_SERVICE_VERSION:-[0-9.]+\\}/\${A2A_SERVICE_VERSION:-$new}/" "$compose"
sed -i.bak -E "s/\\(IAC_VERSION, default v[0-9.]+\\)/(IAC_VERSION, default v$new)/" "$root/README.md"
rm -f "$chart.bak" "$compose.bak" "$root/README.md.bak"
python3 "$root/deploy/compose/test_compose.py"
echo "declared v$new: commit, PR into develop, then the develop -> main release PR"
