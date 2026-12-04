-- ADR 0012: journeys are a new resource type, one row per journey of a completed snapshot (the
-- stories of config/journeys with their hand-offs proven from the flows). Snapshots completed
-- before keep their model and simply have no journeys.
ALTER TABLE resources DROP CONSTRAINT resources_type_check;
ALTER TABLE resources ADD CONSTRAINT resources_type_check CHECK (type IN ('domain', 'system', 'service', 'container',
    'message', 'channel', 'flow', 'entity', 'owner', 'actor', 'agent-surface', 'journey'));
