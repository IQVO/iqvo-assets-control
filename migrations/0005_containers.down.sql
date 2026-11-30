ALTER TABLE specifications DROP COLUMN interface_id;
DELETE FROM resources WHERE type = 'container';
ALTER TABLE resources DROP CONSTRAINT resources_type_check;
ALTER TABLE resources ADD CONSTRAINT resources_type_check CHECK (type IN ('domain', 'system', 'service', 'message',
    'channel', 'flow', 'entity', 'owner', 'actor'));
