package dto

// CashSaleDetail is a deliberately minimal subset of the vendor's Cash
// Sales line-item fields (itemcode, location, qty, uom, unitprice, tax) —
// everything else the vendor's schema accepts (discount, project, serial
// numbers, ...) is left to vendor defaults.
type CashSaleDetail struct {
	ItemCode  string  `json:"itemcode"`
	Location  string  `json:"location"`
	Qty       float64 `json:"qty"`
	UOM       string  `json:"uom"`
	UnitPrice float64 `json:"unitprice"`
	Tax       string  `json:"tax,omitempty"`
}

// CashSaleRequest is a deliberately minimal subset of the vendor's Cash
// Sales create fields — no customer address, currency, or e-invoice/
// IRBM/PEPPOL fields; the vendor fills in/defaults the rest. A cash sale
// is always recorded as fully paid: PaymentMethod selects which cash/bank
// GL account receives the payment, and the paid amount is always the
// document's full total (see CashSaleUseCase.CreateCashSale) — there is no
// partial-payment/deposit option on this endpoint.
type CashSaleRequest struct {
	DocDate       string           `json:"docdate"`
	PostDate      string           `json:"postdate"`
	Code          string           `json:"code"`
	Description   string           `json:"description"`
	Cancelled     bool             `json:"cancelled"`
	PaymentMethod string           `json:"p_paymentmethod"`
	Details       []CashSaleDetail `json:"sdsdocdetail"`
}
