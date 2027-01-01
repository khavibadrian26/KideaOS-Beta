// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"context"
	"fmt"
	"io"
	"kidead/internal/helperproto"
	"net"
	"time"
)

// HandlerConfig configures peer authorization, bounds, concurrency, and execution.
type HandlerConfig struct {
	AllowedUIDs   map[uint32]bool
	CredGetter    PeerCredGetter
	Executor      Executor
	Audit         AuditLogger
	MaxConcurrent int
	IOTimeout     time.Duration
	ActionTimeout time.Duration
	RateLimiter   *RateLimiter
	DryRun        bool
}

// Handler authenticates Unix peers, enforces limits, validates requests, and runs actions.
type Handler struct {
	allowedUIDs   map[uint32]bool
	credGetter    PeerCredGetter
	executor      Executor
	audit         AuditLogger
	sem           chan struct{}
	ioTimeout     time.Duration
	actionTimeout time.Duration
	rateLimiter   *RateLimiter
	dryRun        bool
}

func NewHandler(cfg HandlerConfig) *Handler {
	maxConc := cfg.MaxConcurrent
	if maxConc <= 0 {
		maxConc = 4
	}
	ioTO := cfg.IOTimeout
	if ioTO <= 0 {
		ioTO = 5 * time.Second
	}
	actTO := cfg.ActionTimeout
	if actTO <= 0 {
		actTO = 15 * time.Second
	}
	audit := cfg.Audit
	if audit == nil {
		audit = NewStderrAuditLogger(nil)
	}
	allowed := make(map[uint32]bool, len(cfg.AllowedUIDs))
	for k, v := range cfg.AllowedUIDs {
		if v {
			allowed[k] = true
		}
	}
	rl := cfg.RateLimiter
	if rl == nil {
		rl = NewRateLimiter(20, 10*time.Second)
	}
	return &Handler{
		allowedUIDs:   allowed,
		credGetter:    cfg.CredGetter,
		executor:      cfg.Executor,
		audit:         audit,
		sem:           make(chan struct{}, maxConc),
		ioTimeout:     ioTO,
		actionTimeout: actTO,
		rateLimiter:   rl,
		dryRun:        cfg.DryRun,
	}
}

func (h *Handler) writeResponse(conn net.Conn, ok bool, data any, errMsg string) {
	raw, err := helperproto.EncodeResponse(ok, data, errMsg)
	if err != nil {
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(h.ioTimeout))
	_, _ = conn.Write(raw)
	if cw, canCloseWrite := conn.(interface{ CloseWrite() error }); canCloseWrite {
		_ = cw.CloseWrite()
	}
}

func drainBoundedBeforeReject(conn net.Conn) {
	_ = conn.SetReadDeadline(time.Now().Add(25 * time.Millisecond))
	_, _ = io.Copy(io.Discard, io.LimitReader(conn, helperproto.MaxRequestBytes))
}

