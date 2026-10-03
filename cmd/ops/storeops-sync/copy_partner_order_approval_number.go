package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	yardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/yards/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyPartnerOrderApprovalNumber reads acme.partnerapi.v1.PartnerOrderApprovalService/CommentPartnerOrderApproval and hands what it keeps to the sink of its kind.
func copyPartnerOrderApprovalNumber(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := partnerapiv1.NewPartnerOrderApprovalServiceClient(conn)
	resp, err := origin.CommentPartnerOrderApproval(ctx, &partnerapiv1.CommentPartnerOrderApprovalRequest{PartnerOrderId: "current-copy-partner-order-approval-number"})
	if err != nil {
		return fmt.Errorf("acme.partnerapi.v1.PartnerOrderApprovalService/CommentPartnerOrderApproval: %w", err)
	}
	record := copyPartnerOrderApprovalNumberRecord{
		Number:        resp.GetPartnerOrder().GetNumber(),
		Message:       text.Normalize(resp.GetResult().GetMessage()),
		ReferenceID:   resp.GetOutcome().GetReferenceId(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
	}
	sinks := map[string]copyPartnerOrderApprovalNumberTarget{
		"risk-assessment-calculation": copyPartnerOrderApprovalNumberRiskAssessmentCalculation{client: fraudv1.NewRiskAssessmentCalculationServiceClient(conn)},
		"yard":                        copyPartnerOrderApprovalNumberYard{client: yardsv1.NewYardServiceClient(conn)},
	}
	return routeCopyPartnerOrderApprovalNumber(ctx, "yard", record, sinks)
}

// copyPartnerOrderApprovalNumberTarget is where copyPartnerOrderApprovalNumber hands each record.
type copyPartnerOrderApprovalNumberTarget interface {
	Deliver(ctx context.Context, rec copyPartnerOrderApprovalNumberRecord) error
}

// copyPartnerOrderApprovalNumberRecord is what copyPartnerOrderApprovalNumber keeps of each CommentPartnerOrderApproval response.
type copyPartnerOrderApprovalNumberRecord struct {
	Number        string
	Message       string
	ReferenceID   string
	CorrelationID string
}

// copyPartnerOrderApprovalNumberRiskAssessmentCalculation passes records to acme.fraud.v1.RiskAssessmentCalculationService.
type copyPartnerOrderApprovalNumberRiskAssessmentCalculation struct {
	client fraudv1.RiskAssessmentCalculationServiceClient
}

func (s copyPartnerOrderApprovalNumberRiskAssessmentCalculation) Deliver(ctx context.Context, rec copyPartnerOrderApprovalNumberRecord) error {
	_, err := s.client.CalculateRiskAssessment(ctx, &fraudv1.CalculateRiskAssessmentRequest{RiskAssessmentId: rec.CorrelationID, Reason: rec.ReferenceID})
	return err
}

// copyPartnerOrderApprovalNumberYard sends records to acme.yards.v1.YardService.
type copyPartnerOrderApprovalNumberYard struct{ client yardsv1.YardServiceClient }

func (s copyPartnerOrderApprovalNumberYard) Deliver(ctx context.Context, rec copyPartnerOrderApprovalNumberRecord) error {
	_, err := grpcx.Call(ctx, s.client.SearchYards, &yardsv1.SearchYardsRequest{Filter: &yardsv1.SearchYardsRequest_Filter{Region: rec.ReferenceID, Query: rec.Message}})
	return err
}

// routeCopyPartnerOrderApprovalNumber hands a record to the sink registered for kind.
func routeCopyPartnerOrderApprovalNumber(ctx context.Context, kind string, rec copyPartnerOrderApprovalNumberRecord, sinks map[string]copyPartnerOrderApprovalNumberTarget) error {
	sink, ok := sinks[kind]
	if !ok {
		return fmt.Errorf("no sink registered for %q", kind)
	}
	return sink.Deliver(ctx, rec)
}
