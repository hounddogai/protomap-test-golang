package main

import (
	"context"
	"fmt"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	reviewsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/reviews/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// copyFulfillmentExceptionMessage reads acme.fulfillment.v1.FulfillmentExceptionApprovalService/EscalateFulfillmentException and hands what it keeps to the sink of its kind.
func copyFulfillmentExceptionMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := fulfillmentv1.NewFulfillmentExceptionApprovalServiceClient(conn)
	found, err := reader.EscalateFulfillmentException(ctx, &fulfillmentv1.EscalateFulfillmentExceptionRequest{Reason: "primary-copy-fulfillment-exception-message"})
	if err != nil {
		return fmt.Errorf("acme.fulfillment.v1.FulfillmentExceptionApprovalService/EscalateFulfillmentException: %w", err)
	}
	rec := copyFulfillmentExceptionMessageRecord{
		Message:                text.Normalize(found.GetResult().GetMessage()),
		FulfillmentExceptionID: text.Normalize(found.GetFulfillmentException().GetFulfillmentExceptionId()),
		ReferenceID:            found.GetOutcome().GetReferenceId(),
	}
	for _, sink := range []copyFulfillmentExceptionMessageSink{
		copyFulfillmentExceptionMessagePayoutValidation{client: paymentsv1.NewPayoutValidationServiceClient(conn)},
		copyFulfillmentExceptionMessageSavedListCalculation{client: cartv1.NewSavedListCalculationServiceClient(conn)},
		copyFulfillmentExceptionMessageReviewVoteValidation{client: reviewsv1.NewReviewVoteValidationServiceClient(conn)},
	} {
		if err := sink.Push(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// copyFulfillmentExceptionMessageSink is where copyFulfillmentExceptionMessage hands each record.
type copyFulfillmentExceptionMessageSink interface {
	Push(ctx context.Context, rec copyFulfillmentExceptionMessageRecord) error
}

// copyFulfillmentExceptionMessageRecord is what copyFulfillmentExceptionMessage keeps of each EscalateFulfillmentException response.
type copyFulfillmentExceptionMessageRecord struct {
	Message                string
	FulfillmentExceptionID string
	ReferenceID            string
}

// copyFulfillmentExceptionMessagePayoutValidation writes records to acme.payments.v1.PayoutValidationService.
type copyFulfillmentExceptionMessagePayoutValidation struct {
	client paymentsv1.PayoutValidationServiceClient
}

func (s copyFulfillmentExceptionMessagePayoutValidation) Push(ctx context.Context, rec copyFulfillmentExceptionMessageRecord) error {
	_, err := s.client.ValidatePayout(ctx, &paymentsv1.ValidatePayoutRequest{Reason: rec.Message, Payout: &paymentsv1.Payout{Number: rec.ReferenceID}, PayoutId: rec.FulfillmentExceptionID})
	return err
}

// copyFulfillmentExceptionMessageSavedListCalculation sends records to acme.cart.v1.SavedListCalculationService.
type copyFulfillmentExceptionMessageSavedListCalculation struct {
	client cartv1.SavedListCalculationServiceClient
}

func (s copyFulfillmentExceptionMessageSavedListCalculation) Push(ctx context.Context, rec copyFulfillmentExceptionMessageRecord) error {
	_, err := s.client.ExplainSavedListCalculation(ctx, &cartv1.ExplainSavedListCalculationRequest{SavedListId: rec.FulfillmentExceptionID, Details: &cartv1.ExplainSavedListCalculationRequest_Details{Locale: rec.Message}, Reason: rec.ReferenceID})
	return err
}

// copyFulfillmentExceptionMessageReviewVoteValidation sends records to acme.reviews.v1.ReviewVoteValidationService.
type copyFulfillmentExceptionMessageReviewVoteValidation struct {
	client reviewsv1.ReviewVoteValidationServiceClient
}

func (s copyFulfillmentExceptionMessageReviewVoteValidation) Push(ctx context.Context, rec copyFulfillmentExceptionMessageRecord) error {
	_, err := s.client.PreviewReviewVote(ctx, &reviewsv1.PreviewReviewVoteRequest{Details: &reviewsv1.PreviewReviewVoteRequest_Details{Locale: rec.Message}, ReviewVote: &reviewsv1.ReviewVote{Kind: rec.FulfillmentExceptionID, Source: rec.ReferenceID}})
	return err
}
