package main

import (
	"context"
	"fmt"

	authorizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/authorization/v1"
	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// replayAccessPoliciesStatus reads acme.authorization.v1.AccessPolicyQueryService/ResolveAccessPolicies and hands what it keeps to acme.cart.v1.CartRuleValidationService.
func replayAccessPoliciesStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := authorizationv1.NewAccessPolicyQueryServiceClient(conn)
	found, err := upstream.ResolveAccessPolicies(ctx, &authorizationv1.ResolveAccessPoliciesRequest{})
	if err != nil {
		return fmt.Errorf("acme.authorization.v1.AccessPolicyQueryService/ResolveAccessPolicies: %w", err)
	}
	row := replayAccessPoliciesStatusRecord{
		Status:        found.GetResult().GetStatus(),
		NextPageToken: text.Normalize(found.GetPageInfo().GetNextPageToken()),
		Message:       found.GetResult().GetMessage(),
	}
	return replayAccessPoliciesStatusCartRuleValidation{client: cartv1.NewCartRuleValidationServiceClient(conn)}.Push(ctx, row)
}

// replayAccessPoliciesStatusRecord is what replayAccessPoliciesStatus keeps of each ResolveAccessPolicies response.
type replayAccessPoliciesStatusRecord struct {
	Status        string
	NextPageToken string
	Message       string
}

// replayAccessPoliciesStatusCartRuleValidation hands records to acme.cart.v1.CartRuleValidationService.
type replayAccessPoliciesStatusCartRuleValidation struct {
	client cartv1.CartRuleValidationServiceClient
}

func (s replayAccessPoliciesStatusCartRuleValidation) Push(ctx context.Context, rec replayAccessPoliciesStatusRecord) error {
	_, err := s.client.PreviewCartRule(ctx, &cartv1.PreviewCartRuleRequest{CartRuleId: rec.Message, Reason: rec.NextPageToken})
	return err
}
