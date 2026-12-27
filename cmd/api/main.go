package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"antrian-api/internal/config"
	"antrian-api/internal/database"
	"antrian-api/internal/handler"
	"antrian-api/internal/middleware"
	"antrian-api/internal/observability"
	"antrian-api/internal/queue"
	"antrian-api/internal/router"
	"antrian-api/internal/service"
	"antrian-api/internal/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", "error", err)
		os.Exit(1)
	}

	loc, err := time.LoadLocation(cfg.LogTimezone)
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}
	otelProvider, otelShutdown, err := observability.InitOTel(context.Background(), observability.OTelConfig{
		Enabled:     cfg.OTELEnabled,
		ServiceName: cfg.OTELService,
		Env:         cfg.OTELEnv,
		Endpoint:    cfg.OTELEndpoint,
		Insecure:    cfg.OTELInsecure,
	})
	if err != nil {
		slog.Warn("opentelemetry init failed; continuing without otel", "error", err)
	}
	logger, logCloser, err := observability.NewLogger(observability.LoggerConfig{
		Enabled:      cfg.LogEnabled,
		Dir:          cfg.LogDir,
		Prefix:       cfg.LogPrefix,
		Stdout:       cfg.LogToStdout,
		Service:      cfg.OTELService,
		Env:          cfg.OTELEnv,
		Location:     loc,
		OTelProvider: otelProvider,
	})
	if err != nil {
		slog.Error("logger init failed", "error", err)
		os.Exit(1)
	}
	slog.SetDefault(logger)
	defer func() {
		_ = logCloser.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := otelShutdown(ctx); err != nil {
			slog.Error("otel shutdown failed", "error", err)
		}
	}()

	logger.Info("starting application",
		"port", cfg.AppPort,
		"queue_max_active", cfg.QueueMaxActive,
		"queue_lease_seconds", cfg.QueueLeaseSeconds,
		"cart_ttl_minutes", cfg.CartTTLMinutes,
	)

	db, err := database.NewPostgres(cfg.DatabaseURL)
	if err != nil {
		logger.Error("postgres connect failed", "error", err)
		os.Exit(1)
	}
	rdb := database.NewRedis(cfg.RedisAddr, cfg.RedisPassword)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := rdb.Ping(ctx).Err(); err != nil {
		cancel()
		logger.Error("dragonfly ping failed", "addr", cfg.RedisAddr, "error", err)
		os.Exit(1)
	}
	cancel()
	logger.Info("dragonfly connected", "addr", cfg.RedisAddr)

	room := queue.NewWaitingRoom(db, rdb,
		cfg.QueueMaxActive,
		time.Duration(cfg.QueueLeaseSeconds)*time.Second,
		int64(cfg.QueueEstimateSeconds),
		time.Duration(cfg.CartTTLMinutes)*time.Minute,
	)
	if err := room.RebuildWaitingRoom(context.Background()); err != nil {
		logger.Error("rebuild waiting room failed", "error", err)
		os.Exit(1)
	}
	logger.Info("waiting room rebuilt")

	authService := service.NewAuthService(db, []byte(cfg.JWTSecret))
	ticketService := service.NewTicketService(db)
	permissionService := service.NewPermissionService(db, rdb, time.Duration(cfg.RBACCacheTTLSeconds)*time.Second)
	userService := service.NewUserService(db)
	transactionService := service.NewTransactionService(db)
	rbacService := service.NewRBACService(db, permissionService)
	invoiceAdminService := service.NewInvoiceAdminService(db)

	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	worker.New(room, logger,
		time.Duration(cfg.WorkerIntervalSeconds)*time.Second,
		time.Duration(cfg.CartExpiryIntervalSeconds)*time.Second,
	).Start(workerCtx)

	r := router.New(router.Dependencies{
		AuthHandler:         handler.NewAuthHandler(authService),
		TicketHandler:       handler.NewTicketHandler(ticketService),
		QueueHandler:        handler.NewQueueHandler(room),
		CartHandler:         handler.NewCartHandler(room),
		UserHandler:         handler.NewUserHandler(userService, permissionService),
		TransactionHandler:  handler.NewTransactionHandler(transactionService),
		RBACHandler:         handler.NewRBACHandler(rbacService),
		InvoiceAdminHandler: handler.NewInvoiceAdminHandler(invoiceAdminService),
		JWTSecret:           []byte(cfg.JWTSecret),
		PermissionChecker:   permissionService,
		QueueGuard:          middleware.QueueToken(room),
		Logger:              logger,
		OTELEnabled:         cfg.OTELEnabled,
	})

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		logger.Info("listening", "addr", ":"+cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-quit
	logger.Info("shutting down application")
	workerCancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("http shutdown failed", "error", err)
	}
}
