// SPDX-License-Identifier: Apache-2.0

// Package migrations holds the database migrations and seeders. Add a
// migration with `go tool anetos make:migration create_posts_table`; each
// file adds itself to All.
package migrations

import (
	"context"

	"anetos.dev/anetos/db/migrate"

	"anetos.dev/anetos/examples/orgs/database/demo"
)

// All is the application's migration set.
var All = migrate.NewSet("app")

// Seeders fill the database with data (`go run . db:seed`): demo makes
// two orgs with their members, teams, projects and tasks.
var Seeders = []migrate.Seeder{
	{Name: "demo", Run: func(ctx context.Context) error {
		_, err := demo.Seed(ctx)
		return err
	}},
}
