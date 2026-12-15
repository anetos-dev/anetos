// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
)

// orgsFiles are the files make:orgs writes in a project of the web
// stack: template (under templates/orgs) → path in the project.
var orgsFiles = [][2]string{
	{"setup.go.tmpl", "orgs.go"},
	{"web/test.go.tmpl", "orgs_test.go"},
	{"web/flows_test.go.tmpl", "orgs_flows_test.go"},
	{"access.go.tmpl", "app/access/access.go"},
	{"web/common.go.tmpl", "app/handlers/orgs_common.go"},
	{"web/orgs.go.tmpl", "app/handlers/orgs.go"},
	{"web/members.go.tmpl", "app/handlers/members.go"},
	{"web/teams.go.tmpl", "app/handlers/teams.go"},
	{"web/settings.go.tmpl", "app/handlers/org_settings.go"},
	{"web/views.go.tmpl", "views/orgs.go"},
	{"web/orgs.templ.tmpl", "views/orgs.templ"},
	{"web/org.templ.tmpl", "views/org.templ"},
	{"web/routes.go.tmpl", "routes/orgs.go"},
	{"locale.yaml.tmpl", "locales/en/orgs.yaml"},
	{"web/invitation.js.tmpl", "public/static/invitation.js"},
	{"web/confirm.js.tmpl", "public/static/confirm.js"},
}

// orgsNames are the top-level names the web stack's files declare, by
// package directory ("" is the root, package main).
var orgsNames = map[string][]string{
	"app/access":   {"Permissions", "ViewMembers", "Member", "Roles", "OrgRoles"},
	"app/handlers": {"errNotInOrg", "currentOrg", "Proof", "prove", "orgFormErrors", "orgFormError", "stepFormError", "mayChangeSettings", "orgUserID", "orgUsers", "Orgs", "NewOrg", "OfferID", "offerTo", "AcceptOffer", "OrgID", "Invitations", "InvitationToken", "InvitationID", "joinedOrg", "Members", "orgRole", "MemberRole", "MemberInput", "InviteMember", "notOrgMember", "Teams", "TeamInput", "manageTeams", "manageTeam", "TeamID", "TeamMemberInput", "TeamMemberPath", "OrgSettings", "OrgName", "OrgTransfer", "ProofInput", "OrgDeletion"},
	"views":        {"OrgsHome", "MembersData", "MemberRow", "OrgSettingsData", "can", "currentOrg", "loggedIn", "overviewLead", "orgPageAllowed", "mayView", "askFirst", "roleName", "roleOptions", "orgRoles", "memberRoles", "inviteTargets", "memberOptions", "invitationTarget", "invitedTarget", "changeStep", "userName", "OrgsPage", "orgURL", "InvitationLinkPage", "InvitationGone", "InvitationPage", "proofFields", "optionalProofFields", "mainNav", "orgNav", "orgLink", "orgDataLink", "overviewLink", "OrgOverviewPage", "MembersPage", "TeamsPage", "TeamPage", "OrgSettingsPage", "changeCard", "inlineProof"},
	"routes":       {"Orgs", "noStore"},
	"":             {"setupOrgs", "ownedModels", "orgContact", "eachOrgUser", "pruneInvitations", "orgsWorld", "newOrgsWorld", "noPersonalOrgs", "actAs", "orgID", "orgRoute", "ada", "dan", "eve", "fay", "orgRoutes", "TestOrgRoutes", "outsideOrgRoutes", "TestOutsideOrgRoutes", "TestOrgIDsInForms", "orgProof", "withFields", "lastOrgInvitation", "registerUser", "withCoOwner", "changeState", "TestPersonalOrg", "TestOrgInvitations", "TestOrgInvitationsDeclinedWrongAndRevoked", "TestOrgInvitationIntoATeam", "TestOrgOwners", "TestOrgAdminsDontMakeOwners", "TestOrgTransfer", "TestOrgTransferCanceled", "TestOrgStepsTakeThePassword", "TestOrgChangesLapse", "TestOrgDeletion", "TestOrgDeletionApprovedAndPurged", "TestOrgApprovalByANewOwner", "TestOrgDeletionCanceled", "TestDeleteAccountLeavesOrgs"},
}

// orgsInertiaFiles are the files make:orgs writes in a project of an
// Inertia stack: the web stack's Go, with Inertia's renders (the pages'
// props in app/handlers/org_pages.go), besides the framework's pages
// (orgsPages).
var orgsInertiaFiles = [][2]string{
	{"setup.go.tmpl", "orgs.go"},
	{"web/test.go.tmpl", "orgs_test.go"},
	{"web/flows_test.go.tmpl", "orgs_flows_test.go"},
	{"access.go.tmpl", "app/access/access.go"},
	{"web/common.go.tmpl", "app/handlers/orgs_common.go"},
	{"web/orgs.go.tmpl", "app/handlers/orgs.go"},
	{"web/members.go.tmpl", "app/handlers/members.go"},
	{"web/teams.go.tmpl", "app/handlers/teams.go"},
	{"web/settings.go.tmpl", "app/handlers/org_settings.go"},
	{"inertia/pages.go.tmpl", "app/handlers/org_pages.go"},
	{"web/routes.go.tmpl", "routes/orgs.go"},
	{"locale.yaml.tmpl", "locales/en/orgs.yaml"},
}

// orgsPages are the pages and components make:orgs writes in a project
// of an Inertia stack, under templates/orgs/<framework> and the
// project's frontend/src, without the framework's extension.
var orgsPages = []string{
	"components/MainNav", "components/ProofFields", "components/AskFirst",
	"pages/Orgs/Index", "pages/Orgs/InvitationLink", "pages/Orgs/Invitation",
	"pages/Org/Overview", "pages/Org/Members", "pages/Org/Teams", "pages/Org/Team", "pages/Org/Settings",
}

