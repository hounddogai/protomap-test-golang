package main

import (
	"context"
	"fmt"
	"log/slog"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	featurestorev1 "github.com/hounddogai/protomap-test-golang/gen/acme/featurestore/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyCustomerStatus reads acme.customers.v1.CustomerCalculationService/CalculateCustomer and hands what it keeps to the sink of its kind.
func copyCustomerStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := customersv1.NewCustomerCalculationServiceClient(conn)
	resp, err := reader.CalculateCustomer(ctx, &customersv1.CalculateCustomerRequest{CustomerId: "live-copy-customer-status"})
	if err != nil {
		return fmt.Errorf("acme.customers.v1.CustomerCalculationService/CalculateCustomer: %w", err)
	}
	entry := copyCustomerStatusRecord{
		Status:       resp.GetResult().GetStatus(),
		CurrencyCode: resp.GetBreakdown().GetCurrencyCode(),
		CustomerID:   resp.GetCustomer().GetCustomerId(),
	}
	return dispatchCopyCustomerStatus(ctx, "feature-view-calculation", entry, conn)
}

// copyCustomerStatusSink is where copyCustomerStatus hands each record.
type copyCustomerStatusSink interface {
	Write(ctx context.Context, rec copyCustomerStatusRecord) error
}

// copyCustomerStatusRecord is what copyCustomerStatus keeps of each CalculateCustomer response.
type copyCustomerStatusRecord struct {
	Status       string
	CurrencyCode string
	CustomerID   string
}

// copyCustomerStatusPaymentWorkflow hands records to acme.payments.v1.PaymentWorkflowService.
type copyCustomerStatusPaymentWorkflow struct {
	client paymentsv1.PaymentWorkflowServiceClient
}

func (s copyCustomerStatusPaymentWorkflow) Write(ctx context.Context, rec copyCustomerStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.SignalPaymentWorkflow, &paymentsv1.SignalPaymentWorkflowRequest{Details: &paymentsv1.SignalPaymentWorkflowRequest_Details{InitiatedBy: rec.CustomerID}, Payment: &paymentsv1.Payment{PaymentId: rec.CurrencyCode}})
	return err
}

// copyCustomerStatusFeatureViewCalculation hands records to acme.featurestore.v1.FeatureViewCalculationService.
type copyCustomerStatusFeatureViewCalculation struct {
	client featurestorev1.FeatureViewCalculationServiceClient
}

func (s copyCustomerStatusFeatureViewCalculation) Write(ctx context.Context, rec copyCustomerStatusRecord) error {
	_, err := s.client.SimulateFeatureView(ctx, &featurestorev1.SimulateFeatureViewRequest{FeatureView: &featurestorev1.FeatureView{Code: rec.CustomerID}, FeatureViewId: rec.CurrencyCode, Reason: rec.Status})
	return err
}

// copyCustomerStatusLogOnly only logs, for kinds no service takes yet.
type copyCustomerStatusLogOnly struct{}

func (copyCustomerStatusLogOnly) Write(ctx context.Context, rec copyCustomerStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// dispatchCopyCustomerStatus picks the writer of a kind and runs it.
func dispatchCopyCustomerStatus(ctx context.Context, kind string, rec copyCustomerStatusRecord, conn grpc.ClientConnInterface) error {
	write := copyCustomerStatusLogOnly{}.Write
	switch kind {
	case "payment-workflow":
		write = copyCustomerStatusPaymentWorkflow{client: paymentsv1.NewPaymentWorkflowServiceClient(conn)}.Write
	case "feature-view-calculation":
		write = copyCustomerStatusFeatureViewCalculation{client: featurestorev1.NewFeatureViewCalculationServiceClient(conn)}.Write
	}
	return write(ctx, rec)
}
