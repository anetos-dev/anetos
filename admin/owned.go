// SPDX-License-Identifier: Apache-2.0

package admin

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"anetos.dev/anetos/auth/rbac"
	"anetos.dev/anetos/db"
	"anetos.dev/anetos/orgs"
	"anetos.dev/anetos/web"
)

// An org-owned model's records (package orgs; D460, D554–D557): staff
// holding orgs.EnterAny see every org's, filter them by org, create a
// record in an org they pick first, and edit one in its own org.

// orgFilterChoices is how many orgs the Org filter's select lists.
const orgFilterChoices = 100

// orgFilter is an org-owned list's Org filter (?org=, the org's ID): the
// first orgs by name, and any org's ID from a link.
func orgFilter[T any]() Filter[T] {
	return Filter[T]{
		Name:  "org",
		Label: "Org",
		Apply: func(q *db.Q[T], v string) *db.Q[T] {
			id, _ := strconv.ParseInt(v, 10, 64) // one of load's choices
			return q.Where(db.C("org_id").Eq(id))
		},
		load: func(ctx context.Context, v string) ([]Choice, error) {
			list, err := db.Query[orgs.Org](ctx).OrderBy(db.C("name").Asc(), db.C("id").Asc()).Limit(orgFilterChoices).Get()
			if err != nil {
				return nil, err
			}
			var out []Choice
			seen := false
			for _, o := range list {
				id := strconv.FormatInt(o.ID, 10)
				seen = seen || id == v
				out = append(out, Choice{id, orgLabel(o)})
			}
			if id, err := strconv.ParseInt(v, 10, 64); err == nil && !seen {
				if o, err := db.Query[orgs.Org](ctx).Where(db.C("id").Eq(id)).First(); err == nil {
					out = append(out, Choice{v, orgLabel(o)})
				}
			}
			return out, nil
		},
	}
}

// orgLabel is an org's name in a choice: its slug tells two of a name
// apart.
func orgLabel(o orgs.Org) string {
	s := o.Name + " (" + o.Slug + ")"
	if o.DeletedAt != nil {
		s += ", deleted"
	}
	return s
}

// orgOf returns a row's org ID.
func (r *res[T, F]) orgOf(row T) int64 {
	v, _ := r.fields.value(reflect.ValueOf(row), "org_id").(int64)
	return v
}

// orgNames loads the orgs of rows, by ID: one query a page.
func (r *res[T, F]) orgNames(ctx context.Context, rows []T) (map[int64]orgs.Org, error) {
	if !r.in.owned || len(rows) == 0 {
		return nil, nil
	}
	var ids []any
	seen := map[int64]bool{}
	for _, row := range rows {
		if id := r.orgOf(row); !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	list, err := db.Query[orgs.Org](ctx).Where(db.C("id").In(ids...)).Get()
	if err != nil {
		return nil, err
	}
	out := make(map[int64]orgs.Org, len(list))
	for _, o := range list {
		out[o.ID] = o
	}
	return out, nil
}

// orgCell is a row's org: its name, linked to its admin page when the
// staff member may see the orgs pages and link is true (not in a cell
// that links to the record).
func (r *res[T, F]) orgCell(ctx context.Context, id int64, names map[int64]orgs.Org, link bool) template.HTML {
	o, ok := names[id]
	if !ok {
		return template.HTML(strconv.FormatInt(id, 10)) //nolint:gosec // a number
	}
	name := template.HTMLEscapeString(o.Name)
	if o.DeletedAt != nil {
		name += ` <span class="none">(deleted)</span>`
	}
	if u := r.p.orgURL(ctx, id); u != "" && link {
		return template.HTML(`<a href="` + template.HTMLEscapeString(u) + `">` + name + `</a>`) //nolint:gosec // escaped
	}
	return template.HTML(name) //nolint:gosec // escaped
}

// orgURL is an org's admin page, "" without the orgs resource or for
// staff who may not see it.
func (p *Panel) orgURL(ctx context.Context, id int64) string {
	res, ok := p.byName[p.orgsName]
	if !ok || !rbac.Can(ctx, res.info().perm("view")) {
		return ""
	}
	return p.base + "/" + p.orgsName + "/" + strconv.FormatInt(id, 10)
}

// liveOrg loads an org in use by its ID, as text.
func liveOrg(ctx context.Context, raw string) (*orgs.Org, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, db.ErrNotFound
	}
	return orgs.FindByID(ctx, id)
}