// orgsInertiaNames are orgsNames in a project of an Inertia stack.
var orgsInertiaNames = map[string][]string{
	"app/access": orgsNames["app/access"],
	"app/handlers": append(append([]string(nil), orgsNames["app/handlers"]...),
		"orgsIndexPage", "invitationLinkPage", "invitationPage", "orgOverviewPage", "membersPage", "teamsPage", "teamPage", "orgSettingsPage",
		"SharedOrg", "sharedOrg", "toOrg", "OrgOption", "OrgsHome", "OrgsIndexProps", "OrgLink", "InvitedItem", "OfferItem", "DeletedOrgItem",
		"orgsIndexProps", "InvitationLinkProps", "InvitationProps", "InvitationItem", "invitationProps", "OrgOverviewProps", "orgOverviewProps",
		"MembersData", "MemberRow", "MembersProps", "MemberItem", "InvitationLine", "membersProps", "TeamsProps", "TeamItem", "teamsProps",
		"TeamProps", "TeamMember", "teamProps", "canManageTeams", "OrgSettingsData", "OrgSettingsProps", "ChangeItem", "orgSettingsProps",
		"roleName", "orgRoleOptions", "inviteTargets", "invitationTarget", "invitedText", "userName"),
	"routes": orgsNames["routes"],
	"":       append([]string{"orgSees"}, orgsNames[""]...),
}

// orgsAPIFiles are the files make:orgs writes in an API project.
var orgsAPIFiles = [][2]string{
	{"setup.go.tmpl", "orgs.go"},
	{"api/test.go.tmpl", "orgs_test.go"},
	{"access.go.tmpl", "app/access/access.go"},
	{"api/handlers.go.tmpl", "app/handlers/orgs.go"},
	{"api/routes.go.tmpl", "routes/orgs.go"},
	{"api/locale.yaml.tmpl", "locales/en/orgs.yaml"},
}

// orgsAPINames are orgsNames in an API project.
var orgsAPINames = map[string][]string{
	"app/access":   {"Permissions", "ViewMembers", "Member", "Roles", "OrgRoles"},
	"app/handlers": {"OrgsAPI", "OrgResponse", "orgResponse", "orgResponses", "OrgProof", "orgFormErrors", "orgFormError", "stepFormError", "errNotInOrg", "currentOrg", "orgUsers", "NewOrgInput", "OrgNameInput", "MemberResponse", "orgRole", "MemberRoleInput", "MemberInput", "notOrgMember", "InvitationResponse", "invitationResponse", "InviteInput", "InvitationIDInput", "TeamResponse", "TeamInput", "manageTeams", "manageTeam", "TeamIDInput", "TeamMemberInput", "TeamMemberPath", "ChangeResponse", "changeResponse", "PendingResponse", "TransferInput", "DeleteInput", "OfferResponse", "offerTo", "OfferInput", "OrgIDInput"},
	"routes":       {"Orgs", "fullTokens"},
	"":             {"setupOrgs", "ownedModels", "orgContact", "eachOrgUser", "pruneInvitations", "orgsWorld", "newOrgsWorld", "orgToken", "createOrgToken", "actAs", "sendJSON", "orgID", "orgRoute", "ada", "dan", "eve", "fay", "orgProof", "orgRoutes", "TestOrgRoutes", "outsideOrgRoutes", "TestOutsideOrgRoutes", "TestOrgIDsInBodies", "withFields", "lastOrgInvitation", "withCoOwner", "changeState", "TestPersonalOrg", "TestOrgInvitations", "TestOrgOwners", "TestOrgTransfer", "TestOrgApprovalByANewOwner", "TestOrgTransferCanceled", "TestOrgDeletionPurged", "TestOrgTeams"},
}

// OrgsOptions are make:orgs' choices.
type OrgsOptions struct {
	// NoPersonal leaves personal orgs out: ORGS_PERSONAL=false in the
	// settings files (and the tests).
	NoPersonal bool
}

// OrgsResult is what [MakeOrgs] did.
type OrgsResult struct {
	// Created are the files written, relative to the project.
	Created []string
	// Wired says main.go's setup now calls setupOrgs after setupAuth;
	// when false, the app calls it itself (Manual says how).
	Wired bool
	// Hooked says app/handlers/accounts.go, as make:auth wrote it, now
	// creates the personal org and takes a deleted user out of their
	// orgs; when false, Manual says what to add.
	Hooked bool
	// AdminRoles says make:admin's roles moved from setupAdmin (admin.go)
	// to setupOrgs, with the app's (app/access), and setupAdmin adds the
	// orgs pages (admin.Orgs); with Wired, setup calls setupOrgs before
	// setupAdmin: the admin needs package orgs before its org-owned
	// resources.
	AdminRoles bool
	// Scheduled says main.go's schedules now prunes expired invitations.
	Scheduled bool
	// Nav says the layout's nav is now mainNav (an Inertia stack's
	// MainNav), and Flash that it shows error messages.
	Nav, Flash bool
	// Shared says, in a project of an Inertia stack, that every page gets
	// the request's org and error message (app/handlers/pages.go).
	Shared bool
	// Framework is the Inertia stack's framework, "" for another stack.
	Framework string
	// Env are the settings files the ORGS_* settings were added to.
	Env []string
	// API says the project is an API project ([IsAPI]): JSON endpoints.
	API bool
	// SPA is the framework of the API project's single-page app, "" for
	// none; SPAPages says make:orgs wrote its org pages (where it writes
	// none yet, the app builds them on the endpoints).
	SPA      string
	SPAPages bool
	// SPAUpdated are the SPA's files make:orgs changed besides the
	// layout: the route table, the login's landing (auth).
	SPAUpdated []string
	// Manual are the edits make:orgs couldn't make, for the app to make
	// by hand.
	Manual []string
}

