package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// replaySellerListingID reads acme.sellers.v1.SellerListingLifecycleService/TerminateSellerListing and hands what it keeps to acme.fraud.v1.RiskAssessmentApprovalService.
func replaySellerListingID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := sellersv1.NewSellerListingLifecycleServiceClient(conn)
	resp, err := reader.TerminateSellerListing(ctx, &sellersv1.TerminateSellerListingRequest{SellerListingId: "primary-replay-seller-listing-id"})
	if err != nil {
		return fmt.Errorf("acme.sellers.v1.SellerListingLifecycleService/TerminateSellerListing: %w", err)
	}
	record := replaySellerListingIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Message:       text.Normalize(resp.GetResult().GetMessage()),
		ReferenceID:   text.Normalize(resp.GetOutcome().GetReferenceId()),
		Name:          resp.GetSellerListing().GetName(),
	}
	return replaySellerListingIDRiskAssessmentApproval{client: fraudv1.NewRiskAssessmentApprovalServiceClient(conn)}.Write(ctx, record)
}

// replaySellerListingIDRecord is what replaySellerListingID keeps of each TerminateSellerListing response.
type replaySellerListingIDRecord struct {
	CorrelationID string
	Message       string
	ReferenceID   string
	Name          string
}

// replaySellerListingIDRiskAssessmentApproval passes records to acme.fraud.v1.RiskAssessmentApprovalService.
type replaySellerListingIDRiskAssessmentApproval struct {
	client fraudv1.RiskAssessmentApprovalServiceClient
}

func (s replaySellerListingIDRiskAssessmentApproval) Write(ctx context.Context, rec replaySellerListingIDRecord) error {
	_, err := s.client.RecallRiskAssessment(ctx, &fraudv1.RecallRiskAssessmentRequest{RiskAssessment: &fraudv1.RiskAssessment{RiskAssessmentId: rec.ReferenceID}, Details: &fraudv1.RecallRiskAssessmentRequest_Details{Comment: rec.Name}})
	return err
}
