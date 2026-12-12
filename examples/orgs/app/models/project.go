// SPDX-License-Identifier: Apache-2.0

package models

import (
	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/orgs"
)

// region: project

// Project is a project of an org: a resource, on which roles are given
// (ScopeKind). Embedding orgs.Owned adds org_id, which package db fills on
// insert and filters every statement by; setupOrgs lists the model with
// Orgs.Own.
type Project struct {
	db.Model // id, created_at, updated_at
	orgs.Owned
	Name        string `db:"name"`
	Description string `db:"description"`
}

// ScopeKind makes projects a resource: the rbac scope kind of their
// grants ("project:7"), declared with Registry.DeclareResource.
func (Project) ScopeKind() string { return "project" }

// Scope is the project's chain from its org ("org:3/project:7"): what
// rbac's checks and orgs' functions take.
func (p Project) Scope() rbac.Scope {
	return rbac.ChainOf(rbac.ScopeOf(orgs.Kind, p.OrgID), rbac.ScopeOf("project", p.ID))
}

// endregion
