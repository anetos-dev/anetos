// SPDX-License-Identifier: Apache-2.0

// Package windowtest runs the conformance suites' checks of time windows
// (a ttl, a lease, a delay) so that a slow machine doesn't fail them.
//
// A check that something lasts for its window, such as "the job is still
// leased", proves something only if it ran before the window could have
// ended. When the machine stalls (a busy CI runner, a long pause) and as
// much time as the window has passed by the time the check runs, a store
// that let the window end is right, and the check proves nothing. Run
// then tries the step again with a window twice as long, so the test
// stays quick on a fast machine and still catches a store that ends a
// window early.
package windowtest

import (
	"testing"
	"time"
)

// Tries is how many windows Run tries: the first, then two, four and
// eight times as long.
const Tries = 4

// Run calls try with the attempt (0, 1, ...) and a window of first, and,
// while try returns false, again with a window twice as long, up to
// Tries times in all; then it fails the test. try returns false when a
// check ran too late to count (see [Late]), and fails the test itself
// for anything else. Each attempt uses state of its own, such as a queue
// or a key prefix named after the attempt: a stalled attempt leaves its
// state behind.
func Run(t testing.TB, first time.Duration, try func(attempt int, window time.Duration) bool) {
	t.Helper()
	w := first
	for i := range Tries {
		if try(i, w) {
			return
		}
		if i < Tries-1 {
			t.Logf("the machine stalled for %s or more: trying again with a %s window", w, 2*w)
			w *= 2
		}
	}
	t.Fatalf("the machine stalled in all %d tries, the last for %s or more", Tries, w)
}

// Late reports whether window, less a few milliseconds, has passed since
// start: a check that something lasts for window, of a window that began
// after start, ran too late to count. The few milliseconds allow for the
// stores' clocks: the database and Redis stores count whole milliseconds
// on the server, so a window can end a millisecond early, and the
// server's clock can differ a little from the test's. A store that ends a
// window that little early isn't one the suites are meant to catch.
func Late(start time.Time, window time.Duration) bool {
	return time.Since(start) >= window-clockSlack
}

// clockSlack is how early, in the test's time, a store's window may end.
const clockSlack = 5 * time.Millisecond
