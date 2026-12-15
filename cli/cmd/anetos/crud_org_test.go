// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"anetos.dev/anetos/cli/internal/modelgen"
	"anetos.dev/anetos/cli/internal/scaffold"
)

// orgKinds are the make:crud --org runs of the org crud tests: a resource
// and its children at every nesting, down to a child five deep (whose
// parent's page finds the ids above its own), org-wide data, and an open
// resource with a child.
var orgKinds = [][]string{
	{"Project", "name:string", "description:text:optional", "--org"},
	{"Task", "title:string", "done:bool", "--parent=Project"},
	{"Subtask", "title:string", "--parent=Task", "--nesting=full"},
	{"Comment", "body:text", "--parent=Subtask", "--nesting=full"},
	{"Reply", "body:string", "--parent=Comment", "--nesting=full"},
	{"Note", "body:string", "points:int", "--parent=Project", "--nesting=inline"},
	{"Tag", "name:string:unique", "--org=shared"},
	{"Board", "name:string", "--org=open"},
	{"Card", "title:string", "code:string:unique", "due_on:date:optional", "--parent=Board"},
}

// orgCrudProject makes orgsProject's project of stack, and the kinds of
// orgKinds in it: the first with make:crud (which builds the project),
// the others with scaffold.MakeOrgCrud, then the columns, the templ code
// and a build once, so the test spends its time on what the kinds write.
func orgCrudProject(t *testing.T, stack, db string) string {
	t.Helper()
	dir := orgsProject(t, stack, db)
	code, out, errOut := runCmd(t, append([]string{"make:crud"}, orgKinds[0]...)...)
	if code != 0 || strings.Contains(out, "Change by hand") {
		t.Fatalf("make:crud %s: %d\n%s\n%s", strings.Join(orgKinds[0], " "), code, out, errOut)
	}
	now := time.Now()
	for i, args := range orgKinds[1:] {
		var fields []string
		var opts scaffold.OrgCrudOptions
		for _, a := range args[1:] {
			switch {
			case strings.HasPrefix(a, "--org="):
				opts.Kind = strings.TrimPrefix(a, "--org=")
			case strings.HasPrefix(a, "--parent="):
				opts.Parent = strings.TrimPrefix(a, "--parent=")
			case strings.HasPrefix(a, "--nesting="):
				opts.Nesting = strings.TrimPrefix(a, "--nesting=")
			default:
				fields = append(fields, a)
			}
		}
		// A minute apart: the migrations' ids order them.
		res, err := scaffold.MakeOrgCrud(dir, args[0], fields, opts, now.Add(time.Duration(i+1)*time.Minute))
		if err != nil || len(res.Manual) > 0 {
			t.Fatalf("make:crud %s: %v %v", strings.Join(args, " "), err, res.Manual)
		}
	}
	changes, err := modelgen.Generate(dir, "./app/models")
	if err == nil {
		err = modelgen.Apply(changes)
	}
	if err != nil {
		t.Fatal(err)
	}
	if stack == "api" || strings.HasPrefix(stack, "spa-") {
		goIn(t, dir, nil, "run", ".", "openapi")
	} else {
		goIn(t, dir, nil, "tool", "templ", "generate")
	}
	return dir
}

