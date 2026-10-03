package main

import (
	"context"
	"fmt"

	audiencesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audiences/v1"
	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	lendingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/lending/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyWarehouseWorkflowMessage reads acme.warehousing.v1.WarehouseWorkflowService/CancelWarehouseWorkflow and hands what it keeps to the sink of its kind.
func copyWarehouseWorkflowMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := warehousingv1.NewWarehouseWorkflowServiceClient(conn)
	found, err := source.CancelWarehouseWorkflow(ctx, &warehousingv1.CancelWarehouseWorkflowRequest{Reason: "nightly-copy-warehouse-workflow-message"})
	if err != nil {
		return fmt.Errorf("acme.warehousing.v1.WarehouseWorkflowService/CancelWarehouseWorkflow: %w", err)
	}
	rec := copyWarehouseWorkflowMessageRecord{
		Message:       text.Normalize(found.GetOutcome().GetMessage()),
		Name:          text.Normalize(found.GetWarehouse().GetName()),
		WarehouseID:   found.GetWarehouse().GetWarehouseId(),
		CorrelationID: found.GetResult().GetCorrelationId(),
	}
	registry := map[string]copyWarehouseWorkflowMessageTarget{}
	for _, entry := range []struct {
		kind string
		sink copyWarehouseWorkflowMessageTarget
	}{
		{"audience-query", copyWarehouseWorkflowMessageAudienceQuery{client: audiencesv1.NewAudienceQueryServiceClient(conn)}},
		{"loan-application-query", copyWarehouseWorkflowMessageLoanApplicationQuery{client: lendingv1.NewLoanApplicationQueryServiceClient(conn)}},
		{"cart-approval", copyWarehouseWorkflowMessageCartApproval{client: cartv1.NewCartApprovalServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["audience-query"].Apply(ctx, rec)
}

// copyWarehouseWorkflowMessageTarget is where copyWarehouseWorkflowMessage hands each record.
type copyWarehouseWorkflowMessageTarget interface {
	Apply(ctx context.Context, rec copyWarehouseWorkflowMessageRecord) error
}

// copyWarehouseWorkflowMessageRecord is what copyWarehouseWorkflowMessage keeps of each CancelWarehouseWorkflow response.
type copyWarehouseWorkflowMessageRecord struct {
	Message       string
	Name          string
	WarehouseID   string
	CorrelationID string
}

// copyWarehouseWorkflowMessageAudienceQuery passes records to acme.audiences.v1.AudienceQueryService.
type copyWarehouseWorkflowMessageAudienceQuery struct {
	client audiencesv1.AudienceQueryServiceClient
}

func (s copyWarehouseWorkflowMessageAudienceQuery) Apply(ctx context.Context, rec copyWarehouseWorkflowMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekAudience, &audiencesv1.PeekAudienceRequest{AudienceId: rec.WarehouseID})
	return err
}

// copyWarehouseWorkflowMessageLoanApplicationQuery passes records to acme.lending.v1.LoanApplicationQueryService.
type copyWarehouseWorkflowMessageLoanApplicationQuery struct {
	client lendingv1.LoanApplicationQueryServiceClient
}

func (s copyWarehouseWorkflowMessageLoanApplicationQuery) Apply(ctx context.Context, rec copyWarehouseWorkflowMessageRecord) error {
	_, err := s.client.BrowseLoanApplications(ctx, &lendingv1.BrowseLoanApplicationsRequest{Filter: &lendingv1.BrowseLoanApplicationsRequest_Filter{Query: rec.CorrelationID}, Page: &commonv1.PageRequest{PageToken: rec.Message}})
	return err
}

// copyWarehouseWorkflowMessageCartApproval sends records to acme.cart.v1.CartApprovalService.
type copyWarehouseWorkflowMessageCartApproval struct {
	client cartv1.CartApprovalServiceClient
}

func (s copyWarehouseWorkflowMessageCartApproval) Apply(ctx context.Context, rec copyWarehouseWorkflowMessageRecord) error {
	_, err := s.client.ApproveCart(ctx, &cartv1.ApproveCartRequest{Cart: &cartv1.Cart{Number: rec.Name}})
	return err
}
