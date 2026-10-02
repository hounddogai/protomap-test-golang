package main

import (
	"context"
	"fmt"
	"log/slog"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	employeesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/employees/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// routeEmployeesToken reads acme.employees.v1.EmployeeQueryService/SuggestEmployees and hands what it keeps to the sink of its kind.
func routeEmployeesToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := employeesv1.NewEmployeeQueryServiceClient(conn)
	got, err := origin.SuggestEmployees(ctx, &employeesv1.SuggestEmployeesRequest{OrderBy: "nightly-route-employees-token"})
	if err != nil {
		return fmt.Errorf("acme.employees.v1.EmployeeQueryService/SuggestEmployees: %w", err)
	}
	record := routeEmployeesTokenRecord{
		NextPageToken: text.Normalize(got.GetPageInfo().GetNextPageToken()),
		Message:       text.Normalize(got.GetResult().GetMessage()),
		CorrelationID: got.GetResult().GetCorrelationId(),
	}
	return dispatchRouteEmployeesToken(ctx, "redemption-validation", record, conn)
}

// routeEmployeesTokenTarget is where routeEmployeesToken hands each record.
type routeEmployeesTokenTarget interface {
	Forward(ctx context.Context, rec routeEmployeesTokenRecord) error
}

// routeEmployeesTokenRecord is what routeEmployeesToken keeps of each SuggestEmployees response.
type routeEmployeesTokenRecord struct {
	NextPageToken string
	Message       string
	CorrelationID string
}

// routeEmployeesTokenRedemptionValidation hands records to acme.promotions.v1.RedemptionValidationService.
type routeEmployeesTokenRedemptionValidation struct {
	client promotionsv1.RedemptionValidationServiceClient
}

func (s routeEmployeesTokenRedemptionValidation) Forward(ctx context.Context, rec routeEmployeesTokenRecord) error {
	_, err := s.client.GetRedemptionRules(ctx, &promotionsv1.GetRedemptionRulesRequest{RedemptionId: rec.CorrelationID})
	return err
}

// routeEmployeesTokenTierLifecycle hands records to acme.loyalty.v1.TierLifecycleService.
type routeEmployeesTokenTierLifecycle struct {
	client loyaltyv1.TierLifecycleServiceClient
}

func (s routeEmployeesTokenTierLifecycle) Forward(ctx context.Context, rec routeEmployeesTokenRecord) error {
	_, err := s.client.ReinstateTier(ctx, &loyaltyv1.ReinstateTierRequest{Details: &loyaltyv1.ReinstateTierRequest_Details{ReasonCode: rec.NextPageToken}, Reason: rec.CorrelationID})
	return err
}

// routeEmployeesTokenCheckoutSessionWorkflow passes records to acme.checkout.v1.CheckoutSessionWorkflowService.
type routeEmployeesTokenCheckoutSessionWorkflow struct {
	client checkoutv1.CheckoutSessionWorkflowServiceClient
}

func (s routeEmployeesTokenCheckoutSessionWorkflow) Forward(ctx context.Context, rec routeEmployeesTokenRecord) error {
	_, err := s.client.SignalCheckoutSessionWorkflow(ctx, &checkoutv1.SignalCheckoutSessionWorkflowRequest{Details: &checkoutv1.SignalCheckoutSessionWorkflowRequest_Details{Step: rec.Message, InitiatedBy: rec.CorrelationID}})
	return err
}

// routeEmployeesTokenLogOnly only logs, for kinds no service takes yet.
type routeEmployeesTokenLogOnly struct{}

func (routeEmployeesTokenLogOnly) Forward(ctx context.Context, rec routeEmployeesTokenRecord) error {
	slog.InfoContext(ctx, "no sink for record", "nextpagetoken", rec.NextPageToken)
	return nil
}

// dispatchRouteEmployeesToken picks the writer of a kind and runs it.
func dispatchRouteEmployeesToken(ctx context.Context, kind string, rec routeEmployeesTokenRecord, conn grpc.ClientConnInterface) error {
	write := routeEmployeesTokenLogOnly{}.Forward
	switch kind {
	case "redemption-validation":
		write = routeEmployeesTokenRedemptionValidation{client: promotionsv1.NewRedemptionValidationServiceClient(conn)}.Forward
	case "tier-lifecycle":
		write = routeEmployeesTokenTierLifecycle{client: loyaltyv1.NewTierLifecycleServiceClient(conn)}.Forward
	case "checkout-session-workflow":
		write = routeEmployeesTokenCheckoutSessionWorkflow{client: checkoutv1.NewCheckoutSessionWorkflowServiceClient(conn)}.Forward
	}
	return write(ctx, rec)
}
