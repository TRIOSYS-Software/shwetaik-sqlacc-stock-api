package dto

// BulkPriceUpdateItem is one stock item's full desired price list within a
// bulk request — same true-replace semantics as PutStockItemPricesRequest,
// scoped to this item's code.
type BulkPriceUpdateItem struct {
	Code   string               `json:"code"`
	Prices []StockItemPriceItem `json:"prices"`
}

type BulkPriceUpdateRequest struct {
	Items []BulkPriceUpdateItem `json:"items"`
}

// BulkPriceUpdateJobSummary describes one internal batch job created from a
// single bulk request — a large request is split into many of these so no
// single job's status payload (or in-memory footprint) grows unbounded.
type BulkPriceUpdateJobSummary struct {
	JobID     string `json:"job_id"`
	ItemCount int    `json:"item_count"`
}

type BulkPriceUpdateAccepted struct {
	Jobs       []BulkPriceUpdateJobSummary `json:"jobs"`
	TotalItems int                         `json:"total_items"`
}

type BulkPriceUpdateItemResult struct {
	Code   string `json:"code"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type BulkPriceUpdateStatus struct {
	JobID     string                      `json:"job_id"`
	Status    string                      `json:"status"`
	Total     int                         `json:"total"`
	Succeeded int                         `json:"succeeded"`
	Failed    int                         `json:"failed"`
	Pending   int                         `json:"pending"`
	Results   []BulkPriceUpdateItemResult `json:"results"`
}
