// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"fmt"
	"kidead/internal/helperproto"
	"strings"
)

const (
	DefaultNFSExportsDir  = "/etc/exports.d"
	DefaultNFSExportsFile = "/etc/exports.d/kidea.exports"
)

// RenderNFSExports renders a hardened /etc/exports.d/kidea.exports file from validated specs.
func RenderNFSExports(nasRoot string, exports []helperproto.NFSExportSpec) (string, []string, error) {
	if err := helperproto.ValidateNFSSyncParams(&helperproto.NFSSyncParams{Exports: exports}); err != nil {
		return "", nil, err
	}

	var sb strings.Builder
	sb.WriteString("# Managed by kidea-helper (KIDEA OS). Do not edit manually.\n")

	applied := make([]string, 0, len(exports))
	for _, ex := range exports {
		if !ex.Enabled || len(ex.AllowedClients) == 0 {
			continue
		}
		targetPath, err := ResolveSafeNASSubpath(nasRoot, ex.Path)
		if err != nil {
			return "", nil, fmt.Errorf("ekspor NFS %q: %w", ex.Name, err)
		}
		perm := "rw"
		if strings.EqualFold(strings.TrimSpace(ex.Access), "Read-Only") {
			perm = "ro"
		}
		opts := perm + ",sync,no_subtree_check,root_squash"

		var clientSpecs []string
		for _, c := range ex.AllowedClients {
			clientSpecs = append(clientSpecs, fmt.Sprintf("%s(%s)", strings.TrimSpace(c), opts))
		}
		sb.WriteString(fmt.Sprintf("\"%s\" %s\n", targetPath, strings.Join(clientSpecs, " ")))
		applied = append(applied, ex.Name)
	}
	return sb.String(), applied, nil
}
