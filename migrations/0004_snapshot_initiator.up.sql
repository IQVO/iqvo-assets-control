-- ADR 0007: an import request made through the MCP tool request_snapshot_refresh is attributed to
-- the agent that asked for it (Agentic Standard v2 initiated_by). Unattributed requests (REST, the
-- schedule, the boot import) keep both columns empty.
ALTER TABLE snapshots
    ADD COLUMN initiated_by  TEXT NOT NULL DEFAULT '',
    ADD COLUMN initiated_via TEXT NOT NULL DEFAULT '';
