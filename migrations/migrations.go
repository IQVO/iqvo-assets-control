// Package migrations embeds the golang-migrate SQL migrations, so the binary needs no migrations
// directory on disk.
package migrations

import "embed"

// FS holds every *.sql migration.
//
//go:embed *.sql
var FS embed.FS
