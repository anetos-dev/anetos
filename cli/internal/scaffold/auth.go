// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
)

// authFiles are the files make:auth writes: template → path in the
// project. The migration's path is added with its timestamp.
var authFiles = [][2]string{
	{"user.go.tmpl", "app/models/user.go"},
	{"handlers.go.tmpl", "app/handlers/auth.go"},
	{"accounts.go.tmpl", "app/handlers/accounts.go"},
	{"settings.go.tmpl", "app/handlers/settings.go"},
	{"mailers.go.tmpl", "app/mailers/auth.go"},
	{"pages.templ.tmpl", "views/auth.templ"},
	{"settings.templ.tmpl", "views/settings.templ"},
	{"mail.templ.tmpl", "views/auth_mail.templ"},
	{"routes.go.tmpl", "routes/auth.go"},
	{"setup.go.tmpl", "auth.go"},
	{"test.go.tmpl", "auth_test.go"},
	{"locale.yaml.tmpl", "locales/en/auth.yaml"},
	{"factory.go.tmpl", "database/factories/users.go"},
}

// authInertiaFiles are the files make:auth writes in a project of an
// Inertia stack (InertiaFramework), besides the framework's pages
// (authPages): the web stack's Go, with Inertia's renders.
var authInertiaFiles = [][2]string{
	{"user.go.tmpl", "app/models/user.go"},
	{"handlers.go.tmpl", "app/handlers/auth.go"},
	{"accounts.go.tmpl", "app/handlers/accounts.go"},
	{"settings.go.tmpl", "app/handlers/settings.go"},
	{"mailers.go.tmpl", "app/mailers/auth.go"},
	{"mail.templ.tmpl", "views/auth_mail.templ"},
	{"routes.go.tmpl", "routes/auth.go"},
	{"setup.go.tmpl", "auth.go"},
	{"test.go.tmpl", "auth_test.go"},
	{"locale.yaml.tmpl", "locales/en/auth.yaml"},
	{"factory.go.tmpl", "database/factories/users.go"},
}

// authPages are the pages and components make:auth writes in a project
// of an Inertia stack, under templates/auth/<framework> and the
// project's frontend/src, without the framework's extension.
var authPages = []string{
	"components/AccountMenu", "components/SocialButtons",
	"pages/Auth/Register", "pages/Auth/Login", "pages/Auth/ForgotPassword", "pages/Auth/ResetPassword",
	"pages/Auth/TwoFactorChallenge", "pages/Auth/ConfirmPassword", "pages/Auth/TwoFactor",
	"pages/Auth/Dashboard", "pages/Auth/Settings", "pages/Auth/RevertEmail",
}

// authAPIFiles are the files make:auth writes in an API project
// (IsAPI): template → path in the project.
var authAPIFiles = [][2]string{
	{"api/user.go.tmpl", "app/models/user.go"},
	{"api/handlers.go.tmpl", "app/handlers/auth.go"},
	{"api/accounts.go.tmpl", "app/handlers/accounts.go"},
	{"api/mailers.go.tmpl", "app/mailers/auth.go"},
	{"api/mail.html.tmpl", "app/mailers/auth.html"},
	{"api/routes.go.tmpl", "routes/auth.go"},
	{"api/setup.go.tmpl", "auth.go"},
	{"api/test.go.tmpl", "auth_test.go"},
	{"api/locale.yaml.tmpl", "locales/en/auth.yaml"},
	{"factory.go.tmpl", "database/factories/users.go"},
}

// authCall is what make:auth adds to setup in main.go, after the routes.
const authCall = `	// Accounts (anetos make:auth): registration, login with a password,
	// Google or GitHub, two-factor authentication, account settings, email
	// verification, password reset and API tokens.
	if _, err := setupAuth(app, srv.Router(), sessions); err != nil {
		return nil, err
	}
`

// routesCall is the line of an anetos new project's main.go that
// make:auth adds its call after.
const routesCall = "routes.Register(srv.Router(), sessions)"

