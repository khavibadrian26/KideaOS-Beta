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
	MaxRequestBytes   = 16384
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
	Action        string
	Unit          string
	SMBSync       *SMBSyncParams
	SMBUserSet    *SMBUserSetParams
	SMBUserRemove *SMBUserRemoveParams
	DiskSMART     *DiskSMARTParams
	USBMount      *USBMountParams
	USBUnmount     *USBUnmountParams
	TailscaleUp       *TailscaleUpParams
	AppComposeExec    *AppComposeExecParams
	SystemUpdateApply *SystemUpdateApplyParams
	NFSSync           *NFSSyncParams
	PoolCreate        *PoolCreateParams
	PoolReplaceDisk   *PoolReplaceDiskParams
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
	case ActionHelperPing, ActionSystemInfoPrivileged, ActionPowerReboot, ActionPowerShutdown, ActionSMBStatus, ActionNFSStatus, ActionTailscaleStatus, ActionTailscaleDown, ActionAppDockerStatus, ActionSystemUpdateStatus, ActionSystemUpdateRollback:
		p := bytes.TrimSpace(req.Params)
		if len(p) > 0 && !bytes.Equal(p, []byte("null")) {
			var empty EmptyParams
			if err := decodeStrictJSON(p, &empty); err != nil {
				return ValidatedRequest{}, fmt.Errorf("parameter tidak valid untuk aksi %s: %w", req.Action, err)
			}
		}
		return ValidatedRequest{Action: req.Action}, nil

	case ActionTailscaleUp:
		p := bytes.TrimSpace(req.Params)
		var tp TailscaleUpParams
		if len(p) > 0 && !bytes.Equal(p, []byte("null")) {
			if err := decodeStrictJSON(p, &tp); err != nil {
				return ValidatedRequest{}, fmt.Errorf("parameter remote.tailscale.up tidak valid: %w", err)
			}
			if err := ValidateTailscaleUpParams(&tp); err != nil {
				return ValidatedRequest{}, err
			}
		}
		return ValidatedRequest{Action: req.Action, TailscaleUp: &tp}, nil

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

	case ActionSMBSync:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter 'shares' wajib diisi untuk smb.sync")
		}
		var sp SMBSyncParams
		if err := decodeStrictJSON(p, &sp); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter smb.sync tidak valid: %w", err)
		}
		if err := ValidateSMBSyncParams(&sp); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, SMBSync: &sp}, nil

	case ActionSMBUserSet:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter 'username' dan 'password' wajib diisi untuk smb.user.set")
		}
		var sp SMBUserSetParams
		if err := decodeStrictJSON(p, &sp); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter smb.user.set tidak valid: %w", err)
		}
		if err := ValidateSMBUserSetParams(&sp); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, SMBUserSet: &sp}, nil

	case ActionSMBUserRemove:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter 'username' wajib diisi untuk smb.user.remove")
		}
		var sp SMBUserRemoveParams
		if err := decodeStrictJSON(p, &sp); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter smb.user.remove tidak valid: %w", err)
		}
		if err := ValidateSMBUserRemoveParams(&sp); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, SMBUserRemove: &sp}, nil

	case ActionDiskSMART:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter 'device' wajib diisi untuk disk.smart")
		}
		var dp DiskSMARTParams
		if err := decodeStrictJSON(p, &dp); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter disk.smart tidak valid: %w", err)
		}
		if err := ValidateBlockDeviceName(dp.Device); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, DiskSMART: &dp}, nil

	case ActionUSBMount:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter 'device' wajib diisi untuk disk.usb.mount")
		}
		var mp USBMountParams
		if err := decodeStrictJSON(p, &mp); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter disk.usb.mount tidak valid: %w", err)
		}
		if err := ValidateBlockDeviceName(mp.Device); err != nil {
			return ValidatedRequest{}, err
		}
		if err := ValidateUSBLabel(mp.Label); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, USBMount: &mp}, nil

	case ActionUSBUnmount:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter 'mountPoint' wajib diisi untuk disk.usb.unmount")
		}
		var up USBUnmountParams
		if err := decodeStrictJSON(p, &up); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter disk.usb.unmount tidak valid: %w", err)
		}
		if err := ValidateUSBMountPoint(up.MountPoint); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, USBUnmount: &up}, nil

	case ActionAppComposeExec:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter 'appId' dan 'operation' wajib diisi untuk app.compose.exec")
		}
		var ap AppComposeExecParams
		if err := decodeStrictJSON(p, &ap); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter app.compose.exec tidak valid: %w", err)
		}
		if err := ValidateAppComposeExecParams(ap); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, AppComposeExec: &ap}, nil

	case ActionSystemUpdateApply:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter 'archiveName', 'expectedSha256', dan 'targetVersion' wajib diisi untuk system.update.apply")
		}
		var sp SystemUpdateApplyParams
		if err := decodeStrictJSON(p, &sp); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter system.update.apply tidak valid: %w", err)
		}
		if err := ValidateSystemUpdateApplyParams(sp); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, SystemUpdateApply: &sp}, nil

	case ActionNFSSync:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter 'exports' wajib diisi untuk nfs.sync")
		}
		var np NFSSyncParams
		if err := decodeStrictJSON(p, &np); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter nfs.sync tidak valid: %w", err)
		}
		if err := ValidateNFSSyncParams(&np); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, NFSSync: &np}, nil

	case ActionPoolCreate:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter storage.pool.create wajib diisi")
		}
		var pp PoolCreateParams
		if err := decodeStrictJSON(p, &pp); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter storage.pool.create tidak valid: %w", err)
		}
		if err := ValidatePoolCreateParams(pp); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, PoolCreate: &pp}, nil

	case ActionPoolReplaceDisk:
		p := bytes.TrimSpace(req.Params)
		if len(p) == 0 || bytes.Equal(p, []byte("null")) {
			return ValidatedRequest{}, errors.New("parameter storage.pool.replace wajib diisi")
		}
		var rp PoolReplaceDiskParams
		if err := decodeStrictJSON(p, &rp); err != nil {
			return ValidatedRequest{}, fmt.Errorf("parameter storage.pool.replace tidak valid: %w", err)
		}
		if err := ValidatePoolReplaceDiskParams(rp); err != nil {
			return ValidatedRequest{}, err
		}
		return ValidatedRequest{Action: req.Action, PoolReplaceDisk: &rp}, nil

	default:
		return ValidatedRequest{}, fmt.Errorf("aksi tidak dikenal: %q", req.Action)
	}
}

