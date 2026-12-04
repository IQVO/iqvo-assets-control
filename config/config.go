// Package config embeds the committed configuration files of iqvo-assets-control, so the binary
// needs no file on disk.
package config

import "embed"

// Applications is config/applications.yaml: the non-context applications and extra domains.
//
//go:embed applications.yaml
var Applications []byte

// Journeys is config/journeys/: one `<id>.yaml` per end-to-end journey plus the README that
// explains the format (ADR 0012). The whole folder is embedded, so it may hold no journey yet.
//
//go:embed journeys
var Journeys embed.FS
