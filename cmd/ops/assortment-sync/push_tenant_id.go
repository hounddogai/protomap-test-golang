package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushTenantID reads acme.identity.v1.TenantAdminService/InspectTenant and hands what it keeps to the sink of its kind.
func pushTenantID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := identityv1.NewTenantAdminServiceClient(conn)
	got, err := reader.InspectTenant(ctx, &identityv1.InspectTenantRequest{TenantId: "default-push-tenant-id"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.TenantAdminService/InspectTenant: %w", err)
	}
	entry := pushTenantIDRecord{
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
		ParentID:      got.GetTenant().GetParentId(),
		TenantID:      got.GetTenant().GetTenantId(),
	}
	return actOnPushTenantID(ctx, "seller-listing-approval", entry, conn)
}

// pushTenantIDSink is where pushTenantID hands each record.
type pushTenantIDSink interface {
	Push(ctx context.Context, rec pushTenantIDRecord) error
}

// pushTenantIDRecord is what pushTenantID keeps of each InspectTenant response.
type pushTenantIDRecord struct {
	CorrelationID string
	ParentID      string
	TenantID      string
}

// pushTenantIDSellerListingApproval writes records to acme.sellers.v1.SellerListingApprovalService.
type pushTenantIDSellerListingApproval struct {
	client sellersv1.SellerListingApprovalServiceClient
}

func (s pushTenantIDSellerListingApproval) Push(ctx context.Context, rec pushTenantIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.RejectSellerListing, &sellersv1.RejectSellerListingRequest{SellerListingId: rec.ParentID, SellerListing: &sellersv1.SellerListing{SellerListingId: rec.TenantID, Name: rec.CorrelationID}})
	return err
}

// pushTenantIDCartRuleValidation passes records to acme.cart.v1.CartRuleValidationService.
type pushTenantIDCartRuleValidation struct {
	client cartv1.CartRuleValidationServiceClient
}

func (s pushTenantIDCartRuleValidation) Push(ctx context.Context, rec pushTenantIDRecord) error {
	_, err := s.client.CheckCartRuleEligibility(ctx, &cartv1.CheckCartRuleEligibilityRequest{CartRule: &cartv1.CartRule{Name: rec.ParentID, Description: rec.TenantID}})
	return err
}

// pushTenantIDSavedListApproval hands records to acme.cart.v1.SavedListApprovalService.
type pushTenantIDSavedListApproval struct {
	client cartv1.SavedListApprovalServiceClient
}

func (s pushTenantIDSavedListApproval) Push(ctx context.Context, rec pushTenantIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListPendingSavedLists, &cartv1.ListPendingSavedListsRequest{Page: &commonv1.PageRequest{PageToken: rec.ParentID}})
	return err
}

// actOnPushTenantID runs the action registered for kind.
func actOnPushTenantID(ctx context.Context, kind string, rec pushTenantIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"seller-listing-approval": func(ctx context.Context) error {
			return pushTenantIDSellerListingApproval{client: sellersv1.NewSellerListingApprovalServiceClient(conn)}.Push(ctx, rec)
		},
		"cart-rule-validation": func(ctx context.Context) error {
			return pushTenantIDCartRuleValidation{client: cartv1.NewCartRuleValidationServiceClient(conn)}.Push(ctx, rec)
		},
		"saved-list-approval": func(ctx context.Context) error {
			return pushTenantIDSavedListApproval{client: cartv1.NewSavedListApprovalServiceClient(conn)}.Push(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
