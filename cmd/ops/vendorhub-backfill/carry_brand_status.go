package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	patientappv1 "github.com/hounddogai/protomap-test-golang/gen/acme/patientapp/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// carryBrandStatus reads acme.catalog.v1.BrandLifecycleService/RenewBrand and hands what it keeps to the sink of its kind.
func carryBrandStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := catalogv1.NewBrandLifecycleServiceClient(conn)
	found, err := reader.RenewBrand(ctx, &catalogv1.RenewBrandRequest{Reason: "live-carry-brand-status"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.BrandLifecycleService/RenewBrand: %w", err)
	}
	record := carryBrandStatusRecord{
		Status:        found.GetOutcome().GetStatus(),
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
	}
	registry := map[string]carryBrandStatusDestination{}
	for _, entry := range []struct {
		kind string
		sink carryBrandStatusDestination
	}{
		{"customer-query", carryBrandStatusCustomerQuery{client: customersv1.NewCustomerQueryServiceClient(conn)}},
		{"patient-home", carryBrandStatusPatientHome{client: patientappv1.NewPatientHomeServiceClient(conn)}},
		{"gift-card-transaction-workflow", carryBrandStatusGiftCardTransactionWorkflow{client: giftcardsv1.NewGiftCardTransactionWorkflowServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["customer-query"].Deliver(ctx, record)
}

// carryBrandStatusDestination is where carryBrandStatus hands each record.
type carryBrandStatusDestination interface {
	Deliver(ctx context.Context, rec carryBrandStatusRecord) error
}

// carryBrandStatusRecord is what carryBrandStatus keeps of each RenewBrand response.
type carryBrandStatusRecord struct {
	Status        string
	CorrelationID string
}

// carryBrandStatusCustomerQuery sends records to acme.customers.v1.CustomerQueryService.
type carryBrandStatusCustomerQuery struct {
	client customersv1.CustomerQueryServiceClient
}

func (s carryBrandStatusCustomerQuery) Deliver(ctx context.Context, rec carryBrandStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.BrowseCustomers, &customersv1.BrowseCustomersRequest{Filter: &customersv1.BrowseCustomersRequest_Filter{Query: rec.CorrelationID, Region: rec.Status}})
	return err
}

// carryBrandStatusPatientHome writes records to acme.patientapp.v1.PatientHomeService.
type carryBrandStatusPatientHome struct {
	client patientappv1.PatientHomeServiceClient
}

func (s carryBrandStatusPatientHome) Deliver(ctx context.Context, rec carryBrandStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.ClonePatientHome, &patientappv1.ClonePatientHomeRequest{RequestId: rec.Status, PatientHome: &patientappv1.PatientHome{PatientHomeId: rec.CorrelationID}})
	return err
}

// carryBrandStatusGiftCardTransactionWorkflow passes records to acme.giftcards.v1.GiftCardTransactionWorkflowService.
type carryBrandStatusGiftCardTransactionWorkflow struct {
	client giftcardsv1.GiftCardTransactionWorkflowServiceClient
}

func (s carryBrandStatusGiftCardTransactionWorkflow) Deliver(ctx context.Context, rec carryBrandStatusRecord) error {
	_, err := s.client.SignalGiftCardTransactionWorkflow(ctx, &giftcardsv1.SignalGiftCardTransactionWorkflowRequest{Details: &giftcardsv1.SignalGiftCardTransactionWorkflowRequest_Details{InitiatedBy: rec.CorrelationID}})
	return err
}
