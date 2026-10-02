package main

import (
	"context"
	"fmt"
	"log/slog"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	performancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/performance/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// handOffHouseholdDecisionName reads acme.customers.v1.HouseholdValidationService/ExplainHouseholdDecision and hands what it keeps to the sink of its kind.
func handOffHouseholdDecisionName(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := customersv1.NewHouseholdValidationServiceClient(conn)
	resp, err := upstream.ExplainHouseholdDecision(ctx, &customersv1.ExplainHouseholdDecisionRequest{HouseholdId: "nightly-hand-off-household-decision-name"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.HouseholdValidationService/ExplainHouseholdDecision: %w", err)
	}
	record := handOffHouseholdDecisionNameRecord{
		Name:          resp.GetHousehold().GetName(),
		Message:       text.Normalize(resp.GetOutcome().GetMessage()),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	return dispatchHandOffHouseholdDecisionName(ctx, "review", record, conn)
}

// handOffHouseholdDecisionNameTarget is where handOffHouseholdDecisionName hands each record.
type handOffHouseholdDecisionNameTarget interface {
	Apply(ctx context.Context, rec handOffHouseholdDecisionNameRecord) error
}

// handOffHouseholdDecisionNameRecord is what handOffHouseholdDecisionName keeps of each ExplainHouseholdDecision response.
type handOffHouseholdDecisionNameRecord struct {
	Name          string
	Message       string
	CorrelationID string
}

// handOffHouseholdDecisionNamePartnerOrderIntegration passes records to acme.partnerapi.v1.PartnerOrderIntegrationService.
type handOffHouseholdDecisionNamePartnerOrderIntegration struct {
	client partnerapiv1.PartnerOrderIntegrationServiceClient
}

func (s handOffHouseholdDecisionNamePartnerOrderIntegration) Apply(ctx context.Context, rec handOffHouseholdDecisionNameRecord) error {
	_, err := s.client.ListPartnerOrderSources(ctx, &partnerapiv1.ListPartnerOrderSourcesRequest{Page: &commonv1.PageRequest{PageToken: rec.Message}, Filter: &partnerapiv1.ListPartnerOrderSourcesRequest_Filter{Query: rec.CorrelationID}})
	return err
}

// handOffHouseholdDecisionNamePaymentInstrumentWorkflow passes records to acme.payments.v1.PaymentInstrumentWorkflowService.
type handOffHouseholdDecisionNamePaymentInstrumentWorkflow struct {
	client paymentsv1.PaymentInstrumentWorkflowServiceClient
}

func (s handOffHouseholdDecisionNamePaymentInstrumentWorkflow) Apply(ctx context.Context, rec handOffHouseholdDecisionNameRecord) error {
	_, err := s.client.StartPaymentInstrumentWorkflow(ctx, &paymentsv1.StartPaymentInstrumentWorkflowRequest{PaymentInstrument: &paymentsv1.PaymentInstrument{CurrencyCode: rec.Message, PaymentInstrumentId: rec.CorrelationID}, Details: &paymentsv1.StartPaymentInstrumentWorkflowRequest_Details{Step: rec.Name}})
	return err
}

// handOffHouseholdDecisionNameReview sends records to acme.performance.v1.ReviewService.
type handOffHouseholdDecisionNameReview struct {
	client performancev1.ReviewServiceClient
}

func (s handOffHouseholdDecisionNameReview) Apply(ctx context.Context, rec handOffHouseholdDecisionNameRecord) error {
	_, err := s.client.UpdateReview(ctx, &performancev1.UpdateReviewRequest{Review: &performancev1.Review{ReviewId: rec.Message}})
	return err
}

// handOffHouseholdDecisionNameLogOnly only logs, for kinds no service takes yet.
type handOffHouseholdDecisionNameLogOnly struct{}

func (handOffHouseholdDecisionNameLogOnly) Apply(ctx context.Context, rec handOffHouseholdDecisionNameRecord) error {
	slog.InfoContext(ctx, "no sink for record", "name", rec.Name)
	return nil
}

// dispatchHandOffHouseholdDecisionName picks the writer of a kind and runs it.
func dispatchHandOffHouseholdDecisionName(ctx context.Context, kind string, rec handOffHouseholdDecisionNameRecord, conn grpc.ClientConnInterface) error {
	write := handOffHouseholdDecisionNameLogOnly{}.Apply
	switch kind {
	case "partner-order-integration":
		write = handOffHouseholdDecisionNamePartnerOrderIntegration{client: partnerapiv1.NewPartnerOrderIntegrationServiceClient(conn)}.Apply
	case "payment-instrument-workflow":
		write = handOffHouseholdDecisionNamePaymentInstrumentWorkflow{client: paymentsv1.NewPaymentInstrumentWorkflowServiceClient(conn)}.Apply
	case "review":
		write = handOffHouseholdDecisionNameReview{client: performancev1.NewReviewServiceClient(conn)}.Apply
	}
	return write(ctx, rec)
}
