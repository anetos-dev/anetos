// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"anetos.dev/anetos/internal/naming"
)

// OrgCrudKinds are the values of make:crud's --org: a resource (roles are
// given on each row; "" and "resource"), an open resource (every member
// sees its rows) and org-wide data (every member sees it, changing it
// takes an org permission).
var OrgCrudKinds = []string{"resource", "open", "shared"}

// OrgCrudNestings are the values of make:crud's --nesting, for a child
// (--parent): its list and form under its parent and its own pages at its
// path (shallow), every page under the whole chain from its resource
// (full), or its list and form on its parent's page (inline).
var OrgCrudNestings = []string{"shallow", "full", "inline"}

// OrgCrudOptions say what [MakeOrgCrud] makes. Since v0.9.
type OrgCrudOptions struct {
	// Kind is one of [OrgCrudKinds], "" for a child (Parent set).
	Kind string
	// Parent is the model of a child's parent: an org-owned resource, open
	// resource or child.
	Parent string
	// Nesting is one of [OrgCrudNestings], "" for shallow; children only.
	Nesting string
}

// OrgCrudResult is what [MakeOrgCrud] did. Since v0.9.
type OrgCrudResult struct {
	// Created are the files written, relative to the project.
	Created []string
	// Edited are the files changed, each with what changed.
	Edited [][2]string
	// Manual says what to add by hand where the app's own edits moved
	// what make:crud looks for.
	Manual []string
	// Plural is the name of the handler type and of the routes function.
	Plural string
	// Path is the list's URL path in the org ("" for an inline child),
	// with {org} and its parents' wildcards.
	Path string
	// API says the project is an API project.
	API bool
	// SPA is the API project's single-page app ([SPAFramework]);
	// SPAPages says make:crud wrote the kind's pages into it (where it
	// writes none yet, the app builds them on the endpoints).
	SPA      string
	SPAPages bool
	// Kind is the kind made: resource, open, shared or child.
	Kind string
}

// orgAncestor is a model of a child's chain, from its resource down to its
// parent.
type orgAncestor struct {
	Model                  string // Project
	Param                  string // project: its wildcard in a child's URLs, {project}
	Table                  string // projects
	Path                   string // projects: its URL path
	Words, AWords, PluralW string // project, a project, projects: in sentences
	Var                    string // projectID: its id's variable
	Plural                 string // Projects: its handlers' and routes' name
	Helper                 string // project: its tests' helpers' prefix
	Prev                   string // the model before it in a child's URL chain
	RowVar, PrevRow        string // projectRow: its row's variable, and the one before it's
	LastRow                string // the chain's last row's variable
	// Link is its column naming the ancestor before it in the chain
	// (ProjectID), "" for the resource.
	Link string
	// ResGo is a child's column naming its resource ("" for the resource).
	ResGo string
}

// orgCrud is what the make:crud --org templates see beyond crudData.
type orgCrud struct {
	Kind     string // resource, open, shared, child
	Resource bool   // a resource or an open resource
	Open     bool   // the kind (or a child's resource) is open
	Shared   bool
	Child    bool
	Full     bool // a child's pages under its whole chain
	Inline   bool // a child's list and form on its parent's page
	RKind    string
	// A child's resource and parent (the same when the parent is the
	// resource), the chain its list URL names ([Parent], or every
	// ancestor when Full) and the arguments of its parent's page's URL,
	// from its views' parents (p).
	Res, Parent orgAncestor
	ParentIsRes bool
	Chain       []orgAncestor
	ParentArgs  string
	// A child's columns: its resource's (ResGo, ResCol, ResTag), its
	// parent's when that isn't the resource (ParGo, ParCol), and the one
	// naming its parent (ParentLink).
	ResGo, ResCol, ResTag, ResTable string
	ParGo, ParCol, ParTable         string
	ParentLink                      string
	ListPath, OwnPath               string // a child's list's and own pages' paths in the org
	ListArgs, OwnPre                string // their URLs' arguments from its parents (p)
	// UpLines find, from its parent's row (parent), the ids its list's URL
	// needs (UpArgs), for the parent's page.
	UpLines []string
	UpArgs  string
	// TestUpLines and TestListPath are the same in the test, which builds
	// the list's path with {org} in it.
	TestUpLines  []string
	TestListPath string
	// TestLoads find a full child's ancestors from its row (anc<i>, the
	// resource anc0), and TestSwaps are the ancestors whose id its tests
	// swap for a sibling's: its URL then finds nothing.
	TestLoads []string
	TestSwaps []orgTestSwap
	// The kind's permissions, roles and their names.
	PView, PCreate, PEdit, PDelete, PPeople, PManage string
	RManager, REditor, RViewer                       string
	NManager, NEditor, NViewer                       string
	TManager, TEditor, TViewer                       string
	Roles                                            string // ProjectRoles
	// Parents is a child's views' type of its parents; ParentsOf finds
	// them, from LoaderParams.
	Parents, ParentsOf, LoaderParams string
	// Marker is the line of a show page before which a child's link or
	// list goes (childMarker; in an Inertia stack, its page's).
	Marker string
	// In an Inertia stack, a parent's page props get a child's section at
	// PropsMarker (as PropField), loaded at LoadMarker by its handler;
	// InertiaUpLines are UpLines returning (nil, err).
	PropsMarker, LoadMarker, PropField string
	InertiaUpLines                     []string
	// ParentFull says a child's parent is a full child: its own pages'
	// URLs carry its chain.
	ParentFull bool
	// An API project's SPA pages (design D534), under the org's path: the
	// route patterns of the list (projects/:project/tasks) and of an
	// item's pages, before /:id (tasks); TypeScript expressions of the
	// list's URL, an item's URL before its id (closed by the id and a
	// parenthesis), the back link of an item's page and of a child's list
	// (its parent's page); the API client's arguments of the list and of
	// an item, from the URL's params, and their names (SPAOmit).
	SPAList, SPAOwn                  string
	SPAListURL, SPAOwnPre            string
	SPABackURL, SPAParentURL         string
	SPAListArgs, SPAOwnArgs, SPAOmit string
	spa                              *spaOrgs // the SPA's, nil without its pages
	spaFw                            string   // its framework
}

// orgTestSwap is an ancestor in a full child's URL, for its tests.
type orgTestSwap struct {
	orgAncestor
	Var  string // anc2: its row
	Prev string // anc1: its parent's row, "" for the resource
}

// HasLoaderPath reports whether a child's own pages' URLs carry its
// parents (full nesting).
func (o orgCrud) HasLoaderPath() bool { return o.Full }

// childMarker is the line of an org show page before which make:crud
// --parent adds its children's link or list.
const childMarker = "// make:crud --parent adds the children's links and lists here."

// In an Inertia stack, childPropsMarker is the line of an org kind's page
// props before which make:crud --parent adds a child's section, and
// childLoadMarker the line of its Show handler before which it loads it.
const (
	childPropsMarker = "// make:crud --parent adds the children's props here."
	childLoadMarker  = "// make:crud --parent loads the children here."
)

// orgModel is a model of app/models as make:crud --parent reads it.
type orgModel struct {
	Name   string
	Owned  bool              // embeds orgs.Owned
	Kind   string            // ScopeKind's: a resource
	ResCol string            // a child's orgs:"resource" column
	ResGo  string            // its Go field
	ResKnd string            // the resource's kind it names
	IDCols map[string]string // its int64 *_id columns → Go fields
	ParCol string            // a child's column naming its parent, below its resource: marked "// its parent"
	ParGo  string            // its Go field
	Table  string            // its TableName, if it has one
}

