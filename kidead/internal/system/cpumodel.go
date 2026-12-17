// SPDX-License-Identifier: Apache-2.0

package system

import (
	"fmt"
	"strconv"
	"strings"
)

var armCPUParts = map[string]string{
	"0xd03": "Cortex-A53",
	"0xd05": "Cortex-A55",
	"0xd07": "Cortex-A57",
	"0xd08": "Cortex-A72",
	"0xd09": "Cortex-A73",
	"0xd0a": "Cortex-A75",
	"0xd0b": "Cortex-A76",
	"0xd0c": "Neoverse N1",
	"0xd0d": "Cortex-A77",
	"0xd40": "Neoverse V1",
	"0xd41": "Cortex-A78",
	"0xd44": "Cortex-X1",
	"0xd46": "Cortex-A510",
	"0xd47": "Cortex-A710",
	"0xd48": "Cortex-X2",
	"0xd49": "Neoverse N2",
	"0xd4d": "Cortex-A715",
	"0xd4e": "Cortex-X3",
	"0xd4f": "Neoverse V2",
}

func normalizeHexID(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	if v, err := strconv.ParseUint(s, 0, 64); err == nil {
		return fmt.Sprintf("0x%x", v)
	}
	return s
}

func parseLinuxCPUModel(cpuinfo, deviceTreeModel, goarch string) string {
	var (
		modelName   string
		rpiModel    string
		hardware    string
		implementer string
		part        string
	)

	for _, line := range strings.Split(cpuinfo, "\n") {
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if val == "" {
			continue
		}
		switch key {
		case "model name":
			if modelName == "" {
				modelName = val
			}
		case "Model":
			if rpiModel == "" {
				rpiModel = val
			}
		case "Hardware":
			if hardware == "" {
				hardware = val
			}
		case "CPU implementer":
			if implementer == "" {
				implementer = normalizeHexID(val)
			}
		case "CPU part":
			if part == "" {
				part = normalizeHexID(val)
			}
		}
	}

	if modelName != "" {
		return modelName
	}
	if rpiModel != "" {
		return rpiModel
	}
	cleanDT := strings.TrimSpace(strings.ReplaceAll(deviceTreeModel, "\x00", ""))
	if cleanDT != "" {
		return cleanDT
	}
	if hardware != "" {
		return hardware
	}

	switch implementer {
	case "0x41":
		if core, ok := armCPUParts[part]; ok {
			return fmt.Sprintf("ARM %s (arm64)", core)
		}
		return "ARM64 Processor"
	case "0x61":
		return "Apple Silicon (arm64)"
	case "0xc0":
		return "Ampere ARM64 Processor"
	case "0x51":
		return "Qualcomm ARM64 Processor"
	case "0x4e":
		return "NVIDIA ARM64 Processor"
	}

	arch := strings.TrimSpace(goarch)
	if arch != "" {
		return fmt.Sprintf("Linux Server Processor (%s)", arch)
	}
	return "Linux Server Processor"
}
