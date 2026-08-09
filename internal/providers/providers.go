package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Balance struct{ RubKopecks int64 }
type SteamQuote struct {
	ProviderCostKopecks, CreditUSDCents int64
	ExchangeRate                        float64
	USDPrice                            float64
	Raw                                 json.RawMessage
}
type RefundCheck struct {
	Supported             bool    `json:"supported"`
	TotalDeductUSDT       float64 `json:"totalDeductUsdt"`
	PenaltyNativeAmount   float64 `json:"penaltyNativeAmount"`
	PenaltyNativeCurrency string  `json:"penaltyNativeCurrency"`
	PenaltyUSDT           float64 `json:"penaltyUsdt"`
	BlockReason           string  `json:"blockReason"`
}
type RefundResult struct {
	Accepted              bool   `json:"accepted"`
	ManualControlRequired bool   `json:"manualControlRequired"`
	Message               string `json:"message"`
}
type PaymentIntent struct {
	TransactionID, URL string
	ExpiresAt          time.Time
}
type PaymentEvent struct {
	TransactionID, Status, Currency string
	AmountKopecks                   int64
	Raw                             json.RawMessage
}

type PaymentGateway interface {
	CreatePayment(context.Context, string, int64, int64, string) (PaymentIntent, error)
	GetPayment(context.Context, string) (PaymentEvent, error)
	CheckCancelSupported(context.Context, string) (RefundCheck, error)
	Cancel(context.Context, string) (RefundResult, error)
}
type FulfillmentProvider interface {
	CheckSteamLogin(context.Context, string) error
	QuoteSteam(context.Context, int64) (SteamQuote, error)
	Balance(context.Context) (Balance, error)
	CreateSteamOrder(context.Context, string, int64, string) error
	PaySteamOrder(context.Context, string) error
}
type FundingProvider interface {
	RequestTopUp(context.Context, string, int64) error
}
type Notifier interface {
	Send(context.Context, string) error
}

type MockPayment struct {
	mu     sync.Mutex
	events map[string]PaymentEvent
}

func NewMockPayment() *MockPayment { return &MockPayment{events: map[string]PaymentEvent{}} }
func (m *MockPayment) CreatePayment(_ context.Context, orderID string, amount, _ int64, _ string) (PaymentIntent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx := "mock-" + orderID
	m.events[tx] = PaymentEvent{TransactionID: tx, Status: "PENDING", Currency: "RUB", AmountKopecks: amount}
	return PaymentIntent{TransactionID: tx, URL: "/dev/payments/" + tx, ExpiresAt: time.Now().Add(15 * time.Minute)}, nil
}
func (m *MockPayment) GetPayment(_ context.Context, tx string) (PaymentEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.events[tx]
	if !ok {
		return PaymentEvent{}, errors.New("mock payment not found")
	}
	return e, nil
}
func (m *MockPayment) Refund(_ context.Context, tx string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.events[tx]
	if !ok {
		return errors.New("mock payment not found")
	}
	e.Status = "REFUNDED"
	m.events[tx] = e
	return nil
}
func (m *MockPayment) CheckCancelSupported(_ context.Context, tx string) (RefundCheck, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.events[tx]; !ok {
		return RefundCheck{}, errors.New("mock payment not found")
	}
	return RefundCheck{Supported: true}, nil
}
func (m *MockPayment) Cancel(_ context.Context, tx string) (RefundResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.events[tx]
	if !ok {
		return RefundResult{}, errors.New("mock payment not found")
	}
	e.Status = "REFUNDED"
	m.events[tx] = e
	return RefundResult{Accepted: true, Message: "mock refund accepted"}, nil
}
func (m *MockPayment) Confirm(tx string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.events[tx]; ok {
		e.Status = "CONFIRMED"
		m.events[tx] = e
	}
}

type MockFulfillment struct{ BalanceKopecks int64 }

func (m *MockFulfillment) CheckSteamLogin(_ context.Context, login string) error {
	if strings.TrimSpace(login) == "" || strings.Contains(strings.ToLower(login), "invalid") {
		return errors.New("steam login was rejected")
	}
	return nil
}
func (m *MockFulfillment) QuoteSteam(_ context.Context, base int64) (SteamQuote, error) {
	return SteamQuote{ProviderCostKopecks: base, CreditUSDCents: base / 100, ExchangeRate: 100, USDPrice: float64(base) / 10000}, nil
}
func (m *MockFulfillment) Balance(_ context.Context) (Balance, error) {
	return Balance{RubKopecks: m.BalanceKopecks}, nil
}
func (m *MockFulfillment) CreateSteamOrder(_ context.Context, _ string, _ int64, _ string) error {
	return nil
}
func (m *MockFulfillment) PaySteamOrder(_ context.Context, orderID string) error {
	if strings.Contains(orderID, "fail") {
		return errors.New("mock fulfillment failure")
	}
	return nil
}

