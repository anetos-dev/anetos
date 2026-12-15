// SPDX-License-Identifier: Apache-2.0

package scaffold

import (
	"fmt"
	"regexp"
)

// inertiaStack is what the generators know of an Inertia stack's
// framework (design D370): its files' names and the lines of its layout
// that make:auth and make:crud patch.
type inertiaStack struct {
	name    string // React: for people
	adapter string // @inertiajs/react: the client, which frontend/package.json depends on
	ext     string // .tsx: a component's file
	entry   string // src/app.tsx: the frontend's entry, which the root view loads
	ui      string // src/components/ui.tsx: the pages' components (a file, or a folder of them)
	// The layout (frontend/src/Layout.tsx): the comment make:auth puts
	// <AccountMenu /> in place of, the import it adds AccountMenu's
	// before (the components' import, uiImport, its indentation the
	// first group; accountImport without it), and a NavLink line, which
	// make:crud adds one after.
	accountMarker *regexp.Regexp
	accountImport string
	uiImport      *regexp.Regexp
	navLinkLine   *regexp.Regexp
	navLink       func(route, key string) string
	// security is how the framework writes HTML unescaped, which the
	// security skill warns of.
	rawHTML string
	// make:orgs' edits of the layout: the home NavLink line, which
	// mainNav takes the place of (with mainNavImport before the
	// components' import), the line showing the notice, which errorFlash
	// follows, and noticeProp, the layout's read of the notice prop, which
	// gets the error prop beside it (errorProp: "" when the layout reads
	// page.props in the markup).
	homeNav       *regexp.Regexp
	mainNav       string
	mainNavImport string
	// prefixLine is the call of setRoutePrefix (in the layout, or in
	// paramsFile), which routeParams follows (route() fills {org} from
	// it), with routesImport, the import of setRoutePrefix, getting
	// setRouteParams.
	prefixLine   *regexp.Regexp
	routeParams  string
	routesImport *regexp.Regexp
	noticeLine   *regexp.Regexp
	errorFlash   string
	noticeProp   *regexp.Regexp
	errorProp    string
	// childMarker is the line of an org kind's Show page before which
	// make:crud --parent adds a child's section (sectionUse, with
	// sectionImport before the page's pagePropsImport); orgNavMembers
	// is MainNav's link to the members, which make:crud --org's links go
	// before.
	childMarker     string
	sectionUse      func(component, prop string) string
	sectionImport   func(component string) string
	pagePropsImport *regexp.Regexp
	orgNavMembers   *regexp.Regexp
	// orgPages are the framework's own pages and components make:orgs
	// writes besides orgsPages (Vue's InlineProof, a component a file).
	orgPages []string
	// navLinkImport is the layout's import of NavLink, which addMainNav
	// takes out when MainNav took its only use; nil where the layout
	// declares NavLink.
	navLinkImport *regexp.Regexp
	// paramsFile is the file of frontend/src where route() gets the
	// org's slug (prefixLine, routesImport), when it isn't the layout
	// (Svelte's routes.ts, whose route() reads the page's props).
	paramsFile string
}

// layout is the stack's layout, relative to the project.
func (s inertiaStack) layout() string { return "frontend/src/Layout" + s.ext }

// inertiaStacks are the Inertia stacks, by framework (InertiaStacks).
// uiImport is a layout's import of its components, on one line or
// wrapped a name a line, as formatters do.
var uiImport = regexp.MustCompile(`(?m)^([ \t]*)import \{[^}]*\} from ['"]\./components/ui['"];?[ \t]*\r?$`)