func (h *Handler) HandleConn(ctx context.Context, conn net.Conn) {
	start := time.Now()
	defer conn.Close()

	// Step 1: verify peer identity before allocating concurrency slots or reading body.
	if h.credGetter == nil {
		h.audit.Log(AuditEntry{
			Timestamp:    time.Now().UTC(),
			Action:       "auth.reject",
			ParamSummary: "-",
			OK:           false,
			Error:        "pengambil kredensial peer tidak tersedia",
			DryRun:       h.dryRun,
			DurationMS:   time.Since(start).Milliseconds(),
		})
		return
	}

	cred, err := h.credGetter.GetPeerCred(conn)
	if err != nil {
		h.audit.Log(AuditEntry{
			Timestamp:    time.Now().UTC(),
			Action:       "auth.reject",
			ParamSummary: "-",
			OK:           false,
			Error:        fmt.Sprintf("gagal membaca SO_PEERCRED: %v", err),
			DryRun:       h.dryRun,
			DurationMS:   time.Since(start).Milliseconds(),
		})
		return
	}

	if !h.allowedUIDs[cred.UID] {
		h.audit.Log(AuditEntry{
			Timestamp:    time.Now().UTC(),
			PeerUID:      cred.UID,
			PeerPID:      cred.PID,
			Action:       "auth.reject",
			ParamSummary: "-",
			OK:           false,
			Error:        fmt.Sprintf("uid %d tidak diizinkan", cred.UID),
			DryRun:       h.dryRun,
			DurationMS:   time.Since(start).Milliseconds(),
		})
		// Close immediately without reading or responding.
		return
	}

	// Step 2: enforce concurrency limit (default 4).
	select {
	case h.sem <- struct{}{}:
		defer func() { <-h.sem }()
	default:
		msg := "helper sedang sibuk (batas konkurensi tercapai)"
		h.audit.Log(AuditEntry{
			Timestamp:    time.Now().UTC(),
			PeerUID:      cred.UID,
			PeerPID:      cred.PID,
			Action:       "concurrency.limit",
			ParamSummary: "-",
			OK:           false,
			Error:        msg,
			DryRun:       h.dryRun,
			DurationMS:   time.Since(start).Milliseconds(),
		})
		drainBoundedBeforeReject(conn)
		h.writeResponse(conn, false, nil, msg)
		return
	}

	// Step 3: enforce simple per-UID rate limit.
	if !h.rateLimiter.Allow(cred.UID) {
		msg := "terlalu banyak permintaan ke helper, coba sebentar lagi"
		h.audit.Log(AuditEntry{
			Timestamp:    time.Now().UTC(),
			PeerUID:      cred.UID,
			PeerPID:      cred.PID,
			Action:       "rate.limit",
			ParamSummary: "-",
			OK:           false,
			Error:        msg,
			DryRun:       h.dryRun,
			DurationMS:   time.Since(start).Milliseconds(),
		})
		drainBoundedBeforeReject(conn)
		h.writeResponse(conn, false, nil, msg)
		return
	}

	// Step 4: bounded read + strict JSON schema validation.
	_ = conn.SetReadDeadline(time.Now().Add(h.ioTimeout))
	req, err := helperproto.DecodeAndValidateRequest(conn)
	if err != nil {
		h.audit.Log(AuditEntry{
			Timestamp:    time.Now().UTC(),
			PeerUID:      cred.UID,
			PeerPID:      cred.PID,
			Action:       "request.invalid",
			ParamSummary: "-",
			OK:           false,
			Error:        err.Error(),
			DryRun:       h.dryRun,
			DurationMS:   time.Since(start).Milliseconds(),
		})
		h.writeResponse(conn, false, nil, err.Error())
		return
	}

	// Step 5: execute allowlisted action with bounded per-action timeout.
	actTimeout := h.actionTimeout
	if req.Action == helperproto.ActionAppComposeExec && req.AppComposeExec != nil {
		switch req.AppComposeExec.Operation {
		case helperproto.ComposeOpPull:
			actTimeout = 30 * time.Minute
		case helperproto.ComposeOpUp:
			actTimeout = 5 * time.Minute
		default:
			if actTimeout < 90*time.Second {
				actTimeout = 90 * time.Second
			}
		}
	} else if req.Action == helperproto.ActionSystemUpdateApply || req.Action == helperproto.ActionSystemUpdateRollback || req.Action == helperproto.ActionPoolCreate || req.Action == helperproto.ActionPoolReplaceDisk {
		if actTimeout < 2*time.Minute {
			actTimeout = 2 * time.Minute
		}
	}
	actCtx, cancel := context.WithTimeout(ctx, actTimeout)
	defer cancel()

	var result any
	switch req.Action {
	case helperproto.ActionHelperPing:
		result, err = h.executor.Ping(actCtx)
	case helperproto.ActionSystemInfoPrivileged:
		result, err = h.executor.PrivilegedInfo(actCtx)
	case helperproto.ActionPowerReboot:
		result, err = h.executor.Reboot(actCtx)
	case helperproto.ActionPowerShutdown:
		result, err = h.executor.Shutdown(actCtx)
	case helperproto.ActionServiceRestart:
		result, err = h.executor.RestartService(actCtx, req.Unit)
	case helperproto.ActionSMBStatus:
		result, err = h.executor.SMBStatus(actCtx)
	case helperproto.ActionSMBSync:
		if req.SMBSync == nil {
			err = fmt.Errorf("parameter smb.sync tidak lengkap")
		} else {
			result, err = h.executor.SMBSync(actCtx, *req.SMBSync)
		}
	case helperproto.ActionSMBUserSet:
		if req.SMBUserSet == nil {
			err = fmt.Errorf("parameter smb.user.set tidak lengkap")
		} else {
			result, err = h.executor.SMBSetUser(actCtx, *req.SMBUserSet)
		}
	case helperproto.ActionSMBUserRemove:
		if req.SMBUserRemove == nil {
			err = fmt.Errorf("parameter smb.user.remove tidak lengkap")
		} else {
			result, err = h.executor.SMBRemoveUser(actCtx, *req.SMBUserRemove)
		}
	case helperproto.ActionDiskSMART:
		if req.DiskSMART == nil {
			err = fmt.Errorf("parameter disk.smart tidak lengkap")
		} else {
			result, err = h.executor.DiskSMART(actCtx, *req.DiskSMART)
		}
	case helperproto.ActionUSBMount:
		if req.USBMount == nil {
			err = fmt.Errorf("parameter disk.usb.mount tidak lengkap")
		} else {
			result, err = h.executor.USBMount(actCtx, *req.USBMount)
		}
	case helperproto.ActionUSBUnmount:
		if req.USBUnmount == nil {
			err = fmt.Errorf("parameter disk.usb.unmount tidak lengkap")
		} else {
			result, err = h.executor.USBUnmount(actCtx, *req.USBUnmount)
		}
	case helperproto.ActionTailscaleStatus:
		result, err = h.executor.TailscaleStatus(actCtx)
	case helperproto.ActionTailscaleUp:
		var tp helperproto.TailscaleUpParams
		if req.TailscaleUp != nil {
			tp = *req.TailscaleUp
		}
		result, err = h.executor.TailscaleUp(actCtx, tp)
	case helperproto.ActionTailscaleDown:
		result, err = h.executor.TailscaleDown(actCtx)
	case helperproto.ActionAppDockerStatus:
		result, err = h.executor.AppDockerStatus(actCtx)
	case helperproto.ActionAppComposeExec:
		if req.AppComposeExec == nil {
			err = fmt.Errorf("parameter app.compose.exec tidak lengkap")
		} else {
			result, err = h.executor.AppComposeExec(actCtx, *req.AppComposeExec)
		}
	case helperproto.ActionSystemUpdateStatus:
		result, err = h.executor.SystemUpdateStatus(actCtx)
	case helperproto.ActionSystemUpdateApply:
		if req.SystemUpdateApply == nil {
			err = fmt.Errorf("parameter system.update.apply tidak lengkap")
		} else {
			result, err = h.executor.SystemUpdateApply(actCtx, *req.SystemUpdateApply)
		}
	case helperproto.ActionSystemUpdateRollback:
		result, err = h.executor.SystemUpdateRollback(actCtx)
	case helperproto.ActionNFSStatus:
		result, err = h.executor.NFSStatus(actCtx)
	case helperproto.ActionNFSSync:
		if req.NFSSync == nil {
			err = fmt.Errorf("parameter nfs.sync tidak lengkap")
		} else {
			result, err = h.executor.NFSSync(actCtx, *req.NFSSync)
		}
	case helperproto.ActionPoolCreate:
		if req.PoolCreate == nil {
			err = fmt.Errorf("parameter storage.pool.create tidak lengkap")
		} else {
			result, err = h.executor.PoolCreate(actCtx, *req.PoolCreate)
		}
	case helperproto.ActionPoolReplaceDisk:
		if req.PoolReplaceDisk == nil {
			err = fmt.Errorf("parameter storage.pool.replace tidak lengkap")
		} else {
			result, err = h.executor.PoolReplaceDisk(actCtx, *req.PoolReplaceDisk)
		}
	default:
		err = fmt.Errorf("aksi tidak dikenal: %s", req.Action)
	}

	if err != nil {
		h.audit.Log(AuditEntry{
			Timestamp:    time.Now().UTC(),
			PeerUID:      cred.UID,
			PeerPID:      cred.PID,
			Action:       req.Action,
			ParamSummary: helperproto.SummarizeParams(req),
			OK:           false,
			Error:        err.Error(),
			DryRun:       h.dryRun,
			DurationMS:   time.Since(start).Milliseconds(),
		})
		h.writeResponse(conn, false, nil, err.Error())
		return
	}

	h.audit.Log(AuditEntry{
		Timestamp:    time.Now().UTC(),
		PeerUID:      cred.UID,
		PeerPID:      cred.PID,
		Action:       req.Action,
		ParamSummary: helperproto.SummarizeParams(req),
		OK:           true,
		DryRun:       h.dryRun,
		DurationMS:   time.Since(start).Milliseconds(),
	})
	h.writeResponse(conn, true, result, "")
}
