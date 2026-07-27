package dto

type StockItemPriceResponse struct {
	DtlKey     int      `json:"dtl_key"`
	Code       string   `json:"code"`
	PriceTag   *string  `json:"price_tag"`
	UOM        string   `json:"uom"`
	Qty        *float64 `json:"qty"`
	StockValue *float64 `json:"stock_value"`
}

type StockItemBarcodeResponse struct {
	AutoKey int    `json:"autokey"`
	Barcode string `json:"barcode"`
	UOM     string `json:"uom"`
}

// StockItemPriceItem is one line in a PutStockItemPricesRequest. DtlKey
// distinguishes create from update: nil (field omitted) means create a new
// price line, a set value means replace the existing line with that dtlkey.
// PriceTag is a pointer for the same reason: on a direct-DB update (see
// PutStockItemPricesBulkDirect), an omitted PriceTag/Qty/StockValue leaves
// that column untouched rather than overwriting it — nil is the only way to
// tell "not sent" apart from "sent as empty/zero".
type StockItemPriceItem struct {
	DtlKey     *int     `json:"dtl_key,omitempty"`
	PriceTag   *string  `json:"price_tag,omitempty"`
	UOM        string   `json:"uom"`
	Qty        *float64 `json:"qty"`
	StockValue *float64 `json:"stock_value"`
}

// PutStockItemPricesRequest replaces a stock item's entire customer price
// list — this is a true replace, not a merge, so it must include every
// price line the caller wants kept.
type PutStockItemPricesRequest struct {
	Prices []StockItemPriceItem `json:"prices"`
}

// BulkStockItemPricesItem is one stock item's worth of price lines within a
// PUT /stock-items/prices/bulk/direct request body (the body is a bare JSON
// array of these). Unlike PutStockItemPricesRequest, prices here is
// create-or-update only — a line omitted from prices is left untouched in
// the database, never deleted.
type BulkStockItemPricesItem struct {
	Code   string               `json:"code"`
	Prices []StockItemPriceItem `json:"prices"`
}

// BulkStockItemPricesResult is one item's outcome from a bulk direct price
// write. Status is "ok" or "error" — a failure on one code does not affect
// any other code in the same request; each code is written in its own
// transaction.
type BulkStockItemPricesResult struct {
	Code   string                   `json:"code"`
	Status string                   `json:"status"`
	Prices []StockItemPriceResponse `json:"prices,omitempty"`
	Error  string                   `json:"error,omitempty"`
}
