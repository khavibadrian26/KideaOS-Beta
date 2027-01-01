// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package storage

func discoverHostPools() []StoragePool {
	return nil
}
