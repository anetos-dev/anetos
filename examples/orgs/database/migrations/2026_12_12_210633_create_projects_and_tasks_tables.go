// SPDX-License-Identifier: Apache-2.0

package migrations

import (
	"errors"

	"anetos.dev/anetos/db/migrate"
	"anetos.dev/anetos/orgs"
)

// region: migration
func init() {
	All.AddFunc("2026_12_12_210633_create_projects_and_tasks_tables",
		func(s *migrate.Schema) error {
			return errors.Join(
				s.Create("projects", func(t *migrate.Table) {
					t.ID()
					orgs.OwnedColumns(t) // org_id, its foreign key, and a unique (org_id, id)
					t.String("name", 255)
					t.Text("description")
					t.Timestamps()
				}),
				s.Create("tasks", func(t *migrate.Table) {
					t.ID()
					orgs.OwnedColumns(t)
					t.ForeignID("project_id")
					// (org_id, project_id) to the project's (org_id, id): the
					// database refuses a task under another org's project.
					orgs.References(t, "project_id", "projects").CascadeOnDelete()
					t.String("title", 255)
					t.Boolean("done").Default(false)
					t.Timestamps()
				}))
		},
		func(s *migrate.Schema) error {
			return errors.Join(s.DropIfExists("tasks"), s.DropIfExists("projects"))
		},
	)
}

// endregion