// accountsHook is make:auth's account hooks file.
const accountsHook = "app/handlers/accounts.go"

// MakeOrgs writes organizations into the project at root, after
// make:auth: package orgs set up with the app's roles (orgs.go,
// app/access), the routes and handlers of the user's orgs, an org's
// members, teams, invitations, settings, transfer and deletion, their
// English text and the tests. It writes nothing if one of the files
// exists already, or a name they declare is taken in its package; if a
// write fails, it removes what it wrote. Then it fills in make:auth's
// account hooks, calls setupOrgs from setup in main.go, prunes expired
// invitations in the schedule, makes the layout's nav the org's, and
// adds the ORGS_* settings to the settings files, each where the file is
// as the generators wrote it; Manual lists the edits it couldn't make.
func MakeOrgs(root string, opts OrgsOptions, _ time.Time) (OrgsResult, error) {
	res := OrgsResult{API: IsAPI(root), Framework: InertiaFramework(root)}
	b, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return res, err
	}
	mod := modfile.ModulePath(b)
	if mod == "" {
		return res, errors.New("go.mod has no module line")
	}
	framework := InertiaFramework(root)
	if !mainCalls(root, "setupAuth(") {
		return res, errors.New("main.go doesn't call setupAuth: run go tool anetos make:auth first (organizations need accounts)")
	}
	files, names := orgsFiles, orgsNames
	dirs := []string{"app/handlers", "app/models", "views", "routes", "locales", "public/static"}
	if res.API {
		files, names = orgsAPIFiles, orgsAPINames
		dirs = []string{"app/handlers", "app/models", "routes", "locales"}
		res.SPA = SPAFramework(root)
		if o := spaKits[res.SPA].orgs; o != nil {
			// The SPA's pages: the org pages' English text (a superset of
			// the API's) with them.
			files = slices.Clone(files)
			for i := range files {
				if files[i][1] == "locales/en/orgs.yaml" {
					files[i][0] = "locale.yaml.tmpl"
				}
			}
			files = append(files, o.files...)
			dirs = append(dirs, "frontend/src")
			res.SPAPages = true
		}
	}
	if framework != "" {
		files, names = slices.Clone(orgsInertiaFiles), orgsInertiaNames
		dirs = []string{"app/handlers", "app/models", "routes", "locales", "frontend/src"}
		ext := inertiaStacks[framework].ext
		for _, p := range append(slices.Clone(orgsPages), inertiaStacks[framework].orgPages...) {
			files = append(files, [2]string{framework + "/" + p + ext + ".tmpl", "frontend/src/" + p + ext})
		}
	}
	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(root, dir)); err != nil {
			return res, fmt.Errorf("no %s directory: make:orgs adds to a project made with anetos new and make:auth", dir)
		}
	}
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f[1]))); err == nil {
			return res, fmt.Errorf("%s exists: make:orgs writes nothing over the app's files", f[1])
		}
	}
	for dir, list := range names {
		taken, err := declared(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return res, err
		}
		for _, n := range list {
			if taken[n] {
				return res, fmt.Errorf("%s already declares %s, which make:orgs would add: rename yours, or add organizations by hand", dirLabel(dir), n)
			}
		}
	}

	// An app that sets up roles already (make:admin's admin.go): its
	// rbac.New gets the app's roles, and setupOrgs uses its registry.
	rbacTaken, err := projectCalls(root, "rbac.New(")
	if err != nil {
		return res, err
	}
	// make:admin's roles, as it wrote them, move to setupOrgs, which
	// setup then calls before setupAdmin (D558).
	// With admin.go changed, setupOrgs still sets up the roles, and the
	// steps left are printed (adminRoles).
	var adminSrc []byte
	adminRoles := false
	if rbacTaken && !res.API {
		if adminSrc, err = adminWithoutRoles(filepath.Join(root, "admin.go")); err != nil {
			return res, err
		}
		if adminSrc == nil {
			b, err := os.ReadFile(filepath.Join(root, "admin.go"))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return res, err
			}
			adminRoles = bytes.Contains(b, []byte("rbac.New(")) && bytes.Contains(b, []byte("admin.New("))
		}
	}
	ownRBAC := !rbacTaken || adminSrc != nil || adminRoles
	data := struct {
		Module                                  string
		API, Personal, RBAC, AdminRole, Inertia bool
		V                                       string // where the pages' data types are: "views." in the web stack
	}{mod, res.API, !opts.NoPersonal, ownRBAC, ownRBAC && rbacTaken, framework != "", "views."}
	if framework != "" {
		data.V = ""
	}
	out := make([][]byte, len(files))
	for i, f := range files {
		if out[i], err = render("templates/orgs/"+f[0], "", data); err != nil {
			return res, err
		}
	}
	// The files make:orgs edits, as they are, so a failure puts them back.
	edited := []string{"main.go", "admin.go", accountsHook, "views/layout.templ", "app/handlers/pages.go", ".env", ".env.example", "deploy/production.env.example"}
	if framework != "" {
		edited = append(edited, inertiaStacks[framework].layout())
		if f := inertiaStacks[framework].paramsFile; f != "" {
			edited = append(edited, "frontend/src/"+f)
		}
	}
	if res.SPAPages {
		k := spaKits[res.SPA]
		edited = append(edited, "frontend/"+k.layout, k.orgs.landing.file)
		if k.table {
			edited = append(edited, "frontend/"+k.routes)
		}
	}
	before := map[string][]byte{}
	for _, name := range edited {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return res, err
		}
		before[name] = b
	}
	undo := func(err error) (OrgsResult, error) {
		for _, c := range res.Created {
			_ = os.Remove(filepath.Join(root, filepath.FromSlash(c)))
		}
		_ = os.Remove(filepath.Join(root, "app", "access")) // if make:orgs created it, it's empty
		for name, b := range before {
			if b != nil {
				_ = os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), b, 0o644)
			}
		}
		return OrgsResult{}, fmt.Errorf("%w (the files written were removed)", err)
	}
	for i, f := range files {
		if err := writeNew(filepath.Join(root, filepath.FromSlash(f[1])), out[i], 0o644); err != nil {
			return undo(err)
		}
		res.Created = append(res.Created, f[1])
	}

	// make:auth's hooks, when the file is as it wrote them.
	authTmpl, orgsTmpl := "templates/auth/accounts.go.tmpl", "templates/orgs/accounts.go.tmpl"
	if res.API {
		authTmpl, orgsTmpl = "templates/auth/api/accounts.go.tmpl", "templates/orgs/api/accounts.go.tmpl"
	}
	hooks, err := fillHooks(root, mod, authTmpl, orgsTmpl)
	if err != nil {
		return undo(err)
	}
	switch hooks {
	case hooksFilled:
		res.Hooked = true
	case hooksWritten:
		res.Created = append(res.Created, accountsHook)
		res.Manual = append(res.Manual, hooksCalls(res.API)...)
	case hooksEdited:
		res.Manual = append(res.Manual, hooksEditedManual(res.API))
	}

	call, after := orgsCall, authCall
	if res.API {
		call, after = orgsCallAPI, authCallAPI
	}
	if res.Wired, err = replaceIn(filepath.Join(root, "main.go"), after, call, "setupOrgs("); err != nil {
		return undo(err)
	}
	adminFirst := `main.go's setup: call setupOrgs (orgs.go) before setupAdmin (the admin finds the org-owned models when they're added), with setupAuth's *auth.Auth:
	if _, err := setupOrgs(app, srv.Router(), sessions, a); err != nil {
		return nil, err
	}
	if err := setupAdmin(app, srv.Router(), sessions, a); err != nil {`
	switch {
	case adminSrc != nil:
		// After make:admin, which keeps the *auth.Auth: setupOrgs, which
		// now sets up its roles, before setupAdmin.
		if err := os.WriteFile(filepath.Join(root, "admin.go"), adminSrc, 0o644); err != nil {
			return undo(err)
		}
		res.AdminRoles = true
		if !res.Wired {
			if res.Wired, err = replaceIn(filepath.Join(root, "main.go"), adminSetupCall, orgsSetupCall+adminSetupCall, "setupOrgs("); err != nil {
				return undo(err)
			}
		}
		if !res.Wired {
			res.Manual = append(res.Manual, adminFirst)
		}
	case adminRoles:
		// make:admin's roles, changed: setupOrgs sets up the roles; the
		// app moves its own there.
		res.Manual = append(res.Manual, `admin.go's setupAdmin: remove its rbac.New and its runner.Add(rbac.Migrations()): setupOrgs (orgs.go) now sets up the roles, the admin role among them; move the roles you added there into setupOrgs's roles`,
			adminFirst, `setupAdmin: add the orgs pages, after admin.Roles:
	if err := admin.Orgs(p); err != nil {
		return err
	}`)
	default:
		if !res.Wired {
			res.Manual = append(res.Manual, wireManual(res.API))
		}
		if rbacTaken {
			res.Manual = append(res.Manual, `the app's rbac.New: give it the app's permissions and roles (app/access), and call setupOrgs after it:
	rbac.New(app, access.Permissions, append(roles, access.Roles...)...)`)
			if adminCalled, err := projectCalls(root, "admin.New("); err == nil && adminCalled {
				res.Manual = append(res.Manual, `the admin: call setupOrgs before setupAdmin (the admin finds the org-owned models when they're added), and add the orgs pages in setupAdmin:
	if err := admin.Orgs(p); err != nil {
		return err
	}`)
			}
		}
	}
	if res.Scheduled, err = replaceIn(filepath.Join(root, "main.go"), schedulesNone, schedulesPrune, `"prune-invitations"`); err != nil {
		return undo(err)
	}
	if !res.Scheduled {
		res.Manual = append(res.Manual, `main.go's schedules: prune expired invitations every night:
	s.Add(schedule.DailyAt("03:00"), "prune-invitations", pruneInvitations, schedule.OnOneServer())`)
	}

	if framework != "" {
		if res.Shared, err = shareOrg(filepath.Join(root, "app", "handlers", "pages.go")); err != nil {
			return undo(err)
		}
		if !res.Shared {
			res.Manual = append(res.Manual, `app/handlers/pages.go: give every page the request's org and error message, in Shared:
	Org   *SharedOrg `+"`json:\"org\"`"+`
	Error string     `+"`json:\"error\"`"+`
and in SharedProps:
	Org:   sharedOrg(c),
	Error: view.Flash(c, "error"),`)
		}
		stack := inertiaStacks[framework]
		layout := filepath.Join(root, filepath.FromSlash(stack.layout()))
		if res.Nav, err = addMainNav(layout, stack); err != nil {
			return undo(err)
		}
		if !res.Nav {
			params := stack.layout()
			if stack.paramsFile != "" {
				params = "frontend/src/" + stack.paramsFile
			}
			res.Manual = append(res.Manual, stack.layout()+": put "+stack.mainNav+" (components/MainNav) in the header's nav, for the org's links;\nimport MainNav ("+stack.mainNavImport+"), and take out the imports nothing uses any more.\n"+params+": give route() the org's slug, which the org pages' links need: import setRouteParams with setRoutePrefix, and call it after setRoutePrefix:\n\t"+stack.routeParams)
		}
		if res.Flash, err = addErrorFlashTo(layout, stack); err != nil {
			return undo(err)
		}
		if !res.Flash {
			res.Manual = append(res.Manual, stack.layout()+": show the error prop's message, as it shows the notice (the org pages flash errors)")
		}
	} else if !res.API {
		layout := filepath.Join(root, "views", "layout.templ")
		if res.Nav, err = replaceLine(layout, `@navLink("home", i18n.T(ctx, "nav.home"))`, "@mainNav()", "@mainNav()"); err != nil {
			return undo(err)
		}
		if !res.Nav {
			res.Manual = append(res.Manual, "views/layout.templ: put @mainNav() (views/org.templ) in the header's nav, for the org's links")
		}
		if res.Flash, err = addErrorFlash(layout); err != nil {
			return undo(err)
		}
		if !res.Flash {
			res.Manual = append(res.Manual, `views/layout.templ: show view.Flash(ctx, "error") messages, as it shows "status" ones (the org pages flash errors)`)
		}
	}

	if res.SPAPages {
		manual, err := addSPAOrgs(root, res.SPA)
		if err != nil {
			return undo(err)
		}
		k := spaKits[res.SPA]
		changed := func(file string) bool {
			return !slices.ContainsFunc(manual, func(m string) bool { return strings.HasPrefix(m, file+":") })
		}
		res.Nav = changed("frontend/" + k.layout)
		for _, f := range []string{"frontend/" + k.routes, k.orgs.landing.file} {
			if k.table || f != "frontend/"+k.routes {
				if changed(f) {
					res.SPAUpdated = append(res.SPAUpdated, f)
				}
			}
		}
		res.Manual = append(res.Manual, manual...)
	}

	for _, name := range []string{".env", ".env.example", "deploy/production.env.example"} {
		if before[name] == nil {
			continue
		}
		added, err := addSettings(filepath.Join(root, filepath.FromSlash(name)), orgsSettings(res.API, res.SPAPages, opts.NoPersonal, before[name]))
		if added || err != nil {
			res.Env = append(res.Env, name)
		}
		if err != nil {
			return undo(err)
		}
	}
	return res, nil
}

