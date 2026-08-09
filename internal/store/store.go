package store

import (
	"cheezygg/internal/domain"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"strings"
	"time"
)

type Store struct{ Pool *pgxpool.Pool }

type BalanceLimitError struct{ AvailableKopecks int64 }

func (e BalanceLimitError) Error() string {
	return fmt.Sprintf("balance limit exceeded: available=%d", e.AvailableKopecks)
}

func New(pool *pgxpool.Pool) *Store { return &Store{Pool: pool} }
func HashToken(raw string) string   { h := sha256.Sum256([]byte(raw)); return hex.EncodeToString(h[:]) }
func (s *Store) CreateUser(ctx context.Context, email, hash string) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `INSERT INTO users(email,password_hash,password_updated_at) VALUES($1,$2,$3) RETURNING id`, email, hash, time.Now().UTC().Format(time.RFC3339)).Scan(&id)
	return id, err
}
func (s *Store) FindUser(ctx context.Context, email string) (int64, string, bool, bool, error) {
	var id int64
	var hash string
	var banned bool
	err := s.Pool.QueryRow(ctx, `SELECT id,password_hash,COALESCE(is_banned,false) FROM users WHERE email=$1`, email).Scan(&id, &hash, &banned)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", false, false, nil
	}
	return id, hash, banned, err == nil, err
}
func (s *Store) AddRole(ctx context.Context, userID int64, role string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO user_roles(user_id,role) VALUES($1,$2) ON CONFLICT DO NOTHING`, userID, role)
	return err
}
func (s *Store) IsAdmin(ctx context.Context, userID int64) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_roles WHERE user_id=$1 AND role='admin')`, userID).Scan(&ok)
	return ok, err
}
func (s *Store) BootstrapAdmin(ctx context.Context, email, hash string) error {
	id, h, _, found, err := s.FindUser(ctx, email)
	if err != nil {
		return err
	}
	if !found {
		id, err = s.CreateUser(ctx, email, hash)
		if err != nil {
			return err
		}
	} else if h == "" {
		return errors.New("admin user has empty password")
	}
	return s.AddRole(ctx, id, "admin")
}
func (s *Store) CreateSession(ctx context.Context, userID int64, raw string, expires time.Time) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO sessions(user_id,token_hash,expires_at) VALUES($1,$2,$3)`, userID, HashToken(raw), expires)
	return err
}
func (s *Store) UserBySession(ctx context.Context, raw string) (int64, bool, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `SELECT user_id FROM sessions WHERE token_hash=$1 AND expires_at>now()`, HashToken(raw)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}
func (s *Store) DeleteSession(ctx context.Context, raw string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, HashToken(raw))
	return err
}
func (s *Store) CreateQuote(ctx context.Context, q domain.Quote) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO quotes(id,user_id,steam_login,base_kopecks,provider_cost_kopecks,credit_usd_cents,markup_bps,fixed_fee_kopecks,payment_kopecks,expires_at,exchange_rate,provider_raw) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, q.ID, q.UserID, q.SteamLogin, q.BaseKopecks, q.ProviderCostKopecks, q.CreditUSDCents, q.MarkupBPS, q.FixedFeeKopecks, q.PaymentKopecks, q.ExpiresAt, q.ExchangeRate, q.ProviderRaw)
	return err
}
func (s *Store) GetQuote(ctx context.Context, id string, userID int64) (domain.Quote, error) {
	var q domain.Quote
	err := s.Pool.QueryRow(ctx, `SELECT id,user_id,steam_login,base_kopecks,provider_cost_kopecks,credit_usd_cents,markup_bps,fixed_fee_kopecks,payment_kopecks,expires_at,exchange_rate,provider_raw FROM quotes WHERE id=$1 AND user_id=$2`, id, userID).Scan(&q.ID, &q.UserID, &q.SteamLogin, &q.BaseKopecks, &q.ProviderCostKopecks, &q.CreditUSDCents, &q.MarkupBPS, &q.FixedFeeKopecks, &q.PaymentKopecks, &q.ExpiresAt, &q.ExchangeRate, &q.ProviderRaw)
	return q, err
}
func (s *Store) CreateOrderReservation(ctx context.Context, q domain.Quote, balance int64) (domain.Order, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return domain.Order{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('cheezygg_balance'))`); err != nil {
		return domain.Order{}, err
	}
	var reserved int64
	_ = tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount_kopecks),0) FROM balance_reservations WHERE status='active'`).Scan(&reserved)
	if q.ProviderCostKopecks+reserved > balance*90/100 {
		available := balance*90/100 - reserved
		if available < 0 {
			available = 0
		}
		return domain.Order{}, BalanceLimitError{AvailableKopecks: available}
	}
	id := uuid.New()
	_, err = tx.Exec(ctx, `INSERT INTO orders(id,user_id,steam_login,base_kopecks,provider_cost_kopecks,credit_usd_cents,payment_kopecks,payment_status,fulfillment_status,exchange_rate,provider_raw) VALUES($1,$2,$3,$4,$5,$6,$7,'pending','not_started',$8,$9)`, id, q.UserID, q.SteamLogin, q.BaseKopecks, q.ProviderCostKopecks, q.CreditUSDCents, q.PaymentKopecks, q.ExchangeRate, q.ProviderRaw)
	if err != nil {
		return domain.Order{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO balance_reservations(order_id,amount_kopecks) VALUES($1,$2)`, id, q.ProviderCostKopecks)
	if err != nil {
		return domain.Order{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.Order{}, err
	}
	return domain.Order{ID: id.String(), UserID: q.UserID, SteamLogin: q.SteamLogin, BaseKopecks: q.BaseKopecks, ProviderCostKopecks: q.ProviderCostKopecks, CreditUSDCents: q.CreditUSDCents, PaymentKopecks: q.PaymentKopecks, ExchangeRate: q.ExchangeRate, ProviderRaw: q.ProviderRaw, PaymentStatus: domain.PaymentPending, FulfillmentStatus: domain.FulfillmentNotStarted, CreatedAt: time.Now()}, nil
}
func (s *Store) AttachPayment(ctx context.Context, orderID, txID, url string, expires time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE orders SET platega_transaction_id=$2,payment_url=$3,payment_expires_at=$4,updated_at=now() WHERE id=$1`, orderID, txID, url, expires)
	return err
}
func (s *Store) ReleaseReservation(ctx context.Context, orderID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE balance_reservations SET status='released',released_at=now() WHERE order_id=$1 AND status='active'`, orderID)
	return err
}
func (s *Store) AddProviderEvent(ctx context.Context, provider, key string, payload json.RawMessage) (bool, error) {
	r, err := s.Pool.Exec(ctx, `INSERT INTO provider_events(provider,event_key,payload) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, provider, key, payload)
	return r.RowsAffected() == 1, err
}
func (s *Store) ConfirmPayment(ctx context.Context, orderID string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	r, err := tx.Exec(ctx, `UPDATE orders SET payment_status='confirmed',fulfillment_status='queued',updated_at=now() WHERE id=$1 AND payment_status='pending'`, orderID)
	if err != nil {
		return err
	}
	if r.RowsAffected() == 1 {
		_, err = tx.Exec(ctx, `INSERT INTO jobs(order_id,kind) VALUES($1,'fulfill') ON CONFLICT DO NOTHING`, orderID)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *Store) CancelPayment(ctx context.Context, orderID, status string) error {
	r, err := s.Pool.Exec(ctx, `UPDATE orders SET payment_status=$2,updated_at=now() WHERE id=$1 AND payment_status='pending'`, orderID, status)
	if err == nil && r.RowsAffected() == 1 {
		err = s.ReleaseReservation(ctx, orderID)
	}
	return err
}

type scanner interface{ Scan(...any) error }

func scanOrder(row scanner) (domain.Order, error) {
	var o domain.Order
	err := row.Scan(&o.ID, &o.UserID, &o.SteamLogin, &o.BaseKopecks, &o.ProviderCostKopecks, &o.CreditUSDCents, &o.PaymentKopecks, &o.PaymentStatus, &o.FulfillmentStatus, &o.PlategaTransactionID, &o.PaymentURL, &o.PaymentExpiresAt, &o.CreatedAt, &o.ExchangeRate, &o.ProviderRaw)
	return o, err
}

const orderCols = `id,user_id,steam_login,base_kopecks,provider_cost_kopecks,credit_usd_cents,payment_kopecks,payment_status,fulfillment_status,COALESCE(platega_transaction_id,''),COALESCE(payment_url,''),COALESCE(payment_expires_at,to_timestamp(0)),created_at,exchange_rate,provider_raw`

func (s *Store) GetOrder(ctx context.Context, id string) (domain.Order, error) {
	return scanOrder(s.Pool.QueryRow(ctx, `SELECT `+orderCols+` FROM orders WHERE id=$1`, id))
}
func (s *Store) GetOrderByTransaction(ctx context.Context, txID string) (domain.Order, error) {
	return scanOrder(s.Pool.QueryRow(ctx, `SELECT `+orderCols+` FROM orders WHERE platega_transaction_id=$1`, txID))
}

type PendingPayment struct {
	OrderID, TransactionID string
	ExpiresAt              time.Time
}
type PendingRefund struct{ OrderID, TransactionID string }

func (s *Store) PendingPayments(ctx context.Context) ([]PendingPayment, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id::text, platega_transaction_id, COALESCE(payment_expires_at,to_timestamp(0)) FROM orders WHERE payment_status='pending' AND platega_transaction_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PendingPayment
	for rows.Next() {
		var p PendingPayment
		if err := rows.Scan(&p.OrderID, &p.TransactionID, &p.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) PendingRefunds(ctx context.Context) ([]PendingRefund, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id::text,platega_transaction_id FROM orders WHERE payment_status='refund_pending' AND platega_transaction_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PendingRefund
	for rows.Next() {
		var p PendingRefund
		if err := rows.Scan(&p.OrderID, &p.TransactionID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (s *Store) GetUserOrder(ctx context.Context, id string, userID int64) (domain.Order, error) {
	return scanOrder(s.Pool.QueryRow(ctx, `SELECT `+orderCols+` FROM orders WHERE id=$1 AND user_id=$2`, id, userID))
}
func (s *Store) ListOrders(ctx context.Context, userID int64, admin bool) ([]domain.Order, error) {
	q := `SELECT ` + orderCols + ` FROM orders `
	args := []any{}
	if !admin {
		q += `WHERE user_id=$1 `
		args = append(args, userID)
	}
	q += `ORDER BY created_at DESC LIMIT 100`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
func (s *Store) ClaimJob(ctx context.Context) (string, string, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)
	var id, kind string
	err = tx.QueryRow(ctx, `SELECT order_id::text,kind FROM jobs WHERE status='queued' AND run_after<=now() ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id, &kind)
	if err != nil {
		return "", "", err
	}
	if _, err = tx.Exec(ctx, `UPDATE jobs SET status='processing',attempts=attempts+1,locked_at=now() WHERE order_id=$1`, id); err != nil {
		return "", "", err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", "", err
	}
	return id, kind, nil
}
func (s *Store) JobDone(ctx context.Context, orderID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM jobs WHERE order_id=$1`, orderID)
	return err
}
func (s *Store) MarkProcessing(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE orders SET fulfillment_status='processing',updated_at=now() WHERE id=$1`, id)
	return err
}
func (s *Store) MarkWaitingFunds(ctx context.Context, id string, amount int64) error {
	_, err := s.Pool.Exec(ctx, `UPDATE orders SET fulfillment_status='waiting_funds',updated_at=now() WHERE id=$1`, id)
	if err == nil {
		_, err = s.Pool.Exec(ctx, `INSERT INTO funding_requests(order_id,amount_kopecks) VALUES($1,$2) ON CONFLICT DO NOTHING`, id, amount)
	}
	return err
}
func (s *Store) MarkManual(ctx context.Context, id string, reason string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE orders SET fulfillment_status='manual_review',updated_at=now() WHERE id=$1`, id)
	if err == nil {
		_, err = s.Pool.Exec(ctx, `UPDATE jobs SET status='failed',last_error=$2 WHERE order_id=$1`, id, reason)
	}
	return err
}
func (s *Store) Complete(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE orders SET fulfillment_status='completed',updated_at=now() WHERE id=$1`, id)
	if err == nil {
		err = s.ReleaseReservation(ctx, id)
	}
	if err == nil {
		err = s.JobDone(ctx, id)
	}
	return err
}
func (s *Store) Retry(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE orders SET fulfillment_status='queued',updated_at=now() WHERE id=$1 AND fulfillment_status IN ('waiting_funds','manual_review','failed')`, id)
	if err == nil {
		_, err = s.Pool.Exec(ctx, `INSERT INTO jobs(order_id,kind) VALUES($1,'fulfill') ON CONFLICT(order_id) DO UPDATE SET status='queued',run_after=now(),last_error=NULL`, id)
	}
	return err
}
func (s *Store) SetRefundPending(ctx context.Context, id string) error {
	r, err := s.Pool.Exec(ctx, `UPDATE orders SET payment_status='refund_pending',updated_at=now() WHERE id=$1 AND payment_status='confirmed' AND fulfillment_status IN ('waiting_funds','manual_review','failed')`, id)
	if err == nil && r.RowsAffected() == 0 {
		return errors.New("refund is not allowed for this order")
	}
	return err
}
func (s *Store) SetRefunded(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE orders SET payment_status='refunded',updated_at=now() WHERE id=$1 AND payment_status='refund_pending'`, id)
	if err == nil {
		err = s.ReleaseReservation(ctx, id)
	}
	return err
}

