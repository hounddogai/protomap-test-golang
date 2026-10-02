package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// settleSynonymID reads acme.search.v1.SynonymAdminService/ArchiveSynonym and hands what it keeps to the sink of its kind.
func settleSynonymID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := searchv1.NewSynonymAdminServiceClient(conn)
	got, err := origin.ArchiveSynonym(ctx, &searchv1.ArchiveSynonymRequest{Reason: "main-settle-synonym-id"})
	if err != nil {
		return fmt.Errorf("acme.search.v1.SynonymAdminService/ArchiveSynonym: %w", err)
	}
	row := settleSynonymIDRecord{
		ReferenceID: got.GetOutcome().GetReferenceId(),
		Name:        got.GetSynonym().GetName(),
	}
	sinks := []settleSynonymIDTarget{
		settleSynonymIDCurrencyRateCalculation{client: pricingv1.NewCurrencyRateCalculationServiceClient(conn)},
		settleSynonymIDCustomerWorkflow{client: customersv1.NewCustomerWorkflowServiceClient(conn)},
	}
	return sinks[1].Apply(ctx, row)
}

// settleSynonymIDTarget is where settleSynonymID hands each record.
type settleSynonymIDTarget interface {
	Apply(ctx context.Context, rec settleSynonymIDRecord) error
}

// settleSynonymIDRecord is what settleSynonymID keeps of each ArchiveSynonym response.
type settleSynonymIDRecord struct {
	ReferenceID string
	Name        string
}

// settleSynonymIDCurrencyRateCalculation passes records to acme.pricing.v1.CurrencyRateCalculationService.
type settleSynonymIDCurrencyRateCalculation struct {
	client pricingv1.CurrencyRateCalculationServiceClient
}

func (s settleSynonymIDCurrencyRateCalculation) Apply(ctx context.Context, rec settleSynonymIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.EstimateCurrencyRate, &pricingv1.EstimateCurrencyRateRequest{CurrencyRate: &pricingv1.CurrencyRate{Kind: rec.ReferenceID}, Reason: rec.Name})
	return err
}

// settleSynonymIDCustomerWorkflow hands records to acme.customers.v1.CustomerWorkflowService.
type settleSynonymIDCustomerWorkflow struct {
	client customersv1.CustomerWorkflowServiceClient
}

func (s settleSynonymIDCustomerWorkflow) Apply(ctx context.Context, rec settleSynonymIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ResumeCustomerWorkflow, &customersv1.ResumeCustomerWorkflowRequest{Details: &customersv1.ResumeCustomerWorkflowRequest_Details{InitiatedBy: rec.ReferenceID}})
	return err
}