var inertiaStacks = map[string]inertiaStack{
	"react": {
		name: "React", adapter: "@inertiajs/react", ext: ".tsx", entry: "src/app.tsx", ui: "src/components/ui.tsx",
		accountMarker: regexp.MustCompile(`(?m)^([ \t]*)\{/\* The account's links \(go tool anetos make:auth adds them\)\. \*/\}[ \t]*(\r?)$`),
		accountImport: "import AccountMenu from './components/AccountMenu'",
		uiImport:      uiImport,
		navLinkLine:   regexp.MustCompile(`(?m)^([ \t]*)<NavLink route="[^"]*" label=\{t\('[^']*'\)\} />[ \t]*\r?\n`),
		navLink:       func(route, key string) string { return fmt.Sprintf("<NavLink route=%q label={t('%s')} />", route, key) },
		rawHTML:       "dangerouslySetInnerHTML",
		homeNav:       regexp.MustCompile(`(?m)^([ \t]*)<NavLink route="home" label=\{t\('nav\.home'\)\} />[ \t]*(\r?)$`),
		mainNav:       "<MainNav />",
		mainNavImport: "import MainNav from './components/MainNav'",
		prefixLine:    regexp.MustCompile(`(?m)^([ \t]*)setRoutePrefix\(routePrefix\)[^\r\n]*(\r?)$`),
		routeParams:   "setRouteParams({ org: usePage().props.org?.slug }) // the org's, which route() fills {org} with (anetos make:orgs)",
		routesImport:  regexp.MustCompile(`(?m)^(import \{[^}\n]*\bsetRoutePrefix)\b([^}\n]*\} from '\./types/routes')`),
		noticeLine:    regexp.MustCompile(`(?m)^([ \t]*)\{notice && <Flash>\{notice\}</Flash>\}[ \t]*(\r?)$`),
		errorFlash:    `{error && <Flash tone="error">{error}</Flash>}`,
		noticeProp:    regexp.MustCompile(`(?m)^([ \t]*const \{[^}\n]*\bnotice)\b([^}\n]*\} = usePage\(\)\.props)`),
		errorProp:     ", error",
		childMarker:   "{/* make:crud --parent adds the children's links and lists here. */}",
		sectionUse: func(component, prop string) string {
			return fmt.Sprintf("<%s section={p.%s} />", component, prop)
		},
		sectionImport: func(component string) string {
			return fmt.Sprintf("import %s from '../../components/%s'", component, component)
		},
		pagePropsImport: regexp.MustCompile(`(?m)^()import type \{ PageProps \} from '\.\./\.\./types/pages'`),
		orgNavMembers:   regexp.MustCompile(`(?m)^([ \t]*)\{org\?\.viewMembers && <NavLink route="members\.index" `),
	},
	"vue": {
		name: "Vue", adapter: "@inertiajs/vue3", ext: ".vue", entry: "src/app.ts", ui: "src/components/ui/",
		accountMarker: regexp.MustCompile(`(?m)^([ \t]*)<!-- The account's links \(go tool anetos make:auth adds them\)\. -->[ \t]*(\r?)$`),
		accountImport: "import AccountMenu from './components/AccountMenu.vue'",
		uiImport:      uiImport,
		navLinkLine:   regexp.MustCompile(`(?m)^([ \t]*)<NavLink route="[^"]*" :label="t\('[^']*'\)" />[ \t]*\r?\n`),
		navLink: func(route, key string) string {
			return fmt.Sprintf("<NavLink route=%q :label=\"t('%s')\" />", route, key)
		},
		rawHTML:       "v-html",
		homeNav:       regexp.MustCompile(`(?m)^([ \t]*)<NavLink route="home" :label="t\('nav\.home'\)" />[ \t]*(\r?)$`),
		mainNav:       "<MainNav />",
		mainNavImport: "import MainNav from './components/MainNav.vue'",
		prefixLine:    regexp.MustCompile(`(?m)^([ \t]*)setRoutePrefix\(page\.props\.routePrefix\)[^\r\n]*(\r?)$`),
		routeParams:   "setRouteParams({ org: page.props.org?.slug }) // the org's, which route() fills {org} with (anetos make:orgs)",
		routesImport:  regexp.MustCompile(`(?m)^(import \{[^}\n]*\bsetRoutePrefix)\b([^}\n]*\} from '\./types/routes')`),
		noticeLine:    regexp.MustCompile(`(?m)^([ \t]*)<Flash v-if="page\.props\.notice">\{\{ page\.props\.notice \}\}</Flash>[ \t]*(\r?)$`),
		errorFlash:    `<Flash v-if="page.props.error" tone="error">{{ page.props.error }}</Flash>`,
		childMarker:   "<!-- make:crud --parent adds the children's links and lists here. -->",
		sectionUse: func(component, prop string) string {
			return fmt.Sprintf("<%s :section=%q />", component, prop)
		},
		sectionImport: func(component string) string {
			return fmt.Sprintf("import %s from '../../components/%s.vue'", component, component)
		},
		pagePropsImport: regexp.MustCompile(`(?m)^()import type \{ \w+Props \} from '\.\./\.\./types/pages'`),
		orgNavMembers:   regexp.MustCompile(`(?m)^([ \t]*)<NavLink v-if="page\.props\.org\.viewMembers" route="members\.index" `),
		orgPages:        []string{"components/InlineProof"},
		navLinkImport:   regexp.MustCompile(`(?m)^import NavLink from '\./components/NavLink\.vue'\r?\n`),
	},
	"svelte": {
		name: "Svelte", adapter: "@inertiajs/svelte", ext: ".svelte", entry: "src/app.ts", ui: "src/components/ui/",
		accountMarker: regexp.MustCompile(`(?m)^([ \t]*)<!-- The account's links \(go tool anetos make:auth adds them\)\. -->[ \t]*(\r?)$`),
		accountImport: "import AccountMenu from './components/AccountMenu.svelte'",
		uiImport:      uiImport,
		navLinkLine:   regexp.MustCompile(`(?m)^([ \t]*)<NavLink route="[^"]*" label=\{t\('[^']*'\)\} />[ \t]*\r?\n`),
		navLink: func(route, key string) string {
			return fmt.Sprintf("<NavLink route=%q label={t('%s')} />", route, key)
		},
		rawHTML:       "{@html}",
		homeNav:       regexp.MustCompile(`(?m)^([ \t]*)<NavLink route="home" label=\{t\('nav\.home'\)\} />[ \t]*(\r?)$`),
		mainNav:       "<MainNav />",
		mainNavImport: "import MainNav from './components/MainNav.svelte'",
		paramsFile:    "routes.ts",
		prefixLine:    regexp.MustCompile(`(?m)^([ \t]*)setRoutePrefix\(usePage\(\)\.props\.routePrefix[^\r\n]*(\r?)$`),
		routeParams:   "setRouteParams({ org: usePage().props.org?.slug }) // the org's, which route() fills {org} with (anetos make:orgs)",
		routesImport:  regexp.MustCompile(`(?m)^(import \{[^}\n]*\bsetRoutePrefix)\b([^}\n]*\} from '\./types/routes')`),
		noticeLine:    regexp.MustCompile(`(?m)^([ \t]*)\{#if page\.props\.notice\}[ \t]*\r?\n[ \t]*<Flash>\{page\.props\.notice\}</Flash>[ \t]*\r?\n[ \t]*\{/if\}[ \t]*(\r?)$`),
		errorFlash:    `{#if page.props.error}<Flash tone="error">{page.props.error}</Flash>{/if}`,
		childMarker:   "<!-- make:crud --parent adds the children's links and lists here. -->",
		sectionUse: func(component, prop string) string {
			return fmt.Sprintf("<%s section={p.%s} />", component, prop)
		},
		sectionImport: func(component string) string {
			return fmt.Sprintf("import %s from '../../components/%s.svelte'", component, component)
		},
		pagePropsImport: regexp.MustCompile(`(?m)^([ \t]*)import type \{ \w+Props \} from '\.\./\.\./types/pages'`),
		orgNavMembers:   regexp.MustCompile(`(?m)^([ \t]*)\{#if page\.props\.org\.viewMembers\}<NavLink route="members\.index" `),
		orgPages:        []string{"components/InlineProof"},
		navLinkImport:   regexp.MustCompile(`(?m)^[ \t]*import NavLink from '\./components/NavLink\.svelte'\r?\n`),
	},
}

// InertiaLayout is the layout of a project of an Inertia stack's
// framework (frontend/src/Layout.tsx for react); "" for another.
func InertiaLayout(framework string) string {
	if s, ok := inertiaStacks[framework]; ok {
		return s.layout()
	}
	return ""
}

// InertiaRouteParamsFile is the file where make:orgs gives route() the
// org's slug in a project of an Inertia stack's framework: its own
// (Svelte's frontend/src/routes.ts), else the layout; "" for another.
func InertiaRouteParamsFile(framework string) string {
	if s, ok := inertiaStacks[framework]; ok && s.paramsFile != "" {
		return "frontend/src/" + s.paramsFile
	}
	return InertiaLayout(framework)
}

// InertiaAccountImport is the line importing make:auth's AccountMenu in
// the layout of an Inertia stack's framework ([InertiaLayout]); "" for
// another.
func InertiaAccountImport(framework string) string { return inertiaStacks[framework].accountImport }
