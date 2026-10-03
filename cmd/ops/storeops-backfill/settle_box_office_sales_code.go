package main

import (
	"context"
	"fmt"

	boxofficev1 "github.com/hounddogai/protomap-test-golang/gen/acme/boxoffice/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleBoxOfficeSalesCode reads acme.boxoffice.v1.BoxOfficeSaleCalculationService/RecalculateBoxOfficeSales and hands what it keeps to the sink of its kind.
func settleBoxOfficeSalesCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := boxofficev1.NewBoxOfficeSaleCalculationServiceClient(conn)
	found, err := reader.RecalculateBoxOfficeSales(ctx, &boxofficev1.RecalculateBoxOfficeSalesRequest{BoxOfficeSaleId: "primary-settle-box-office-sales-code"})
	if err != nil {
		return fmt.Errorf("acme.boxoffice.v1.BoxOfficeSaleCalculationService/RecalculateBoxOfficeSales: %w", err)
	}
	rec := settleBoxOfficeSalesCodeRecord{
		CurrencyCode:    found.GetBreakdown().GetCurrencyCode(),
		BoxOfficeSaleID: found.GetBoxOfficeSale().GetBoxOfficeSaleId(),
		Status:          text.Normalize(found.GetResult().GetStatus()),
	}
	sinks := []settleBoxOfficeSalesCodeDestination{
		settleBoxOfficeSalesCodeBrandValidation{client: catalogv1.NewBrandValidationServiceClient(conn)},
		settleBoxOfficeSalesCodeReturnLabelApproval{client: returnsv1.NewReturnLabelApprovalServiceClient(conn)},
	}
	return sinks[0].Send(ctx, rec)
}

// settleBoxOfficeSalesCodeDestination is where settleBoxOfficeSalesCode hands each record.
type settleBoxOfficeSalesCodeDestination interface {
	Send(ctx context.Context, rec settleBoxOfficeSalesCodeRecord) error
}

// settleBoxOfficeSalesCodeRecord is what settleBoxOfficeSalesCode keeps of each RecalculateBoxOfficeSales response.
type settleBoxOfficeSalesCodeRecord struct {
	CurrencyCode    string
	BoxOfficeSaleID string
	Status          string
}

// settleBoxOfficeSalesCodeBrandValidation passes records to acme.catalog.v1.BrandValidationService.
type settleBoxOfficeSalesCodeBrandValidation struct {
	client catalogv1.BrandValidationServiceClient
}

func (s settleBoxOfficeSalesCodeBrandValidation) Send(ctx context.Context, rec settleBoxOfficeSalesCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.CheckBrandEligibility, &catalogv1.CheckBrandEligibilityRequest{Brand: &catalogv1.Brand{BrandId: rec.CurrencyCode}, Details: &catalogv1.CheckBrandEligibilityRequest_Details{Locale: rec.Status}, Reason: rec.BoxOfficeSaleID})
	return err
}

// settleBoxOfficeSalesCodeReturnLabelApproval hands records to acme.returns.v1.ReturnLabelApprovalService.
type settleBoxOfficeSalesCodeReturnLabelApproval struct {
	client returnsv1.ReturnLabelApprovalServiceClient
}

func (s settleBoxOfficeSalesCodeReturnLabelApproval) Send(ctx context.Context, rec settleBoxOfficeSalesCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.CommentReturnLabelApproval, &returnsv1.CommentReturnLabelApprovalRequest{ReturnLabel: &returnsv1.ReturnLabel{ReturnLabelId: rec.Status}})
	return err
}
