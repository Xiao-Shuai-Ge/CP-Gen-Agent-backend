package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/domain"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/repository"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/sandbox"
)

// App 应用用例层；不依赖 Gin。
type App struct {
	log                 *slog.Logger
	problems            repository.ProblemStore
	sbx                 sandbox.Sandbox
	sandboxArtifactsDir string // 空表示禁止落盘（见 SANDBOX_ARTIFACTS_DIR）
}

func New(log *slog.Logger, problems repository.ProblemStore, sbx sandbox.Sandbox, sandboxArtifactsDir string) *App {
	if log == nil {
		log = slog.Default()
	}
	return &App{log: log, problems: problems, sbx: sbx, sandboxArtifactsDir: sandboxArtifactsDir}
}

// HealthStatus 健康检查聚合视图。
type HealthStatus struct {
	Status   string `json:"status"`
	Database string `json:"database"`
}

func (a *App) Health(ctx context.Context) HealthStatus {
	db := "unavailable"
	if a.problems != nil {
		if err := a.problems.Ping(ctx); err != nil {
			if errors.Is(err, repository.ErrUnavailable) {
				db = "unavailable"
			} else {
				db = "error"
			}
		} else {
			db = "up"
		}
	}
	st := "ok"
	if db == "error" {
		st = "degraded"
	}
	return HealthStatus{Status: st, Database: db}
}

// CreateProblemInput 创建题目草稿入参。
type CreateProblemInput struct {
	Title string
	Brief string
}

func (a *App) CreateProblem(ctx context.Context, in CreateProblemInput) (*domain.Problem, error) {
	if a.problems == nil {
		return nil, repository.ErrUnavailable
	}
	p := &domain.Problem{Title: in.Title, Brief: in.Brief}
	if err := a.problems.Create(ctx, p); err != nil {
		if errors.Is(err, repository.ErrUnavailable) {
			return nil, err
		}
		return nil, fmt.Errorf("create problem: %w", err)
	}
	return p, nil
}

// Sandbox 供后续数据构造/验解/评测节点注入工具时使用。
func (a *App) Sandbox() sandbox.Sandbox {
	return a.sbx
}
