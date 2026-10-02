package main

import (
	"context"
	"fmt"
	"log/slog"

	chatv1 "github.com/hounddogai/protomap-test-golang/gen/acme/chat/v1"
	collectionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/collections/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	featureflagsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/featureflags/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// replayCollectionCaseStatus reads acme.collections.v1.CollectionCaseService/DeleteCollectionCase and hands what it keeps to the sink of its kind.
func replayCollectionCaseStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := collectionsv1.NewCollectionCaseServiceClient(conn)
	got, err := reader.DeleteCollectionCase(ctx, &collectionsv1.DeleteCollectionCaseRequest{Etag: "main-replay-collection-case-status"})
	if err != nil {
		return fmt.Errorf("acme.collections.v1.CollectionCaseService/DeleteCollectionCase: %w", err)
	}
	row := replayCollectionCaseStatusRecord{
		Status:  text.Normalize(got.GetResult().GetStatus()),
		Message: text.Normalize(got.GetResult().GetMessage()),
	}
	return deliverReplayCollectionCaseStatus(ctx, "restock-decision-validation", row, conn)
}

// replayCollectionCaseStatusWriter is where replayCollectionCaseStatus hands each record.
type replayCollectionCaseStatusWriter interface {
	Send(ctx context.Context, rec replayCollectionCaseStatusRecord) error
}

// replayCollectionCaseStatusRecord is what replayCollectionCaseStatus keeps of each DeleteCollectionCase response.
type replayCollectionCaseStatusRecord struct {
	Status  string
	Message string
}

// replayCollectionCaseStatusChatRoomQuery passes records to acme.chat.v1.ChatRoomQueryService.
type replayCollectionCaseStatusChatRoomQuery struct {
	client chatv1.ChatRoomQueryServiceClient
}

func (s replayCollectionCaseStatusChatRoomQuery) Send(ctx context.Context, rec replayCollectionCaseStatusRecord) error {
	_, err := s.client.CountChatRooms(ctx, &chatv1.CountChatRoomsRequest{OrderBy: rec.Message})
	return err
}

// replayCollectionCaseStatusRestockDecisionValidation writes records to acme.returns.v1.RestockDecisionValidationService.
type replayCollectionCaseStatusRestockDecisionValidation struct {
	client returnsv1.RestockDecisionValidationServiceClient
}

func (s replayCollectionCaseStatusRestockDecisionValidation) Send(ctx context.Context, rec replayCollectionCaseStatusRecord) error {
	_, err := s.client.PreviewRestockDecision(ctx, &returnsv1.PreviewRestockDecisionRequest{RestockDecisionId: rec.Status, RestockDecision: &returnsv1.RestockDecision{Name: rec.Message}})
	return err
}

// replayCollectionCaseStatusFeatureFlag passes records to acme.featureflags.v1.FeatureFlagService.
type replayCollectionCaseStatusFeatureFlag struct {
	client featureflagsv1.FeatureFlagServiceClient
}

func (s replayCollectionCaseStatusFeatureFlag) Send(ctx context.Context, rec replayCollectionCaseStatusRecord) error {
	_, err := s.client.ListFeatureFlags(ctx, &featureflagsv1.ListFeatureFlagsRequest{Page: &commonv1.PageRequest{PageToken: rec.Status}, Filter: &featureflagsv1.ListFeatureFlagsRequest_Filter{OwnerId: rec.Message}})
	return err
}

// replayCollectionCaseStatusLogOnly only logs, for kinds no service takes yet.
type replayCollectionCaseStatusLogOnly struct{}

func (replayCollectionCaseStatusLogOnly) Send(ctx context.Context, rec replayCollectionCaseStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverReplayCollectionCaseStatus hands a record to the sink of its kind.
func deliverReplayCollectionCaseStatus(ctx context.Context, kind string, rec replayCollectionCaseStatusRecord, conn grpc.ClientConnInterface) error {
	var sink replayCollectionCaseStatusWriter = replayCollectionCaseStatusLogOnly{}
	switch kind {
	case "chat-room-query":
		sink = replayCollectionCaseStatusChatRoomQuery{client: chatv1.NewChatRoomQueryServiceClient(conn)}
	case "restock-decision-validation":
		sink = replayCollectionCaseStatusRestockDecisionValidation{client: returnsv1.NewRestockDecisionValidationServiceClient(conn)}
	case "feature-flag":
		sink = replayCollectionCaseStatusFeatureFlag{client: featureflagsv1.NewFeatureFlagServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
