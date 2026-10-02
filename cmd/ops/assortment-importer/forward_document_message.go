package main

import (
	"context"
	"fmt"
	"os"

	documentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/documents/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	storefrontv1 "github.com/hounddogai/protomap-test-golang/gen/acme/storefront/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// forwardDocumentMessage reads acme.documents.v1.DocumentQueryService/LookupDocument and hands what it keeps to the sink of its kind.
func forwardDocumentMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := documentsv1.NewDocumentQueryServiceClient(conn)
	found, err := origin.LookupDocument(ctx, &documentsv1.LookupDocumentRequest{DocumentId: "nightly-forward-document-message"})
	if err != nil {
		return fmt.Errorf("acme.documents.v1.DocumentQueryService/LookupDocument: %w", err)
	}
	row := forwardDocumentMessageRecord{
		Message: found.GetResult().GetMessage(),
		Number:  found.GetDocument().GetNumber(),
	}
	sinks := map[string]forwardDocumentMessageWriter{
		"campaign-workflow":           forwardDocumentMessageCampaignWorkflow{client: promotionsv1.NewCampaignWorkflowServiceClient(conn)},
		"storefront-session-workflow": forwardDocumentMessageStorefrontSessionWorkflow{client: storefrontv1.NewStorefrontSessionWorkflowServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("FORWARD_DOCUMENT_MESSAGE_TARGET")]
	if !ok {
		return nil
	}
	return sink.Forward(ctx, row)
}

// forwardDocumentMessageWriter is where forwardDocumentMessage hands each record.
type forwardDocumentMessageWriter interface {
	Forward(ctx context.Context, rec forwardDocumentMessageRecord) error
}

// forwardDocumentMessageRecord is what forwardDocumentMessage keeps of each LookupDocument response.
type forwardDocumentMessageRecord struct {
	Message string
	Number  string
}

// forwardDocumentMessageCampaignWorkflow passes records to acme.promotions.v1.CampaignWorkflowService.
type forwardDocumentMessageCampaignWorkflow struct {
	client promotionsv1.CampaignWorkflowServiceClient
}

func (s forwardDocumentMessageCampaignWorkflow) Forward(ctx context.Context, rec forwardDocumentMessageRecord) error {
	_, err := s.client.InspectCampaignWorkflow(ctx, &promotionsv1.InspectCampaignWorkflowRequest{CampaignId: rec.Message})
	return err
}

// forwardDocumentMessageStorefrontSessionWorkflow sends records to acme.storefront.v1.StorefrontSessionWorkflowService.
type forwardDocumentMessageStorefrontSessionWorkflow struct {
	client storefrontv1.StorefrontSessionWorkflowServiceClient
}

func (s forwardDocumentMessageStorefrontSessionWorkflow) Forward(ctx context.Context, rec forwardDocumentMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.RetryStorefrontSessionWorkflow, &storefrontv1.RetryStorefrontSessionWorkflowRequest{StorefrontSessionId: rec.Number})
	return err
}
