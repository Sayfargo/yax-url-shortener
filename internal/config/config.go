// Package config объединяет конфигурационные структуры всех подсистем приложения
// (сервера, базы данных, файлового хранилища и аудита) и предоставляет
// единую точку инициализации параметров.
package config

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/Sayfargo/yax-url-shortener/internal/audit"
	"github.com/Sayfargo/yax-url-shortener/internal/core/common"
	"github.com/Sayfargo/yax-url-shortener/internal/core/db/postgres"
	"github.com/Sayfargo/yax-url-shortener/internal/core/filestorage"
	"github.com/Sayfargo/yax-url-shortener/internal/core/grpcserver"
	"github.com/Sayfargo/yax-url-shortener/internal/core/httpserver"
)

// StorageType определяет стратегию (тип) используемого хранилища данных.
type StorageType string

const (
	// StorageTypeDB указывает на использование реляционной базы данных PostgreSQL.
	StorageTypeDB StorageType = "database"
	// StorageTypeFile указывает на сохранение данных в локальном файле.
	StorageTypeFile StorageType = "file"
	// StorageTypeMemory указывает на работу в оперативной памяти (in-memory) без сохранения состояния.
	StorageTypeMemory StorageType = "memory"
)

// Config представляет глобальную конфигурацию всего приложения,
// агрегирующую настройки отдельных независимых модулей.
type Config struct {
	Common *common.CommonServerConfig
	// Server содержит параметры конфигурации HTTP-сервера.
	HTTPServer *httpserver.Config
	// GRPCServer содержит параметры конфигурации gRPC-сервера
	GRPCServer *grpcserver.Config
	// DB содержит параметры подключения к PostgreSQL.
	DB *postgres.Config
	// FileStorage содержит настройки путей для файлового сохранения.
	FileStorage *filestorage.Config
	// Audit содержит настройки адресов и файлов для системы логирования аудита.
	Audit *audit.Config
}

type parser interface {
	ParseEnv() error
}

// Load выполняет сборку конфигурации всего приложения на основе переданных аргументов командной строки [args].
//
// Процесс инициализации параметров происходит в три этапа (в порядке возрастания приоритета):
//  1. Регистрируются и разбираются флаги командной строки [args] для всех подсистем, включая путь к JSON-файлу (-c / -config).
//  2. Если путь к JSON-конфигу задан (с учётом переопределения через переменную окружения JSON_CONFIG) и файл существует,
//     из него загружаются значения для параметров, которые не были явно переданы через флаги.
//  3. Поля структур дополняются или перезаписываются значениями из соответствующих переменных окружения.
//
// Итоговый приоритет источников (от высшего к низшему):
// переменные окружения -> флаги командной строки -> JSON-конфигурация -> значения по умолчанию.
//
// Возвращает ошибку, если разбор флагов, чтение/разбор JSON-файла (кроме случая его отсутствия)
// или разбор переменных окружения завершились со сбоем.
func Load(args []string) (*Config, error) {

	fs := flag.NewFlagSet("config", flag.ContinueOnError)

	commonConfig := common.RegisterFlags(fs)
	serverConfig := httpserver.RegisterFlags(fs)
	grpcServerConfig := grpcserver.RegisterFlags(fs)
	dbConfig := postgres.RegisterFlags(fs)
	fileStorageConfig := filestorage.RegisterFlags(fs)
	auditConfig := audit.RegisterFlags(fs)

	var configPath string
	fs.StringVar(&configPath, "config", "config.json", "path to JSON config file")
	fs.StringVar(&configPath, "c", "config.json", "path to JSON config file (shorthand)")

	if err := fs.Parse(args); err != nil {
		return nil, fmt.Errorf("failed to parse flags: %w", err)
	}

	if envPath, ok := os.LookupEnv("JSON_CONFIG"); ok && envPath != "" {
		configPath = envPath
	}

	config := &Config{
		Common:      commonConfig,
		HTTPServer:  serverConfig,
		GRPCServer:  grpcServerConfig,
		DB:          dbConfig,
		FileStorage: fileStorageConfig,
		Audit:       auditConfig,
	}

	if configPath != "" {
		if err := loadFromJSON(configPath, config, fs); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				slog.Warn(
					"json config file not found, copy config.example.json to config.json or use env/flags",
					slog.String("path", configPath),
				)
			} else {
				return nil, fmt.Errorf("failed to load json config: %w", err)
			}
		}
	}

	for _, p := range []parser{
		commonConfig,
		serverConfig,
		grpcServerConfig,
		dbConfig,
		fileStorageConfig,
		auditConfig,
	} {
		if err := p.ParseEnv(); err != nil {
			return nil, fmt.Errorf("failed to parse env: %w", err)
		}
	}

	return config, nil
}

// StorageType динамически вычисляет и возвращает целевой [StorageType]
// на основе заполненных параметров конфигурации.
func (c *Config) StorageType() StorageType {

	if c.DB != nil && c.DB.DBDsn != "" {
		return StorageTypeDB
	}

	if c.FileStorage != nil && c.FileStorage.FilePath != "" {
		return StorageTypeFile
	}

	return StorageTypeMemory

}
