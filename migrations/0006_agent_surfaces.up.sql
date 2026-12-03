-- ADR 0010: the registry is the estate's agent registry. Every MCP tool and A2A skill a bundle
-- declares is a new resource type, one row per agent surface of a completed snapshot. Snapshots
-- completed before keep their model and simply have no agent surfaces.
ALTER TABLE resources DROP CONSTRAINT resources_type_check;
ALTER TABLE resources ADD CONSTRAINT resources_type_check CHECK (type IN ('domain', 'system', 'service', 'container',
    'message', 'channel', 'flow', 'entity', 'owner', 'actor', 'agent-surface'));
