package main

import (
	"context"
	"fmt"
	"log/slog"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	maintenancev1 "github.com/hounddogai/protomap-test-golang/gen/acme/maintenance/v1"
	partnerapiv1 "github.com/hounddogai/protomap-test-golang/gen/acme/partnerapi/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	recruitingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/recruiting/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// syncRedemptionStatus reads acme.promotions.v1.RedemptionApprovalService/RecallRedemption and hands what it keeps to the sink of its kind.
func syncRedemptionStatus(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := promotionsv1.NewRedemptionApprovalServiceClient(conn)
	resp, err := origin.RecallRedemption(ctx, &promotionsv1.RecallRedemptionRequest{Reason: "nightly-sync-redemption-status"})
	if err != nil {
		return fmt.Errorf("acme.promotions.v1.RedemptionApprovalService/RecallRedemption: %w", err)
	}
	rec := syncRedemptionStatusRecord{
		Status:      text.Normalize(resp.GetOutcome().GetStatus()),
		ReferenceID: resp.GetOutcome().GetReferenceId(),
	}
	return deliverSyncRedemptionStatus(ctx, "job-opening", rec, conn)
}

// syncRedemptionStatusWriter is where syncRedemptionStatus hands each record.
type syncRedemptionStatusWriter interface {
	Apply(ctx context.Context, rec syncRedemptionStatusRecord) error
}

// syncRedemptionStatusRecord is what syncRedemptionStatus keeps of each RecallRedemption response.
type syncRedemptionStatusRecord struct {
	Status      string
	ReferenceID string
}

// syncRedemptionStatusPartnerIntegrationReporting sends records to acme.partnerapi.v1.PartnerIntegrationReportingService.
type syncRedemptionStatusPartnerIntegrationReporting struct {
	client partnerapiv1.PartnerIntegrationReportingServiceClient
}

func (s syncRedemptionStatusPartnerIntegrationReporting) Apply(ctx context.Context, rec syncRedemptionStatusRecord) error {
	_, err := s.client.ListPartnerIntegrationReports(ctx, &partnerapiv1.ListPartnerIntegrationReportsRequest{Page: &commonv1.PageRequest{PageToken: rec.ReferenceID}, Filter: &partnerapiv1.ListPartnerIntegrationReportsRequest_Filter{Query: rec.Status}})
	return err
}

// syncRedemptionStatusJobOpening writes records to acme.recruiting.v1.JobOpeningService.
type syncRedemptionStatusJobOpening struct {
	client recruitingv1.JobOpeningServiceClient
}

func (s syncRedemptionStatusJobOpening) Apply(ctx context.Context, rec syncRedemptionStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.CreateJobOpening, &recruitingv1.CreateJobOpeningRequest{RequestId: rec.ReferenceID})
	return err
}

// syncRedemptionStatusWorkOrderQuery sends records to acme.maintenance.v1.WorkOrderQueryService.
type syncRedemptionStatusWorkOrderQuery struct {
	client maintenancev1.WorkOrderQueryServiceClient
}

func (s syncRedemptionStatusWorkOrderQuery) Apply(ctx context.Context, rec syncRedemptionStatusRecord) error {
	_, err := grpcx.Call(ctx, s.client.BrowseWorkOrders, &maintenancev1.BrowseWorkOrdersRequest{Filter: &maintenancev1.BrowseWorkOrdersRequest_Filter{Region: rec.Status}, Page: &commonv1.PageRequest{PageToken: rec.ReferenceID}})
	return err
}

// syncRedemptionStatusLogOnly only logs, for kinds no service takes yet.
type syncRedemptionStatusLogOnly struct{}

func (syncRedemptionStatusLogOnly) Apply(ctx context.Context, rec syncRedemptionStatusRecord) error {
	slog.InfoContext(ctx, "no sink for record", "status", rec.Status)
	return nil
}

// deliverSyncRedemptionStatus hands a record to the sink of its kind.
func deliverSyncRedemptionStatus(ctx context.Context, kind string, rec syncRedemptionStatusRecord, conn grpc.ClientConnInterface) error {
	var sink syncRedemptionStatusWriter = syncRedemptionStatusLogOnly{}
	switch kind {
	case "partner-integration-reporting":
		sink = syncRedemptionStatusPartnerIntegrationReporting{client: partnerapiv1.NewPartnerIntegrationReportingServiceClient(conn)}
	case "job-opening":
		sink = syncRedemptionStatusJobOpening{client: recruitingv1.NewJobOpeningServiceClient(conn)}
	case "work-order-query":
		sink = syncRedemptionStatusWorkOrderQuery{client: maintenancev1.NewWorkOrderQueryServiceClient(conn)}
	}
	return sink.Apply(ctx, rec)
}
