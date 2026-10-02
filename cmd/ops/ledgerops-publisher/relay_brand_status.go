package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayBrandStatus reads acme.catalog.v1.BrandLifecycleService/TerminateBrand and hands what it keeps to the sink of its kind.
func relayBrandStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := catalogv1.NewBrandLifecycleServiceClient(conn)
	resp, err := origin.TerminateBrand(ctx, &catalogv1.TerminateBrandRequest{Reason: "primary-relay-brand-status"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.BrandLifecycleService/TerminateBrand: %w", err)
	}
	rec := relayBrandStatusRecord{
		Status:        resp.GetResult().GetStatus(),
		OutcomeStatus: resp.GetOutcome().GetStatus(),
	}
	sinks := map[string]relayBrandStatusSink{
		"payment-instrument-validation": relayBrandStatusPaymentInstrumentValidation{client: paymentsv1.NewPaymentInstrumentValidationServiceClient(conn)},
		"seller-workflow":               relayBrandStatusSellerWorkflow{client: sellersv1.NewSellerWorkflowServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "seller-workflow" {
			continue
		}
		if err := sink.Send(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// relayBrandStatusSink is where relayBrandStatus hands each record.
type relayBrandStatusSink interface {
	Send(ctx context.Context, rec relayBrandStatusRecord) error
}

// relayBrandStatusRecord is what relayBrandStatus keeps of each TerminateBrand response.
type relayBrandStatusRecord struct {
	Status        string
	OutcomeStatus string
}

// relayBrandStatusPaymentInstrumentValidation sends records to acme.payments.v1.PaymentInstrumentValidationService.
type relayBrandStatusPaymentInstrumentValidation struct {
	client paymentsv1.PaymentInstrumentValidationServiceClient
}

func (s relayBrandStatusPaymentInstrumentValidation) Send(ctx context.Context, rec relayBrandStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.PreviewPaymentInstrument, &paymentsv1.PreviewPaymentInstrumentRequest{Reason: rec.Status, PaymentInstrumentId: rec.OutcomeStatus})
	return err
}

// relayBrandStatusSellerWorkflow passes records to acme.sellers.v1.SellerWorkflowService.
type relayBrandStatusSellerWorkflow struct {
	client sellersv1.SellerWorkflowServiceClient
}

func (s relayBrandStatusSellerWorkflow) Send(ctx context.Context, rec relayBrandStatusRecord) error {
	_, err := s.client.ListSellerWorkflows(ctx, &sellersv1.ListSellerWorkflowsRequest{OrderBy: rec.OutcomeStatus, Filter: &sellersv1.ListSellerWorkflowsRequest_Filter{OwnerId: rec.Status}})
	return err
}
