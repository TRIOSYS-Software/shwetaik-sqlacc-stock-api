package usecases

import (
	"context"
	"errors"
	"testing"

	"shwetaik-sqlacc-stock-api/internal/delivery/dto"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
)

type mockCashSaleGateway struct {
	mock.Mock
}

func (m *mockCashSaleGateway) CreateCashSale(ctx context.Context, payload map[string]any) (map[string]any, error) {
	args := m.Called(ctx, payload)
	result, _ := args.Get(0).(map[string]any)
	return result, args.Error(1)
}

func (m *mockCashSaleGateway) UpdateCashSale(ctx context.Context, dockey int, payload map[string]any) (map[string]any, error) {
	args := m.Called(ctx, dockey, payload)
	result, _ := args.Get(0).(map[string]any)
	return result, args.Error(1)
}

type CashSaleUseCaseSuite struct {
	suite.Suite
	gateway *mockCashSaleGateway
	usecase CashSaleUseCase
}

func (s *CashSaleUseCaseSuite) SetupTest() {
	s.gateway = new(mockCashSaleGateway)
	s.usecase = CashSaleUseCase{gateway: s.gateway}
}

func TestCashSaleUseCaseSuite(t *testing.T) {
	suite.Run(t, new(CashSaleUseCaseSuite))
}

func validCashSaleRequest() dto.CashSaleRequest {
	return dto.CashSaleRequest{
		DocDate:       "2026-08-31",
		PostDate:      "2026-08-31",
		Code:          "100-109096",
		Description:   "E-commerce order #12345",
		Cancelled:     false,
		PaymentMethod: "108-00-101",
		Details: []dto.CashSaleDetail{
			{
				ItemCode:  "21-0062",
				Location:  "ECOMM-Reserve",
				Qty:       3,
				UOM:       "PCS",
				UnitPrice: 21500,
				Tax:       "5%",
			},
		},
	}
}

func (s *CashSaleUseCaseSuite) TestCreateCashSale_MissingPaymentMethodRejectedBeforeAnyGatewayCall() {
	req := validCashSaleRequest()
	req.PaymentMethod = ""

	result, err := s.usecase.CreateCashSale(context.Background(), req)

	s.Nil(result)
	var verr *ValidationError
	s.ErrorAs(err, &verr)
	s.gateway.AssertNotCalled(s.T(), "CreateCashSale", mock.Anything, mock.Anything)
	s.gateway.AssertNotCalled(s.T(), "UpdateCashSale", mock.Anything, mock.Anything, mock.Anything)
}

func (s *CashSaleUseCaseSuite) TestCreateCashSale_CreatesThenMarksFullyPaidWithVendorComputedTotal() {
	req := validCashSaleRequest()

	created := map[string]any{
		"dockey": float64(2132934),
		"docno":  "00017",
		"docamt": "22680", // vendor-computed total, incl. the 5% tax we can't reliably reproduce ourselves
	}
	finalDoc := map[string]any{
		"dockey":          float64(2132934),
		"docamt":          "22680",
		"p_paymentmethod": "108-00-101",
		"p_amount":        "22680",
		"p_paidamount":    "22680",
	}

	s.gateway.On("CreateCashSale", mock.Anything, mock.MatchedBy(func(payload map[string]any) bool {
		details, ok := payload["sdsdocdetail"].([]map[string]any)
		if !ok || len(details) != 1 {
			return false
		}
		line := details[0]
		// The create call must carry only the line items — no payment
		// fields yet, since the vendor hasn't computed the total.
		_, hasPaymentMethod := payload["p_paymentmethod"]
		return !hasPaymentMethod &&
			payload["docdate"] == "2026-08-31" &&
			payload["postdate"] == "2026-08-31" &&
			payload["code"] == "100-109096" &&
			payload["description"] == "E-commerce order #12345" &&
			payload["cancelled"] == false &&
			line["itemcode"] == "21-0062" &&
			line["location"] == "ECOMM-Reserve" &&
			line["qty"] == 3.0 &&
			line["uom"] == "PCS" &&
			line["unitprice"] == 21500.0 &&
			line["tax"] == "5%"
	})).Return(created, nil)

	s.gateway.On("UpdateCashSale", mock.Anything, 2132934, mock.MatchedBy(func(payload map[string]any) bool {
		// Must be the vendor's own created document, mutated with payment
		// fields set to its own reported docamt — not a value we computed.
		return payload["dockey"] == float64(2132934) &&
			payload["docno"] == "00017" &&
			payload["p_paymentmethod"] == "108-00-101" &&
			payload["p_amount"] == "22680" &&
			payload["p_paidamount"] == "22680"
	})).Return(finalDoc, nil)

	result, err := s.usecase.CreateCashSale(context.Background(), req)

	s.NoError(err)
	s.Equal(finalDoc, result)
	s.gateway.AssertExpectations(s.T())
}

func (s *CashSaleUseCaseSuite) TestCreateCashSale_CreateGatewayErrorPropagatesWithoutUpdateAttempt() {
	req := validCashSaleRequest()
	s.gateway.On("CreateCashSale", mock.Anything, mock.Anything).Return(nil, errors.New("vendor unreachable"))

	result, err := s.usecase.CreateCashSale(context.Background(), req)

	s.Nil(result)
	s.ErrorContains(err, "vendor unreachable")
	s.gateway.AssertNotCalled(s.T(), "UpdateCashSale", mock.Anything, mock.Anything, mock.Anything)
}

func (s *CashSaleUseCaseSuite) TestCreateCashSale_MissingDockeyInCreateResponseSkipsPaymentStep() {
	req := validCashSaleRequest()
	created := map[string]any{"docamt": "22680"} // no dockey at all
	s.gateway.On("CreateCashSale", mock.Anything, mock.Anything).Return(created, nil)

	result, err := s.usecase.CreateCashSale(context.Background(), req)

	// The created document is still returned so the caller isn't left with
	// nothing, but the error must make clear payment was never recorded.
	s.Equal(created, result)
	s.ErrorContains(err, "no numeric dockey")
	s.gateway.AssertNotCalled(s.T(), "UpdateCashSale", mock.Anything, mock.Anything, mock.Anything)
}

func (s *CashSaleUseCaseSuite) TestCreateCashSale_MissingDocamtInCreateResponseSkipsPaymentStep() {
	req := validCashSaleRequest()
	created := map[string]any{"dockey": float64(2132934)} // no docamt at all
	s.gateway.On("CreateCashSale", mock.Anything, mock.Anything).Return(created, nil)

	result, err := s.usecase.CreateCashSale(context.Background(), req)

	s.Equal(created, result)
	s.ErrorContains(err, "no docamt")
	s.gateway.AssertNotCalled(s.T(), "UpdateCashSale", mock.Anything, mock.Anything, mock.Anything)
}

func (s *CashSaleUseCaseSuite) TestCreateCashSale_UpdateGatewayErrorNamesDockeyForManualReconciliation() {
	req := validCashSaleRequest()
	created := map[string]any{"dockey": float64(2132934), "docamt": "22680"}
	s.gateway.On("CreateCashSale", mock.Anything, mock.Anything).Return(created, nil)
	s.gateway.On("UpdateCashSale", mock.Anything, 2132934, mock.Anything).Return(nil, errors.New("network timeout"))

	result, err := s.usecase.CreateCashSale(context.Background(), req)

	// The vendor already has the (unpaid) document at this point — the
	// error must carry the dockey so it can be found and fixed manually.
	s.Nil(result)
	s.ErrorContains(err, "2132934")
	s.ErrorContains(err, "network timeout")
}
