package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	onboardingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/onboarding/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyPaymentInstrumentStatus reads acme.payments.v1.PaymentInstrumentApprovalService/ApprovePaymentInstrument and hands what it keeps to the sink of its kind.
func copyPaymentInstrumentStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := paymentsv1.NewPaymentInstrumentApprovalServiceClient(conn)
	found, err := reader.ApprovePaymentInstrument(ctx, &paymentsv1.ApprovePaymentInstrumentRequest{PaymentInstrumentId: "nightly-copy-payment-instrument-status"})
	if err != nil {
		return fmt.Errorf("acme.payments.v1.PaymentInstrumentApprovalService/ApprovePaymentInstrument: %w", err)
	}
	entry := copyPaymentInstrumentStatusRecord{
		Status:              found.GetResult().GetStatus(),
		ReferenceID:         found.GetOutcome().GetReferenceId(),
		PaymentInstrumentID: found.GetPaymentInstrument().GetPaymentInstrumentId(),
		CorrelationID:       found.GetResult().GetCorrelationId(),
	}
	registry := map[string]copyPaymentInstrumentStatusSink{}
	for _, entry := range []struct {
		kind string
		sink copyPaymentInstrumentStatusSink
	}{
		{"onboarding-plan-query", copyPaymentInstrumentStatusOnboardingPlanQuery{client: onboardingv1.NewOnboardingPlanQueryServiceClient(conn)}},
		{"attribute-sync", copyPaymentInstrumentStatusAttributeSync{client: catalogv1.NewAttributeSyncServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["attribute-sync"].Apply(ctx, entry)
}

// copyPaymentInstrumentStatusSink is where copyPaymentInstrumentStatus hands each record.
type copyPaymentInstrumentStatusSink interface {
	Apply(ctx context.Context, rec copyPaymentInstrumentStatusRecord) error
}

// copyPaymentInstrumentStatusRecord is what copyPaymentInstrumentStatus keeps of each ApprovePaymentInstrument response.
type copyPaymentInstrumentStatusRecord struct {
	Status              string
	ReferenceID         string
	PaymentInstrumentID string
	CorrelationID       string
}

// copyPaymentInstrumentStatusOnboardingPlanQuery hands records to acme.onboarding.v1.OnboardingPlanQueryService.
type copyPaymentInstrumentStatusOnboardingPlanQuery struct {
	client onboardingv1.OnboardingPlanQueryServiceClient
}

func (s copyPaymentInstrumentStatusOnboardingPlanQuery) Apply(ctx context.Context, rec copyPaymentInstrumentStatusRecord) error {
	_, err := s.client.FindOnboardingPlans(ctx, &onboardingv1.FindOnboardingPlansRequest{Filter: &onboardingv1.FindOnboardingPlansRequest_Filter{Region: rec.ReferenceID}})
	return err
}

// copyPaymentInstrumentStatusAttributeSync hands records to acme.catalog.v1.AttributeSyncService.
type copyPaymentInstrumentStatusAttributeSync struct {
	client catalogv1.AttributeSyncServiceClient
}

func (s copyPaymentInstrumentStatusAttributeSync) Apply(ctx context.Context, rec copyPaymentInstrumentStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.PullAttributes, &catalogv1.PullAttributesRequest{AttributeId: rec.ReferenceID})
	return err
}
