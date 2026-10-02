package main

import (
	"context"
	"fmt"

	auditv1 "github.com/hounddogai/protomap-test-golang/gen/acme/audit/v1"
	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	identityv1 "github.com/hounddogai/protomap-test-golang/gen/acme/identity/v1"
	pricingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/pricing/v1"
	surveysv1 "github.com/hounddogai/protomap-test-golang/gen/acme/surveys/v1"
	"google.golang.org/grpc"
)

// mirrorSessionsMessage reads acme.identity.v1.SessionQueryService/BrowseSessions and hands what it keeps to the sink of its kind.
func mirrorSessionsMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := identityv1.NewSessionQueryServiceClient(conn)
	resp, err := source.BrowseSessions(ctx, &identityv1.BrowseSessionsRequest{OrderBy: "nightly-mirror-sessions-message"})
	if err != nil {
		return fmt.Errorf("acme.identity.v1.SessionQueryService/BrowseSessions: %w", err)
	}
	entry := mirrorSessionsMessageRecord{
		Message:       resp.GetResult().GetMessage(),
		Status:        resp.GetResult().GetStatus(),
		CorrelationID: resp.GetResult().GetCorrelationId(),
		NextPageToken: resp.GetPageInfo().GetNextPageToken(),
	}
	return actOnMirrorSessionsMessage(ctx, "price-list-approval", entry, conn)
}

// mirrorSessionsMessageDestination is where mirrorSessionsMessage hands each record.
type mirrorSessionsMessageDestination interface {
	Forward(ctx context.Context, rec mirrorSessionsMessageRecord) error
}

// mirrorSessionsMessageRecord is what mirrorSessionsMessage keeps of each BrowseSessions response.
type mirrorSessionsMessageRecord struct {
	Message       string
	Status        string
	CorrelationID string
	NextPageToken string
}

// mirrorSessionsMessageAuditEventQuery hands records to acme.audit.v1.AuditEventQueryService.
type mirrorSessionsMessageAuditEventQuery struct {
	client auditv1.AuditEventQueryServiceClient
}

func (s mirrorSessionsMessageAuditEventQuery) Forward(ctx context.Context, rec mirrorSessionsMessageRecord) error {
	_, err := s.client.BrowseAuditEvents(ctx, &auditv1.BrowseAuditEventsRequest{Filter: &auditv1.BrowseAuditEventsRequest_Filter{Query: rec.Message}})
	return err
}

// mirrorSessionsMessageSurveyQuery writes records to acme.surveys.v1.SurveyQueryService.
type mirrorSessionsMessageSurveyQuery struct {
	client surveysv1.SurveyQueryServiceClient
}

func (s mirrorSessionsMessageSurveyQuery) Forward(ctx context.Context, rec mirrorSessionsMessageRecord) error {
	_, err := s.client.LookupSurvey(ctx, &surveysv1.LookupSurveyRequest{SurveyId: rec.Status})
	return err
}

// mirrorSessionsMessagePriceListApproval sends records to acme.pricing.v1.PriceListApprovalService.
type mirrorSessionsMessagePriceListApproval struct {
	client pricingv1.PriceListApprovalServiceClient
}

func (s mirrorSessionsMessagePriceListApproval) Forward(ctx context.Context, rec mirrorSessionsMessageRecord) error {
	_, err := s.client.DelegatePriceListApproval(ctx, &pricingv1.DelegatePriceListApprovalRequest{Details: &pricingv1.DelegatePriceListApprovalRequest_Details{Comment: rec.CorrelationID}, PriceList: &pricingv1.PriceList{Name: rec.Status}})
	return err
}

// mirrorSessionsMessageCustomerSegmentLifecycle sends records to acme.customers.v1.CustomerSegmentLifecycleService.
type mirrorSessionsMessageCustomerSegmentLifecycle struct {
	client customersv1.CustomerSegmentLifecycleServiceClient
}

func (s mirrorSessionsMessageCustomerSegmentLifecycle) Forward(ctx context.Context, rec mirrorSessionsMessageRecord) error {
	_, err := s.client.GetCustomerSegmentLifecycle(ctx, &customersv1.GetCustomerSegmentLifecycleRequest{CustomerSegmentId: rec.CorrelationID})
	return err
}

// actOnMirrorSessionsMessage runs the action registered for kind.
func actOnMirrorSessionsMessage(ctx context.Context, kind string, rec mirrorSessionsMessageRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"audit-event-query": func(ctx context.Context) error {
			return mirrorSessionsMessageAuditEventQuery{client: auditv1.NewAuditEventQueryServiceClient(conn)}.Forward(ctx, rec)
		},
		"survey-query": func(ctx context.Context) error {
			return mirrorSessionsMessageSurveyQuery{client: surveysv1.NewSurveyQueryServiceClient(conn)}.Forward(ctx, rec)
		},
		"price-list-approval": func(ctx context.Context) error {
			return mirrorSessionsMessagePriceListApproval{client: pricingv1.NewPriceListApprovalServiceClient(conn)}.Forward(ctx, rec)
		},
		"customer-segment-lifecycle": func(ctx context.Context) error {
			return mirrorSessionsMessageCustomerSegmentLifecycle{client: customersv1.NewCustomerSegmentLifecycleServiceClient(conn)}.Forward(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
