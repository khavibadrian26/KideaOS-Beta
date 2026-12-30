// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package main

import (
	"context"
	"errors"
	"kidead/internal/settings"
)

type systemFirstbootApplier struct {
	settingsMgr *settings.Manager
}

func newSystemFirstbootApplier(settingsMgr *settings.Manager) FirstbootApplier {
	return &systemFirstbootApplier{settingsMgr: settingsMgr}
}

func (a *systemFirstbootApplier) SetHostname(_ context.Context, _ string) error {
	return errors.New("pengaturan hostname firstboot hanya didukung di Linux")
}

func (a *systemFirstbootApplier) SetTimezone(_ context.Context, _ string) error {
	return errors.New("pengaturan zona waktu firstboot hanya didukung di Linux")
}

func (a *systemFirstbootApplier) InstallSSHKeys(_ context.Context, _ []string) error {
	return errors.New("pemasangan kunci SSH firstboot hanya didukung di Linux")
}

func (a *systemFirstbootApplier) ConfigureWiFi(_ context.Context, _ FirstbootWiFi) error {
	return errors.New("konfigurasi Wi-Fi firstboot hanya didukung di Linux")
}

func (a *systemFirstbootApplier) SetServerName(name string) error {
	if a.settingsMgr == nil {
		return errors.New("pengelola pengaturan tidak tersedia")
	}
	cur := a.settingsMgr.Get()
	cur.ServerName = name
	a.settingsMgr.Update(cur)
	return nil
}