// MakeOrgCrud is make:crud --org (or --parent): what [MakeCrud] writes,
// for org-owned rows (package orgs), in a project with make:orgs. A
// resource kind (opts.Kind "resource" or "open") gets three roles of its
// own (<kind>-manager, -editor, -viewer), given on each row, and pages or
// endpoints to give them to members and teams, invite to one row and
// create API tokens limited to it; a child (opts.Parent) lives under its
// parent at any depth, with its own permissions given to its resource's
// roles; org-wide data (opts.Kind "shared") is every member's to see,
// changed with an org permission the member role holds. It writes
// app/access/<table>.go, the routes, called from routes/orgs.go's org
// group, and the model's lines in orgs.go's ownedModels. Design D501,
// D504–D508.
func MakeOrgCrud(root, name string, args []string, opts OrgCrudOptions, now time.Time) (OrgCrudResult, error) {
	res := OrgCrudResult{API: IsAPI(root)}
	fw := InertiaFramework(root)
	if opts.Parent != "" && opts.Kind != "" {
		return res, errors.New("--org and --parent don't go together: a child's kind is its parent's (--parent alone makes one)")
	}
	if opts.Nesting != "" && opts.Parent == "" {
		return res, errors.New("--nesting is for a child: give --parent=<Model> too")
	}
	if opts.Parent == "" && opts.Kind == "" {
		return res, errors.New("give --org (resource, open or shared) or --parent=<Model>")
	}
	if opts.Kind != "" && !slices.Contains(OrgCrudKinds, opts.Kind) {
		return res, fmt.Errorf("--org=%s: give resource, open or shared", opts.Kind)
	}
	if opts.Nesting == "" {
		opts.Nesting = "shallow"
	}
	if !slices.Contains(OrgCrudNestings, opts.Nesting) {
		return res, fmt.Errorf("--nesting=%s: give shallow, full or inline", opts.Nesting)
	}
	for _, f := range []string{"app/access/access.go", "orgs.go", "routes/orgs.go"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f))); err != nil {
			return res, fmt.Errorf("no %s: make:crud --org adds to a project with organizations (go tool anetos make:orgs)", f)
		}
	}
	orgsGo, err := os.ReadFile(filepath.Join(root, "orgs.go"))
	if err != nil {
		return res, err
	}
	if !bytes.Contains(orgsGo, []byte("func ownedModels(")) {
		return res, errors.New("orgs.go has no ownedModels, as make:orgs writes it: make:crud --org lists its model there")
	}
	d, snake, err := prepareCrud(root, name, args, now, res.API)
	if err != nil {
		return res, err
	}
	d.Inertia, d.Framework, d.Ext = fw != "", fw, inertiaStacks[fw].ext
	d.V = "views."
	if d.Inertia {
		d.V = ""
	}
	if spa := SPAFramework(root); res.API && spa != "" {
		res.SPA = spa
	}
	o := orgCrud{Kind: opts.Kind, Marker: childMarker, PropsMarker: childPropsMarker, LoadMarker: childLoadMarker}
	if d.Inertia {
		o.Marker = inertiaStacks[fw].childMarker
	}
	if res.SPA != "" {
		// The SPA's pages need make:orgs' (their org route, orgs.tsx).
		if spa := spaKits[res.SPA].orgs; spa != nil && fileExists(filepath.Join(root, filepath.FromSlash(spa.files[0][1]))) {
			o.spa, o.Marker, o.spaFw, res.SPAPages = spa, spa.childMarker, res.SPA, true
		}
	}
	if opts.Parent != "" {
		o.Kind = "child"
	}
	o.Resource = o.Kind == "resource" || o.Kind == "open"
	o.Shared, o.Child = o.Kind == "shared", o.Kind == "child"
	o.Full, o.Inline = o.Child && opts.Nesting == "full", o.Child && opts.Nesting == "inline"
	if res.API && o.Inline {
		o.Inline = false // an API has no pages: inline is shallow (D508)
	}
	if o.Resource {
		o.RKind, o.Open = snake, o.Kind == "open"
		if len(snake) > 32 {
			return res, fmt.Errorf("%s's rbac kind, %s, is longer than 32 characters: choose a shorter name", d.Model, snake)
		}
	}
	reserved := map[string]string{
		"org_id":     "package orgs' column (orgs.Owned)",
		"owned":      "orgs.Owned, embedded",
		"scope":      "its Scope method",
		"scope_kind": "a resource's ScopeKind method",
	}
	models, err := readOrgModels(filepath.Join(root, "app", "models"))
	if err != nil {
		return res, err
	}
	if !res.API || res.SPAPages {
		keys, err := localeKeys(filepath.Join(root, "locales", "en"))
		if err != nil {
			return res, err
		}
		if keys[d.Key] || d.Key == "roles" || d.Key == "org_resources" {
			return res, fmt.Errorf("the %s table's text would go under the key %s:, which locales/en has already (or make:crud --org needs): choose another name", d.Table, d.Key)
		}
	}
	if o.Child {
		if err := o.chain(root, d, opts.Parent, orgsGo, res.API); err != nil {
			return res, err
		}
		taken, err := declared(root)
		if err != nil {
			return res, err
		}
		if world := "new" + o.Parent.Plural + "World"; !taken[world] {
			return res, fmt.Errorf("--parent=%s: the tests of %s have no %s, which the child's tests start from (make:crud --org writes it): add one returning the app, orgs_test.go's world and %s %s", o.Parent.Model, o.Parent.PluralW, world, o.Parent.AWords, "row")
		}
		if o.Full {
			for i, a := range o.Chain {
				need := []string{a.Helper + "OtherForm", "last" + a.Model}
				if res.API {
					need[0] = a.Helper + "OtherBody"
				}
				if i > 0 {
					need = append(need, a.Helper+"ListPath")
				}
				for _, n := range need {
					if !taken[n] {
						return res, fmt.Errorf("--parent=%s --nesting=full: the tests of %s have no %s, which the child's tests use (make:crud --org writes it)", o.Parent.Model, a.PluralW, n)
					}
				}
			}
		}
		reserved[o.ResCol] = "its resource's column"
		if o.ParCol != "" {
			reserved[o.ParCol] = "its parent's column"
		}
	}
	for _, f := range d.Fields {
		if why, ok := reserved[f.Name]; ok {
			return res, fmt.Errorf("%q: the model has it already (%s)", f.Name, why)
		}
		if x, ok := strings.CutSuffix(f.Name, "_id"); ok && models[goName(x)] != nil {
			return res, fmt.Errorf("%q: it would read as a column naming a %s; make:crud --org links rows to their parent itself (--parent), so name the field otherwise", f.Name, goName(x))
		}
		for _, a := range o.Chain {
			if f.Go == a.Model+"ID" {
				return res, fmt.Errorf("%q: its Go name, %s, holds the id of its URL's %s", f.Name, f.Go, a.Words)
			}
		}
	}
	o.names(d)
	if res.SPAPages {
		o.spaPaths(d)
		d.Client = lowerCamel(d.Table)
	}
	d.Org = &o
	res.Plural, res.Kind = d.Plural, o.Kind
	switch {
	case o.Inline:
		res.Path = "" // on its parent's page
	case o.Child:
		res.Path = "/orgs/{org}" + o.ListPath
	default:
		res.Path = "/orgs/{org}/" + d.Path
	}
	if res.API && res.Path != "" {
		res.Path = "/api/v1" + res.Path
	}

	tmpl := "templates/crud/org/"
	files := [][2]string{
		{"model.go.tmpl", "app/models/" + snake + ".go"},
		{"migration.go.tmpl", "database/migrations/" + d.ID + ".go"},
		{"access.go.tmpl", "app/access/" + d.Table + ".go"},
	}
	switch {
	case res.API:
		files = append(files,
			[2]string{"api/handlers.go.tmpl", "app/handlers/" + d.Table + ".go"},
			[2]string{"api/routes.go.tmpl", "routes/" + d.Table + ".go"},
			[2]string{"api/test.go.tmpl", d.Table + "_test.go"})
		if res.SPAPages {
			files = append(files, [2]string{"locale.yaml.tmpl", "locales/en/" + d.Table + ".yaml"})
			files = append(files, o.spa.kindFiles(spaKind{d.Plural, o.SPAList, o.SPAOwn, o.Child})...)
		}
	case d.Inertia:
		files = append(files,
			[2]string{"handlers.go.tmpl", "app/handlers/" + d.Table + ".go"},
			[2]string{"inertia.go.tmpl", "app/handlers/" + d.Table + "_pages.go"},
			[2]string{"routes.go.tmpl", "routes/" + d.Table + ".go"},
			[2]string{"test.go.tmpl", d.Table + "_test.go"},
			[2]string{"locale.yaml.tmpl", "locales/en/" + d.Table + ".yaml"})
		pages := []string{"Index", "Show", "Form"}
		if o.Inline {
			pages = []string{"Form"}
		}
		for _, page := range pages {
			files = append(files, [2]string{fw + "/" + page + d.Ext + ".tmpl", "frontend/src/pages/" + d.Plural + "/" + page + d.Ext})
		}
		if o.Child {
			files = append(files, [2]string{fw + "/Section" + d.Ext + ".tmpl", "frontend/src/components/" + d.Plural + "Section" + d.Ext})
		}
	default:
		files = append(files,
			[2]string{"handlers.go.tmpl", "app/handlers/" + d.Table + ".go"},
			[2]string{"views.templ.tmpl", "views/" + d.Table + ".templ"},
			[2]string{"routes.go.tmpl", "routes/" + d.Table + ".go"},
			[2]string{"test.go.tmpl", d.Table + "_test.go"},
			[2]string{"locale.yaml.tmpl", "locales/en/" + d.Table + ".yaml"})
	}
	// The helpers every kind's tests share, and those every resource
	// kind's pages share: written with the first one.
	shared := [][2]string{{"routes_test.go.tmpl", "org_routes_test.go"}}
	if res.API {
		shared = [][2]string{{"api/routes_test.go.tmpl", "org_routes_test.go"}}
	}
	if o.Resource {
		switch {
		case res.API:
			shared = append(shared, [2]string{"api/resources.go.tmpl", "app/handlers/org_resources.go"})
			if res.SPAPages {
				shared = append(shared, [2]string{"resources.yaml.tmpl", "locales/en/org_resources.yaml"}, o.spa.resourceCards)
			}
		case d.Inertia:
			shared = append(shared,
				[2]string{"resources.go.tmpl", "app/handlers/org_resources.go"},
				[2]string{"resources_inertia.go.tmpl", "app/handlers/org_resource_pages.go"},
				[2]string{"resources.yaml.tmpl", "locales/en/org_resources.yaml"},
				[2]string{fw + "/ResourceCards" + d.Ext + ".tmpl", "frontend/src/components/ResourceCards" + d.Ext})
		default:
			shared = append(shared,
				[2]string{"resources.go.tmpl", "app/handlers/org_resources.go"},
				[2]string{"resources_views.go.tmpl", "views/org_resources.go"},
				[2]string{"resources.templ.tmpl", "views/org_resources.templ"},
				[2]string{"resources.yaml.tmpl", "locales/en/org_resources.yaml"})
		}
	}
	{
		for _, f := range shared {
			b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f[1])))
			switch {
			case errors.Is(err, os.ErrNotExist):
				files = append(files, f)
			case err != nil:
				return res, err
			case !bytes.Contains(b, []byte("make:crud --org")):
				return res, fmt.Errorf("%s exists and isn't make:crud --org's: it writes the resources' helpers there", f[1])
			}
		}
	}
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f[1]))); err == nil {
			return res, fmt.Errorf("%s exists: make:crud writes nothing over the app's files", f[1])
		}
	}
	if err := o.checkNames(root, d, res.API, files); err != nil {
		return res, err
	}
	out := make([][]byte, len(files))
	for i, f := range files {
		if out[i], err = render(tmpl+f[0], "", d); err != nil {
			return res, err
		}
	}
	// The edits, checked before anything is written.
	edits, manual, err := o.edits(root, d, res.API)
	if err != nil {
		return res, err
	}
	for i, f := range files {
		if err := writeNew(filepath.Join(root, filepath.FromSlash(f[1])), out[i], 0o644); err != nil {
			for _, c := range res.Created {
				_ = os.Remove(filepath.Join(root, filepath.FromSlash(c)))
			}
			return OrgCrudResult{}, fmt.Errorf("%w (the files written were removed)", err)
		}
		res.Created = append(res.Created, f[1])
	}
	for _, e := range edits {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(e.file)), e.src, 0o644); err != nil {
			return res, err
		}
		res.Edited = append(res.Edited, [2]string{e.file, e.what})
	}
	res.Manual = manual
	return res, nil
}