// authCallAPI and routesCallAPI are authCall and routesCall in an API
// project.
const (
	authCallAPI = `	// Accounts (anetos make:auth): registration, login with API tokens
	// (and two-factor codes), email verification, password reset and
	// change, token management.
	if _, err := setupAuth(app, srv.Router()); err != nil {
		return nil, err
	}
`
	routesCallAPI = "routes.Register(srv.Router())"
)

// AuthResult is what [MakeAuth] did.
type AuthResult struct {
	// Created are the files written, relative to the project.
	Created []string
	// Wired says main.go now calls setupAuth; when false, the app must
	// call it itself.
	Wired bool
	// Menu says the layout (views/layout.templ) now shows AccountMenu in
	// its header; when false, the app adds it where it wants it. Always
	// false in an API project, which has no layout.
	Menu bool
	// Env are the settings files (.env, .env.example,
	// deploy/production.env.example) the SOCIAL_* settings (in an API
	// project, AUTH_CLIENT_URL) were added to.
	Env []string
	// API says the project is an API project ([IsAPI]): the accounts are
	// JSON endpoints logging in with API tokens.
	API bool
	// Shared says, in a project of an Inertia stack, that every page gets
	// the logged-in user (app/handlers/pages.go's currentUser calls
	// authUser); when false, the app makes it do so.
	Shared bool
	// SPA is the framework of the API project's single-page app whose
	// account pages it wrote (frontend/src/pages/Auth; [SPAFramework]),
	// "" for none; SPAManual says what to add to the SPA by hand, where
	// the app's own edits moved what it looks for. Since v0.7.
	SPA       string
	SPAManual []string
}

