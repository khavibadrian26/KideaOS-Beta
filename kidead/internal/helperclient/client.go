// SPDX-License-Identifier: Apache-2.0

package helperclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"kidead/internal/helperproto"
	"net"
	"os"
	"syscall"
	"time"
)

// ErrUnavailable indicates the privileged helper socket is missing, unreachable, or denied.
var ErrUnavailable = errors.New("helper tidak tersedia")

// Client provides typed RPC calls from kidead to kidea-helper.
type Client interface {
	Available(ctx context.Context) bool
	Ping(ctx context.Context) (helperproto.PingData, error)
	PrivilegedInfo(ctx context.Context) (helperproto.PrivilegedInfoData, error)
	Reboot(ctx context.Context) (helperproto.PowerResult, error)
	Shutdown(ctx context.Context) (helperproto.PowerResult, error)
	RestartService(ctx context.Context, unit string) (helperproto.ServiceRestartResult, error)
	SMBStatus(ctx context.Context) (helperproto.SMBStatusData, error)
	SMBSync(ctx context.Context, params helperproto.SMBSyncParams) (helperproto.SMBSyncResult, error)
	SMBSetUser(ctx context.Context, params helperproto.SMBUserSetParams) (helperproto.SMBUserResult, error)
	SMBRemoveUser(ctx context.Context, params helperproto.SMBUserRemoveParams) (helperproto.SMBUserResult, error)
	DiskSMART(ctx context.Context, params helperproto.DiskSMARTParams) (helperproto.DiskSMARTData, error)
	USBMount(ctx context.Context, params helperproto.USBMountParams) (helperproto.USBMountResult, error)
	USBUnmount(ctx context.Context, params helperproto.USBUnmountParams) (helperproto.USBUnmountResult, error)
	TailscaleStatus(ctx context.Context) (helperproto.TailscaleStatusData, error)
	TailscaleUp(ctx context.Context, params helperproto.TailscaleUpParams) (helperproto.TailscaleActionResult, error)
	TailscaleDown(ctx context.Context) (helperproto.TailscaleActionResult, error)
	AppDockerStatus(ctx context.Context) (helperproto.AppDockerStatusData, error)
	AppComposeExec(ctx context.Context, params helperproto.AppComposeExecParams) (helperproto.AppComposeExecResult, error)
	SystemUpdateStatus(ctx context.Context) (helperproto.SystemUpdateStatusData, error)
	SystemUpdateApply(ctx context.Context, params helperproto.SystemUpdateApplyParams) (helperproto.SystemUpdateActionResult, error)
	SystemUpdateRollback(ctx context.Context) (helperproto.SystemUpdateActionResult, error)
	NFSStatus(ctx context.Context) (helperproto.NFSStatusData, error)
	NFSSync(ctx context.Context, params helperproto.NFSSyncParams) (helperproto.NFSSyncResult, error)
	PoolCreate(ctx context.Context, params helperproto.PoolCreateParams) (helperproto.PoolActionResult, error)
	PoolReplaceDisk(ctx context.Context, params helperproto.PoolReplaceDiskParams) (helperproto.PoolActionResult, error)
}

// UnixClient connects to kidea-helper over a Unix domain socket with short timeouts.
type UnixClient struct {
	SocketPath  string
	DialTimeout time.Duration
	IOTimeout   time.Duration
	DialContext func(ctx context.Context, network, address string) (net.Conn, error)
}

func New(socketPath string) *UnixClient {
	if socketPath == "" {
		socketPath = helperproto.DefaultSocketPath
	}
	return &UnixClient{
		SocketPath:  socketPath,
		DialTimeout: 2 * time.Second,
		IOTimeout:   10 * time.Second,
	}
}

func (c *UnixClient) socket() string {
	if c == nil || c.SocketPath == "" {
		return helperproto.DefaultSocketPath
	}
	return c.SocketPath
}

func (c *UnixClient) dialTO() time.Duration {
	if c != nil && c.DialTimeout > 0 {
		return c.DialTimeout
	}
	return 2 * time.Second
}

func (c *UnixClient) ioTO() time.Duration {
	if c != nil && c.IOTimeout > 0 {
		return c.IOTimeout
	}
	return 10 * time.Second
}

func (c *UnixClient) dial(ctx context.Context) (net.Conn, error) {
	dialCtx, cancel := context.WithTimeout(ctx, c.dialTO())
	defer cancel()

	fn := c.DialContext
	if fn == nil {
		d := &net.Dialer{}
		fn = d.DialContext
	}
	conn, err := fn(dialCtx, "unix", c.socket())
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return conn, nil
}

func (c *UnixClient) call(ctx context.Context, action string, params any, out any) error {
	return c.callWithTimeout(ctx, c.ioTO(), action, params, out)
}

