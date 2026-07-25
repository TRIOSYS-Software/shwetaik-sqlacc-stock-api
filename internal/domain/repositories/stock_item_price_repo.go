package repositories

import (
	"shwetaik-sqlacc-stock-api/internal/domain/entities"
)

type StockItemPriceRepository interface {
	GetStockItemPricesByCode(code string) ([]entities.STItemPrice, error)
	GetStockItemPriceByDTLKey(code string, dtlKey int) (*entities.STItemPrice, error)

	// PutStockItemPrices creates or updates each item against ST_ITEM_PRICE
	// directly (no vendor API call). It is not a replace: lines omitted
	// from items are left untouched, never deleted. A line with DtlKey == 0
	// is created with a freshly allocated negative key; a line with a
	// non-zero DtlKey updates the existing row with that key (matched
	// against code/tagType too), returning an error if no such row exists.
	PutStockItemPrices(code string, tagType string, items []entities.STItemPrice) ([]entities.STItemPrice, error)
}