// MakeAuth writes the account scaffolding into the project at root:
// the User model, the handlers, the emails, the pages, the routes, the
// users table's migration, setupAuth and its tests, and the Users
// factory. It writes nothing if
// one of the files exists already, or a name they declare is taken in
// its package; if a write fails, it removes what it wrote. When setup in
// main.go has the routes.Register call of an anetos new project, it adds
// the call to setupAuth after it. It adds the SOCIAL_* settings, empty,
// to .env, .env.example and deploy/production.env.example.
func MakeAuth(root string, now time.Time) (AuthResult, error) {
	var res AuthResult
	b, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return res, err
	}
	mod := modfile.ModulePath(b)
	if mod == "" {
		return res, errors.New("go.mod has no module line")
	}
	res.API = IsAPI(root)
	framework := InertiaFramework(root)
	dirs, files, names := []string{"app/models", "app/handlers", "views", "routes", "database/migrations", "locales"}, authFiles, authNames
	migration := "migration.go.tmpl"
	switch {
	case res.API:
		dirs, files, names = []string{"app/models", "app/handlers", "routes", "database/migrations", "locales"}, authAPIFiles, authAPINames
		migration = "api/migration.go.tmpl"
	case framework != "":
		dirs, files, names = append(dirs, "frontend/src"), authInertiaFiles, authInertiaNames
		ext := inertiaStacks[framework].ext
		for _, p := range authPages {
			files = append(files, [2]string{framework + "/" + p + ext + ".tmpl", "frontend/src/" + p + ext})
		}
	}
	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(root, dir)); err != nil {
			return res, fmt.Errorf("no %s directory: make:auth adds to a project made with anetos new", dir)
		}
	}
	if framework != "" && !hasNavItem(root, framework) {
		return res, fmt.Errorf("frontend/%s was written before anetos v0.7 and has no NavItem or ErrorText, which make:auth's components use: write v0.7's with go tool anetos css:use anetos --force (commit first; the upgrade guide says what else to change), then run make:auth", inertiaStacks[framework].ui)
	}
	files = append([][2]string(nil), files...)
	if m, ok := existingMigration(filepath.Join(root, "database", "migrations"), "_create_users_table.go"); ok {
		return res, fmt.Errorf("database/migrations/%s exists: the app has users already", m)
	}
	ts := now.UTC().Truncate(time.Second)
	if last, ok := latestMigration(filepath.Join(root, "database", "migrations")); ok && !ts.After(last) {
		ts = last.Add(time.Second)
	}
	id := ts.Format(idLayout) + "_create_users_table"
	files = append(files, [2]string{migration, "database/migrations/" + id + ".go"})
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f[1]))); err == nil {
			return res, fmt.Errorf("%s exists: make:auth writes nothing over the app's files", f[1])
		}
	}
	// The SPA's pages (an API project's SPA in React), checked with the
	// rest, before anything is written.
	spaFramework := ""
	if res.API {
		spaFramework = SPAFramework(root)
	}
	if spaFramework != "" {
		spa, err := spaAuthFiles(spaFramework)
		if err != nil {
			return res, err
		}
		for _, f := range spa {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f.rel))); err == nil {
				return res, fmt.Errorf("%s exists: make:auth writes nothing over the app's files", f.rel)
			}
		}
	}

	// The names the files declare mustn't be taken in their packages.
	for dir, names := range names {
		taken, err := declared(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil {
			return res, err
		}
		for _, n := range names {
			if taken[n] {
				return res, fmt.Errorf("%s already declares %s, which make:auth would add: rename yours, or add accounts by hand", dirLabel(dir), n)
			}
		}
	}

	// The settings files, as they are: read now, so a file that can't be
	// read stops make:auth before it writes anything.
	envFiles := []string{".env", ".env.example", "deploy/production.env.example"}
	envBefore := map[string][]byte{}
	mainBefore, err := os.ReadFile(filepath.Join(root, "main.go"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return res, err
	}
	for _, name := range envFiles {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return res, err
		}
		envBefore[name] = b
	}

	data := struct {
		Module, ID, Framework, Ext string
		Inertia                    bool
	}{mod, id, framework, inertiaStacks[framework].ext, framework != ""}
	out := make([][]byte, len(files))
	for i, f := range files {
		if out[i], err = render("templates/auth/"+f[0], "", data); err != nil {
			return res, err
		}
	}
	// undo leaves the project as it was.
	// The SPA the app serves (vite:install, before make:auth) is at
	// APP_URL: the emails link there.
	spaOrigin := ""
	if res.API && ServesSPA(root) {
		if b, err := os.ReadFile(filepath.Join(root, "deploy", "production.env.example")); err == nil {
			spaOrigin = appOrigin(b)
		}
	}
	settings := func(name string) string {
		switch {
		case !res.API:
			return socialSettings
		case name == "deploy/production.env.example" && spaOrigin != "":
			return strings.Replace(clientSettingsProd, "https://app.example.com", spaOrigin, 1)
		case name == "deploy/production.env.example":
			return clientSettingsProd
		}
		return clientSettings
	}
	undo := func(err error) (AuthResult, error) {
		for _, c := range res.Created {
			_ = os.Remove(filepath.Join(root, filepath.FromSlash(c)))
		}
		_ = os.Remove(filepath.Join(root, "app", "mailers")) // if make:auth created it, it's empty
		for _, name := range res.Env {
			_ = os.WriteFile(filepath.Join(root, name), envBefore[name], 0o600)
		}
		if res.Wired {
			_ = os.WriteFile(filepath.Join(root, "main.go"), mainBefore, 0o644)
		}
		return AuthResult{}, fmt.Errorf("%w (the files written were removed)", err)
	}
	if !res.API && framework == "" && !HasUI(root) {
		return res, ErrNoUI
	}
	for i, f := range files {
		if err := writeNew(filepath.Join(root, filepath.FromSlash(f[1])), out[i], 0o644); err != nil {
			return undo(err)
		}
		res.Created = append(res.Created, f[1])
	}
	for _, name := range envFiles {
		if envBefore[name] == nil {
			continue // no such file
		}
		added, err := addSettings(filepath.Join(root, name), settings(name))
		if added {
			res.Env = append(res.Env, name)
		}
		if err != nil {
			if !added {
				res.Env = append(res.Env, name) // it may be half written
			}
			return undo(err)
		}
	}
	call, after := authCall, routesCall
	if res.API {
		call, after = authCallAPI, routesCallAPI
	}
	wired, err := wireAuth(filepath.Join(root, "main.go"), call, after)
	res.Wired = wired
	if err == nil && spaFramework != "" {
		created, manual, err := addSPAAuth(root, spaFramework)
		res.Created = append(res.Created, created...)
		if err != nil {
			return undo(err)
		}
		res.SPA, res.SPAManual = spaFramework, manual
	}
	if err != nil || res.API {
		return res, err
	}
	if framework != "" {
		if res.Shared, err = shareUser(filepath.Join(root, "app", "handlers", "pages.go")); err != nil {
			return res, err
		}
		stack := inertiaStacks[framework]
		res.Menu, err = addAccountMenuTo(filepath.Join(root, filepath.FromSlash(stack.layout())), stack)
		return res, err
	}
	res.Menu, err = addAccountMenu(filepath.Join(root, "views", "layout.templ"))
	return res, err
}