// names sets the kind's permissions' and roles' names.
func (o *orgCrud) names(d crudData) {
	switch {
	case o.Shared:
		o.PManage, o.PView = "Manage"+d.Plural, "View"+d.Plural
	default:
		o.PView, o.PCreate, o.PEdit, o.PDelete = "View"+d.Plural, "Create"+d.Plural, "Edit"+d.Plural, "Delete"+d.Plural
	}
	if o.Resource {
		o.PPeople = d.Model + "People"
		// An open resource's view permission is the Member role's: every
		// member sees it, a guest only those they have a role on.
		o.RManager, o.REditor, o.RViewer = d.Model+"Manager", d.Model+"Editor", d.Model+"Viewer"
		o.NManager, o.NEditor, o.NViewer = o.RKind+"-manager", o.RKind+"-editor", o.RKind+"-viewer"
		o.TManager, o.TEditor, o.TViewer = d.OneW+" manager", d.OneW+" editor", d.OneW+" viewer"
		o.Roles = d.Model + "Roles"
	}
	if o.Child {
		o.PropField = lowerCamel(d.Table) + "Section" // not a field the parent has (people)
		o.Parents, o.ParentsOf = d.Model+"Parents", d.Helper+"ParentsOf"
		var params []string
		for _, a := range o.Chain {
			params = append(params, a.Var)
		}
		o.LoaderParams = strings.Join(params, ", ") + " int64"
	}
}

// chain reads the child's parent, and its ancestors up to its resource,
// from app/models, and sets what the templates need of them.
func (o *orgCrud) chain(root string, d crudData, parent string, orgsGo []byte, api bool) error {
	pm, err := typeName(parent)
	if err != nil {
		return fmt.Errorf("--parent: %w", err)
	}
	models, err := readOrgModels(filepath.Join(root, "app", "models"))
	if err != nil {
		return err
	}
	m := models[pm]
	if m == nil {
		return fmt.Errorf("--parent=%s: app/models declares no %s struct", pm, pm)
	}
	if !m.Owned {
		return fmt.Errorf("--parent=%s: %s isn't org-owned (it doesn't embed orgs.Owned): a child's parent is a resource, an open resource or a child", pm, pm)
	}
	if m.Kind == "" && m.ResCol == "" {
		return fmt.Errorf("--parent=%s: %s is org-wide data, not a resource or a child: its rows have no roles for a child's to follow", pm, pm)
	}
	// Up from the parent to the resource.
	var up []*orgModel
	for cur := m; ; {
		up = append(up, cur)
		if cur.Kind != "" {
			break
		}
		if len(up) > 20 {
			return fmt.Errorf("--parent=%s: its chain doesn't reach a resource", pm)
		}
		next, err := parentOf(cur, models)
		if err != nil {
			return err
		}
		cur = next
	}
	slices.Reverse(up)
	resM := up[0]
	o.RKind = resM.Kind
	// An open resource: the Member role (access.go) holds its view
	// permission, declared as any resource's.
	resTable := resM.Table
	if resTable == "" {
		resTable = naming.Plural(naming.Snake(resM.Name))
	}
	acc, _ := os.ReadFile(filepath.Join(root, "app", "access", "access.go"))
	o.Open = memberHolds(acc, "View"+goName(resTable)) || bytes.Contains(orgsGo, []byte("DeclareOpenResource(\""+resM.Kind+"\""))
	chain := make([]orgAncestor, len(up))
	for i, a := range up {
		s := naming.Snake(a.Name)
		table := a.Table
		if table == "" {
			table = naming.Plural(s)
		}
		chain[i] = orgAncestor{Model: a.Name, Param: s, Table: table, Path: strings.ReplaceAll(table, "_", "-"), ResGo: a.ResGo,
			Words: words(s), AWords: article(words(s)) + " " + words(s), PluralW: words(table), Plural: goName(table), Helper: lowerCamel(s)}
		if i > 0 {
			link := a.ResGo // its parent is the resource
			if i > 1 {
				link = a.ParGo
			}
			chain[i].Link = link
		}
	}
	o.Res, o.Parent = chain[0], chain[len(chain)-1]
	o.ParentIsRes = len(chain) == 1
	o.ResTable = o.Res.Table
	o.ResCol = o.Res.Param + "_id"
	o.ResGo = goName(o.ResCol)
	if o.RKind != o.Res.Param {
		o.ResTag = "resource=" + o.RKind
	} else {
		o.ResTag = "resource"
	}
	o.ParentLink = o.ResGo
	if !o.ParentIsRes {
		o.ParCol = o.Parent.Param + "_id"
		o.ParGo, o.ParTable = goName(o.ParCol), o.Parent.Table
		o.ParentLink = o.ParGo
	}
	if o.ParGo == o.ResGo && o.ParGo != "" {
		return fmt.Errorf("--parent=%s: its column would be its resource's", pm)
	}
	// The parent's own page: its show route, in routes/<table>.go.
	pattern, err := showPattern(filepath.Join(root, "routes", o.Parent.Table+".go"), o.Parent.Path+".show")
	if err != nil {
		return err
	}
	if pattern == "" {
		if api {
			return fmt.Errorf("--parent=%s: routes/%s.go names no %s.show route, as make:crud writes it", pm, o.Parent.Table, o.Parent.Path)
		}
		return fmt.Errorf("--parent=%s: %s has no page of its own (routes/%s.go names no %s.show route; an inline child has none), and a child's list goes on its parent's page: choose a parent with pages (a resource, or a shallow or full child)", pm, pm, o.Parent.Table, o.Parent.Path)
	}
	wild := wildcards(pattern)
	o.ParentFull = len(wild) > 1
	if o.Full {
		o.Chain = chain
	} else {
		if !slices.Equal(wild, []string{"id"}) {
			return fmt.Errorf("--parent=%s: %s's pages are under its chain (%s): its children's are too, with --nesting=full", pm, pm, pattern)
		}
		o.Chain = []orgAncestor{o.Parent}
	}
	var args []string
	for _, w := range wild {
		switch w {
		case "id":
			args = append(args, "p."+o.Parent.Model+".ID")
		default:
			found := false
			for _, a := range o.Chain {
				if a.Param == w {
					args = append(args, "p."+a.Model+".ID")
					found = true
				}
			}
			if !found {
				return fmt.Errorf("--parent=%s: its page's URL (%s) has {%s}, which isn't one of its chain's", pm, pattern, w)
			}
		}
	}
	o.ParentArgs = strings.Join(args, ", ")
	var path, list []string
	for _, a := range o.Chain {
		path = append(path, "/"+a.Path+"/{"+a.Param+"}")
		list = append(list, "p."+a.Model+".ID")
	}
	for i := range o.Chain {
		o.Chain[i].Var = lowerCamel(o.Chain[i].Param) + "ID"
		o.Chain[i].RowVar = lowerCamel(o.Chain[i].Param) + "Row"
		if i > 0 {
			o.Chain[i].Prev, o.Chain[i].PrevRow = o.Chain[i-1].Model, o.Chain[i-1].RowVar
		}
	}
	for i := range o.Chain {
		o.Chain[i].LastRow = o.Chain[len(o.Chain)-1].RowVar
	}
	o.ListPath = strings.Join(path, "") + "/" + d.Path
	o.ListArgs = strings.Join(list, ", ")
	o.OwnPath = "/" + d.Path
	if o.Full {
		o.OwnPath, o.OwnPre = o.ListPath, o.ListArgs+", "
	}
	o.upLines(d)
	return nil
}