func (c *UnixClient) callWithTimeout(ctx context.Context, timeout time.Duration, action string, params any, out any) error {
	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		rawParams = b
	}
	reqBytes, err := json.Marshal(helperproto.Request{
		Action: action,
		Params: rawParams,
	})
	if err != nil {
		return err
	}

	conn, err := c.dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)

	if _, err := conn.Write(reqBytes); err != nil {
		if !errors.Is(err, context.DeadlineExceeded) && !os.IsTimeout(err) &&
			(errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) || errors.Is(err, net.ErrClosed)) {
			return fmt.Errorf("%w: koneksi ditolak atau ditutup oleh helper (%v)", ErrUnavailable, err)
		}
		return fmt.Errorf("gagal mengirim permintaan ke helper: %w", err)
	}
	if cw, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}

	rawResp, err := io.ReadAll(io.LimitReader(conn, helperproto.MaxResponseBytes+1))
	if err != nil {
		if len(rawResp) == 0 && !errors.Is(err, context.DeadlineExceeded) && !os.IsTimeout(err) {
			return fmt.Errorf("%w: koneksi ditolak atau ditutup oleh helper (%v)", ErrUnavailable, err)
		}
		return fmt.Errorf("gagal membaca respons helper: %w", err)
	}
	if len(rawResp) > helperproto.MaxResponseBytes {
		return errors.New("respons helper melebihi batas ukuran")
	}
	trimmed := bytes.TrimSpace(rawResp)
	if len(trimmed) == 0 {
		return fmt.Errorf("%w: koneksi ditutup oleh helper tanpa respons", ErrUnavailable)
	}

	var resp helperproto.Response
	if err := json.Unmarshal(trimmed, &resp); err != nil {
		return fmt.Errorf("respons helper tidak valid: %w", err)
	}
	if !resp.OK {
		if resp.Error == "" {
			return errors.New("helper menolak permintaan tanpa pesan rinci")
		}
		return errors.New(resp.Error)
	}
	if out != nil && len(resp.Data) > 0 && !bytes.Equal(bytes.TrimSpace(resp.Data), []byte("null")) {
		if err := json.Unmarshal(resp.Data, out); err != nil {
			return fmt.Errorf("gagal mem-parse data respons helper: %w", err)
		}
	}
	return nil
}

func (c *UnixClient) Available(ctx context.Context) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	_, err := c.Ping(probeCtx)
	return err == nil
}

func (c *UnixClient) Ping(ctx context.Context) (helperproto.PingData, error) {
	var data helperproto.PingData
	err := c.call(ctx, helperproto.ActionHelperPing, nil, &data)
	return data, err
}

func (c *UnixClient) PrivilegedInfo(ctx context.Context) (helperproto.PrivilegedInfoData, error) {
	var data helperproto.PrivilegedInfoData
	err := c.call(ctx, helperproto.ActionSystemInfoPrivileged, nil, &data)
	return data, err
}

func (c *UnixClient) Reboot(ctx context.Context) (helperproto.PowerResult, error) {
	var data helperproto.PowerResult
	err := c.call(ctx, helperproto.ActionPowerReboot, nil, &data)
	return data, err
}

func (c *UnixClient) Shutdown(ctx context.Context) (helperproto.PowerResult, error) {
	var data helperproto.PowerResult
	err := c.call(ctx, helperproto.ActionPowerShutdown, nil, &data)
	return data, err
}

func (c *UnixClient) RestartService(ctx context.Context, unit string) (helperproto.ServiceRestartResult, error) {
	var data helperproto.ServiceRestartResult
	err := c.call(ctx, helperproto.ActionServiceRestart, helperproto.ServiceRestartParams{Unit: unit}, &data)
	return data, err
}

func (c *UnixClient) SMBStatus(ctx context.Context) (helperproto.SMBStatusData, error) {
	var data helperproto.SMBStatusData
	err := c.call(ctx, helperproto.ActionSMBStatus, nil, &data)
	return data, err
}

func (c *UnixClient) SMBSync(ctx context.Context, params helperproto.SMBSyncParams) (helperproto.SMBSyncResult, error) {
	var data helperproto.SMBSyncResult
	err := c.call(ctx, helperproto.ActionSMBSync, params, &data)
	return data, err
}

func (c *UnixClient) SMBSetUser(ctx context.Context, params helperproto.SMBUserSetParams) (helperproto.SMBUserResult, error) {
	var data helperproto.SMBUserResult
	err := c.call(ctx, helperproto.ActionSMBUserSet, params, &data)
	return data, err
}

func (c *UnixClient) SMBRemoveUser(ctx context.Context, params helperproto.SMBUserRemoveParams) (helperproto.SMBUserResult, error) {
	var data helperproto.SMBUserResult
	err := c.call(ctx, helperproto.ActionSMBUserRemove, params, &data)
	return data, err
}