// currentUserNone is the body of an Inertia project's currentUser before
// make:auth, which shareUser replaces.
var currentUserNone = regexp.MustCompile(`(?m)^func currentUser\(\*web\.Ctx\) \(\*SharedUser, error\) \{\r?\n\treturn nil, nil\r?\n\}`)

// currentUserShared is the body of an Inertia project's currentUser once
// it returns the logged-in user.
var currentUserShared = regexp.MustCompile(`(?m)^func currentUser\(\w+ \*web\.Ctx\) \(\*SharedUser, error\) \{\r?\n\treturn authUser\(\w+\)`)

// shareUser makes an Inertia project's currentUser (app/handlers/pages.go)
// return the logged-in user, as anetos new writes it, and reports whether
// it does.
func shareUser(pages string) (bool, error) {
	src, err := os.ReadFile(pages)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if currentUserShared.Match(src) {
		return true, nil
	}
	loc := currentUserNone.FindIndex(src)
	if loc == nil {
		return false, nil
	}
	nl := string(newline(src))
	body := "func currentUser(c *web.Ctx) (*SharedUser, error) {" + nl + "\treturn authUser(c) // anetos make:auth: app/handlers/auth.go" + nl + "}"
	patched := append(append(append([]byte(nil), src[:loc[0]]...), body...), src[loc[1]:]...)
	return true, os.WriteFile(pages, patched, 0o644)
}

// addAccountMenuTo puts <AccountMenu /> in an Inertia project's Layout
// (frontend/src/Layout.tsx), where anetos new left a comment for it, and
// imports it; it reports whether the layout shows it.
func addAccountMenuTo(layout string, stack inertiaStack) (bool, error) {
	src, err := os.ReadFile(layout)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if bytes.Contains(src, []byte("<AccountMenu")) {
		return true, nil
	}
	m := stack.accountMarker.FindSubmatchIndex(src)
	// The import of the components, with its indentation (a Svelte
	// layout's imports are indented in <script>), which AccountMenu's
	// goes before.
	imp := stack.uiImport.FindSubmatchIndex(src)
	if m == nil || imp == nil {
		return false, nil
	}
	imported := regexp.MustCompile(`(?m)^[ \t]*` + regexp.QuoteMeta(stack.accountImport)).Match(src)
	var out []byte
	if !imported {
		line := string(src[imp[2]:imp[3]]) + stack.accountImport + string(newline(src))
		src = append(append(append([]byte(nil), src[:imp[0]]...), line...), src[imp[0]:]...)
		m = stack.accountMarker.FindSubmatchIndex(src) // after the import: moved
	}
	out = append(append(append(out, src[:m[0]]...), src[m[2]:m[3]]...), "<AccountMenu />"...)
	out = append(append(out, src[m[4]:m[5]]...), src[m[1]:]...) // the line's \r, if any
	return true, os.WriteFile(layout, out, 0o644)
}

// accountMenu is the line make:auth adds to the layout's header.
const accountMenu = "@AccountMenu()"

// addAccountMenu adds @AccountMenu() to the layout's header, on the line
// after the header's nav (navEnd), as anetos new writes it, and reports
// whether the layout shows it. It leaves a layout without such a nav
// alone, reporting false.
func addAccountMenu(layout string) (bool, error) {
	src, err := os.ReadFile(layout)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if bytes.Contains(src, []byte(accountMenu)) {
		return true, nil
	}
	_, at, indent, ok := navEnd(src)
	if !ok {
		return false, nil
	}
	line := append(append(append([]byte(nil), indent...), accountMenu...), newline(src)...)
	patched := append(append(append([]byte(nil), src[:at]...), line...), src[at:]...)
	return true, os.WriteFile(layout, patched, 0o644)
}

