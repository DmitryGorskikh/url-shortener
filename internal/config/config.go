package config

import (
	"flag"
	"os"
)

type Config struct {
	ServerAddress string // -a: адрес запуска HTTP-сервера
	BaseURL       string // -b: базовый адрес для коротких ссылок
}

func Parse() *Config {
	cfg := &Config{}
 
	flag.StringVar(&cfg.ServerAddress, "a", "localhost:8080", "адрес запуска HTTP-сервера")
	flag.StringVar(&cfg.BaseURL, "b", "http://localhost:8080", "базовый адрес сокращённого URL")
	flag.Parse()

	if v := os.Getenv("SERVER_ADDRESS"); v != "" {
		cfg.ServerAddress = v
	}
	if v := os.Getenv("BASE_URL"); v != "" {
		cfg.BaseURL = v
	}
 
	return cfg
}