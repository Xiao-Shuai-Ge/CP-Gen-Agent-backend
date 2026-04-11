package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/sandbox"
)

var (
	// ErrSandboxDisabled 未配置 SANDBOX_IMAGE 或 Stub 未实现。
	ErrSandboxDisabled = errors.New("service: sandbox is not available")
	// ErrInvalidArgument 参数不合法。
	ErrInvalidArgument = errors.New("service: invalid argument")
	// ErrArtifactsPersistenceDisabled 请求落盘但未配置 SANDBOX_ARTIFACTS_DIR。
	ErrArtifactsPersistenceDisabled = errors.New("service: sandbox artifacts directory not configured")
)

const (
	defaultSandboxRunTimeout = 10 * time.Second
	defaultSandboxRunMemory  = 256
	// sandboxRunHTTPBudget：须大于沙箱内「编译 + 运行」的 docker wait 上限，且不能用仅随请求取消的 Context，
	// 否则客户端断开或上游超时会在 create/cp/start 阶段直接失败并返回 500。
	sandboxRunHTTPBudget = defaultSandboxRunTimeout + 3*time.Minute

	maxSandboxCollectPaths = 200
	sandboxCollectMaxBytes = int64(2 << 20) // 与 sandbox 默认单文件读回上限一致
)

// RunSandboxCodeInput HTTP 沙箱运行入参：language 为 cpp 或 py。
type RunSandboxCodeInput struct {
	Language string
	Code     string
	Input    string
	// CollectRelPaths 非空时运行结束后从容器 /work 读取这些相对路径（如 data/1.in）。
	CollectRelPaths []string
	// ArtifactSubdir 非空时将收集到的文件写入 SANDBOX_ARTIFACTS_DIR 下该子目录（须同时提供 CollectRelPaths）。
	ArtifactSubdir string
}

// OutputFileMeta 描述容器内是否产出某路径及字节数（未产出为 SizeBytes=-1）。
type OutputFileMeta struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
}

// SavedFileMeta 已成功写入宿主机的收集产物。
type SavedFileMeta struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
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
	WallTimeMs     int64  `json:"wall_time_ms"`              // 宿主机端到端（含 Docker + 编译 + 运行）
	CompileTimeMs  int64  `json:"compile_time_ms,omitempty"` // 容器内编译墙钟；Python 为 0
	RunTimeMs      int64  `json:"run_time_ms"`               // 容器内仅运行段墙钟（与 SANDBOX_TIMEOUT 约束一致）
	InternalError  string `json:"internal_error,omitempty"`
	CollectedFiles []OutputFileMeta `json:"collected_files,omitempty"`
	SavedFiles     []SavedFileMeta  `json:"saved_files,omitempty"`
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

	collect, err := normalizeCollectRelPaths(in.CollectRelPaths)
	if err != nil {
		return out, err
	}
	artifactSub := strings.TrimSpace(in.ArtifactSubdir)
	if artifactSub != "" && len(collect) == 0 {
		return out, fmt.Errorf("%w: artifact_subdir requires non-empty collect_rel_paths", ErrInvalidArgument)
	}
	if artifactSub != "" && strings.TrimSpace(a.sandboxArtifactsDir) == "" {
		return out, ErrArtifactsPersistenceDisabled
	}
	if artifactSub != "" {
		if err := sandbox.CheckWorkRelPath(artifactSub); err != nil {
			return out, fmt.Errorf("%w: invalid artifact_subdir", ErrInvalidArgument)
		}
	}

	spec := sandbox.ProgramSpec{
		Lang:            sbLang,
		Entry:           entry,
		Stdin:           in.Input,
		Timeout:         defaultSandboxRunTimeout,
		MemoryMB:        defaultSandboxRunMemory,
		CollectRelPaths: collect,
		Files: map[string][]byte{
			entry: []byte(in.Code),
		},
	}
	if len(collect) > 0 {
		spec.MaxOutputBytes = sandboxCollectMaxBytes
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

	if len(collect) > 0 {
		out.CollectedFiles = make([]OutputFileMeta, 0, len(collect))
		for _, rel := range collect {
			meta := OutputFileMeta{Path: rel, SizeBytes: -1}
			if b, ok := res.OutputFiles[rel]; ok && b != nil {
				meta.SizeBytes = int64(len(b))
			}
			out.CollectedFiles = append(out.CollectedFiles, meta)
		}
	}

	if artifactSub != "" {
		saved, werr := persistSandboxArtifacts(a.sandboxArtifactsDir, artifactSub, collect, res.OutputFiles)
		if werr != nil {
			return out, werr
		}
		out.SavedFiles = saved
	}

	return out, nil
}

func normalizeCollectRelPaths(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			return nil, fmt.Errorf("%w: collect_rel_paths contains empty entry", ErrInvalidArgument)
		}
		if err := sandbox.CheckWorkRelPath(p); err != nil {
			return nil, fmt.Errorf("%w: invalid collect_rel_paths %q", ErrInvalidArgument, p)
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	if len(out) > maxSandboxCollectPaths {
		return nil, fmt.Errorf("%w: collect_rel_paths exceeds %d entries", ErrInvalidArgument, maxSandboxCollectPaths)
	}
	return out, nil
}

func persistSandboxArtifacts(root, subdir string, collect []string, output map[string][]byte) ([]SavedFileMeta, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("artifacts root abs: %w", err)
	}
	absBase, err := filepath.Abs(filepath.Join(absRoot, subdir))
	if err != nil {
		return nil, fmt.Errorf("artifacts base abs: %w", err)
	}
	if relToRoot, err := filepath.Rel(absRoot, absBase); err != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("%w: artifact_subdir escapes artifacts root", ErrInvalidArgument)
	}

	if err := os.MkdirAll(absBase, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir artifacts: %w", err)
	}

	var saved []SavedFileMeta
	for _, rel := range collect {
		b, ok := output[rel]
		if !ok || b == nil {
			continue
		}
		if int64(len(b)) > sandboxCollectMaxBytes {
			return nil, fmt.Errorf("%w: file %q exceeds max size", ErrInvalidArgument, rel)
		}
		if err := sandbox.CheckWorkRelPath(rel); err != nil {
			return nil, fmt.Errorf("%w: invalid collect path %q", ErrInvalidArgument, rel)
		}
		dest := filepath.Join(absBase, filepath.Clean("/"+rel)[1:])
		relFromBase, err := filepath.Rel(absBase, dest)
		if err != nil || relFromBase == ".." || strings.HasPrefix(relFromBase, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("%w: path escapes artifact_subdir", ErrInvalidArgument)
		}
		relFromRoot, err := filepath.Rel(absRoot, dest)
		if err != nil || relFromRoot == ".." || strings.HasPrefix(relFromRoot, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("%w: path escapes artifacts root", ErrInvalidArgument)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return nil, fmt.Errorf("mkdir parent: %w", err)
		}
		if err := os.WriteFile(dest, b, 0o644); err != nil {
			return nil, fmt.Errorf("write artifact: %w", err)
		}
		saved = append(saved, SavedFileMeta{Path: rel, SizeBytes: int64(len(b))})
	}
	return saved, nil
}
