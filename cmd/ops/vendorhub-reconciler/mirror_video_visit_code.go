package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	telehealthv1 "github.com/hounddogai/protomap-test-golang/gen/acme/telehealth/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorVideoVisitCode reads acme.telehealth.v1.VideoVisitCalculationService/QuoteVideoVisit and hands what it keeps to the sink of its kind.
func mirrorVideoVisitCode(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := telehealthv1.NewVideoVisitCalculationServiceClient(conn)
	found, err := upstream.QuoteVideoVisit(ctx, &telehealthv1.QuoteVideoVisitRequest{Reason: "nightly-mirror-video-visit-code"})
	if err != nil {
		return fmt.Errorf("acme.telehealth.v1.VideoVisitCalculationService/QuoteVideoVisit: %w", err)
	}
	row := mirrorVideoVisitCodeRecord{
		CurrencyCode: found.GetBreakdown().GetCurrencyCode(),
		Title:        found.GetVideoVisit().GetTitle(),
	}
	sinks := []mirrorVideoVisitCodeTarget{
		mirrorVideoVisitCodeFulfillmentWorkflow{client: fulfillmentv1.NewFulfillmentWorkflowServiceClient(conn)},
		mirrorVideoVisitCodeSessionValidation{client: identityv1.NewSessionValidationServiceClient(conn)},
		mirrorVideoVisitCodeBrandLifecycle{client: catalogv1.NewBrandLifecycleServiceClient(conn)},
	}
	return sinks[1].Send(ctx, row)
}

// mirrorVideoVisitCodeTarget is where mirrorVideoVisitCode hands each record.
type mirrorVideoVisitCodeTarget interface {
	Send(ctx context.Context, rec mirrorVideoVisitCodeRecord) error
}

// mirrorVideoVisitCodeRecord is what mirrorVideoVisitCode keeps of each QuoteVideoVisit response.
type mirrorVideoVisitCodeRecord struct {
	CurrencyCode string
	Title        string
}

// mirrorVideoVisitCodeFulfillmentWorkflow hands records to acme.fulfillment.v1.FulfillmentWorkflowService.
type mirrorVideoVisitCodeFulfillmentWorkflow struct {
	client fulfillmentv1.FulfillmentWorkflowServiceClient
}

func (s mirrorVideoVisitCodeFulfillmentWorkflow) Send(ctx context.Context, rec mirrorVideoVisitCodeRecord) error {
	_, err := s.client.AdvanceFulfillmentWorkflow(ctx, &fulfillmentv1.AdvanceFulfillmentWorkflowRequest{FulfillmentId: rec.Title, Details: &fulfillmentv1.AdvanceFulfillmentWorkflowRequest_Details{Step: rec.CurrencyCode}})
	return err
}

// mirrorVideoVisitCodeSessionValidation writes records to acme.identity.v1.SessionValidationService.
type mirrorVideoVisitCodeSessionValidation struct {
	client identityv1.SessionValidationServiceClient
}

func (s mirrorVideoVisitCodeSessionValidation) Send(ctx context.Context, rec mirrorVideoVisitCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainSessionDecision, &identityv1.ExplainSessionDecisionRequest{Session: &identityv1.Session{SessionId: rec.Title}, Reason: rec.CurrencyCode})
	return err
}

// mirrorVideoVisitCodeBrandLifecycle sends records to acme.catalog.v1.BrandLifecycleService.
type mirrorVideoVisitCodeBrandLifecycle struct {
	client catalogv1.BrandLifecycleServiceClient
}

func (s mirrorVideoVisitCodeBrandLifecycle) Send(ctx context.Context, rec mirrorVideoVisitCodeRecord) error {
	_, err := grpcx.Call(ctx, s.client.TerminateBrand, &catalogv1.TerminateBrandRequest{Details: &catalogv1.TerminateBrandRequest_Details{ReasonCode: rec.Title}, BrandId: rec.CurrencyCode})
	return err
}
