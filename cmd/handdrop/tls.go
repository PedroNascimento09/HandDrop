package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// selfSignedCert returns a certificate for the LAN and loopback addresses.
// Self-signed is deliberate: the QR stays scannable by any phone without a
// CA install step, and the browser warning is the price of that convenience.
// Set https in config to turn it on; HTTP stays the default.
func selfSignedCert(dir string) (tls.Certificate, error) {
	certPath := filepath.Join(dir, "handdrop.crt")
	keyPath := filepath.Join(dir, "handdrop.key")
	if cert, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil && certCoversLAN(cert, lanIP()) {
		return cert, nil
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return tls.Certificate{}, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "HandDrop"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	if ip := lanIP(); ip != "" {
		tmpl.IPAddresses = append(tmpl.IPAddresses, net.ParseIP(ip))
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return tls.Certificate{}, err
	}
	return tls.LoadX509KeyPair(certPath, keyPath)
}

// certCoversLAN reports whether the saved certificate already names the
// current LAN address. A laptop that moves between networks gets a fresh
// certificate instead of one that only matches yesterday's Wi-Fi.
func certCoversLAN(cert tls.Certificate, ip string) bool {
	if len(cert.Certificate) == 0 {
		return false
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil || time.Now().After(leaf.NotAfter) {
		return false
	}
	if ip == "" {
		return true
	}
	want := net.ParseIP(ip)
	for _, have := range leaf.IPAddresses {
		if have.Equal(want) {
			return true
		}
	}
	return false
}

func lanIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
			return ipnet.IP.String()
		}
	}
	return ""
}

var errNoTLS = errors.New("https disabled")

// tlsConfigFor returns nil when HTTPS is off.
func tlsConfigFor(enabled bool, dir string) (*tls.Config, error) {
	if !enabled {
		return nil, errNoTLS
	}
	cert, err := selfSignedCert(dir)
	if err != nil {
		return nil, fmt.Errorf("https cert: %w", err)
	}
	return &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}, nil
}
