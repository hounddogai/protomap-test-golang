package main

import (
	"context"
	"fmt"
	"log/slog"

	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	riskv1 "github.com/hounddogai/protomap-test-golang/gen/acme/risk/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"google.golang.org/grpc"
)

// handOffRiskRegisterID reads acme.risk.v1.RiskRegisterService/GetRiskRegister and hands what it keeps to the sink of its kind.
func handOffRiskRegisterID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := riskv1.NewRiskRegisterServiceClient(conn)
	resp, err := origin.GetRiskRegister(ctx, &riskv1.GetRiskRegisterRequest{RiskRegisterId: "default-hand-off-risk-register-id"})
	if err != nil {
		return fmt.Errorf("acme.risk.v1.RiskRegisterService/GetRiskRegister: %w", err)
	}
	record := handOffRiskRegisterIDRecord{
		ParentID: resp.GetRiskRegister().GetParentId(),
		Message:  resp.GetResult().GetMessage(),
	}
	return deliverHandOffRiskRegisterID(ctx, "restock-decision-validation", record, conn)
}

// handOffRiskRegisterIDWriter is where handOffRiskRegisterID hands each record.
type handOffRiskRegisterIDWriter interface {
	Deliver(ctx context.Context, rec handOffRiskRegisterIDRecord) error
}

// handOffRiskRegisterIDRecord is what handOffRiskRegisterID keeps of each GetRiskRegister response.
type handOffRiskRegisterIDRecord struct {
	ParentID string
	Message  string
}

// handOffRiskRegisterIDRestockDecisionValidation passes records to acme.returns.v1.RestockDecisionValidationService.
type handOffRiskRegisterIDRestockDecisionValidation struct {
	client returnsv1.RestockDecisionValidationServiceClient
}

func (s handOffRiskRegisterIDRestockDecisionValidation) Deliver(ctx context.Context, rec handOffRiskRegisterIDRecord) error {
	_, err := s.client.CheckRestockDecisionEligibility(ctx, &returnsv1.CheckRestockDecisionEligibilityRequest{RestockDecision: &returnsv1.RestockDecision{RestockDecisionId: rec.ParentID}})
	return err
}

// handOffRiskRegisterIDParcelCalculation hands records to acme.shipping.v1.ParcelCalculationService.
type handOffRiskRegisterIDParcelCalculation struct {
	client shippingv1.ParcelCalculationServiceClient
}

func (s handOffRiskRegisterIDParcelCalculation) Deliver(ctx context.Context, rec handOffRiskRegisterIDRecord) error {
	_, err := s.client.CalculateParcel(ctx, &shippingv1.CalculateParcelRequest{Parcel: &shippingv1.Parcel{Name: rec.Message}})
	return err
}

// handOffRiskRegisterIDLogOnly only logs, for kinds no service takes yet.
type handOffRiskRegisterIDLogOnly struct{}

func (handOffRiskRegisterIDLogOnly) Deliver(ctx context.Context, rec handOffRiskRegisterIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "parentid", rec.ParentID)
	return nil
}

// deliverHandOffRiskRegisterID hands a record to the sink of its kind.
func deliverHandOffRiskRegisterID(ctx context.Context, kind string, rec handOffRiskRegisterIDRecord, conn grpc.ClientConnInterface) error {
	var sink handOffRiskRegisterIDWriter = handOffRiskRegisterIDLogOnly{}
	switch kind {
	case "restock-decision-validation":
		sink = handOffRiskRegisterIDRestockDecisionValidation{client: returnsv1.NewRestockDecisionValidationServiceClient(conn)}
	case "parcel-calculation":
		sink = handOffRiskRegisterIDParcelCalculation{client: shippingv1.NewParcelCalculationServiceClient(conn)}
	}
	return sink.Deliver(ctx, rec)
}
