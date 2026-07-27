package repositories

import (
	"fmt"
	"time"

	"shwetaik-sqlacc-stock-api/internal/domain/entities"
	"shwetaik-sqlacc-stock-api/internal/domain/repositories"

	"gorm.io/gorm"
)

// maxPutPriceAttempts bounds the retry loop in PutStockItemPrices — same
// negative-key-collision race as payment_repo_impl.go's Create, and the
// same retry-based fix (see isKeyCollision, defined there and reused here
// since both live in this package).
const maxPutPriceAttempts = 3

type StockItemPriceRepositoryImpl struct {
	db *gorm.DB
}

func NewStockItemPriceRepository(db *gorm.DB) repositories.StockItemPriceRepository {
	return &StockItemPriceRepositoryImpl{db: db}
}

func (r *StockItemPriceRepositoryImpl) GetStockItemPricesByCode(code string) ([]entities.STItemPrice, error) {
	var stockItemPrices []entities.STItemPrice
	err := r.db.Where("code = ?", code).Find(&stockItemPrices).Error
	return stockItemPrices, err
}

func (r *StockItemPriceRepositoryImpl) GetStockItemPriceByDTLKey(code string, dtlKey int) (*entities.STItemPrice, error) {
	var stockItemPrice entities.STItemPrice
	err := r.db.Where("code = ?", code).Where("dtlkey = ?", dtlKey).First(&stockItemPrice).Error
	return &stockItemPrice, err
}

// PutStockItemPrices creates or updates each item directly against
// ST_ITEM_PRICE. It retries on a detected negative-key collision — the same
// race payment_repo_impl.go's Create guards against, since new lines here
// allocate from the same kind of "current minimum DTLKEY, minus one"
// scheme. items may be mutated across attempts (DtlKey/Seq get assigned to
// new lines), so each attempt works from a fresh copy of the caller's input.
func (r *StockItemPriceRepositoryImpl) PutStockItemPrices(code string, tagType string, items []entities.STItemPrice) ([]entities.STItemPrice, error) {
	original := make([]entities.STItemPrice, len(items))
	copy(original, items)

	var lastErr error
	for attempt := 1; attempt <= maxPutPriceAttempts; attempt++ {
		attemptItems := make([]entities.STItemPrice, len(original))
		copy(attemptItems, original)

		result, err := r.putStockItemPricesOnce(code, tagType, attemptItems)
		if err == nil {
			return result, nil
		}
		if !isKeyCollision(err) {
			return nil, err
		}
		lastErr = err
		time.Sleep(20 * time.Millisecond)
	}
	return nil, fmt.Errorf("put stock item prices: gave up after %d attempts on key collision: %w", maxPutPriceAttempts, lastErr)
}

func (r *StockItemPriceRepositoryImpl) putStockItemPricesOnce(code string, tagType string, items []entities.STItemPrice) (result []entities.STItemPrice, err error) {
	// Current minimum DTLKEY across the whole table, read on the plain
	// connection (not the write transaction) — same read/write split used
	// in payment_repo_impl.go, since this read doesn't need write-isolation
	// with what follows.
	var firstPrice entities.STItemPrice
	if fErr := r.db.Select("DTLKEY").Order("DTLKEY ASC").First(&firstPrice).Error; fErr != nil && fErr != gorm.ErrRecordNotFound {
		return nil, fErr
	}
	nextKey := firstPrice.DtlKey - 1
	if firstPrice.DtlKey > 0 {
		nextKey = newRecordSeed
	}

	var maxSeq int
	if sErr := r.db.Model(&entities.STItemPrice{}).
		Where("CODE = ? AND TAGTYPE = ?", code, tagType).
		Select("COALESCE(MAX(SEQ), 0)").Scan(&maxSeq).Error; sErr != nil {
		return nil, sErr
	}
	nextSeq := maxSeq + 1

	tx := r.db.Begin()
	defer func() {
		if rec := recover(); rec != nil {
			tx.Rollback()
			err = fmt.Errorf("put stock item prices: recovered from panic: %v", rec)
		}
	}()

	for i := range items {
		items[i].Code = code
		items[i].TagType = tagType

		if items[i].DtlKey != 0 {
			// UOM is always sent (required on every line, create or update).
			// PriceTag/Qty/StockValue are only included when the caller
			// actually set them — a nil value here means "not sent", so the
			// existing column is left untouched rather than cleared.
			updates := map[string]any{"UOM": items[i].UOM}
			if items[i].PriceTag != nil {
				updates["PRICETAG"] = items[i].PriceTag
			}
			if items[i].Qty != nil {
				updates["QTY"] = items[i].Qty
			}
			if items[i].StockValue != nil {
				updates["STOCKVALUE"] = items[i].StockValue
			}
			res := tx.Model(&entities.STItemPrice{}).
				Where("CODE = ? AND TAGTYPE = ? AND DTLKEY = ?", code, tagType, items[i].DtlKey).
				Updates(updates)
			if res.Error != nil {
				tx.Rollback()
				return nil, res.Error
			}
			if res.RowsAffected == 0 {
				tx.Rollback()
				return nil, fmt.Errorf("stock item price dtlkey=%d not found for code=%s", items[i].DtlKey, code)
			}
			continue
		}

		items[i].DtlKey = nextKey
		items[i].Seq = nextSeq
		if err := tx.Create(&items[i]).Error; err != nil {
			tx.Rollback()
			return nil, err
		}
		nextKey--
		nextSeq++
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}
	return items, nil
}
