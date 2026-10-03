package main

import (
	"context"
	"fmt"

	audiencesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audiences/v1"
	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"google.golang.org/grpc"
)

// carryProductVariantID reads acme.catalog.v1.ProductVariantCalculationService/EstimateProductVariant and hands what it keeps to the sink of its kind.
func carryProductVariantID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := catalogv1.NewProductVariantCalculationServiceClient(conn)
	found, err := upstream.EstimateProductVariant(ctx, &catalogv1.EstimateProductVariantRequest{ProductVariantId: "live-carry-product-variant-id"})
	if err != nil {
		return fmt.Errorf("acme.catalog.v1.ProductVariantCalculationService/EstimateProductVariant: %w", err)
	}
	record := carryProductVariantIDRecord{
		CorrelationID: found.GetResult().GetCorrelationId(),
		CurrencyCode:  found.GetBreakdown().GetCurrencyCode(),
	}
	return actOnCarryProductVariantID(ctx, "tracking-event-lifecycle", record, conn)
}

// carryProductVariantIDTarget is where carryProductVariantID hands each record.
type carryProductVariantIDTarget interface {
	Write(ctx context.Context, rec carryProductVariantIDRecord) error
}

// carryProductVariantIDRecord is what carryProductVariantID keeps of each EstimateProductVariant response.
type carryProductVariantIDRecord struct {
	CorrelationID string
	CurrencyCode  string
}

// carryProductVariantIDAudience hands records to acme.audiences.v1.AudienceService.
type carryProductVariantIDAudience struct {
	client audiencesv1.AudienceServiceClient
}

func (s carryProductVariantIDAudience) Write(ctx context.Context, rec carryProductVariantIDRecord) error {
	_, err := s.client.SearchAudiences(ctx, &audiencesv1.SearchAudiencesRequest{Filter: &audiencesv1.SearchAudiencesRequest_Filter{Region: rec.CorrelationID}, OrderBy: rec.CurrencyCode})
	return err
}

// carryProductVariantIDTrackingEventLifecycle writes records to acme.shipping.v1.TrackingEventLifecycleService.
type carryProductVariantIDTrackingEventLifecycle struct {
	client shippingv1.TrackingEventLifecycleServiceClient
}

func (s carryProductVariantIDTrackingEventLifecycle) Write(ctx context.Context, rec carryProductVariantIDRecord) error {
	_, err := s.client.RenewTrackingEvent(ctx, &shippingv1.RenewTrackingEventRequest{TrackingEventId: rec.CorrelationID, Details: &shippingv1.RenewTrackingEventRequest_Details{ReasonCode: rec.CurrencyCode}})
	return err
}

// carryProductVariantIDProductVariantWorkflow sends records to acme.catalog.v1.ProductVariantWorkflowService.
type carryProductVariantIDProductVariantWorkflow struct {
	client catalogv1.ProductVariantWorkflowServiceClient
}

func (s carryProductVariantIDProductVariantWorkflow) Write(ctx context.Context, rec carryProductVariantIDRecord) error {
	_, err := s.client.CancelProductVariantWorkflow(ctx, &catalogv1.CancelProductVariantWorkflowRequest{ProductVariantId: rec.CorrelationID, Details: &catalogv1.CancelProductVariantWorkflowRequest_Details{Step: rec.CurrencyCode}})
	return err
}

// carryProductVariantIDRiskAssessmentApproval writes records to acme.fraud.v1.RiskAssessmentApprovalService.
type carryProductVariantIDRiskAssessmentApproval struct {
	client fraudv1.RiskAssessmentApprovalServiceClient
}

func (s carryProductVariantIDRiskAssessmentApproval) Write(ctx context.Context, rec carryProductVariantIDRecord) error {
	_, err := s.client.SubmitRiskAssessment(ctx, &fraudv1.SubmitRiskAssessmentRequest{RiskAssessmentId: rec.CurrencyCode})
	return err
}

// actOnCarryProductVariantID runs the action registered for kind.
func actOnCarryProductVariantID(ctx context.Context, kind string, rec carryProductVariantIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"audience": func(ctx context.Context) error {
			return carryProductVariantIDAudience{client: audiencesv1.NewAudienceServiceClient(conn)}.Write(ctx, rec)
		},
		"tracking-event-lifecycle": func(ctx context.Context) error {
			return carryProductVariantIDTrackingEventLifecycle{client: shippingv1.NewTrackingEventLifecycleServiceClient(conn)}.Write(ctx, rec)
		},
		"product-variant-workflow": func(ctx context.Context) error {
			return carryProductVariantIDProductVariantWorkflow{client: catalogv1.NewProductVariantWorkflowServiceClient(conn)}.Write(ctx, rec)
		},
		"risk-assessment-approval": func(ctx context.Context) error {
			return carryProductVariantIDRiskAssessmentApproval{client: fraudv1.NewRiskAssessmentApprovalServiceClient(conn)}.Write(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
