package repository

import (
	"fmt"

	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/domain"
	"gorm.io/gorm"
)

// Migrate 在进程启动时执行一次；db 为 nil 时跳过。
func Migrate(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	if err := db.AutoMigrate(&domain.Problem{}); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	return nil
}
