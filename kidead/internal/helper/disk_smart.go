// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"encoding/json"
	"fmt"
	"kidead/internal/helperproto"
	"strings"
)

type smartctlJSONOutput struct {
	Smartctl struct {
		ExitStatus int `json:"exit_status"`
		Messages   []struct {
			String   string `json:"string"`
			Severity string `json:"severity"`
		} `json:"messages"`
	} `json:"smartctl"`
	Device struct {
		Name     string `json:"name"`
		Type     string `json:"type"`
		Protocol string `json:"protocol"`
	} `json:"device"`
	ModelFamily string `json:"model_family"`
	ModelName   string `json:"model_name"`
	SCSIModel   string `json:"scsi_model_name"`
	Serial      string `json:"serial_number"`
	SmartStatus *struct {
		Passed *bool `json:"passed"`
	} `json:"smart_status"`
	Temperature *struct {
		Current *int `json:"current"`
	} `json:"temperature"`
	PowerOnTime *struct {
		Hours *int64 `json:"hours"`
	} `json:"power_on_time"`
	NVMeHealth *struct {
		Temperature    *int   `json:"temperature"`
		PercentageUsed *int   `json:"percentage_used"`
		PowerOnHours   *int64 `json:"power_on_hours"`
		MediaErrors    *int64 `json:"media_errors"`
	} `json:"nvme_smart_health_information_log"`
	ATAAttributes *struct {
		Table []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Raw  struct {
				Value  int64  `json:"value"`
				String string `json:"string"`
			} `json:"raw"`
		} `json:"table"`
	} `json:"ata_smart_attributes"`
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// ParseSmartctlJSON converts smartctl --json=c output into structured SMART health telemetry.
// Never synthesizes "healthy" when smart_status is absent or unsupported.
func ParseSmartctlJSON(device string, raw []byte) helperproto.DiskSMARTData {
	out := helperproto.DiskSMARTData{
		Device:    device,
		Available: true,
		Status:    "unsupported",
	}

	var parsed smartctlJSONOutput
	if err := json.Unmarshal(raw, &parsed); err != nil {
		out.Available = false
		out.Status = "unavailable"
		out.Detail = fmt.Sprintf("Output smartctl tidak dapat dibaca: %v", err)
		return out
	}

	out.Model = firstNonEmptyStr(parsed.ModelName, parsed.SCSIModel, parsed.ModelFamily)
	out.Serial = strings.TrimSpace(parsed.Serial)

	if parsed.Temperature != nil && parsed.Temperature.Current != nil {
		v := *parsed.Temperature.Current
		out.TemperatureC = &v
	} else if parsed.NVMeHealth != nil && parsed.NVMeHealth.Temperature != nil {
		v := *parsed.NVMeHealth.Temperature
		out.TemperatureC = &v
	}

	if parsed.PowerOnTime != nil && parsed.PowerOnTime.Hours != nil {
		v := *parsed.PowerOnTime.Hours
		out.PowerOnHours = &v
	} else if parsed.NVMeHealth != nil && parsed.NVMeHealth.PowerOnHours != nil {
		v := *parsed.NVMeHealth.PowerOnHours
		out.PowerOnHours = &v
	}

	var pendingSectors int64
	if parsed.ATAAttributes != nil {
		for _, attr := range parsed.ATAAttributes.Table {
			switch attr.ID {
			case 5: // Reallocated_Sector_Ct
				v := attr.Raw.Value
				out.ReallocatedSectors = &v
			case 9: // Power_On_Hours fallback
				if out.PowerOnHours == nil {
					v := attr.Raw.Value
					out.PowerOnHours = &v
				}
			case 194: // Temperature_Celsius fallback
				if out.TemperatureC == nil {
					tVal := int(attr.Raw.Value & 0xff)
					if tVal > 0 && tVal < 120 {
						out.TemperatureC = &tVal
					}
				}
			case 197, 198: // Current_Pending_Sector / Offline_Uncorrectable
				if attr.Raw.Value > 0 {
					pendingSectors += attr.Raw.Value
				}
			}
		}
	}

	if parsed.NVMeHealth != nil {
		if parsed.NVMeHealth.PercentageUsed != nil {
			v := *parsed.NVMeHealth.PercentageUsed
			out.WearLevelPct = &v
		}
		if parsed.NVMeHealth.MediaErrors != nil && out.ReallocatedSectors == nil {
			v := *parsed.NVMeHealth.MediaErrors
			out.ReallocatedSectors = &v
		}
	}

	var errMsgs []string
	for _, msg := range parsed.Smartctl.Messages {
		if strings.TrimSpace(msg.String) != "" {
			errMsgs = append(errMsgs, strings.TrimSpace(msg.String))
		}
	}

	if parsed.SmartStatus != nil && parsed.SmartStatus.Passed != nil {
		passed := *parsed.SmartStatus.Passed
		out.Healthy = &passed
		if !passed {
			out.Status = "failing"
			out.Detail = "S.M.A.R.T melaporkan disk hampir gagal — segera cadangkan data."
			return out
		}
		if (out.ReallocatedSectors != nil && *out.ReallocatedSectors > 0) ||
			pendingSectors > 0 ||
			(out.WearLevelPct != nil && *out.WearLevelPct >= 90) {
			out.Status = "warning"
			out.Detail = "S.M.A.R.T lulus, namun terdeteksi sektor buruk/pending atau keausan tinggi."
			return out
		}
		out.Status = "healthy"
		out.Detail = "S.M.A.R.T melaporkan kondisi disk sehat."
		return out
	}

	if len(errMsgs) > 0 {
		out.Detail = strings.Join(errMsgs, "; ")
		// Virtual disks / bridges without SMART access report exit status bit 0/1
		if parsed.Smartctl.ExitStatus&0x03 != 0 && out.Model == "" {
			out.Available = false
			out.Status = "unavailable"
		}
		return out
	}
	out.Detail = "Perangkat tidak mengekspos status S.M.A.R.T."
	return out
}