type ManualFunding struct{}

func (ManualFunding) RequestTopUp(_ context.Context, _ string, _ int64) error { return nil }

type LogNotifier struct {
	SendFunc func(context.Context, string) error
}

func (n LogNotifier) Send(ctx context.Context, text string) error {
	if n.SendFunc != nil {
		return n.SendFunc(ctx, text)
	}
	return nil
}

type HTTPPayment struct {
	BaseURL, MerchantID, Secret string
	Client                      *http.Client
}

func (p *HTTPPayment) req(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(p.BaseURL, "/")+path, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-MerchantId", p.MerchantID)
	req.Header.Set("X-Secret", p.Secret)
	req.Header.Set("Content-Type", "application/json")
	return p.Client.Do(req)
}
func (p *HTTPPayment) CreatePayment(ctx context.Context, orderID string, amount, userID int64, returnURL string) (PaymentIntent, error) {
	resp, err := p.req(ctx, http.MethodPost, "/v2/transaction/process", map[string]any{"paymentDetails": map[string]any{"amount": float64(amount) / 100, "currency": "RUB"}, "description": "CheezyGG order " + orderID, "return": returnURL + "/payment/success", "failedUrl": returnURL + "/payment/failure", "payload": orderID, "metadata": map[string]any{"userId": strconv.FormatInt(userID, 10)}})
	if err != nil {
		return PaymentIntent{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return PaymentIntent{}, fmt.Errorf("platega create: %s", resp.Status)
	}
	var v struct {
		TransactionID string `json:"transactionId"`
		URL           string `json:"url"`
		ExpiresIn     string `json:"expiresIn"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return PaymentIntent{}, err
	}
	d, _ := time.Parse("15:04:05", v.ExpiresIn)
	expires := 15 * time.Minute
	if d.IsZero() {
		expires = 15 * time.Minute
	} else {
		expires = time.Hour*time.Duration(d.Hour()) + time.Minute*time.Duration(d.Minute()) + time.Second*time.Duration(d.Second())
	}
	return PaymentIntent{TransactionID: v.TransactionID, URL: v.URL, ExpiresAt: time.Now().Add(expires)}, nil
}
func (p *HTTPPayment) GetPayment(ctx context.Context, tx string) (PaymentEvent, error) {
	resp, err := p.req(ctx, http.MethodGet, "/transaction/"+url.PathEscape(tx), nil)
	if err != nil {
		return PaymentEvent{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return PaymentEvent{}, fmt.Errorf("platega status: %s", resp.Status)
	}
	var v struct {
		ID             string `json:"id"`
		Status         string `json:"status"`
		PaymentDetails struct {
			Amount   float64 `json:"amount"`
			Currency string  `json:"currency"`
		} `json:"paymentDetails"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return PaymentEvent{}, err
	}
	return PaymentEvent{TransactionID: v.ID, Status: v.Status, Currency: v.PaymentDetails.Currency, AmountKopecks: int64(v.PaymentDetails.Amount * 100)}, nil
}
func (p *HTTPPayment) CheckCancelSupported(ctx context.Context, tx string) (RefundCheck, error) {
	resp, err := p.req(ctx, http.MethodGet, "/transaction/"+url.PathEscape(tx)+"/cancel-supported", nil)
	if err != nil {
		return RefundCheck{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return RefundCheck{}, fmt.Errorf("platega cancel-supported: %s", resp.Status)
	}
	var result RefundCheck
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return RefundCheck{}, err
	}
	return result, nil
}
func (p *HTTPPayment) Cancel(ctx context.Context, tx string) (RefundResult, error) {
	resp, err := p.req(ctx, http.MethodPost, "/transaction/"+url.PathEscape(tx)+"/cancel", nil)
	if err != nil {
		return RefundResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return RefundResult{}, fmt.Errorf("platega refund: %s", resp.Status)
	}
	var result RefundResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return RefundResult{}, err
	}
	return result, nil
}

type HTTPGGP struct {
	BaseURL, Username, Password string
	ServiceID                   int
	Client                      *http.Client
	mu                          sync.Mutex
	token                       string
}

