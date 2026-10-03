package main

import (
	"context"
	"fmt"
	"log/slog"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	lendingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/lending/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	travelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/travel/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushTripsStatus reads acme.travel.v1.TripQueryService/CountTrips and hands what it keeps to the sink of its kind.
func pushTripsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := travelv1.NewTripQueryServiceClient(conn)
	got, err := origin.CountTrips(ctx, &travelv1.CountTripsRequest{OrderBy: "default-push-trips-status"})
	if err != nil {
		return fmt.Errorf("acme.travel.v1.TripQueryService/CountTrips: %w", err)
	}
	row := pushTripsStatusRecord{
		Status:        got.GetResult().GetStatus(),
		Message:       got.GetResult().GetMessage(),
		CorrelationID: got.GetResult().GetCorrelationId(),
	}
	return dispatchPushTripsStatus(ctx, "loan-application-calculation", row, conn)
}

// pushTripsStatusDestination is where pushTripsStatus hands each record.
type pushTripsStatusDestination interface {
	Deliver(ctx context.Context, rec pushTripsStatusRecord) error
}

// pushTripsStatusRecord is what pushTripsStatus keeps of each CountTrips response.
type pushTripsStatusRecord struct {
	Status        string
	Message       string
	CorrelationID string
}

// pushTripsStatusLoanApplicationCalculation sends records to acme.lending.v1.LoanApplicationCalculationService.
type pushTripsStatusLoanApplicationCalculation struct {
	client lendingv1.LoanApplicationCalculationServiceClient
}

func (s pushTripsStatusLoanApplicationCalculation) Deliver(ctx context.Context, rec pushTripsStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.RecalculateLoanApplications, &lendingv1.RecalculateLoanApplicationsRequest{LoanApplication: &lendingv1.LoanApplication{LoanApplicationId: rec.CorrelationID}})
	return err
}

// pushTripsStatusFraudSignalWorkflow writes records to acme.fraud.v1.FraudSignalWorkflowService.
type pushTripsStatusFraudSignalWorkflow struct {
	client fraudv1.FraudSignalWorkflowServiceClient
}

func (s pushTripsStatusFraudSignalWorkflow) Deliver(ctx context.Context, rec pushTripsStatusRecord) error {
	_, err := s.client.PauseFraudSignalWorkflow(ctx, &fraudv1.PauseFraudSignalWorkflowRequest{FraudSignal: &fraudv1.FraudSignal{FraudSignalId: rec.Message}})
	return err
}

// pushTripsStatusStorefrontSessionGateway sends records to acme.storefront.v1.StorefrontSessionGatewayService.
type pushTripsStatusStorefrontSessionGateway struct {
	client storefrontv1.StorefrontSessionGatewayServiceClient
}

func (s pushTripsStatusStorefrontSessionGateway) Deliver(ctx context.Context, rec pushTripsStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetStorefrontSessionSummary, &storefrontv1.GetStorefrontSessionSummaryRequest{StorefrontSessionId: rec.CorrelationID})
	return err
}

// pushTripsStatusLogOnly only logs, for kinds no service takes yet.
type pushTripsStatusLogOnly struct{}

func (pushTripsStatusLogOnly) Deliver(ctx context.Context, rec pushTripsStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// dispatchPushTripsStatus picks the writer of a kind and runs it.
func dispatchPushTripsStatus(ctx context.Context, kind string, rec pushTripsStatusRecord, conn grpc.ClientConnInterface) error {
	write := pushTripsStatusLogOnly{}.Deliver
	switch kind {
	case "loan-application-calculation":
		write = pushTripsStatusLoanApplicationCalculation{client: lendingv1.NewLoanApplicationCalculationServiceClient(conn)}.Deliver
	case "fraud-signal-workflow":
		write = pushTripsStatusFraudSignalWorkflow{client: fraudv1.NewFraudSignalWorkflowServiceClient(conn)}.Deliver
	case "storefront-session-gateway":
		write = pushTripsStatusStorefrontSessionGateway{client: storefrontv1.NewStorefrontSessionGatewayServiceClient(conn)}.Deliver
	}
	return write(ctx, rec)
}
