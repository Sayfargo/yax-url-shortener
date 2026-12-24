// Package common предоставляет общие структуры конфигурации и вспомогательные функции
// для настройки транспортных серверов (HTTP и gRPC).
//
// Пакет является листовым (не зависит от других внутренних пакетов проекта), что позволяет
// безопасно переиспользовать единые параметры сети, безопасности (TLS) и контроля доступа
// между различными реализациями серверов без возникновения циклических зависимостей (import cycles).
package common

import (
	"flag"
	"fmt"

	"github.com/caarlos0/env/v11"
)

// CommonServerConfig содержит общие сетевые и security-параметры,
// разделяемые между HTTP- и gRPC-серверами.
type CommonServerConfig struct {
	// BaseURL — базовый адрес (префикс), используемый для формирования итоговых сокращенных ссылок.
	// Настраивается через короткий флаг -b или переменную окружения BASE_URL.
	BaseURL string `env:"BASE_URL"`

	// EnableHTTPS — флаг включения защищенного протокола HTTPS/TLS при запуске сервера.
	// Настраивается через короткий флаг -s или переменную окружения ENABLE_HTTPS.
	EnableHTTPS bool `env:"ENABLE_HTTPS"`

	// CertFile — путь к файлу с TLS-сертификатом.
	// Настраивается через переменную окружения TLS_CERT_FILE.
	CertFile string `env:"TLS_CERT_FILE"`

	// KeyFile — путь к файлу с TLS-ключом.
	// Настраивается через переменную окружения TLS_KEY_FILE.
	KeyFile string `env:"TLS_KEY_FILE"`

	// TrustedSubnet — строковое представление доверенной подсети в формате бесклассовой адресации (CIDR).
	// Настраивается через короткий флаг -t или переменную окружения TRUSTED_SUBNET.
	TrustedSubnet string `env:"TRUSTED_SUBNET"`
}

// RegisterFlags связывает поля структуры [CommonServerConfig] с соответствующими флагами командной строки
// в переданном наборе [flag.FlagSet] и возвращает указатель на созданную конфигурацию.
//
// Функция осуществляет только регистрацию флагов. Их фактический разбор ([flag.FlagSet.Parse])
// должен выполняться на более высоком уровне приложения (например, в пакете config).
func RegisterFlags(fs *flag.FlagSet) *CommonServerConfig {
	commonSrvCfg := new(CommonServerConfig)

	fs.StringVar(
		&commonSrvCfg.BaseURL,
		"b",
		"http://localhost:8080",
		"Base URL",
	)
	fs.BoolVar(
		&commonSrvCfg.EnableHTTPS,
		"s",
		false,
		"Enable HTTPS",
	)
	fs.StringVar(
		&commonSrvCfg.TrustedSubnet,
		"t",
		"",
		"Classless Inter-Domain Routing",
	)

	return commonSrvCfg
}

// ParseEnv дополняет или перезаписывает текущие значения полей [CommonServerConfig]
// данными из переменных окружения, используя библиотеку [env.Parse].
//
// Возвращает обернутую ошибку, если разбор переменных окружения завершился неудачно.
func (c *CommonServerConfig) ParseEnv() error {
	if err := env.Parse(c); err != nil {
		return fmt.Errorf("failed to parse env: %w", err)
	}
	return nil
}
