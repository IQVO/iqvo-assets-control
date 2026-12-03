# syntax=docker/dockerfile:1.7
#
# iqvo-assets-control web UI image, fleet-standard packaging: multi-stage
# (node build -> nginx-unprivileged runtime, uid 101, port 8080), digest-pinned
# bases (same digests as warehouse-console), static output served read-only.
#
# Build from this directory. In the cluster the web gateway routes
# /assets-control/ here, so the cluster image is built with that base:
#
#   docker build --build-arg VITE_BASE=/assets-control/ -t ghcr.io/iqvo/iqvo-assets-control-web:local .
#
# The API base URL is NOT baked in: /config.json ({"apiBaseUrl": ...}) is read
# at runtime (mount a ConfigMap over /usr/share/nginx/html/config.json).
# Mock mode (MSW + fixtures) is dev-only and never part of this build.

# Builder: Debian/glibc so the platform-specific optional dependencies Vite 8
# pulls in (@rolldown/binding-linux-*-gnu, lightningcss-*, @oxlint/binding-*)
# resolve from the committed lockfile via `npm ci` (hash-verified).
FROM node:26-bookworm-slim@sha256:662933cf47f013bc8e4beb31a6116448427a82057ba7c42c97e4c5ba766504c2 AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm \
    npm ci --no-audit --no-fund
COPY . .
ARG VITE_BASE=/
ENV VITE_BASE=${VITE_BASE}
RUN npm run build && printf 'ok\n' > dist/healthz

# --- runtime stage ---
FROM nginxinc/nginx-unprivileged:1.31-alpine@sha256:b5047b9b76845eac124358373c6852377c52e4b05834a47647e955dd91cb8f1e AS runtime
# apk upgrade picks up CVE fixes published since the base image was rebuilt;
# the explicit floors match warehouse-console's runtime stage (trivy HIGHs).
USER root
RUN apk upgrade --no-cache && apk add --no-cache 'libexpat>=2.10.0-r0' 'pcre2>=10.49-r0' 'tiff>=4.7.2-r0' 'libx11>=1.8.14-r0'
USER nginx
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY security-headers.conf /etc/nginx/security-headers.conf
COPY --from=build --chown=nginx:nginx /app/dist /usr/share/nginx/html
EXPOSE 8080
