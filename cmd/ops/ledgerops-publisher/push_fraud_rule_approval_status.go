package main

import (
	"context"
	"fmt"

	driversv1 "github.com/hounddogai/protomap-test-golang/gen/acme/drivers/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	lendingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/lending/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushFraudRuleApprovalStatus reads acme.fraud.v1.FraudRuleApprovalService/DelegateFraudRuleApproval and hands what it keeps to the sink of its kind.
func pushFraudRuleApprovalStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := fraudv1.NewFraudRuleApprovalServiceClient(conn)
	reply, err := reader.DelegateFraudRuleApproval(ctx, &fraudv1.DelegateFraudRuleApprovalRequest{FraudRuleId: "live-push-fraud-rule-approval-status"})
	if err != nil {
		return fmt.Errorf("acme.fraud.v1.FraudRuleApprovalService/DelegateFraudRuleApproval: %w", err)
	}
	rec := pushFraudRuleApprovalStatusRecord{
		Status:        reply.GetResult().GetStatus(),
		Description:   reply.GetFraudRule().GetDescription(),
		OutcomeStatus: text.Normalize(reply.GetOutcome().GetStatus()),
		Message:       reply.GetOutcome().GetMessage(),
	}
	registry := map[string]pushFraudRuleApprovalStatusTarget{}
	for _, entry := range []struct {
		kind string
		sink pushFraudRuleApprovalStatusTarget
	}{
		{"loan-application-calculation", pushFraudRuleApprovalStatusLoanApplicationCalculation{client: lendingv1.NewLoanApplicationCalculationServiceClient(conn)}},
		{"manifest-lifecycle", pushFraudRuleApprovalStatusManifestLifecycle{client: shippingv1.NewManifestLifecycleServiceClient(conn)}},
		{"driver", pushFraudRuleApprovalStatusDriver{client: driversv1.NewDriverServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["loan-application-calculation"].Write(ctx, rec)
}

// pushFraudRuleApprovalStatusTarget is where pushFraudRuleApprovalStatus hands each record.
type pushFraudRuleApprovalStatusTarget interface {
	Write(ctx context.Context, rec pushFraudRuleApprovalStatusRecord) error
}

// pushFraudRuleApprovalStatusRecord is what pushFraudRuleApprovalStatus keeps of each DelegateFraudRuleApproval response.
type pushFraudRuleApprovalStatusRecord struct {
	Status        string
	Description   string
	OutcomeStatus string
	Message       string
}

// pushFraudRuleApprovalStatusLoanApplicationCalculation passes records to acme.lending.v1.LoanApplicationCalculationService.
type pushFraudRuleApprovalStatusLoanApplicationCalculation struct {
	client lendingv1.LoanApplicationCalculationServiceClient
}

func (s pushFraudRuleApprovalStatusLoanApplicationCalculation) Write(ctx context.Context, rec pushFraudRuleApprovalStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.RecalculateLoanApplications, &lendingv1.RecalculateLoanApplicationsRequest{Details: &lendingv1.RecalculateLoanApplicationsRequest_Details{CurrencyCode: rec.OutcomeStatus}})
	return err
}

// pushFraudRuleApprovalStatusManifestLifecycle hands records to acme.shipping.v1.ManifestLifecycleService.
type pushFraudRuleApprovalStatusManifestLifecycle struct {
	client shippingv1.ManifestLifecycleServiceClient
}

func (s pushFraudRuleApprovalStatusManifestLifecycle) Write(ctx context.Context, rec pushFraudRuleApprovalStatusRecord) error {
	_, err := s.client.ExpireManifest(ctx, &shippingv1.ExpireManifestRequest{Reason: rec.Message})
	return err
}

// pushFraudRuleApprovalStatusDriver sends records to acme.drivers.v1.DriverService.
type pushFraudRuleApprovalStatusDriver struct{ client driversv1.DriverServiceClient }

func (s pushFraudRuleApprovalStatusDriver) Write(ctx context.Context, rec pushFraudRuleApprovalStatusRecord) error {
	_, err := s.client.CreateDriver(ctx, &driversv1.CreateDriverRequest{RequestId: rec.Description, Driver: &driversv1.Driver{DriverId: rec.OutcomeStatus}})
	return err
}
