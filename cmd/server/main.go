package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/config"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/handler"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/repository"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/sandbox"
	"github.com/lintianshuo/CP-Gen-Agent/backend/internal/service"
)

func main() {
	cfg := config.Load()
	lvl := config.SlogLevel(cfg.LogLevel)
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level:     lvl,
		AddSource: lvl == slog.LevelDebug,
	}))
	slog.SetDefault(log)

	db, err := repository.OpenMySQL(cfg.DatabaseDSN, lvl)
	if err != nil {
		log.Error("database open failed", "err", err)
		os.Exit(1)
	}
	if err := repository.Migrate(db); err != nil {
		log.Error("migrate failed", "err", err)
		os.Exit(1)
	}

	probStore := repository.NewGormProblemStore(db)
	var sbx sandbox.Sandbox = sandbox.Stub{}
	if cfg.SandboxImage != "" {
		d, err := sandbox.NewDocker(cfg.SandboxImage, cfg.SandboxMaxConcurrent)
		if err != nil {
			log.Error("sandbox init failed", "image", cfg.SandboxImage, "err", err)
			os.Exit(1)
		}
		sbx = d
		log.Info("sandbox enabled", "image", cfg.SandboxImage, "max_concurrent", cfg.SandboxMaxConcurrent)
	}
	appSvc := service.New(log, probStore, sbx, cfg.SandboxArtifactsDir)

	if lvl != slog.LevelDebug {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(handler.AccessLog(log))
	handler.RegisterRoutes(r, appSvc)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Error("shutdown", "err", err)
	}
}
