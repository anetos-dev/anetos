// SPDX-License-Identifier: Apache-2.0

package securitycheck

import "context"

// Site is a place in the project's code the anetos tool found and the
// app's rules judge (design D484): SQL written by hand, whose tables
// only the app can tell apart (package orgs: the org-owned ones), or a
// call stepping outside the org filters.
type Site struct {
	// Kind is SiteSQL or SiteUnfiltered.
	Kind string `json:"kind"`
	// Where is the function (app/handlers.Projects.Export), File and
	// Line its place, as findings have them.
	Where string `json:"where"`
	File  string `json:"file,omitempty"`
	Line  int    `json:"line,omitempty"`
	// Call is the function called: "db.Raw", "orgs.Unfiltered".
	Call string `json:"call"`
	// Tables are the tables a SiteSQL's SQL names (package sqlscan),
	// when Constant.
	Tables []string `json:"tables,omitempty"`
	// Constant says the SQL (or the reason given to orgs.Unfiltered) is
	// a constant the tool could read.
	Constant bool `json:"constant"`
	// Reason is the reason: orgs.Unfiltered's argument, or a SiteSQL
	// line's //anetos:unfiltered mark ("" without one).
	Reason string `json:"reason,omitempty"`
	// Marked says a SiteSQL's line has the mark (its Reason may still be
	// empty).
	Marked bool `json:"marked,omitempty"`
	// Unfiltered says a SiteSQL runs in a context the function got from
	// orgs.Unfiltered (whose own site gives the reason).
	Unfiltered bool `json:"unfiltered,omitempty"`
}

// The kinds of Site.
const (
	SiteSQL        = "sql"
	SiteUnfiltered = "unfiltered"
)

// UnfilteredMark starts the comment that says why a line's SQL may name
// an org-owned table: //anetos:unfiltered <reason>.
const UnfilteredMark = "//anetos:unfiltered"

type sitesKey struct{}

// WithSites returns ctx with the tool's sites, for the rules of a
// security check it ran.
func WithSites(ctx context.Context, sites []Site) context.Context {
	if sites == nil {
		sites = []Site{}
	}
	return context.WithValue(ctx, sitesKey{}, sites)
}

// Sites returns the tool's sites in ctx; false when the check runs
// without the tool (the app's own security:check), which didn't read
// the code.
func Sites(ctx context.Context) ([]Site, bool) {
	s, ok := ctx.Value(sitesKey{}).([]Site)
	return s, ok
}
