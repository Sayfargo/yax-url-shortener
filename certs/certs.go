package certs

import (
	"crypto/ed25519"
	"crypto/rand"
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

// LoaadOrGenerateCert загружает сертификат и ключ из файлов, если они существуют.
// Иначе генерирует самоподписанный сертификат и сохраняет его в указанные файлы в корнеовой директории проекта.
func LoadOrGenerateCert(certFile, keyFile string) (tls.Certificate, error) {
	certPath := certFile
	if certPath == "" {
		certPath = filepath.Join("certs", "cert.pem")
	}

	keyPath := keyFile
	if keyPath == "" {
		keyPath = filepath.Join("certs", "key.pem")
	}

	certPEM, certErr := os.ReadFile(certPath)
	certKEY, keyErr := os.ReadFile(keyPath)

	if errors.Is(certErr, os.ErrNotExist) && errors.Is(keyErr, os.ErrNotExist) {
		return GenerateSelfSignedCert(certPath, keyPath)
	}

	if certErr != nil {
		return tls.Certificate{}, fmt.Errorf("failed to read cert file %s: %w", certPath, certErr)
	}
	if keyErr != nil {
		return tls.Certificate{}, fmt.Errorf("failed to read key file %s: %w", keyPath, keyErr)
	}

	return tls.X509KeyPair(certPEM, certKEY)
}

// GenerateSelfSignedCert генерирует самоподписанный сертификат и сохраняет его в указанные файлы.
func GenerateSelfSignedCert(certPath, keyPath string) (tls.Certificate, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate key: %w", err)
	}
	keyUsage := x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign

	notBefore := time.Now().Add(-time.Minute)
	notAfter := notBefore.Add(365 * 24 * time.Hour)

	serialNumberLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialNumberLimit)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate serial number: %w", err)
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Country:      []string{"RU"},
			Organization: []string{"Praktikum"},
		},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              keyUsage,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		DNSNames:              []string{"localhost"},
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, pub, priv)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("create certificate: %w", err)
	}

	privBytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("marshal private key: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privBytes})

	if err := os.MkdirAll(filepath.Dir(certPath), 0o755); err != nil {
		return tls.Certificate{}, fmt.Errorf("create cert dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), 0o755); err != nil {
		return tls.Certificate{}, fmt.Errorf("create key dir: %w", err)
	}

	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return tls.Certificate{}, fmt.Errorf("write cert file: %w", err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return tls.Certificate{}, fmt.Errorf("write key file: %w", err)
	}

	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("parse x509 key pair: %w", err)
	}

	return cert, nil
}
