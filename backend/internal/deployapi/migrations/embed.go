// Package migrations holds deploy-api's SQL schema, applied at startup by database.Migrator.
package migrations

import "embed"

// FS contains the goose migration files, embedded into the binary.
//
//go:embed *.sql
var FS embed.FS
