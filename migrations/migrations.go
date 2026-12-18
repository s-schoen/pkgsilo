// Package migrations embeds the SQL migrations of the database, one goose file per migration. core/migration applies
// them.
package migrations

import "embed"

// FS holds the migration files, at its root.
//
//go:embed *.sql
var FS embed.FS
