package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/sandbox"
)

var (
	// ErrSandboxDisabled 未配置 SANDBOX_IMAGE 或 Stub 未实现。
	ErrSandboxDisabled = errors.New("service: sandbox is not available")
	// ErrInvalidArgument 参数不合法。
	ErrInvalidArgument = errors.New("service: invalid argument")
)

const (
	defaultSandboxRunTimeout = 10 * time.Second
	defaultSandboxRunMemory  = 256
	// sandboxRunHTTPBudget：须大于 sandbox 内「编译 + 运行」的 docker wait 上限，且不能用仅随请求取消的 Context，
	// 否则客户端断开或上游超时会在 create/cp/start 阶段直接失败并返回 500。
	sandboxRunHTTPBudget = defaultSandboxRunTimeout + 3*time.Minute
)

// RunSandboxCodeInput HTTP 沙箱运行入参：language 为 cpp 或 py。
type RunSandboxCodeInput struct {
	Language string
	Code     string
	Input    string
}

// RunSandboxCodeOutput 沙箱运行结果（与 sandbox.ProgramResult 对齐的 JSON 友好形态）。
type RunSandboxCodeOutput struct {
	Verdict        string `json:"verdict"`
	ExitCode       int    `json:"exit_code"`
	OOMKilled      bool   `json:"oom_killed"`
	KilledByUs     bool   `json:"killed_by_us"`
	Stdout         string `json:"stdout"`
	Stderr         string `json:"stderr"`
	CompileLog     string `json:"compile_log,omitempty"`
	WallTimeMs     int64  `json:"wall_time_ms"`               // 宿主机端到端（含 Docker + 编译 + 运行）
	CompileTimeMs  int64  `json:"compile_time_ms,omitempty"`  // 容器内编译墙钟；Python 为 0
	RunTimeMs      int64  `json:"run_time_ms"`                // 容器内仅运行段墙钟（与 SANDBOX_TIMEOUT 约束一致）
	InternalError  string `json:"internal_error,omitempty"`
}

// RunSandboxCode 在 Docker 沙箱中编译并运行用户代码。
func (a *App) RunSandboxCode(ctx context.Context, in RunSandboxCodeInput) (RunSandboxCodeOutput, error) {
	var out RunSandboxCodeOutput
	lang := strings.ToLower(strings.TrimSpace(in.Language))
	var sbLang sandbox.Language
	var entry string
	switch lang {
	case "cpp":
		sbLang = sandbox.LangCPP
		entry = "main.cpp"
	case "py", "python":
		sbLang = sandbox.LangPython
		entry = "main.py"
	default:
		return out, fmt.Errorf("%w: language must be cpp or py", ErrInvalidArgument)
	}
	if strings.TrimSpace(in.Code) == "" {
		return out, fmt.Errorf("%w: code is required", ErrInvalidArgument)
	}

	spec := sandbox.ProgramSpec{
		Lang:     sbLang,
		Entry:    entry,
		Stdin:    in.Input,
		Timeout:  defaultSandboxRunTimeout,
		MemoryMB: defaultSandboxRunMemory,
		Files: map[string][]byte{
			entry: []byte(in.Code),
		},
	}

	runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sandboxRunHTTPBudget)
	defer cancel()
	res, err := a.sbx.RunProgram(runCtx, spec)
	if err != nil {
		if errors.Is(err, sandbox.ErrNotImplemented) {
			return out, ErrSandboxDisabled
		}
		return out, err
	}

	out = RunSandboxCodeOutput{
		Verdict:       string(res.Verdict),
		ExitCode:      res.ExitCode,
		OOMKilled:     res.OOMKilled,
		KilledByUs:    res.KilledByUs,
		Stdout:        res.Stdout,
		Stderr:        res.Stderr,
		CompileLog:    res.CompileLog,
		WallTimeMs:    res.WallTime.Milliseconds(),
		CompileTimeMs: res.CompileWall.Milliseconds(),
		RunTimeMs:     res.RunWall.Milliseconds(),
		InternalError: res.InternalError,
	}
	return out, nil
}
