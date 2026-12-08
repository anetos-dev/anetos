// SPDX-License-Identifier: Apache-2.0

package jsonschema

import "testing"

// A generic type's name takes its arguments' last identifiers, whatever
// their module paths have.
func TestBaseName(t *testing.T) {
	for name, want := range map[string]string{
		"ProductResponse":                            "ProductResponse",
		"Page[shop/app/handlers.ProductResponse]":    "PageProductResponse",
		"Page[my-shop/app/handlers.ProductResponse]": "PageProductResponse",
		"Page[example.com/~me/x.Item]":               "PageItem",
		"Pair[a.B,c-d/e.F]":                          "PairBF",
		"Page[*shop/app.Item]":                       "PageItem",
	} {
		if got := baseName(name); got != want {
			t.Errorf("baseName(%q) = %q, want %q", name, got, want)
		}
	}
}