// newline is a file's line ending: \r\n when it has one, else \n.
func newline(src []byte) []byte {
	if bytes.Contains(src, []byte("\r\n")) {
		return []byte("\r\n")
	}
	return []byte("\n")
}

// navEnd finds the line ending the header's nav in a layout: the }
// closing @ui.Nav(…) { (anetos new since v0.5), or else a </nav> inside
// <header> (before). It returns the line's start and end (after its
// newline) and its indentation.
func navEnd(src []byte) (start, end int, indent []byte, ok bool) {
	if m := uiNavOpen.FindSubmatchIndex(src); m != nil {
		indent = src[m[2]:m[3]]
		closing := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(string(indent)) + `\}[ \t]*\r?\n`)
		if c := closing.FindIndex(src[m[1]:]); c != nil {
			return m[1] + c[0], m[1] + c[1], indent, true
		}
		return 0, 0, nil, false
	}
	header := bytes.Index(src, []byte("<header"))
	last := bytes.Index(src, []byte("</header>"))
	if header < 0 || last < header {
		return 0, 0, nil, false
	}
	m := navClose.FindSubmatchIndex(src[header:last])
	if m == nil {
		return 0, 0, nil, false
	}
	return header + m[0], header + m[1], src[header+m[2] : header+m[3]], true
}

// uiNavOpen is the line opening the header's @ui.Nav(…) block.
var uiNavOpen = regexp.MustCompile(`(?m)^([ \t]*)@ui\.Nav\(.*\{[ \t]*\r?\n`)

// navClose is a line closing a <nav>.
var navClose = regexp.MustCompile(`(?m)^([ \t]*)</nav>[ \t]*\r?\n`)

// socialSettings are the settings of login with Google and GitHub.
const socialSettings = `
# Log in with Google and GitHub (anetos make:auth): each is on once its
# client ID and secret are set. Register APP_URL/auth/google/callback
# (or /github/) as the callback URL with the provider.
SOCIAL_GOOGLE_CLIENT_ID=
SOCIAL_GOOGLE_CLIENT_SECRET=
SOCIAL_GITHUB_CLIENT_ID=
SOCIAL_GITHUB_CLIENT_SECRET=
`

// clientSettings and clientSettingsProd are the client app's address of
// an API project's accounts, for development and production.
const (
	clientSettings = `
# The client app's address (anetos make:auth): the verification and
# password reset emails link to its /verify-email and /reset-password
# pages, which send the token in the link to the API.
AUTH_CLIENT_URL=http://localhost:5173
`
	clientSettingsProd = `
# The client app's address (anetos make:auth): the verification and
# password reset emails link to its /verify-email and /reset-password
# pages, which send the token in the link to the API. Required.
AUTH_CLIENT_URL=https://app.example.com
`
)

// addSettings appends block to the settings file, unless the file is
// missing or already has the first setting of block (commented out or
// not), and reports whether it did.
func addSettings(file, block string) (bool, error) {
	cur, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var first string
	for line := range strings.SplitSeq(block, "\n") {
		if k, _, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			first = k
			break
		}
	}
	if first != "" && regexp.MustCompile(`(?m)^[#\s]*(export\s+)?`+regexp.QuoteMeta(first)+`\s*=`).Match(cur) {
		return false, nil
	}
	switch {
	case len(cur) == 0 || bytes.HasSuffix(cur, []byte("\n\n")):
		block = strings.TrimPrefix(block, "\n") // a blank line already
	case !bytes.HasSuffix(cur, []byte("\n")):
		block = "\n" + block
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return false, err
	}
	_, err = f.WriteString(block)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err == nil, err
}

