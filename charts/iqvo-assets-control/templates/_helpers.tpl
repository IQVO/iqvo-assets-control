{{- define "iqvo-assets-control.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "iqvo-assets-control.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/* The read-only MCP component: <fullname>-mcp. */}}
{{- define "iqvo-assets-control.mcpFullname" -}}
{{- printf "%s-mcp" (include "iqvo-assets-control.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* The read-only A2A agent component: <fullname>-a2a (ADR 0010). */}}
{{- define "iqvo-assets-control.a2aFullname" -}}
{{- printf "%s-a2a" (include "iqvo-assets-control.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* The web UI component: <fullname>-frontend (the web gateway proxies only to *-frontend Services). */}}
{{- define "iqvo-assets-control.webFullname" -}}
{{- printf "%s-frontend" (include "iqvo-assets-control.fullname" .) | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "iqvo-assets-control.selectorLabels" -}}
app.kubernetes.io/name: {{ include "iqvo-assets-control.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "iqvo-assets-control.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "iqvo-assets-control.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "iqvo-assets-control.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "iqvo-assets-control.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/* Image tag default: "v" + appVersion. The release job tags both images v<version> and stamps the chart's
     appVersion <version>, and pushes the CHART to oci://ghcr.io/iqvo under the image's name at <version> -- so the
     bare appVersion would resolve to the Helm chart manifest, not the image (warehouse-infra pins the tag itself). */}}
{{- define "iqvo-assets-control.imageTag" -}}
{{- .Values.image.tag | default (printf "v%s" (trimPrefix "v" .Chart.AppVersion)) }}
{{- end }}

{{- define "iqvo-assets-control.image" -}}
{{- printf "%s:%s" .Values.image.repository (include "iqvo-assets-control.imageTag" .) }}
{{- end }}

{{- define "iqvo-assets-control.webImage" -}}
{{- printf "%s:%s" .Values.web.image.repository (.Values.web.image.tag | default (printf "v%s" (trimPrefix "v" .Chart.AppVersion))) }}
{{- end }}

{{/* MCP_SERVER_VERSION: mcp.serverVersion, else appVersion (never empty: cmd/mcp refuses an empty one). */}}
{{- define "iqvo-assets-control.mcpServerVersion" -}}
{{- .Values.mcp.serverVersion | default .Chart.AppVersion }}
{{- end }}

{{/* SERVICE_VERSION (the Agent Card's version): a2a.serverVersion, else appVersion (never empty: cmd/a2a refuses an empty one). */}}
{{- define "iqvo-assets-control.a2aServerVersion" -}}
{{- .Values.a2a.serverVersion | default .Chart.AppVersion }}
{{- end }}

{{/* A2A_AGENT_URL: the absolute URL the Agent Card advertises. a2a.agentUrl when set (the Agent Router's address),
     else this release's in-cluster Service DNS. */}}
{{- define "iqvo-assets-control.a2aAgentUrl" -}}
{{- .Values.a2a.agentUrl | default (printf "http://%s.%s.svc.cluster.local:%s/" (include "iqvo-assets-control.a2aFullname" .) .Release.Namespace (include "iqvo-assets-control.port" .Values.a2a.addr)) }}
{{- end }}

{{- define "iqvo-assets-control.databaseSecretName" -}}
{{- default (printf "%s-db" (include "iqvo-assets-control.fullname" .)) .Values.database.existingSecret }}
{{- end }}

{{/* Mandatory values and guards: the service runs on real PostgreSQL only (ADR 0003). */}}
{{- define "iqvo-assets-control.require" -}}
{{- if lt (int .Values.replicaCount) 1 -}}
{{- fail "replicaCount must be at least 1" -}}
{{- end -}}
{{- if and (not .Values.database.url) (not .Values.database.existingSecret) -}}
{{- fail "database.url or database.existingSecret is required: iqvo-assets-control runs on PostgreSQL only" -}}
{{- end -}}
{{- if lt (int .Values.terminationGracePeriodSeconds) 30 -}}
{{- fail "terminationGracePeriodSeconds must be at least 30 (20 s HTTP shutdown plus the import worker's pass; the mcp preStop sleep plus its drain)" -}}
{{- end -}}
{{- if and .Values.web.enabled (not .Values.web.config.apiBaseUrl) -}}
{{- fail "web.config.apiBaseUrl is required when web.enabled (the UI reads it from /config.json)" -}}
{{- end -}}
{{- /* An enabled plugin needs its platform value, or Kong runs it misconfigured. */ -}}
{{- $cors := .Values.kongPlugins.cors -}}
{{- if $cors.enabled -}}
{{- $origins := include "iqvo-assets-control.corsOrigins" . | fromJsonArray -}}
{{- if not $origins -}}
{{- fail "kongPlugins.cors.enabled needs kongPlugins.cors.origin (the exact web origin; warehouse-infra's _platform.yaml supplies it) or kongPlugins.cors.origins" -}}
{{- end -}}
{{- if has "*" $origins -}}
{{- fail "kongPlugins.cors: origin \"*\" is refused (the endpoints are unauthenticated): name the exact web origin" -}}
{{- end -}}
{{- end -}}
{{- if and .Values.kongPlugins.opentelemetry.enabled (not .Values.kongPlugins.opentelemetry.tracesEndpoint) -}}
{{- fail "kongPlugins.opentelemetry.enabled needs kongPlugins.opentelemetry.tracesEndpoint (warehouse-infra's _platform.yaml supplies it)" -}}
{{- end -}}
{{- end -}}

{{/* The CORS origins as a JSON list: kongPlugins.cors.origin (the platform's string key) first, then any
kongPlugins.cors.origins entries, without duplicates. */}}
{{- define "iqvo-assets-control.corsOrigins" -}}
{{- $cors := .Values.kongPlugins.cors -}}
{{- $origins := list -}}
{{- with $cors.origin }}{{- $origins = append $origins . -}}{{- end -}}
{{- range $cors.origins }}{{- $origins = append $origins . -}}{{- end -}}
{{- $origins | uniq | toJson -}}
{{- end -}}

{{/* A route's parentRefs (the list passed in), rendered under spec.parentRefs. */}}
{{- define "iqvo-assets-control.parentRefs" -}}
{{- range . }}
- name: {{ .name }}
  {{- if .namespace }}
  namespace: {{ .namespace }}
  {{- end }}
  {{- if .sectionName }}
  sectionName: {{ .sectionName }}
  {{- end }}
{{- end }}
{{- end -}}

{{/* The comma-separated names of the enabled KongPlugins, for the api route's konghq.com/plugins annotation. */}}
{{- define "iqvo-assets-control.kongPluginNames" -}}
{{- $names := list -}}
{{- range $name, $cfg := .Values.kongPlugins -}}
{{- if $cfg.enabled -}}
{{- $names = append $names (printf "%s-%s" (include "iqvo-assets-control.fullname" $) $name) -}}
{{- end -}}
{{- end -}}
{{- join "," $names -}}
{{- end -}}

{{/* The port of a listen address (":8090", "0.0.0.0:8090" -> 8090). */}}
{{- define "iqvo-assets-control.port" -}}
{{- regexReplaceAll "^.*:" . "" -}}
{{- end -}}

{{/* The telemetry env of one Go component (ADR 0017), as a name/value map. ctx: root, suffix, version (empty when
     the component renders SERVICE_VERSION itself). */}}
{{- define "iqvo-assets-control.telemetryEnv" -}}
LOG_LEVEL: {{ .root.Values.logLevel | quote }}
{{- if .root.Values.otel.enabled }}
OTEL_EXPORTER_OTLP_ENDPOINT: {{ .root.Values.otel.endpoint | quote }}
OTEL_SERVICE_NAME: {{ printf "%s%s" .root.Values.otel.serviceName .suffix | quote }}
ENVIRONMENT: {{ .root.Values.environment | quote }}
{{- with .version }}
SERVICE_VERSION: {{ . | quote }}
{{- end }}
{{- end }}
{{- end -}}