// upLines sets, for the parent's page (UpLines, UpArgs) and the test
// (TestUpLines, TestListPath), the statements that find the ids of the
// child's list URL from the parent's row (parent): the parent's own, the
// columns naming its resource and parent, and above those the columns of
// the ancestors they find.
func (o *orgCrud) upLines(d crudData) {
	k := len(o.Chain) - 1
	ids := make([]string, len(o.Chain))
	ids[k] = "parent.ID"
	if k >= 1 {
		ids[k-1] = "parent." + o.Chain[k].Link
	}
	for i := k - 2; i >= 0; i-- {
		if i == 0 {
			ids[0] = "parent." + o.Chain[k].ResGo
			continue
		}
		v := "up" + strconv.Itoa(i+1)
		find := fmt.Sprintf("%s, err := db.Find[models.%s](ctx, %s)", v, o.Chain[i+1].Model, ids[i+1])
		o.UpLines = append(o.UpLines, find, "if err != nil {", "\treturn err", "}")
		o.InertiaUpLines = append(o.InertiaUpLines, find, "if err != nil {", "\treturn nil, err", "}")
		o.TestUpLines = append(o.TestUpLines, find, "if err != nil {", "\tt.Fatal(err)", "}")
		ids[i] = v + "." + o.Chain[i+1].Link
	}
	o.UpArgs = strings.Join(ids, ", ")
	if o.Full {
		prev := "row." + o.ParentLink
		for i := k; i >= 0; i-- {
			v := "anc" + strconv.Itoa(i)
			o.TestLoads = append(o.TestLoads, fmt.Sprintf("%s, err := db.Find[models.%s](ctx, %s)", v, o.Chain[i].Model, prev),
				"if err != nil {", "\tt.Fatal(err)", "}")
			prev = v + "." + o.Chain[i].Link
		}
		for i, a := range o.Chain {
			sw := orgTestSwap{orgAncestor: a, Var: "anc" + strconv.Itoa(i)}
			if i > 0 {
				sw.Prev = "anc" + strconv.Itoa(i-1)
			}
			o.TestSwaps = append(o.TestSwaps, sw)
		}
	}
	var path strings.Builder
	path.WriteString(`"/orgs/{org}`)
	for i, a := range o.Chain {
		path.WriteString("/" + a.Path + `/" + orgID(` + ids[i] + `) + "`)
	}
	o.TestListPath = path.String() + "/" + d.Path + `"`
}

// spaPaths sets the SPA* paths and expressions of the kind's pages in an
// API project's SPA: a child's under its chain's (Chain), as its
// endpoints are; a full child's own pages too.
func (o *orgCrud) spaPaths(d crudData) {
	if !o.Child {
		o.SPAList, o.SPAOwn = d.Path, d.Path
		o.SPAListURL = "path('/" + d.Path + "')"
		o.SPAOwnPre = "path('/" + d.Path + "/' + "
		o.SPABackURL = o.SPAListURL
		return
	}
	var route, args, omit []string
	var url strings.Builder // path('/projects/' + params.project + '
	url.WriteString("path('")
	for _, a := range o.Chain {
		route = append(route, a.Path, ":"+a.Param)
		url.WriteString("/" + a.Path + "/' + params." + a.Param + " + '")
		args = append(args, a.Param+": Number(params."+a.Param+")")
		omit = append(omit, "'"+a.Param+"'")
	}
	chain := url.String()
	o.SPAList = strings.Join(append(route, d.Path), "/")
	o.SPAListURL = chain + "/" + d.Path + "')"
	o.SPAListArgs = ", " + strings.Join(args, ", ")
	if o.Full {
		o.SPAOwn = o.SPAList
		o.SPAOwnPre = chain + "/" + d.Path + "/' + "
		o.SPAOwnArgs, o.SPAOmit = o.SPAListArgs, " | "+strings.Join(omit, " | ")
		o.SPABackURL = o.SPAListURL
	} else {
		parentCol := o.ResCol
		if !o.ParentIsRes {
			parentCol = o.ParCol
		}
		o.SPAOwn = d.Path
		o.SPAOwnPre = "path('/" + d.Path + "/' + "
		o.SPABackURL = "path('/" + o.Parent.Path + "/' + item." + parentCol + " + '/" + d.Path + "')"
	}
	if o.ParentFull { // its own page's URL is the chain's
		o.SPAParentURL = strings.TrimSuffix(chain, " + '") + ")"
	} else {
		o.SPAParentURL = "path('/" + o.Parent.Path + "/' + params." + o.Parent.Param + ")"
	}
}

// parentSPA is a child's parent's pages in the SPA: its items' pages are
// under its own chain when it's a full child (the child's chain but
// itself), otherwise at its path.
func (o *orgCrud) parentSPA() spaKind {
	own := o.Parent.Path
	if o.ParentFull {
		var route []string
		for _, a := range o.Chain[:len(o.Chain)-1] {
			route = append(route, a.Path, ":"+a.Param)
		}
		own = strings.Join(append(route, o.Parent.Path), "/")
	}
	return spaKind{plural: o.Parent.Plural, own: own}
}

// fileExists reports whether there is a file at path.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// spaSectionTo is the URL of a child's list on its parent's SPA page (a
// TypeScript expression, of the page's item and params), "" where the
// page can't tell it: a full child of a shallow child three levels below
// the resource or more, whose row doesn't name every ancestor.
func (o *orgCrud) spaSectionTo(d crudData) string {
	if !o.Full {
		return "path('/" + o.Parent.Path + "/' + item.id + '/" + d.Path + "')"
	}
	k := len(o.Chain) - 1
	ids := make([]string, k)
	switch {
	case o.ParentFull || k == 0: // a child of the resource: its id alone
		for i := range k {
			ids[i] = "params." + o.Chain[i].Param
		}
	case k == 1:
		ids[0] = "item." + naming.Snake(o.Chain[k].Link)
	case k == 2:
		ids[0], ids[1] = "item."+naming.Snake(o.Chain[k].ResGo), "item."+naming.Snake(o.Chain[k].Link)
	default:
		return ""
	}
	var url strings.Builder
	url.WriteString("path('")
	for i := range k {
		url.WriteString("/" + o.Chain[i].Path + "/' + " + ids[i] + " + '")
	}
	url.WriteString("/" + o.Parent.Path + "/' + item.id + '/" + d.Path + "')")
	return url.String()
}

