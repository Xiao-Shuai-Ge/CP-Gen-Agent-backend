# Build
FROM golang:1.22-alpine AS builder
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# Run（含 docker-cli：compose 挂载 docker.sock 时用于沙箱；生产可改用 rootless 或侧车）
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata docker-cli
WORKDIR /app
COPY --from=builder /out/server ./server
USER nobody
EXPOSE 8080
ENV HTTP_ADDR=:8080
ENTRYPOINT ["/app/server"]