func (g *HTTPGGP) tokenValue(ctx context.Context) (string, error) {
	g.mu.Lock()
	if g.token != "" {
		t := g.token
		g.mu.Unlock()
		return t, nil
	}
	g.mu.Unlock()
	b, _ := json.Marshal(map[string]string{"username": g.Username, "password": g.Password})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(g.BaseURL, "/")+"/api/token", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("ggp token: %s", resp.Status)
	}
	var v struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return "", err
	}
	if v.AccessToken == "" {
		return "", errors.New("ggp token missing")
	}
	g.mu.Lock()
	g.token = v.AccessToken
	g.mu.Unlock()
	return v.AccessToken, nil
}
func (g *HTTPGGP) call(ctx context.Context, method, path string, body any) ([]byte, error) {
	for attempt := 0; attempt < 2; attempt++ {
		tok, err := g.tokenValue(ctx)
		if err != nil {
			return nil, err
		}
		var r io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(g.BaseURL, "/")+path, r)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		resp, err := g.Client.Do(req)
		if err != nil {
			return nil, err
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == 403 && attempt == 0 {
			g.mu.Lock()
			g.token = ""
			g.mu.Unlock()
			continue
		}
		if resp.StatusCode/100 != 2 {
			return nil, fmt.Errorf("ggp %s: %s", path, resp.Status)
		}
		return data, nil
	}
	return nil, errors.New("ggp unauthorized")
}
func number(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x * 100)
	case json.Number:
		n, _ := x.Float64()
		return int64(n * 100)
	case string:
		n, _ := strconv.ParseFloat(strings.ReplaceAll(x, ",", "."), 64)
		return int64(n * 100)
	}
	return 0
}
func decimal(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case json.Number:
		n, _ := x.Float64()
		return n
	case string:
		n, _ := strconv.ParseFloat(strings.ReplaceAll(x, ",", "."), 64)
		return n
	}
	return 0
}

func decodeNumber(data []byte) (int64, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return 0, false
	}
	n := number(v)
	return n, true
}
func (g *HTTPGGP) CheckSteamLogin(ctx context.Context, login string) error {
	_, err := g.call(ctx, http.MethodPost, "/api/check", map[string]string{"login": login})
	return err
}
func (g *HTTPGGP) QuoteSteam(ctx context.Context, base int64) (SteamQuote, error) {
	data, err := g.call(ctx, http.MethodPost, "/api/get_amount", map[string]any{"amount": float64(base) / 100})
	if err != nil {
		return SteamQuote{}, err
	}
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		return SteamQuote{}, err
	}
	var usd int64
	for _, k := range []string{"usd_price", "amount", "usd", "result", "value"} {
		if x, ok := v[k]; ok {
			usd = number(x)
			if usd > 0 {
				break
			}
		}
	}
	return SteamQuote{ProviderCostKopecks: base, CreditUSDCents: usd, ExchangeRate: decimal(v["exchange_rate"]), USDPrice: decimal(v["usd_price"]), Raw: data}, nil
}
func (g *HTTPGGP) Balance(ctx context.Context) (Balance, error) {
	data, err := g.call(ctx, http.MethodPost, "/api/check_balance", nil)
	if err != nil {
		return Balance{}, err
	}
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		if n, ok := decodeNumber(data); ok {
			return Balance{RubKopecks: n}, nil
		}
		return Balance{}, err
	}
	for _, k := range []string{"balance", "amount", "rub", "RUB"} {
		if x, ok := v[k]; ok {
			return Balance{RubKopecks: number(x)}, nil
		}
	}
	return Balance{}, errors.New("ggp balance field missing")
}
func (g *HTTPGGP) CreateSteamOrder(ctx context.Context, login string, usd int64, customID string) error {
	_, err := g.call(ctx, http.MethodPost, "/api/create_order", map[string]any{"service_id": g.ServiceID, "quantity": float64(usd) / 100, "custom_id": customID, "data": login})
	return err
}
func (g *HTTPGGP) PaySteamOrder(ctx context.Context, customID string) error {
	_, err := g.call(ctx, http.MethodPost, "/api/pay_order", map[string]string{"custom_id": customID})
	return err
}

type TelegramNotifier struct {
	Token, ChatID string
	Client        *http.Client
}

func (n TelegramNotifier) Send(ctx context.Context, text string) error {
	if n.Token == "" || n.ChatID == "" {
		return nil
	}
	b, _ := json.Marshal(map[string]string{"chat_id": n.ChatID, "text": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+n.Token+"/sendMessage", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("telegram: %s", resp.Status)
	}
	return nil
}