// What fillHooks did.
const (
	hooksFilled  = iota // replaced make:auth's file
	hooksWritten        // wrote the file, missing in a project from before v0.9
	hooksEdited         // left the app's edited file alone
)

// fillHooks writes make:orgs' account hooks over make:auth's, when the
// file is as make:auth wrote it, or where it is missing (a project from
// before v0.9, whose handlers don't call the hooks yet), unless the
// handlers declare their names.
func fillHooks(root, mod, authTmpl, orgsTmpl string) (int, error) {
	file := filepath.Join(root, filepath.FromSlash(accountsHook))
	data := struct{ Module string }{mod}
	filled, err := render(orgsTmpl, "", data)
	if err != nil {
		return 0, err
	}
	cur, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		taken, err := declared(filepath.Dir(file))
		if err != nil {
			return 0, err
		}
		for _, n := range []string{"HomeURL", "userCreated", "deletingUser", "accountKept"} {
			if taken[n] {
				return hooksEdited, nil
			}
		}
		return hooksWritten, writeNew(file, filled, 0o644)
	}
	if err != nil {
		return 0, err
	}
	want, err := render(authTmpl, "", data)
	if err != nil {
		return 0, err
	}
	if !bytes.Equal(bytes.ReplaceAll(cur, []byte("\r\n"), []byte("\n")), want) {
		return hooksEdited, nil
	}
	return hooksFilled, os.WriteFile(file, filled, 0o644)
}

