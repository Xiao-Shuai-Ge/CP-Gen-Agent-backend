package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/domain"
	"gorm.io/gorm"
)

// ErrUnavailable 未配置数据库或仓储未就绪。
var ErrUnavailable = errors.New("repository unavailable")

// ProblemStore 题目持久化端口。
type ProblemStore interface {
	Create(ctx context.Context, p *domain.Problem) error
	Ping(ctx context.Context) error
}

// GormProblemStore 基于 Gorm 的实现；db 为 nil 时所有操作返回 ErrUnavailable。
type GormProblemStore struct {
	db *gorm.DB
}

func NewGormProblemStore(db *gorm.DB) *GormProblemStore {
	return &GormProblemStore{db: db}
}

func (s *GormProblemStore) Ping(ctx context.Context) error {
	if s.db == nil {
		return ErrUnavailable
	}
	sqlDB, err := s.db.DB()
	if err != nil {
		return fmt.Errorf("get sql db: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("ping: %w", err)
	}
	return nil
}

func (s *GormProblemStore) Create(ctx context.Context, p *domain.Problem) error {
	if s.db == nil {
		return ErrUnavailable
	}
	if err := s.db.WithContext(ctx).Create(p).Error; err != nil {
		return fmt.Errorf("create problem: %w", err)
	}
	return nil
}
