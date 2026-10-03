package main

import (
	"context"
	"fmt"

	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// propagateRedemptionsID reads acme.promotions.v1.RedemptionSyncService/PullRedemptions and hands what it keeps to the sink of its kind.
func propagateRedemptionsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := promotionsv1.NewRedemptionSyncServiceClient(conn)
	resp, err := source.PullRedemptions(ctx, &promotionsv1.PullRedemptionsRequest{RedemptionId: "main-propagate-redemptions-id"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.RedemptionSyncService/PullRedemptions: %w", err)
	}
	row := propagateRedemptionsIDRecord{
		RedemptionID:  resp.GetRedemption().GetRedemptionId(),
		Kind:          resp.GetRedemption().GetKind(),
		ReferenceID:   resp.GetOutcome().GetReferenceId(),
		CorrelationID: resp.GetRedemption().GetCorrelationId(),
	}
	return actOnPropagateRedemptionsID(ctx, "seller-workflow", row, conn)
}

// propagateRedemptionsIDWriter is where propagateRedemptionsID hands each record.
type propagateRedemptionsIDWriter interface {
	Push(ctx context.Context, rec propagateRedemptionsIDRecord) error
}

// propagateRedemptionsIDRecord is what propagateRedemptionsID keeps of each PullRedemptions response.
type propagateRedemptionsIDRecord struct {
	RedemptionID  string
	Kind          string
	ReferenceID   string
	CorrelationID string
}

// propagateRedemptionsIDAPICredentialAdmin sends records to acme.identity.v1.ApiCredentialAdminService.
type propagateRedemptionsIDAPICredentialAdmin struct {
	client identityv1.ApiCredentialAdminServiceClient
}

func (s propagateRedemptionsIDAPICredentialAdmin) Push(ctx context.Context, rec propagateRedemptionsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.PurgeApiCredential, &identityv1.PurgeApiCredentialRequest{ApiCredentialId: rec.ReferenceID, Etag: rec.RedemptionID})
	return err
}

// propagateRedemptionsIDSellerLifecycle passes records to acme.sellers.v1.SellerLifecycleService.
type propagateRedemptionsIDSellerLifecycle struct {
	client sellersv1.SellerLifecycleServiceClient
}

func (s propagateRedemptionsIDSellerLifecycle) Push(ctx context.Context, rec propagateRedemptionsIDRecord) error {
	_, err := s.client.ReinstateSeller(ctx, &sellersv1.ReinstateSellerRequest{Details: &sellersv1.ReinstateSellerRequest_Details{ReasonCode: rec.Kind}})
	return err
}

// propagateRedemptionsIDSellerWorkflow passes records to acme.sellers.v1.SellerWorkflowService.
type propagateRedemptionsIDSellerWorkflow struct {
	client sellersv1.SellerWorkflowServiceClient
}

func (s propagateRedemptionsIDSellerWorkflow) Push(ctx context.Context, rec propagateRedemptionsIDRecord) error {
	_, err := s.client.RetrySellerWorkflow(ctx, &sellersv1.RetrySellerWorkflowRequest{Details: &sellersv1.RetrySellerWorkflowRequest_Details{InitiatedBy: rec.RedemptionID, Step: rec.Kind}})
	return err
}

// actOnPropagateRedemptionsID runs the action registered for kind.
func actOnPropagateRedemptionsID(ctx context.Context, kind string, rec propagateRedemptionsIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"api-credential-admin": func(ctx context.Context) error {
			return propagateRedemptionsIDAPICredentialAdmin{client: identityv1.NewApiCredentialAdminServiceClient(conn)}.Push(ctx, rec)
		},
		"seller-lifecycle": func(ctx context.Context) error {
			return propagateRedemptionsIDSellerLifecycle{client: sellersv1.NewSellerLifecycleServiceClient(conn)}.Push(ctx, rec)
		},
		"seller-workflow": func(ctx context.Context) error {
			return propagateRedemptionsIDSellerWorkflow{client: sellersv1.NewSellerWorkflowServiceClient(conn)}.Push(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
