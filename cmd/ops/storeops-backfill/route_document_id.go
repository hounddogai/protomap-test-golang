package main

import (
	"context"
	"fmt"
	"log/slog"

	documentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/documents/v1"
	merchandisingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/merchandising/v1"
	performancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/performance/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routeDocumentID reads acme.documents.v1.DocumentValidationService/ValidateDocument and hands what it keeps to the sink of its kind.
func routeDocumentID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := documentsv1.NewDocumentValidationServiceClient(conn)
	found, err := source.ValidateDocument(ctx, &documentsv1.ValidateDocumentRequest{Reason: "live-route-document-id"})
	if err != nil {
		return fmt.Errorf("acme.documents.v1.DocumentValidationService/ValidateDocument: %w", err)
	}
	entry := routeDocumentIDRecord{
		CorrelationID: found.GetResult().GetCorrelationId(),
		ReferenceID:   found.GetOutcome().GetReferenceId(),
		Message:       found.GetResult().GetMessage(),
		Number:        found.GetDocument().GetNumber(),
	}
	return deliverRouteDocumentID(ctx, "review-query", entry, conn)
}

// routeDocumentIDSink is where routeDocumentID hands each record.
type routeDocumentIDSink interface {
	Send(ctx context.Context, rec routeDocumentIDRecord) error
}

// routeDocumentIDRecord is what routeDocumentID keeps of each ValidateDocument response.
type routeDocumentIDRecord struct {
	CorrelationID string
	ReferenceID   string
	Message       string
	Number        string
}

// routeDocumentIDCollectionWorkflow sends records to acme.merchandising.v1.CollectionWorkflowService.
type routeDocumentIDCollectionWorkflow struct {
	client merchandisingv1.CollectionWorkflowServiceClient
}

func (s routeDocumentIDCollectionWorkflow) Send(ctx context.Context, rec routeDocumentIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.PauseCollectionWorkflow, &merchandisingv1.PauseCollectionWorkflowRequest{Reason: rec.Message})
	return err
}

// routeDocumentIDReviewQuery passes records to acme.performance.v1.ReviewQueryService.
type routeDocumentIDReviewQuery struct {
	client performancev1.ReviewQueryServiceClient
}

func (s routeDocumentIDReviewQuery) Send(ctx context.Context, rec routeDocumentIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.PeekReview, &performancev1.PeekReviewRequest{ReviewId: rec.Number})
	return err
}

// routeDocumentIDStorefrontSessionGateway sends records to acme.storefront.v1.StorefrontSessionGatewayService.
type routeDocumentIDStorefrontSessionGateway struct {
	client storefrontv1.StorefrontSessionGatewayServiceClient
}

func (s routeDocumentIDStorefrontSessionGateway) Send(ctx context.Context, rec routeDocumentIDRecord) error {
	_, err := s.client.SubmitStorefrontSessionForm(ctx, &storefrontv1.SubmitStorefrontSessionFormRequest{StorefrontSession: &storefrontv1.StorefrontSession{Subject: rec.ReferenceID}, Details: &storefrontv1.SubmitStorefrontSessionFormRequest_Details{Device: rec.Number}, StorefrontSessionId: rec.Message})
	return err
}

// routeDocumentIDLogOnly only logs, for kinds no service takes yet.
type routeDocumentIDLogOnly struct{}

func (routeDocumentIDLogOnly) Send(ctx context.Context, rec routeDocumentIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// deliverRouteDocumentID hands a record to the sink of its kind.
func deliverRouteDocumentID(ctx context.Context, kind string, rec routeDocumentIDRecord, conn grpc.ClientConnInterface) error {
	var sink routeDocumentIDSink = routeDocumentIDLogOnly{}
	switch kind {
	case "collection-workflow":
		sink = routeDocumentIDCollectionWorkflow{client: merchandisingv1.NewCollectionWorkflowServiceClient(conn)}
	case "review-query":
		sink = routeDocumentIDReviewQuery{client: performancev1.NewReviewQueryServiceClient(conn)}
	case "storefront-session-gateway":
		sink = routeDocumentIDStorefrontSessionGateway{client: storefrontv1.NewStorefrontSessionGatewayServiceClient(conn)}
	}
	return sink.Send(ctx, rec)
}