// parentOf is a child's parent: the model its column marked "// its
// parent" names (as make:crud --parent writes a child below its
// resource's children), else its resource. No other column counts: a
// field naming another model's id is just a field.
func parentOf(m *orgModel, models map[string]*orgModel) (*orgModel, error) {
	if m.ParCol != "" {
		p := models[goName(strings.TrimSuffix(m.ParCol, "_id"))]
		if p == nil || !p.Owned || (p.Kind == "" && p.ResCol == "") {
			return nil, fmt.Errorf("%s's parent column, %s, names no org-owned resource or child of app/models", m.Name, m.ParCol)
		}
		return p, nil
	}
	for _, r := range models {
		if r.Kind == m.ResKnd && r.Kind != "" {
			return r, nil
		}
	}
	return nil, fmt.Errorf("%s's resource, of kind %q, isn't a model of app/models", m.Name, m.ResKnd)
}

// readOrgModels reads the structs of the Go files of dir.
func readOrgModels(dir string) (map[string]*orgModel, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	models := map[string]*orgModel{}
	get := func(name string) *orgModel {
		if models[name] == nil {
			models[name] = &orgModel{Name: name, IDCols: map[string]string{}}
		}
		return models[name]
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, decl := range f.Decls {
			switch decl := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					st, ok := ts.Type.(*ast.StructType)
					if !ok {
						continue
					}
					m := get(ts.Name.Name)
					for _, field := range st.Fields.List {
						if sel, ok := field.Type.(*ast.SelectorExpr); ok && len(field.Names) == 0 {
							if x, ok := sel.X.(*ast.Ident); ok && x.Name == "orgs" && sel.Sel.Name == "Owned" {
								m.Owned = true
							}
							continue
						}
						if field.Tag == nil || len(field.Names) != 1 {
							continue
						}
						tag, err := strconv.Unquote(field.Tag.Value)
						if err != nil {
							continue
						}
						col := structTag(tag, "db")
						if id, ok := field.Type.(*ast.Ident); ok && id.Name == "int64" && strings.HasSuffix(col, "_id") {
							m.IDCols[col] = field.Names[0].Name
							if field.Comment != nil && strings.Contains(field.Comment.Text(), "its parent") {
								m.ParCol, m.ParGo = col, field.Names[0].Name
							}
						}
						if ot, ok := strings.CutPrefix(structTag(tag, "orgs"), "resource"); ok {
							m.ResCol, m.ResGo = col, field.Names[0].Name
							m.ResKnd = strings.TrimPrefix(ot, "=")
							if m.ResKnd == "" {
								m.ResKnd = strings.TrimSuffix(col, "_id")
							}
						}
					}
				}
			case *ast.FuncDecl:
				if decl.Recv == nil || len(decl.Recv.List) != 1 || decl.Body == nil {
					continue
				}
				recv := decl.Recv.List[0].Type
				if star, ok := recv.(*ast.StarExpr); ok {
					recv = star.X
				}
				id, ok := recv.(*ast.Ident)
				if !ok || (decl.Name.Name != "ScopeKind" && decl.Name.Name != "TableName") || len(decl.Body.List) != 1 {
					continue
				}
				ret, ok := decl.Body.List[0].(*ast.ReturnStmt)
				if !ok || len(ret.Results) != 1 {
					continue
				}
				lit, ok := ret.Results[0].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				v, _ := strconv.Unquote(lit.Value)
				if decl.Name.Name == "ScopeKind" {
					get(id.Name).Kind = v
				} else {
					get(id.Name).Table = v
				}
			}
		}
	}
	return models, nil
}

// structTag is reflect.StructTag.Get, without the package.
func structTag(tag, key string) string {
	v, _ := reflectTag(tag, key)
	return v
}

