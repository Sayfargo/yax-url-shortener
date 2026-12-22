package viperconfig

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func clearConfigEnv(t *testing.T) {
	t.Helper()
	vars := []string{
		"CONFIG",
		"JSON_CONFIG",
		"SERVER_ADDRESS",
		"BASE_URL",
		"ENABLE_HTTPS",
		"TLS_CERT_FILE",
		"TLS_KEY_FILE",
		"TRUSTED_SUBNET",
		"DATABASE_DSN",
		"FILE_STORAGE_PATH",
		"AUDIT_FILE",
		"AUDIT_URL",
	}
	for _, v := range vars {
		t.Setenv(v, "")
	}
}

func TestConfig_StorageType(t *testing.T) {
	tests := []struct {
		name string
		cfg  *Config
		want StorageType
	}{
		{
			name: "StorageTypeDB",
			cfg: &Config{
				Postgres:    PostgreSQL{DatabaseDSN: "postgres://localhost:5432/db"},
				FileStorage: FileStorage{FileStoragePath: "/tmp/storage.json"},
			},
			want: StorageTypeDB,
		},
		{
			name: "StorageTypeFile",
			cfg: &Config{
				Postgres:    PostgreSQL{DatabaseDSN: ""},
				FileStorage: FileStorage{FileStoragePath: "/tmp/storage.json"},
			},
			want: StorageTypeFile,
		},
		{
			name: "StorageTypeMemory",
			cfg: &Config{
				Postgres:    PostgreSQL{DatabaseDSN: ""},
				FileStorage: FileStorage{FileStoragePath: ""},
			},
			want: StorageTypeMemory,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.cfg.StorageType()
			assert.Equal(t, tt.want, got)

		})
	}
}

