package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config 从环境变量加载；敏感项不入代码库。
//
// 配置导入方式：
//  1. 导出环境变量（HTTP_ADDR、DATABASE_DSN、LOG_LEVEL 等）后启动进程；
//  2. 或在 backend 目录放置 .env（勿提交），启动时 Load() 会尝试 godotenv.Load() 将其载入环境。
//
// LOG_LEVEL：debug / info / warn / warning / error（不区分大小写，非法值按 info）。
//
// MySQL DATABASE_DSN 示例：
//
//	cpuser:cppass@tcp(127.0.0.1:3306)/cpagent?charset=utf8mb4&parseTime=True&loc=Local
type Config struct {
	HTTPAddr    string
	DatabaseDSN string
	LogLevel    string

	// SandboxImage 非空时启用 Docker 沙箱（需本机或挂载 docker.sock 后可用 docker CLI）。
	SandboxImage         string
	SandboxMaxConcurrent int64
	// SandboxArtifactsDir 非空时允许将 RunSandbox 收集的产物写入该宿主机目录下的 artifact_subdir（建议挂载卷持久化）。
	SandboxArtifactsDir string
}

func Load() Config {
	_ = godotenv.Load()

	return Config{
		HTTPAddr:             getEnv("HTTP_ADDR", ":8080"),
		DatabaseDSN:          getEnv("DATABASE_DSN", ""),
		LogLevel:             getEnv("LOG_LEVEL", "info"),
		SandboxImage:         getEnv("SANDBOX_IMAGE", ""),
		SandboxMaxConcurrent: getEnvInt64("SANDBOX_MAX_CONCURRENT", 8),
		SandboxArtifactsDir:  strings.TrimSpace(getEnv("SANDBOX_ARTIFACTS_DIR", "")),
	}
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt64(key string, def int64) int64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return def
	}
	return n
}

// SlogLevel 将 LOG_LEVEL 字符串映射为 slog 级别；无法识别时返回 Info。
func SlogLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	case "info", "":
		return slog.LevelInfo
	default:
		return slog.LevelInfo
	}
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