// reflectTag looks key up in a struct tag, as reflect.StructTag.Lookup.
func reflectTag(tag, key string) (string, bool) {
	for tag != "" {
		i := 0
		for i < len(tag) && tag[i] == ' ' {
			i++
		}
		tag = tag[i:]
		if tag == "" {
			break
		}
		i = 0
		for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
			break
		}
		name := tag[:i]
		tag = tag[i+1:]
		i = 1
		for i < len(tag) && tag[i] != '"' {
			if tag[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(tag) {
			break
		}
		qvalue := tag[:i+1]
		tag = tag[i+1:]
		if key == name {
			value, err := strconv.Unquote(qvalue)
			if err != nil {
				break
			}
			return value, true
		}
	}
	return "", false
}

var showRoute = regexp.MustCompile(`\.Get\(\s*"([^"]*)",[^"]*?\.Name\(\s*"([^"]+)"\)`)

// showPattern is the pattern of the route named name in file, "" if it
// has none.
func showPattern(file, name string) (string, error) {
	src, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for _, m := range showRoute.FindAllStringSubmatch(string(src), -1) {
		if m[2] == name {
			return m[1], nil
		}
	}
	return "", nil
}

var wildcardRe = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)(?:\.\.\.)?\}`)

// wildcards are a route pattern's wildcards, but {org}.
func wildcards(pattern string) []string {
	var out []string
	for _, m := range wildcardRe.FindAllStringSubmatch(pattern, -1) {
		if m[1] != "org" {
			out = append(out, m[1])
		}
	}
	return out
}

// checkNames checks that the names the files declare are free.
func (o *orgCrud) checkNames(root string, d crudData, api bool, files [][2]string) error {
	model, plural := d.Model, d.Plural
	names := map[string][]string{
		"app/models":   {model, model + "Cols", model + "Rels"},
		"app/handlers": {plural, model + "List", model + "ID", model + "Input"},
		"app/access":   {o.PView, o.PCreate, o.PEdit, o.PDelete, o.PPeople, o.PManage, o.RManager, o.REditor, o.RViewer, o.Roles, d.Helper + "Roles"},
		"routes":       {plural},
		"":             {"Test" + plural, "Test" + model + "Routes", "Test" + plural + "WithoutView", "Test" + plural + "PeopleForAGuest", "Test" + plural + "WithoutParentView", "new" + plural + "World", d.Helper + "Form", d.Helper + "OtherForm", d.Helper + "Body", d.Helper + "OtherBody", "last" + model, d.Helper + "Paths", d.Helper + "ListPath"},
	}
	switch {
	case d.Inertia:
		names["app/handlers"] = append(names["app/handlers"], d.Helper+"FormPage", model+"Item", d.Helper+"Item", model+"FormProps", d.Helper+"FormProps")
		if !o.Inline {
			names["app/handlers"] = append(names["app/handlers"], d.Helper+"IndexPage", d.Helper+"ShowPage", plural+"IndexProps", d.Helper+"IndexProps", model+"Props", d.Helper+"Props")
		}
		if o.Child {
			names["app/handlers"] = append(names["app/handlers"], o.Parents, plural+"Section", o.Parent.Model+plural)
		}
		if o.Shared {
			names["app/handlers"] = append(names["app/handlers"], "canManage"+plural)
		}
	case !api:
		names["views"] = []string{plural + "Page", model + "Page", model + "Form", d.Helper + "Fields", d.Helper + "YesNo"}
		if o.Child {
			names["views"] = append(names["views"], o.Parents, o.Parent.Model+plural, d.Helper+"Card", d.Helper+"Inputs")
		}
	}
	if o.Resource {
		names["app/handlers"] = append(names["app/handlers"], model+"Give", model+"Who", model+"Invite", model+"Token", d.Helper+"For")
	}
	if o.Child {
		names["app/handlers"] = append(names["app/handlers"], model+"Path", o.ParentsOf, d.Helper+"For")
		if api {
			names["app/handlers"] = append(names["app/handlers"], model+"Response", d.Helper+"Response", d.Helper+"Sorts")
		}
	} else if api {
		names["app/handlers"] = append(names["app/handlers"], model+"Response", d.Helper+"Response", d.Helper+"Sorts")
	}
	writes := map[string]bool{}
	for _, f := range files {
		writes[f[1]] = true
	}
	if writes["org_routes_test.go"] {
		names[""] = append(names[""], "checkOrgRoutes")
	}
	if writes["app/handlers/org_resources.go"] {
		names["app/handlers"] = append(names["app/handlers"], "resourcePeople", "holdsRole", "setResourceRole", "resourceToken", "RoleHolderResponse", "TokenCreated", "tokenTTLResource")
	}
	if writes["app/handlers/org_resource_pages.go"] {
		names["app/handlers"] = append(names["app/handlers"], "ResourcePeople", "Grant", "PersonChoice", "ResourcePeopleProps", "GrantItem", "resourcePeopleProps")
	}
	if writes["views/org_resources.go"] {
		names["views"] = append(names["views"], "ResourcePeople", "Grant", "PersonChoice", "choiceOptions", "teamLabel", "resourcePeopleCard", "resourceInviteCard", "resourceTokenCard")
	}
	for dir, ns := range names {
		seen := map[string]bool{}
		for _, n := range ns {
			if n != "" && seen[n] {
				return fmt.Errorf("make:crud would declare %s twice in %s (the %s's own and the org resources' helpers'): choose another model name", n, dirLabel(dir), d.Words)
			}
			seen[n] = true
		}
		taken, err := declared(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil {
			return err
		}
		for _, n := range ns {
			if n != "" && taken[n] {
				return fmt.Errorf("%s already declares %s, which make:crud would add: choose another model name", dirLabel(dir), n)
			}
		}
	}
	return nil
}

// orgEdit is a file make:crud --org changes, with its new content.
type orgEdit struct {
	file, what string
	src        []byte
}

// edits works out the changes to the project's files: the roles'
// permissions (app/access), orgs.go's ownedModels, routes/orgs.go's call,
// the org's nav and the parent's page. A file it can't change goes to
// manual, with what to add.
func (o *orgCrud) edits(root string, d crudData, api bool) ([]orgEdit, []string, error) {
	var edits []orgEdit
	var manual []string
	read := func(f string) ([]byte, error) {
		for _, e := range edits {
			if e.file == f {
				return e.src, nil
			}
		}
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
	}
	put := func(f, what string, src []byte) {
		for i, e := range edits {
			if e.file == f {
				edits[i].src, edits[i].what = src, e.what+"; "+what
				return
			}
		}
		edits = append(edits, orgEdit{f, what, src})
	}

	// The roles' permissions.
	type grant struct {
		file, role string
		perms      []string
	}
	var grants []grant
	switch {
	case o.Shared:
		grants = append(grants, grant{"app/access/access.go", "Member", []string{o.PView, o.PManage}})
	case o.Resource && o.Open:
		grants = append(grants, grant{"app/access/access.go", "Member", []string{o.PView}})
	case o.Child:
		resFile := "app/access/" + o.Res.Table + ".go"
		all := []string{o.PView, o.PCreate, o.PEdit, o.PDelete}
		grants = append(grants,
			grant{resFile, o.Res.Model + "Manager", all},
			grant{resFile, o.Res.Model + "Editor", all},
			grant{resFile, o.Res.Model + "Viewer", []string{o.PView}})
		if o.Open {
			grants = append(grants, grant{"app/access/access.go", "Member", []string{o.PView}})
		}
	}
	for _, g := range grants {
		src, err := read(g.file)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, nil, err
		}
		out, ok := addRolePermissions(src, g.role, g.perms)
		if !ok {
			manual = append(manual, fmt.Sprintf("In %s, give the %s role the permissions %s.", g.file, g.role, strings.Join(g.perms, ", ")))
			continue
		}
		put(g.file, g.role+" holds "+strings.Join(g.perms, ", "), out)
	}

	// orgs.go: the kind's declaration, and the model in o.Own.
	src, err := read("orgs.go")
	if err != nil {
		return nil, nil, err
	}
	var declare string
	if o.Resource {
		declare = fmt.Sprintf("reg.DeclareResource(%q, orgs.Kind, access.%s)", o.RKind, o.PView)
	}
	if out, ok := addOwnedModel(src, d.Module, d.Model, declare); ok {
		what := "ownedModels owns models." + d.Model
		if declare != "" {
			what = "ownedModels declares the " + o.RKind + " kind and owns models." + d.Model
		}
		put("orgs.go", what, out)
	} else {
		m := fmt.Sprintf("In orgs.go's ownedModels, add models.%s{} to o.Own", d.Model)
		if declare != "" {
			m += fmt.Sprintf(", after declaring its kind: %s", declare)
		}
		manual = append(manual, m+".")
	}

	// routes/orgs.go: the routes' call, in the org's group.
	call := d.Plural + "(in)"
	if o.Resource {
		call = d.Plural + "(in, a)"
	}
	if api {
		call = strings.Replace(call, "(in", "(res", 1)
	}
	if src, err = read("routes/orgs.go"); err != nil {
		return nil, nil, err
	}
	if out, ok := addOrgRoutesCall(src, call, api); ok {
		put("routes/orgs.go", "Orgs calls "+call, out)
	} else {
		m := fmt.Sprintf("In routes/orgs.go's Orgs, call %s with the org's group (o.Group).", call)
		if api {
			m = fmt.Sprintf("In routes/orgs.go's Orgs, call %s with res, the org's group that takes tokens limited to a resource: res := o.Group(api.Group(\"\", a.Require)).", call)
		}
		manual = append(manual, m)
	}
	if api {
		if o.spa != nil {
			manual, err = o.spaEdits(d, manual, read, put)
		}
		return edits, manual, err
	}
	if d.Inertia {
		manual, err := o.inertiaEdits(d, manual, read, put)
		return edits, manual, err
	}

	// The org's nav links to a kind's list; a parent's page to its
	// children.
	if !o.Child {
		link := fmt.Sprintf("@orgLink(%q, %q, i18n.T(ctx, %q))", d.Path+".index", d.Path+".*", d.Key+".title")
		if o.Shared { // a guest may not see it: no link
			link = fmt.Sprintf("@orgDataLink(%q, %q, %q, i18n.T(ctx, %q))", d.Table+".view", d.Path+".index", d.Path+".*", d.Key+".title")
		}
		src, err := read("views/org.templ")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, nil, err
		}
		if out, ok := addOrgNavLink(src, link); ok {
			put("views/org.templ", "the org's nav links to the "+d.PluralW, out)
		} else {
			manual = append(manual, fmt.Sprintf("In views/org.templ's orgNav, link to the %s: %s", d.PluralW, link))
		}
		return edits, manual, nil
	}
	file := "views/" + o.Parent.Table + ".templ"
	use := fmt.Sprintf("@%s%s(row)", o.Parent.Model, d.Plural)
	if src, err = read(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	if out, ok := addChildUse(src, o.Parent.Model+"Page", use); ok {
		put(file, o.Parent.Model+"Page shows its "+d.PluralW, out)
	} else {
		manual = append(manual, fmt.Sprintf("In %s's %sPage, show its %s: %s", file, o.Parent.Model, d.PluralW, use))
	}
	return edits, manual, nil
}

// addRolePermissions adds perms to the Permissions of the rbac.Role whose
// Name is the identifier role, in a Go file, and reports whether it
// found that role.
func addRolePermissions(src []byte, role string, perms []string) ([]byte, bool) {
	if src == nil {
		return nil, false
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, false
	}
	var target *ast.CompositeLit
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		var name string
		var list *ast.CompositeLit
		for _, el := range lit.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, _ := kv.Key.(*ast.Ident)
			if key == nil {
				continue
			}
			switch key.Name {
			case "Name":
				if id, ok := kv.Value.(*ast.Ident); ok {
					name = id.Name
				}
			case "Permissions":
				list, _ = kv.Value.(*ast.CompositeLit)
			}
		}
		if name == role && list != nil {
			target = list
		}
		return true
	})
	if target == nil {
		return nil, false
	}
	var add []string
	for _, p := range perms {
		have := false
		for _, el := range target.Elts {
			if id, ok := el.(*ast.Ident); ok && id.Name == p {
				have = true
			}
		}
		if !have {
			add = append(add, p)
		}
	}
	if len(add) == 0 {
		return src, true
	}
	at := fset.Position(target.Rbrace).Offset
	var ins string
	lineStart := bytes.LastIndexByte(src[:at], '\n') + 1
	switch {
	case len(target.Elts) > 0 && strings.TrimSpace(string(src[lineStart:at])) == "":
		// Multi-line: a line before the closing brace's.
		ins = "\t" + strings.Join(add, ", ") + ",\n"
		at = lineStart
	case len(target.Elts) > 0 && bytes.HasSuffix(bytes.TrimRight(src[:at], " \t"), []byte(",")):
		ins = " " + strings.Join(add, ", ") + ","
	case len(target.Elts) > 0:
		ins = ", " + strings.Join(add, ", ")
	default:
		ins = strings.Join(add, ", ")
	}
	out := append(append(append([]byte(nil), src[:at]...), ins...), src[at:]...)
	if formatted, err := format.Source(out); err == nil {
		return formatted, true
	}
	return nil, false
}

var (
	ownedFunc   = regexp.MustCompile(`(?s)func ownedModels\(reg \*rbac\.Registry, o \*orgs\.Orgs\) error \{\n(.*?)\n\}\n`)
	ownedReturn = regexp.MustCompile(`(?m)^\treturn o\.Own\(([^\n]*)\)$`)
)

// addOwnedModel adds models.<model>{} to orgs.go's ownedModels (its o.Own
// call, or one instead of its return nil), after declare (a resource
// kind's declaration, "" for none), and the access import declare needs.
func addOwnedModel(src []byte, mod, model, declare string) ([]byte, bool) {
	s := strings.ReplaceAll(string(src), "\r\n", "\n")
	loc := ownedFunc.FindStringSubmatchIndex(s)
	if loc == nil {
		return nil, false
	}
	body := s[loc[2]:loc[3]]
	if strings.Contains(body, "models."+model+"{}") {
		return src, true
	}
	var decl string
	if declare != "" {
		decl = "\tif err := " + declare + "; err != nil {\n\t\treturn err\n\t}\n"
	}
	switch {
	case strings.TrimSpace(body) == "return nil":
		body = decl + "\treturn o.Own(models." + model + "{})"
	case ownedReturn.MatchString(body):
		m := ownedReturn.FindStringSubmatchIndex(body)
		args := body[m[2]:m[3]]
		body = body[:m[0]] + decl + "\treturn o.Own(" + args + ", models." + model + "{})" + body[m[1]:]
	default:
		return nil, false
	}
	s = s[:loc[2]] + body + s[loc[3]:]
	if declare != "" && strings.Contains(declare, "access.") {
		imp := "\t\"" + mod + "/app/access\"\n"
		if !strings.Contains(s, imp) {
			models := "\t\"" + mod + "/app/models\"\n"
			if !strings.Contains(s, models) {
				return nil, false
			}
			s = strings.Replace(s, models, imp+models, 1)
		}
	}
	out, err := format.Source([]byte(s))
	if err != nil {
		return nil, false
	}
	return out, true
}

// addOrgRoutesCall adds call (Projects(in, a)) at the end of
// routes/orgs.go's Orgs, after its last make:crud call; in an API project
// it first adds res, the org group taking tokens limited to a resource.
func addOrgRoutesCall(src []byte, call string, api bool) ([]byte, bool) {
	s := strings.ReplaceAll(string(src), "\r\n", "\n")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", s, parser.SkipObjectResolution)
	if err != nil {
		return nil, false
	}
	var fn *ast.FuncDecl
	for _, decl := range f.Decls {
		if d, ok := decl.(*ast.FuncDecl); ok && d.Recv == nil && d.Name.Name == "Orgs" && d.Body != nil {
			fn = d
		}
	}
	if fn == nil {
		return nil, false
	}
	name := call[:strings.IndexByte(call, '(')]
	group := "in"
	if api {
		group = "res"
	}
	hasGroup, called, hasA := false, false, false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				for _, l := range n.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name == group {
						hasGroup = true
					}
				}
			}
		case *ast.CallExpr:
			if id, ok := n.Fun.(*ast.Ident); ok && id.Name == name {
				called = true
			}
		}
		return true
	})
	for _, p := range fn.Type.Params.List {
		for _, n := range p.Names {
			hasA = hasA || n.Name == "a"
		}
	}
	if called {
		return src, true
	}
	if strings.Contains(call, ", a)") && !hasA {
		return nil, false
	}
	var ins string
	if !hasGroup {
		if !api {
			return nil, false
		}
		if !strings.Contains(s, "\tapi := r.Group(\"/api/v1\"") {
			return nil, false
		}
		ins = `
	// The org's resources and their data (anetos make:crud --org): a token
	// limited to a resource (orgs.LimitTo) works here, and sees only it.
	res := o.Group(api.Group("", a.Require))
