package main

import (
	"cheezygg/internal/app"
	"cheezygg/internal/config"
	"cheezygg/internal/httpserver"
	"cheezygg/internal/migrations"
	"cheezygg/internal/providers"
	"cheezygg/internal/security"
	"cheezygg/internal/store"
	"context"
	"database/sql"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	if command == "healthcheck" {
		if err := runHealthcheck(); err != nil {
			os.Exit(1)
		}
		return
	}
	if command != "serve" && command != "migrate" {
		logger.Error("unknown command", "command", command)
		os.Exit(2)
	}
	c, err := config.Load()
	if err != nil {
		logger.Error("config", "error", err)
		os.Exit(1)
	}
	if command == "migrate" {
		if err = runMigrate(c); err != nil {
			logger.Error("migration", "error", err)
			os.Exit(1)
		}
		return
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, c.DatabaseURL)
	if err != nil {
		logger.Error("db", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	if err = pool.Ping(ctx); err != nil {
		logger.Error("db ping", "error", err)
		os.Exit(1)
	}
	st := store.New(pool)
	if err = st.EnsurePricingSettings(ctx, c.MarkupBPS, c.FixedFeeKopecks); err != nil {
		logger.Error("pricing settings bootstrap", "error", err)
		os.Exit(1)
	}
	if c.BootstrapAdminPassword != "" {
		h, e := security.HashPassword(c.BootstrapAdminPassword)
		if e != nil || st.BootstrapAdmin(ctx, c.BootstrapAdminEmail, h) != nil {
			logger.Error("bootstrap admin", "error", e)
			os.Exit(1)
		}
	}
	payment, fulfill, mock := makeProviders(c)
	notifier := providers.TelegramNotifier{Token: c.TelegramBotToken, ChatID: c.TelegramOperatorChatID, Client: &http.Client{Timeout: 10 * time.Second}}
	a := app.New(c, st, payment, fulfill, providers.ManualFunding{}, notifier)
	server := httpserver.New(a, c, mock)
	httpServer := &http.Server{Addr: c.HTTPAddr, Handler: server.Handler(), ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	go worker(ctx, a, logger)
	go func() {
		logger.Info("server", "addr", c.HTTPAddr)
		if e := httpServer.ListenAndServe(); e != nil && !errors.Is(e, http.ErrServerClosed) {
			logger.Error("server", "error", e)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdown)
}

func runHealthcheck() error {
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Get("http://127.0.0.1:8080/health/live")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("health endpoint returned non-200 status")
	}
	return nil
}
func runMigrate(c config.Config) error {
	db, err := sql.Open("pgx", c.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		return err
	}
	defer provider.Close()
	_, err = provider.Up(context.Background())
	return err
}
func makeProviders(c config.Config) (providers.PaymentGateway, providers.FulfillmentProvider, *providers.MockPayment) {
	if c.ProviderMode == "mock" {
		p := providers.NewMockPayment()
		return p, &providers.MockFulfillment{BalanceKopecks: c.MockBalanceKopecks}, p
	}
	client := &http.Client{Timeout: 20 * time.Second}
	return &providers.HTTPPayment{BaseURL: c.PlategaBaseURL, MerchantID: c.PlategaMerchantID, Secret: c.PlategaSecret, Client: client}, &providers.HTTPGGP{BaseURL: c.GGPBaseURL, Username: c.GGPUsername, Password: c.GGPPassword, ServiceID: c.GGPServiceID, Client: client}, nil
}
func worker(ctx context.Context, a *app.App, l *slog.Logger) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	cycles := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cycles++
			if cycles%5 == 0 {
				_ = a.ReconcilePayments(ctx)
			}
			if err := a.ProcessOne(ctx); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				l.Debug("worker", "error", err)
			}
		}
	}
}
