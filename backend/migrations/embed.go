// Package migrations embeds the versioned SQL migration files.
//
// Files are named NNNNNN_description.up.sql / NNNNNN_description.down.sql and
// are applied in version order by internal/database.Migrator.
package migrations

import "embed"

// FS contains all *.sql migration files.
//
//go:embed *.sql
var FS embed.FS
