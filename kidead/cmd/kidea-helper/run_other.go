// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package main

import "errors"

func runHelper(socketPath, allowUIDFlag, groupName, nasRoot, appsDir string, disableDocker, dryRun bool) error {
	return errors.New("kidea-helper hanya mendukung Linux (gunakan unit tests atau --version di platform lain)")
}
