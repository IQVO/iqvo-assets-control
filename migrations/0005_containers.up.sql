-- ADR 0009: a bounded context is one service whose former per-interface services are its interfaces
-- (inside the service document), and what runs it are its containers: a new resource type, one row
-- per container of a completed snapshot. Snapshots completed before keep their per-interface
-- services and simply have no containers.
ALTER TABLE resources DROP CONSTRAINT resources_type_check;
ALTER TABLE resources ADD CONSTRAINT resources_type_check CHECK (type IN ('domain', 'system', 'service', 'container',
    'message', 'channel', 'flow', 'entity', 'owner', 'actor'));

-- A specification document names the service it belongs to (now the merged one) and the interface
-- of that service it describes (the per-interface service id it named before).
ALTER TABLE specifications ADD COLUMN interface_id TEXT NOT NULL DEFAULT '';
