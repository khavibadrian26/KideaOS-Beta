// SPDX-License-Identifier: Apache-2.0

//go:build linux

package main

import (
	"context"
	"fmt"
	"kidead/internal/helper"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func runHelper(socketPath, allowUIDFlag, groupName, nasRoot, appsDir string, disableDocker, dryRun bool) error {
	allowed, err := ParseAllowedUIDs(allowUIDFlag, lookupUserUID, dryRun, os.Getuid())
	if err != nil {
		return err
	}

	var execImpl helper.Executor
	if dryRun {
		execImpl = &helper.DryRunExecutor{}
	} else {
		execImpl = helper.NewLinuxExecutorWithOptions(nasRoot, appsDir, disableDocker)
	}

	audit := helper.NewStderrAuditLogger(os.Stderr)
	h := helper.NewHandler(helper.HandlerConfig{
		AllowedUIDs:   allowed,
		CredGetter:    helper.LinuxPeerCredGetter{},
		Executor:      execImpl,
		Audit:         audit,
		MaxConcurrent: 4,
		IOTimeout:     5 * time.Second,
		ActionTimeout: 15 * time.Second,
		RateLimiter:   helper.NewRateLimiter(20, 10*time.Second),
		DryRun:        dryRun,
	})

	ln, _, err := helper.ListenUnixSocket(socketPath, groupName)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	fmt.Fprintf(os.Stderr, "kidea-helper: listening on %s (dryRun=%v)\n", socketPath, dryRun)
	return helper.Serve(ctx, ln, socketPath, h)
}
