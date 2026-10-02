package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	collectionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/collections/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	fanportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fanportal/v1"
	ticketingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ticketing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// pushCollectionCasesTimezone reads acme.collections.v1.CollectionCaseQueryService/SummarizeCollectionCases and hands what it keeps to the sink of its kind.
func pushCollectionCasesTimezone(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := collectionsv1.NewCollectionCaseQueryServiceClient(conn)
	resp, err := upstream.SummarizeCollectionCases(ctx, &collectionsv1.SummarizeCollectionCasesRequest{CollectionCaseId: "primary-push-collection-cases-timezone"})
	if err != nil {
		return fmt.Errorf("acme.collections.v1.CollectionCaseQueryService/SummarizeCollectionCases: %w", err)
	}
	row := pushCollectionCasesTimezoneRecord{
		Timezone:      resp.GetPeriod().GetTimezone(),
		CorrelationID: text.Normalize(resp.GetResult().GetCorrelationId()),
		ReportID:      resp.GetReportId(),
	}
	sinks := []pushCollectionCasesTimezoneSink{
		pushCollectionCasesTimezoneFanSession{client: fanportalv1.NewFanSessionServiceClient(conn)},
		pushCollectionCasesTimezoneTicketQuery{client: ticketingv1.NewTicketQueryServiceClient(conn)},
		pushCollectionCasesTimezoneProductApproval{client: catalogv1.NewProductApprovalServiceClient(conn)},
	}
	return sinks[0].Push(ctx, row)
}

// pushCollectionCasesTimezoneSink is where pushCollectionCasesTimezone hands each record.
type pushCollectionCasesTimezoneSink interface {
	Push(ctx context.Context, rec pushCollectionCasesTimezoneRecord) error
}

// pushCollectionCasesTimezoneRecord is what pushCollectionCasesTimezone keeps of each SummarizeCollectionCases response.
type pushCollectionCasesTimezoneRecord struct {
	Timezone      string
	CorrelationID string
	ReportID      string
}

// pushCollectionCasesTimezoneFanSession sends records to acme.fanportal.v1.FanSessionService.
type pushCollectionCasesTimezoneFanSession struct {
	client fanportalv1.FanSessionServiceClient
}

func (s pushCollectionCasesTimezoneFanSession) Push(ctx context.Context, rec pushCollectionCasesTimezoneRecord) error {
	_, err := s.client.GetFanSession(ctx, &fanportalv1.GetFanSessionRequest{FanSessionId: rec.CorrelationID})
	return err
}

// pushCollectionCasesTimezoneTicketQuery writes records to acme.ticketing.v1.TicketQueryService.
type pushCollectionCasesTimezoneTicketQuery struct {
	client ticketingv1.TicketQueryServiceClient
}

func (s pushCollectionCasesTimezoneTicketQuery) Push(ctx context.Context, rec pushCollectionCasesTimezoneRecord) error {
	_, err := grpcx.Call(ctx, s.client.FindTickets, &ticketingv1.FindTicketsRequest{Page: &commonv1.PageRequest{PageToken: rec.ReportID}, Filter: &ticketingv1.FindTicketsRequest_Filter{OwnerId: rec.Timezone}})
	return err
}

// pushCollectionCasesTimezoneProductApproval hands records to acme.catalog.v1.ProductApprovalService.
type pushCollectionCasesTimezoneProductApproval struct {
	client catalogv1.ProductApprovalServiceClient
}

func (s pushCollectionCasesTimezoneProductApproval) Push(ctx context.Context, rec pushCollectionCasesTimezoneRecord) error {
	_, err := grpcx.Call(ctx, s.client.ApproveProduct, &catalogv1.ApproveProductRequest{Details: &catalogv1.ApproveProductRequest_Details{ApproverEmail: rec.CorrelationID}})
	return err
}
