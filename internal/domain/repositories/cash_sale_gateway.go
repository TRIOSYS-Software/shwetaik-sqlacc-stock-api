package repositories

import "context"

// CashSaleGateway wraps the vendor SQL Account REST API's cash sales
// endpoint for write/create operations. Like PaymentVoucherGateway, it
// proxies to the vendor's own API rather than talking to Firebird directly.
type CashSaleGateway interface {
	CreateCashSale(ctx context.Context, payload map[string]any) (map[string]any, error)
	UpdateCashSale(ctx context.Context, dockey int, payload map[string]any) (map[string]any, error)
}