// hooksCalls says where to call the hooks make:orgs wrote in a project
// whose make:auth is from before v0.9.
func hooksCalls(api bool) []string {
	if api {
		return []string{`app/handlers/auth.go, Register: in the transaction that creates the user, after db.Create,
call userCreated (app/handlers/accounts.go), which creates their personal org:
	if err := userCreated(ctx, u); err != nil {
		return err
	}`}
	}
	return []string{
		`app/handlers/auth.go, Register and SocialUser: in the transaction that creates the user, after
db.Create, call userCreated (app/handlers/accounts.go), which creates their personal org:
	if err := userCreated(ctx, u); err != nil {
		return err
	}`,
		`app/handlers/settings.go, DeleteAccount: first in its transaction, call deletingUser, which takes
the user out of their orgs; after it, send an org's last owner back to the settings page:
	if err := deletingUser(ctx, u); err != nil {
		return err
	}
	…
	if kept := (*accountKept)(nil); errors.As(err, &kept) {
		c.Session().Flash("error", kept.message)
		return c.Redirect(http.StatusSeeOther, web.MustURL(c, "settings"))
	}`,
		`auth.go, setupAuth: lead logging in to the user's last or personal org,
	auth.WithDefaultHomeURL(handlers.HomeURL)
then, in auth_test.go, the redirects after registering and logging in (not those to the page
asked for) go to handlers.HomeURL, not "/dashboard"`,
	}
}