func TestConfigLoad_WithFlags(t *testing.T) {
	expectedAddr := "localhost:9090"
	expectedbaseURL := "http://localhost:9090"
	expectedDsn := "postgres://user:pass@localhost:5432/db"
	expectedFileStoragePath := "./urls.json"
	expectedAuditFile := "./audit.log"
	expectedAuditURL := "http://localhost:8081/audit"

	t.Setenv("SERVER_ADDRESS", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("FILE_STORAGE_PATH", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("AUDIT_FILE", "")
	t.Setenv("AUDIT_URL", "")

	args := []string{
		"-a", expectedAddr,
		"-b", expectedbaseURL,
		"-d", expectedDsn,
		"-f", expectedFileStoragePath,
		"--audit-file", expectedAuditFile,
		"--audit-url", expectedAuditURL,
	}
	config, err := Load(args...)
	require.NoError(t, err)

	assert.Equal(t, expectedAddr, config.Server.ServerAddress)
	assert.Equal(t, expectedbaseURL, config.Server.BaseURL)
	assert.Equal(t, expectedDsn, config.Postgres.DatabaseDSN)
	assert.Equal(t, expectedFileStoragePath, config.FileStorage.FileStoragePath)
	assert.Equal(t, expectedAuditFile, config.Audit.AuditFile)
	assert.Equal(t, expectedAuditURL, config.Audit.AuditURL)
}

func TestConfigLoad_WithEnv(t *testing.T) {
	expectedAddr := "localhost:9090"
	expectedbaseURL := "http://localhost:9090"
	expectedDsn := "postgres://user:pass@localhost:5432/db"
	expectedFileStoragePath := "./urls.json"
	expectedAuditFile := "./audit.log"
	expectedAuditURL := "http://localhost:8081/audit"

	t.Setenv("SERVER_ADDRESS", expectedAddr)
	t.Setenv("BASE_URL", expectedbaseURL)
	t.Setenv("DATABASE_DSN", expectedDsn)
	t.Setenv("FILE_STORAGE_PATH", expectedFileStoragePath)
	t.Setenv("AUDIT_FILE", expectedAuditFile)
	t.Setenv("AUDIT_URL", expectedAuditURL)

	args := []string{}
	config, err := Load(args...)
	require.NoError(t, err)

	assert.Equal(t, expectedAddr, config.Server.ServerAddress)
	assert.Equal(t, expectedbaseURL, config.Server.BaseURL)
	assert.Equal(t, expectedDsn, config.Postgres.DatabaseDSN)
	assert.Equal(t, expectedFileStoragePath, config.FileStorage.FileStoragePath)
	assert.Equal(t, expectedAuditFile, config.Audit.AuditFile)
	assert.Equal(t, expectedAuditURL, config.Audit.AuditURL)
}

func TestConfigLoad_WithDefaultParams(t *testing.T) {
	expectedAddr := "localhost:8080"
	expectedbaseURL := "http://localhost:8080"
	expectedDsn := ""
	expectedBaseFileStoragePath := ""
	expectedAuditFile := ""
	expectedAuditURL := ""

	t.Setenv("SERVER_ADDRESS", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("FILE_STORAGE_PATH", "")
	t.Setenv("AUDIT_FILE", "")
	t.Setenv("AUDIT_URL", "")

	args := []string{}

	config, err := Load(args...)
	require.NoError(t, err)

	assert.Equal(t, expectedAddr, config.Server.ServerAddress)
	assert.Equal(t, expectedbaseURL, config.Server.BaseURL)
	assert.Equal(t, expectedDsn, config.Postgres.DatabaseDSN)
	assert.Equal(t, expectedBaseFileStoragePath, config.FileStorage.FileStoragePath)
	assert.Equal(t, expectedAuditFile, config.Audit.AuditFile)
	assert.Equal(t, expectedAuditURL, config.Audit.AuditURL)
}

func createTempJSONConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	err := os.WriteFile(path, []byte(content), 0600)
	require.NoError(t, err)
	return path
}

func TestConfigLoad_WithJSONOnly(t *testing.T) {
	clearConfigEnv(t)

	jsonContent := `{
  "server": {
    "server_address": ":8080",
    "base_url": "http://localhost:8080",
    "enable_https": false,
    "tls_cert_file": "/path/to/cert.pem",
    "tls_key_file": "/path/to/key.pem"
  },
  "postgres": {
    "database_dsn": "postgres://user:password@localhost:5432/dbname?sslmode=disable"
  },
  "file_storage": {
    "file_storage_path": "/tmp/short-url-db.json"
  },
  "audit": {
    "audit_file": "/var/log/audit.log",
    "audit_url": "http://localhost:9000/audit"
  }
}`
	cfgPath := createTempJSONConfig(t, jsonContent)

	cfg, err := Load([]string{"-c", cfgPath}...)
	require.NoError(t, err)

	assert.Equal(t, ":8080", cfg.Server.ServerAddress)
	assert.Equal(t, "http://localhost:8080", cfg.Server.BaseURL)
	assert.False(t, cfg.Server.EnableHTTPS)
	assert.Equal(t, "/path/to/cert.pem", cfg.Server.TLSCertFile)
	assert.Equal(t, "/path/to/key.pem", cfg.Server.TLSKeyFile)

	assert.Equal(t, "postgres://user:password@localhost:5432/dbname?sslmode=disable", cfg.Postgres.DatabaseDSN)
	assert.Equal(t, "/tmp/short-url-db.json", cfg.FileStorage.FileStoragePath)
	assert.Equal(t, "/var/log/audit.log", cfg.Audit.AuditFile)
	assert.Equal(t, "http://localhost:9000/audit", cfg.Audit.AuditURL)
}

func TestConfigLoad_JSONPathFromEnv(t *testing.T) {
	t.Setenv("SERVER_ADDRESS", "")
	t.Setenv("BASE_URL", "")

	jsonContent := `{
  "server": {
    "server_address": ":8080",
    "base_url": "http://localhost:8080",
    "enable_https": false,
    "tls_cert_file": "",
    "tls_key_file": ""
  },
  "postgres": {
    "database_dsn": ""
  },
  "file_storage": {
    "file_storage_path": ""
  },
  "audit": {
    "audit_file": "",
    "audit_url": ""
  }
}`
	cfgPath := createTempJSONConfig(t, jsonContent)

	t.Setenv("JSON_CONFIG", cfgPath)

	cfg, err := Load([]string{}...)
	require.NoError(t, err)

	assert.Equal(t, ":8080", cfg.Server.ServerAddress)
	assert.Equal(t, "http://localhost:8080", cfg.Server.BaseURL)
}

func TestConfigLoad_Priority_FlagsOverEnvOverJSON(t *testing.T) {
	jsonContent := `{
  "server": {
    "server_address": ":8080",
    "base_url": "http://localhost:8080",
    "enable_https": false,
    "tls_cert_file": "/path/to/cert.pem",
    "tls_key_file": "/path/to/key.pem"
  },
  "postgres": {
    "database_dsn": "postgres://user:password@localhost:5432/dbname?sslmode=disable"
  },
  "file_storage": {
    "file_storage_path": "/tmp/short-url-db.json"
  },
  "audit": {
    "audit_file": "/var/log/audit.log",
    "audit_url": "http://localhost:9000/audit"
  }
}`
	cfgPath := createTempJSONConfig(t, jsonContent)

	args := []string{
		"--config", cfgPath,
		"-a", "flag:9090",
		"-b", "http://flag:9090",
	}

	t.Setenv("JSON_CONFIG", "")
	t.Setenv("SERVER_ADDRESS", "env:10000")
	t.Setenv("BASE_URL", "")
	t.Setenv("FILE_STORAGE_PATH", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("ENABLE_HTTPS", "")

	cfg, err := Load(args...)
	require.NoError(t, err)

	assert.Equal(t, "flag:9090", cfg.Server.ServerAddress)

	assert.Equal(t, "http://flag:9090", cfg.Server.BaseURL)

	assert.Equal(t, "/tmp/short-url-db.json", cfg.FileStorage.FileStoragePath)
	assert.Equal(t, "postgres://user:password@localhost:5432/dbname?sslmode=disable", cfg.Postgres.DatabaseDSN)
	assert.False(t, cfg.Server.EnableHTTPS)
}

func TestConfigLoad_InvalidJSON(t *testing.T) {
	t.Setenv("JSON_CONFIG", "")
	cfgPath := createTempJSONConfig(t, "{invalid-json")
	_, err := Load([]string{"-c", cfgPath}...)
	require.Error(t, err)
}
