package usecases

import (
	"context"
	"fmt"

	"shwetaik-sqlacc-stock-api/internal/delivery/dto"
	"shwetaik-sqlacc-stock-api/internal/domain/repositories"
)

type CashSaleUseCase struct {
	gateway repositories.CashSaleGateway
}

func NewCashSaleUseCase(gateway repositories.CashSaleGateway) *CashSaleUseCase {
	return &CashSaleUseCase{gateway: gateway}
}

// CreateCashSale wraps the vendor SQL Account API's cash sales create
// endpoint. A Cash Sale is a sale-plus-immediate-payment document, unlike
// a Sales Invoice — leaving the vendor's p_* payment fields unset (as a
// single create call would) results in a fully unpaid document with the
// whole amount left outstanding. So this is a two-step write:
//  1. Create the document with just the line items — no payment fields
//     yet, since the vendor computes tax (percentage-based, e.g. "5%")
//     and the line/document totals server-side, and duplicating that math
//     on our side would risk a rounding mismatch against what the vendor
//     actually settles on.
//  2. Re-PUT the created document (the vendor's own response, mutated)
//     with p_paymentmethod set and p_amount/p_paidamount set to the
//     vendor-computed docamt from step 1 — marking it fully paid.
//
// If step 2 fails, the document already exists in the vendor unpaid; the
// returned error names its dockey so the caller can reconcile manually.
func (u CashSaleUseCase) CreateCashSale(ctx context.Context, req dto.CashSaleRequest) (map[string]any, error) {
	if req.PaymentMethod == "" {
		return nil, newValidationError("p_paymentmethod is required")
	}

	sdsDetails := make([]map[string]any, 0, len(req.Details))
	for _, detail := range req.Details {
		sdsDetails = append(sdsDetails, map[string]any{
			"itemcode":  detail.ItemCode,
			"location":  detail.Location,
			"qty":       detail.Qty,
			"uom":       detail.UOM,
			"unitprice": detail.UnitPrice,
			"tax":       detail.Tax,
		})
	}
	createPayload := map[string]any{
		"docdate":      req.DocDate,
		"postdate":     req.PostDate,
		"code":         req.Code,
		"description":  req.Description,
		"cancelled":    req.Cancelled,
		"sdsdocdetail": sdsDetails,
	}

	created, err := u.gateway.CreateCashSale(ctx, createPayload)
	if err != nil {
		return nil, err
	}

	dockeyFloat, ok := created["dockey"].(float64)
	if !ok {
		return created, fmt.Errorf("cash sale created but response had no numeric dockey; payment was not recorded")
	}
	dockey := int(dockeyFloat)
	docamt, ok := created["docamt"]
	if !ok {
		return created, fmt.Errorf("cash sale %d created but response had no docamt; payment was not recorded", dockey)
	}

	created["p_paymentmethod"] = req.PaymentMethod
	created["p_amount"] = docamt
	created["p_paidamount"] = docamt

	updated, err := u.gateway.UpdateCashSale(ctx, dockey, created)
	if err != nil {
		return nil, fmt.Errorf("cash sale %d was created but marking it paid failed: %w", dockey, err)
	}
	return updated, nil
}
