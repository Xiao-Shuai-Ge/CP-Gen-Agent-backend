package sandbox

import (
	"context"
	"errors"
	"time"
)

// ErrNotImplemented 占位实现尚未提供真实 Docker 隔离执行。
var ErrNotImplemented = errors.New("sandbox: not implemented")

// RunSpec 单次沙箱任务参数（后续与 Docker API/CLI 对齐）。
type RunSpec struct {
	Image       string
	Command     []string
	Timeout     time.Duration
	MemoryMB    int
	NetworkMode string // 建议默认 "none"
}

// RunResult 沙箱执行结果。
type RunResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// Sandbox 隔离执行不可信代码；业务层禁止绕过此接口直接 exec。
type Sandbox interface {
	Run(ctx context.Context, spec RunSpec) (RunResult, error)
}