// hooksEditedManual says what to put in the app's own account hooks.
func hooksEditedManual(api bool) string {
	if api {
		return `app/handlers/accounts.go (yours): userCreated creates the user's personal org:
	_, err := orgs.CreatePersonal(ctx, u.AuthID(), i18n.T(ctx, "orgs.personal"))`
	}
	return `app/handlers/accounts.go (yours): userCreated creates the user's personal org, deletingUser
takes them out of their orgs, and logging in leads to their last or personal org:
	_, err := orgs.CreatePersonal(ctx, u.AuthID(), i18n.T(ctx, "orgs.personal"))  // userCreated
	err := orgs.RemoveUser(ctx, u.AuthID())  // deletingUser; orgs.ErrLastOwner: an *accountKept with
	                                         // i18n.T(ctx, "orgs.errors.last_owner_account")
	const HomeURL = "/orgs/enter"`
}

// wireManual says how to call setupOrgs where make:orgs couldn't.
func wireManual(api bool) string {
	if api {
		return `main.go's setup: call setupOrgs (orgs.go) after setupAuth, with its *auth.Auth:
	a, err := setupAuth(app, srv.Router())
	…
	if _, err := setupOrgs(app, srv.Router(), a); err != nil {`
	}
	return `main.go's setup: call setupOrgs (orgs.go) after setupAuth, with its *auth.Auth:
	a, err := setupAuth(app, srv.Router(), sessions)
	…
	if _, err := setupOrgs(app, srv.Router(), sessions, a); err != nil {`
}

// orgsCall replaces make:auth's authCall in main.go: the *auth.Auth goes
// to setupOrgs.
const orgsCall = `	// Accounts (anetos make:auth): registration, login with a password,
	// Google or GitHub, two-factor authentication, account settings, email
	// verification, password reset and API tokens.
	a, err := setupAuth(app, srv.Router(), sessions)
	if err != nil {
		return nil, err
	}
	// Organizations (anetos make:orgs): orgs, members, teams, invitations,
	// transfer and deletion (orgs.go).
	if _, err := setupOrgs(app, srv.Router(), sessions, a); err != nil {
		return nil, err
	}
`

// orgsSetupCall is orgsCall's setupOrgs call, which make:orgs adds
// after make:admin's setupAdmin call.
const (
	orgsSetupCall = `	// Organizations (anetos make:orgs): orgs, members, teams, invitations,
	// transfer and deletion (orgs.go).
	if _, err := setupOrgs(app, srv.Router(), sessions, a); err != nil {
		return nil, err
	}
`
)

// adminWithoutRoles returns admin.go, as make:admin wrote it, without
// its roles (adminRBAC and its imports) and with the orgs pages
// (admin.Orgs), or nil when admin.go isn't there or was changed there.
func adminWithoutRoles(file string) ([]byte, error) {
	src, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := strings.ReplaceAll(string(src), "\r\n", "\n")
	if strings.Count(s, adminRBAC) != 1 || strings.Count(s, adminRBACImports) != 1 ||
		strings.Count(s, adminRolesPage) != 1 || strings.Contains(s, "admin.Orgs(") {
		return nil, nil
	}
	s = strings.Replace(s, adminRBAC, "", 1)
	s = strings.Replace(s, adminRBACImports, "", 1)
	s = strings.Replace(s, adminRolesPage, adminRolesPage+adminOrgsPages, 1)
	return []byte(s), nil
}

// adminRBAC is make:admin's roles in setupAdmin, and adminRBACImports
// their imports; adminRolesPage its roles pages, after which make:orgs
// adds the orgs pages (adminOrgsPages).
const (
	adminRBAC = `	// Roles and permissions (package auth/rbac): roles in code here, and
	// more in the database, made in the admin from its permissions.
	runner, err := anetos.Resolve[*migrate.Runner](app)
	if err != nil {
		return err
	}
	if err := runner.Add(rbac.Migrations()); err != nil {
		return err
	}
	roles := []rbac.Role{{Name: "admin", Title: "Administrator", Super: true}}
	if _, err := rbac.New(app, nil, roles...); err != nil {
		return err
	}
`
	adminRBACImports = "\t\"anetos.dev/anetos/auth/rbac\"\n\t\"anetos.dev/anetos/db/migrate\"\n"
	adminRolesPage   = `	if err := admin.Roles(p); err != nil {
		return err
	}
`
	adminOrgsPages = `	// The organizations (anetos make:orgs): their members, teams,
	// invitations and records.
	if err := admin.Orgs(p); err != nil {
		return err
	}
`
)

// orgsCallAPI is orgsCall in an API project.
const orgsCallAPI = `	// Accounts (anetos make:auth): registration, login with API tokens
	// (and two-factor codes), email verification, password reset and
	// change, token management.
	a, err := setupAuth(app, srv.Router())
	if err != nil {
		return nil, err
	}
	// Organizations (anetos make:orgs): orgs, members, teams, invitations,
	// transfer and deletion (orgs.go).
	if _, err := setupOrgs(app, srv.Router(), a); err != nil {
		return nil, err
	}
`

// schedulesNone is an anetos new project's schedules, with no tasks, and
// schedulesPrune make:orgs' (pruneInvitations is in orgs.go).
const (
	schedulesNone = `func schedules(s *schedule.Scheduler) error {
	return nil
}`
	schedulesPrune = `func schedules(s *schedule.Scheduler) error {
	// Expired invitations (anetos make:orgs), deleted every night. Package
	// orgs adds its own task, orgs:run-due, every hour: it carries out
	// confirmed transfers and purges deleted orgs.
	return s.Add(schedule.DailyAt("03:00"), "prune-invitations", pruneInvitations, schedule.OnOneServer())
}`
)

