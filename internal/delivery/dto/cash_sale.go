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
// Sales create fields — no customer address, tax, currency, or
// e-invoice/IRBM/PEPPOL fields; the vendor fills in/defaults the rest.
type CashSaleRequest struct {
	DocDate     string           `json:"docdate"`
	PostDate    string           `json:"postdate"`
	Code        string           `json:"code"`
	Description string           `json:"description"`
	Cancelled   bool             `json:"cancelled"`
	Details     []CashSaleDetail `json:"sdsdocdetail"`
}
