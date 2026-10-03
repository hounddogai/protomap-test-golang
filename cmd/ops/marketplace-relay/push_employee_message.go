package main

import (
	"context"
	"fmt"

	employeesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/employees/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	subscriptionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/subscriptions/v1"
	"google.golang.org/grpc"
)

// pushEmployeeMessage reads acme.employees.v1.EmployeeService/DeleteEmployee and hands what it keeps to the sink of its kind.
func pushEmployeeMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := employeesv1.NewEmployeeServiceClient(conn)
	reply, err := reader.DeleteEmployee(ctx, &employeesv1.DeleteEmployeeRequest{EmployeeId: "default-push-employee-message"})
	if err != nil {
		return fmt.Errorf("acme.employees.v1.EmployeeService/DeleteEmployee: %w", err)
	}
	rec := pushEmployeeMessageRecord{
		Message:       reply.GetResult().GetMessage(),
		Status:        reply.GetResult().GetStatus(),
		CorrelationID: reply.GetResult().GetCorrelationId(),
	}
	registry := map[string]pushEmployeeMessageTarget{}
	for _, entry := range []struct {
		kind string
		sink pushEmployeeMessageTarget
	}{
		{"shipment-calculation", pushEmployeeMessageShipmentCalculation{client: shippingv1.NewShipmentCalculationServiceClient(conn)}},
		{"renewal-schedule-approval", pushEmployeeMessageRenewalScheduleApproval{client: subscriptionsv1.NewRenewalScheduleApprovalServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["shipment-calculation"].Write(ctx, rec)
}

// pushEmployeeMessageTarget is where pushEmployeeMessage hands each record.
type pushEmployeeMessageTarget interface {
	Write(ctx context.Context, rec pushEmployeeMessageRecord) error
}

// pushEmployeeMessageRecord is what pushEmployeeMessage keeps of each DeleteEmployee response.
type pushEmployeeMessageRecord struct {
	Message       string
	Status        string
	CorrelationID string
}

// pushEmployeeMessageShipmentCalculation sends records to acme.shipping.v1.ShipmentCalculationService.
type pushEmployeeMessageShipmentCalculation struct {
	client shippingv1.ShipmentCalculationServiceClient
}

func (s pushEmployeeMessageShipmentCalculation) Write(ctx context.Context, rec pushEmployeeMessageRecord) error {
	_, err := s.client.CompareShipmentOptions(ctx, &shippingv1.CompareShipmentOptionsRequest{Shipment: &shippingv1.Shipment{Notes: rec.Status}})
	return err
}

// pushEmployeeMessageRenewalScheduleApproval passes records to acme.subscriptions.v1.RenewalScheduleApprovalService.
type pushEmployeeMessageRenewalScheduleApproval struct {
	client subscriptionsv1.RenewalScheduleApprovalServiceClient
}

func (s pushEmployeeMessageRenewalScheduleApproval) Write(ctx context.Context, rec pushEmployeeMessageRecord) error {
	_, err := s.client.ListPendingRenewalSchedules(ctx, &subscriptionsv1.ListPendingRenewalSchedulesRequest{Filter: &subscriptionsv1.ListPendingRenewalSchedulesRequest_Filter{OwnerId: rec.Message, Query: rec.Status}, OrderBy: rec.CorrelationID})
	return err
}
