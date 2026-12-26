# ADR 0017: Fleet observability standard v2

Status: accepted (2026-12-25). No API, event contract, schema, migration or auth change.

## Context

The three binaries (`cmd/api`, `cmd/mcp`, `cmd/a2a`) emitted plain slog JSON and nothing else: no traces, no
metrics, no trace ids in logs. The MCP and A2A adapters already opened spans, on a provider nobody installed.

## Decision

1. Every binary calls `telemetry.Setup` (OTLP/gRPC traces and metrics, W3C TraceContext and Baggage, Go runtime
   metrics, non-blocking, flushed on shutdown) before it opens a pool, with its own `OTEL_SERVICE_NAME`
   (`iqvo-assets-control`, `-mcp`, `-a2a`), `SERVICE_VERSION` and `ENVIRONMENT`. No sampler is hard-coded.
2. Logs are slog JSON on stdout at `LOG_LEVEL`, wrapped in `telemetry.WithTraceContext`.
3. One HTTP chain (`internal/adapters/httpobs`): request id, span, duration and active-request metrics, request
   log, panic recovery; `/healthz` and `/readyz` are excluded. The routers here are `net/http` ServeMuxes:
   `httpobs.WrapServeMux` registers the same patterns on a chi router only to name the route template.
4. The GitHub client's transport is `otelhttp`; both pgx pools carry `otelpgx` (statement text, never bound
   values) and pool statistics.
5. Each claimed import is one `snapshot.import` span, the parent of its GitHub and database spans.
6. Business counters, behind `ports.ImportObserver`: `assets_control.snapshot.imports` and
   `assets_control.bundle.pushes`, both by `outcome` and `reason`.
7. An A2A span carries only an advertised skill id; any other is `unknown`.
8. The chart's `otel.{enabled,endpoint,serviceName}`, `environment` and `logLevel` reach every Go component.

## Consequences

- The service has no Kafka (ADR 0001, 0003), so no producer or consumer spans apply.
- The web pod is nginx serving static files (no server-side rendering) and emits no telemetry from this repo.
- Calls to GitHub carry a `traceparent` header.
- Without a Collector, telemetry is dropped silently and the service runs as before.
- Error text never reaches a span: query spans keep only the SQLSTATE (`outbound/pgtrace`) and the import span records the
  failed stage, not the cause.
