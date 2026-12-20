DROP INDEX IF EXISTS resources_decision_sha256_idx;
DELETE FROM resources WHERE type = 'decision';
ALTER TABLE resources DROP CONSTRAINT resources_type_check;
ALTER TABLE resources ADD CONSTRAINT resources_type_check CHECK (type IN ('domain', 'system', 'service', 'container',
    'message', 'channel', 'flow', 'entity', 'owner', 'actor', 'agent-surface', 'journey'));
