// SPDX-License-Identifier: Apache-2.0

package system

import "testing"

func TestDetectHostCapabilities(t *testing.T) {
	tests := []struct {
		name     string
		env      HostProbeEnv
		wantMode HostMode
		wantVirt string
		smart    bool
		raid     bool
		usb      bool
		smb445   bool
		power    bool
	}{
		{
			name: "bare metal iso appliance",
			env: HostProbeEnv{
				GOOS:            "linux",
				KernelRelease:   "6.12.0-amd64",
				ProductName:     "N100 Mini PC",
				SysVendor:       "Generic",
				KideaRelease:    "KIDEA OS 0.5.0\nProfil ISO apps",
				HasKideaConsole: true,
				HasDocker:       true,
			},
			wantMode: HostModeBareMetal,
			smart:    true,
			raid:     false,
			usb:      true,
			smb445:   true,
			power:    true,
		},
		{
			name: "linux package physical host",
			env: HostProbeEnv{
				GOOS:          "linux",
				KernelRelease: "6.12.0-rpi",
				ProductName:   "Raspberry Pi 5 Model B",
				HasDocker:     true,
			},
			wantMode: HostModeLinuxPackage,
			smart:    true,
			raid:     false,
			usb:      true,
			smb445:   true,
			power:    true,
		},
		{
			name: "hyper-v vm",
			env: HostProbeEnv{
				GOOS:        "linux",
				ProductName: "Virtual Machine",
				SysVendor:   "Microsoft Corporation",
				HasDocker:   true,
			},
			wantMode: HostModeVMDesktop,
			wantVirt: "hyperv",
			smb445:   true,
			power:    true,
		},
		{
			name: "apple virtualization vm",
			env: HostProbeEnv{
				GOOS:        "linux",
				ProductName: "Apple Virtualization Generic Platform",
				HasDocker:   true,
			},
			wantMode: HostModeVMDesktop,
			wantVirt: "vz",
			smb445:   true,
			power:    true,
		},
		{
			name: "qemu kvm vm",
			env: HostProbeEnv{
				GOOS:        "linux",
				ProductName: "Standard PC (Q35 + ICH9)",
				SysVendor:   "QEMU",
			},
			wantMode: HostModeVMDesktop,
			wantVirt: "qemu",
			smb445:   true,
			power:    true,
		},
		{
			name: "wsl2 light mode",
			env: HostProbeEnv{
				GOOS:          "linux",
				KernelRelease: "6.6.87.2-microsoft-standard-WSL2",
				HasWSLInterop: true,
			},
			wantMode: HostModeVMDesktop,
			wantVirt: "wsl2",
			smb445:   false,
			power:    false,
		},
		{
			name: "non-linux dev preview",
			env: HostProbeEnv{
				GOOS: "windows",
			},
			wantMode: HostModeVMDesktop,
			wantVirt: "non-linux",
			smb445:   false,
			power:    false,
		},
		{
			name: "env override to vm-desktop",
			env: HostProbeEnv{
				GOOS:        "linux",
				EnvOverride: "vm-desktop",
				ProductName: "Bare Metal Box",
				HasDocker:   true,
			},
			wantMode: HostModeVMDesktop,
			smb445:   true,
			power:    true,
		},
		{
			name: "env override to bare-metal",
			env: HostProbeEnv{
				GOOS:        "linux",
				EnvOverride: "bare-metal",
				ProductName: "Standard PC",
				SysVendor:   "QEMU",
			},
			wantMode: HostModeBareMetal,
			wantVirt: "qemu",
			smart:    true,
			raid:     false,
			usb:      true,
			smb445:   true,
			power:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectHostCapabilities(tc.env)
			if got.HostMode != tc.wantMode ||
				got.Virtualization != tc.wantVirt ||
				got.SMART != tc.smart ||
				got.RAID != tc.raid ||
				got.USBPassthrough != tc.usb ||
				got.SMBPort445 != tc.smb445 ||
				got.PowerControl != tc.power ||
				got.DockerApps != tc.env.HasDocker {
				t.Fatalf("unexpected capabilities: got=%+v want mode=%s virt=%s smart=%v raid=%v usb=%v smb=%v power=%v docker=%v",
					got, tc.wantMode, tc.wantVirt, tc.smart, tc.raid, tc.usb, tc.smb445, tc.power, tc.env.HasDocker)
			}
			if got.HostMode == HostModeVMDesktop && (got.SMART || got.RAID || got.USBPassthrough) {
				t.Fatalf("VM mode must disable physical disk capabilities: %+v", got)
			}
		})
	}
}
