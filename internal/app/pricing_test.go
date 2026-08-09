package app

import (
	"cheezygg/internal/config"
	"cheezygg/internal/providers"
	"context"
	"testing"
)

func TestMockQuotePricing(t *testing.T) {
	c := config.Config{MinOrderKopecks: 10000, MaxOrderKopecks: 1500000, MarkupBPS: 1000}
	a := New(c, nil, nil, &providers.MockFulfillment{}, nil, nil)
	// This test exercises provider semantics without a database by validating the mock quote.
	q, err := a.Fulfillment.QuoteSteam(context.Background(), 10000)
	if err != nil || q.ProviderCostKopecks != 10000 || q.CreditUSDCents != 100 {
		t.Fatalf("unexpected quote: %+v %v", q, err)
	}
}

func TestCalculatePaymentRoundsUp(t *testing.T) {
	if got := calculatePayment(10001, 1000, 0); got != 11002 {
		t.Fatalf("got %d, want 11002", got)
	}
	if got := calculatePayment(10000, 1000, 300); got != 11300 {
		t.Fatalf("got %d, want 11300", got)
	}
}
