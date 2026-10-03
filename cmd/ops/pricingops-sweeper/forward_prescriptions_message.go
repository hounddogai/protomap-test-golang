package main

import (
	"context"
	"fmt"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	employeesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/employees/v1"
	fanportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fanportal/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	prescriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/prescriptions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardPrescriptionsMessage reads acme.prescriptions.v1.PrescriptionQueryService/FindPrescriptions and hands what it keeps to the sink of its kind.
func forwardPrescriptionsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := prescriptionsv1.NewPrescriptionQueryServiceClient(conn)
	got, err := source.FindPrescriptions(ctx, &prescriptionsv1.FindPrescriptionsRequest{OrderBy: "primary-forward-prescriptions-message"})
	if err != nil {
		return fmt.Errorf("acme.prescriptions.v1.PrescriptionQueryService/FindPrescriptions: %w", err)
	}
	row := forwardPrescriptionsMessageRecord{
		Message:       text.Normalize(got.GetResult().GetMessage()),
		Status:        got.GetResult().GetStatus(),
		NextPageToken: text.Normalize(got.GetPageInfo().GetNextPageToken()),
	}
	for _, sink := range []forwardPrescriptionsMessageWriter{
		forwardPrescriptionsMessageFanSession{client: fanportalv1.NewFanSessionServiceClient(conn)},
		forwardPrescriptionsMessagePaymentIntentWorkflow{client: checkoutv1.NewPaymentIntentWorkflowServiceClient(conn)},
		forwardPrescriptionsMessageEmployee{client: employeesv1.NewEmployeeServiceClient(conn)},
		forwardPrescriptionsMessageReplenishmentPlanCalculation{client: inventoryv1.NewReplenishmentPlanCalculationServiceClient(conn)},
	} {
		if err := sink.Send(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// forwardPrescriptionsMessageWriter is where forwardPrescriptionsMessage hands each record.
type forwardPrescriptionsMessageWriter interface {
	Send(ctx context.Context, rec forwardPrescriptionsMessageRecord) error
}

// forwardPrescriptionsMessageRecord is what forwardPrescriptionsMessage keeps of each FindPrescriptions response.
type forwardPrescriptionsMessageRecord struct {
	Message       string
	Status        string
	NextPageToken string
}

// forwardPrescriptionsMessageFanSession passes records to acme.fanportal.v1.FanSessionService.
type forwardPrescriptionsMessageFanSession struct {
	client fanportalv1.FanSessionServiceClient
}

func (s forwardPrescriptionsMessageFanSession) Send(ctx context.Context, rec forwardPrescriptionsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetFanSession, &fanportalv1.GetFanSessionRequest{FanSessionId: rec.Status})
	return err
}

// forwardPrescriptionsMessagePaymentIntentWorkflow writes records to acme.checkout.v1.PaymentIntentWorkflowService.
type forwardPrescriptionsMessagePaymentIntentWorkflow struct {
	client checkoutv1.PaymentIntentWorkflowServiceClient
}

func (s forwardPrescriptionsMessagePaymentIntentWorkflow) Send(ctx context.Context, rec forwardPrescriptionsMessageRecord) error {
	_, err := s.client.InspectPaymentIntentWorkflow(ctx, &checkoutv1.InspectPaymentIntentWorkflowRequest{PaymentIntentId: rec.Status})
	return err
}

// forwardPrescriptionsMessageEmployee sends records to acme.employees.v1.EmployeeService.
type forwardPrescriptionsMessageEmployee struct {
	client employeesv1.EmployeeServiceClient
}

func (s forwardPrescriptionsMessageEmployee) Send(ctx context.Context, rec forwardPrescriptionsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.UpdateEmployee, &employeesv1.UpdateEmployeeRequest{Employee: &employeesv1.Employee{EmployeeId: rec.NextPageToken}})
	return err
}

// forwardPrescriptionsMessageReplenishmentPlanCalculation hands records to acme.inventory.v1.ReplenishmentPlanCalculationService.
type forwardPrescriptionsMessageReplenishmentPlanCalculation struct {
	client inventoryv1.ReplenishmentPlanCalculationServiceClient
}

func (s forwardPrescriptionsMessageReplenishmentPlanCalculation) Send(ctx context.Context, rec forwardPrescriptionsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ExplainReplenishmentPlanCalculation, &inventoryv1.ExplainReplenishmentPlanCalculationRequest{ReplenishmentPlan: &inventoryv1.ReplenishmentPlan{ReplenishmentPlanId: rec.Status, Notes: rec.NextPageToken}})
	return err
}