// authNames are the top-level names the generated files declare, by
// package directory ("" is the root, package main).
var authNames = map[string][]string{
	"app/models":         {"User", "Users", "UserCols"},
	"app/handlers":       {"Accounts", "RegisterInput", "LoginInput", "ForgotInput", "ResetInput", "TokenQuery", "NewTokenInput", "TokenID", "CodeInput", "PasswordInput", "ProfileInput", "EmailInput", "NewPasswordInput", "PreferencesInput", "RevertInput", "sendEmailChange", "SocialUser", "SendVerification", "SendPasswordReset", "emailTaken", "cleanName", "HomeURL", "userCreated", "deletingUser", "accountKept"},
	"app/mailers":        {"VerifyEmail", "ResetPassword", "ChangeEmail", "EmailChanging"},
	"views":              {"AccountMenu", "SocialButton", "Register", "Login", "ForgotPassword", "ResetPassword", "Dashboard", "TwoFactorChallenge", "ConfirmPassword", "TwoFactorPage", "TwoFactor", "Choice", "SettingsPage", "Settings", "RevertEmail", "ChangeEmailMail", "EmailChangingMail", "socialButtons", "localeOptions", "zoneOptions", "VerifyEmailMail", "ResetPasswordMail", "authMail"},
	"routes":             {"Auth"},
	"database/factories": {"Users", "UserPassword", "userHash"},
	"":                   {"setupAuth", "authRegister", "authLink", "TestRegisterAndVerify", "TestResendVerification", "TestRegisterValidation", "TestLoginAndLogout", "TestTwoFactor", "TestSettings", "TestChangeEmail", "TestRevertEmailChange", "TestDisabledAccount", "TestLoginReturnsToTheRequestedPage", "TestPasswordReset", "TestResetLogsOutAndRevokesTokens", "TestAPIToken", "TestSocialLogin", "TestSocialLoginFindsVerifiedAccounts"},
}

// authInertiaNames are authNames in a project of an Inertia stack.
var authInertiaNames = map[string][]string{
	"app/models":         {"User", "Users", "UserCols"},
	"app/handlers":       {"Accounts", "RegisterInput", "LoginInput", "ForgotInput", "ResetInput", "TokenQuery", "NewTokenInput", "TokenID", "CodeInput", "PasswordInput", "ProfileInput", "EmailInput", "NewPasswordInput", "PreferencesInput", "RevertInput", "sendEmailChange", "SocialUser", "SendVerification", "SendPasswordReset", "emailTaken", "cleanName", "registerPage", "loginPage", "forgotPage", "resetPage", "challengePage", "confirmPage", "twoFactorPage", "dashboardPage", "settingsPage", "revertEmailPage", "NoProps", "SocialButton", "SocialProps", "ResetProps", "TwoFactorProps", "DashboardProps", "TokenProps", "SettingsProps", "Choice", "RevertEmailProps", "authUser", "HomeURL", "userCreated", "deletingUser", "accountKept"},
	"app/mailers":        {"VerifyEmail", "ResetPassword", "ChangeEmail", "EmailChanging"},
	"views":              {"ChangeEmailMail", "EmailChangingMail", "VerifyEmailMail", "ResetPasswordMail", "authMail"},
	"routes":             {"Auth"},
	"database/factories": {"Users", "UserPassword", "userHash"},
	"":                   append([]string{"authSees"}, authNames[""]...),
}

// authAPINames are authNames in an API project.
var authAPINames = map[string][]string{
	"app/models":         {"User", "Users", "UserCols"},
	"app/handlers":       {"Accounts", "loginTTL", "tokenTTL", "UserResponse", "userResponse", "LoginResponse", "RegisterInput", "LoginInput", "ChallengeInput", "EmailInput", "LinkInput", "ResetInput", "ChangePasswordInput", "PasswordInput", "CodeInput", "NewTokenInput", "TokenID", "TokenResponse", "NewTokenResponse", "TwoFactorResponse", "TwoFactorSetupResponse", "RecoveryCodesResponse", "emailTaken", "cleanName", "SendVerification", "SendPasswordReset", "tooMany", "tooManyFor", "tokenResponse", "userCreated"},
	"app/mailers":        {"authHTML", "authMail", "authMailData", "authBody", "VerifyEmail", "ResetPassword"},
	"routes":             {"Auth"},
	"database/factories": {"Users", "UserPassword", "userHash"},
	"":                   {"setupAuth", "authClient", "authApp", "authRegister", "linkToken", "authLogin", "TestRegisterAndVerify", "TestResendVerification", "TestRegisterValidation", "TestLoginAndLogout", "TestLoginThrottled", "TestTwoFactor", "TestDisabledAccount", "TestPasswordReset", "TestResetOfUnverifiedAddress", "TestResetRevokesTokens", "TestChangePassword", "TestAPITokens"},
}

