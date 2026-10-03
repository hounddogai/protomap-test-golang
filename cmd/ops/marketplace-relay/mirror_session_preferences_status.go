package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	featureflagsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/featureflags/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	"google.golang.org/grpc"
)

// mirrorSessionPreferencesStatus reads acme.identity.v1.SessionNotificationService/GetSessionPreferences and hands what it keeps to the sink of its kind.
func mirrorSessionPreferencesStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := identityv1.NewSessionNotificationServiceClient(conn)
	reply, err := upstream.GetSessionPreferences(ctx, &identityv1.GetSessionPreferencesRequest{SessionId: "live-mirror-session-preferences-status"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.SessionNotificationService/GetSessionPreferences: %w", err)
	}
	rec := mirrorSessionPreferencesStatusRecord{
		Status:  reply.GetResult().GetStatus(),
		Message: reply.GetResult().GetMessage(),
	}
	sinks := []mirrorSessionPreferencesStatusTarget{
		mirrorSessionPreferencesStatusProductApproval{client: catalogv1.NewProductApprovalServiceClient(conn)},
		mirrorSessionPreferencesStatusFeatureFlagQuery{client: featureflagsv1.NewFeatureFlagQueryServiceClient(conn)},
	}
	return sinks[0].Send(ctx, rec)
}

// mirrorSessionPreferencesStatusTarget is where mirrorSessionPreferencesStatus hands each record.
type mirrorSessionPreferencesStatusTarget interface {
	Send(ctx context.Context, rec mirrorSessionPreferencesStatusRecord) error
}

// mirrorSessionPreferencesStatusRecord is what mirrorSessionPreferencesStatus keeps of each GetSessionPreferences response.
type mirrorSessionPreferencesStatusRecord struct {
	Status  string
	Message string
}

// mirrorSessionPreferencesStatusProductApproval passes records to acme.catalog.v1.ProductApprovalService.
type mirrorSessionPreferencesStatusProductApproval struct {
	client catalogv1.ProductApprovalServiceClient
}

func (s mirrorSessionPreferencesStatusProductApproval) Send(ctx context.Context, rec mirrorSessionPreferencesStatusRecord) error {
	_, err := s.client.CommentProductApproval(ctx, &catalogv1.CommentProductApprovalRequest{Details: &catalogv1.CommentProductApprovalRequest_Details{Comment: rec.Message}, Reason: rec.Status})
	return err
}

// mirrorSessionPreferencesStatusFeatureFlagQuery writes records to acme.featureflags.v1.FeatureFlagQueryService.
type mirrorSessionPreferencesStatusFeatureFlagQuery struct {
	client featureflagsv1.FeatureFlagQueryServiceClient
}

func (s mirrorSessionPreferencesStatusFeatureFlagQuery) Send(ctx context.Context, rec mirrorSessionPreferencesStatusRecord) error {
	_, err := s.client.CountFeatureFlags(ctx, &featureflagsv1.CountFeatureFlagsRequest{OrderBy: rec.Status})
	return err
}
