package app

import (
	"cheezygg/internal/config"
	"cheezygg/internal/providers"
	"context"
	"errors"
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

func TestValidatePricingSettings(t *testing.T) {
	tests := []struct {
		name        string
		markupBPS   int64
		fixedFee    int64
		wantInvalid bool
	}{
		{name: "zero", markupBPS: 0, fixedFee: 0},
		{name: "upper bounds", markupBPS: 10000, fixedFee: 1000000},
		{name: "negative markup", markupBPS: -1, wantInvalid: true},
		{name: "markup too high", markupBPS: 10001, wantInvalid: true},
		{name: "negative fixed", fixedFee: -1, wantInvalid: true},
		{name: "fixed too high", fixedFee: 1000001, wantInvalid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePricingSettings(tt.markupBPS, tt.fixedFee)
			if errors.Is(err, ErrInvalidPricingSettings) != tt.wantInvalid {
				t.Fatalf("validatePricingSettings() error = %v, wantInvalid %v", err, tt.wantInvalid)
			}
		})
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
