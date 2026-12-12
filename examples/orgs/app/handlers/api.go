// SPDX-License-Identifier: Apache-2.0

package handlers

import (
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/web"

	"anetos.dev/anetos/examples/orgs/app/access"
	"anetos.dev/anetos/examples/orgs/app/models"
)

// TaskJSON is a task in the API's answers.
type TaskJSON struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// TaskList is the API's list of a project's tasks.
type TaskList struct {
	Tasks []TaskJSON `json:"tasks"`
}

// region: api

// ListTasks lists a project's tasks: GET /api/orgs/{org}/projects/{id}/tasks,
// with a token. The filters are the same as the pages': a token limited
// to another project of the org gets a 404.
func ListTasks(c *web.Ctx, in ProjectID) (TaskList, error) {
	project, err := db.Find[models.Project](c, in.ID)
	if err != nil {
		return TaskList{}, err
	}
	rows, err := db.Query[models.Task](c).Where(models.TaskCols.ProjectID.Eq(project.ID)).OrderBy(models.TaskCols.ID.Asc()).Get()
	if err != nil {
		return TaskList{}, err
	}
	list := TaskList{Tasks: []TaskJSON{}}
	for _, t := range rows {
		list.Tasks = append(list.Tasks, TaskJSON{ID: t.ID, Title: t.Title, Done: t.Done})
	}
	return list, nil
}

// endregion

// AddTask adds a task to a project: POST /api/orgs/{org}/projects/{id}/tasks.
func AddTask(c *web.Ctx, in TaskInput) (TaskJSON, error) {
	project, err := visible(c, in.ID, access.EditTasks)
	if err != nil {
		return TaskJSON{}, err
	}
	t := models.Task{ProjectID: project.ID, Title: in.Title}
	if err := db.Create(c, &t); err != nil {
		return TaskJSON{}, err
	}
	return TaskJSON{ID: t.ID, Title: t.Title, Done: t.Done}, nil
}
