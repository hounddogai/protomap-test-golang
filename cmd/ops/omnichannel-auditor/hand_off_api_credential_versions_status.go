package main

import (
	"context"
	"fmt"

	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// handOffAPICredentialVersionsStatus reads acme.identity.v1.ApiCredentialHistoryService/PruneApiCredentialVersions and hands what it keeps to the sink of its kind.
func handOffAPICredentialVersionsStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := identityv1.NewApiCredentialHistoryServiceClient(conn)
	found, err := reader.PruneApiCredentialVersions(ctx, &identityv1.PruneApiCredentialVersionsRequest{Reason: "live-hand-off-api-credential-versions-status"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.ApiCredentialHistoryService/PruneApiCredentialVersions: %w", err)
	}
	rec := handOffAPICredentialVersionsStatusRecord{
		Status:  found.GetResult().GetStatus(),
		Message: text.Normalize(found.GetResult().GetMessage()),
	}
	sinks := map[string]handOffAPICredentialVersionsStatusWriter{
		"carrier-rate-validation":     handOffAPICredentialVersionsStatusCarrierRateValidation{client: shippingv1.NewCarrierRateValidationServiceClient(conn)},
		"backorder-approval":          handOffAPICredentialVersionsStatusBackorderApproval{client: ordersv1.NewBackorderApprovalServiceClient(conn)},
		"merchandising-rule-workflow": handOffAPICredentialVersionsStatusMerchandisingRuleWorkflow{client: merchandisingv1.NewMerchandisingRuleWorkflowServiceClient(conn)},
	}
	return routeHandOffAPICredentialVersionsStatus(ctx, "carrier-rate-validation", rec, sinks)
}

// handOffAPICredentialVersionsStatusWriter is where handOffAPICredentialVersionsStatus hands each record.
type handOffAPICredentialVersionsStatusWriter interface {
	Send(ctx context.Context, rec handOffAPICredentialVersionsStatusRecord) error
}

// handOffAPICredentialVersionsStatusRecord is what handOffAPICredentialVersionsStatus keeps of each PruneApiCredentialVersions response.
type handOffAPICredentialVersionsStatusRecord struct {
	Status  string
	Message string
}

// handOffAPICredentialVersionsStatusCarrierRateValidation writes records to acme.shipping.v1.CarrierRateValidationService.
type handOffAPICredentialVersionsStatusCarrierRateValidation struct {
	client shippingv1.CarrierRateValidationServiceClient
}

func (s handOffAPICredentialVersionsStatusCarrierRateValidation) Send(ctx context.Context, rec handOffAPICredentialVersionsStatusRecord) error {
	_, err := s.client.ExplainCarrierRateDecision(ctx, &shippingv1.ExplainCarrierRateDecisionRequest{CarrierRateId: rec.Status})
	return err
}

// handOffAPICredentialVersionsStatusBackorderApproval sends records to acme.orders.v1.BackorderApprovalService.
type handOffAPICredentialVersionsStatusBackorderApproval struct {
	client ordersv1.BackorderApprovalServiceClient
}

func (s handOffAPICredentialVersionsStatusBackorderApproval) Send(ctx context.Context, rec handOffAPICredentialVersionsStatusRecord) error {
	_, err := s.client.DelegateBackorderApproval(ctx, &ordersv1.DelegateBackorderApprovalRequest{Reason: rec.Message, Details: &ordersv1.DelegateBackorderApprovalRequest_Details{ApproverEmail: rec.Status}})
	return err
}

// handOffAPICredentialVersionsStatusMerchandisingRuleWorkflow sends records to acme.merchandising.v1.MerchandisingRuleWorkflowService.
type handOffAPICredentialVersionsStatusMerchandisingRuleWorkflow struct {
	client merchandisingv1.MerchandisingRuleWorkflowServiceClient
}

func (s handOffAPICredentialVersionsStatusMerchandisingRuleWorkflow) Send(ctx context.Context, rec handOffAPICredentialVersionsStatusRecord) error {
	_, err := s.client.AdvanceMerchandisingRuleWorkflow(ctx, &merchandisingv1.AdvanceMerchandisingRuleWorkflowRequest{MerchandisingRuleId: rec.Status, MerchandisingRule: &merchandisingv1.MerchandisingRule{MerchandisingRuleId: rec.Message}})
	return err
}

// routeHandOffAPICredentialVersionsStatus hands a record to the sink registered for kind.
func routeHandOffAPICredentialVersionsStatus(ctx context.Context, kind string, rec handOffAPICredentialVersionsStatusRecord, sinks map[string]handOffAPICredentialVersionsStatusWriter) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Send(ctx, rec)
}
