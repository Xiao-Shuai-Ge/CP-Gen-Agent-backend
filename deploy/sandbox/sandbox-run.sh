#!/bin/sh
set -eu
cd /work
# 使用非隐藏文件名，避免部分环境（如 Docker Desktop 同步）对点文件的异常；勿清空 stdin
if [ ! -f cpgen_stdin.txt ]; then
  printf '' >cpgen_stdin.txt
fi

case "${SANDBOX_LANG}" in
cpp)
  # 可执行文件放在 /work，避免 /tmp 在 Docker tmpfs 上带 noexec 导致 “Permission denied”（exit 126）
  if ! g++ -O2 -std=c++17 -pipe -o .cpgen_exec "./${SANDBOX_ENTRY}" 2>cpgen_compile.log; then
    exit 2
  fi
  RUN_CMD='./.cpgen_exec'
  ;;
python)
  RUN_CMD="python3 -I ./${SANDBOX_ENTRY}"
  ;;
*)
  printf '%s\n' "unsupported SANDBOX_LANG=${SANDBOX_LANG}" >cpgen_stderr.txt
  exit 3
  ;;
esac

exec timeout --signal=KILL "${SANDBOX_TIMEOUT}s" sh -c "${RUN_CMD} < cpgen_stdin.txt" >cpgen_stdout.txt 2>cpgen_stderr.txt