func (s *Store) AddAudit(ctx context.Context, orderID string, actorID int64, action string, details any) error {
	b, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO audit_log(order_id,actor_user_id,action,details) VALUES($1,$2,$3,$4)`, orderID, actorID, action, b)
	return err
}

type PricingSettings struct {
	MarkupBPS       int64
	FixedFeeKopecks int64
	UpdatedBy       *int64
	UpdatedAt       time.Time
}

// EnsurePricingSettings uses the environment values only for the first
// bootstrap. An operator's saved values always survive process restarts.
func (s *Store) EnsurePricingSettings(ctx context.Context, markupBPS, fixedFeeKopecks int64) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO pricing_settings(id,markup_bps,fixed_fee_kopecks)
		VALUES(1,$1,$2)
		ON CONFLICT(id) DO NOTHING`, markupBPS, fixedFeeKopecks)
	return err
}

func (s *Store) GetPricingSettings(ctx context.Context) (PricingSettings, error) {
	var p PricingSettings
	err := s.Pool.QueryRow(ctx, `
		SELECT markup_bps,fixed_fee_kopecks,updated_by,updated_at
		FROM pricing_settings WHERE id=1`).Scan(&p.MarkupBPS, &p.FixedFeeKopecks, &p.UpdatedBy, &p.UpdatedAt)
	return p, err
}

