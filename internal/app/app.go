package app

import (
	"cheezygg/internal/config"
	"cheezygg/internal/domain"
	"cheezygg/internal/providers"
	"cheezygg/internal/security"
	"cheezygg/internal/store"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"strings"
	"time"
)

type App struct {
	C           config.Config
	Store       *store.Store
	Payments    providers.PaymentGateway
	Fulfillment providers.FulfillmentProvider
	Funding     providers.FundingProvider
	Notifier    providers.Notifier
}

type BalanceCapacityError struct{ AvailableKopecks int64 }

var ErrInvalidPricingSettings = errors.New("invalid pricing settings")

func (e BalanceCapacityError) Error() string {
	return fmt.Sprintf("insufficient provider capacity: available=%d", e.AvailableKopecks)
}

func New(c config.Config, s *store.Store, p providers.PaymentGateway, f providers.FulfillmentProvider, fu providers.FundingProvider, n providers.Notifier) *App {
	return &App{C: c, Store: s, Payments: p, Fulfillment: f, Funding: fu, Notifier: n}
}
func normalizeEmail(v string) string { return strings.ToLower(strings.TrimSpace(v)) }
func calculatePayment(base, markupBPS, fixed int64) int64 {
	return ((base*(10000+markupBPS))+9999)/10000 + fixed
}
func (a *App) Register(ctx context.Context, email, password string) (int64, error) {
	email = normalizeEmail(email)
	if !strings.Contains(email, "@") || len(email) > 100 {
		return 0, errors.New("valid email required")
	}
	if err := security.ValidatePassword(password); err != nil {
		return 0, err
	}
	h, err := security.HashPassword(password)
	if err != nil {
		return 0, err
	}
	return a.Store.CreateUser(ctx, email, h)
}
func (a *App) Login(ctx context.Context, email, password string) (int64, string, error) {
	id, h, banned, found, err := a.Store.FindUser(ctx, normalizeEmail(email))
	if err != nil {
		return 0, "", err
	}
	if !found || banned || !security.VerifyPassword(h, password) {
		return 0, "", errors.New("invalid credentials")
	}
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return 0, "", err
	}
	token := hex.EncodeToString(raw)
	if err = a.Store.CreateSession(ctx, id, token, time.Now().Add(a.C.SessionTTL)); err != nil {
		return 0, "", err
	}
	return id, token, nil
}
func (a *App) CreateQuote(ctx context.Context, userID int64, login string, base int64) (domain.Quote, error) {
	q, err := a.buildQuote(ctx, userID, login, base)
	if err != nil {
		return domain.Quote{}, err
	}
	if err := a.Store.CreateQuote(ctx, q); err != nil {
		return domain.Quote{}, err
	}
	return q, nil
}

// PreviewQuote validates a Steam login and calculates a short-lived price
// without requiring an account. It is intentionally not persisted until the
// user is authenticated and starts checkout.
func (a *App) PreviewQuote(ctx context.Context, login string, base int64) (domain.Quote, error) {
	return a.buildQuote(ctx, 0, login, base)
}

func (a *App) buildQuote(ctx context.Context, userID int64, login string, base int64) (domain.Quote, error) {
	if base < a.C.MinOrderKopecks || base > a.C.MaxOrderKopecks {
		return domain.Quote{}, fmt.Errorf("amount must be between %d and %d kopecks", a.C.MinOrderKopecks, a.C.MaxOrderKopecks)
	}
	login = strings.TrimSpace(login)
	if err := a.Fulfillment.CheckSteamLogin(ctx, login); err != nil {
		return domain.Quote{}, err
	}
	qv, err := a.Fulfillment.QuoteSteam(ctx, base)
	if err != nil {
		return domain.Quote{}, err
	}
	if qv.ProviderCostKopecks <= 0 || qv.CreditUSDCents <= 0 {
		return domain.Quote{}, errors.New("provider returned an invalid quote")
	}
	pricing, err := a.Store.GetPricingSettings(ctx)
	if err != nil {
		return domain.Quote{}, err
	}
	payment := calculatePayment(base, pricing.MarkupBPS, pricing.FixedFeeKopecks)
	q := domain.Quote{ID: uuid.New().String(), UserID: userID, SteamLogin: login, BaseKopecks: base, ProviderCostKopecks: qv.ProviderCostKopecks, CreditUSDCents: qv.CreditUSDCents, ExchangeRate: qv.ExchangeRate, ProviderRaw: qv.Raw, MarkupBPS: pricing.MarkupBPS, FixedFeeKopecks: pricing.FixedFeeKopecks, PaymentKopecks: payment, ExpiresAt: time.Now().Add(5 * time.Minute)}
	return q, nil
}

func validatePricingSettings(markupBPS, fixedFeeKopecks int64) error {
	if markupBPS < 0 || markupBPS > 10000 || fixedFeeKopecks < 0 || fixedFeeKopecks > 1000000 {
		return ErrInvalidPricingSettings
	}
	return nil
}

