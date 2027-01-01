// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"kidead/internal/helperproto"
	"strings"
	"testing"
)

func TestRenderNFSExportsAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	rendered, applied, err := RenderNFSExports(dir, []helperproto.NFSExportSpec{
		{
			ID:             "share-media",
			Name:           "Media",
			Path:           "/Media",
			Access:         "Read/Write",
			AllowedClients: []string{"192.168.1.0/24", "10.0.0.5"},
			Enabled:        true,
		},
		{
			ID:             "share-archive",
			Name:           "Archive",
			Path:           "/Archive",
			Access:         "Read-Only",
			AllowedClients: []string{"10.0.0.0/8"},
			Enabled:        true,
		},
	})
	if err != nil {
		t.Fatalf("RenderNFSExports failed: %v", err)
	}
	if len(applied) != 2 {
		t.Fatalf("expected 2 applied exports, got %v", applied)
	}
	if !strings.Contains(rendered, "192.168.1.0/24(rw,sync,no_subtree_check,root_squash)") ||
		!strings.Contains(rendered, "10.0.0.0/8(ro,sync,no_subtree_check,root_squash)") {
		t.Fatalf("unexpected rendered exports:\n%s", rendered)
	}

	// Verify handler roundtrip with DryRunExecutor
	resp, _ := runHandlerRoundTrip(t, &DryRunExecutor{}, true, `{"action":"nfs.status"}`)
	if !resp.OK {
		t.Fatalf("nfs.status dry-run failed: %+v", resp)
	}
	resp, _ = runHandlerRoundTrip(t, &DryRunExecutor{}, true, `{"action":"storage.pool.create","params":{"name":"pool1","raidLevel":"raid1","filesystem":"ext4","devices":["/dev/sdb","/dev/sdc"],"confirmDestroy":true}}`)
	if !resp.OK {
		t.Fatalf("storage.pool.create dry-run failed: %+v", resp)
	}
}
