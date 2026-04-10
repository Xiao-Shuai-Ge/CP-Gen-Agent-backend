#!/bin/sh
set -eu
cd /work
# 使用非隐藏文件名，避免部分环境（如 Docker Desktop 同步）对点文件的异常；勿清空 stdin
if [ ! -f cpgen_stdin.txt ]; then
  printf '' >cpgen_stdin.txt
fi

# 毫秒差写入文件：通过环境变量传纳秒戳；chmod 避免容器内 root 写入后宿主进程不可读。
_write_ms_file() {
  python3 -c 'import os
a=int(os.environ["CPGEN_NS_A"]); b=int(os.environ["CPGEN_NS_B"])
open(os.environ["CPGEN_MS_OUT"],"w").write(str((a-b)//1000000))
os.chmod(os.environ["CPGEN_MS_OUT"], 0o644)
'
}

case "${SANDBOX_LANG}" in
cpp)
  # 可执行文件放在 /work，避免 /tmp 在 Docker tmpfs 上带 noexec 导致 “Permission denied”（exit 126）
  export CPGEN_NS_B="$(python3 -c 'import time; print(time.time_ns())')"
  if ! g++ -O2 -std=c++17 -pipe -o .cpgen_exec "./${SANDBOX_ENTRY}" 2>cpgen_compile.log; then
    export CPGEN_NS_A="$(python3 -c 'import time; print(time.time_ns())')"
    export CPGEN_MS_OUT="cpgen_compile_wall_ms.txt"
    _write_ms_file
    exit 2
  fi
  export CPGEN_NS_A="$(python3 -c 'import time; print(time.time_ns())')"
  export CPGEN_MS_OUT="cpgen_compile_wall_ms.txt"
  _write_ms_file
  RUN_CMD='./.cpgen_exec'
  ;;
python)
  printf '0\n' >cpgen_compile_wall_ms.txt
  chmod 644 cpgen_compile_wall_ms.txt 2>/dev/null || true
  RUN_CMD="python3 -I ./${SANDBOX_ENTRY}"
  ;;
*)
  printf '%s\n' "unsupported SANDBOX_LANG=${SANDBOX_LANG}" >cpgen_stderr.txt
  exit 3
  ;;
esac

# 仅统计「运行」阶段墙钟时间；时限由 timeout 只约束该阶段（不含 g++）。
export CPGEN_NS_B="$(python3 -c 'import time; print(time.time_ns())')"
timeout --signal=KILL "${SANDBOX_TIMEOUT}s" sh -c "${RUN_CMD} < cpgen_stdin.txt" >cpgen_stdout.txt 2>cpgen_stderr.txt
_rc=$?
export CPGEN_NS_A="$(python3 -c 'import time; print(time.time_ns())')"
export CPGEN_MS_OUT="cpgen_run_wall_ms.txt"
_write_ms_file
exit "$_rc"
