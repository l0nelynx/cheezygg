package httpserver

import (
	"cheezygg/internal/app"
	"cheezygg/internal/config"
	"cheezygg/internal/domain"
	"cheezygg/internal/providers"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed templates/*.html
var templateFS embed.FS

type Server struct {
	App         *app.App
	C           config.Config
	T           *template.Template
	MockPayment *providers.MockPayment
}

func New(a *app.App, c config.Config, m *providers.MockPayment) *Server {
	t := template.Must(template.New("pages").Funcs(template.FuncMap{"div": func(v int64, d int64) float64 { return float64(v) / float64(d) }}).ParseFS(templateFS, "templates/*.html"))
	return &Server{App: a, C: c, T: t, MockPayment: m}
}
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.spa)
	mux.HandleFunc("GET /register", s.spa)
	mux.HandleFunc("GET /login", s.spa)
	mux.HandleFunc("GET /dashboard", s.spa)
	mux.HandleFunc("GET /account", s.spa)
	mux.HandleFunc("GET /privacy", s.spa)
	mux.HandleFunc("GET /terms", s.spa)
	mux.HandleFunc("GET /refunds", s.spa)
	mux.HandleFunc("GET /admin", s.spa)
	mux.HandleFunc("GET /orders/{id}", s.spa)
	mux.HandleFunc("GET /api/v1/csrf", s.apiCSRF)
	mux.HandleFunc("POST /api/v1/auth/register", s.apiRegister)
	mux.HandleFunc("POST /api/v1/auth/login", s.apiLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.apiLogout)
	mux.HandleFunc("GET /api/v1/me", s.apiMe)
	mux.HandleFunc("POST /api/v1/quotes", s.apiCreateQuote)
	mux.HandleFunc("GET /api/v1/orders", s.apiOrders)
	mux.HandleFunc("POST /api/v1/orders", s.apiCheckout)
	mux.HandleFunc("GET /api/v1/orders/{id}", s.apiOrder)
	mux.HandleFunc("GET /api/v1/profile/steam-account", s.apiSteamAccount)
	mux.HandleFunc("PUT /api/v1/profile/steam-account", s.apiSaveSteamAccount)
	mux.HandleFunc("DELETE /api/v1/profile/steam-account", s.apiDeleteSteamAccount)
	mux.HandleFunc("POST /api/v1/profile/password", s.apiChangePassword)
	mux.HandleFunc("GET /api/v1/admin/overview", s.apiAdminOverview)
	mux.HandleFunc("GET /api/v1/admin/pricing", s.apiAdminPricing)
	mux.HandleFunc("PUT /api/v1/admin/pricing", s.apiUpdateAdminPricing)
	mux.HandleFunc("GET /api/v1/admin/orders", s.apiAdminOrders)
	mux.HandleFunc("POST /api/v1/admin/provider-snapshot/refresh", s.apiProviderRefresh)
	mux.HandleFunc("POST /api/v1/admin/orders/{id}/retry", s.apiAdminRetry)
	mux.HandleFunc("POST /api/v1/admin/orders/{id}/manual", s.apiAdminManual)
	mux.HandleFunc("POST /api/v1/admin/orders/{id}/refund/check", s.apiRefundCheck)
	mux.HandleFunc("POST /api/v1/admin/orders/{id}/refund/confirm", s.apiRefundConfirm)
	mux.HandleFunc("POST /logout", s.logout)
	mux.HandleFunc("POST /register", s.registerPost)
	mux.HandleFunc("POST /login", s.loginPost)
	mux.HandleFunc("POST /quote", s.quote)
	mux.HandleFunc("POST /checkout", s.checkout)
	mux.HandleFunc("POST /webhooks/platega", s.webhook)
	mux.HandleFunc("GET /payment/success", s.paymentReturn)
	mux.HandleFunc("GET /payment/failure", s.paymentReturn)
	mux.HandleFunc("GET /admin/orders", s.adminOrders)
	mux.HandleFunc("POST /admin/orders/{id}/retry", s.retry)
	mux.HandleFunc("POST /admin/orders/{id}/manual", s.manual)
	mux.HandleFunc("POST /admin/orders/{id}/refund", s.refund)
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK); w.Write([]byte("ok")) })
	mux.HandleFunc("GET /health/ready", s.ready)
	mux.Handle("GET /assets/", http.StripPrefix("/", http.FileServer(http.Dir(s.C.FrontendDir))))
	mux.HandleFunc("GET /logo.svg", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(s.C.FrontendDir, "logo.svg"))
	})
	if s.MockPayment != nil {
		mux.HandleFunc("GET /dev/payments/{id}", s.devPayment)
	}
	return withRateLimit(withCSRF(withRequestID(mux)))
}

func withRateLimit(next http.Handler) http.Handler {
	var mu sync.Mutex
	seen := map[string]struct {
		started time.Time
		count   int
	}{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path != "/webhooks/platega" {
			key := r.RemoteAddr
			mu.Lock()
			v := seen[key]
			if time.Since(v.started) > time.Minute {
				v = struct {
					started time.Time
					count   int
				}{started: time.Now()}
			}
			v.count++
			seen[key] = v
			mu.Unlock()
			if v.count > 60 {
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-ID", randomID())
		next.ServeHTTP(w, r)
	})
}
func randomID() string { b := make([]byte, 8); _, _ = rand.Read(b); return hex.EncodeToString(b) }
func (s *Server) csrf(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie("cheezygg_csrf"); err == nil && c.Value != "" {
		return c.Value
	}
	v := randomID() + randomID()
	http.SetCookie(w, &http.Cookie{Name: "cheezygg_csrf", Value: v, Path: "/", SameSite: http.SameSiteLaxMode, Secure: s.C.CookieSecure})
	return v
}
func withCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			next.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/webhooks/platega" {
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie("cheezygg_csrf")
		token := r.Header.Get("X-CSRF-Token")
		if token == "" {
			token = r.FormValue("csrf")
		}
		if err != nil || subtle.ConstantTimeCompare([]byte(token), []byte(c.Value)) != 1 {
			http.Error(w, "csrf validation failed", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Server) user(r *http.Request) (int64, bool) {
	c, err := r.Cookie("cheezygg_session")
	if err != nil {
		return 0, false
	}
	id, ok, _ := s.App.Store.UserBySession(r.Context(), c.Value)
	return id, ok
}
func (s *Server) require(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := s.user(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return 0, false
	}
	return id, true
}
func (s *Server) admin(r *http.Request) (int64, bool) {
	id, ok := s.user(r)
	if !ok {
		return 0, false
	}
	yes, _ := s.App.Store.IsAdmin(r.Context(), id)
	return id, yes
}
func (s *Server) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.T.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), 500)
	}
}

type pageData struct {
	CSRF     string
	UserID   int64
	Error    string
	Orders   []domain.Order
	Order    domain.Order
	Quote    domain.Quote
	LoggedIn bool
	Admin    bool
	Flash    string
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	id, ok := s.user(r)
	s.render(w, "home.html", pageData{CSRF: s.csrf(w, r), UserID: id, LoggedIn: ok})
}
func (s *Server) spa(w http.ResponseWriter, r *http.Request) {
	index := filepath.Join(s.C.FrontendDir, "index.html")
	if _, err := os.Stat(index); err == nil {
		http.ServeFile(w, r, index)
		return
	}
	s.home(w, r)
}
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	s.render(w, "register.html", pageData{CSRF: s.csrf(w, r), Error: r.URL.Query().Get("error")})
}
func (s *Server) registerPost(w http.ResponseWriter, r *http.Request) {
	if _, err := s.App.Register(r.Context(), r.FormValue("email"), r.FormValue("password")); err != nil {
		http.Redirect(w, r, "/register?error="+urlQuery(err.Error()), 303)
		return
	}
	http.Redirect(w, r, "/login", 303)
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	s.render(w, "login.html", pageData{CSRF: s.csrf(w, r), Error: r.URL.Query().Get("error")})
}
func (s *Server) loginPost(w http.ResponseWriter, r *http.Request) {
	_, token, err := s.App.Login(r.Context(), r.FormValue("email"), r.FormValue("password"))
	if err != nil {
		http.Redirect(w, r, "/login?error=invalid+credentials", 303)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "cheezygg_session", Value: token, Path: "/", HttpOnly: true, Secure: s.C.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: int(s.C.SessionTTL.Seconds())})
	http.Redirect(w, r, "/dashboard", 303)
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("cheezygg_session"); err == nil {
		_ = s.App.Store.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "cheezygg_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	http.Redirect(w, r, "/", 303)
}
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	id, ok := s.require(w, r)
	if !ok {
		return
	}
	orders, _ := s.App.Store.ListOrders(r.Context(), id, false)
	s.render(w, "dashboard.html", pageData{CSRF: s.csrf(w, r), UserID: id, Orders: orders, LoggedIn: true})
}
func parseKopecks(v string) (int64, error) {
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(v), ",", "."), 64)
	return int64(f * 100), err
}
func (s *Server) quote(w http.ResponseWriter, r *http.Request) {
	id, ok := s.require(w, r)
	if !ok {
		return
	}
	base, err := parseKopecks(r.FormValue("amount"))
	if err != nil {
		http.Redirect(w, r, "/dashboard?error=invalid+amount", 303)
		return
	}
	q, err := s.App.CreateQuote(r.Context(), id, r.FormValue("steam_login"), base)
	if err != nil {
		s.render(w, "dashboard.html", pageData{CSRF: s.csrf(w, r), Error: err.Error(), LoggedIn: true})
		return
	}
	s.render(w, "quote.html", pageData{CSRF: s.csrf(w, r), Quote: q, LoggedIn: true})
}
func (s *Server) checkout(w http.ResponseWriter, r *http.Request) {
	id, ok := s.require(w, r)
	if !ok {
		return
	}
	o, err := s.App.Checkout(r.Context(), id, r.FormValue("quote_id"))
	if err != nil {
		s.render(w, "quote.html", pageData{CSRF: s.csrf(w, r), Error: err.Error(), LoggedIn: true})
		return
	}
	http.Redirect(w, r, "/orders/"+o.ID, 303)
}
func (s *Server) order(w http.ResponseWriter, r *http.Request) {
	id, ok := s.require(w, r)
	if !ok {
		return
	}
	o, err := s.App.Store.GetUserOrder(r.Context(), r.PathValue("id"), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.render(w, "order.html", pageData{CSRF: s.csrf(w, r), Order: o, LoggedIn: true})
}
func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	if s.C.ProviderMode == "live" {
		merchantOK := subtle.ConstantTimeCompare([]byte(r.Header.Get("X-MerchantId")), []byte(s.C.PlategaMerchantID)) == 1
		secretOK := subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Secret")), []byte(s.C.PlategaSecret)) == 1
		if !merchantOK || !secretOK {
			http.Error(w, "unauthorized", 401)
			return
		}
	}
	var p struct {
		ID       string  `json:"id"`
		Status   string  `json:"status"`
		Amount   float64 `json:"amount"`
		Currency string  `json:"currency"`
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, "bad payload", 400)
		return
	}
	raw, _ := json.Marshal(p)
	_ = s.App.PaymentEvent(r.Context(), providers.PaymentEvent{TransactionID: p.ID, Status: p.Status, AmountKopecks: int64(p.Amount * 100), Currency: p.Currency, Raw: raw})
	w.WriteHeader(200)
}
func (s *Server) paymentReturn(w http.ResponseWriter, r *http.Request) {
	s.render(w, "return.html", pageData{LoggedIn: true})
}
func (s *Server) adminOrders(w http.ResponseWriter, r *http.Request) {
	id, ok := s.admin(r)
	if !ok {
		http.Error(w, "forbidden", 403)
		return
	}
	orders, _ := s.App.Store.ListOrders(r.Context(), id, true)
	s.render(w, "admin.html", pageData{CSRF: s.csrf(w, r), Orders: orders, Admin: true, LoggedIn: true})
}
func (s *Server) retry(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.admin(r)
	if !ok {
		http.Error(w, "forbidden", 403)
		return
	}
	id := r.PathValue("id")
	_ = s.App.Retry(r.Context(), id)
	_ = s.App.Store.AddAudit(r.Context(), id, actor, "retry", map[string]string{"source": "admin"})
	http.Redirect(w, r, "/admin/orders", 303)
}
func (s *Server) manual(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.admin(r)
	if !ok {
		http.Error(w, "forbidden", 403)
		return
	}
	id := r.PathValue("id")
	_ = s.App.ManualReview(r.Context(), id, "operator requested manual review")
	_ = s.App.Store.AddAudit(r.Context(), id, actor, "manual_review", map[string]string{"source": "admin"})
	http.Redirect(w, r, "/admin/orders", 303)
}
func (s *Server) refund(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.admin(r)
	if !ok {
		http.Error(w, "forbidden", 403)
		return
	}
	id := r.PathValue("id")
	_ = s.App.Refund(r.Context(), id)
	_ = s.App.Store.AddAudit(r.Context(), id, actor, "refund", map[string]string{"source": "admin"})
	http.Redirect(w, r, "/admin/orders", 303)
}
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	if err := s.App.Store.Pool.Ping(r.Context()); err != nil {
		http.Error(w, "not ready", 503)
		return
	}
	w.WriteHeader(200)
	w.Write([]byte("ready"))
}
func (s *Server) devPayment(w http.ResponseWriter, r *http.Request) {
	if s.C.ProviderMode != "mock" {
		http.NotFound(w, r)
		return
	}
	id, ok := s.require(w, r)
	if !ok {
		return
	}
	_ = id
	tx := r.PathValue("id")
	s.MockPayment.Confirm(tx)
	e, _ := s.MockPayment.GetPayment(r.Context(), tx)
	_ = s.App.PaymentEvent(r.Context(), e)
	http.Redirect(w, r, "/dashboard", 303)
}
func urlQuery(v string) string {
	return strings.ReplaceAll(strings.ReplaceAll(v, " ", "+"), "&", "%26")
}
