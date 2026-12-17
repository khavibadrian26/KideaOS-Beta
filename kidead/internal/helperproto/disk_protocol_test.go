// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"strings"
	"testing"
)

func TestDecodeDiskActionsValidation(t *testing.T) {
	validCases := []struct {
		payload     string
		wantAction  string
		wantSummary string
	}{
		{
			payload:     `{"action":"disk.smart","params":{"device":"sda"}}`,
			wantAction:  ActionDiskSMART,
			wantSummary: "device=sda",
		},
		{
			payload:     `{"action":"disk.smart","params":{"device":"nvme0n1"}}`,
			wantAction:  ActionDiskSMART,
			wantSummary: "device=nvme0n1",
		},
		{
			payload:     `{"action":"disk.usb.mount","params":{"device":"sdb1","label":"usb_backup-01"}}`,
			wantAction:  ActionUSBMount,
			wantSummary: "device=sdb1 label=usb_backup-01",
		},
		{
			payload:     `{"action":"disk.usb.unmount","params":{"mountPoint":"/mnt/kidea-usb/usb-backup"}}`,
			wantAction:  ActionUSBUnmount,
			wantSummary: "mountPoint=/mnt/kidea-usb/usb-backup",
		},
	}

	for _, tc := range validCases {
		got, err := DecodeAndValidateRequest(strings.NewReader(tc.payload))
		if err != nil {
			t.Fatalf("unexpected error for %s: %v", tc.payload, err)
		}
		if got.Action != tc.wantAction || SummarizeParams(got) != tc.wantSummary {
			t.Fatalf("got action=%s summary=%s, want %s / %s", got.Action, SummarizeParams(got), tc.wantAction, tc.wantSummary)
		}
	}

	invalidPayloads := []string{
		`{"action":"disk.smart"}`,
		`{"action":"disk.smart","params":{"device":"/dev/sda"}}`,
		`{"action":"disk.smart","params":{"device":"sda;reboot"}}`,
		`{"action":"disk.smart","params":{"device":"../sda"}}`,
		`{"action":"disk.smart","params":{"device":"SDA"}}`,
		`{"action":"disk.smart","params":{"device":"-a"}}`,
		`{"action":"disk.smart","params":{"device":"sda","extra":1}}`,
		`{"action":"disk.usb.mount","params":{"device":"sdb1","label":"../etc"}}`,
		`{"action":"disk.usb.mount","params":{"device":"sdb1","label":"bad label"}}`,
		`{"action":"disk.usb.unmount","params":{"mountPoint":"/mnt/kidea-usb"}}`,
		`{"action":"disk.usb.unmount","params":{"mountPoint":"/mnt/kidea-usb/../etc"}}`,
		`{"action":"disk.usb.unmount","params":{"mountPoint":"/mnt/kidea-usb/a/b"}}`,
		`{"action":"disk.usb.unmount","params":{"mountPoint":"/boot"}}`,
	}

	for _, payload := range invalidPayloads {
		if _, err := DecodeAndValidateRequest(strings.NewReader(payload)); err == nil {
			t.Fatalf("expected invalid payload to be rejected: %s", payload)
		}
	}
}
