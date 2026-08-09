package migrations

import "embed"

// FS is embedded so migrations work independently of the process working directory.
//
//go:embed *.sql
var FS embed.FS
