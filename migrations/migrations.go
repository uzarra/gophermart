// Package migrations содержит SQL-миграции схемы базы данных,
// встроенные в бинарник.
package migrations

import "embed"

// FS — встроенные файлы миграций (*.sql) для golang-migrate.
//
//go:embed *.sql
var FS embed.FS