func (a *App) PricingSettings(ctx context.Context) (store.PricingSettings, error) {
	return a.Store.GetPricingSettings(ctx)
}

func (a *App) UpdatePricingSettings(ctx context.Context, actorID, markupBPS, fixedFeeKopecks int64) (store.PricingSettings, error) {
	if err := validatePricingSettings(markupBPS, fixedFeeKopecks); err != nil {
		return store.PricingSettings{}, err
	}
	return a.Store.UpdatePricingSettings(ctx, actorID, markupBPS, fixedFeeKopecks)
}

func (a *App) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	if err := security.ValidatePassword(next); err != nil {
		return err
	}
	var encoded string
	if err := a.Store.Pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, userID).Scan(&encoded); err != nil {
		return err
	}
	if !security.VerifyPassword(encoded, current) {
		return errors.New("invalid current password")
	}
	hash, err := security.HashPassword(next)
	if err != nil {
		return err
	}
	_, err = a.Store.Pool.Exec(ctx, `UPDATE users SET password_hash=$2,password_updated_at=now() WHERE id=$1`, userID, hash)
	return err
}
func (a *App) Checkout(ctx context.Context, userID int64, quoteID string) (domain.Order, error) {
	q, err := a.Store.GetQuote(ctx, quoteID, userID)
	if err != nil {
		return domain.Order{}, err
	}
	if time.Now().After(q.ExpiresAt) {
		return domain.Order{}, errors.New("quote expired")
	}
	bal, err := a.Fulfillment.Balance(ctx)
	if err != nil {
		return domain.Order{}, err
	}
	o, err := a.Store.CreateOrderReservation(ctx, q, bal.RubKopecks)
	if err != nil {
		var limit store.BalanceLimitError
		if errors.As(err, &limit) {
			return domain.Order{}, BalanceCapacityError{AvailableKopecks: limit.AvailableKopecks}
		}
		return domain.Order{}, err
	}
	intent, err := a.Payments.CreatePayment(ctx, o.ID, o.PaymentKopecks, userID, a.C.PublicBaseURL)
	if err != nil {
		_ = a.Store.ReleaseReservation(ctx, o.ID)
		return domain.Order{}, err
	}
	if err = a.Store.AttachPayment(ctx, o.ID, intent.TransactionID, intent.URL, intent.ExpiresAt); err != nil {
		return domain.Order{}, err
	}
	o.PlategaTransactionID = intent.TransactionID
	o.PaymentURL = intent.URL
	o.PaymentExpiresAt = intent.ExpiresAt
	return o, nil
}
func (a *App) PaymentEvent(ctx context.Context, event providers.PaymentEvent) error {
	if event.Raw == nil {
		event.Raw = []byte(`{}`)
	}
	key := event.TransactionID + ":" + event.Status
	ok, err := a.Store.AddProviderEvent(ctx, "platega", key, event.Raw)
	if err != nil || !ok {
		return err
	}
	o, err := a.Store.GetOrderByTransaction(ctx, event.TransactionID)
	if err != nil {
		return err
	}
	switch strings.ToUpper(event.Status) {
	case "CONFIRMED":
		if event.Currency != "" && !strings.EqualFold(event.Currency, "RUB") {
			return errors.New("payment currency mismatch")
		}
		if event.AmountKopecks > 0 && event.AmountKopecks != o.PaymentKopecks {
			return errors.New("payment amount mismatch")
		}
		return a.Store.ConfirmPayment(ctx, o.ID)
	case "CANCELED":
		return a.Store.CancelPayment(ctx, o.ID, "canceled")
	case "CHARGEBACKED":
		return a.Store.CancelPayment(ctx, o.ID, "chargebacked")
	case "REFUNDED":
		return a.Store.SetRefunded(ctx, o.ID)
	}
	return nil
}
func (a *App) ProcessOne(ctx context.Context) error {
	id, _, err := a.Store.ClaimJob(ctx)
	if err != nil {
		return err
	}
	o, err := a.Store.GetOrder(ctx, id)
	if err != nil {
		return err
	}
	_ = a.Store.MarkProcessing(ctx, id)
	bal, err := a.Fulfillment.Balance(ctx)
	if err != nil {
		return a.Store.MarkManual(ctx, id, err.Error())
	}
	if bal.RubKopecks < o.ProviderCostKopecks {
		_ = a.Store.MarkWaitingFunds(ctx, id, o.ProviderCostKopecks-bal.RubKopecks)
		_ = a.Funding.RequestTopUp(ctx, id, o.ProviderCostKopecks-bal.RubKopecks)
		return a.Notifier.Send(ctx, fmt.Sprintf("CheezyGG: заказ %s ждёт пополнения баланса на %.2f RUB", id, float64(o.ProviderCostKopecks-bal.RubKopecks)/100))
	}
	if err = a.Fulfillment.CreateSteamOrder(ctx, o.SteamLogin, o.CreditUSDCents, o.ID); err != nil {
		return a.Store.MarkManual(ctx, id, err.Error())
	}
	if err = a.Fulfillment.PaySteamOrder(ctx, o.ID); err != nil {
		return a.Store.MarkManual(ctx, id, err.Error())
	}
	return a.Store.Complete(ctx, id)
}

