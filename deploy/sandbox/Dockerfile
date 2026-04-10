FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    g++ \
    python3 \
    coreutils \
    ca-certificates \
  && rm -rf /var/lib/apt/lists/*

COPY deploy/sandbox/sandbox-run.sh /usr/local/bin/sandbox-run
RUN chmod +x /usr/local/bin/sandbox-run

WORKDIR /work
ENTRYPOINT ["/usr/local/bin/sandbox-run"]
