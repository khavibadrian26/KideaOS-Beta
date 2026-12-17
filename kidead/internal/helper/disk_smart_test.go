// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"testing"
)

func TestParseSmartctlJSON_ATAHealthyAndWarningAndNVMeAndUnsupported(t *testing.T) {
	// Healthy ATA disk
	ataHealthy := []byte(`{
		"smartctl": {"exit_status": 0},
		"model_name": "ST4000VN006-3CW104",
		"serial_number": "ZW60TEST",
		"smart_status": {"passed": true},
		"temperature": {"current": 36},
		"power_on_time": {"hours": 1420},
		"ata_smart_attributes": {
			"table": [
				{"id": 5, "name": "Reallocated_Sector_Ct", "raw": {"value": 0}},
				{"id": 197, "name": "Current_Pending_Sector", "raw": {"value": 0}}
			]
		}
	}`)
	got := ParseSmartctlJSON("sda", ataHealthy)
	if !got.Available || got.Healthy == nil || !*got.Healthy || got.Status != "healthy" {
		t.Fatalf("expected healthy ATA result, got %+v", got)
	}
	if got.TemperatureC == nil || *got.TemperatureC != 36 || got.PowerOnHours == nil || *got.PowerOnHours != 1420 {
		t.Fatalf("unexpected ATA metrics: %+v", got)
	}

	// Reallocated sectors -> warning
	ataWarn := []byte(`{
		"smartctl": {"exit_status": 0},
		"model_name": "WDC WD40EFPX",
		"smart_status": {"passed": true},
		"ata_smart_attributes": {"table": [{"id": 5, "name": "Reallocated_Sector_Ct", "raw": {"value": 4}}]}
	}`)
	warn := ParseSmartctlJSON("sdb", ataWarn)
	if warn.Status != "warning" || warn.ReallocatedSectors == nil || *warn.ReallocatedSectors != 4 {
		t.Fatalf("expected warning status for reallocated sectors, got %+v", warn)
	}

	// Failing NVMe
	nvmeFail := []byte(`{
		"smartctl": {"exit_status": 8},
		"model_name": "Samsung SSD 980 PRO 1TB",
		"smart_status": {"passed": false},
		"nvme_smart_health_information_log": {
			"temperature": 49,
			"percentage_used": 95,
			"power_on_hours": 12000,
			"media_errors": 3
		}
	}`)
	nv := ParseSmartctlJSON("nvme0n1", nvmeFail)
	if nv.Healthy == nil || *nv.Healthy || nv.Status != "failing" || nv.WearLevelPct == nil || *nv.WearLevelPct != 95 {
		t.Fatalf("expected failing NVMe result, got %+v", nv)
	}

	// Unsupported virtual disk (never fake healthy!)
	virtUnsupported := []byte(`{
		"smartctl": {"exit_status": 4, "messages": [{"string": "Unable to detect device type"}]},
		"model_name": "Virtual_Disk"
	}`)
	virt := ParseSmartctlJSON("vda", virtUnsupported)
	if virt.Healthy != nil || virt.Status != "unsupported" {
		t.Fatalf("must not synthesize healthy on unsupported disk, got %+v", virt)
	}
}
