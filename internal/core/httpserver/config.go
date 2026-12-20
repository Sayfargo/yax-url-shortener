package httpserver

import (
	"flag"
	"fmt"

	"github.com/caarlos0/env/v11"
)

// Config содержит параметры конфигурации для запуска HTTP-сервера
// и формирования сокращенных ссылок.
type Config struct {
	// Addr — сетевой адрес и порт, на которых сервер будет слушать входящие HTTP-запросы.
	// Настраивается через короткий флаг -a или переменную окружения SERVER_ADDRESS.
	Addr string `env:"SERVER_ADDRESS"`

	// BaseURL — базовый адрес (префикс), используемый для формирования итоговых сокращенных ссылок.
	// Настраивается через короткий флаг -b или переменную окружения BASE_URL.
	BaseURL string `env:"BASE_URL"`

	// EnableHTTPS — флаг включения защищенного протокола HTTPS при запуске веб-сервера.
	// Настраивается через короткий флаг -s или переменную окружения ENABLE_HTTPS.
	EnableHTTPS bool `env:"ENABLE_HTTPS"`
	// CertFile - путь к файлу с TLS сертификатом.
	CertFile string `env:"TLS_CERT_FILE"`
	// KeyFile - путь к файлу с TLS ключом.
	KeyFile string `env:"TLS_KEY_FILE"`
	// TrustedSubnet - строковое представление бесклассовой адресации (CIDR)
	TrustedSubnet string `env:"TRUSTED_SUBNET"`
	// GRPCServerAddress - сетевой адрес и порт, на которых gRPC сервер будет слушать
	// входящие unary запросы от клиента. Настраивается через короткий флаг -ga
	// или переменную окружеия GRPC_SERVER_ADDRESS
	GRPCServerAddress string `env:"GRPC_SERVER_ADDRESS"`
}

// RegisterFlags связывает поля структуры [Config] с соответствующими флагами командной строки
// в переданном наборе [flag.FlagSet] и возвращает указатель на созданную конфигурацию.
//
// Для флагов установлены дефолтные значения:
//   - Флаг "-a": "localhost:8080"
//   - Флаг "-b": "http://localhost:8080"
//
// Метод осуществляет только привязку флагов. Их фактический разбор (fs.Parse) должен
// выполняться на более высоком уровне приложения (например, в пакете config).
func RegisterFlags(fs *flag.FlagSet) *Config {

	serverCfg := new(Config)

	fs.StringVar(
		&serverCfg.Addr,
		"a",
		"localhost:8080",
		"Server address",
	)

	fs.StringVar(
		&serverCfg.BaseURL,
		"b",
		"http://localhost:8080",
		"Base URL",
	)

	fs.BoolVar(
		&serverCfg.EnableHTTPS,
		"s",
		false,
		"Enable HTTPS",
	)

	fs.StringVar(
		&serverCfg.TrustedSubnet,
		"t",
		"",
		"Classless Inter-Domain Routing",
	)

	fs.StringVar(
		&serverCfg.GRPCServerAddress,
		"ga",
		"",
		"gRPC server address",
	)

	return serverCfg

}

// ParseEnv дополняет или перезаписывает текущие значения полей [Config]
// данными из переменных окружения SERVER_ADDRESS и BASE_URL, используя библиотеку [env.Parse].
//
// Возвращает обернутую ошибку, если разбор переменных окружения завершился неудачно.
func (c *Config) ParseEnv() error {
	if err := env.Parse(c); err != nil {
		return fmt.Errorf("failed to parse env: %w", err)
	}
	return nil
}
