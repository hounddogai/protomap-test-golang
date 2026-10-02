package main

import (
	"context"
	"fmt"

	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	inventoryv1 "github.com/hounddogai/protomap-test-golang/gen/acme/inventory/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	ticketingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/ticketing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyTicketNotes reads acme.ticketing.v1.TicketQueryService/LookupTicket and hands what it keeps to the sink of its kind.
func copyTicketNotes(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := ticketingv1.NewTicketQueryServiceClient(conn)
	resp, err := source.LookupTicket(ctx, &ticketingv1.LookupTicketRequest{TicketId: "nightly-copy-ticket-notes"})
	if err != nil {
		return fmt.Errorf("acme.ticketing.v1.TicketQueryService/LookupTicket: %w", err)
	}
	record := copyTicketNotesRecord{
		Notes:    resp.GetTicket().GetNotes(),
		Status:   resp.GetResult().GetStatus(),
		TicketID: resp.GetTicket().GetTicketId(),
	}
	sinks := map[string]copyTicketNotesTarget{
		"product-review-approval": copyTicketNotesProductReviewApproval{client: reviewsv1.NewProductReviewApprovalServiceClient(conn)},
		"parcel-workflow":         copyTicketNotesParcelWorkflow{client: shippingv1.NewParcelWorkflowServiceClient(conn)},
		"fraud-rule-workflow":     copyTicketNotesFraudRuleWorkflow{client: fraudv1.NewFraudRuleWorkflowServiceClient(conn)},
		"stock-reservation-query": copyTicketNotesStockReservationQuery{client: inventoryv1.NewStockReservationQueryServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "stock-reservation-query" {
			continue
		}
		if err := sink.Deliver(ctx, record); err != nil {
			return err
		}
	}
	return nil
}

// copyTicketNotesTarget is where copyTicketNotes hands each record.
type copyTicketNotesTarget interface {
	Deliver(ctx context.Context, rec copyTicketNotesRecord) error
}

// copyTicketNotesRecord is what copyTicketNotes keeps of each LookupTicket response.
type copyTicketNotesRecord struct {
	Notes    string
	Status   string
	TicketID string
}

// copyTicketNotesProductReviewApproval sends records to acme.reviews.v1.ProductReviewApprovalService.
type copyTicketNotesProductReviewApproval struct {
	client reviewsv1.ProductReviewApprovalServiceClient
}

func (s copyTicketNotesProductReviewApproval) Deliver(ctx context.Context, rec copyTicketNotesRecord) error {
	_, err := s.client.EscalateProductReview(ctx, &reviewsv1.EscalateProductReviewRequest{ProductReviewId: rec.Status})
	return err
}

// copyTicketNotesParcelWorkflow hands records to acme.shipping.v1.ParcelWorkflowService.
type copyTicketNotesParcelWorkflow struct {
	client shippingv1.ParcelWorkflowServiceClient
}

func (s copyTicketNotesParcelWorkflow) Deliver(ctx context.Context, rec copyTicketNotesRecord) error {
	_, err := grpcx.Call(ctx, s.client.SignalParcelWorkflow, &shippingv1.SignalParcelWorkflowRequest{Details: &shippingv1.SignalParcelWorkflowRequest_Details{InitiatedBy: rec.Notes}})
	return err
}

// copyTicketNotesFraudRuleWorkflow sends records to acme.fraud.v1.FraudRuleWorkflowService.
type copyTicketNotesFraudRuleWorkflow struct {
	client fraudv1.FraudRuleWorkflowServiceClient
}

func (s copyTicketNotesFraudRuleWorkflow) Deliver(ctx context.Context, rec copyTicketNotesRecord) error {
	_, err := s.client.InspectFraudRuleWorkflow(ctx, &fraudv1.InspectFraudRuleWorkflowRequest{FraudRuleId: rec.Status})
	return err
}

// copyTicketNotesStockReservationQuery sends records to acme.inventory.v1.StockReservationQueryService.
type copyTicketNotesStockReservationQuery struct {
	client inventoryv1.StockReservationQueryServiceClient
}

func (s copyTicketNotesStockReservationQuery) Deliver(ctx context.Context, rec copyTicketNotesRecord) error {
	_, err := s.client.LookupStockReservation(ctx, &inventoryv1.LookupStockReservationRequest{StockReservationId: rec.Status})
	return err
}
