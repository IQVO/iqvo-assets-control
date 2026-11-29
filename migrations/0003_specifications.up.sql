-- Specification documents (ADR 0008): every OpenAPI, AsyncAPI, MCP server card, MCP primitives
-- and A2A agent card document a snapshot read, stored ONCE per sha256 of its bytes
-- (specification_documents) and referenced per snapshot (specifications), so the retained snapshots
-- share the bytes of the documents that did not change. A reference is removed with its snapshot
-- (ON DELETE CASCADE); a document no snapshot references any more is removed by the prune that
-- dropped its last reference. Snapshots completed before this migration have no references.
CREATE TABLE specification_documents (
    sha256     TEXT PRIMARY KEY CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    size       INT NOT NULL CHECK (size >= 0),
    content    BYTEA NOT NULL,
    stored_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE specifications (
    snapshot_id  TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    ordinal      INT NOT NULL,
    system_id    TEXT NOT NULL,
    service_id   TEXT NOT NULL DEFAULT '',
    kind         TEXT NOT NULL CHECK (kind IN ('openapi', 'asyncapi', 'mcp-server-card', 'mcp-primitives', 'a2a-agent-card')),
    source       TEXT NOT NULL CHECK (source IN ('bundle', 'ecosystem')),
    path         TEXT NOT NULL,
    version      TEXT NOT NULL DEFAULT '',
    spec_version TEXT NOT NULL DEFAULT '',
    media_type   TEXT NOT NULL,
    sha256       TEXT NOT NULL REFERENCES specification_documents (sha256),
    size         INT NOT NULL,
    integrity    TEXT NOT NULL CHECK (integrity IN ('verified', 'mismatch', 'unlisted', 'unchecked')),
    repository   TEXT NOT NULL DEFAULT '',
    commit_sha   TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (snapshot_id, source, path)
);
CREATE INDEX specifications_system_idx ON specifications (snapshot_id, system_id, ordinal);
CREATE INDEX specifications_sha256_idx ON specifications (sha256);
