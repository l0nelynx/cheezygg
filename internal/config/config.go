package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL                                      string
	HTTPAddr                                         string
	PublicBaseURL                                    string
	FrontendDir                                      string
	ProviderMode                                     string
	SessionSecret                                    string
	CookieSecure                                     bool
	SessionTTL                                       time.Duration
	MarkupBPS                                        int64
	FixedFeeKopecks                                  int64
	MinOrderKopecks                                  int64
	MaxOrderKopecks                                  int64
	MockBalanceKopecks                               int64
	BootstrapAdminEmail                              string
	BootstrapAdminPassword                           string
	PlategaBaseURL, PlategaMerchantID, PlategaSecret string
	GGPBaseURL, GGPUsername, GGPPassword             string
	GGPServiceID                                     int
	RateSampleKopecks                                int64
	TelegramBotToken, TelegramOperatorChatID         string
}

func Load() (Config, error) {
	c := Config{
		DatabaseURL: env("DATABASE_URL", "postgres://cheezygg_app:change-me@localhost:55432/cheezygg?sslmode=disable"),
		HTTPAddr:    env("HTTP_ADDR", ":8080"), ProviderMode: env("PROVIDER_MODE", "mock"),
		PublicBaseURL: env("PUBLIC_BASE_URL", "http://localhost:8080"), FrontendDir: env("FRONTEND_DIR", "/app/frontend"),
		SessionSecret: os.Getenv("SESSION_SECRET"), CookieSecure: envBool("COOKIE_SECURE", false),
		SessionTTL: envDuration("SESSION_TTL", 24*time.Hour), MarkupBPS: envInt64("MARKUP_BPS", 1000),
		FixedFeeKopecks: envInt64("FIXED_FEE_KOPECKS", 0), MinOrderKopecks: envInt64("MIN_ORDER_KOPECKS", 10000),
		MaxOrderKopecks: envInt64("MAX_ORDER_KOPECKS", 1500000), MockBalanceKopecks: envInt64("MOCK_BALANCE_KOPECKS", 100000000),
		BootstrapAdminEmail: env("BOOTSTRAP_ADMIN_EMAIL", "admin@example.com"), BootstrapAdminPassword: os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		PlategaBaseURL: os.Getenv("PLATEGA_BASE_URL"), PlategaMerchantID: os.Getenv("PLATEGA_MERCHANT_ID"), PlategaSecret: os.Getenv("PLATEGA_SECRET"),
		GGPBaseURL: os.Getenv("GGP_BASE_URL"), GGPUsername: os.Getenv("GGP_USERNAME"), GGPPassword: os.Getenv("GGP_PASSWORD"),
		GGPServiceID: int(envInt64("GGP_SERVICE_ID", 1)), TelegramBotToken: os.Getenv("TELEGRAM_BOT_TOKEN"), TelegramOperatorChatID: os.Getenv("TELEGRAM_OPERATOR_CHAT_ID"),
		RateSampleKopecks: envInt64("RATE_SAMPLE_KOPECKS", 100000),
	}
	if c.SessionSecret == "" {
		c.SessionSecret = "development-only-change-me"
	}
	if c.MinOrderKopecks <= 0 || c.MaxOrderKopecks < c.MinOrderKopecks {
		return c, fmt.Errorf("invalid order bounds")
	}
	if c.ProviderMode != "mock" && c.ProviderMode != "live" {
		return c, fmt.Errorf("PROVIDER_MODE must be mock or live")
	}
	if c.ProviderMode == "live" && (c.SessionSecret == "development-only-change-me" || c.PlategaBaseURL == "" || c.GGPBaseURL == "" || c.PlategaMerchantID == "" || c.PlategaSecret == "" || c.GGPUsername == "" || c.GGPPassword == "") {
		return c, fmt.Errorf("live mode requires session and provider credentials")
	}
	if c.ProviderMode == "live" && c.CookieSecure {
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(c.PublicBaseURL)), "https://") {
			return c, fmt.Errorf("live mode requires HTTPS PUBLIC_BASE_URL")
		}
	}
	return c, nil
}

func env(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
func envInt64(k string, fallback int64) int64 {
	if v, err := strconv.ParseInt(os.Getenv(k), 10, 64); err == nil {
		return v
	}
	return fallback
}
func envBool(k string, fallback bool) bool {
	if v, err := strconv.ParseBool(os.Getenv(k)); err == nil {
		return v
	}
	return fallback
}
func envDuration(k string, fallback time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(k)); err == nil {
		return v
	}
	return fallback
}
