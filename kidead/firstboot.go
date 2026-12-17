// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"kidead/internal/buildinfo"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
)

func lanAddresses() []net.IP {
	var ips []net.IP
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || strings.HasPrefix(iface.Name, "docker") || strings.HasPrefix(iface.Name, "br-") || strings.HasPrefix(iface.Name, "veth") {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsGlobalUnicast() {
				ips = append(ips, n.IP)
			}
		}
	}
	return ips
}

// Persist a single combined PEM atomically. Never ship a shared private key in an ISO.
func certCoversLANIPs(leaf *x509.Certificate, ips []net.IP) bool {
	if leaf == nil {
		return false
	}
	for _, want := range ips {
		if want == nil || want.IsLoopback() {
			continue
		}
		covered := false
		for _, have := range leaf.IPAddresses {
			if have.Equal(want) {
				covered = true
				break
			}
		}
		if !covered {
			return false
		}
	}
	return true
}

func serverCertificate(dir string, ips []net.IP) (tls.Certificate, error) {
	path := filepath.Join(dir, "server.pem")
	if pair, err := tls.LoadX509KeyPair(path, path); err == nil {
		leaf, e := x509.ParseCertificate(pair.Certificate[0])
		if e == nil && time.Until(leaf.NotAfter) > 24*time.Hour && certCoversLANIPs(leaf, ips) {
			return pair, nil
		}
	} else if !os.IsNotExist(err) {
		return tls.Certificate{}, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, err
	}
	host, _ := os.Hostname()
	sanIPs := make([]net.IP, 0, len(ips)+1)
	sanIPs = append(sanIPs, ips...)
	sanIPs = append(sanIPs, net.IPv4(127, 0, 0, 1))
	tmpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "KIDEA OS"}, NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, DNSNames: []string{"localhost", host + ".local"}, IPAddresses: sanIPs}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	secret, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	data := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: secret})...)
	if err = os.WriteFile(path+".new", data, 0600); err != nil {
		return tls.Certificate{}, err
	}
	if err = os.Rename(path+".new", path); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(data, data)
}

func console(dir string, port int) {
	var last string
	for {
		var b strings.Builder
		fmt.Fprintf(&b, "KIDEA OS %s   |   Ctrl+Alt+F2: login Linux\n", buildinfo.Version)
		ips := lanAddresses()
		pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "server.pem"), filepath.Join(dir, "server.pem"))
		conn, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
		if conn != nil {
			conn.Close()
		}
		if len(ips) == 0 {
			fmt.Fprintln(&b, "Menunggu IPv4. Sambungkan kabel LAN ke router.")
		} else if err != nil || dialErr != nil {
			fmt.Fprintln(&b, "Menunggu layanan HTTPS...")
		} else {
			url := fmt.Sprintf("https://%s:%d", ips[0], port)
			fmt.Fprintln(&b, url, " | Gunakan Wi-Fi pada jaringan yang sama")
			if qr, e := qrcode.New(url, qrcode.Low); e == nil {
				fmt.Fprint(&b, qr.ToSmallString(true))
			}
			if code, e := os.ReadFile(filepath.Join(dir, "activation-code")); e == nil {
				fmt.Fprintf(&b, "Kode pemilik: %s", code)
			} else {
				fmt.Fprintln(&b, "Masuk dengan akun pemilik.")
			}
			fmt.Fprintf(&b, "TLS SHA256: %X\n", sha256.Sum256(pair.Certificate[0]))
			for _, ip := range ips[1:] {
				fmt.Fprintf(&b, "https://%s:%d\n", ip, port)
			}
		}
		if b.String() != last {
			last = b.String()
			fmt.Print("\033[2J\033[H", last)
		}
		time.Sleep(4 * time.Second)
	}
}
