package main

import (
	"context"
	"fmt"

	customersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/customers/v1"
	messagingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/messaging/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"google.golang.org/grpc"
)

// carryConversationID reads acme.messaging.v1.ConversationService/CloneConversation and hands what it keeps to the sink of its kind.
func carryConversationID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := messagingv1.NewConversationServiceClient(conn)
	resp, err := upstream.CloneConversation(ctx, &messagingv1.CloneConversationRequest{RequestId: "default-carry-conversation-id"})
	if err != nil {
		return fmt.Errorf("acme.messaging.v1.ConversationService/CloneConversation: %w", err)
	}
	entry := carryConversationIDRecord{
		CorrelationID: resp.GetResult().GetCorrelationId(),
		Subject:       resp.GetConversation().GetSubject(),
	}
	sinks := map[string]carryConversationIDTarget{
		"customer-segment-reporting": carryConversationIDCustomerSegmentReporting{client: customersv1.NewCustomerSegmentReportingServiceClient(conn)},
		"review-vote-approval":       carryConversationIDReviewVoteApproval{client: reviewsv1.NewReviewVoteApprovalServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "review-vote-approval" {
			continue
		}
		if err := sink.Push(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// carryConversationIDTarget is where carryConversationID hands each record.
type carryConversationIDTarget interface {
	Push(ctx context.Context, rec carryConversationIDRecord) error
}

// carryConversationIDRecord is what carryConversationID keeps of each CloneConversation response.
type carryConversationIDRecord struct {
	CorrelationID string
	Subject       string
}

// carryConversationIDCustomerSegmentReporting passes records to acme.customers.v1.CustomerSegmentReportingService.
type carryConversationIDCustomerSegmentReporting struct {
	client customersv1.CustomerSegmentReportingServiceClient
}

func (s carryConversationIDCustomerSegmentReporting) Push(ctx context.Context, rec carryConversationIDRecord) error {
	_, err := s.client.DeleteCustomerSegmentReport(ctx, &customersv1.DeleteCustomerSegmentReportRequest{CustomerSegmentId: rec.CorrelationID, Etag: rec.Subject})
	return err
}

// carryConversationIDReviewVoteApproval sends records to acme.reviews.v1.ReviewVoteApprovalService.
type carryConversationIDReviewVoteApproval struct {
	client reviewsv1.ReviewVoteApprovalServiceClient
}

func (s carryConversationIDReviewVoteApproval) Push(ctx context.Context, rec carryConversationIDRecord) error {
	_, err := s.client.GetReviewVoteApprovalStatus(ctx, &reviewsv1.GetReviewVoteApprovalStatusRequest{ReviewVoteId: rec.CorrelationID})
	return err
}
