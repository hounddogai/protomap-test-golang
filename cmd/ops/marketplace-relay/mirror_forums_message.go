package main

import (
	"context"
	"fmt"

	communityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/community/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorForumsMessage reads acme.community.v1.ForumService/SearchForums and hands what it keeps to the sink of its kind.
func mirrorForumsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := communityv1.NewForumServiceClient(conn)
	reply, err := origin.SearchForums(ctx, &communityv1.SearchForumsRequest{OrderBy: "main-mirror-forums-message"})
	if err != nil {
		return fmt.Errorf("acme.community.v1.ForumService/SearchForums: %w", err)
	}
	rec := mirrorForumsMessageRecord{
		Message: reply.GetResult().GetMessage(),
		Status:  reply.GetResult().GetStatus(),
	}
	return actOnMirrorForumsMessage(ctx, "partner-integration-notification", rec, conn)
}

// mirrorForumsMessageSink is where mirrorForumsMessage hands each record.
type mirrorForumsMessageSink interface {
	Apply(ctx context.Context, rec mirrorForumsMessageRecord) error
}

// mirrorForumsMessageRecord is what mirrorForumsMessage keeps of each SearchForums response.
type mirrorForumsMessageRecord struct {
	Message string
	Status  string
}

// mirrorForumsMessagePartnerIntegrationNotification hands records to acme.partnerapi.v1.PartnerIntegrationNotificationService.
type mirrorForumsMessagePartnerIntegrationNotification struct {
	client partnerapiv1.PartnerIntegrationNotificationServiceClient
}

func (s mirrorForumsMessagePartnerIntegrationNotification) Apply(ctx context.Context, rec mirrorForumsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetPartnerIntegrationPreferences, &partnerapiv1.GetPartnerIntegrationPreferencesRequest{PartnerIntegrationId: rec.Message})
	return err
}

// mirrorForumsMessagePriceOverrideApproval hands records to acme.pricing.v1.PriceOverrideApprovalService.
type mirrorForumsMessagePriceOverrideApproval struct {
	client pricingv1.PriceOverrideApprovalServiceClient
}

func (s mirrorForumsMessagePriceOverrideApproval) Apply(ctx context.Context, rec mirrorForumsMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.ApprovePriceOverride, &pricingv1.ApprovePriceOverrideRequest{Reason: rec.Status, Details: &pricingv1.ApprovePriceOverrideRequest_Details{ApproverEmail: rec.Message}})
	return err
}

// actOnMirrorForumsMessage runs the action registered for kind.
func actOnMirrorForumsMessage(ctx context.Context, kind string, rec mirrorForumsMessageRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"partner-integration-notification": func(ctx context.Context) error {
			return mirrorForumsMessagePartnerIntegrationNotification{client: partnerapiv1.NewPartnerIntegrationNotificationServiceClient(conn)}.Apply(ctx, rec)
		},
		"price-override-approval": func(ctx context.Context) error {
			return mirrorForumsMessagePriceOverrideApproval{client: pricingv1.NewPriceOverrideApprovalServiceClient(conn)}.Apply(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
