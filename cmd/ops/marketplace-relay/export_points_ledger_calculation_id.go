package main

import (
	"context"
	"fmt"

	insurancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/insurance/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	"google.golang.org/grpc"
)

// exportPointsLedgerCalculationID reads acme.loyalty.v1.PointsLedgerCalculationService/ExplainPointsLedgerCalculation and hands what it keeps to acme.insurance.v1.PolicyCalculationService.
func exportPointsLedgerCalculationID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := loyaltyv1.NewPointsLedgerCalculationServiceClient(conn)
	reply, err := origin.ExplainPointsLedgerCalculation(ctx, &loyaltyv1.ExplainPointsLedgerCalculationRequest{Reason: "default-export-points-ledger-calculation-id"})
	if err != nil {
		return fmt.Errorf("acme.loyalty.v1.PointsLedgerCalculationService/ExplainPointsLedgerCalculation: %w", err)
	}
	row := exportPointsLedgerCalculationIDRecord{
		PointsLedgerID: reply.GetPointsLedger().GetPointsLedgerId(),
		ReferenceID:    reply.GetOutcome().GetReferenceId(),
		Message:        reply.GetResult().GetMessage(),
		Status:         reply.GetOutcome().GetStatus(),
	}
	return exportPointsLedgerCalculationIDPolicyCalculation{client: insurancev1.NewPolicyCalculationServiceClient(conn)}.Apply(ctx, row)
}

// exportPointsLedgerCalculationIDRecord is what exportPointsLedgerCalculationID keeps of each ExplainPointsLedgerCalculation response.
type exportPointsLedgerCalculationIDRecord struct {
	PointsLedgerID string
	ReferenceID    string
	Message        string
	Status         string
}

// exportPointsLedgerCalculationIDPolicyCalculation passes records to acme.insurance.v1.PolicyCalculationService.
type exportPointsLedgerCalculationIDPolicyCalculation struct {
	client insurancev1.PolicyCalculationServiceClient
}

func (s exportPointsLedgerCalculationIDPolicyCalculation) Apply(ctx context.Context, rec exportPointsLedgerCalculationIDRecord) error {
	_, err := s.client.GetPolicyRates(ctx, &insurancev1.GetPolicyRatesRequest{PolicyId: rec.PointsLedgerID})
	return err
}
