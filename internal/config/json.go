package config

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

type fileConfig struct {
	ServerAddress     *string `json:"server_address"`
	GRPCServerAddress *string `json:"grpc_server_address"`
	BaseURL           *string `json:"base_url"`
	FileStoragePath   *string `json:"file_storage_path"`
	DatabaseDSN       *string `json:"database_dsn"`
	EnableHTTPS       *bool   `json:"enable_https"`
	AuditFile         *string `json:"audit_file"`
	AuditURL          *string `json:"audit_url"`
	TrustedSubnet     *string `json:"trusted_subnet"`
}

func loadFromJSON(path string, cfg *Config, fs *flag.FlagSet) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}

	var fcfg fileConfig
	if err := json.Unmarshal(data, &fcfg); err != nil {
		return fmt.Errorf("unmarshal json: %w", err)
	}

	explicitFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		explicitFlags[f.Name] = true
	})

	if fcfg.ServerAddress != nil && !explicitFlags["a"] {
		cfg.Server.Addr = *fcfg.ServerAddress
	}
	if fcfg.GRPCServerAddress != nil && !explicitFlags["ga"] {
		cfg.Server.GRPCServerAddress = *fcfg.GRPCServerAddress
	}
	if fcfg.BaseURL != nil && !explicitFlags["b"] {
		cfg.Server.BaseURL = *fcfg.BaseURL
	}
	if fcfg.EnableHTTPS != nil && !explicitFlags["s"] {
		cfg.Server.EnableHTTPS = *fcfg.EnableHTTPS
	}
	if fcfg.FileStoragePath != nil && !explicitFlags["f"] {
		cfg.FileStorage.FilePath = *fcfg.FileStoragePath
	}
	if fcfg.DatabaseDSN != nil && !explicitFlags["d"] {
		cfg.DB.DBDsn = *fcfg.DatabaseDSN
	}
	if fcfg.AuditFile != nil && !explicitFlags["audit-file"] {
		cfg.Audit.File = *fcfg.AuditFile
	}
	if fcfg.AuditURL != nil && !explicitFlags["audit-url"] {
		cfg.Audit.URL = *fcfg.AuditURL
	}
	if fcfg.TrustedSubnet != nil && !explicitFlags["t"] {
		cfg.Server.TrustedSubnet = *fcfg.TrustedSubnet
	}

	return nil
}
