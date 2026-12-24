package certs

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func createTestCertFiles(t *testing.T, dir string) (certPath, keyPath string) {
	t.Helper()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}

	certDER, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("marshal private key: %v", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})

	certPath = filepath.Join(dir, "cert.pem")
	keyPath = filepath.Join(dir, "key.pem")

	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		t.Fatalf("write file cert.pem: %v", err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatalf("write file key.pem: %v", err)
	}

	return certPath, keyPath
}

func createCertsDir(t *testing.T) (certDir string) {
	t.Helper()
	var (
		dir    = t.TempDir()
		subDir = filepath.Join(dir, "temp_certs")
	)
	err := os.MkdirAll(subDir, 0755)
	require.NoError(t, err)
	return subDir
}

func TestLoadOrGenerate_Success(t *testing.T) {
	certDir := createCertsDir(t)
	certPath, keyPath := createTestCertFiles(t, certDir)
	_, err := LoadOrGenerateCert(certPath, keyPath)
	require.NoError(t, err)
}

func TestLoadOrGenerate_WithOneEmptyFile(t *testing.T) {
	certDir := createCertsDir(t)
	certPath, _ := createTestCertFiles(t, certDir)
	_, err := LoadOrGenerateCert(certPath, "")
	require.Error(t, err)
	require.ErrorContains(t, err, "failed to read key file")
}

func TestLoadOrGenerate_WithBothEmptyFiles(t *testing.T) {
	dir := t.TempDir()
	notExistsCertsDir := filepath.Join(dir, "certs")
	_, err := LoadOrGenerateCert(
		filepath.Join(notExistsCertsDir, "cert.pem"),
		filepath.Join(notExistsCertsDir, "key.pem"),
	)
	require.NoError(t, err)
	require.DirExists(t, notExistsCertsDir) // should exists now
	require.FileExists(t, filepath.Join(notExistsCertsDir, "cert.pem"))
	require.FileExists(t, filepath.Join(notExistsCertsDir, "key.pem"))
}

func TestLoadOrGenerate_InvalidPEM(t *testing.T) {
	certDir := createCertsDir(t)
	certPath := filepath.Join(certDir, "cert.pem")
	keyPath := filepath.Join(certDir, "key.pem")

	require.NoError(t, os.WriteFile(certPath, []byte("not a pem"), 0o644))
	require.NoError(t, os.WriteFile(keyPath, []byte("not a key"), 0o600))

	_, err := LoadOrGenerateCert(certPath, keyPath)
	require.Error(t, err)
}