func (a *App) SaveSteamAccount(ctx context.Context, userID int64, login string) error {
	login = strings.TrimSpace(login)
	if login == "" || len(login) > 255 {
		return errors.New("введите корректный Steam-логин")
	}
	if err := a.Fulfillment.CheckSteamLogin(ctx, login); err != nil {
		return errors.New("Steam-логин не найден. Проверьте написание и попробуйте снова")
	}
	return a.Store.UpsertSteamAccount(ctx, userID, login)
}
func (a *App) SteamAccount(ctx context.Context, userID int64) (store.SteamAccount, error) {
	account, err := a.Store.GetSteamAccount(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.SteamAccount{UserID: userID}, nil
	}
	return account, err
}
func (a *App) DeleteSteamAccount(ctx context.Context, userID int64) error {
	return a.Store.DeleteSteamAccount(ctx, userID)
}

func (a *App) RefreshProviderSnapshot(ctx context.Context, actorID int64) (store.ProviderSnapshot, error) {
	balance, err := a.Fulfillment.Balance(ctx)
	if err != nil {
		return store.ProviderSnapshot{}, err
	}
	quote, err := a.Fulfillment.QuoteSteam(ctx, a.C.RateSampleKopecks)
	if err != nil {
		return store.ProviderSnapshot{}, err
	}
	raw := quote.Raw
	if len(raw) == 0 {
		raw = []byte(`{}`)
	}
	snapshot := store.ProviderSnapshot{Provider: "ggp", BalanceKopecks: balance.RubKopecks, SampleKopecks: a.C.RateSampleKopecks, ExchangeRate: quote.ExchangeRate, USDPrice: quote.USDPrice, Payload: raw, Source: "admin_refresh", ActorUserID: &actorID}
	if err := a.Store.CreateProviderSnapshot(ctx, snapshot); err != nil {
		return store.ProviderSnapshot{}, err
	}
	return snapshot, nil
}

func (a *App) ReconcilePayments(ctx context.Context) error {
	items, err := a.Store.PendingPayments(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		event, getErr := a.Payments.GetPayment(ctx, item.TransactionID)
		if getErr != nil {
			continue
		}
		if strings.EqualFold(event.Status, "PENDING") && time.Now().After(item.ExpiresAt) {
			_ = a.Store.CancelPayment(ctx, item.OrderID, "canceled")
			continue
		}
		if !strings.EqualFold(event.Status, "PENDING") {
			_ = a.PaymentEvent(ctx, event)
		}
	}
	refunds, err := a.Store.PendingRefunds(ctx)
	if err != nil {
		return err
	}
	for _, item := range refunds {
		event, getErr := a.Payments.GetPayment(ctx, item.TransactionID)
		if getErr == nil && strings.EqualFold(event.Status, "REFUNDED") {
			_ = a.Store.SetRefunded(ctx, item.OrderID)
		}
	}
	return nil
}
func (a *App) Retry(ctx context.Context, id string) error { return a.Store.Retry(ctx, id) }
func (a *App) ManualReview(ctx context.Context, id, reason string) error {
	return a.Store.MarkManual(ctx, id, reason)
}
func (a *App) CheckRefund(ctx context.Context, id string) (providers.RefundCheck, error) {
	o, err := a.Store.GetOrder(ctx, id)
	if err != nil {
		return providers.RefundCheck{}, err
	}
	if o.PaymentStatus != domain.PaymentConfirmed || (o.FulfillmentStatus != domain.FulfillmentWaitingFunds && o.FulfillmentStatus != domain.FulfillmentManualReview && o.FulfillmentStatus != domain.FulfillmentFailed) {
		return providers.RefundCheck{}, errors.New("refund is allowed only for confirmed, unfulfilled orders")
	}
	if o.PlategaTransactionID == "" {
		return providers.RefundCheck{}, errors.New("payment transaction missing")
	}
	return a.Payments.CheckCancelSupported(ctx, o.PlategaTransactionID)

}
func (a *App) ConfirmRefund(ctx context.Context, id string) (providers.RefundResult, error) {
	check, err := a.CheckRefund(ctx, id)
	if err != nil {
		return providers.RefundResult{}, err
	}
	if !check.Supported {
		return providers.RefundResult{}, errors.New("Platega не разрешает возврат: " + check.BlockReason)
	}
	o, err := a.Store.GetOrder(ctx, id)
	if err != nil {
		return providers.RefundResult{}, err
	}
	if err = a.Store.SetRefundPending(ctx, id); err != nil {
		return providers.RefundResult{}, err
	}
	return a.Payments.Cancel(ctx, o.PlategaTransactionID)
}
func (a *App) Refund(ctx context.Context, id string) error {
	_, err := a.ConfirmRefund(ctx, id)
	return err
}