// replaceIn replaces old, once, with new in file, and reports whether the
// file has it: true also when it has done already (it contains done).
func replaceIn(file, old, new, done string) (bool, error) {
	src, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	s := strings.ReplaceAll(string(src), "\r\n", "\n")
	if strings.Contains(s, done) {
		return true, nil
	}
	if strings.Count(s, old) != 1 {
		return false, nil
	}
	return true, os.WriteFile(file, []byte(strings.Replace(s, old, new, 1)), 0o644)
}

// replaceLine replaces the line of file that is old, indented, with new
// at the same indent, and reports whether the file has new (done).
func replaceLine(file, old, new, done string) (bool, error) {
	src, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if bytes.Contains(src, []byte(done)) {
		return true, nil
	}
	re := regexp.MustCompile(`(?m)^([ \t]*)` + regexp.QuoteMeta(old) + `(\r?)$`)
	if len(re.FindAllIndex(src, -1)) != 1 {
		return false, nil
	}
	return true, os.WriteFile(file, re.ReplaceAll(src, []byte("${1}"+strings.ReplaceAll(new, "$", "$$")+"${2}")), 0o644)
}

// flashStatus is the layout's status message, as anetos new writes it;
// make:orgs adds the error message's after it.
var flashStatus = regexp.MustCompile(`(?m)^([ \t]*)if msg := view\.Flash\(ctx, "status"\); msg != "" \{\r?\n[ \t]*@ui\.Flash\(ui\.Success\) \{\r?\n[ \t]*\{ msg \}\r?\n[ \t]*\}\r?\n[ \t]*\}\r?\n`)

// addErrorFlash makes the layout show "error" flash messages after the
// "status" ones, and reports whether it does.
func addErrorFlash(layout string) (bool, error) {
	src, err := os.ReadFile(layout)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if bytes.Contains(src, []byte(`view.Flash(ctx, "error")`)) {
		return true, nil
	}
	m := flashStatus.FindSubmatchIndex(src)
	if m == nil || len(flashStatus.FindAllIndex(src, -1)) != 1 {
		return false, nil
	}
	in := string(src[m[2]:m[3]])
	block := in + `if msg := view.Flash(ctx, "error"); msg != "" {` + "\n" +
		in + "\t@ui.Flash(ui.Error) {\n" +
		in + "\t\t{ msg }\n" +
		in + "\t}\n" +
		in + "}\n"
	patched := append(append(append([]byte(nil), src[:m[1]]...), block...), src[m[1]:]...)
	return true, os.WriteFile(layout, patched, 0o644)
}

// orgsSettings is the ORGS_* block of a settings file (current is its
// content): the defaults, commented out, but ORGS_PERSONAL=false without
// personal orgs, and in an API project ORGS_INVITE_URL, the client's page
// for an invitation's link; with the SPA's pages, that they take the
// path strategy.
func orgsSettings(api, spa, noPersonal bool, current []byte) string {
	personal := "# ORGS_PERSONAL=true"
	if noPersonal {
		personal = "ORGS_PERSONAL=false"
	}
	strategy := ""
	if spa {
		strategy = "# The SPA's org pages (frontend/src) take the path strategy only.\n"
	}
	invite := ""
	if api {
		client := "https://app.example.com"
		if m := regexp.MustCompile(`(?m)^AUTH_CLIENT_URL=(\S+)`).FindSubmatch(current); m != nil {
			client = strings.TrimRight(strings.Trim(string(m[1]), `"'`), "/")
		}
		invite = `# The client app's page for an invitation's link: the email links to it,
# with the token after #, which it posts to /api/v1/invitations/lookup,
# accept or decline.
ORGS_INVITE_URL=` + client + "/invitations#{token}\n"
	}
	return `
# Organizations (anetos make:orgs, package orgs). The defaults are shown:
# an org's pages are under /orgs/<slug>/; every user has a personal org;
# invitations last 7 days; a transfer or deletion waits for another
# owner's approval and lapses after 7 days; a confirmed transfer happens
# a day later; a deleted org can be restored for 30 days.
` + strategy + `# ORGS_STRATEGY=path
# ORGS_PATH_PREFIX=orgs
` + personal + `
# ORGS_INVITE_TTL=168h
# ORGS_CHANGE_APPROVAL=true
# ORGS_CHANGE_TTL=168h
# ORGS_TRANSFER_WAIT=24h
# ORGS_DELETE_GRACE=720h
` + invite
}

// sharedUserField is the field of an Inertia project's Shared
// (app/handlers/pages.go) that shareOrg adds the org's and the error's
// after, and sharedUserValue its value in SharedProps.
var (
	sharedUserField = regexp.MustCompile("(?m)^\tUser \\*SharedUser +`json:\"user\"`[ \t]*\r?\n")
	sharedUserValue = regexp.MustCompile(`(?m)^\t\tUser: +u,[ \t]*\r?\n`)
)

