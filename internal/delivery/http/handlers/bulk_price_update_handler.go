package handlers

import (
	"errors"

	"shwetaik-sqlacc-stock-api/internal/delivery/dto"
	"shwetaik-sqlacc-stock-api/internal/usecases"
	"shwetaik-sqlacc-stock-api/pkg/utils"

	"github.com/gofiber/fiber/v2"
)

type BulkPriceUpdateHandler struct {
	service *usecases.BulkPriceUpdateService
}

func NewBulkPriceUpdateHandler(service *usecases.BulkPriceUpdateService) *BulkPriceUpdateHandler {
	return &BulkPriceUpdateHandler{service: service}
}

// CreateBulkPriceUpdate splits the submitted items into internal batch jobs
// and runs them in the background — the vendor API has no bulk endpoint, so
// this fans out to one vendor call per item under a single shared
// concurrency limit instead of blocking the request until all of them
// finish.
func (h *BulkPriceUpdateHandler) CreateBulkPriceUpdate(c *fiber.Ctx) error {
	var req dto.BulkPriceUpdateRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, err.Error())
	}

	jobs, err := h.service.Start(req.Items)
	if err != nil {
		var verr *usecases.ValidationError
		if errors.As(err, &verr) {
			return utils.ErrorResponse(c, fiber.StatusBadRequest, err.Error())
		}
		return utils.ErrorResponse(c, fiber.StatusInternalServerError, err.Error())
	}

	c.Status(fiber.StatusAccepted)
	return utils.SuccessResponse(c, "accepted", dto.BulkPriceUpdateAccepted{
		Jobs:       jobs,
		TotalItems: len(req.Items),
	})
}

func (h *BulkPriceUpdateHandler) GetBulkPriceUpdateStatus(c *fiber.Ctx) error {
	jobID := c.Params("jobId")
	status, ok := h.service.GetStatus(jobID)
	if !ok {
		return utils.ErrorResponse(c, fiber.StatusNotFound, "job not found")
	}
	return utils.SuccessResponse(c, "success", status)
}
