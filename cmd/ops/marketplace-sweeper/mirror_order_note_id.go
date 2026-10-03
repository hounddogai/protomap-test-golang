package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	employeeportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/employeeportal/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	insurancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/insurance/v1"
	ordersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/orders/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorOrderNoteID reads acme.orders.v1.OrderNoteSyncService/PushOrderNote and hands what it keeps to the sink of its kind.
func mirrorOrderNoteID(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := ordersv1.NewOrderNoteSyncServiceClient(conn)
	found, err := origin.PushOrderNote(ctx, &ordersv1.PushOrderNoteRequest{Reason: "primary-mirror-order-note-id"})
	if err != nil {
		return fmt.Errorf("acme.orders.v1.OrderNoteSyncService/PushOrderNote: %w", err)
	}
	row := mirrorOrderNoteIDRecord{
		ReferenceID:   text.Normalize(found.GetOutcome().GetReferenceId()),
		Status:        found.GetOutcome().GetStatus(),
		ResultStatus:  text.Normalize(found.GetResult().GetStatus()),
		CorrelationID: found.GetResult().GetCorrelationId(),
	}
	for _, sink := range []mirrorOrderNoteIDTarget{
		mirrorOrderNoteIDPolicyQuery{client: insurancev1.NewPolicyQueryServiceClient(conn)},
		mirrorOrderNoteIDPortalHomeQuery{client: employeeportalv1.NewPortalHomeQueryServiceClient(conn)},
		mirrorOrderNoteIDAPICredentialHistory{client: identityv1.NewApiCredentialHistoryServiceClient(conn)},
	} {
		if err := sink.Deliver(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// mirrorOrderNoteIDTarget is where mirrorOrderNoteID hands each record.
type mirrorOrderNoteIDTarget interface {
	Deliver(ctx context.Context, rec mirrorOrderNoteIDRecord) error
}

// mirrorOrderNoteIDRecord is what mirrorOrderNoteID keeps of each PushOrderNote response.
type mirrorOrderNoteIDRecord struct {
	ReferenceID   string
	Status        string
	ResultStatus  string
	CorrelationID string
}

// mirrorOrderNoteIDPolicyQuery passes records to acme.insurance.v1.PolicyQueryService.
type mirrorOrderNoteIDPolicyQuery struct {
	client insurancev1.PolicyQueryServiceClient
}

func (s mirrorOrderNoteIDPolicyQuery) Deliver(ctx context.Context, rec mirrorOrderNoteIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.SummarizePolicies, &insurancev1.SummarizePoliciesRequest{Reason: rec.Status, Details: &insurancev1.SummarizePoliciesRequest_Details{Format: rec.ReferenceID}, PolicyId: rec.CorrelationID})
	return err
}

// mirrorOrderNoteIDPortalHomeQuery sends records to acme.employeeportal.v1.PortalHomeQueryService.
type mirrorOrderNoteIDPortalHomeQuery struct {
	client employeeportalv1.PortalHomeQueryServiceClient
}

func (s mirrorOrderNoteIDPortalHomeQuery) Deliver(ctx context.Context, rec mirrorOrderNoteIDRecord) error {
	_, err := s.client.PeekPortalHome(ctx, &employeeportalv1.PeekPortalHomeRequest{PortalHomeId: rec.ResultStatus})
	return err
}

// mirrorOrderNoteIDAPICredentialHistory hands records to acme.identity.v1.ApiCredentialHistoryService.
type mirrorOrderNoteIDAPICredentialHistory struct {
	client identityv1.ApiCredentialHistoryServiceClient
}

func (s mirrorOrderNoteIDAPICredentialHistory) Deliver(ctx context.Context, rec mirrorOrderNoteIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.ListApiCredentialVersions, &identityv1.ListApiCredentialVersionsRequest{Page: &commonv1.PageRequest{PageToken: rec.ReferenceID}, Filter: &identityv1.ListApiCredentialVersionsRequest_Filter{OwnerId: rec.CorrelationID}})
	return err
}
