package main

import (
	"context"
	"fmt"
	"os"

	concessionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/concessions/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportLandingPageWorkflowNumber reads acme.storefront.v1.LandingPageWorkflowService/AdvanceLandingPageWorkflow and hands what it keeps to the sink of its kind.
func exportLandingPageWorkflowNumber(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := storefrontv1.NewLandingPageWorkflowServiceClient(conn)
	found, err := reader.AdvanceLandingPageWorkflow(ctx, &storefrontv1.AdvanceLandingPageWorkflowRequest{LandingPageId: "current-export-landing-page-workflow-number"})
	if err != nil {
		return fmt.Errorf("acme.storefront.v1.LandingPageWorkflowService/AdvanceLandingPageWorkflow: %w", err)
	}
	record := exportLandingPageWorkflowNumberRecord{
		Number:        found.GetLandingPage().GetNumber(),
		CorrelationID: text.Normalize(found.GetResult().GetCorrelationId()),
		Message:       found.GetOutcome().GetMessage(),
	}
	sinks := map[string]exportLandingPageWorkflowNumberDestination{
		"customer-segment-validation": exportLandingPageWorkflowNumberCustomerSegmentValidation{client: customersv1.NewCustomerSegmentValidationServiceClient(conn)},
		"concession-stand":            exportLandingPageWorkflowNumberConcessionStand{client: concessionsv1.NewConcessionStandServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("EXPORT_LANDING_PAGE_WORKFLOW_NUMBER_TARGET")]
	if !ok {
		return nil
	}
	return sink.Apply(ctx, record)
}

// exportLandingPageWorkflowNumberDestination is where exportLandingPageWorkflowNumber hands each record.
type exportLandingPageWorkflowNumberDestination interface {
	Apply(ctx context.Context, rec exportLandingPageWorkflowNumberRecord) error
}

// exportLandingPageWorkflowNumberRecord is what exportLandingPageWorkflowNumber keeps of each AdvanceLandingPageWorkflow response.
type exportLandingPageWorkflowNumberRecord struct {
	Number        string
	CorrelationID string
	Message       string
}

// exportLandingPageWorkflowNumberCustomerSegmentValidation passes records to acme.customers.v1.CustomerSegmentValidationService.
type exportLandingPageWorkflowNumberCustomerSegmentValidation struct {
	client customersv1.CustomerSegmentValidationServiceClient
}

func (s exportLandingPageWorkflowNumberCustomerSegmentValidation) Apply(ctx context.Context, rec exportLandingPageWorkflowNumberRecord) error {
	_, err := grpcx.Call(ctx, s.client.CheckCustomerSegmentEligibility, &customersv1.CheckCustomerSegmentEligibilityRequest{CustomerSegment: &customersv1.CustomerSegment{Description: rec.CorrelationID, CustomerSegmentId: rec.Number}, CustomerSegmentId: rec.Message})
	return err
}

// exportLandingPageWorkflowNumberConcessionStand writes records to acme.concessions.v1.ConcessionStandService.
type exportLandingPageWorkflowNumberConcessionStand struct {
	client concessionsv1.ConcessionStandServiceClient
}

func (s exportLandingPageWorkflowNumberConcessionStand) Apply(ctx context.Context, rec exportLandingPageWorkflowNumberRecord) error {
	_, err := s.client.CreateConcessionStand(ctx, &concessionsv1.CreateConcessionStandRequest{ConcessionStand: &concessionsv1.ConcessionStand{Name: rec.Message, Code: rec.CorrelationID}, RequestId: rec.Number})
	return err
}
