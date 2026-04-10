package sandbox

import (
	"context"
	"errors"
	"time"
)

// ErrNotImplemented 占位实现尚未提供真实 Docker 隔离执行。
var ErrNotImplemented = errors.New("sandbox: not implemented")

// Verdict 程序运行或判题语义结果（WA 需对比期望输出；沙箱层在提供 ExpectedStdout 时给出）。
type Verdict string

const (
	VerdictAC  Verdict = "AC"  // 成功；若提供期望输出则一致
	VerdictCE  Verdict = "CE"  // 编译失败（C++）
	VerdictRE  Verdict = "RE"  // 运行时错误（非 0 退出且非 TLE/MLE）
	VerdictTLE Verdict = "TLE" // 超时（GNU timeout 124 或上下文取消）
	VerdictMLE Verdict = "MLE" // 内存超限（OOMKilled 等）
	VerdictWA  Verdict = "WA"  // 输出与期望不一致（程序可能 exit 0）
	VerdictSE  Verdict = "SE"  // 安全/参数/内部错误
)

// Language 受支持的语言。
type Language string

const (
	LangCPP    Language = "cpp"
	LangPython Language = "python"
)

// RunSpec 单次沙箱任务参数：在指定镜像内执行命令，挂载可写工作目录。
type RunSpec struct {
	Image       string
	Command     []string
	Env         []string
	WorkDirHost string // 宿主机目录 bind 到容器内 /work
	Timeout     time.Duration
	MemoryMB    int
	NetworkMode string // 默认 "none"
	User        string // 空则使用当前进程 uid:gid，便于 bind mount 权限一致
}

// RunResult 沙箱执行结果。
type RunResult struct {
	ExitCode   int
	OOMKilled  bool
	Stdout     string
	Stderr     string
	WallTime   time.Duration
	KilledByUs bool // 因上下文取消由本进程杀容器
}

// ProgramSpec OJ/数据生成：编译（C++）并运行，可选收集工作区内产物文件。
type ProgramSpec struct {
	Lang    Language
	Files   map[string][]byte // 相对路径 -> 内容，写入 /work
	Entry   string            // 入口文件名，须在 Files 中，如 main.cpp、gen.py
	Stdin   string
	Timeout time.Duration
	MemoryMB int

	// ExpectedStdout 非空时在运行成功后做字节级对比，不一致则 WA。
	ExpectedStdout string

	// CollectRelPaths 运行结束后从 /work 读取的文件相对路径（如 1.in、1.out）。
	CollectRelPaths []string

	// Network 默认 false，使用 none 网络。
	Network bool

	// MaxOutputBytes 截断标准输出/错误读回大小，0 表示默认 2MiB（实现侧对应 cpgen_stdout.txt 等）。
	MaxOutputBytes int64
}

// ProgramResult 程序流水线结果。
type ProgramResult struct {
	Verdict       Verdict
	ExitCode      int
	OOMKilled     bool
	Stdout        string
	Stderr        string
	CompileLog    string
	WallTime      time.Duration // 宿主机侧：创建容器到 wait 结束（含编译+运行+Docker 开销）
	CompileWall   time.Duration // 容器内 g++ 编译墙钟；Python 为 0
	RunWall       time.Duration // 容器内 timeout 包裹的运行段墙钟（不含编译）
	OutputFiles   map[string][]byte
	KilledByUs    bool
	InternalError string // VerdictSE 时人类可读说明
}

// Sandbox 隔离执行不可信代码；业务层禁止绕过此接口直接 exec。
type Sandbox interface {
	Run(ctx context.Context, spec RunSpec) (RunResult, error)
	RunProgram(ctx context.Context, spec ProgramSpec) (ProgramResult, error)
}
