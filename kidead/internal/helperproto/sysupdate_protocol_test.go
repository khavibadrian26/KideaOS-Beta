// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"strings"
	"testing"
)

func TestDecodeSystemUpdateRequests(t *testing.T) {
	sha := strings.Repeat("a", 64)

	// Valid status & rollback
	for _, action := range []string{ActionSystemUpdateStatus, ActionSystemUpdateRollback} {
		req, err := DecodeAndValidateRequest(strings.NewReader(`{"action":"` + action + `"}`))
		if err != nil {
			t.Fatalf("%s failed: %v", action, err)
		}
		if req.Action != action {
			t.Fatalf("got action %q, want %q", req.Action, action)
		}
	}

	// Valid apply
	validApply := `{"action":"system.update.apply","params":{"archiveName":"kidea-os-linux-amd64-1234567890ab.tar.gz","expectedSha256":"` + sha + `","targetVersion":"1.0.0"}}`
	req, err := DecodeAndValidateRequest(strings.NewReader(validApply))
	if err != nil {
		t.Fatalf("valid apply failed: %v", err)
	}
	if req.SystemUpdateApply == nil || req.SystemUpdateApply.TargetVersion != "1.0.0" {
		t.Fatalf("unexpected apply params: %+v", req.SystemUpdateApply)
	}
	if s := SummarizeParams(req); !strings.Contains(s, "version=1.0.0") {
		t.Fatalf("unexpected summary: %q", s)
	}

	// Reject traversal, bad extension, bad SHA, bad version, unknown fields
	badPayloads := []string{
		`{"action":"system.update.apply","params":{"archiveName":"../evil.tar.gz","expectedSha256":"` + sha + `","targetVersion":"1.0.0"}}`,
		`{"action":"system.update.apply","params":{"archiveName":"sub/pkg.tar.gz","expectedSha256":"` + sha + `","targetVersion":"1.0.0"}}`,
		`{"action":"system.update.apply","params":{"archiveName":"pkg.zip","expectedSha256":"` + sha + `","targetVersion":"1.0.0"}}`,
		`{"action":"system.update.apply","params":{"archiveName":"pkg.tar.gz","expectedSha256":"NOTHEX","targetVersion":"1.0.0"}}`,
		`{"action":"system.update.apply","params":{"archiveName":"pkg.tar.gz","expectedSha256":"` + sha + `","targetVersion":"v1.0.0;rm"}}`,
		`{"action":"system.update.apply","params":{"archiveName":"pkg.tar.gz","expectedSha256":"` + sha + `","targetVersion":"1.0.0","extra":1}}`,
	}
	for _, raw := range badPayloads {
		if _, err := DecodeAndValidateRequest(strings.NewReader(raw)); err == nil {
			t.Fatalf("expected rejection for payload: %s", raw)
		}
	}
}
