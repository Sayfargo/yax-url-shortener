package viperconfig

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

type (
	Config struct {
		Server      Server      `mapstructure:"server"`
		Postgres    PostgreSQL  `mapstructure:"postgres"`
		FileStorage FileStorage `mapstructure:"file_storage"`
		Audit       Audit       `mapstructure:"audit"`
	}
	Server struct {
		ServerAddress string `mapstructure:"server_address"`
		BaseURL       string `mapstructure:"base_url"`
		EnableHTTPS   bool   `mapstructure:"enable_https"`
		TLSCertFile   string `mapstructure:"tls_cert_file"`
		TLSKeyFile    string `mapstructure:"tls_key_file"`
	}
	PostgreSQL struct {
		DatabaseDSN string `mapstructure:"database_dsn"`
	}
	FileStorage struct {
		FileStoragePath string `mapstructure:"file_storage_path"`
	}
	Audit struct {
		AuditFile string `mapstructure:"audit_file"`
		AuditURL  string `mapstructure:"audit_url"`
	}
)

type StorageType string

const (
	StorageTypeDB     StorageType = "database"
	StorageTypeFile   StorageType = "file"
	StorageTypeMemory StorageType = "memory"
)

const (
	envServerAddress   = "SERVER_ADDRESS"
	envBaseURL         = "BASE_URL"
	envEnableHTTPS     = "ENABLE_HTTPS"
	envTLSCertFile     = "TLS_CERT_FILE"
	envTLSKeyFile      = "TLS_KEY_FILE"
	envDatabaseDSN     = "DATABASE_DSN"
	envFileStoragePath = "FILE_STORAGE_PATH"
	envAuditFile       = "AUDIT_FILE"
	envAuditURL        = "AUDIT_URL"
)

func Load(args ...string) (*Config, error) {
	v := viper.New()
	cfg := &Config{}
	pfs := pflag.NewFlagSet("service configuration", pflag.ContinueOnError)
	pfs.StringP("server-address", "a", "localhost:8080", "Server address")
	pfs.StringP("base-url", "b", "http://localhost:8080", "Base URL")
	pfs.BoolP("enable-https", "s", false, "Enable HTTPS")
	pfs.StringP("database-dsn", "d", "", "Database URL")
	pfs.StringP("file-path", "f", "", "File storage path")
	pfs.String("audit-file", "", "Audit file path")
	pfs.String("audit-url", "", "Audit URL")

	var configPath string
	pfs.StringVarP(&configPath, "config", "c", "config.json", "path to JSON config file")

	if err := pfs.Parse(args); err != nil {
		return nil, fmt.Errorf("parse flags: %w", err)
	}

	if !pfs.Changed("config") {
		if envPath, ok := os.LookupEnv("JSON_CONFIG"); ok && envPath != "" {
			configPath = envPath
		}

	}

	v.SetConfigFile(configPath)
	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if errors.As(err, &notFound) || errors.Is(err, os.ErrNotExist) {
			slog.Warn(
				"json config file not found, copy config.example.json to config.json or use env/flags",
				slog.String("path", configPath),
			)
		} else {
			return nil, fmt.Errorf("load json config: %w", err)
		}
	}

	if err := v.BindPFlag("server.server_address", pfs.Lookup("server-address")); err != nil {
		return nil, fmt.Errorf("bind flag: %w", err)
	}
	if err := v.BindPFlag("server.base_url", pfs.Lookup("base-url")); err != nil {
		return nil, fmt.Errorf("bind flag: %w", err)
	}
	if err := v.BindPFlag("server.enable_https", pfs.Lookup("enable-https")); err != nil {
		return nil, fmt.Errorf("bind flag: %w", err)
	}
	if err := v.BindPFlag("postgres.database_dsn", pfs.Lookup("database-dsn")); err != nil {
		return nil, fmt.Errorf("bind flag: %w", err)
	}
	if err := v.BindPFlag("file_storage.file_storage_path", pfs.Lookup("file-path")); err != nil {
		return nil, fmt.Errorf("bind flag: %w", err)
	}
	if err := v.BindPFlag("audit.audit_file", pfs.Lookup("audit-file")); err != nil {
		return nil, fmt.Errorf("bind flag: %w", err)
	}
	if err := v.BindPFlag("audit.audit_url", pfs.Lookup("audit-url")); err != nil {
		return nil, fmt.Errorf("bind flag: %w", err)
	}

	v.BindEnv("server.server_address", envServerAddress)
	v.BindEnv("server.base_url", envBaseURL)
	v.BindEnv("server.enable_https", envEnableHTTPS)
	v.BindEnv("server.tls_cert_file", envTLSCertFile)
	v.BindEnv("server.tls_key_file", envTLSKeyFile)
	v.BindEnv("postgres.database_dsn", envDatabaseDSN)
	v.BindEnv("file_storage.file_storage_path", envFileStoragePath)
	v.BindEnv("audit.audit_file", envAuditFile)
	v.BindEnv("audit.audit_url", envAuditURL)

	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("viper unmarshal: %w", err)
	}
	return cfg, nil
}

func (c *Config) StorageType() StorageType {
	if c.Postgres.DatabaseDSN != "" {
		return StorageTypeDB
	}
	if c.FileStorage.FileStoragePath != "" {
		return StorageTypeFile
	}
	return StorageTypeMemory
}
