package main

import (
	"context"
	"fmt"

	invoicingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/invoicing/v1"
	modelregistryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/modelregistry/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushRestockDecisionLifecycleName reads acme.returns.v1.RestockDecisionLifecycleService/GetRestockDecisionLifecycle and hands what it keeps to the sink of its kind.
func pushRestockDecisionLifecycleName(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := returnsv1.NewRestockDecisionLifecycleServiceClient(conn)
	resp, err := origin.GetRestockDecisionLifecycle(ctx, &returnsv1.GetRestockDecisionLifecycleRequest{RestockDecisionId: "nightly-push-restock-decision-lifecycle-name"})
	if err != nil {
		return fmt.Errorf("acme.returns.v1.RestockDecisionLifecycleService/GetRestockDecisionLifecycle: %w", err)
	}
	record := pushRestockDecisionLifecycleNameRecord{
		Name:          text.Normalize(resp.GetRestockDecision().GetName()),
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Status:        resp.GetResult().GetStatus(),
		Message:       resp.GetResult().GetMessage(),
	}
	for _, sink := range []pushRestockDecisionLifecycleNameSink{
		pushRestockDecisionLifecycleNameRegisteredModelQuery{client: modelregistryv1.NewRegisteredModelQueryServiceClient(conn)},
		pushRestockDecisionLifecycleNameInvoiceBatchCalculation{client: invoicingv1.NewInvoiceBatchCalculationServiceClient(conn)},
	} {
		if err := sink.Apply(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// pushRestockDecisionLifecycleNameSink is where pushRestockDecisionLifecycleName hands each record.
type pushRestockDecisionLifecycleNameSink interface {
	Apply(ctx context.Context, rec pushRestockDecisionLifecycleNameRecord) error
}

// pushRestockDecisionLifecycleNameRecord is what pushRestockDecisionLifecycleName keeps of each GetRestockDecisionLifecycle response.
type pushRestockDecisionLifecycleNameRecord struct {
	Name          string
	CorrelationID string
	Status        string
	Message       string
}

// pushRestockDecisionLifecycleNameRegisteredModelQuery hands records to acme.modelregistry.v1.RegisteredModelQueryService.
type pushRestockDecisionLifecycleNameRegisteredModelQuery struct {
	client modelregistryv1.RegisteredModelQueryServiceClient
}

func (s pushRestockDecisionLifecycleNameRegisteredModelQuery) Apply(ctx context.Context, rec pushRestockDecisionLifecycleNameRecord) error {
	_, err := s.client.PeekRegisteredModel(ctx, &modelregistryv1.PeekRegisteredModelRequest{RegisteredModelId: rec.CorrelationID})
	return err
}

// pushRestockDecisionLifecycleNameInvoiceBatchCalculation sends records to acme.invoicing.v1.InvoiceBatchCalculationService.
type pushRestockDecisionLifecycleNameInvoiceBatchCalculation struct {
	client invoicingv1.InvoiceBatchCalculationServiceClient
}

func (s pushRestockDecisionLifecycleNameInvoiceBatchCalculation) Apply(ctx context.Context, rec pushRestockDecisionLifecycleNameRecord) error {
	_, err := grpcx.Call(ctx, s.client.CalculateInvoiceBatch, &invoicingv1.CalculateInvoiceBatchRequest{InvoiceBatch: &invoicingv1.InvoiceBatch{Number: rec.CorrelationID, InvoiceBatchId: rec.Name}, Details: &invoicingv1.CalculateInvoiceBatchRequest_Details{CurrencyCode: rec.Status}})
	return err
}
