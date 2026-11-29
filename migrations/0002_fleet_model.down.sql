-- Back to the 0001 landscape tables: the fleet model rows are dropped and completed snapshots
-- leave the history (their landscapes were never written in the old shape).
DROP TABLE IF EXISTS findings;
DROP TABLE IF EXISTS relationships;
DROP TABLE IF EXISTS resources;
DELETE FROM snapshots WHERE status = 'completed';
CREATE TABLE domains (
    snapshot_id TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    id          TEXT NOT NULL,
    name        TEXT NOT NULL,
    summary     TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    type_org    TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (snapshot_id, id)
);

CREATE TABLE applications (
    snapshot_id    TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    id             TEXT NOT NULL,
    name           TEXT NOT NULL,
    kind           TEXT NOT NULL,
    domain_id      TEXT NOT NULL DEFAULT '',
    classification TEXT NOT NULL DEFAULT '',
    tier           TEXT NOT NULL DEFAULT '',
    purpose        TEXT NOT NULL DEFAULT '',
    description    TEXT NOT NULL DEFAULT '',
    repository     TEXT NOT NULL DEFAULT '',
    tags           TEXT[] NOT NULL DEFAULT '{}',
    owners         TEXT[] NOT NULL DEFAULT '{}',
    publishes      TEXT[] NOT NULL DEFAULT '{}',
    standard_level TEXT NOT NULL,
    bundle_version TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (snapshot_id, id)
);

CREATE TABLE assets (
    snapshot_id    TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    id             TEXT NOT NULL,
    application_id TEXT NOT NULL,
    ordinal        INT NOT NULL,
    kind           TEXT NOT NULL,
    version        TEXT NOT NULL DEFAULT '',
    spec_version   TEXT NOT NULL DEFAULT '',
    exposure       TEXT NOT NULL DEFAULT '',
    documents      TEXT[] NOT NULL DEFAULT '{}',
    PRIMARY KEY (snapshot_id, application_id, id)
);

CREATE TABLE operations (
    snapshot_id    TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    application_id TEXT NOT NULL,
    asset_id       TEXT NOT NULL,
    ordinal        INT NOT NULL,
    id             TEXT NOT NULL,
    kind           TEXT NOT NULL,
    summary        TEXT NOT NULL DEFAULT '',
    method         TEXT NOT NULL DEFAULT '',
    path           TEXT NOT NULL DEFAULT '',
    channel        TEXT NOT NULL DEFAULT '',
    event_types    TEXT[] NOT NULL DEFAULT '{}',
    effect         TEXT NOT NULL DEFAULT '',
    authority      TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (snapshot_id, application_id, asset_id, ordinal)
);

CREATE TABLE event_types (
    snapshot_id        TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    type               TEXT NOT NULL,
    name               TEXT NOT NULL,
    entity             TEXT NOT NULL DEFAULT '',
    domain_id          TEXT NOT NULL DEFAULT '',
    producer_id        TEXT NOT NULL,
    channel            TEXT NOT NULL,
    channels           TEXT[] NOT NULL DEFAULT '{}',
    stream             TEXT NOT NULL,
    consumer_ids       TEXT[] NOT NULL DEFAULT '{}',
    no_consumer_reason TEXT NOT NULL DEFAULT '',
    summary            TEXT NOT NULL DEFAULT '',
    version            TEXT NOT NULL DEFAULT '',
    description        TEXT NOT NULL DEFAULT '',
    schema             JSONB,
    PRIMARY KEY (snapshot_id, type)
);

CREATE TABLE relations (
    snapshot_id  TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    id           TEXT NOT NULL,
    kind         TEXT NOT NULL,
    technology   TEXT NOT NULL,
    from_app     TEXT NOT NULL,
    to_app       TEXT NOT NULL,
    asset_id     TEXT NOT NULL DEFAULT '',
    operation_id TEXT NOT NULL DEFAULT '',
    method       TEXT NOT NULL DEFAULT '',
    path         TEXT NOT NULL DEFAULT '',
    channel      TEXT NOT NULL DEFAULT '',
    event_types  TEXT[] NOT NULL DEFAULT '{}',
    provenance   TEXT NOT NULL,
    business     JSONB,
    PRIMARY KEY (snapshot_id, id)
);
CREATE INDEX relations_from_idx ON relations (snapshot_id, from_app);
CREATE INDEX relations_to_idx ON relations (snapshot_id, to_app);

CREATE TABLE relation_evidence (
    snapshot_id TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    relation_id TEXT NOT NULL,
    ordinal     INT NOT NULL,
    repository  TEXT NOT NULL,
    commit_sha  TEXT NOT NULL DEFAULT '',
    path        TEXT NOT NULL,
    note        TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (snapshot_id, relation_id, ordinal)
);

CREATE TABLE findings (
    snapshot_id    TEXT NOT NULL REFERENCES snapshots (id) ON DELETE CASCADE,
    id             TEXT NOT NULL,
    ordinal        INT NOT NULL,
    code           TEXT NOT NULL,
    severity       TEXT NOT NULL,
    subject_type   TEXT NOT NULL,
    subject_id     TEXT NOT NULL,
    application_id TEXT NOT NULL DEFAULT '',
    message        TEXT NOT NULL,
    evidence       JSONB NOT NULL DEFAULT '[]',
    PRIMARY KEY (snapshot_id, id)
);

