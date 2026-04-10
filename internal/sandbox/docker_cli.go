package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/semaphore"
)

var safeSandboxPath = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*(/[a-zA-Z0-9][a-zA-Z0-9_.-]*)*$`)

const (
	defaultMaxConcurrent = 8
	defaultMaxOutput     = 2 << 20 // 2 MiB
	containerWork        = "/work"
	// runProgramWallExtra：容器内除「程序运行」外还有 g++ 编译等阶段，不能仅用 spec.Timeout 作为 docker wait 上限。
	runProgramWallExtra = 2 * time.Minute
)

// Docker 通过本机 `docker` CLI 创建短生命周期容器；并发受信号量限制。
type Docker struct {
	image      string
	sem        *semaphore.Weighted
	defaultNet string
	dockerBin  string
}

// NewDocker 要求 PATH 中可用 `docker` 且 daemon 可连。maxConcurrent<=0 时用默认值。
func NewDocker(image string, maxConcurrent int64) (*Docker, error) {
	if strings.TrimSpace(image) == "" {
		return nil, fmt.Errorf("sandbox: empty image")
	}
	if maxConcurrent <= 0 {
		maxConcurrent = defaultMaxConcurrent
	}
	path, err := exec.LookPath("docker")
	if err != nil {
		return nil, fmt.Errorf("sandbox: docker CLI not found: %w", err)
	}
	cmd := exec.Command(path, "info")
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("sandbox: docker info failed: %w", err)
	}
	return &Docker{
		image:      image,
		sem:        semaphore.NewWeighted(maxConcurrent),
		defaultNet: "none",
		dockerBin:  path,
	}, nil
}

// Close 占位，与基于 API 的实现接口一致。
func (d *Docker) Close() error { return nil }

// Run 在镜像内执行命令；WorkDirHost 绑定为 /work。
func (d *Docker) Run(ctx context.Context, spec RunSpec) (RunResult, error) {
	var zero RunResult
	if d == nil {
		return zero, errors.New("sandbox: nil Docker")
	}
	if err := d.sem.Acquire(ctx, 1); err != nil {
		return zero, err
	}
	defer d.sem.Release(1)

	work := strings.TrimSpace(spec.WorkDirHost)
	if work == "" {
		return zero, fmt.Errorf("sandbox: RunSpec.WorkDirHost required")
	}
	absWork, err := filepath.Abs(work)
	if err != nil {
		return zero, fmt.Errorf("sandbox: workdir abs: %w", err)
	}

	net := spec.NetworkMode
	if net == "" {
		net = d.defaultNet
	}
	mem := spec.MemoryMB
	if mem <= 0 {
		mem = 256
	}
	to := spec.Timeout
	if to <= 0 {
		to = 10 * time.Second
	}

	uid := spec.User
	if uid == "" {
		uid = strconv.Itoa(os.Geteuid()) + ":" + strconv.Itoa(os.Getegid())
	}

	start := time.Now()
	env := append([]string{}, spec.Env...)
	exit, oom, killed, waitErr, out, errOut, derr := d.runCreateWait(ctx, to, runOpts{
		image:     spec.Image,
		network:   net,
		memoryMB:  mem,
		user:      uid,
		workMount: absWork,
		env:       env,
		entry:     spec.Command,
	}, true)
	res := RunResult{
		ExitCode:   exit,
		OOMKilled:  oom,
		Stdout:     out,
		Stderr:     errOut,
		WallTime:   time.Since(start),
		KilledByUs: killed,
	}
	if derr != nil {
		return zero, derr
	}
	if waitErr != nil && !errors.Is(waitErr, context.DeadlineExceeded) && !errors.Is(waitErr, context.Canceled) {
		return res, waitErr
	}
	return res, nil
}

// RunProgram 使用判题镜像内入口脚本：编译（C++）并运行 Python/C++。
func (d *Docker) RunProgram(ctx context.Context, spec ProgramSpec) (ProgramResult, error) {
	var zero ProgramResult
	if d == nil {
		return zero, errors.New("sandbox: nil Docker")
	}
	if spec.Lang != LangCPP && spec.Lang != LangPython {
		return ProgramResult{Verdict: VerdictSE, InternalError: "unsupported language"}, nil
	}
	if spec.Entry == "" || len(spec.Files) == 0 {
		return ProgramResult{Verdict: VerdictSE, InternalError: "missing entry or files"}, nil
	}
	if _, ok := spec.Files[spec.Entry]; !ok {
		return ProgramResult{Verdict: VerdictSE, InternalError: "entry not in Files"}, nil
	}
	if !safeSandboxPath.MatchString(spec.Entry) {
		return ProgramResult{Verdict: VerdictSE, InternalError: "invalid entry path"}, nil
	}
	if spec.Timeout <= 0 || spec.MemoryMB <= 0 {
		return ProgramResult{Verdict: VerdictSE, InternalError: "timeout and memory must be positive"}, nil
	}

	if err := d.sem.Acquire(ctx, 1); err != nil {
		return zero, err
	}
	defer d.sem.Release(1)

	tmp, err := os.MkdirTemp("", "cpgen-sandbox-*")
	if err != nil {
		return zero, fmt.Errorf("sandbox: mktemp: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	for name, data := range spec.Files {
		if name == "" || strings.HasPrefix(name, ".") || strings.Contains(name, "..") || filepath.IsAbs(name) {
			return ProgramResult{Verdict: VerdictSE, InternalError: "invalid file path"}, nil
		}
		if !safeSandboxPath.MatchString(name) {
			return ProgramResult{Verdict: VerdictSE, InternalError: "invalid file path"}, nil
		}
		dst := filepath.Join(tmp, filepath.Clean("/"+name)[1:])
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return zero, fmt.Errorf("sandbox: mkdir: %w", err)
		}
		if err := writeFileSynced(dst, data, 0o644); err != nil {
			return zero, fmt.Errorf("sandbox: write file: %w", err)
		}
	}
	stdinPath := filepath.Join(tmp, "cpgen_stdin.txt")
	if err := writeFileSynced(stdinPath, []byte(spec.Stdin), 0o644); err != nil {
		return zero, err
	}

	absWork, err := filepath.Abs(tmp)
	if err != nil {
		return zero, fmt.Errorf("sandbox: abs workdir: %w", err)
	}

	sec := int((spec.Timeout + time.Second - 1) / time.Second)
	if sec < 1 {
		sec = 1
	}

	net := d.defaultNet
	if spec.Network {
		net = "bridge"
	}

	maxOut := spec.MaxOutputBytes
	if maxOut <= 0 {
		maxOut = defaultMaxOutput
	}

	env := []string{
		"SANDBOX_LANG=" + string(spec.Lang),
		"SANDBOX_ENTRY=" + spec.Entry,
		"SANDBOX_TIMEOUT=" + strconv.Itoa(sec),
	}
	containerWall := spec.Timeout + runProgramWallExtra
	start := time.Now()
	exit, oom, killed, waitErr, derr := d.runProgramWithDockerCp(ctx, containerWall, tmp, spec.CollectRelPaths, runOpts{
		image:     d.image,
		network:   net,
		memoryMB:  spec.MemoryMB,
		user:      "", // 判题容器内用 root，避免 docker cp 进卷后非 root 无法读编译产物
		// 将宿主临时目录 bind 为 /work：Docker 28+ 禁止向 --read-only 容器执行 docker cp，且 bind 后可直接读产物无需 cp 回宿主机。
		workMount: absWork,
		env:       env,
		entry:     nil,
	})
	wall := time.Since(start)
	if derr != nil {
		return zero, derr
	}

	stdout, _ := readFileLimited(filepath.Join(absWork, "cpgen_stdout.txt"), maxOut)
	stderr, _ := readFileLimited(filepath.Join(absWork, "cpgen_stderr.txt"), maxOut)
	compileLog, _ := readFileLimited(filepath.Join(absWork, "cpgen_compile.log"), maxOut)

	runWallMs := readSandboxMsFile(filepath.Join(absWork, "cpgen_run_wall_ms.txt"))
	compileWallMs := readSandboxMsFile(filepath.Join(absWork, "cpgen_compile_wall_ms.txt"))
	res := ProgramResult{
		ExitCode:    exit,
		OOMKilled:   oom,
		Stdout:      stdout,
		Stderr:      stderr,
		CompileLog:  compileLog,
		WallTime:    wall,
		CompileWall: time.Duration(compileWallMs) * time.Millisecond,
		RunWall:     time.Duration(runWallMs) * time.Millisecond,
		KilledByUs:  killed,
		OutputFiles: map[string][]byte{},
	}

	for _, rel := range spec.CollectRelPaths {
		if rel == "" || strings.HasPrefix(rel, ".") || strings.Contains(rel, "..") {
			res.Verdict = VerdictSE
			res.InternalError = "invalid collect path"
			return res, nil
		}
		if !safeSandboxPath.MatchString(rel) {
			res.Verdict = VerdictSE
			res.InternalError = "invalid collect path"
			return res, nil
		}
		p := filepath.Join(absWork, filepath.Clean("/"+rel)[1:])
		b, rerr := readFileLimited(p, maxOut)
		if rerr != nil {
			if os.IsNotExist(rerr) {
				res.OutputFiles[rel] = nil
				continue
			}
			return zero, rerr
		}
		res.OutputFiles[rel] = []byte(b)
	}

	res.Verdict = classifyVerdict(exit, oom, killed, waitErr, spec.ExpectedStdout, stdout)
	if res.Verdict == VerdictSE && waitErr != nil {
		res.InternalError = waitErr.Error()
	}
	return res, nil
}

type runOpts struct {
	image     string
	network   string
	memoryMB  int
	user      string
	workMount string
	env       []string
	entry     []string // docker entrypoint + args；nil 表示使用镜像默认 ENTRYPOINT
}

func (d *Docker) runCreateWait(ctx context.Context, wall time.Duration, o runOpts, captureLogs bool) (exitCode int, oomKilled, killedByUs bool, waitErr error, stdout, stderr string, err error) {
	waitCtx, cancel := context.WithTimeout(ctx, wall)
	defer cancel()

	cid, err := d.dockerCreate(ctx, o)
	if err != nil {
		return 0, false, false, nil, "", "", err
	}
	defer func() { _ = d.dockerRmForce(context.Background(), cid) }()

	if err := d.dockerStart(ctx, cid); err != nil {
		return 0, false, false, nil, "", "", err
	}

	exit, oom, killed, wErr, out, errOut, derr := d.waitAfterStart(waitCtx, cid, captureLogs)
	if derr != nil {
		return -1, false, false, nil, "", "", derr
	}
	return exit, oom, killed, wErr, out, errOut, nil
}

// runProgramWithDockerCp 用于 RunProgram。
// workMount 非空时：将宿主 tmpDir bind 为 /work，跳过 docker cp（兼容 Docker 28+ 对 read-only 容器的 cp 限制）。
// workMount 为空时：/work 为 tmpfs，经 docker cp 注入/取回（适用于「Docker 客户端与临时目录在同一文件系统命名空间」等场景）。
func (d *Docker) runProgramWithDockerCp(ctx context.Context, wall time.Duration, tmpDir string, collect []string, o runOpts) (exitCode int, oomKilled, killedByUs bool, waitErr error, err error) {
	waitCtx, cancel := context.WithTimeout(ctx, wall)
	defer cancel()

	cid, err := d.dockerCreate(ctx, o)
	if err != nil {
		return 0, false, false, nil, err
	}
	defer func() { _ = d.dockerRmForce(context.Background(), cid) }()

	useBind := strings.TrimSpace(o.workMount) != ""
	if !useBind {
		localSrc := tmpDir + string(filepath.Separator) + "."
		if err := d.dockerCp(ctx, localSrc, cid+":"+containerWork+"/"); err != nil {
			return 0, false, false, nil, fmt.Errorf("sandbox: docker cp in: %w", err)
		}
	}
	if err := d.dockerStart(ctx, cid); err != nil {
		return 0, false, false, nil, err
	}

	exit, oom, killed, wErr, _, _, derr := d.waitAfterStart(waitCtx, cid, false)
	if derr != nil {
		return -1, false, false, nil, derr
	}

	if !useBind {
		cpCtx := context.Background()
		for _, name := range []string{
			"cpgen_stdout.txt", "cpgen_stderr.txt", "cpgen_compile.log",
			"cpgen_run_wall_ms.txt", "cpgen_compile_wall_ms.txt",
		} {
			_ = d.dockerCp(cpCtx, cid+":"+path.Join(containerWork, name), filepath.Join(tmpDir, name))
		}
		for _, rel := range collect {
			dst := filepath.Join(tmpDir, filepath.Clean("/"+rel)[1:])
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return exit, oom, killed, wErr, fmt.Errorf("sandbox: mkdir collect: %w", err)
			}
			_ = d.dockerCp(cpCtx, cid+":"+path.Join(containerWork, rel), dst)
		}
	}

	return exit, oom, killed, wErr, nil
}

func (d *Docker) waitAfterStart(waitCtx context.Context, cid string, captureLogs bool) (exitCode int, oomKilled, killedByUs bool, waitErr error, stdout, stderr string, dockerErr error) {
	type waitOut struct {
		code int
		err  error
	}
	ch := make(chan waitOut, 1)
	go func() {
		code, err := d.dockerWait(context.Background(), cid)
		ch <- waitOut{code, err}
	}()

	select {
	case <-waitCtx.Done():
		_ = d.dockerKill(context.Background(), cid)
		w := <-ch
		oom := false
		if insp, e := d.dockerInspectOOM(context.Background(), cid); e == nil {
			oom = insp
		}
		var out, errOut string
		if captureLogs {
			out, errOut = d.dockerLogsLimited(context.Background(), cid, defaultMaxOutput)
		}
		return w.code, oom, true, waitCtx.Err(), out, errOut, nil
	case w := <-ch:
		if w.err != nil {
			return -1, false, false, nil, "", "", w.err
		}
		oom, _ := d.dockerInspectOOM(context.Background(), cid)
		var out, errOut string
		if captureLogs {
			out, errOut = d.dockerLogsLimited(context.Background(), cid, defaultMaxOutput)
		}
		return w.code, oom, false, nil, out, errOut, nil
	}
}

func (d *Docker) dockerCreate(ctx context.Context, o runOpts) (string, error) {
	args := []string{
		"create",
		"--network", o.network,
		"--memory", fmt.Sprintf("%dm", o.memoryMB),
		"--memory-swap", fmt.Sprintf("%dm", o.memoryMB),
		"--read-only",
		"--tmpfs", "/tmp:rw,nosuid,nodev,exec,size=256m",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges:true",
		"--pids-limit", "256",
	}
	if o.workMount != "" {
		args = append(args, "-v", o.workMount+":"+containerWork)
	} else {
		args = append(args, "--tmpfs", "/work:rw,nosuid,nodev,exec,size=512m")
	}
	if strings.TrimSpace(o.user) != "" {
		args = append(args, "--user", o.user)
	}
	for _, e := range o.env {
		args = append(args, "-e", e)
	}
	if len(o.entry) > 0 {
		args = append(args, "--entrypoint", o.entry[0])
		args = append(args, o.image)
		args = append(args, o.entry[1:]...)
	} else {
		args = append(args, o.image)
	}

	out, err := d.execOut(ctx, args...)
	if err != nil {
		return "", fmt.Errorf("sandbox: docker create: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func writeFileSynced(name string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Sync()
}

func (d *Docker) dockerCp(ctx context.Context, src, dst string) error {
	cmd := exec.CommandContext(ctx, d.dockerBin, "cp", src, dst)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (d *Docker) dockerStart(ctx context.Context, cid string) error {
	_, err := d.execOut(ctx, "start", cid)
	if err != nil {
		return fmt.Errorf("sandbox: docker start: %w", err)
	}
	return nil
}

func (d *Docker) dockerWait(ctx context.Context, cid string) (int, error) {
	out, err := d.execOut(ctx, "wait", cid)
	if err != nil {
		return -1, err
	}
	s := strings.TrimSpace(string(out))
	code, convErr := strconv.Atoi(s)
	if convErr != nil {
		return -1, fmt.Errorf("sandbox: docker wait parse %q: %w", s, convErr)
	}
	return code, nil
}

func (d *Docker) dockerKill(ctx context.Context, cid string) error {
	_, _ = d.execOut(ctx, "kill", "-s", "KILL", cid)
	return nil
}

func (d *Docker) dockerRmForce(ctx context.Context, cid string) error {
	_, _ = d.execOut(ctx, "rm", "-f", cid)
	return nil
}

func (d *Docker) dockerInspectOOM(ctx context.Context, cid string) (oom bool, err error) {
	out, err := d.execOut(ctx, "inspect", "-f", "{{.State.OOMKilled}}", cid)
	if err != nil {
		return false, err
	}
	s := strings.TrimSpace(strings.ToLower(string(out)))
	return s == "true", nil
}

func (d *Docker) execOut(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, d.dockerBin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return out, fmt.Errorf("%w: %s", err, msg)
		}
	}
	return out, err
}

func (d *Docker) dockerLogsLimited(ctx context.Context, cid string, max int64) (stdout, stderr string) {
	cmd := exec.CommandContext(ctx, d.dockerBin, "logs", cid)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", string(out)
	}
	s := string(out)
	if int64(len(s)) > max {
		s = s[:max] + "\n...[truncated]"
	}
	return s, ""
}

func readFileLimited(path string, max int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var buf bytes.Buffer
	_, err = io.Copy(&buf, io.LimitReader(f, max+1))
	if err != nil {
		return "", err
	}
	if int64(buf.Len()) > max {
		return buf.String()[:max] + "\n...[truncated]", nil
	}
	return buf.String(), nil
}

// readSandboxMsFile 读取沙箱写入的整型毫秒墙钟；bind mount 在 Docker Desktop 上偶发晚于容器退出落盘，故短重试。
func readSandboxMsFile(path string) int64 {
	const attempts = 12
	const pause = 25 * time.Millisecond
	for i := 0; i < attempts; i++ {
		n, present := parseSandboxMsFile(path)
		if present {
			return n
		}
		if i+1 < attempts {
			time.Sleep(pause)
		}
	}
	return 0
}

// parseSandboxMsFile 若文件可读则 present=true（含空文件或非法数字，此时 n=0）；文件不存在则 present=false。
func parseSandboxMsFile(path string) (n int64, present bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return 0, true
	}
	n, err = strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, true
	}
	return n, true
}

func classifyVerdict(exit int, oom, killed bool, waitErr error, expected, stdout string) Verdict {
	if oom {
		return VerdictMLE
	}
	if errors.Is(waitErr, context.DeadlineExceeded) || killed {
		return VerdictTLE
	}
	if exit == 2 {
		return VerdictCE
	}
	if exit == 3 {
		return VerdictSE
	}
	if exit == 124 {
		return VerdictTLE
	}
	if waitErr != nil {
		return VerdictSE
	}
	if exit != 0 {
		// 137/143 常为 SIGKILL/SIGTERM（如 timeout --signal=KILL）；真 OOM 已由 oom 分支处理。
		if exit == 137 || exit == 143 {
			return VerdictTLE
		}
		return VerdictRE
	}
	if expected != "" && expected != stdout {
		return VerdictWA
	}
	return VerdictAC
}
