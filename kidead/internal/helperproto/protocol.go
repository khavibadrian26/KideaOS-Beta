// SPDX-License-Identifier: Apache-2.0

package helperproto

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	DefaultSocketPath = "/run/kidea/helper.sock"
	MaxRequestBytes   = 4096
	MaxResponseBytes  = 65536

	ActionHelperPing           = "helper.ping"
	ActionSystemInfoPrivileged = "system.info.privileged"
	ActionPowerReboot          = "power.reboot"
	ActionPowerShutdown        = "power.shutdown"
	ActionServiceRestart       = "service.restart"

	UnitKidead = "kidead"
	UnitSmbd   = "smbd"
)

// Request is the single-message wire envelope sent by kidead to kidea-helper.
type Request struct {
	Action string          `json:"action"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Response is the single-message wire envelope returned by kidea-helper.
type Response struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data,omitempty"`
	Error string          `json:"error,omitempty"`
}

// EmptyParams explicitly rejects unknown fields when an action accepts no parameters.
type EmptyParams struct{}

// ServiceRestartParams holds parameters for service.restart.
type ServiceRestartParams struct {
	Unit string `json:"unit"`
}

// PingData is returned by helper.ping.
type PingData struct {
	Version    string `json:"version"`
	Commit     string `json:"commit"`
	ServerTime string `json:"serverTime"`
}

// PrivilegedInfoData is returned by system.info.privileged.
type PrivilegedInfoData struct {
	Version       string `json:"version"`
	Commit        string `json:"commit"`
	UptimeSeconds uint64 `json:"uptimeSeconds"`
	RunningAsRoot bool   `json:"runningAsRoot"`
	EffectiveUID  int    `json:"effectiveUid"`
}

// PowerResult is returned by power.reboot and power.shutdown.
type PowerResult struct {
	Action       string `json:"action"`
	Scheduled    bool   `json:"scheduled"`
	DelaySeconds int    `json:"delaySeconds"`
}

// ServiceRestartResult is returned by service.restart.
type ServiceRestartResult struct {
	Unit      string `json:"unit"`
	Restarted bool   `json:"restarted"`
	Scheduled bool   `json:"scheduled"`
}

// ValidatedRequest is the sanitized output of DecodeAndValidateRequest.
type ValidatedRequest struct {
	Action string
	Unit   string
}

// ValidateServiceUnit checks exact unit identity against the fixed allowlist.
func ValidateServiceUnit(unit string) error {
	if unit == UnitKidead || unit == UnitSmbd {
		return nil
	}
	return fmt.Errorf("unit layanan tidak diizinkan: hanya '%s' atau '%s' yang didukung", UnitKidead, UnitSmbd)
}

func decodeStrictJSON(raw []byte, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("objek JSON tidak valid")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("data tambahan tidak diizinkan setelah JSON")
	}
	return nil
}

// DecodeAndValidateRequest reads a size-bounded JSON request, rejects unknown fields,
// and validates both action name and action-specific parameter schema.
func DecodeAndValidateRequest(r io.Reader) (ValidatedRequest, error) {
	raw, err := io.ReadAll(io.LimitReader(r, MaxRequestBytes+1))
	if err != nil {
		return ValidatedRequest{}, fmt.Errorf("gagal membaca request: %w", err)
	}
	if len(raw) > MaxRequestBytes {
		return ValidatedRequest{}, fmt.Errorf("ukuran request melebihi batas %d byte", MaxRequestBytes)
	}

	var req Request
	if err := decodeStrictJSON(raw, &req); err != nil {
		return ValidatedRequest{}, fmt.Errorf("request tidak valid: %w", err)
	}

	switch req.Action {
	case ActionHelperPing, ActionSystemInfoPrivileged, ActionPowerReboot, ActionPowerShutdown:
		p := bytes.TrimSpace(req.Params)
		if len(p) > 0 && !bytes.Equal(p, []byte("null")) {
			var empty EmptyParams
			if err := decodeStrictJSON(p, &empty); err != nil {
				return ValidatedRequest{}, fmt.Errorf("parameter tidak valid untuk aksi %s: %w", req.Action, err)
			}
		}
		return ValidatedRequest{Action: req.Action}, nil

	case ActionServiceRestart:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter 'unit' wajib diisi untuk service.restart")
		}
		var sp ServiceRestartParams
		if err := decodeStrictJSON(p, &sp); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter service.restart tidak valid: %w", err)
		}
		if err := ValidateServiceUnit(sp.Unit); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, Unit: sp.Unit}, nil

	default:
		return ValidatedRequest{}, fmt.Errorf("aksi tidak dikenal: %q", req.Action)
	}
}

// SummarizeParams returns a safe non-sensitive parameter summary for audit logging.
func SummarizeParams(v ValidatedRequest) string {
	if v.Action == ActionServiceRestart && v.Unit != "" {
		return "unit=" + v.Unit
	}
	return "-"
}

// EncodeResponse marshals Response cleanly with optional structured Data.
func EncodeResponse(ok bool, data any, errMsg string) ([]byte, error) {
	var rawData json.RawMessage
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		rawData = b
	}
	resp := Response{
		OK:    ok,
		Data:  rawData,
		Error: errMsg,
	}
	out, err := json.Marshal(resp)
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