`
	}
	if !api && !strings.Contains(s, "// anetos make:crud --org\n") {
		ins = "\n\t// The org's own data (anetos make:crud --org).\n"
	}
	ins += "\t" + call + " // anetos make:crud --org\n"
	at := fset.Position(fn.Body.Rbrace).Offset
	line := strings.LastIndexByte(s[:at], '\n') + 1
	if strings.TrimSpace(s[line:at]) != "" {
		return nil, false
	}
	s = s[:line] + ins + s[line:]
	out, err := format.Source([]byte(s))
	if err != nil {
		return nil, false
	}
	return out, true
}

var orgNavMembers = regexp.MustCompile(`(?m)^([ \t]*)@orgLink\("members\.index"`)

// memberHolds reports whether access.go's Member role (src) holds perm,
// a permission's Go name.
func memberHolds(src []byte, perm string) bool {
	for line := range strings.SplitSeq(string(src), "\n") {
		if strings.Contains(line, "{Name: Member,") && regexp.MustCompile(`\b`+regexp.QuoteMeta(perm)+`\b`).MatchString(line) {
			return true
		}
	}
	return false
}

// sharedNavGuard shows link, the nav's link to the org's shared data
// (--org=shared), to those who may see that, the org roles: as the
// members, which the Inertia pages' org prop (viewMembers) and the SPAs'
// org (can.view_members) say. A guest gets no link. where is the stack
// and its framework: "inertia:react", "spa:vue"…
func sharedNavGuard(where, link string) string {
	switch where {
	case "inertia:react":
		return "{org?.viewMembers && " + link + "}"
	case "inertia:vue":
		return strings.Replace(link, "<NavLink ", `<NavLink v-if="page.props.org.viewMembers" `, 1)
	case "inertia:svelte":
		return "{#if page.props.org.viewMembers}" + link + "{/if}"
	case "spa:react":
		return "{members && " + link + "}"
	case "spa:vue":
		return strings.Replace(link, "<NavLink ", `<NavLink v-if="org.can.view_members" `, 1)
	case "spa:svelte":
		return "{#if org.can.view_members}" + link + "{/if}"
	}
	return link
}

// addOrgNavLink adds link to views/org.templ's orgNav, before the members'
// link.
func addOrgNavLink(src []byte, link string) ([]byte, bool) {
	if src == nil {
		return nil, false
	}
	if bytes.Contains(src, []byte(link)) {
		return src, true
	}
	m := orgNavMembers.FindSubmatchIndex(src)
	if m == nil {
		return nil, false
	}
	indent := src[m[2]:m[3]]
	ins := append(append(append([]byte(nil), indent...), link...), newline(src)...)
	return append(append(append([]byte(nil), src[:m[0]]...), ins...), src[m[0]:]...), true
}

// addChildUse adds use (@ProjectTasks(row)) to the templ component page
// of src, before its childMarker line.
func addChildUse(src []byte, page, use string) ([]byte, bool) {
	if src == nil {
		return nil, false
	}
	if bytes.Contains(src, []byte(use)) {
		return src, true
	}
	start := regexp.MustCompile(`(?m)^templ ` + regexp.QuoteMeta(page) + `\(`).FindIndex(src)
	if start == nil {
		return nil, false
	}
	rest := src[start[1]:]
	if next := templDecl.FindIndex(rest); next != nil {
		rest = rest[:next[0]]
	}
	i := bytes.Index(rest, []byte(childMarker))
	if i < 0 {
		return nil, false
	}
	at := start[1] + i
	line := bytes.LastIndexByte(src[:at], '\n') + 1
	indent := src[line:at]
	ins := append(append(append([]byte(nil), indent...), use...), newline(src)...)
	return append(append(append([]byte(nil), src[:line]...), ins...), src[line:]...), true
}

var localeKey = regexp.MustCompile(`(?m)^"?([A-Za-z0-9_.-]+)"?:`)

// localeKeys are the top-level keys of the YAML files of dir.
func localeKeys(dir string) (map[string]bool, error) {
	keys := map[string]bool{}
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		for _, m := range localeKey.FindAllSubmatch(b, -1) {
			keys[string(m[1])] = true
		}
	}
	return keys, nil
}

// inertiaEdits are edits' last ones in an Inertia stack: the org's nav
// (components/MainNav) links to a kind's list; a child's section joins
// its parent's page props, handler and page.
func (o *orgCrud) inertiaEdits(d crudData, manual []string, read func(string) ([]byte, error), put func(f, what string, src []byte)) ([]string, error) {
	stack := inertiaStacks[d.Framework]
	if !o.Child {
		file := "frontend/src/components/MainNav" + d.Ext
		link := stack.navLink(d.Path+".index", d.Key+".title")
		if o.Shared {
			link = sharedNavGuard("inertia:"+d.Framework, link)
		}
		src, err := read(file)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if out, ok := insertBeforeLine(src, stack.orgNavMembers, []string{link}, false); ok {
			put(file, "the org's nav links to the "+d.PluralW, out)
		} else {
			manual = append(manual, fmt.Sprintf("In %s, link to the %s among the org's links, before the members': %s", file, d.PluralW, link))
		}
		return manual, nil
	}
	section := d.Plural + "Section"
	// The parent's props, in its pages file.
	propsFile := "app/handlers/" + o.Parent.Table + "_pages.go"
	field := fmt.Sprintf("%s *%s `json:%q`", section, section, o.PropField)
	src, err := read(propsFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if out, ok := insertBeforeLine(src, markerLine(childPropsMarker), []string{field}, true); ok {
		put(propsFile, o.Parent.Model+"Props has its "+d.PluralW, out)
	} else {
		manual = append(manual, fmt.Sprintf("In %s's %sProps, add its %s: %s", propsFile, o.Parent.Model, d.PluralW, field))
	}
	// Its Show handler loads them.
	handlerFile := "app/handlers/" + o.Parent.Table + ".go"
	load := []string{
		fmt.Sprintf("if props.%s, err = %s%s(c, row); err != nil {", section, o.Parent.Model, d.Plural),
		"\treturn nil, err",
		"}",
	}
	if src, err = read(handlerFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if out, ok := insertBeforeLine(src, markerLine(childLoadMarker), load, true); ok {
		put(handlerFile, o.Parent.Plural+".Show loads its "+d.PluralW, out)
	} else {
		manual = append(manual, fmt.Sprintf("In %s's %s.Show, load its %s into the props:\n\t%s", handlerFile, o.Parent.Plural, d.PluralW, strings.Join(load, "\n\t")))
	}
	// Its page shows them.
	pageFile := "frontend/src/pages/" + o.Parent.Plural + "/Show" + d.Ext
	use := stack.sectionUse(section, o.PropField)
	imp := stack.sectionImport(section)
	if src, err = read(pageFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	out, ok := insertBeforeLine(src, markerLine(o.Marker), []string{use}, false)
	if ok && !bytes.Contains(out, []byte(imp)) {
		out, ok = insertBeforeLine(out, stack.pagePropsImport, []string{imp}, false)
	}
	if ok {
		put(pageFile, "its page shows its "+d.PluralW, out)
	} else {
		manual = append(manual, fmt.Sprintf("In %s, show its %s: %s (%s)", pageFile, d.PluralW, use, imp))
	}
	return manual, nil
}

// spaEdits are edits' last ones in an API project's SPA (design D534):
// the route table has the kind's pages, under the org's route; the org's
// nav (components/MainNav) links to a kind's list; a child's section
// links its parent's page to its list (D536).
func (o *orgCrud) spaEdits(d crudData, manual []string, read func(string) ([]byte, error), put func(f, what string, src []byte)) ([]string, error) {
	k := spaKits[o.spaFw]
	if k.table {
		file := "frontend/" + k.routes
		routes := strings.Split(o.spa.kindRoutes(o.SPAList, o.SPAOwn, d.Plural), "\n")
		imports := o.spa.kindImports(d.Plural)
		src, err := read(file)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		out, ok := insertBeforeLine(src, o.spa.kindsAt, routes, false)
		if ok {
			var s string
			if s, ok = addTSImports(string(lf(out)), imports...); ok {
				out = crlf([]byte(s), src)
			}
		}
		if ok {
			put(file, "the org's routes have the "+d.PluralW+" pages", out)
		} else {
			manual = append(manual, fmt.Sprintf("In %s, add the %s pages' routes to the org's (orgs/:org), before the members':\n\t%s\nwith their imports:\n\t%s", file, d.PluralW, strings.Join(routes, "\n\t"), strings.Join(imports, "\n\t")))
		}
	}
	if !o.Child {
		file := "frontend/" + k.lib + "/components/MainNav" + k.ext
		link := o.spa.navLink(d.Path, d.Key+".title")
		if o.Shared {
			link = sharedNavGuard("spa:"+o.spaFw, link)
		}
		src, err := read(file)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if out, ok := insertBeforeLine(src, o.spa.navAt, []string{link}, false); ok {
			put(file, "the org's nav links to the "+d.PluralW, out)
		} else {
			manual = append(manual, fmt.Sprintf("In %s, link to the %s among the org's links, before the members': %s", file, d.PluralW, link))
		}
		return manual, nil
	}
	section := d.Plural + "Section"
	pageFile := o.spa.showPage(o.parentSPA())
	to := o.spaSectionTo(d)
	if to == "" {
		return append(manual, fmt.Sprintf("In %s, link to the %s (%s/components/%s%s, to={the list's URL}): the page doesn't know every id of the list's URL", pageFile, d.PluralW, strings.TrimPrefix(k.lib, "src/"), section, k.ext)), nil
	}
	use, imp := o.spa.sectionUse(section, to), o.spa.sectionImport(section)
	src, err := read(pageFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	out, ok := insertBeforeLine(src, markerLine(o.Marker), []string{use}, false)
	if ok {
		var s string
		if s, ok = addTSImports(string(lf(out)), imp); ok {
			out = crlf([]byte(s), src)
		}
	}
	if ok {
		put(pageFile, "its page links to its "+d.PluralW, out)
	} else {
		manual = append(manual, fmt.Sprintf("In %s, link to its %s: %s (%s)", pageFile, d.PluralW, use, imp))
	}
	return manual, nil
}

// markerLine matches the line of marker, capturing its indentation.
func markerLine(marker string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^([ \t]*)` + regexp.QuoteMeta(marker) + `[ \t]*\r?$`)
}

