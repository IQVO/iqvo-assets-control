// Package config embeds the committed configuration files of iqvo-assets-control, so the binary
// needs no file on disk.
package config

import _ "embed"

// Applications is config/applications.yaml: the non-context applications and extra domains.
//
//go:embed applications.yaml
var Applications []byte
