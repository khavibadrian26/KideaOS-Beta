// SPDX-License-Identifier: Apache-2.0

package buildinfo

import (
	"strings"
	"testing"
)

func TestFullVersionDefaults(t *testing.T) {
	if Version == "" || Commit == "" {
		t.Fatal("buildinfo defaults must not be empty")
	}
	v := FullVersion()
	if !strings.HasPrefix(v, Version+"+") {
		t.Fatalf("unexpected FullVersion format: %q", v)
	}
}
