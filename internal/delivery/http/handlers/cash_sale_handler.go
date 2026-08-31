package handlers

import (
	"errors"

	"shwetaik-sqlacc-stock-api/internal/delivery/dto"
	"shwetaik-sqlacc-stock-api/internal/usecases"
	"shwetaik-sqlacc-stock-api/pkg/utils"

	"github.com/gofiber/fiber/v2"
)

type CashSaleHandler struct {
	usecase *usecases.CashSaleUseCase
}

func NewCashSaleHandler(usecase *usecases.CashSaleUseCase) *CashSaleHandler {
	return &CashSaleHandler{usecase: usecase}
}

func (h *CashSaleHandler) CreateCashSale(c *fiber.Ctx) error {
	var req dto.CashSaleRequest
	if err := c.BodyParser(&req); err != nil {
		return utils.ErrorResponse(c, fiber.StatusBadRequest, err.Error())
	}

	response, err := h.usecase.CreateCashSale(c.Context(), req)
	if err != nil {
		var verr *usecases.ValidationError
		if errors.As(err, &verr) {
			return utils.ErrorResponse(c, fiber.StatusBadRequest, err.Error())
		}
		return utils.ErrorResponse(c, fiber.StatusBadGateway, err.Error())
	}
	return utils.SuccessResponse(c, "success", response)
}
