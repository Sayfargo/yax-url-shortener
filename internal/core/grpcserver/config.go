package grpcserver

import (
	"flag"
	"fmt"

	"github.com/caarlos0/env/v11"
)

// Config содержит параметры конфигурации для запуска gRPC сервера
// и формирования сокращенных ссылок.
type Config struct {
	// Addr — сетевой адрес и порт, на которых сервер будет слушать входящие запросы.
	// Настраивается через короткий флаг -ga или переменную окружения GRPC_SERVER_ADDRESS.
	Addr string `env:"GRPC_SERVER_ADDRESS"`
}

// RegisterFlags связывает поля структуры [Config] с соответствующими флагами командной строки
// в переданном наборе [flag.FlagSet] и возвращает указатель на созданную конфигурацию.
//
// Для флагов установлены дефолтные значения:
//   - Флаг "-ga": "localhost:9090"
//
// Метод осуществляет только привязку флагов. Их фактический разбор (fs.Parse) должен
// выполняться на более высоком уровне приложения (например, в пакете config).
func RegisterFlags(fs *flag.FlagSet) *Config {

	httpServerCfg := new(Config)

	fs.StringVar(
		&httpServerCfg.Addr,
		"ga",
		"localhost:9090",
		"Server address",
	)

	return httpServerCfg

}

// ParseEnv дополняет или перезаписывает текущие значения полей [Config]
// данными из переменных окружения, используя библиотеку [env.Parse].
//
// Возвращает обернутую ошибку, если разбор переменных окружения завершился неудачно.
func (c *Config) ParseEnv() error {
	if err := env.Parse(c); err != nil {
		return fmt.Errorf("failed to parse env: %w", err)
	}
	return nil
}
