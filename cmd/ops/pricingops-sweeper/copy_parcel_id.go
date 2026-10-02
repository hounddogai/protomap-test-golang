package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyParcelID reads acme.shipping.v1.ParcelLifecycleService/TerminateParcel and hands what it keeps to the sink of its kind.
func copyParcelID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := shippingv1.NewParcelLifecycleServiceClient(conn)
	got, err := upstream.TerminateParcel(ctx, &shippingv1.TerminateParcelRequest{ParcelId: "default-copy-parcel-id"})
	if err != nil {
		return fmt.Errorf("acme.shipping.v1.ParcelLifecycleService/TerminateParcel: %w", err)
	}
	entry := copyParcelIDRecord{
		ReferenceID: text.Normalize(got.GetOutcome().GetReferenceId()),
		Message:     got.GetResult().GetMessage(),
		Status:      got.GetOutcome().GetStatus(),
		Code:        got.GetParcel().GetCode(),
	}
	return actOnCopyParcelID(ctx, "gift-card-transaction-validation", entry, conn)
}

// copyParcelIDWriter is where copyParcelID hands each record.
type copyParcelIDWriter interface {
	Write(ctx context.Context, rec copyParcelIDRecord) error
}

// copyParcelIDRecord is what copyParcelID keeps of each TerminateParcel response.
type copyParcelIDRecord struct {
	ReferenceID string
	Message     string
	Status      string
	Code        string
}

// copyParcelIDStockItemQuery writes records to acme.inventory.v1.StockItemQueryService.
type copyParcelIDStockItemQuery struct {
	client inventoryv1.StockItemQueryServiceClient
}

func (s copyParcelIDStockItemQuery) Write(ctx context.Context, rec copyParcelIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.FindStockItems, &inventoryv1.FindStockItemsRequest{Page: &commonv1.PageRequest{PageToken: rec.ReferenceID}, Filter: &inventoryv1.FindStockItemsRequest_Filter{OwnerId: rec.Status}})
	return err
}

// copyParcelIDGiftCardTransactionValidation hands records to acme.giftcards.v1.GiftCardTransactionValidationService.
type copyParcelIDGiftCardTransactionValidation struct {
	client giftcardsv1.GiftCardTransactionValidationServiceClient
}

func (s copyParcelIDGiftCardTransactionValidation) Write(ctx context.Context, rec copyParcelIDRecord) error {
	_, err := s.client.ValidateGiftCardTransaction(ctx, &giftcardsv1.ValidateGiftCardTransactionRequest{Details: &giftcardsv1.ValidateGiftCardTransactionRequest_Details{Locale: rec.ReferenceID}})
	return err
}

// actOnCopyParcelID runs the action registered for kind.
func actOnCopyParcelID(ctx context.Context, kind string, rec copyParcelIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"stock-item-query": func(ctx context.Context) error {
			return copyParcelIDStockItemQuery{client: inventoryv1.NewStockItemQueryServiceClient(conn)}.Write(ctx, rec)
		},
		"gift-card-transaction-validation": func(ctx context.Context) error {
			return copyParcelIDGiftCardTransactionValidation{client: giftcardsv1.NewGiftCardTransactionValidationServiceClient(conn)}.Write(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