// SummarizeParams returns a safe non-sensitive parameter summary for audit logging.
func SummarizeParams(v ValidatedRequest) string {
	switch v.Action {
	case ActionServiceRestart:
		if v.Unit != "" {
			return "unit=" + v.Unit
		}
	case ActionSMBSync:
		if v.SMBSync != nil {
			return fmt.Sprintf("shares=%d", len(v.SMBSync.Shares))
		}
	case ActionSMBUserSet:
		if v.SMBUserSet != nil {
			return "username=" + v.SMBUserSet.Username
		}
	case ActionSMBUserRemove:
		if v.SMBUserRemove != nil {
			return "username=" + v.SMBUserRemove.Username
		}
	case ActionDiskSMART:
		if v.DiskSMART != nil {
			return "device=" + v.DiskSMART.Device
		}
	case ActionUSBMount:
		if v.USBMount != nil {
			if v.USBMount.Label != "" {
				return fmt.Sprintf("device=%s label=%s", v.USBMount.Device, v.USBMount.Label)
			}
			return "device=" + v.USBMount.Device
		}
	case ActionUSBUnmount:
		if v.USBUnmount != nil {
			return "mountPoint=" + v.USBUnmount.MountPoint
		}
	case ActionTailscaleUp:
		if v.TailscaleUp != nil {
			hasKey := v.TailscaleUp.AuthKey != ""
			if hasKey && v.TailscaleUp.Hostname != "" {
				return "authKey=set hostname=" + v.TailscaleUp.Hostname
			}
			if hasKey {
				return "authKey=set"
			}
			if v.TailscaleUp.Hostname != "" {
				return "hostname=" + v.TailscaleUp.Hostname
			}
		}
	case ActionAppComposeExec:
		if v.AppComposeExec != nil {
			return fmt.Sprintf("app=%s op=%s", v.AppComposeExec.AppID, v.AppComposeExec.Operation)
		}
	case ActionSystemUpdateApply:
		if v.SystemUpdateApply != nil {
			return fmt.Sprintf("archive=%s version=%s", v.SystemUpdateApply.ArchiveName, v.SystemUpdateApply.TargetVersion)
		}
	case ActionNFSSync:
		if v.NFSSync != nil {
			return fmt.Sprintf("exports=%d", len(v.NFSSync.Exports))
		}
	case ActionPoolCreate:
		if v.PoolCreate != nil {
			return fmt.Sprintf("pool=%s raid=%s disks=%d", v.PoolCreate.Name, v.PoolCreate.RaidLevel, len(v.PoolCreate.Devices))
		}
	case ActionPoolReplaceDisk:
		if v.PoolReplaceDisk != nil {
			return fmt.Sprintf("array=%s add=%s", v.PoolReplaceDisk.ArrayDevice, v.PoolReplaceDisk.AddDevice)
		}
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
