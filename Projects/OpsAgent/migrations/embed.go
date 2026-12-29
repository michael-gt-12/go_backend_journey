package migrations

import "embed"

// FS embeds all SQL migration files for startup migration execution.
//
//go:embed *.sql
var FS embed.FS
