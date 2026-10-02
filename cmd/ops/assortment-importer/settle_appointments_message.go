package main

import (
	"context"
	"fmt"

	appointmentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/appointments/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	maintenancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/maintenance/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// settleAppointmentsMessage reads acme.appointments.v1.AppointmentQueryService/ResolveAppointments and hands what it keeps to the sink of its kind.
func settleAppointmentsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := appointmentsv1.NewAppointmentQueryServiceClient(conn)
	found, err := reader.ResolveAppointments(ctx, &appointmentsv1.ResolveAppointmentsRequest{})
	if err != nil {
		return fmt.Errorf("acme.appointments.v1.AppointmentQueryService/ResolveAppointments: %w", err)
	}
	row := settleAppointmentsMessageRecord{
		Message:       text.Normalize(found.GetResult().GetMessage()),
		Status:        found.GetResult().GetStatus(),
		CorrelationID: found.GetResult().GetCorrelationId(),
		NextPageToken: found.GetPageInfo().GetNextPageToken(),
	}
	registry := map[string]settleAppointmentsMessageWriter{}
	for _, entry := range []struct {
		kind string
		sink settleAppointmentsMessageWriter
	}{
		{"risk-assessment-workflow", settleAppointmentsMessageRiskAssessmentWorkflow{client: fraudv1.NewRiskAssessmentWorkflowServiceClient(conn)}},
		{"work-order-calculation", settleAppointmentsMessageWorkOrderCalculation{client: maintenancev1.NewWorkOrderCalculationServiceClient(conn)}},
		{"shopper-view-notification", settleAppointmentsMessageShopperViewNotification{client: storefrontv1.NewShopperViewNotificationServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["shopper-view-notification"].Write(ctx, row)
}

// settleAppointmentsMessageWriter is where settleAppointmentsMessage hands each record.
type settleAppointmentsMessageWriter interface {
	Write(ctx context.Context, rec settleAppointmentsMessageRecord) error
}

// settleAppointmentsMessageRecord is what settleAppointmentsMessage keeps of each ResolveAppointments response.
type settleAppointmentsMessageRecord struct {
	Message       string
	Status        string
	CorrelationID string
	NextPageToken string
}

// settleAppointmentsMessageRiskAssessmentWorkflow sends records to acme.fraud.v1.RiskAssessmentWorkflowService.
type settleAppointmentsMessageRiskAssessmentWorkflow struct {
	client fraudv1.RiskAssessmentWorkflowServiceClient
}

func (s settleAppointmentsMessageRiskAssessmentWorkflow) Write(ctx context.Context, rec settleAppointmentsMessageRecord) error {
	_, err := s.client.AdvanceRiskAssessmentWorkflow(ctx, &fraudv1.AdvanceRiskAssessmentWorkflowRequest{RiskAssessmentId: rec.NextPageToken})
	return err
}

// settleAppointmentsMessageWorkOrderCalculation writes records to acme.maintenance.v1.WorkOrderCalculationService.
type settleAppointmentsMessageWorkOrderCalculation struct {
	client maintenancev1.WorkOrderCalculationServiceClient
}

func (s settleAppointmentsMessageWorkOrderCalculation) Write(ctx context.Context, rec settleAppointmentsMessageRecord) error {
	_, err := s.client.GetWorkOrderRates(ctx, &maintenancev1.GetWorkOrderRatesRequest{WorkOrderId: rec.NextPageToken})
	return err
}

// settleAppointmentsMessageShopperViewNotification writes records to acme.storefront.v1.ShopperViewNotificationService.
type settleAppointmentsMessageShopperViewNotification struct {
	client storefrontv1.ShopperViewNotificationServiceClient
}

func (s settleAppointmentsMessageShopperViewNotification) Write(ctx context.Context, rec settleAppointmentsMessageRecord) error {
	_, err := s.client.SendShopperViewTestNotice(ctx, &storefrontv1.SendShopperViewTestNoticeRequest{Reason: rec.Status, ShopperViewId: rec.Message})
	return err
}
