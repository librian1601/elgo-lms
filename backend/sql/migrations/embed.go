// Package migrations embeds the goose SQL migrations, so that the server binary
// can apply them itself (the web installer does) while `make migrate-up` keeps
// reading the same files from disk.
package migrations

import "embed"

// FS holds every *.sql migration of this directory at its root.
//
//go:embed *.sql
var FS embed.FS
