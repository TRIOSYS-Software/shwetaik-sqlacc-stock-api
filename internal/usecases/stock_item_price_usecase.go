package usecases

import (
	"context"

	"shwetaik-sqlacc-stock-api/internal/delivery/dto"
	"shwetaik-sqlacc-stock-api/internal/domain/entities"
	"shwetaik-sqlacc-stock-api/internal/domain/repositories"
	"shwetaik-sqlacc-stock-api/pkg/utils"
)

type StockItemPriceUseCase struct {
	repo          repositories.StockItemPriceRepository
	stockItemRepo repositories.StockItemRepository
	vendorGateway repositories.StockItemPriceGateway
}

func NewStockItemPriceUseCase(
	repo repositories.StockItemPriceRepository,
	stockItemRepo repositories.StockItemRepository,
	vendorGateway repositories.StockItemPriceGateway,
) *StockItemPriceUseCase {
	return &StockItemPriceUseCase{repo: repo, stockItemRepo: stockItemRepo, vendorGateway: vendorGateway}
}

func (u StockItemPriceUseCase) GetStockItemPricesByCode(code string) ([]entities.STItemPrice, error) {
	return u.repo.GetStockItemPricesByCode(code)
}

func (u StockItemPriceUseCase) GetStockItemPriceByDTLKey(code string, dtlKey int) (*entities.STItemPrice, error) {
	return u.repo.GetStockItemPriceByDTLKey(code, dtlKey)
}

// PutStockItemPrices writes through the vendor SQL Account API instead of
// the database — the vendor has no standalone price endpoint, so this puts
// the whole customer price list onto the stock item's sdscustomerprice
// array via the vendor's stock item PUT, addressed by the item's DOCKEY
// (looked up from our own DB). This is a true replace: the vendor swaps out
// the entire array on each PUT, so the caller must include every price
// line it wants kept. A line with no dtlkey is created as new; a line with
// a dtlkey replaces the existing line with that key.
//
// The vendor responds with the entire stock item record (BOM, barcodes,
// base64 picture, everything), so only sdscustomerprice is picked back out
// of that response rather than relaying it whole.
func (u StockItemPriceUseCase) PutStockItemPrices(ctx context.Context, code string, items []dto.StockItemPriceItem) ([]dto.StockItemPriceResponse, error) {
	stockItem, err := u.stockItemRepo.GetStockItemByCode(code, "")
	if err != nil {
		return nil, err
	}

	priceLines := make([]map[string]any, 0, len(items))
	for _, item := range items {
		priceTag := ""
		if item.PriceTag != nil {
			priceTag = *item.PriceTag
		}
		line := map[string]any{
			"pricetag":   priceTag,
			"uom":        item.UOM,
			"qty":        item.Qty,
			"stockvalue": item.StockValue,
		}
		if item.DtlKey != nil {
			line["dtlkey"] = *item.DtlKey
		}
		priceLines = append(priceLines, line)
	}

	payload := map[string]any{
		"code":             code,
		"sdscustomerprice": priceLines,
	}

	vendorResponse, err := u.vendorGateway.PutStockItemPrice(ctx, stockItem.DocKey, payload)
	if err != nil {
		return nil, err
	}

	return extractCustomerPrices(code, vendorResponse), nil
}

func extractCustomerPrices(code string, vendorResponse map[string]any) []dto.StockItemPriceResponse {
	response := []dto.StockItemPriceResponse{}

	rawPrices, ok := vendorResponse["sdscustomerprice"].([]any)
	if !ok {
		return response
	}

	for _, rawPrice := range rawPrices {
		priceMap, ok := rawPrice.(map[string]any)
		if !ok {
			continue
		}
		response = append(response, dto.StockItemPriceResponse{
			DtlKey:     utils.AnyToInt(priceMap["dtlkey"]),
			Code:       code,
			PriceTag:   utils.AnyToStringPtr(priceMap["pricetag"]),
			UOM:        utils.AnyToString(priceMap["uom"]),
			Qty:        utils.AnyToFloatPtr(priceMap["qty"]),
			StockValue: utils.AnyToFloatPtr(priceMap["stockvalue"]),
		})
	}
	return response
}

// PutStockItemPricesBulkDirect writes price lines for many stock items in
// one call, each code independent of the others: a failure on one code is
// recorded in that code's result and does not affect any other code's
// write (each goes through its own transaction via putStockItemPricesDirect).
func (u StockItemPriceUseCase) PutStockItemPricesBulkDirect(items []dto.BulkStockItemPricesItem) []dto.BulkStockItemPricesResult {
	results := make([]dto.BulkStockItemPricesResult, 0, len(items))
	for _, item := range items {
		prices, err := u.putStockItemPricesDirect(item.Code, item.Prices)
		if err != nil {
			results = append(results, dto.BulkStockItemPricesResult{
				Code:   item.Code,
				Status: "error",
				Error:  err.Error(),
			})
			continue
		}
		results = append(results, dto.BulkStockItemPricesResult{
			Code:   item.Code,
			Status: "ok",
			Prices: prices,
		})
	}
	return results
}

// putStockItemPricesDirect creates or updates each price line directly
// against ST_ITEM_PRICE (no vendor API call). Unlike PutStockItemPrices,
// this is not a replace: a line omitted from items is left untouched in
// the DB rather than deleted. A line with no dtlkey is created as new
// (with a freshly allocated negative key and the next SEQ for this
// code+tagtype); a line with a dtlkey updates the existing row with that
// key, returning a ValidationError if no such row exists. On update, a nil
// PriceTag/Qty/StockValue leaves that column as-is rather than clearing it —
// only fields actually present in the request are written.
func (u StockItemPriceUseCase) putStockItemPricesDirect(code string, items []dto.StockItemPriceItem) ([]dto.StockItemPriceResponse, error) {
	if len(items) == 0 {
		return nil, newValidationError("prices must not be empty")
	}

	entityItems := make([]entities.STItemPrice, 0, len(items))
	for i, item := range items {
		if item.UOM == "" {
			return nil, newValidationError("items[%d].uom is required", i)
		}
		entity := entities.STItemPrice{
			UOM:        item.UOM,
			PriceTag:   item.PriceTag,
			Qty:        item.Qty,
			StockValue: item.StockValue,
		}
		if item.DtlKey != nil {
			entity.DtlKey = *item.DtlKey
		}
		entityItems = append(entityItems, entity)
	}

	result, err := u.repo.PutStockItemPrices(code, "C", entityItems)
	if err != nil {
		return nil, err
	}

	response := make([]dto.StockItemPriceResponse, 0, len(result))
	for _, item := range result {
		response = append(response, dto.StockItemPriceResponse{
			DtlKey:     item.DtlKey,
			Code:       item.Code,
			PriceTag:   item.PriceTag,
			UOM:        item.UOM,
			Qty:        item.Qty,
			StockValue: item.StockValue,
		})
	}
	return response, nil
}
