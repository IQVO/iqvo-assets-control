-- The fleet model in EventCatalog's primitives (ADR 0004) replaces the landscape tables of 0001:
-- every resource, relationship and finding of a completed snapshot is one row, keyed by
-- snapshot_id and removed with its snapshot. The document is the resource's published shape
-- (apis/openapi.yaml); the typed columns are what a query selects on; `ordinal` keeps the model's
-- own order (byte order of ids, findings by severity), which a collation could change.
DROP TABLE IF EXISTS findings;
DROP TABLE IF EXISTS relation_evidence;
DROP TABLE IF EXISTS relations;
DROP TABLE IF EXISTS event_types;
DROP TABLE IF EXISTS operations;
DROP TABLE IF EXISTS assets;
DROP TABLE IF EXISTS applications;
DROP TABLE IF EXISTS domains;

-- Snapshots completed under the old model have no fleet model to read: they leave the history.
DELETE FROM snapshots WHERE status = 'completed';

CREATE TABLE resources (
    snapshot_id TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    type        TEXT NOT NULL CHECK (type IN ('domain', 'system', 'service', 'message', 'channel', 'flow', 'entity',
                                              'owner', 'actor')),
    id          TEXT NOT NULL,
    ordinal     INT NOT NULL,
    domain_id   TEXT NOT NULL DEFAULT '',
    system_id   TEXT NOT NULL DEFAULT '',
    doc         JSONB NOT NULL,
    PRIMARY KEY (snapshot_id, type, id)
);
CREATE INDEX resources_system_idx ON resources (snapshot_id, system_id);

CREATE TABLE relationships (
    snapshot_id TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    id          TEXT NOT NULL,
    ordinal     INT NOT NULL,
    type        TEXT NOT NULL,
    from_key    TEXT NOT NULL,
    to_key      TEXT NOT NULL,
    doc         JSONB NOT NULL,
    PRIMARY KEY (snapshot_id, id)
);
CREATE INDEX relationships_from_idx ON relationships (snapshot_id, from_key);
CREATE INDEX relationships_to_idx ON relationships (snapshot_id, to_key);

CREATE TABLE findings (
    snapshot_id TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    id          TEXT NOT NULL,
    ordinal     INT NOT NULL,
    code        TEXT NOT NULL,
    severity    TEXT NOT NULL CHECK (severity IN ('info', 'warning', 'error')),
    system_id   TEXT NOT NULL DEFAULT '',
    doc         JSONB NOT NULL,
    PRIMARY KEY (snapshot_id, id)
);
CREATE INDEX findings_system_idx ON findings (snapshot_id, system_id);