// TestMakeCrudOrg makes a web, an API and an Inertia stack's project
// with make:orgs and every kind of make:crud --org, and runs their tests:
// each kind's routes, crossing orgs and permissions, and who sees and
// changes what. The vue and svelte projects, whose Go is react's, check
// their own files' edits.
func TestMakeCrudOrg(t *testing.T) {
	if testing.Short() {
		t.Skip("creates, builds and tests projects")
	}
	t.Run("web", func(t *testing.T) {
		dir := orgCrudProject(t, "web", "")
		for file, want := range map[string]string{
			"orgs.go":                  `reg.DeclareResource("board", orgs.Kind, access.ViewBoards)`,
			"routes/orgs.go":           "Projects(in, a) // anetos make:crud --org",
			"views/org.templ":          `@orgLink("projects.index", "projects.*", i18n.T(ctx, "projects.title"))`,
			"views/projects.templ":     "@ProjectNotes(row)",
			"views/tasks.templ":        "@TaskSubtasks(row)",
			"app/access/access.go":     "Permissions: []rbac.Permission{ViewMembers, ViewTags, ManageTags, ViewBoards, ViewCards}",
			"app/access/projects.go":   "ViewReplies, CreateReplies, EditReplies, DeleteReplies,",
			"routes/replies.go":        `"/projects/{project}/tasks/{task}/subtasks/{subtask}/comments/{comment}/replies/{id}"`,
			"routes/tasks.go":          `"/projects/{project}/tasks/new"`,
			"views/replies.templ":      "db.Find[models.Subtask](ctx, parent.SubtaskID)",
			"locales/en/projects.yaml": `"project-manager": "Project manager"`,
		} {
			if !strings.Contains(read(t, filepath.Join(dir, file)), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
		goIn(t, dir, nil, "vet", "./...")
		goIn(t, dir, nil, "test", "-count=1", "./...")

		// What make:crud refuses.
		for _, c := range []struct {
			args []string
			want string
		}{
			{[]string{"Item", "name:string", "--org", "--parent=Project"}, "don't go together"},
			{[]string{"Item", "name:string", "--org=private"}, "give resource, open or shared"},
			{[]string{"Item", "name:string", "--nesting=full"}, "--nesting is for a child"},
			{[]string{"Item", "name:string", "--parent=Project", "--nesting=deep"}, "give shallow, full or inline"},
			{[]string{"Item", "name:string", "--parent=Note"}, "has no page of its own"},
			{[]string{"Item", "name:string", "--parent=Subtask"}, "with --nesting=full"},
			{[]string{"Item", "name:string", "--parent=Tag"}, "org-wide data"},
			{[]string{"Item", "name:string", "--parent=User"}, "isn't org-owned"},
			{[]string{"Item", "name:string", "--parent=Ghost"}, "declares no Ghost struct"},
			{[]string{"Item", "project_id:int", "--parent=Project"}, "its resource's column"},
			{[]string{"Item", "org_id:int", "--org"}, "package orgs' column"},
			{[]string{"Project", "name:string", "--org"}, "exists"},
			{[]string{"Item", "board_id:int", "--parent=Project"}, "column naming a Board"},
			{[]string{"Item", "scope:string", "--org"}, "its Scope method"},
			{[]string{"Item", "owned:bool", "--org=shared"}, "orgs.Owned"},
			{[]string{"Role", "name:string", "--org"}, "under the key roles:"},
			{[]string{"Item", "name:string", "--org="}, "--org= needs a value"},
			{[]string{"Item", "name:string", "--org", "open"}, "give the kind as --org=open"},
		} {
			code, _, errOut := runCmd(t, append([]string{"make:crud"}, c.args...)...)
			if code == 0 || !strings.Contains(errOut, c.want) {
				t.Errorf("make:crud %s: %d %q, want %q", strings.Join(c.args, " "), code, errOut, c.want)
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "app/models/item.go")); err == nil {
			t.Error("a refused make:crud wrote the model")
		}

		// The app's own nav: make:crud says what to add.
		org := filepath.Join(dir, "views/org.templ")
		src := strings.Replace(read(t, org), `@orgLink("members.index"`, `@ui.NavLink(web.MustURL(ctx, "members.index")`, 1)
		src = strings.Replace(src, `"members.*", i18n.T(ctx, "orgs.nav.members"))`, `i18n.T(ctx, "orgs.nav.members"), false)`, 1)
		if err := os.WriteFile(org, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out, errOut := runCmd(t, "make:crud", "Label", "name:string", "--org=shared")
		if code != 0 || !strings.Contains(out, "Change by hand") || !strings.Contains(out, `link to the labels: @orgDataLink("labels.view", "labels.index"`) {
			t.Errorf("make:crud with the nav changed: %d\n%s\n%s", code, out, errOut)
		}
	})
	t.Run("api", func(t *testing.T) {
		dir := orgCrudProject(t, "api", "")
		for file, want := range map[string]string{
			"routes/orgs.go":  `res := o.Group(api.Group("", a.Require))`,
			"openapi.json":    "/api/v1/orgs/{org}/projects/{id}/tokens",
			"routes/notes.go": `res.Get("/notes/{id}"`, // inline is shallow: no pages
		} {
			if !strings.Contains(read(t, filepath.Join(dir, file)), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
		goIn(t, dir, nil, "vet", "./...")
		goIn(t, dir, nil, "test", "-count=1", "./...")
	})
	// The API stack's SPAs: make:orgs' and make:crud --org's pages in
	// them (built and type-checked by TestOrgsFrontend, with Node), the
	// route table, the nav and the parents' pages linking to their
	// children; a full child of the resource, one whose row names the
	// two ids above its parent, and the route table and the nav with
	// CRLF line ends. SvelteKit's pages are folders: no route table.
	const svelteOrg = "frontend/src/routes/(user)/orgs/[org]/"
	for _, spa := range []struct {
		name       string
		table, nav string            // the route table ("" for none), MainNav
		files      map[string]string // after the kinds of orgKinds
		more       map[string]string // after Milestone, Item, Step and Label
		first      string            // a kind's route, before the members'
		post       string            // a plain make:crud's link, in MainNav
	}{
		{"spa-react", "frontend/src/routes.tsx", "frontend/src/components/MainNav.tsx", map[string]string{
			"frontend/src/Layout.tsx":                   "<MainNav />",
			"frontend/src/auth.tsx":                     "state?.from ?? '/orgs'",
			"frontend/src/routes.tsx":                   "{ path: 'projects/:project/tasks/:task/subtasks/:subtask/comments/:comment/replies/:id', element: <RepliesShow /> },",
			"frontend/src/components/MainNav.tsx":       "<NavLink to={home + '/projects'} label={t('projects.title')} />",
			"frontend/src/pages/Projects/Show.tsx":      "<NotesSection to={path('/projects/' + item.id + '/notes')} />",
			"frontend/src/pages/Tasks/Show.tsx":         "<SubtasksSection to={path('/projects/' + item.project_id + '/tasks/' + item.id + '/subtasks')} />",
			"frontend/src/pages/Comments/Show.tsx":      "<RepliesSection to={path('/projects/' + params.project + '/tasks/' + params.task + '/subtasks/' + params.subtask + '/comments/' + item.id + '/replies')} />",
			"frontend/src/pages/Cards/Show.tsx":         "const back = path('/boards/' + item.board_id + '/cards')",
			"frontend/src/pages/Tasks/Index.tsx":        "api.tasks.index({ org: org.slug, project: Number(params.project), page: number })",
			"frontend/src/components/ResourceCards.tsx": "resource.token(",
		}, map[string]string{
			"frontend/src/pages/Projects/Show.tsx": "<MilestonesSection to={path('/projects/' + item.id + '/milestones')} />",
			"frontend/src/pages/Items/Show.tsx":    "<StepsSection to={path('/projects/' + item.project_id + '/tasks/' + item.task_id + '/items/' + item.id + '/steps')} />",
			"frontend/src/routes.tsx":              "{ path: 'labels', element: <LabelsIndex /> },\r\n",
			"frontend/src/components/MainNav.tsx":  "{members && <NavLink to={home + '/labels'} label={t('labels.title')} />}\r\n",
		}, "<CardsIndex />", `<NavLink to="/posts" label={t('posts.title')} />`},
		{"spa-vue", "frontend/src/router.ts", "frontend/src/components/MainNav.vue", map[string]string{
			"frontend/src/Layout.vue":                   "<MainNav />",
			"frontend/src/auth.ts":                      "if (to.meta.guest && user.value) return '/orgs'",
			"frontend/src/router.ts":                    "{ path: 'projects/:project/tasks/:task/subtasks/:subtask/comments/:comment/replies/:id', component: RepliesShow },",
			"frontend/src/components/MainNav.vue":       `<NavLink :to="home + '/projects'" :label="t('projects.title')" />`,
			"frontend/src/pages/Projects/Show.vue":      `<NotesSection :to="path('/projects/' + item.id + '/notes')" />`,
			"frontend/src/pages/Tasks/Show.vue":         `<SubtasksSection :to="path('/projects/' + item.project_id + '/tasks/' + item.id + '/subtasks')" />`,
			"frontend/src/pages/Comments/Show.vue":      `<RepliesSection :to="path('/projects/' + params.project + '/tasks/' + params.task + '/subtasks/' + params.subtask + '/comments/' + item.id + '/replies')" />`,
			"frontend/src/pages/Cards/Show.vue":         "return item ? path('/boards/' + item.board_id + '/cards') : ''",
			"frontend/src/pages/Tasks/Index.vue":        "api.tasks.index({ org: org.value.slug, project: Number(params.project), page: number.value })",
			"frontend/src/components/ResourceCards.vue": "resource.token(",
		}, map[string]string{
			"frontend/src/pages/Projects/Show.vue": `<MilestonesSection :to="path('/projects/' + item.id + '/milestones')" />`,
			"frontend/src/pages/Items/Show.vue":    `<StepsSection :to="path('/projects/' + item.project_id + '/tasks/' + item.task_id + '/items/' + item.id + '/steps')" />`,
			"frontend/src/router.ts":               "{ path: 'labels', component: LabelsIndex },\r\n",
			"frontend/src/auth.ts":                 ": '/orgs')",
			"frontend/src/components/MainNav.vue":  `<NavLink v-if="org.can.view_members" :to="home + '/labels'" :label="t('labels.title')" />` + "\r\n",
		}, "component: CardsIndex", `<NavLink to="/posts" :label="t('posts.title')" />`},
		{"spa-svelte", "", "frontend/src/lib/components/MainNav.svelte", map[string]string{
			"frontend/src/routes/+layout.svelte": "<MainNav />",
			"frontend/src/lib/auth.svelte.ts":    "export function returnAfterLogin(",
			svelteOrg + "projects/[project]/tasks/[task]/subtasks/[subtask]/comments/[comment]/replies/[id]/+page.svelte": "api.replies.delete({ org: data.org.slug, project: Number(params.project), task: Number(params.task), subtask: Number(params.subtask), comment: Number(params.comment), id: item.id })",
			"frontend/src/lib/components/MainNav.svelte":                                                                  "<NavLink to={home + '/projects'} label={t('projects.title')} />",
			svelteOrg + "projects/[id]/+page.svelte":                                                                      "<NotesSection to={path('/projects/' + item.id + '/notes')} />",
			svelteOrg + "tasks/[id]/+page.svelte":                                                                         "<SubtasksSection to={path('/projects/' + item.project_id + '/tasks/' + item.id + '/subtasks')} />",
			svelteOrg + "projects/[project]/tasks/[task]/subtasks/[subtask]/comments/[id]/+page.svelte":                   "<RepliesSection to={path('/projects/' + params.project + '/tasks/' + params.task + '/subtasks/' + params.subtask + '/comments/' + item.id + '/replies')} />",
			svelteOrg + "cards/[id]/+page.svelte":                                                                         "const back = $derived(path('/boards/' + item.board_id + '/cards'))",
			svelteOrg + "projects/[project]/tasks/+page.ts":                                                               "api.tasks.index({ org: params.org, project: Number(params.project), page: Number(url.searchParams.get('page')) || 1 })",
			"frontend/src/lib/components/ProjectsForm.svelte":                                                             "api.projects.create({ org: org.slug, ...input(v) })",
			"frontend/src/lib/components/ResourceCards.svelte":                                                            "resource.token(",
		}, map[string]string{
			svelteOrg + "projects/[id]/+page.svelte":     "<MilestonesSection to={path('/projects/' + item.id + '/milestones')} />",
			svelteOrg + "items/[id]/+page.svelte":        "<StepsSection to={path('/projects/' + item.project_id + '/tasks/' + item.task_id + '/items/' + item.id + '/steps')} />",
			svelteOrg + "labels/+page.ts":                "api.labels.index({ org: params.org, page:",
			"frontend/src/lib/auth.svelte.ts":            "returnTo ?? '/orgs'",
			"frontend/src/lib/components/MainNav.svelte": "{#if org.can.view_members}<NavLink to={home + '/labels'} label={t('labels.title')} />{/if}\r\n",
		}, "", `<NavLink to="/posts" label={t('posts.title')} />`},
	} {
		t.Run(spa.name, func(t *testing.T) {
			dir := orgCrudProject(t, spa.name, "")
			for file, want := range spa.files {
				if !strings.Contains(read(t, filepath.Join(dir, file)), want) {
					t.Errorf("%s lacks %q", file, want)
				}
			}
			for file, want := range map[string]string{
				"locales/en/orgs.yaml":          "switch: \"Switch organization\"",
				"locales/en/projects.yaml":      `"project-manager": "Project manager"`,
				"locales/en/org_resources.yaml": "give: \"Give the role\"",
			} {
				if !strings.Contains(read(t, filepath.Join(dir, file)), want) {
					t.Errorf("%s lacks %q", file, want)
				}
			}
			crlf := []string{spa.nav}
			if spa.table != "" {
				routes := read(t, filepath.Join(dir, spa.table))
				if strings.Index(routes, spa.first) > strings.Index(routes, "path: 'members'") {
					t.Error("the kinds' routes aren't among the org's, before the members'")
				}
				crlf = append(crlf, spa.table)
			}
			for _, f := range crlf {
				full := filepath.Join(dir, f)
				if err := os.WriteFile(full, []byte(strings.ReplaceAll(read(t, full), "\n", "\r\n")), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// In-process, as orgCrudProject's (the files are what's checked;
			// the project builds below).
			later := time.Now().Add(time.Hour)
			for i, k := range []struct {
				name, field string
				opts        scaffold.OrgCrudOptions
			}{
				{"Milestone", "title:string", scaffold.OrgCrudOptions{Parent: "Project", Nesting: "full"}},
				{"Item", "name:string", scaffold.OrgCrudOptions{Parent: "Task"}},
				{"Step", "name:string", scaffold.OrgCrudOptions{Parent: "Item", Nesting: "full"}},
				{"Label", "name:string", scaffold.OrgCrudOptions{Kind: "shared"}},
			} {
				res, err := scaffold.MakeOrgCrud(dir, k.name, []string{k.field}, k.opts, later.Add(time.Duration(i)*time.Minute))
				if err != nil || len(res.Manual) > 0 || !res.SPAPages {
					t.Fatalf("make:crud %s: %v %v", k.name, err, res.Manual)
				}
			}
			// A plain kind after make:orgs: its link in MainNav.
			res, err := scaffold.MakeCrud(dir, "Post", []string{"title:string"}, later.Add(time.Hour))
			if err != nil || len(res.SPAManual) > 0 || !strings.Contains(read(t, filepath.Join(dir, spa.nav)), spa.post) {
				t.Fatalf("make:crud Post: %v %v", err, res.SPAManual)
			}
			changes, err := modelgen.Generate(dir, "./app/models")
			if err == nil {
				err = modelgen.Apply(changes)
			}
			if err != nil {
				t.Fatal(err)
			}
			goIn(t, dir, nil, "run", ".", "openapi")
			for file, want := range spa.more {
				if !strings.Contains(read(t, filepath.Join(dir, file)), want) {
					t.Errorf("%s lacks %q", file, want)
				}
			}
			goIn(t, dir, nil, "vet", "./...")
			goIn(t, dir, nil, "test", "-count=1", "./...")
		})
	}
	// The react stack: make:orgs' and make:crud --org's Go is the web
	// stack's with Inertia's renders, and their pages React's (built and
	// type-checked by TestOrgsFrontend, with Node).
	t.Run("react", func(t *testing.T) {
		dir := orgCrudProject(t, "react", "")
		for file, want := range map[string]string{
			"app/handlers/pages.go":                "sharedOrg(c),",
			"frontend/src/Layout.tsx":              "setRouteParams({ org: usePage().props.org?.slug })",
			"frontend/src/components/MainNav.tsx":  `<NavLink route="projects.index" label={t('projects.title')} />`,
			"app/handlers/projects_pages.go":       "NotesSection *NotesSection",
			"app/handlers/projects.go":             "if props.NotesSection, err = ProjectNotes(c, row); err != nil {",
			"frontend/src/pages/Projects/Show.tsx": "<NotesSection section={p.notesSection} />",
			"frontend/src/pages/Tasks/Show.tsx":    "<SubtasksSection section={p.subtasksSection} />",
			"app/handlers/replies_pages.go":        "db.Find[models.Subtask](ctx, parent.SubtaskID)",
			"frontend/src/pages/Boards/Show.tsx":   "<CardsSection section={p.cardsSection} />",
		} {
			if !strings.Contains(read(t, filepath.Join(dir, file)), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
		if !strings.Contains(read(t, filepath.Join(dir, "frontend/src/Layout.tsx")), "<MainNav />") {
			t.Error("the layout doesn't show MainNav")
		}
		for _, f := range []string{"views/projects.templ", "views/org.templ", "public/static/invitation.js"} {
			if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
				t.Errorf("%s: a templ page in the react stack", f)
			}
		}
		goIn(t, dir, nil, "vet", "./...")
		goIn(t, dir, nil, "test", "-count=1", "./...")
	})
	// The vue stack: the same Go (tested above and, with its pages built,
	// by TestOrgsFrontend/vue); the edits of its own files.
	t.Run("vue", func(t *testing.T) {
		dir := orgCrudProject(t, "vue", "")
		layout := read(t, filepath.Join(dir, "frontend/src/Layout.vue"))
		for _, want := range []string{"<MainNav />", "setRouteParams({ org: page.props.org?.slug })", "import { route, setRoutePrefix, setRouteParams } from './types/routes'", `<Flash v-if="page.props.error" tone="error">`} {
			if !strings.Contains(layout, want) {
				t.Errorf("Layout.vue lacks %q", want)
			}
		}
		if strings.Contains(layout, "NavLink") {
			t.Error("Layout.vue keeps NavLink, which MainNav took the place of (an unused import fails vue-tsc)")
		}
		for file, want := range map[string]string{
			"frontend/src/components/MainNav.vue":  `<NavLink route="projects.index" :label="t('projects.title')" />`,
			"frontend/src/pages/Projects/Show.vue": `<NotesSection :section="notesSection" />`,
			"frontend/src/pages/Tasks/Show.vue":    `<SubtasksSection :section="subtasksSection" />`,
			"frontend/src/pages/Boards/Show.vue":   "import CardsSection from '../../components/CardsSection.vue'",
			"app/handlers/projects_pages.go":       "NotesSection *NotesSection",
		} {
			if !strings.Contains(read(t, filepath.Join(dir, file)), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
		for _, f := range []string{"frontend/src/components/InlineProof.vue", "frontend/src/components/ResourceCards.vue", "frontend/src/components/NotesSection.vue"} {
			if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
				t.Error(err)
			}
		}
	})
	// The svelte stack: the same Go; the edits of its own files (route()
	// gets the org's slug in routes.ts, which reads the page's props).
	t.Run("svelte", func(t *testing.T) {
		dir := orgCrudProject(t, "svelte", "")
		layout := read(t, filepath.Join(dir, "frontend/src/Layout.svelte"))
		for _, want := range []string{"<MainNav />", "import MainNav from './components/MainNav.svelte'", `{#if page.props.error}<Flash tone="error">{page.props.error}</Flash>{/if}`} {
			if !strings.Contains(layout, want) {
				t.Errorf("Layout.svelte lacks %q", want)
			}
		}
		if strings.Contains(layout, "NavLink") {
			t.Error("Layout.svelte keeps NavLink, which MainNav took the place of")
		}
		routes := read(t, filepath.Join(dir, "frontend/src/routes.ts"))
		for _, want := range []string{"setRouteParams({ org: usePage().props.org?.slug })", "import { route as path, setRoutePrefix, setRouteParams } from './types/routes'"} {
			if !strings.Contains(routes, want) {
				t.Errorf("routes.ts lacks %q", want)
			}
		}
		for file, want := range map[string]string{
			"frontend/src/components/MainNav.svelte":  `<NavLink route="projects.index" label={t('projects.title')} />`,
			"frontend/src/pages/Projects/Show.svelte": "<NotesSection section={p.notesSection} />",
			"frontend/src/pages/Tasks/Show.svelte":    "<SubtasksSection section={p.subtasksSection} />",
			"frontend/src/pages/Boards/Show.svelte":   "  import CardsSection from '../../components/CardsSection.svelte'",
		} {
			if !strings.Contains(read(t, filepath.Join(dir, file)), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
		for _, f := range []string{"frontend/src/components/InlineProof.svelte", "frontend/src/components/ResourceCards.svelte", "frontend/src/components/NotesSection.svelte"} {
			if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
				t.Error(err)
			}
		}
	})
}

// TestMakeCrudOrgServerDatabases runs TestMakeCrudOrg's projects' tests
// on PostgreSQL and MySQL, when ANETOS_TEST_STACK_POSTGRES_URL and
// ANETOS_TEST_STACK_MYSQL_URL name databases of their own (emptied
// first): the composite foreign keys, the cascades, the filters' SQL.
func TestMakeCrudOrgServerDatabases(t *testing.T) {
	if testing.Short() {
		t.Skip("creates, builds and tests projects")
	}
	for _, d := range []struct{ name, env string }{{"postgres", "ANETOS_TEST_STACK_POSTGRES_URL"}, {"mysql", "ANETOS_TEST_STACK_MYSQL_URL"}} {
		for _, stack := range []string{"web", "api"} {
			t.Run(d.name+"/"+stack, func(t *testing.T) {
				url := os.Getenv(d.env)
				if url == "" {
					t.Skip("set " + d.env + " to a database of its own, which the test empties")
				}
				dir := orgCrudProject(t, stack, d.name)
				goIn(t, dir, []string{"DB_URL=" + url}, "run", ".", "migrate:fresh")
				goIn(t, dir, []string{"DB_URL=" + url}, "test", "-count=1", "./...")
			})
		}
	}
}
