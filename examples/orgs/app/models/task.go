// SPDX-License-Identifier: Apache-2.0

package models

import (
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/orgs"
)

// region: task

// Task is a task of a project: a child of a resource. A user sees the
// tasks of the projects they may view, and none other; the orgs:"resource"
// tag names the column that points at the project.
type Task struct {
	db.Model
	orgs.Owned
	ProjectID int64  `db:"project_id" orgs:"resource"`
	Title     string `db:"title"`
	Done      bool   `db:"done"`
}

// endregion
