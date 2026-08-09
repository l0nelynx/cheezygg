package domain

import "time"

type PaymentStatus string

const (
	PaymentPending       PaymentStatus = "pending"
	PaymentConfirmed     PaymentStatus = "confirmed"
	PaymentCanceled      PaymentStatus = "canceled"
	PaymentRefundPending PaymentStatus = "refund_pending"
	PaymentRefunded      PaymentStatus = "refunded"
	PaymentChargebacked  PaymentStatus = "chargebacked"
)

type FulfillmentStatus string

const (
	FulfillmentNotStarted   FulfillmentStatus = "not_started"
	FulfillmentQueued       FulfillmentStatus = "queued"
	FulfillmentProcessing   FulfillmentStatus = "processing"
	FulfillmentWaitingFunds FulfillmentStatus = "waiting_funds"
	FulfillmentManualReview FulfillmentStatus = "manual_review"
	FulfillmentCompleted    FulfillmentStatus = "completed"
	FulfillmentFailed       FulfillmentStatus = "failed"
)

type Quote struct {
	ID, SteamLogin                                                                               string
	UserID                                                                                       int64
	BaseKopecks, ProviderCostKopecks, CreditUSDCents, MarkupBPS, FixedFeeKopecks, PaymentKopecks int64
	ExchangeRate                                                                                 float64
	ProviderRaw                                                                                  []byte
	ExpiresAt                                                                                    time.Time
}
type Order struct {
	ID, SteamLogin, PlategaTransactionID, PaymentURL                 string
	UserID                                                           int64
	BaseKopecks, ProviderCostKopecks, CreditUSDCents, PaymentKopecks int64
	ExchangeRate                                                     float64
	ProviderRaw                                                      []byte
	PaymentStatus                                                    PaymentStatus
	FulfillmentStatus                                                FulfillmentStatus
	PaymentExpiresAt, CreatedAt                                      time.Time
}
