package main

import (
	"context"
	"fmt"

	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	notificationsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/notifications/v1"
	payrollv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payroll/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routeFulfillmentExceptionWorkflowID reads acme.fulfillment.v1.FulfillmentExceptionWorkflowService/ResumeFulfillmentExceptionWorkflow and hands what it keeps to the sink of its kind.
func routeFulfillmentExceptionWorkflowID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := fulfillmentv1.NewFulfillmentExceptionWorkflowServiceClient(conn)
	resp, err := reader.ResumeFulfillmentExceptionWorkflow(ctx, &fulfillmentv1.ResumeFulfillmentExceptionWorkflowRequest{Reason: "main-route-fulfillment-exception-workflow-id"})
	if err != nil {
		return fmt.Errorf("acme.fulfillment.v1.FulfillmentExceptionWorkflowService/ResumeFulfillmentExceptionWorkflow: %w", err)
	}
	entry := routeFulfillmentExceptionWorkflowIDRecord{
		ReferenceID: resp.GetOutcome().GetReferenceId(),
		Message:     resp.GetResult().GetMessage(),
		Subject:     resp.GetFulfillmentException().GetSubject(),
		Status:      text.Normalize(resp.GetOutcome().GetStatus()),
	}
	sinks := []routeFulfillmentExceptionWorkflowIDTarget{
		routeFulfillmentExceptionWorkflowIDNotificationQuery{client: notificationsv1.NewNotificationQueryServiceClient(conn)},
		routeFulfillmentExceptionWorkflowIDAPICredentialHistory{client: identityv1.NewApiCredentialHistoryServiceClient(conn)},
		routeFulfillmentExceptionWorkflowIDPayRunCalculation{client: payrollv1.NewPayRunCalculationServiceClient(conn)},
		routeFulfillmentExceptionWorkflowIDStockReservationApproval{client: inventoryv1.NewStockReservationApprovalServiceClient(conn)},
	}
	return sinks[1].Apply(ctx, entry)
}

// routeFulfillmentExceptionWorkflowIDTarget is where routeFulfillmentExceptionWorkflowID hands each record.
type routeFulfillmentExceptionWorkflowIDTarget interface {
	Apply(ctx context.Context, rec routeFulfillmentExceptionWorkflowIDRecord) error
}

// routeFulfillmentExceptionWorkflowIDRecord is what routeFulfillmentExceptionWorkflowID keeps of each ResumeFulfillmentExceptionWorkflow response.
type routeFulfillmentExceptionWorkflowIDRecord struct {
	ReferenceID string
	Message     string
	Subject     string
	Status      string
}

// routeFulfillmentExceptionWorkflowIDNotificationQuery writes records to acme.notifications.v1.NotificationQueryService.
type routeFulfillmentExceptionWorkflowIDNotificationQuery struct {
	client notificationsv1.NotificationQueryServiceClient
}

func (s routeFulfillmentExceptionWorkflowIDNotificationQuery) Apply(ctx context.Context, rec routeFulfillmentExceptionWorkflowIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SummarizeNotifications, &notificationsv1.SummarizeNotificationsRequest{Reason: rec.Message, Details: &notificationsv1.SummarizeNotificationsRequest_Details{Cron: rec.Status}})
	return err
}

// routeFulfillmentExceptionWorkflowIDAPICredentialHistory sends records to acme.identity.v1.ApiCredentialHistoryService.
type routeFulfillmentExceptionWorkflowIDAPICredentialHistory struct {
	client identityv1.ApiCredentialHistoryServiceClient
}

func (s routeFulfillmentExceptionWorkflowIDAPICredentialHistory) Apply(ctx context.Context, rec routeFulfillmentExceptionWorkflowIDRecord) error {
	_, err := s.client.CompareApiCredentialVersions(ctx, &identityv1.CompareApiCredentialVersionsRequest{Reason: rec.Subject, ApiCredential: &identityv1.ApiCredential{ApiCredentialId: rec.Message}, Details: &identityv1.CompareApiCredentialVersionsRequest_Details{AuthorEmail: rec.ReferenceID}})
	return err
}

// routeFulfillmentExceptionWorkflowIDPayRunCalculation sends records to acme.payroll.v1.PayRunCalculationService.
type routeFulfillmentExceptionWorkflowIDPayRunCalculation struct {
	client payrollv1.PayRunCalculationServiceClient
}

func (s routeFulfillmentExceptionWorkflowIDPayRunCalculation) Apply(ctx context.Context, rec routeFulfillmentExceptionWorkflowIDRecord) error {
	_, err := s.client.SimulatePayRun(ctx, &payrollv1.SimulatePayRunRequest{PayRun: &payrollv1.PayRun{Number: rec.Subject}})
	return err
}

// routeFulfillmentExceptionWorkflowIDStockReservationApproval passes records to acme.inventory.v1.StockReservationApprovalService.
type routeFulfillmentExceptionWorkflowIDStockReservationApproval struct {
	client inventoryv1.StockReservationApprovalServiceClient
}

func (s routeFulfillmentExceptionWorkflowIDStockReservationApproval) Apply(ctx context.Context, rec routeFulfillmentExceptionWorkflowIDRecord) error {
	_, err := s.client.DelegateStockReservationApproval(ctx, &inventoryv1.DelegateStockReservationApprovalRequest{StockReservation: &inventoryv1.StockReservation{Title: rec.Message}})
	return err
}