func (s *Store) UpdatePricingSettings(ctx context.Context, actorID, markupBPS, fixedFeeKopecks int64) (PricingSettings, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return PricingSettings{}, err
	}
	defer tx.Rollback(ctx)

	var previous PricingSettings
	if err = tx.QueryRow(ctx, `
		SELECT markup_bps,fixed_fee_kopecks,updated_by,updated_at
		FROM pricing_settings WHERE id=1 FOR UPDATE`).Scan(&previous.MarkupBPS, &previous.FixedFeeKopecks, &previous.UpdatedBy, &previous.UpdatedAt); err != nil {
		return PricingSettings{}, err
	}

	var current PricingSettings
	err = tx.QueryRow(ctx, `
		UPDATE pricing_settings
		SET markup_bps=$1,fixed_fee_kopecks=$2,updated_by=$3,updated_at=now()
		WHERE id=1
		RETURNING markup_bps,fixed_fee_kopecks,updated_by,updated_at`, markupBPS, fixedFeeKopecks, actorID).
		Scan(&current.MarkupBPS, &current.FixedFeeKopecks, &current.UpdatedBy, &current.UpdatedAt)
	if err != nil {
		return PricingSettings{}, err
	}

	details, err := json.Marshal(map[string]any{
		"previous_markup_bps":        previous.MarkupBPS,
		"previous_fixed_fee_kopecks": previous.FixedFeeKopecks,
		"markup_bps":                 current.MarkupBPS,
		"fixed_fee_kopecks":          current.FixedFeeKopecks,
	})
	if err != nil {
		return PricingSettings{}, err
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO audit_log(order_id,actor_user_id,action,details)
		VALUES(NULL,$1,'pricing_settings_updated',$2)`, actorID, details); err != nil {
		return PricingSettings{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return PricingSettings{}, err
	}
	return current, nil
}

type SteamAccount struct {
	UserID          int64
	SteamLogin      string
	LastValidatedAt time.Time
}

func (s *Store) GetSteamAccount(ctx context.Context, userID int64) (SteamAccount, error) {
	var a SteamAccount
	err := s.Pool.QueryRow(ctx, `SELECT user_id,steam_login,last_validated_at FROM steam_accounts WHERE user_id=$1`, userID).Scan(&a.UserID, &a.SteamLogin, &a.LastValidatedAt)
	return a, err
}
func (s *Store) UpsertSteamAccount(ctx context.Context, userID int64, login string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO steam_accounts(user_id,steam_login,last_validated_at) VALUES($1,$2,now()) ON CONFLICT(user_id) DO UPDATE SET steam_login=EXCLUDED.steam_login,last_validated_at=now(),updated_at=now()`, userID, login)
	return err
}
func (s *Store) DeleteSteamAccount(ctx context.Context, userID int64) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM steam_accounts WHERE user_id=$1`, userID)
	return err
}

type ProviderSnapshot struct {
	ID                            int64
	Provider                      string
	BalanceKopecks, SampleKopecks int64
	ExchangeRate, USDPrice        float64
	Payload                       []byte
	Source                        string
	ActorUserID                   *int64
	CreatedAt                     time.Time
}

func (s *Store) CreateProviderSnapshot(ctx context.Context, p ProviderSnapshot) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO provider_snapshots(provider,balance_kopecks,sample_kopecks,exchange_rate,usd_price,payload,source,actor_user_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, p.Provider, p.BalanceKopecks, p.SampleKopecks, p.ExchangeRate, p.USDPrice, p.Payload, p.Source, p.ActorUserID)
	return err
}
func (s *Store) LatestProviderSnapshot(ctx context.Context, provider string) (ProviderSnapshot, error) {
	var p ProviderSnapshot
	err := s.Pool.QueryRow(ctx, `SELECT id,provider,balance_kopecks,sample_kopecks,exchange_rate,usd_price,payload,source,actor_user_id,created_at FROM provider_snapshots WHERE provider=$1 ORDER BY created_at DESC LIMIT 1`, provider).Scan(&p.ID, &p.Provider, &p.BalanceKopecks, &p.SampleKopecks, &p.ExchangeRate, &p.USDPrice, &p.Payload, &p.Source, &p.ActorUserID, &p.CreatedAt)
	return p, err
}

type AdminOverview struct {
	BalanceKopecks, ReservedKopecks, AvailableKopecks int64
	ExchangeRate, USDPrice                            float64
	SnapshotAt                                        *time.Time
}

func (s *Store) AdminOverview(ctx context.Context) (AdminOverview, error) {
	var o AdminOverview
	var snap ProviderSnapshot
	if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount_kopecks),0) FROM balance_reservations WHERE status='active'`).Scan(&o.ReservedKopecks); err != nil {
		return o, err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT balance_kopecks,exchange_rate,usd_price,created_at FROM provider_snapshots WHERE provider='ggp' ORDER BY created_at DESC LIMIT 1`).Scan(&o.BalanceKopecks, &o.ExchangeRate, &o.USDPrice, &snap.CreatedAt); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return o, err
	}
	if snap.CreatedAt.IsZero() {
		o.AvailableKopecks = -o.ReservedKopecks
	} else {
		o.SnapshotAt = &snap.CreatedAt
		o.AvailableKopecks = o.BalanceKopecks*90/100 - o.ReservedKopecks
	}
	if o.AvailableKopecks < 0 {
		o.AvailableKopecks = 0
	}
	return o, nil
}

type OrderFilter struct {
	UserID                                   int64
	Admin                                    bool
	PaymentStatus, FulfillmentStatus, Search string
	Limit, Offset                            int
}

func (s *Store) ListOrdersFiltered(ctx context.Context, f OrderFilter) ([]domain.Order, error) {
	q := `SELECT ` + orderCols + ` FROM orders WHERE 1=1`
	args := []any{}
	if !f.Admin {
		args = append(args, f.UserID)
		q += fmt.Sprintf(" AND user_id=$%d", len(args))
	}
	if f.PaymentStatus != "" {
		args = append(args, f.PaymentStatus)
		q += fmt.Sprintf(" AND payment_status=$%d", len(args))
	}
	if f.FulfillmentStatus != "" {
		args = append(args, f.FulfillmentStatus)
		q += fmt.Sprintf(" AND fulfillment_status=$%d", len(args))
	}
	if strings.TrimSpace(f.Search) != "" {
		args = append(args, "%"+strings.TrimSpace(f.Search)+"%")
		q += fmt.Sprintf(" AND (steam_login ILIKE $%d OR id::text ILIKE $%d)", len(args), len(args))
	}
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	args = append(args, limit, offset)
	q += fmt.Sprintf(" ORDER BY created_at DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
