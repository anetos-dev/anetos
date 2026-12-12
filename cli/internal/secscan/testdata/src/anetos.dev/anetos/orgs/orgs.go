// SPDX-License-Identifier: Apache-2.0

// Package orgs is a stub of Anetos's, for the analyzer's tests.
package orgs

import "context"

type Owned struct{ OrgID int64 }

func Unfiltered(ctx context.Context, reason string) context.Context { return ctx }
