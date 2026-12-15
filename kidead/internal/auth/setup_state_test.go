// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSetupStatePersistenceAndValidation(t *testing.T) {
	dir := t.TempDir()
	mgr, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := mgr.GetSetupState()
	if err != nil || got != nil {
		t.Fatalf("expected nil initial setup state, got %s err=%v", string(got), err)
	}

	if err := mgr.SaveSetupState(json.RawMessage(`[]`)); err == nil {
		t.Fatal("expected error saving JSON array")
	}
	if err := mgr.SaveSetupState(json.RawMessage(`{"broken":`)); err == nil {
		t.Fatal("expected error saving malformed JSON")
	}
	if err := mgr.SaveSetupState(json.RawMessage(`{"x":"` + strings.Repeat("a", 33*1024) + `"}`)); err == nil {
		t.Fatal("expected error exceeding 32 KiB limit")
	}

	payload := json.RawMessage(`{"currentStep":3,"shareFolderName":"Dokumen-Keluarga","shareCreated":true}`)
	if err := mgr.SaveSetupState(payload); err != nil {
		t.Fatalf("SaveSetupState failed: %v", err)
	}
	_ = mgr.Close()

	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()

	restored, err := reopened.GetSetupState()
	if err != nil {
		t.Fatalf("GetSetupState failed after reopen: %v", err)
	}
	if string(restored) != string(payload) {
		t.Fatalf("restored mismatch: got %s, want %s", string(restored), string(payload))
	}
}
