// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"kidead/internal/buildinfo"
	"kidead/internal/helper"
	"kidead/internal/helperproto"
	"os"
	"os/user"
	"strconv"
	"strings"
)

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// ParseAllowedUIDs resolves UIDs permitted to connect over SO_PEERCRED.
func ParseAllowedUIDs(flagVal string, lookupUID func(string) (uint32, error), dryRun bool, currentUID int) (map[uint32]bool, error) {
	allowed := make(map[uint32]bool)
	raw := strings.TrimSpace(flagVal)
	if raw != "" {
		for _, part := range strings.Split(raw, ",") {
			p := strings.TrimSpace(part)
			if p == "" {
				return nil, fmt.Errorf("--allow-uid mengandung elemen kosong: %q", flagVal)
			}
			v, err := strconv.ParseUint(p, 10, 32)
			if err != nil {
				return nil, fmt.Errorf("UID tidak valid pada --allow-uid (%q): %w", p, err)
			}
			allowed[uint32(v)] = true
		}
		return allowed, nil
	}

	// Production default: root (0) and the kidea-svc service account.
	allowed[0] = true
	if lookupUID != nil {
		if svcUID, err := lookupUID("kidea-svc"); err == nil {
			allowed[svcUID] = true
			return allowed, nil
		}
	}
	if !dryRun {
		return nil, fmt.Errorf("user 'kidea-svc' tidak ditemukan; pasang KIDEA terlebih dahulu atau tentukan --allow-uid")
	}
	if currentUID >= 0 {
		allowed[uint32(currentUID)] = true
	}
	return allowed, nil
}

func lookupUserUID(username string) (uint32, error) {
	u, err := user.Lookup(username)
	if err != nil {
		return 0, err
	}
	v, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return 0, err
	}
	return uint32(v), nil
}

func versionBanner() string {
	return fmt.Sprintf("kidea-helper %s (commit %s)", buildinfo.Version, buildinfo.Commit)
}

func main() {
	socketPath := flag.String("socket", envOrDefault("KIDEA_HELPER_SOCKET", helperproto.DefaultSocketPath), "Unix socket path")
	allowUID := flag.String("allow-uid", "", "Comma-separated list of client UIDs permitted via SO_PEERCRED")
	groupName := flag.String("group", "kidea-svc", "Unix group granted rw access to the socket")
	nasRoot := flag.String("nas-root", envOrDefault("KIDEA_NAS_ROOT", helper.DefaultNASRoot), "Trusted NAS storage root for SMB share paths")
	appsDir := flag.String("apps-dir", envOrDefault("KIDEA_APPS_DIR", helper.DefaultAppsDir), "Trusted directory holding validated Compose stacks")
	disableDocker := flag.Bool("disable-docker", false, "Disable Docker/Compose RPC actions (--strict mode)")
	dryRun := flag.Bool("dry-run", false, "Log and simulate privileged actions without executing them")
	showVersion := flag.Bool("version", false, "Print kidea-helper version and commit hash")
	flag.Parse()

	if *showVersion {
		fmt.Println(versionBanner())
		return
	}

	if err := runHelper(*socketPath, *allowUID, *groupName, *nasRoot, *appsDir, *disableDocker, *dryRun); err != nil {
		fmt.Fprintf(os.Stderr, "kidea-helper: %v\n", err)
		os.Exit(1)
	}
}
