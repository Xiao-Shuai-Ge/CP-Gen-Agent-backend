package repository

import (
	"fmt"
	"log/slog"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// OpenMySQL 使用 Gorm MySQL DSN 打开数据库；dsn 为空时返回 (nil, nil)。
// DSN 示例：user:pass@tcp(127.0.0.1:3306)/dbname?charset=utf8mb4&parseTime=True&loc=Local
// appLogLevel 为 slog.LevelDebug 时打开 Gorm SQL 日志，否则仅记录错误级别。
func OpenMySQL(dsn string, appLogLevel slog.Level) (*gorm.DB, error) {
	if dsn == "" {
		return nil, nil
	}
	gl := gormlogger.Error
	if appLogLevel == slog.LevelDebug {
		gl = gormlogger.Info
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gl),
	})
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}
	return db, nil
}
