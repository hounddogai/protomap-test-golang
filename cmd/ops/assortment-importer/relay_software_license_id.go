package main

import (
	"context"
	"fmt"

	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	licensingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/licensing/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relaySoftwareLicenseID reads acme.licensing.v1.SoftwareLicenseQueryService/LookupSoftwareLicense and hands what it keeps to the sink of its kind.
func relaySoftwareLicenseID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := licensingv1.NewSoftwareLicenseQueryServiceClient(conn)
	got, err := origin.LookupSoftwareLicense(ctx, &licensingv1.LookupSoftwareLicenseRequest{SoftwareLicenseId: "main-relay-software-license-id"})
	if err != nil {
		return fmt.Errorf("acme.licensing.v1.SoftwareLicenseQueryService/LookupSoftwareLicense: %w", err)
	}
	rec := relaySoftwareLicenseIDRecord{
		SoftwareLicenseID: got.GetSoftwareLicense().GetSoftwareLicenseId(),
		CorrelationID:     got.GetResult().GetCorrelationId(),
		CurrencyCode:      got.GetSoftwareLicense().GetCurrencyCode(),
	}
	registry := map[string]relaySoftwareLicenseIDWriter{}
	for _, entry := range []struct {
		kind string
		sink relaySoftwareLicenseIDWriter
	}{
		{"fulfillment-exception-validation", relaySoftwareLicenseIDFulfillmentExceptionValidation{client: fulfillmentv1.NewFulfillmentExceptionValidationServiceClient(conn)}},
		{"storefront-session-workflow", relaySoftwareLicenseIDStorefrontSessionWorkflow{client: storefrontv1.NewStorefrontSessionWorkflowServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["fulfillment-exception-validation"].Forward(ctx, rec)
}

// relaySoftwareLicenseIDWriter is where relaySoftwareLicenseID hands each record.
type relaySoftwareLicenseIDWriter interface {
	Forward(ctx context.Context, rec relaySoftwareLicenseIDRecord) error
}

// relaySoftwareLicenseIDRecord is what relaySoftwareLicenseID keeps of each LookupSoftwareLicense response.
type relaySoftwareLicenseIDRecord struct {
	SoftwareLicenseID string
	CorrelationID     string
	CurrencyCode      string
}

// relaySoftwareLicenseIDFulfillmentExceptionValidation passes records to acme.fulfillment.v1.FulfillmentExceptionValidationService.
type relaySoftwareLicenseIDFulfillmentExceptionValidation struct {
	client fulfillmentv1.FulfillmentExceptionValidationServiceClient
}

func (s relaySoftwareLicenseIDFulfillmentExceptionValidation) Forward(ctx context.Context, rec relaySoftwareLicenseIDRecord) error {
	_, err := s.client.ScoreFulfillmentException(ctx, &fulfillmentv1.ScoreFulfillmentExceptionRequest{Details: &fulfillmentv1.ScoreFulfillmentExceptionRequest_Details{CurrencyCode: rec.CurrencyCode}, FulfillmentException: &fulfillmentv1.FulfillmentException{Subject: rec.CorrelationID}, FulfillmentExceptionId: rec.SoftwareLicenseID})
	return err
}

// relaySoftwareLicenseIDStorefrontSessionWorkflow hands records to acme.storefront.v1.StorefrontSessionWorkflowService.
type relaySoftwareLicenseIDStorefrontSessionWorkflow struct {
	client storefrontv1.StorefrontSessionWorkflowServiceClient
}

func (s relaySoftwareLicenseIDStorefrontSessionWorkflow) Forward(ctx context.Context, rec relaySoftwareLicenseIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CancelStorefrontSessionWorkflow, &storefrontv1.CancelStorefrontSessionWorkflowRequest{StorefrontSessionId: rec.CurrencyCode, Details: &storefrontv1.CancelStorefrontSessionWorkflowRequest_Details{Step: rec.SoftwareLicenseID, InitiatedBy: rec.CorrelationID}})
	return err
}
