package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportOrderAmendmentID reads acme.orders.v1.OrderAmendmentApprovalService/RejectOrderAmendment and hands what it keeps to the sink of its kind.
func exportOrderAmendmentID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := ordersv1.NewOrderAmendmentApprovalServiceClient(conn)
	reply, err := source.RejectOrderAmendment(ctx, &ordersv1.RejectOrderAmendmentRequest{OrderAmendmentId: "live-export-order-amendment-id"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderAmendmentApprovalService/RejectOrderAmendment: %w", err)
	}
	row := exportOrderAmendmentIDRecord{
		ReferenceID: reply.GetOutcome().GetReferenceId(),
		Number:      reply.GetOrderAmendment().GetNumber(),
	}
	return actOnExportOrderAmendmentID(ctx, "brand-reporting", row, conn)
}

// exportOrderAmendmentIDWriter is where exportOrderAmendmentID hands each record.
type exportOrderAmendmentIDWriter interface {
	Write(ctx context.Context, rec exportOrderAmendmentIDRecord) error
}

// exportOrderAmendmentIDRecord is what exportOrderAmendmentID keeps of each RejectOrderAmendment response.
type exportOrderAmendmentIDRecord struct {
	ReferenceID string
	Number      string
}

// exportOrderAmendmentIDBrandReporting passes records to acme.catalog.v1.BrandReportingService.
type exportOrderAmendmentIDBrandReporting struct {
	client catalogv1.BrandReportingServiceClient
}

func (s exportOrderAmendmentIDBrandReporting) Write(ctx context.Context, rec exportOrderAmendmentIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ShareBrandReport, &catalogv1.ShareBrandReportRequest{BrandId: rec.Number, Reason: rec.ReferenceID})
	return err
}

// exportOrderAmendmentIDParcelQuery writes records to acme.shipping.v1.ParcelQueryService.
type exportOrderAmendmentIDParcelQuery struct {
	client shippingv1.ParcelQueryServiceClient
}

func (s exportOrderAmendmentIDParcelQuery) Write(ctx context.Context, rec exportOrderAmendmentIDRecord) error {
	_, err := s.client.LookupParcel(ctx, &shippingv1.LookupParcelRequest{ParcelId: rec.ReferenceID})
	return err
}

// actOnExportOrderAmendmentID runs the action registered for kind.
func actOnExportOrderAmendmentID(ctx context.Context, kind string, rec exportOrderAmendmentIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"brand-reporting": func(ctx context.Context) error {
			return exportOrderAmendmentIDBrandReporting{client: catalogv1.NewBrandReportingServiceClient(conn)}.Write(ctx, rec)
		},
		"parcel-query": func(ctx context.Context) error {
			return exportOrderAmendmentIDParcelQuery{client: shippingv1.NewParcelQueryServiceClient(conn)}.Write(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