func dirLabel(dir string) string {
	if dir == "" {
		return "package main"
	}
	return dir
}

// declared returns the top-level names the Go files of dir declare
// (tests included; generated templ code included). A missing directory
// declares none.
func declared(dir string) (map[string]bool, error) {
	names := map[string]bool{}
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					names[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						names[spec.Name.Name] = true
					case *ast.ValueSpec:
						for _, n := range spec.Names {
							names[n.Name] = true
						}
					}
				}
			}
		}
	}
	// templ files declare components; their generated code may not exist
	// yet.
	templs, err := filepath.Glob(filepath.Join(dir, "*.templ"))
	if err != nil {
		return nil, err
	}
	for _, file := range templs {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		for _, m := range templDecl.FindAllSubmatch(b, -1) {
			names[string(m[1])] = true
		}
	}
	return names, nil
}

var templDecl = regexp.MustCompile(`(?m)^templ\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)

// wireAuth adds call, the setupAuth call, to setup in main.go, after
// its routes.Register(…) statement, which must read after, and reports
// whether setup calls setupAuth. It leaves main.go alone, reporting
// false, when it has no such setup.
func wireAuth(main, call, after string) (bool, error) {
	src, err := os.ReadFile(main)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, main, src, parser.SkipObjectResolution)
	if err != nil {
		return false, nil //nolint:nilerr // not ours to fix: the app wires it
	}
	var setup *ast.FuncDecl
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "setup" && fn.Body != nil {
			setup = fn
		}
	}
	if setup == nil {
		return false, nil
	}
	called := false
	ast.Inspect(setup.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "setupAuth" {
				called = true
			}
		}
		return true
	})
	if called {
		return true, nil
	}
	// The routes.Register(…) statement, directly in setup's body.
	var register ast.Stmt
	for _, st := range setup.Body.List {
		es, ok := st.(*ast.ExprStmt)
		if !ok {
			continue
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok {
			continue
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Register" {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "routes" && register == nil {
				register = st
			}
		}
	}
	params := setup.Type.Params.List
	if register == nil || setup.Type.Results == nil || setup.Type.Results.NumFields() != 2 ||
		len(params) == 0 || len(params[0].Names) == 0 || params[0].Names[0].Name != "app" {
		return false, nil // the call below needs app, srv, sessions and a (value, error) return
	}
	start, end := fset.Position(register.Pos()).Offset, fset.Position(register.End()).Offset
	if string(src[start:end]) != after {
		return false, nil
	}
	nl := bytes.IndexByte(src[end:], '\n')
	if nl < 0 {
		return false, nil
	}
	at := end + nl + 1
	patched := append(append(append([]byte(nil), src[:at]...), call...), src[at:]...)
	return true, os.WriteFile(main, patched, 0o644)
}

// existingMigration returns the name of a migration file in dir ending in
// suffix.
func existingMigration(dir, suffix string) (string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), suffix) {
			return e.Name(), true
		}
	}
	return "", false
}

// hasNavItem reports whether an Inertia project's components have
// NavItem, which the components since v0.7 (K5) have, and make:auth's
// AccountMenu uses (and its SocialButtons, ErrorText).
func hasNavItem(root, framework string) bool {
	s := inertiaStacks[framework]
	ui := filepath.Join(root, "frontend", filepath.FromSlash(s.ui))
	if strings.HasSuffix(s.ui, "/") {
		_, err := os.Stat(filepath.Join(ui, "NavItem"+s.ext))
		return err == nil
	}
	b, err := os.ReadFile(ui)
	return err == nil && strings.Contains(string(b), "function NavItem(")
}
