// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"fmt"
	"strings"
	"testing"
)

func TestDecodeSMBSyncAndValidation(t *testing.T) {
	validJSON := `{"action":"smb.sync","params":{"shares":[{"id":"share-1","name":"Keluarga","path":"/Keluarga","access":"Read/Write","enabled":true,"allowedUsers":["admin"],"comment":"Folder bersama"}]}}`
	req, err := DecodeAndValidateRequest(strings.NewReader(validJSON))
	if err != nil {
		t.Fatalf("expected valid smb.sync, got %v", err)
	}
	if req.Action != ActionSMBSync || req.SMBSync == nil || len(req.SMBSync.Shares) != 1 {
		t.Fatalf("unexpected decoded smb.sync: %+v", req)
	}
	if sum := SummarizeParams(req); sum != "shares=1" {
		t.Fatalf("expected shares=1, got %q", sum)
	}

	emptySync := `{"action":"smb.sync","params":{"shares":[]}}`
	if _, err := DecodeAndValidateRequest(strings.NewReader(emptySync)); err != nil {
		t.Fatalf("expected empty shares list to be valid, got %v", err)
	}

	statusReq, err := DecodeAndValidateRequest(strings.NewReader(`{"action":"smb.status"}`))
	if err != nil || statusReq.Action != ActionSMBStatus {
		t.Fatalf("expected valid smb.status, got req=%+v err=%v", statusReq, err)
	}
}

func TestDecodeSMBUserSetNeverExposesPasswordInSummary(t *testing.T) {
	secret := "KideaSamba#2026"
	raw := fmt.Sprintf(`{"action":"smb.user.set","params":{"username":"admin","password":%q}}`, secret)
	req, err := DecodeAndValidateRequest(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("expected valid smb.user.set, got %v", err)
	}
	sum := SummarizeParams(req)
	if sum != "username=admin" || strings.Contains(sum, secret) {
		t.Fatalf("unsafe summary: %q", sum)
	}

	rmReq, err := DecodeAndValidateRequest(strings.NewReader(`{"action":"smb.user.remove","params":{"username":"budi"}}`))
	if err != nil {
		t.Fatalf("expected valid smb.user.remove, got %v", err)
	}
	if got := SummarizeParams(rmReq); got != "username=budi" {
		t.Fatalf("unexpected remove summary: %q", got)
	}
}

func TestRejectInvalidSMBRequests(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{
			name: "smb.status unknown param",
			raw:  `{"action":"smb.status","params":{"extra":true}}`,
		},
		{
			name: "share unknown field",
			raw:  `{"action":"smb.sync","params":{"shares":[{"id":"s1","name":"Docs","path":"/Docs","access":"Read/Write","enabled":true,"allowedUsers":["admin"],"rogue":"x"}]}}`,
		},
		{
			name: "path traversal",
			raw:  `{"action":"smb.sync","params":{"shares":[{"id":"s1","name":"Docs","path":"/../etc","access":"Read/Write","enabled":true,"allowedUsers":["admin"]}]}}`,
		},
		{
			name: "root nas path rejected",
			raw:  `{"action":"smb.sync","params":{"shares":[{"id":"s1","name":"Root","path":"/","access":"Read/Write","enabled":true,"allowedUsers":["admin"]}]}}`,
		},
		{
			name: "ini header injection in share name",
			raw:  `{"action":"smb.sync","params":{"shares":[{"id":"s1","name":"bad]\npath=/etc","path":"/Docs","access":"Read/Write","enabled":true,"allowedUsers":["admin"]}]}}`,
		},
		{
			name: "reserved share name global",
			raw:  `{"action":"smb.sync","params":{"shares":[{"id":"s1","name":"global","path":"/Docs","access":"Read/Write","enabled":true,"allowedUsers":["admin"]}]}}`,
		},
		{
			name: "reserved share name ipc$",
			raw:  `{"action":"smb.sync","params":{"shares":[{"id":"s1","name":"IPC$","path":"/Docs","access":"Read/Write","enabled":true,"allowedUsers":["admin"]}]}}`,
		},
		{
			name: "duplicate share names case-insensitive",
			raw:  `{"action":"smb.sync","params":{"shares":[{"id":"s1","name":"Media","path":"/Media","access":"Read/Write","enabled":true,"allowedUsers":["admin"]},{"id":"s2","name":"media","path":"/Media2","access":"Read-Only","enabled":true,"allowedUsers":["admin"]}]}}`,
		},
		{
			name: "enabled share without allowedUsers",
			raw:  `{"action":"smb.sync","params":{"shares":[{"id":"s1","name":"Media","path":"/Media","access":"Read/Write","enabled":true,"allowedUsers":[]}]}}`,
		},
		{
			name: "reserved username root",
			raw:  `{"action":"smb.user.set","params":{"username":"root","password":"Password123"}}`,
		},
		{
			name: "reserved prefix kidea-smb",
			raw:  `{"action":"smb.user.remove","params":{"username":"kidea-smb-admin"}}`,
		},
		{
			name: "username exceeds 22 chars",
			raw:  `{"action":"smb.user.remove","params":{"username":"abcdefghijklmnopqrstuvw"}}`,
		},
		{
			name: "short password",
			raw:  `{"action":"smb.user.set","params":{"username":"admin","password":"1234567"}}`,
		},
		{
			name: "newline in password",
			raw:  `{"action":"smb.user.set","params":{"username":"admin","password":"Password\nExtra"}}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := DecodeAndValidateRequest(strings.NewReader(tc.raw)); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
