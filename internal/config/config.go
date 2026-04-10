package config

import (
	"os"
	"strconv"
)

// Config 从环境变量加载；敏感项不入代码库。
type Config struct {
	HTTPAddr    string
	DatabaseDSN string
	LogLevel    string
}

func Load() Config {
	return Config{
		HTTPAddr:    getEnv("HTTP_ADDR", ":8080"),
		DatabaseDSN: os.Getenv("DATABASE_DSN"),
		LogLevel:    getEnv("LOG_LEVEL", "info"),
	}
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// ParseBoolEnv 供后续特性开关使用。
func ParseBoolEnv(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
