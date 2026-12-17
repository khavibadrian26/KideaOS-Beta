// SPDX-License-Identifier: Apache-2.0

package system

import "testing"

func TestParseLinuxCPUModel(t *testing.T) {
	tests := []struct {
		name     string
		cpuinfo  string
		dtModel  string
		goarch   string
		expected string
	}{
		{
			name: "x86_64 model name",
			cpuinfo: `processor	: 0
vendor_id	: AuthenticAMD
model name	: AMD Ryzen 7 5800U with Radeon Graphics
`,
			goarch:   "amd64",
			expected: "AMD Ryzen 7 5800U with Radeon Graphics",
		},
		{
			name: "Raspberry Pi 5 Model line",
			cpuinfo: `processor	: 0
BogoMIPS	: 108.00
CPU implementer	: 0x41
CPU part	: 0xd0b
Hardware	: BCM2712
Model		: Raspberry Pi 5 Model B Rev 1.0
`,
			dtModel:  "Raspberry Pi 5 Model B Rev 1.0\x00",
			goarch:   "arm64",
			expected: "Raspberry Pi 5 Model B Rev 1.0",
		},
		{
			name: "Armbian Orange Pi device tree model",
			cpuinfo: `processor	: 0
BogoMIPS	: 48.00
CPU implementer	: 0x41
CPU part	: 0xd05
`,
			dtModel:  "  Orange Pi 5 Plus (RK3588)\x00\x00",
			goarch:   "arm64",
			expected: "Orange Pi 5 Plus (RK3588)",
		},
		{
			name: "Cloud ARM64 Neoverse N1",
			cpuinfo: `processor	: 0
CPU implementer	: 0x41
CPU architecture: 8
CPU part	: 0xd0c
`,
			goarch:   "arm64",
			expected: "ARM Neoverse N1 (arm64)",
		},
		{
			name: "ARM64 Cortex-A76 fallback without device-tree",
			cpuinfo: `processor	: 0
CPU implementer	: 0x41
CPU part	: 0x0d0b
`,
			goarch:   "arm64",
			expected: "ARM Cortex-A76 (arm64)",
		},
		{
			name: "ARM64 unknown part",
			cpuinfo: `processor	: 0
CPU implementer	: 0x41
CPU part	: 0xd99
`,
			goarch:   "arm64",
			expected: "ARM64 Processor",
		},
		{
			name: "Apple Silicon VM",
			cpuinfo: `processor	: 0
CPU implementer	: 0x61
CPU part	: 0x022
`,
			goarch:   "arm64",
			expected: "Apple Silicon (arm64)",
		},
		{
			name: "Hardware fallback",
			cpuinfo: `processor	: 0
Hardware	: Rockchip RK3568 SoC
`,
			goarch:   "arm64",
			expected: "Rockchip RK3568 SoC",
		},
		{
			name:     "Empty with goarch",
			cpuinfo:  "",
			dtModel:  "\x00\x00",
			goarch:   "arm64",
			expected: "Linux Server Processor (arm64)",
		},
		{
			name:     "Empty without goarch",
			cpuinfo:  "",
			dtModel:  "",
			goarch:   "",
			expected: "Linux Server Processor",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseLinuxCPUModel(tc.cpuinfo, tc.dtModel, tc.goarch)
			if got != tc.expected {
				t.Fatalf("parseLinuxCPUModel() = %q, want %q", got, tc.expected)
			}
		})
	}
}
