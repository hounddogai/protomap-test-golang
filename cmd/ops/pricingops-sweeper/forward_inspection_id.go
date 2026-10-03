package main

import (
	"context"
	"fmt"

	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"google.golang.org/grpc"
)

// forwardInspectionID reads acme.returns.v1.InspectionApprovalService/SubmitInspection and hands what it keeps to the sink of its kind.
func forwardInspectionID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := returnsv1.NewInspectionApprovalServiceClient(conn)
	found, err := origin.SubmitInspection(ctx, &returnsv1.SubmitInspectionRequest{InspectionId: "primary-forward-inspection-id"})
	if err != nil {
		return fmt.Errorf("acme.returns.v1.InspectionApprovalService/SubmitInspection: %w", err)
	}
	rec := forwardInspectionIDRecord{
		ReferenceID: found.GetOutcome().GetReferenceId(),
		Subject:     found.GetInspection().GetSubject(),
		Message:     found.GetResult().GetMessage(),
	}
	return actOnForwardInspectionID(ctx, "fulfillment-exception-approval", rec, conn)
}

// forwardInspectionIDDestination is where forwardInspectionID hands each record.
type forwardInspectionIDDestination interface {
	Forward(ctx context.Context, rec forwardInspectionIDRecord) error
}

// forwardInspectionIDRecord is what forwardInspectionID keeps of each SubmitInspection response.
type forwardInspectionIDRecord struct {
	ReferenceID string
	Subject     string
	Message     string
}

// forwardInspectionIDFulfillmentExceptionApproval passes records to acme.fulfillment.v1.FulfillmentExceptionApprovalService.
type forwardInspectionIDFulfillmentExceptionApproval struct {
	client fulfillmentv1.FulfillmentExceptionApprovalServiceClient
}

func (s forwardInspectionIDFulfillmentExceptionApproval) Forward(ctx context.Context, rec forwardInspectionIDRecord) error {
	_, err := s.client.RejectFulfillmentException(ctx, &fulfillmentv1.RejectFulfillmentExceptionRequest{FulfillmentExceptionId: rec.ReferenceID, Details: &fulfillmentv1.RejectFulfillmentExceptionRequest_Details{ApproverEmail: rec.Message}})
	return err
}

// forwardInspectionIDInspectionWorkflow sends records to acme.returns.v1.InspectionWorkflowService.
type forwardInspectionIDInspectionWorkflow struct {
	client returnsv1.InspectionWorkflowServiceClient
}

func (s forwardInspectionIDInspectionWorkflow) Forward(ctx context.Context, rec forwardInspectionIDRecord) error {
	_, err := s.client.AdvanceInspectionWorkflow(ctx, &returnsv1.AdvanceInspectionWorkflowRequest{Inspection: &returnsv1.Inspection{Subject: rec.Subject}})
	return err
}

// actOnForwardInspectionID runs the action registered for kind.
func actOnForwardInspectionID(ctx context.Context, kind string, rec forwardInspectionIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"fulfillment-exception-approval": func(ctx context.Context) error {
			return forwardInspectionIDFulfillmentExceptionApproval{client: fulfillmentv1.NewFulfillmentExceptionApprovalServiceClient(conn)}.Forward(ctx, rec)
		},
		"inspection-workflow": func(ctx context.Context) error {
			return forwardInspectionIDInspectionWorkflow{client: returnsv1.NewInspectionWorkflowServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
