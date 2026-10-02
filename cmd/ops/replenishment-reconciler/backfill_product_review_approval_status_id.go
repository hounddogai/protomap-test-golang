package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	maintenancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/maintenance/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// backfillProductReviewApprovalStatusID reads acme.reviews.v1.ProductReviewApprovalService/GetProductReviewApprovalStatus and hands what it keeps to the sink of its kind.
func backfillProductReviewApprovalStatusID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := reviewsv1.NewProductReviewApprovalServiceClient(conn)
	resp, err := origin.GetProductReviewApprovalStatus(ctx, &reviewsv1.GetProductReviewApprovalStatusRequest{ProductReviewId: "primary-backfill-product-review-approval-status-id"})
	if err != nil {
		return fmt.Errorf("acme.reviews.v1.ProductReviewApprovalService/GetProductReviewApprovalStatus: %w", err)
	}
	entry := backfillProductReviewApprovalStatusIDRecord{
		ProductReviewID: resp.GetProductReview().GetProductReviewId(),
		CorrelationID:   resp.GetResult().GetCorrelationId(),
	}
	return actOnBackfillProductReviewApprovalStatusID(ctx, "customer-segment-lifecycle", entry, conn)
}

// backfillProductReviewApprovalStatusIDDestination is where backfillProductReviewApprovalStatusID hands each record.
type backfillProductReviewApprovalStatusIDDestination interface {
	Apply(ctx context.Context, rec backfillProductReviewApprovalStatusIDRecord) error
}

// backfillProductReviewApprovalStatusIDRecord is what backfillProductReviewApprovalStatusID keeps of each GetProductReviewApprovalStatus response.
type backfillProductReviewApprovalStatusIDRecord struct {
	ProductReviewID string
	CorrelationID   string
}

// backfillProductReviewApprovalStatusIDCustomerSegmentLifecycle passes records to acme.customers.v1.CustomerSegmentLifecycleService.
type backfillProductReviewApprovalStatusIDCustomerSegmentLifecycle struct {
	client customersv1.CustomerSegmentLifecycleServiceClient
}

func (s backfillProductReviewApprovalStatusIDCustomerSegmentLifecycle) Apply(ctx context.Context, rec backfillProductReviewApprovalStatusIDRecord) error {
	_, err := s.client.SuspendCustomerSegment(ctx, &customersv1.SuspendCustomerSegmentRequest{CustomerSegmentId: rec.ProductReviewID, Reason: rec.CorrelationID})
	return err
}

// backfillProductReviewApprovalStatusIDWorkOrderCalculation writes records to acme.maintenance.v1.WorkOrderCalculationService.
type backfillProductReviewApprovalStatusIDWorkOrderCalculation struct {
	client maintenancev1.WorkOrderCalculationServiceClient
}

func (s backfillProductReviewApprovalStatusIDWorkOrderCalculation) Apply(ctx context.Context, rec backfillProductReviewApprovalStatusIDRecord) error {
	_, err := s.client.ExplainWorkOrderCalculation(ctx, &maintenancev1.ExplainWorkOrderCalculationRequest{Reason: rec.CorrelationID, WorkOrderId: rec.ProductReviewID})
	return err
}

// backfillProductReviewApprovalStatusIDPartnerOrderQuery passes records to acme.partnerapi.v1.PartnerOrderQueryService.
type backfillProductReviewApprovalStatusIDPartnerOrderQuery struct {
	client partnerapiv1.PartnerOrderQueryServiceClient
}

func (s backfillProductReviewApprovalStatusIDPartnerOrderQuery) Apply(ctx context.Context, rec backfillProductReviewApprovalStatusIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.LookupPartnerOrder, &partnerapiv1.LookupPartnerOrderRequest{PartnerOrderId: rec.ProductReviewID})
	return err
}

// backfillProductReviewApprovalStatusIDRefundApproval passes records to acme.payments.v1.RefundApprovalService.
type backfillProductReviewApprovalStatusIDRefundApproval struct {
	client paymentsv1.RefundApprovalServiceClient
}

func (s backfillProductReviewApprovalStatusIDRefundApproval) Apply(ctx context.Context, rec backfillProductReviewApprovalStatusIDRecord) error {
	_, err := s.client.DelegateRefundApproval(ctx, &paymentsv1.DelegateRefundApprovalRequest{Details: &paymentsv1.DelegateRefundApprovalRequest_Details{ApproverEmail: rec.CorrelationID}})
	return err
}

// actOnBackfillProductReviewApprovalStatusID runs the action registered for kind.
func actOnBackfillProductReviewApprovalStatusID(ctx context.Context, kind string, rec backfillProductReviewApprovalStatusIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"customer-segment-lifecycle": func(ctx context.Context) error {
			return backfillProductReviewApprovalStatusIDCustomerSegmentLifecycle{client: customersv1.NewCustomerSegmentLifecycleServiceClient(conn)}.Apply(ctx, rec)
		},
		"work-order-calculation": func(ctx context.Context) error {
			return backfillProductReviewApprovalStatusIDWorkOrderCalculation{client: maintenancev1.NewWorkOrderCalculationServiceClient(conn)}.Apply(ctx, rec)
		},
		"partner-order-query": func(ctx context.Context) error {
			return backfillProductReviewApprovalStatusIDPartnerOrderQuery{client: partnerapiv1.NewPartnerOrderQueryServiceClient(conn)}.Apply(ctx, rec)
		},
		"refund-approval": func(ctx context.Context) error {
			return backfillProductReviewApprovalStatusIDRefundApproval{client: paymentsv1.NewRefundApprovalServiceClient(conn)}.Apply(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
