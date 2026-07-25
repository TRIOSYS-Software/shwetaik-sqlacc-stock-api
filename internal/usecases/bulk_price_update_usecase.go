package usecases

import (
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"shwetaik-sqlacc-stock-api/internal/delivery/dto"
)

// bulkBatchSize is how many items go into a single internal job. A large
// bulk request (e.g. 100,000 items) is split into many jobs of this size
// instead of one giant job, so no single job's status response has to carry
// an unbounded results array.
const bulkBatchSize = 100

// maxBulkPriceItems bounds a single bulk request. Jobs are tracked
// in-memory only (lost on restart), so this keeps the worst case finite
// rather than letting one request create an unbounded number of jobs.
const maxBulkPriceItems = 200000

// bulkVendorConcurrency bounds how many vendor API calls run concurrently
// across ALL jobs combined, not per job. The vendor has no bulk endpoint
// and no documented rate limit (checked against their full Postman
// collection), so this is a single limit shared by every job this service
// runs — a 100,000-item request that fans out into 1,000 jobs must not
// multiply into 1,000× this number of simultaneous vendor calls.
const bulkVendorConcurrency = 8

const bulkItemMaxAttempts = 3
const bulkItemRetryDelay = 500 * time.Millisecond

const (
	BulkJobStatusRunning   = "running"
	BulkJobStatusCompleted = "completed"

	BulkItemStatusPending   = "pending"
	BulkItemStatusSucceeded = "succeeded"
	BulkItemStatusFailed    = "failed"
)

type bulkPriceJob struct {
	mu        sync.Mutex
	status    string
	total     int
	succeeded int
	failed    int
	results   []dto.BulkPriceUpdateItemResult
}

// BulkPriceUpdateService runs bulk stock-item price updates as background
// jobs, since the vendor API only accepts one item per call. vendorSem is
// shared across every job this service ever runs, so the total number of
// concurrent vendor calls stays bounded regardless of how many jobs are in
// flight at once.
//
// Job state lives in memory only — it's lost on a server restart, which is
// an accepted tradeoff given this app has no job-queue/database
// infrastructure elsewhere.
type BulkPriceUpdateService struct {
	priceUseCase *StockItemPriceUseCase
	vendorSem    chan struct{}

	mu   sync.Mutex
	jobs map[string]*bulkPriceJob
}

func NewBulkPriceUpdateService(priceUseCase *StockItemPriceUseCase) *BulkPriceUpdateService {
	return &BulkPriceUpdateService{
		priceUseCase: priceUseCase,
		vendorSem:    make(chan struct{}, bulkVendorConcurrency),
		jobs:         make(map[string]*bulkPriceJob),
	}
}

// Start validates the request, splits it into bulkBatchSize-sized jobs, and
// runs all of them in the background sharing the service's single vendor
// concurrency limit. It returns immediately with one job summary per batch.
func (s *BulkPriceUpdateService) Start(items []dto.BulkPriceUpdateItem) ([]dto.BulkPriceUpdateJobSummary, error) {
	if len(items) == 0 {
		return nil, newValidationError("items must contain at least one entry")
	}
	if len(items) > maxBulkPriceItems {
		return nil, newValidationError("items exceeds the maximum of %d per request", maxBulkPriceItems)
	}
	for i, item := range items {
		if item.Code == "" {
			return nil, newValidationError("items[%d].code is required", i)
		}
	}

	var summaries []dto.BulkPriceUpdateJobSummary
	for start := 0; start < len(items); start += bulkBatchSize {
		end := start + bulkBatchSize
		if end > len(items) {
			end = len(items)
		}
		batch := items[start:end]

		job := &bulkPriceJob{
			status:  BulkJobStatusRunning,
			total:   len(batch),
			results: make([]dto.BulkPriceUpdateItemResult, len(batch)),
		}
		for i, item := range batch {
			job.results[i] = dto.BulkPriceUpdateItemResult{Code: item.Code, Status: BulkItemStatusPending}
		}

		jobID := newBulkJobID()

		s.mu.Lock()
		s.jobs[jobID] = job
		s.mu.Unlock()

		go s.run(job, batch)

		summaries = append(summaries, dto.BulkPriceUpdateJobSummary{JobID: jobID, ItemCount: len(batch)})
	}

	return summaries, nil
}

func (s *BulkPriceUpdateService) run(job *bulkPriceJob, items []dto.BulkPriceUpdateItem) {
	var wg sync.WaitGroup

	for i, item := range items {
		wg.Add(1)
		go func() {
			defer wg.Done()

			s.vendorSem <- struct{}{}
			defer func() { <-s.vendorSem }()

			err := s.updateWithRetry(item)

			job.mu.Lock()
			if err != nil {
				job.results[i].Status = BulkItemStatusFailed
				job.results[i].Error = err.Error()
				job.failed++
			} else {
				job.results[i].Status = BulkItemStatusSucceeded
				job.succeeded++
			}
			job.mu.Unlock()
		}()
	}

	wg.Wait()

	job.mu.Lock()
	job.status = BulkJobStatusCompleted
	job.mu.Unlock()
}

// updateWithRetry retries a failed vendor call a small fixed number of
// times. The vendor client doesn't expose a status code on its errors
// today, so this can't tell a permanent validation failure apart from a
// transient one — it just retries any failure the same way, which wastes a
// little time on genuine permanent failures but doesn't affect correctness.
func (s *BulkPriceUpdateService) updateWithRetry(item dto.BulkPriceUpdateItem) error {
	var lastErr error
	for attempt := 1; attempt <= bulkItemMaxAttempts; attempt++ {
		_, err := s.priceUseCase.PutStockItemPrices(context.Background(), item.Code, item.Prices)
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt < bulkItemMaxAttempts {
			time.Sleep(bulkItemRetryDelay)
		}
	}
	return lastErr
}

// GetStatus returns a snapshot of a job's progress, or false if jobID is
// unknown.
func (s *BulkPriceUpdateService) GetStatus(jobID string) (dto.BulkPriceUpdateStatus, bool) {
	s.mu.Lock()
	job, ok := s.jobs[jobID]
	s.mu.Unlock()
	if !ok {
		return dto.BulkPriceUpdateStatus{}, false
	}

	job.mu.Lock()
	defer job.mu.Unlock()

	results := make([]dto.BulkPriceUpdateItemResult, len(job.results))
	copy(results, job.results)

	return dto.BulkPriceUpdateStatus{
		JobID:     jobID,
		Status:    job.status,
		Total:     job.total,
		Succeeded: job.succeeded,
		Failed:    job.failed,
		Pending:   job.total - job.succeeded - job.failed,
		Results:   results,
	}, true
}

func newBulkJobID() string {
	b := make([]byte, 16)
	_, _ = crand.Read(b)
	return hex.EncodeToString(b)
}
