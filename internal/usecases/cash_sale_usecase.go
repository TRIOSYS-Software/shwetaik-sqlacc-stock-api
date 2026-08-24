package usecases

import (
	"context"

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
// endpoint. The field names below (docdate, postdate, code, description,
// cancelled, sdsdocdetail, ...) match the vendor's actual schema; this is a
// deliberately minimal subset of the vendor's full Cash Sales fields — the
// vendor fills in/defaults everything else.
func (u CashSaleUseCase) CreateCashSale(ctx context.Context, req dto.CashSaleRequest) (map[string]any, error) {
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
	payload := map[string]any{
		"docdate":      req.DocDate,
		"postdate":     req.PostDate,
		"code":         req.Code,
		"description":  req.Description,
		"cancelled":    req.Cancelled,
		"sdsdocdetail": sdsDetails,
	}

	return u.gateway.CreateCashSale(ctx, payload)
}
