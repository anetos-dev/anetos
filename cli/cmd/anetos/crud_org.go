// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"anetos.dev/anetos/cli/internal/modelgen"
	"anetos.dev/anetos/cli/internal/scaffold"
)

// orgFlag is make:crud's --org: alone it means a resource.
type orgFlag string

func (f *orgFlag) String() string { return string(*f) }

func (f *orgFlag) Set(v string) error {
	if v == "true" {
		v = "resource"
	}
	*f = orgFlag(v)
	return nil
}

// IsBoolFlag lets --org stand alone; give a kind as --org=open.
func (f *orgFlag) IsBoolFlag() bool { return true }

// makeOrgCrud runs make:crud --org or --parent.
func makeOrgCrud(ctx context.Context, root string, pos []string, opts scaffold.OrgCrudOptions, stdout, stderr io.Writer) int {
	res, err := scaffold.MakeOrgCrud(root, pos[0], pos[1:], opts, time.Now())
	for _, p := range res.Created {
		fmt.Fprintln(stdout, "created", p)
	}
	if err != nil {
		fmt.Fprintln(stderr, "anetos make:crud:", err)
		return 1
	}
	for _, e := range res.Edited {
		fmt.Fprintf(stdout, "updated %s: %s\n", e[0], e[1])
	}
	finish := func(err error) int {
		steps := "go tool anetos generate && go tool templ generate && go build ./..."
		if res.API {
			steps = "go tool anetos generate && go build ./... && go run . openapi"
		}
		if scaffold.InertiaFramework(root) != "" {
			steps += " && go run . types"
		}
		fmt.Fprintf(stderr, "anetos make:crud: %v\nThe files are written; once fixed, finish with:\n\t%s\n", err, steps)
		return 1
	}
	if len(res.Manual) > 0 {
		fmt.Fprintln(stdout, "\nChange by hand (the app's own edits moved what make:crud looks for):")
		for _, m := range res.Manual {
			fmt.Fprintln(stdout, "  -", m)
		}
	}
	changes, err := modelgen.Generate(root, "./app/models")
	if err == nil {
		err = modelgen.Apply(changes)
	}
	if err != nil {
		return finish(fmt.Errorf("generating columns: %w", err))
	}
	for _, c := range changes {
		fmt.Fprintln(stdout, "wrote", rel(root, c.Path))
	}
	if !res.API {
		var templOut bytes.Buffer // templ reports progress on stderr: shown only if it fails
		if err := runGoOut(ctx, root, &templOut, &templOut, "tool", "templ", "generate"); err != nil {
			fmt.Fprint(stderr, templOut.String())
			return finish(err)
		}
	}
	if len(res.Manual) > 0 {
		steps := "go build ./... && go test ./..."
		if res.API {
			steps = "go build ./... && go run . openapi && go test ./..."
			if res.SPA != "" {
				steps = "go build ./... && go run . openapi && go run . types && go test ./..."
			}
		}
		if scaffold.InertiaFramework(root) != "" {
			steps = "go build ./... && go run . types && go test ./..."
		}
		fmt.Fprintln(stdout, "\nOnce changed:", steps)
		return 0
	}
	if err := runGo(ctx, root, stderr, "build", "./..."); err != nil {
		return finish(fmt.Errorf("the project doesn't build: %w", err))
	}
	if res.API {
		updateOpenAPI(ctx, root, stdout, stderr) // and an SPA's API client
		if res.SPA != "" && !res.SPAPages {
			fmt.Fprintf(stdout, "\nThe %s SPA has no pages for them yet: the endpoints are ready for yours.\n", res.SPA)
		}
	} else {
		updateTypes(ctx, root, stdout, stderr) // an Inertia stack's pages
	}
	path := wildcard.ReplaceAllString(res.Path, "<$1>")
	where := "then open " + path
	switch {
	case res.Path == "":
		where = "they're on their parent's page"
	case res.SPAPages:
		where = "then open " + strings.TrimPrefix(path, "/api/v1")
	case res.API:
		where = "then GET " + path
	}
	fmt.Fprintf(stdout, `
Who may do what is in app/access/%s; docs.anetos.dev's guide "Generate
an org's data" says how to change it.

Next:
  go run . migrate     create the table
  go test ./...        the tests (%s)
  go tool anetos dev   %s
`, tableFile(res.Created), testFile(res.Created), where)
	return 0
}

// wildcard is a route pattern's wildcard, {org}.
var wildcard = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// tableFile is the app/access file among the files make:crud wrote.
func tableFile(created []string) string {
	for _, f := range created {
		if rest, ok := strings.CutPrefix(f, "app/access/"); ok {
			return rest
		}
	}
	return "access.go"
}
