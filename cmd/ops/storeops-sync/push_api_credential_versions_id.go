package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	schedulingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/scheduling/v1"
	"google.golang.org/grpc"
)

// pushAPICredentialVersionsID reads acme.identity.v1.ApiCredentialHistoryService/CompareApiCredentialVersions and hands what it keeps to acme.scheduling.v1.ShiftQueryService.
func pushAPICredentialVersionsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := identityv1.NewApiCredentialHistoryServiceClient(conn)
	resp, err := upstream.CompareApiCredentialVersions(ctx, &identityv1.CompareApiCredentialVersionsRequest{ApiCredentialId: "default-push-api-credential-versions-id"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.ApiCredentialHistoryService/CompareApiCredentialVersions: %w", err)
	}
	record := pushAPICredentialVersionsIDRecord{
		CorrelationID:   resp.GetResult().GetCorrelationId(),
		Message:         resp.GetResult().GetMessage(),
		APICredentialID: resp.GetApiCredential().GetApiCredentialId(),
		OutcomeMessage:  resp.GetOutcome().GetMessage(),
	}
	return pushAPICredentialVersionsIDShiftQuery{client: schedulingv1.NewShiftQueryServiceClient(conn)}.Forward(ctx, record)
}

// pushAPICredentialVersionsIDRecord is what pushAPICredentialVersionsID keeps of each CompareApiCredentialVersions response.
type pushAPICredentialVersionsIDRecord struct {
	CorrelationID   string
	Message         string
	APICredentialID string
	OutcomeMessage  string
}

// pushAPICredentialVersionsIDShiftQuery passes records to acme.scheduling.v1.ShiftQueryService.
type pushAPICredentialVersionsIDShiftQuery struct {
	client schedulingv1.ShiftQueryServiceClient
}

func (s pushAPICredentialVersionsIDShiftQuery) Forward(ctx context.Context, rec pushAPICredentialVersionsIDRecord) error {
	_, err := s.client.FindShifts(ctx, &schedulingv1.FindShiftsRequest{Filter: &schedulingv1.FindShiftsRequest_Filter{OwnerId: rec.APICredentialID, Region: rec.Message}, Page: &commonv1.PageRequest{PageToken: rec.OutcomeMessage}})
	return err
}
