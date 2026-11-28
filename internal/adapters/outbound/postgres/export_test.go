package postgres

// DBFor exposes, to the external integration tests, the statement runner a repository uses on a
// pool: the pool itself, or its read-only view when NewReadOnlyPool opened it.
var DBFor = dbFor
