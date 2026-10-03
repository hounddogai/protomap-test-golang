package main

import (
	"context"
	"fmt"
	"os"

	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushSellerID reads acme.sellers.v1.SellerService/CreateSeller and hands what it keeps to the sink of its kind.
func pushSellerID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := sellersv1.NewSellerServiceClient(conn)
	resp, err := upstream.CreateSeller(ctx, &sellersv1.CreateSellerRequest{RequestId: "default-push-seller-id"})
	if err != nil {
		return fmt.Errorf("acme.sellers.v1.SellerService/CreateSeller: %w", err)
	}
	entry := pushSellerIDRecord{
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
		SellerID:      text.Normalize(resp.GetSeller().GetSellerId()),
		Status:        resp.GetResult().GetStatus(),
	}
	sinks := map[string]pushSellerIDDestination{
		"partner-integration-workflow":     pushSellerIDPartnerIntegrationWorkflow{client: partnerapiv1.NewPartnerIntegrationWorkflowServiceClient(conn)},
		"payment-intent-approval":          pushSellerIDPaymentIntentApproval{client: checkoutv1.NewPaymentIntentApprovalServiceClient(conn)},
		"seller-payout-schedule-lifecycle": pushSellerIDSellerPayoutScheduleLifecycle{client: sellersv1.NewSellerPayoutScheduleLifecycleServiceClient(conn)},
		"dispute-lifecycle":                pushSellerIDDisputeLifecycle{client: paymentsv1.NewDisputeLifecycleServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("PUSH_SELLER_ID_TARGET")]
	if !ok {
		return nil
	}
	return sink.Push(ctx, entry)
}

// pushSellerIDDestination is where pushSellerID hands each record.
type pushSellerIDDestination interface {
	Push(ctx context.Context, rec pushSellerIDRecord) error
}

// pushSellerIDRecord is what pushSellerID keeps of each CreateSeller response.
type pushSellerIDRecord struct {
	CorrelationID string
	SellerID      string
	Status        string
}

// pushSellerIDPartnerIntegrationWorkflow writes records to acme.partnerapi.v1.PartnerIntegrationWorkflowService.
type pushSellerIDPartnerIntegrationWorkflow struct {
	client partnerapiv1.PartnerIntegrationWorkflowServiceClient
}

func (s pushSellerIDPartnerIntegrationWorkflow) Push(ctx context.Context, rec pushSellerIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.RetryPartnerIntegrationWorkflow, &partnerapiv1.RetryPartnerIntegrationWorkflowRequest{Details: &partnerapiv1.RetryPartnerIntegrationWorkflowRequest_Details{Step: rec.CorrelationID}})
	return err
}

// pushSellerIDPaymentIntentApproval hands records to acme.checkout.v1.PaymentIntentApprovalService.
type pushSellerIDPaymentIntentApproval struct {
	client checkoutv1.PaymentIntentApprovalServiceClient
}

func (s pushSellerIDPaymentIntentApproval) Push(ctx context.Context, rec pushSellerIDRecord) error {
	_, err := s.client.CommentPaymentIntentApproval(ctx, &checkoutv1.CommentPaymentIntentApprovalRequest{PaymentIntent: &checkoutv1.PaymentIntent{Subject: rec.Status}, Reason: rec.SellerID})
	return err
}

// pushSellerIDSellerPayoutScheduleLifecycle writes records to acme.sellers.v1.SellerPayoutScheduleLifecycleService.
type pushSellerIDSellerPayoutScheduleLifecycle struct {
	client sellersv1.SellerPayoutScheduleLifecycleServiceClient
}

func (s pushSellerIDSellerPayoutScheduleLifecycle) Push(ctx context.Context, rec pushSellerIDRecord) error {
	_, err := s.client.ScheduleSellerPayoutScheduleExpiry(ctx, &sellersv1.ScheduleSellerPayoutScheduleExpiryRequest{Details: &sellersv1.ScheduleSellerPayoutScheduleExpiryRequest_Details{InitiatedBy: rec.Status}, Reason: rec.SellerID, SellerPayoutScheduleId: rec.CorrelationID})
	return err
}

// pushSellerIDDisputeLifecycle writes records to acme.payments.v1.DisputeLifecycleService.
type pushSellerIDDisputeLifecycle struct {
	client paymentsv1.DisputeLifecycleServiceClient
}

func (s pushSellerIDDisputeLifecycle) Push(ctx context.Context, rec pushSellerIDRecord) error {
	_, err := s.client.GetDisputeLifecycle(ctx, &paymentsv1.GetDisputeLifecycleRequest{DisputeId: rec.CorrelationID})
	return err
}
