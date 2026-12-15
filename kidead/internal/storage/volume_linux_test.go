// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestBindMountByID(t *testing.T) {
	v := Volume{DeviceID: "8:2"}
	readMount(strings.NewReader(`34 24 8:2 / / rw - ext4 /dev/sda2 rw
45 34 8:2 /data /srv/File\040Saya rw shared:3 - ext4 /dev/sda2 rw
`), "45", &v)
	if v.MountPoint != "/srv/File Saya" || v.Device != "/dev/sda2" || v.Filesystem != "ext4" {
		t.Fatal(v)
	}
}

func TestInterruptedAnonymousUpload(t *testing.T) {
	if dest := os.Getenv("KIDEA_TEST_STAGE_DIR"); dest != "" {
		dir, err := os.OpenRoot(dest)
		if err != nil {
			t.Fatal(err)
		}
		folder, err := dir.Open(".")
		if err != nil {
			t.Fatal(err)
		}
		f, name, err := createUpload(dir, folder)
		if err != nil {
			t.Fatal(err)
		}
		if name != "" {
			os.Exit(43)
		}
		if _, err := f.WriteString("incomplete"); err != nil {
			t.Fatal(err)
		}
		os.Exit(42) // Tanpa defer atau pembersihan eksplisit.
	}
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestInterruptedAnonymousUpload$")
	cmd.Env = append(os.Environ(), "KIDEA_TEST_STAGE_DIR="+dir)
	output, err := cmd.CombinedOutput()
	if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 43 {
		t.Skip("O_TMPFILE tidak didukung")
	}
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 42 {
		t.Fatalf("child: %s %v", output, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("partial file visible: %v, %v", files, err)
	}
}
