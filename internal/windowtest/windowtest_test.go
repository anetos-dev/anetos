// SPDX-License-Identifier: Apache-2.0

package windowtest

import (
	"fmt"
	"testing"
	"time"
)

// recorder is a testing.TB that keeps what Run logs and whether it
// failed, without stopping.
type recorder struct {
	testing.TB
	logs   []string
	failed string
}

func (r *recorder) Helper() {}

func (r *recorder) Logf(format string, args ...any) {
	r.logs = append(r.logs, fmt.Sprintf(format, args...))
}

func (r *recorder) Fatalf(format string, args ...any) { r.failed = fmt.Sprintf(format, args...) }

func TestRun(t *testing.T) {
	for _, tt := range []struct {
		name    string
		stalls  int // how many attempts report a stall
		windows []time.Duration
		failed  string
	}{
		{"first try", 0, []time.Duration{time.Second}, ""},
		{"after two stalls", 2, []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}, ""},
		{"stalled every time", Tries, []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second},
			"the machine stalled in all 4 tries, the last for 8s or more"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := &recorder{TB: t}
			var windows []time.Duration
			Run(r, time.Second, func(attempt int, w time.Duration) bool {
				if attempt != len(windows) {
					t.Errorf("attempt %d, want %d", attempt, len(windows))
				}
				windows = append(windows, w)
				return attempt >= tt.stalls
			})
			if fmt.Sprint(windows) != fmt.Sprint(tt.windows) {
				t.Errorf("windows = %v, want %v", windows, tt.windows)
			}
			if r.failed != tt.failed {
				t.Errorf("failed = %q, want %q", r.failed, tt.failed)
			}
			if want := min(tt.stalls, Tries-1); len(r.logs) != want {
				t.Errorf("logged %d times, want %d: %q", len(r.logs), want, r.logs)
			}
		})
	}
}

func TestLate(t *testing.T) {
	if Late(time.Now(), time.Hour) {
		t.Error("Late just after start")
	}
	if !Late(time.Now().Add(-time.Second), time.Second) {
		t.Error("not Late a window after start")
	}
	if !Late(time.Now().Add(-time.Second+clockSlack), time.Second) {
		t.Error("not Late within the clocks' slack of the window's end")
	}
	if Late(time.Now().Add(-time.Second+3*clockSlack), time.Second) {
		t.Error("Late well before the window's end")
	}
}
