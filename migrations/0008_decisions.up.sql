-- ADR 0016: decision records (the `docs/adr/*.md` of every repository) are a new resource type, one
-- row per record of a completed snapshot. Their texts are stored ONCE per sha256 in
-- specification_documents, next to the specification documents, and are kept while a retained
-- snapshot's decision row names the digest (the prune reads it through the index below). Snapshots
-- completed before keep their model and simply have no decisions.
ALTER TABLE resources DROP CONSTRAINT resources_type_check;
ALTER TABLE resources ADD CONSTRAINT resources_type_check CHECK (type IN ('domain', 'system', 'service', 'container',
    'message', 'channel', 'flow', 'entity', 'owner', 'actor', 'agent-surface', 'journey', 'decision'));
CREATE INDEX resources_decision_sha256_idx ON resources ((doc->>'sha256')) WHERE type = 'decision';
