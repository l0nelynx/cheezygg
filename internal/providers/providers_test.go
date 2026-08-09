package providers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPGGPParsesCurrentQuoteAndScalarBalance(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/token":
			fmt.Fprint(w, `{"access_token":"test-token"}`)
		case "/api/get_amount":
			if r.Header.Get("Authorization") != "Bearer test-token" {
				http.Error(w, "missing auth", http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, `{"exchange_rate":81.98,"usd_price":12.2}`)
		case "/api/check_balance":
			fmt.Fprint(w, `0.0`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	g := &HTTPGGP{BaseURL: ts.URL, Username: "user", Password: "pass", Client: ts.Client()}
	quote, err := g.QuoteSteam(context.Background(), 100000)
	if err != nil {
		t.Fatalf("quote: %v", err)
	}
	if quote.CreditUSDCents != 1220 {
		t.Fatalf("credit cents = %d, want 1220", quote.CreditUSDCents)
	}
	balance, err := g.Balance(context.Background())
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if balance.RubKopecks != 0 {
		t.Fatalf("balance kopecks = %d, want 0", balance.RubKopecks)
	}
}

func TestHTTPPaymentRefundCheckAndCancel(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-MerchantId") != "merchant" || r.Header.Get("X-Secret") != "secret" {
			http.Error(w, "bad auth", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/transaction/tx-1/cancel-supported":
			if r.Method != http.MethodGet {
				t.Errorf("check method = %s", r.Method)
			}
			fmt.Fprint(w, `{"supported":true,"totalDeductUsdt":0.0123}`)
		case "/transaction/tx-1/cancel":
			if r.Method != http.MethodPost {
				t.Errorf("cancel method = %s", r.Method)
			}
			fmt.Fprint(w, `{"accepted":false,"manualControlRequired":true,"message":"Возврат в процессе"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	p := &HTTPPayment{BaseURL: ts.URL, MerchantID: "merchant", Secret: "secret", Client: ts.Client()}
	check, err := p.CheckCancelSupported(context.Background(), "tx-1")
	if err != nil || !check.Supported || check.TotalDeductUSDT != 0.0123 {
		t.Fatalf("unexpected refund check: %+v, %v", check, err)
	}
	result, err := p.Cancel(context.Background(), "tx-1")
	if err != nil || result.Accepted || !result.ManualControlRequired {
		t.Fatalf("unexpected cancel result: %+v, %v", result, err)
	}
}
