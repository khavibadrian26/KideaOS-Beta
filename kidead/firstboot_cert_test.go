// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/x509"
	"net"
	"testing"
)

func TestServerCertificateAutoRenewsWhenLANIPChanges(t *testing.T) {
	dir := t.TempDir()

	ip1 := net.ParseIP("192.168.1.50")
	ip2 := net.ParseIP("192.168.1.99")

	c1, err := serverCertificate(dir, []net.IP{ip1})
	if err != nil {
		t.Fatalf("initial serverCertificate failed: %v", err)
	}
	leaf1, err := x509.ParseCertificate(c1.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}

	// Same LAN IP reuses existing certificate without regenerating.
	cSame, err := serverCertificate(dir, []net.IP{ip1})
	if err != nil {
		t.Fatal(err)
	}
	leafSame, _ := x509.ParseCertificate(cSame.Certificate[0])
	if leafSame.SerialNumber.Cmp(leaf1.SerialNumber) != 0 {
		t.Fatalf("expected cert reuse for unchanged LAN IP")
	}

	// Loopback/empty IP list preserves cached cert (keeps loopback-only tests stable).
	cNil, err := serverCertificate(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	leafNil, _ := x509.ParseCertificate(cNil.Certificate[0])
	if leafNil.SerialNumber.Cmp(leaf1.SerialNumber) != 0 {
		t.Fatalf("expected cert reuse when ips is nil")
	}

	// Changed DHCP LAN IP must regenerate cert so browser trusts new LAN SAN.
	cChanged, err := serverCertificate(dir, []net.IP{ip2})
	if err != nil {
		t.Fatal(err)
	}
	leafChanged, _ := x509.ParseCertificate(cChanged.Certificate[0])
	if leafChanged.SerialNumber.Cmp(leaf1.SerialNumber) == 0 {
		t.Fatalf("expected certificate regeneration when LAN IP changed")
	}
	if !certCoversLANIPs(leafChanged, []net.IP{ip2}) {
		t.Fatalf("regenerated certificate missing new LAN IP %s", ip2)
	}
}