// inPickedOrg runs a new record's form and its creation in the org of
// ?org= (D555): its selects list that org's records, and the record is
// created there. Without it, the form's page asks for the org; creating
// needs it.
func (r *res[T, F]) inPickedOrg(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw := req.URL.Query().Get("org")
		if raw == "" {
			if req.Method != http.MethodGet {
				web.WriteError(w, req, web.Error(http.StatusBadRequest, "Pick the organization first."))
				return
			}
			next.ServeHTTP(w, req)
			return
		}
		org, err := liveOrg(req.Context(), raw)
		if err != nil {
			web.WriteError(w, req, web.Error(http.StatusNotFound, "No such organization in use."))
			return
		}
		next.ServeHTTP(w, req.WithContext(orgs.In(req.Context(), org)))
	})
}

// inRecordOrg runs a record's edit form and its save in the record's
// org (D556): its selects can't offer another org's records.
func (r *res[T, F]) inRecordOrg(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ctx := req.Context()
		k, ok := r.parseKey(req.PathValue("id"))
		if !ok {
			next.ServeHTTP(w, req) // the handler's 404
			return
		}
		row, err := r.query(ctx).Find(k)
		if err != nil {
			next.ServeHTTP(w, req) // the handler's 404, or its error
			return
		}
		org, err := orgs.FindByID(ctx, r.orgOf(row))
		if err != nil {
			web.WriteError(w, req, web.Error(http.StatusConflict, "Its organization is deleted: restore it first."))
			return
		}
		next.ServeHTTP(w, req.WithContext(orgs.In(ctx, org)))
	})
}

// orgPickPage is the first step of creating an org-owned record: the
// org (D555).
type orgPickPage struct {
	Search string
	Orgs   []orgPick
	More   bool
	Cancel string
}

type orgPick struct {
	Name, Slug, URL string
}

// orgPickLimit is how many orgs the picker lists.
const orgPickLimit = 50

// pickOrg shows the orgs in use, searched by name and slug, each
// leading to the form in it.
func (r *res[T, F]) pickOrg(c *web.Ctx) error {
	q := db.Query[orgs.Org](c).Where(db.C("deleted_at").IsNull())
	s := strings.TrimSpace(c.Query("q"))
	if s != "" {
		q = q.Where(db.Or(db.C("name").ContainsFold(s), db.C("slug").ContainsFold(s)))
	}
	list, err := q.OrderBy(db.C("name").Asc(), db.C("id").Asc()).Limit(orgPickLimit + 1).Get()
	if err != nil {
		return err
	}
	pp := orgPickPage{Search: s, Cancel: r.url("")}
	if len(list) > orgPickLimit {
		list, pp.More = list[:orgPickLimit], true
	}
	for _, o := range list {
		pp.Orgs = append(pp.Orgs, orgPick{o.Name, o.Slug, r.url("/new?org=" + strconv.FormatInt(o.ID, 10))})
	}
	return r.p.render(c, "orgpick", page{Title: "New " + strings.ToLower(r.Label) + ": which organization?",
		Crumbs: r.crumbs(navItem{Title: "New"}), Data: pp})
}

// orgRecords is an org-owned resource's line in an org's Records
// section (D557): nil for staff who may not view it.
func (r *res[T, F]) orgRecords(ctx context.Context, org *orgs.Org) (*orgRecordsView, error) {
	if !r.in.owned || !r.can(ctx, "view") {
		return nil, nil
	}
	n, err := r.query(orgs.In(ctx, org)).Count()
	if errors.Is(err, orgs.ErrRawSQL) {
		// A Query with SQL by hand naming an org-owned table: it runs
		// only across orgs, unfiltered.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	id := strconv.FormatInt(org.ID, 10)
	v := &orgRecordsView{Title: r.PluralLabel, Count: n, ListURL: r.url("?org=" + id)}
	if r.in.create && r.can(ctx, "create") {
		v.NewURL = r.url("/new?org=" + id)
		v.New = "New " + strings.ToLower(r.Label)
	}
	return v, nil
}

// orgRecordsView is a resource's line in an org's Records section.
type orgRecordsView struct {
	Title, ListURL, New, NewURL string
	Count                       int64
}
