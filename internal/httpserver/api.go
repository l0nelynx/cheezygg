package httpserver

import (
	"cheezygg/internal/app"
	"cheezygg/internal/domain"
	"cheezygg/internal/store"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

type apiUserDTO struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Admin bool   `json:"admin"`
}
type apiOrderDTO struct {
	ID                  string  `json:"id"`
	SteamLogin          string  `json:"steam_login"`
	BaseKopecks         int64   `json:"base_kopecks"`
	ProviderCostKopecks int64   `json:"provider_cost_kopecks"`
	CreditUSDCents      int64   `json:"credit_usd_cents"`
	PaymentKopecks      int64   `json:"payment_kopecks"`
	PaymentStatus       string  `json:"payment_status"`
	FulfillmentStatus   string  `json:"fulfillment_status"`
	PaymentURL          string  `json:"payment_url,omitempty"`
	ExchangeRate        float64 `json:"exchange_rate"`
	CreatedAt           string  `json:"created_at"`
}
type apiQuoteDTO struct {
	ID                  string  `json:"id"`
	SteamLogin          string  `json:"steam_login"`
	BaseKopecks         int64   `json:"base_kopecks"`
	ProviderCostKopecks int64   `json:"provider_cost_kopecks"`
	CreditUSDCents      int64   `json:"credit_usd_cents"`
	PaymentKopecks      int64   `json:"payment_kopecks"`
	ExchangeRate        float64 `json:"exchange_rate"`
	ExpiresAt           string  `json:"expires_at"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func readJSON(r *http.Request, value any) error {
	if r.Body == nil {
		return errors.New("empty body")
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(value)
}
func apiErr(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	status, code, message := http.StatusBadRequest, "request_error", "Не удалось выполнить запрос"
	var capacity app.BalanceCapacityError
	if errors.As(err, &capacity) {
		status, code = http.StatusConflict, "insufficient_provider_capacity"
		message = "Сейчас можно оформить пополнение максимум на " + formatRub(capacity.AvailableKopecks) + ". Выберите меньшую сумму или повторите попытку позже. Платёж пока не создан."
	}
	if strings.Contains(err.Error(), "quote expired") {
		code, message = "quote_expired", "Расчёт устарел. Получите новую цену перед оплатой."
	}
	if strings.Contains(err.Error(), "Steam-логин") || strings.Contains(err.Error(), "steam login") {
		code, message = "invalid_steam_login", "Не удалось проверить Steam-логин. Проверьте написание и попробуйте снова."
	}
	if strings.Contains(err.Error(), "refund") || strings.Contains(err.Error(), "возврат") {
		code, message = "refund_not_allowed", err.Error()
	}
	if errors.Is(err, app.ErrInvalidPricingSettings) {
		code, message = "invalid_pricing_settings", "Комиссия должна быть от 0 до 100%, фиксированная часть — от 0 до 10 000 ₽."
	}
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}
func formatRub(k int64) string { return strconv.FormatFloat(float64(k)/100, 'f', 2, 64) + " ₽" }
func orderDTO(o domain.Order) apiOrderDTO {
	return apiOrderDTO{ID: o.ID, SteamLogin: o.SteamLogin, BaseKopecks: o.BaseKopecks, ProviderCostKopecks: o.ProviderCostKopecks, CreditUSDCents: o.CreditUSDCents, PaymentKopecks: o.PaymentKopecks, PaymentStatus: string(o.PaymentStatus), FulfillmentStatus: string(o.FulfillmentStatus), PaymentURL: o.PaymentURL, ExchangeRate: o.ExchangeRate, CreatedAt: o.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00")}
}
func quoteDTO(q domain.Quote) apiQuoteDTO {
	return apiQuoteDTO{ID: q.ID, SteamLogin: q.SteamLogin, BaseKopecks: q.BaseKopecks, ProviderCostKopecks: q.ProviderCostKopecks, CreditUSDCents: q.CreditUSDCents, PaymentKopecks: q.PaymentKopecks, ExchangeRate: q.ExchangeRate, ExpiresAt: q.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z07:00")}
}
func (s *Server) apiCSRF(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"csrf": s.csrf(w, r)})
}
func (s *Server) apiRegister(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &in); err != nil {
		apiErr(w, err)
		return
	}
	if _, err := s.App.Register(r.Context(), in.Email, in.Password); err != nil {
		apiErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"message": "Аккаунт создан"})
}
func (s *Server) apiLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &in); err != nil {
		apiErr(w, err)
		return
	}
	id, token, err := s.App.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_credentials", "message": "Неверный email или пароль"})
		return
	}
	admin, _ := s.App.Store.IsAdmin(r.Context(), id)
	http.SetCookie(w, &http.Cookie{Name: "cheezygg_session", Value: token, Path: "/", HttpOnly: true, Secure: s.C.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: int(s.C.SessionTTL.Seconds())})
	writeJSON(w, http.StatusOK, map[string]any{"user": apiUserDTO{ID: id, Email: strings.ToLower(strings.TrimSpace(in.Email)), Admin: admin}})
}
func (s *Server) apiLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("cheezygg_session"); err == nil {
		_ = s.App.Store.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "cheezygg_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.C.CookieSecure, SameSite: http.SameSiteLaxMode})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
func (s *Server) apiMe(w http.ResponseWriter, r *http.Request) {
	id, ok := s.user(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized", "message": "Требуется вход"})
		return
	}
	var email string
	err := s.App.Store.Pool.QueryRow(r.Context(), `SELECT email FROM users WHERE id=$1`, id).Scan(&email)
	if err != nil {
		apiErr(w, err)
		return
	}
	admin, _ := s.App.Store.IsAdmin(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"user": apiUserDTO{ID: id, Email: email, Admin: admin}})
}
func (s *Server) requireAPIUser(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := s.user(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized", "message": "Требуется вход"})
		return 0, false
	}
	return id, true
}
func (s *Server) requireAPIAdmin(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := s.requireAPIUser(w, r)
	if !ok {
		return 0, false
	}
	admin, _ := s.App.Store.IsAdmin(r.Context(), id)
	if !admin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden", "message": "Недостаточно прав"})
		return 0, false
	}
	return id, true
}
func (s *Server) apiCreateQuote(w http.ResponseWriter, r *http.Request) {
	id, authenticated := s.user(r)
	var in struct {
		SteamLogin string  `json:"steam_login"`
		Amount     float64 `json:"amount"`
	}
	if err := readJSON(r, &in); err != nil {
		apiErr(w, err)
		return
	}
	var q domain.Quote
	var err error
	if authenticated {
		q, err = s.App.CreateQuote(r.Context(), id, in.SteamLogin, int64(in.Amount*100))
	} else {
		q, err = s.App.PreviewQuote(r.Context(), in.SteamLogin, int64(in.Amount*100))
	}
	if err != nil {
		apiErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"quote": quoteDTO(q)})
}

func (s *Server) apiChangePassword(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIUser(w, r)
	if !ok {
		return
	}
	var in struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := readJSON(r, &in); err != nil {
		apiErr(w, err)
		return
	}
	if err := s.App.ChangePassword(r.Context(), id, in.CurrentPassword, in.NewPassword); err != nil {
		if strings.Contains(err.Error(), "current password") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_current_password", "message": "Текущий пароль указан неверно"})
			return
		}
		apiErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Пароль изменён"})
}
func (s *Server) apiOrders(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIUser(w, r)
	if !ok {
		return
	}
	orders, err := s.App.Store.ListOrdersFiltered(r.Context(), store.OrderFilter{UserID: id, Limit: 100})
	if err != nil {
		apiErr(w, err)
		return
	}
	out := make([]apiOrderDTO, 0, len(orders))
	for _, o := range orders {
		out = append(out, orderDTO(o))
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": out})
}
func (s *Server) apiCheckout(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIUser(w, r)
	if !ok {
		return
	}
	var in struct {
		QuoteID string `json:"quote_id"`
	}
	if err := readJSON(r, &in); err != nil {
		apiErr(w, err)
		return
	}
	o, err := s.App.Checkout(r.Context(), id, in.QuoteID)
	if err != nil {
		apiErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"order": orderDTO(o)})
}
func (s *Server) apiOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIUser(w, r)
	if !ok {
		return
	}
	o, err := s.App.Store.GetUserOrder(r.Context(), r.PathValue("id"), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": orderDTO(o)})
}
func (s *Server) apiSteamAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIUser(w, r)
	if !ok {
		return
	}
	a, err := s.App.SteamAccount(r.Context(), id)
	if err != nil {
		apiErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"steam_login": a.SteamLogin, "last_validated_at": a.LastValidatedAt})
}
func (s *Server) apiSaveSteamAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIUser(w, r)
	if !ok {
		return
	}
	var in struct {
		SteamLogin string `json:"steam_login"`
	}
	if err := readJSON(r, &in); err != nil {
		apiErr(w, err)
		return
	}
	if err := s.App.SaveSteamAccount(r.Context(), id, in.SteamLogin); err != nil {
		apiErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"steam_login": strings.TrimSpace(in.SteamLogin), "message": "Steam-логин проверен и сохранён"})
}
func (s *Server) apiDeleteSteamAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIUser(w, r)
	if !ok {
		return
	}
	if err := s.App.DeleteSteamAccount(r.Context(), id); err != nil {
		apiErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
func (s *Server) apiAdminOverview(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAPIAdmin(w, r); !ok {
		return
	}
	o, err := s.App.Store.AdminOverview(r.Context())
	if err != nil {
		apiErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"balance_kopecks": o.BalanceKopecks, "reserved_kopecks": o.ReservedKopecks, "available_kopecks": o.AvailableKopecks, "exchange_rate": o.ExchangeRate, "usd_price": o.USDPrice, "snapshot_at": o.SnapshotAt})
}
func (s *Server) apiAdminPricing(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAPIAdmin(w, r); !ok {
		return
	}
	p, err := s.App.PricingSettings(r.Context())
	if err != nil {
		apiErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"markup_bps":        p.MarkupBPS,
		"fixed_fee_kopecks": p.FixedFeeKopecks,
		"updated_by":        p.UpdatedBy,
		"updated_at":        p.UpdatedAt,
	})
}
func (s *Server) apiUpdateAdminPricing(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIAdmin(w, r)
	if !ok {
		return
	}
	var in struct {
		MarkupBPS       int64 `json:"markup_bps"`
		FixedFeeKopecks int64 `json:"fixed_fee_kopecks"`
	}
	if err := readJSON(r, &in); err != nil {
		apiErr(w, err)
		return
	}
	p, err := s.App.UpdatePricingSettings(r.Context(), id, in.MarkupBPS, in.FixedFeeKopecks)
	if err != nil {
		apiErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"markup_bps":        p.MarkupBPS,
		"fixed_fee_kopecks": p.FixedFeeKopecks,
		"updated_by":        p.UpdatedBy,
		"updated_at":        p.UpdatedAt,
	})
}
func (s *Server) apiAdminOrders(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAPIAdmin(w, r); !ok {
		return
	}
	f := store.OrderFilter{Admin: true, PaymentStatus: r.URL.Query().Get("payment_status"), FulfillmentStatus: r.URL.Query().Get("fulfillment_status"), Search: r.URL.Query().Get("search"), Limit: 50}
	orders, err := s.App.Store.ListOrdersFiltered(r.Context(), f)
	if err != nil {
		apiErr(w, err)
		return
	}
	out := make([]apiOrderDTO, 0, len(orders))
	for _, o := range orders {
		out = append(out, orderDTO(o))
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": out})
}
func (s *Server) apiProviderRefresh(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIAdmin(w, r)
	if !ok {
		return
	}
	p, err := s.App.RefreshProviderSnapshot(r.Context(), id)
	if err != nil {
		apiErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"balance_kopecks": p.BalanceKopecks, "exchange_rate": p.ExchangeRate, "usd_price": p.USDPrice, "sample_kopecks": p.SampleKopecks, "created_at": p.CreatedAt})
}
func (s *Server) apiAdminRetry(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIAdmin(w, r)
	if !ok {
		return
	}
	orderID := r.PathValue("id")
	if err := s.App.Retry(r.Context(), orderID); err != nil {
		apiErr(w, err)
		return
	}
	_ = s.App.Store.AddAudit(r.Context(), orderID, id, "retry", map[string]string{"source": "admin_api"})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
func (s *Server) apiAdminManual(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIAdmin(w, r)
	if !ok {
		return
	}
	orderID := r.PathValue("id")
	if err := s.App.ManualReview(r.Context(), orderID, "operator requested manual review"); err != nil {
		apiErr(w, err)
		return
	}
	_ = s.App.Store.AddAudit(r.Context(), orderID, id, "manual_review", map[string]string{"source": "admin_api"})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
func (s *Server) apiRefundCheck(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIAdmin(w, r)
	if !ok {
		return
	}
	orderID := r.PathValue("id")
	check, err := s.App.CheckRefund(r.Context(), orderID)
	if err != nil {
		apiErr(w, err)
		return
	}
	_ = s.App.Store.AddAudit(r.Context(), orderID, id, "refund_check", check)
	writeJSON(w, http.StatusOK, check)
}
func (s *Server) apiRefundConfirm(w http.ResponseWriter, r *http.Request) {
	id, ok := s.requireAPIAdmin(w, r)
	if !ok {
		return
	}
	orderID := r.PathValue("id")
	result, err := s.App.ConfirmRefund(r.Context(), orderID)
	if err != nil {
		apiErr(w, err)
		return
	}
	_ = s.App.Store.AddAudit(r.Context(), orderID, id, "refund_confirm", result)
	writeJSON(w, http.StatusOK, result)
}
