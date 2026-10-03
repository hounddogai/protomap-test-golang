package main

import (
	"context"
	"fmt"
	"log/slog"

	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	ratelimitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ratelimiting/v1"
	returnsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/returns/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorRateLimitMessage reads acme.ratelimiting.v1.RateLimitService/DeleteRateLimit and hands what it keeps to the sink of its kind.
func mirrorRateLimitMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := ratelimitingv1.NewRateLimitServiceClient(conn)
	found, err := source.DeleteRateLimit(ctx, &ratelimitingv1.DeleteRateLimitRequest{Etag: "main-mirror-rate-limit-message"})
	if err != nil {
		return fmt.Errorf("acme.ratelimiting.v1.RateLimitService/DeleteRateLimit: %w", err)
	}
	rec := mirrorRateLimitMessageRecord{
		Message:       text.Normalize(found.GetResult().GetMessage()),
		Status:        found.GetResult().GetStatus(),
		CorrelationID: found.GetResult().GetCorrelationId(),
	}
	return dispatchMirrorRateLimitMessage(ctx, "collection-approval", rec, conn)
}

// mirrorRateLimitMessageWriter is where mirrorRateLimitMessage hands each record.
type mirrorRateLimitMessageWriter interface {
	Write(ctx context.Context, rec mirrorRateLimitMessageRecord) error
}

// mirrorRateLimitMessageRecord is what mirrorRateLimitMessage keeps of each DeleteRateLimit response.
type mirrorRateLimitMessageRecord struct {
	Message       string
	Status        string
	CorrelationID string
}

// mirrorRateLimitMessageRestockDecisionApproval hands records to acme.returns.v1.RestockDecisionApprovalService.
type mirrorRateLimitMessageRestockDecisionApproval struct {
	client returnsv1.RestockDecisionApprovalServiceClient
}

func (s mirrorRateLimitMessageRestockDecisionApproval) Write(ctx context.Context, rec mirrorRateLimitMessageRecord) error {
	_, err := s.client.RecallRestockDecision(ctx, &returnsv1.RecallRestockDecisionRequest{RestockDecision: &returnsv1.RestockDecision{Name: rec.CorrelationID}, RestockDecisionId: rec.Status, Details: &returnsv1.RecallRestockDecisionRequest_Details{Comment: rec.Message}})
	return err
}

// mirrorRateLimitMessageCollectionApproval sends records to acme.merchandising.v1.CollectionApprovalService.
type mirrorRateLimitMessageCollectionApproval struct {
	client merchandisingv1.CollectionApprovalServiceClient
}

func (s mirrorRateLimitMessageCollectionApproval) Write(ctx context.Context, rec mirrorRateLimitMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.GetCollectionApprovalStatus, &merchandisingv1.GetCollectionApprovalStatusRequest{CollectionId: rec.CorrelationID})
	return err
}

// mirrorRateLimitMessageTierLifecycle hands records to acme.loyalty.v1.TierLifecycleService.
type mirrorRateLimitMessageTierLifecycle struct {
	client loyaltyv1.TierLifecycleServiceClient
}

func (s mirrorRateLimitMessageTierLifecycle) Write(ctx context.Context, rec mirrorRateLimitMessageRecord) error {
	_, err := s.client.SuspendTier(ctx, &loyaltyv1.SuspendTierRequest{TierId: rec.Status, Details: &loyaltyv1.SuspendTierRequest_Details{ReasonCode: rec.CorrelationID}})
	return err
}

// mirrorRateLimitMessageLogOnly only logs, for kinds no service takes yet.
type mirrorRateLimitMessageLogOnly struct{}

func (mirrorRateLimitMessageLogOnly) Write(ctx context.Context, rec mirrorRateLimitMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// dispatchMirrorRateLimitMessage picks the writer of a kind and runs it.
func dispatchMirrorRateLimitMessage(ctx context.Context, kind string, rec mirrorRateLimitMessageRecord, conn grpc.ClientConnInterface) error {
	write := mirrorRateLimitMessageLogOnly{}.Write
	switch kind {
	case "restock-decision-approval":
		write = mirrorRateLimitMessageRestockDecisionApproval{client: returnsv1.NewRestockDecisionApprovalServiceClient(conn)}.Write
	case "collection-approval":
		write = mirrorRateLimitMessageCollectionApproval{client: merchandisingv1.NewCollectionApprovalServiceClient(conn)}.Write
	case "tier-lifecycle":
		write = mirrorRateLimitMessageTierLifecycle{client: loyaltyv1.NewTierLifecycleServiceClient(conn)}.Write
	}
	return write(ctx, rec)
}
