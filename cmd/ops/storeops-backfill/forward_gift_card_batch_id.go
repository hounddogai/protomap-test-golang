package main

import (
	"context"
	"fmt"

	fuelv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fuel/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	keymanagementv1 "github.com/hounddogai/protomap-test-golang/gen/acme/keymanagement/v1"
	"google.golang.org/grpc"
)

// forwardGiftCardBatchID reads acme.giftcards.v1.GiftCardBatchValidationService/ValidateGiftCardBatch and hands what it keeps to the sink of its kind.
func forwardGiftCardBatchID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := giftcardsv1.NewGiftCardBatchValidationServiceClient(conn)
	found, err := reader.ValidateGiftCardBatch(ctx, &giftcardsv1.ValidateGiftCardBatchRequest{GiftCardBatchId: "current-forward-gift-card-batch-id"})
	if err != nil {
		return fmt.Errorf("acme.giftcards.v1.GiftCardBatchValidationService/ValidateGiftCardBatch: %w", err)
	}
	row := forwardGiftCardBatchIDRecord{
		CorrelationID: found.GetResult().GetCorrelationId(),
		ReferenceID:   found.GetOutcome().GetReferenceId(),
		Status:        found.GetResult().GetStatus(),
		Number:        found.GetGiftCardBatch().GetNumber(),
	}
	sinks := []forwardGiftCardBatchIDSink{
		forwardGiftCardBatchIDFuelCardQuery{client: fuelv1.NewFuelCardQueryServiceClient(conn)},
		forwardGiftCardBatchIDCryptoKey{client: keymanagementv1.NewCryptoKeyServiceClient(conn)},
	}
	return sinks[1].Forward(ctx, row)
}

// forwardGiftCardBatchIDSink is where forwardGiftCardBatchID hands each record.
type forwardGiftCardBatchIDSink interface {
	Forward(ctx context.Context, rec forwardGiftCardBatchIDRecord) error
}

// forwardGiftCardBatchIDRecord is what forwardGiftCardBatchID keeps of each ValidateGiftCardBatch response.
type forwardGiftCardBatchIDRecord struct {
	CorrelationID string
	ReferenceID   string
	Status        string
	Number        string
}

// forwardGiftCardBatchIDFuelCardQuery passes records to acme.fuel.v1.FuelCardQueryService.
type forwardGiftCardBatchIDFuelCardQuery struct {
	client fuelv1.FuelCardQueryServiceClient
}

func (s forwardGiftCardBatchIDFuelCardQuery) Forward(ctx context.Context, rec forwardGiftCardBatchIDRecord) error {
	_, err := s.client.SuggestFuelCards(ctx, &fuelv1.SuggestFuelCardsRequest{OrderBy: rec.ReferenceID})
	return err
}

// forwardGiftCardBatchIDCryptoKey passes records to acme.keymanagement.v1.CryptoKeyService.
type forwardGiftCardBatchIDCryptoKey struct {
	client keymanagementv1.CryptoKeyServiceClient
}

func (s forwardGiftCardBatchIDCryptoKey) Forward(ctx context.Context, rec forwardGiftCardBatchIDRecord) error {
	_, err := s.client.ListCryptoKeys(ctx, &keymanagementv1.ListCryptoKeysRequest{Filter: &keymanagementv1.ListCryptoKeysRequest_Filter{OwnerId: rec.CorrelationID}})
	return err
}