func (c *UnixClient) DiskSMART(ctx context.Context, params helperproto.DiskSMARTParams) (helperproto.DiskSMARTData, error) {
	var data helperproto.DiskSMARTData
	err := c.call(ctx, helperproto.ActionDiskSMART, params, &data)
	return data, err
}

func (c *UnixClient) USBMount(ctx context.Context, params helperproto.USBMountParams) (helperproto.USBMountResult, error) {
	var data helperproto.USBMountResult
	err := c.call(ctx, helperproto.ActionUSBMount, params, &data)
	return data, err
}

func (c *UnixClient) USBUnmount(ctx context.Context, params helperproto.USBUnmountParams) (helperproto.USBUnmountResult, error) {
	var data helperproto.USBUnmountResult
	err := c.call(ctx, helperproto.ActionUSBUnmount, params, &data)
	return data, err
}

func (c *UnixClient) TailscaleStatus(ctx context.Context) (helperproto.TailscaleStatusData, error) {
	var data helperproto.TailscaleStatusData
	err := c.call(ctx, helperproto.ActionTailscaleStatus, nil, &data)
	return data, err
}

func (c *UnixClient) TailscaleUp(ctx context.Context, params helperproto.TailscaleUpParams) (helperproto.TailscaleActionResult, error) {
	var data helperproto.TailscaleActionResult
	err := c.call(ctx, helperproto.ActionTailscaleUp, params, &data)
	return data, err
}

func (c *UnixClient) TailscaleDown(ctx context.Context) (helperproto.TailscaleActionResult, error) {
	var data helperproto.TailscaleActionResult
	err := c.call(ctx, helperproto.ActionTailscaleDown, nil, &data)
	return data, err
}

func (c *UnixClient) AppDockerStatus(ctx context.Context) (helperproto.AppDockerStatusData, error) {
	var data helperproto.AppDockerStatusData
	err := c.call(ctx, helperproto.ActionAppDockerStatus, nil, &data)
	return data, err
}

func (c *UnixClient) AppComposeExec(ctx context.Context, params helperproto.AppComposeExecParams) (helperproto.AppComposeExecResult, error) {
	var data helperproto.AppComposeExecResult
	timeout := 90 * time.Second
	switch params.Operation {
	case helperproto.ComposeOpPull:
		timeout = 30 * time.Minute
	case helperproto.ComposeOpUp:
		timeout = 5 * time.Minute
	}
	err := c.callWithTimeout(ctx, timeout, helperproto.ActionAppComposeExec, params, &data)
	return data, err
}

func (c *UnixClient) SystemUpdateStatus(ctx context.Context) (helperproto.SystemUpdateStatusData, error) {
	var data helperproto.SystemUpdateStatusData
	err := c.call(ctx, helperproto.ActionSystemUpdateStatus, nil, &data)
	return data, err
}

func (c *UnixClient) SystemUpdateApply(ctx context.Context, params helperproto.SystemUpdateApplyParams) (helperproto.SystemUpdateActionResult, error) {
	var data helperproto.SystemUpdateActionResult
	err := c.callWithTimeout(ctx, 45*time.Second, helperproto.ActionSystemUpdateApply, params, &data)
	return data, err
}

func (c *UnixClient) SystemUpdateRollback(ctx context.Context) (helperproto.SystemUpdateActionResult, error) {
	var data helperproto.SystemUpdateActionResult
	err := c.callWithTimeout(ctx, 45*time.Second, helperproto.ActionSystemUpdateRollback, nil, &data)
	return data, err
}

func (c *UnixClient) NFSStatus(ctx context.Context) (helperproto.NFSStatusData, error) {
	var data helperproto.NFSStatusData
	err := c.call(ctx, helperproto.ActionNFSStatus, nil, &data)
	return data, err
}

func (c *UnixClient) NFSSync(ctx context.Context, params helperproto.NFSSyncParams) (helperproto.NFSSyncResult, error) {
	var data helperproto.NFSSyncResult
	err := c.call(ctx, helperproto.ActionNFSSync, params, &data)
	return data, err
}

func (c *UnixClient) PoolCreate(ctx context.Context, params helperproto.PoolCreateParams) (helperproto.PoolActionResult, error) {
	var data helperproto.PoolActionResult
	err := c.callWithTimeout(ctx, 2*time.Minute, helperproto.ActionPoolCreate, params, &data)
	return data, err
}

func (c *UnixClient) PoolReplaceDisk(ctx context.Context, params helperproto.PoolReplaceDiskParams) (helperproto.PoolActionResult, error) {
	var data helperproto.PoolActionResult
	err := c.callWithTimeout(ctx, 2*time.Minute, helperproto.ActionPoolReplaceDisk, params, &data)
	return data, err
}
