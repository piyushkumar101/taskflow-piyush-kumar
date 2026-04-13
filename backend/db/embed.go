package dbassets

import "embed"

// Files embeds SQL migrations and seed data so the container can bootstrap itself.
//
//go:embed migrations/*.sql seeds/*.sql
var Files embed.FS
