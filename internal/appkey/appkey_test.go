// SPDX-License-Identifier: Apache-2.0

package appkey

import (
	"encoding/base64"
	"strings"
	"testing"
)

// A key parses from "base64:…"; key:generate --show's whole line, pasted
// as the value, is named in the error.
func TestParse(t *testing.T) {
	raw := make([]byte, Size)
	for i := range raw {
		raw[i] = byte(i)
	}
	key := Prefix + base64.StdEncoding.EncodeToString(raw)
	if b, err := Parse(" " + key + "\n"); err != nil || len(b) != Size {
		t.Fatalf("Parse(%q) = %d bytes, %v", key, len(b), err)
	}
	if _, err := Parse("APP_KEY=" + key); err == nil || !strings.Contains(err.Error(), `holds "APP_KEY="`) {
		t.Errorf("the whole line: %v", err)
	}
	if _, err := Parse(`APP_KEY="` + key + `"`); err == nil || !strings.Contains(err.Error(), `holds "APP_KEY="`) {
		t.Errorf("the whole line, quoted: %v", err)
	}
	if _, err := Parse("nope"); err == nil || !strings.Contains(err.Error(), `must start with "base64:"`) {
		t.Errorf("no prefix: %v", err)
	}
}