// shareOrg gives every page of an Inertia project the request's org and
// the error message a handler flashed (Shared's Org and Error, in
// app/handlers/pages.go), as anetos new writes the file, and reports
// whether they have them.
func shareOrg(pages string) (bool, error) {
	src, err := os.ReadFile(pages)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if bytes.Contains(src, []byte("sharedOrg(c)")) {
		return true, nil
	}
	f, v := sharedUserField.FindIndex(src), sharedUserValue.FindIndex(src)
	if f == nil || v == nil || !bytes.Contains(src, []byte(`"anetos.dev/anetos/view"`)) {
		return false, nil
	}
	nl := string(newline(src))
	field := "\t// Org is the request's org (anetos make:orgs: app/handlers/org_pages.go)," + nl +
		"\t// null outside one." + nl +
		"\tOrg *SharedOrg `json:\"org\"`" + nl +
		"\t// Error is the error message a handler flashed (c.Session().Flash(\"error\"," + nl +
		"\t// …)): the org pages' refusals." + nl +
		"\tError string `json:\"error\"`" + nl
	value := "\t\tOrg: sharedOrg(c)," + nl + "\t\tError: view.Flash(c, \"error\")," + nl
	var out []byte
	out = append(append(append(out, src[:f[1]]...), field...), src[f[1]:v[1]]...)
	out = append(append(out, value...), src[v[1]:]...)
	formatted, err := formatGo(out)
	if err != nil {
		return false, nil //nolint:nilerr // Go that doesn't format is the app's: make:orgs lists the change instead
	}
	return true, os.WriteFile(pages, formatted, 0o644)
}

// addMainNav puts the stack's MainNav in an Inertia project's layout in
// place of the home page's link, as anetos new writes it, and imports it,
// and gives route() the org's slug (addRouteParams) in the layout or the
// stack's paramsFile; it reports whether both are done, and changes
// neither file unless it can do both.
func addMainNav(layout string, stack inertiaStack) (bool, error) {
	src, err := os.ReadFile(layout)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// The file where route() gets the org's slug: the layout, or the
	// stack's own (Svelte's routes.ts, whose route() reads the page).
	paramsPath, params := layout, src
	if stack.paramsFile != "" {
		paramsPath = filepath.Join(filepath.Dir(layout), stack.paramsFile)
		if params, err = os.ReadFile(paramsPath); errors.Is(err, os.ErrNotExist) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	params, ok := addRouteParams(params, stack)
	if !ok {
		return false, nil
	}
	if stack.paramsFile == "" {
		src = params
	}
	if !bytes.Contains(src, []byte(stack.mainNav)) {
		if stack.homeNav.FindIndex(src) == nil || stack.uiImport.FindIndex(src) == nil {
			return false, nil
		}
		if !bytes.Contains(src, []byte(stack.mainNavImport)) {
			imp := stack.uiImport.FindSubmatchIndex(src)
			line := string(src[imp[2]:imp[3]]) + stack.mainNavImport + string(newline(src))
			src = append(append(append([]byte(nil), src[:imp[0]]...), line...), src[imp[0]:]...)
		}
		m := stack.homeNav.FindSubmatchIndex(src)
		var out []byte
		out = append(append(append(out, src[:m[0]]...), src[m[2]:m[3]]...), stack.mainNav...)
		out = append(append(out, src[m[4]:m[5]]...), src[m[1]:]...)
		// The layout's NavLink import, when MainNav took its only use (an
		// unused import fails vue-tsc and svelte-check).
		if stack.navLinkImport != nil && !bytes.Contains(out, []byte("<NavLink")) {
			out = stack.navLinkImport.ReplaceAll(out, nil)
		}
		src = out
	}
	if stack.paramsFile != "" {
		if err := os.WriteFile(paramsPath, params, 0o644); err != nil {
			return false, err
		}
	}
	return true, os.WriteFile(layout, src, 0o644)
}

// addRouteParams makes route() fill {org} with the org's slug, given
// after the locale's prefix in src (the stack's prefixLine), and reports
// whether src does: unchanged when it does already.
func addRouteParams(src []byte, stack inertiaStack) ([]byte, bool) {
	if bytes.Contains(src, []byte(stack.routeParams)) {
		return src, true
	}
	if stack.prefixLine.FindIndex(src) == nil || stack.routesImport.FindIndex(src) == nil {
		return src, false
	}
	if m := stack.routesImport.FindSubmatchIndex(src); !bytes.Contains(src[m[0]:m[1]], []byte("setRouteParams")) {
		src = append(append(append(append([]byte(nil), src[:m[3]]...), ", setRouteParams"...), src[m[4]:m[5]]...), src[m[1]:]...)
	}
	p := stack.prefixLine.FindSubmatchIndex(src)
	line := string(newline(src)) + string(src[p[2]:p[3]]) + stack.routeParams
	return append(append(append([]byte(nil), src[:p[4]]...), line...), src[p[4]:]...), true
}

// addErrorFlashTo makes an Inertia project's layout show the error prop's
// message after the notice's, as anetos new writes it, and reports
// whether it does.
func addErrorFlashTo(layout string, stack inertiaStack) (bool, error) {
	src, err := os.ReadFile(layout)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if bytes.Contains(src, []byte(stack.errorFlash)) {
		return true, nil
	}
	if stack.noticeLine.FindIndex(src) == nil || stack.errorProp != "" && stack.noticeProp.FindIndex(src) == nil {
		return false, nil
	}
	if stack.errorProp != "" {
		m := stack.noticeProp.FindSubmatchIndex(src)
		src = append(append(append(append([]byte(nil), src[:m[3]]...), stack.errorProp...), src[m[4]:m[5]]...), src[m[1]:]...)
	}
	m := stack.noticeLine.FindSubmatchIndex(src)
	// A line as indented after the notice's (before its line end).
	line := string(newline(src)) + string(src[m[2]:m[3]]) + stack.errorFlash
	out := append(append(append([]byte(nil), src[:m[4]]...), line...), src[m[4]:]...)
	return true, os.WriteFile(layout, out, 0o644)
}
