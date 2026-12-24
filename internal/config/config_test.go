package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Sayfargo/yax-url-shortener/internal/core/db/postgres"
	"github.com/Sayfargo/yax-url-shortener/internal/core/filestorage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfig_StorageType(t *testing.T) {
	tests := []struct {
		name string
		cfg  *Config
		want StorageType
	}{
		{
			name: "StorageTypeDB",
			cfg: &Config{
				DB:          &postgres.Config{DBDsn: "postgres://localhost:5432/db"},
				FileStorage: &filestorage.Config{FilePath: "/tmp/storage.json"},
			},
			want: StorageTypeDB,
		},
		{
			name: "StorageTypeFile",
			cfg: &Config{
				DB:          &postgres.Config{DBDsn: ""},
				FileStorage: &filestorage.Config{FilePath: "/tmp/storage.json"},
			},
			want: StorageTypeFile,
		},
		{
			name: "StorageTypeMemory",
			cfg: &Config{
				DB:          &postgres.Config{DBDsn: ""},
				FileStorage: &filestorage.Config{FilePath: ""},
			},
			want: StorageTypeMemory,
		},
		{
			name: "StorageTypeMemory",
			cfg: &Config{
				DB:          nil,
				FileStorage: nil,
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

	expectedHTTPAddr := "localhost:9090"
	expectedGRPCAddr := "localhost:44044"
	expectedbaseURL := "http://localhost:9090"
	expectedDsn := "postgres://user:pass@localhost:5432/db"
	expectedFileStoragePath := "./urls.json"
	expectedAuditFile := "./audit.log"
	expectedAuditURL := "http://localhost:8081/audit"
	expectedTrustedSubnet := "192.168.1.0/24"

	t.Setenv("SERVER_ADDRESS", "")
	t.Setenv("GRPC_SERVER_ADDRESS", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("FILE_STORAGE_PATH", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("AUDIT_FILE", "")
	t.Setenv("AUDIT_URL", "")
	t.Setenv("TRUSTED_SUBNET", "")

	args := []string{
		"-a", expectedHTTPAddr,
		"-ga", expectedGRPCAddr,
		"-b", expectedbaseURL,
		"-t", expectedTrustedSubnet,
		"-d", expectedDsn,
		"-f", expectedFileStoragePath,
		"--audit-file", expectedAuditFile,
		"--audit-url", expectedAuditURL,
	}
	config, err := Load(args)
	require.NoError(t, err)

	assert.Equal(t, expectedHTTPAddr, config.HTTPServer.Addr)
	assert.Equal(t, expectedGRPCAddr, config.GRPCServer.Addr)
	assert.Equal(t, expectedbaseURL, config.Common.BaseURL)
	assert.Equal(t, expectedTrustedSubnet, config.Common.TrustedSubnet)
	assert.Equal(t, expectedDsn, config.DB.DBDsn)
	assert.Equal(t, expectedFileStoragePath, config.FileStorage.FilePath)
	assert.Equal(t, expectedAuditFile, config.Audit.File)
	assert.Equal(t, expectedAuditURL, config.Audit.URL)

}

func TestConfigLoad_WithEnv(t *testing.T) {

	expectedHTTPAddr := "localhost:9090"
	expectedGRPCAddr := "localhost:44044"
	expectedbaseURL := "http://localhost:9090"
	expectedDsn := "postgres://user:pass@localhost:5432/db"
	expectedFileStoragePath := "./urls.json"
	expectedAuditFile := "./audit.log"
	expectedAuditURL := "http://localhost:8081/audit"
	expectedTrustedSubnet := "192.168.1.0/24"

	t.Setenv("SERVER_ADDRESS", expectedHTTPAddr)
	t.Setenv("GRPC_SERVER_ADDRESS", expectedGRPCAddr)
	t.Setenv("BASE_URL", expectedbaseURL)
	t.Setenv("DATABASE_DSN", expectedDsn)
	t.Setenv("FILE_STORAGE_PATH", expectedFileStoragePath)
	t.Setenv("AUDIT_FILE", expectedAuditFile)
	t.Setenv("AUDIT_URL", expectedAuditURL)
	t.Setenv("TRUSTED_SUBNET", expectedTrustedSubnet)

	args := []string{}
	config, err := Load(args)
	require.NoError(t, err)

	assert.Equal(t, expectedHTTPAddr, config.HTTPServer.Addr)
	assert.Equal(t, expectedGRPCAddr, config.GRPCServer.Addr)
	assert.Equal(t, expectedbaseURL, config.Common.BaseURL)
	assert.Equal(t, expectedTrustedSubnet, config.Common.TrustedSubnet)
	assert.Equal(t, expectedDsn, config.DB.DBDsn)
	assert.Equal(t, expectedFileStoragePath, config.FileStorage.FilePath)
	assert.Equal(t, expectedAuditFile, config.Audit.File)
	assert.Equal(t, expectedAuditURL, config.Audit.URL)

}

func TestConfigLoad_WithDefaultParams(t *testing.T) {
	expectedHTTPAddr := "localhost:8080"
	expectedGRPCAddr := "localhost:9090"
	expectedbaseURL := "http://localhost:8080"
	expectedDsn := ""
	expectedBaseFileStoragePath := ""
	expectedAuditFile := ""
	expectedAuditURL := ""

	t.Setenv("SERVER_ADDRESS", "")
	t.Setenv("GRPC_SERVER_ADDRESS", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("FILE_STORAGE_PATH", "")
	t.Setenv("AUDIT_FILE", "")
	t.Setenv("AUDIT_URL", "")

	args := []string{}

	config, err := Load(args)
	require.NoError(t, err)

	assert.Equal(t, expectedHTTPAddr, config.HTTPServer.Addr)
	assert.Equal(t, expectedGRPCAddr, config.GRPCServer.Addr)
	assert.Equal(t, expectedbaseURL, config.Common.BaseURL)
	assert.Equal(t, expectedDsn, config.DB.DBDsn)
	assert.Equal(t, expectedBaseFileStoragePath, config.FileStorage.FilePath)
	assert.Equal(t, expectedAuditFile, config.Audit.File)
	assert.Equal(t, expectedAuditURL, config.Audit.URL)
}

func createTempJSONConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	err := os.WriteFile(path, []byte(content), 0600)
	require.NoError(t, err)
	return path
}

func TestConfigLoad_WithJSONOnly(t *testing.T) {
	t.Setenv("CONFIG", "")
	t.Setenv("SERVER_ADDRESS", "")
	t.Setenv("GRPC_SERVER_ADDRESS", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("FILE_STORAGE_PATH", "")
	t.Setenv("ENABLE_HTTPS", "")
	t.Setenv("TRUSTED_SUBNET", "")

	jsonContent := `{
		"http_server_address": "localhost:7070",
		"grpc_server_address": "localhost:44044",
		"base_url": "http://localhost:7070",
		"file_storage_path": "/tmp/json_urls.db",
		"database_dsn": "postgres://json:pass@localhost:5432/db",
		"enable_https": true,
		"trusted_subnet": "192.168.1.0/24"
	}`
	cfgPath := createTempJSONConfig(t, jsonContent)

	cfg, err := Load([]string{"-c", cfgPath})
	require.NoError(t, err)

	assert.Equal(t, "localhost:7070", cfg.HTTPServer.Addr)
	assert.Equal(t, "localhost:44044", cfg.GRPCServer.Addr)
	assert.Equal(t, "http://localhost:7070", cfg.Common.BaseURL)
	assert.Equal(t, "192.168.1.0/24", cfg.Common.TrustedSubnet)
	assert.Equal(t, "/tmp/json_urls.db", cfg.FileStorage.FilePath)
	assert.Equal(t, "postgres://json:pass@localhost:5432/db", cfg.DB.DBDsn)
	assert.True(t, cfg.Common.EnableHTTPS)
}

func TestConfigLoad_JSONPathFromEnv(t *testing.T) {
	t.Setenv("SERVER_ADDRESS", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("FILE_STORAGE_PATH", "")

	jsonContent := `{"http_server_address": "localhost:7777"}`
	cfgPath := createTempJSONConfig(t, jsonContent)

	t.Setenv("JSON_CONFIG", cfgPath)

	cfg, err := Load([]string{})
	require.NoError(t, err)

	assert.Equal(t, "localhost:7777", cfg.HTTPServer.Addr)
	assert.Equal(t, "http://localhost:8080", cfg.Common.BaseURL)
}

func TestConfigLoad_Priority_EnvOverFlagsOverJSON(t *testing.T) {
	jsonContent := `{
		"http_server_address": "json:8080",
		"grpc_server_address": "json:44044",
		"base_url": "http://json:8080",
		"file_storage_path": "/json/storage.db",
		"database_dsn": "postgres://json:5432/db",
		"enable_https": true,
		"trusted_subnet": "192.168.1.0/24"
	}`
	cfgPath := createTempJSONConfig(t, jsonContent)

	args := []string{
		"--config", cfgPath,
		"-a", "flag:9090",
		"-ga", "flag:9092",
		"-b", "http://flag:9090",
		"-t", "192.168.2.0/24",
	}

	t.Setenv("JSON_CONFIG", "")
	t.Setenv("SERVER_ADDRESS", "env:10000")
	t.Setenv("BASE_URL", "")
	t.Setenv("TRUSTED_SUBNET", "192.168.3.0/24")
	t.Setenv("GRPC_SERVER_ADDRESS", "env:9090")
	t.Setenv("FILE_STORAGE_PATH", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("ENABLE_HTTPS", "")

	cfg, err := Load(args)
	require.NoError(t, err)

	assert.Equal(t, "env:10000", cfg.HTTPServer.Addr)
	assert.Equal(t, "env:9090", cfg.GRPCServer.Addr)
	assert.Equal(t, "http://flag:9090", cfg.Common.BaseURL)

	assert.Equal(t, "/json/storage.db", cfg.FileStorage.FilePath)
	assert.Equal(t, "postgres://json:5432/db", cfg.DB.DBDsn)
	assert.Equal(t, "192.168.3.0/24", cfg.Common.TrustedSubnet)
	assert.True(t, cfg.Common.EnableHTTPS)
}

func TestConfigLoad_InvalidJSON(t *testing.T) {
	t.Setenv("JSON_CONFIG", "")
	cfgPath := createTempJSONConfig(t, `{"http_server_address": 12345}`)

	_, err := Load([]string{"-c", cfgPath})
	require.Error(t, err)
}
