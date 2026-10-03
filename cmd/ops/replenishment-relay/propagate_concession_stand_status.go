package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	concessionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/concessions/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateConcessionStandStatus reads acme.concessions.v1.ConcessionStandCalculationService/CalculateConcessionStand and hands what it keeps to the sink of its kind.
func propagateConcessionStandStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := concessionsv1.NewConcessionStandCalculationServiceClient(conn)
	found, err := upstream.CalculateConcessionStand(ctx, &concessionsv1.CalculateConcessionStandRequest{Reason: "live-propagate-concession-stand-status"})
	if err != nil {
		return fmt.Errorf("acme.concessions.v1.ConcessionStandCalculationService/CalculateConcessionStand: %w", err)
	}
	entry := propagateConcessionStandStatusRecord{
		Status:       found.GetResult().GetStatus(),
		Message:      found.GetResult().GetMessage(),
		CurrencyCode: found.GetBreakdown().GetCurrencyCode(),
	}
	sinks := map[string]propagateConcessionStandStatusDestination{
		"brand-approval": propagateConcessionStandStatusBrandApproval{client: catalogv1.NewBrandApprovalServiceClient(conn)},
		"payment":        propagateConcessionStandStatusPayment{client: paymentsv1.NewPaymentServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "brand-approval" {
			continue
		}
		if err := sink.Apply(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// propagateConcessionStandStatusDestination is where propagateConcessionStandStatus hands each record.
type propagateConcessionStandStatusDestination interface {
	Apply(ctx context.Context, rec propagateConcessionStandStatusRecord) error
}

// propagateConcessionStandStatusRecord is what propagateConcessionStandStatus keeps of each CalculateConcessionStand response.
type propagateConcessionStandStatusRecord struct {
	Status       string
	Message      string
	CurrencyCode string
}

// propagateConcessionStandStatusBrandApproval hands records to acme.catalog.v1.BrandApprovalService.
type propagateConcessionStandStatusBrandApproval struct {
	client catalogv1.BrandApprovalServiceClient
}

func (s propagateConcessionStandStatusBrandApproval) Apply(ctx context.Context, rec propagateConcessionStandStatusRecord) error {
	_, err := s.client.DelegateBrandApproval(ctx, &catalogv1.DelegateBrandApprovalRequest{Details: &catalogv1.DelegateBrandApprovalRequest_Details{Comment: rec.CurrencyCode}})
	return err
}

// propagateConcessionStandStatusPayment writes records to acme.payments.v1.PaymentService.
type propagateConcessionStandStatusPayment struct {
	client paymentsv1.PaymentServiceClient
}

func (s propagateConcessionStandStatusPayment) Apply(ctx context.Context, rec propagateConcessionStandStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.UpdatePayment, &paymentsv1.UpdatePaymentRequest{Payment: &paymentsv1.Payment{Number: rec.Status, Notes: rec.CurrencyCode}})
	return err
}