// insertBeforeLine inserts lines before the first line line matches (its
// first group: the indentation, which each line gets), unless src has
// them already; goSrc formats the result as Go. It reports false when
// nothing matches, or the Go doesn't format.
func insertBeforeLine(src []byte, line *regexp.Regexp, lines []string, goSrc bool) ([]byte, bool) {
	if src == nil {
		return nil, false
	}
	if containsFields(src, lines[0]) {
		return src, true
	}
	m := line.FindSubmatchIndex(src)
	if m == nil {
		return nil, false
	}
	indent, nl := src[m[2]:m[3]], newline(src)
	var ins []byte
	for _, l := range lines {
		ins = append(append(append(ins, indent...), l...), nl...)
	}
	out := append(append(append([]byte(nil), src[:m[0]]...), ins...), src[m[0]:]...)
	if goSrc {
		formatted, err := formatGo(out)
		if err != nil {
			return nil, false
		}
		out = formatted
	}
	return out, true
}

// containsFields reports whether src has a line whose words are line's,
// however spaced (gofmt aligns a struct's fields).
func containsFields(src []byte, line string) bool {
	want := strings.Join(strings.Fields(line), " ")
	for l := range strings.Lines(string(src)) {
		if strings.Join(strings.Fields(l), " ") == want {
			return true
		}
	}
	return false
}

// formatGo is format.Source, keeping a file's CRLF line ends.
func formatGo(src []byte) ([]byte, error) {
	crlf := bytes.Contains(src, []byte("\r\n"))
	out, err := format.Source(src)
	if err != nil || !crlf {
		return out, err
	}
	return bytes.ReplaceAll(out, []byte("\n"), []byte("\r\n")), nil
}
