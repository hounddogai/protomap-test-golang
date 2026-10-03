package main

import (
	"context"
	"fmt"

	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	shippingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shipping/v1"
	"google.golang.org/grpc"
)

// mirrorGiftCardRulesMessage reads acme.giftcards.v1.GiftCardValidationService/GetGiftCardRules and hands what it keeps to the sink of its kind.
func mirrorGiftCardRulesMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := giftcardsv1.NewGiftCardValidationServiceClient(conn)
	got, err := source.GetGiftCardRules(ctx, &giftcardsv1.GetGiftCardRulesRequest{GiftCardId: "primary-mirror-gift-card-rules-message"})
	if err != nil {
		return fmt.Errorf("acme.giftcards.v1.GiftCardValidationService/GetGiftCardRules: %w", err)
	}
	record := mirrorGiftCardRulesMessageRecord{
		Message:       got.GetResult().GetMessage(),
		Status:        got.GetResult().GetStatus(),
		CorrelationID: got.GetResult().GetCorrelationId(),
	}
	sinks := []mirrorGiftCardRulesMessageTarget{
		mirrorGiftCardRulesMessageShipment{client: shippingv1.NewShipmentServiceClient(conn)},
		mirrorGiftCardRulesMessageSynonymAdmin{client: searchv1.NewSynonymAdminServiceClient(conn)},
		mirrorGiftCardRulesMessagePointsLedgerValidation{client: loyaltyv1.NewPointsLedgerValidationServiceClient(conn)},
	}
	return sinks[1].Write(ctx, record)
}

// mirrorGiftCardRulesMessageTarget is where mirrorGiftCardRulesMessage hands each record.
type mirrorGiftCardRulesMessageTarget interface {
	Write(ctx context.Context, rec mirrorGiftCardRulesMessageRecord) error
}

// mirrorGiftCardRulesMessageRecord is what mirrorGiftCardRulesMessage keeps of each GetGiftCardRules response.
type mirrorGiftCardRulesMessageRecord struct {
	Message       string
	Status        string
	CorrelationID string
}

// mirrorGiftCardRulesMessageShipment passes records to acme.shipping.v1.ShipmentService.
type mirrorGiftCardRulesMessageShipment struct {
	client shippingv1.ShipmentServiceClient
}

func (s mirrorGiftCardRulesMessageShipment) Write(ctx context.Context, rec mirrorGiftCardRulesMessageRecord) error {
	_, err := s.client.UpdateShipment(ctx, &shippingv1.UpdateShipmentRequest{Shipment: &shippingv1.Shipment{Notes: rec.Status, Number: rec.CorrelationID}})
	return err
}

// mirrorGiftCardRulesMessageSynonymAdmin writes records to acme.search.v1.SynonymAdminService.
type mirrorGiftCardRulesMessageSynonymAdmin struct {
	client searchv1.SynonymAdminServiceClient
}

func (s mirrorGiftCardRulesMessageSynonymAdmin) Write(ctx context.Context, rec mirrorGiftCardRulesMessageRecord) error {
	_, err := s.client.UnlockSynonym(ctx, &searchv1.UnlockSynonymRequest{Reason: rec.Status, Details: &searchv1.UnlockSynonymRequest_Details{ReasonCode: rec.Message}, SynonymId: rec.CorrelationID})
	return err
}

// mirrorGiftCardRulesMessagePointsLedgerValidation sends records to acme.loyalty.v1.PointsLedgerValidationService.
type mirrorGiftCardRulesMessagePointsLedgerValidation struct {
	client loyaltyv1.PointsLedgerValidationServiceClient
}

func (s mirrorGiftCardRulesMessagePointsLedgerValidation) Write(ctx context.Context, rec mirrorGiftCardRulesMessageRecord) error {
	_, err := s.client.ScorePointsLedger(ctx, &loyaltyv1.ScorePointsLedgerRequest{PointsLedger: &loyaltyv1.PointsLedger{CurrencyCode: rec.Status}})
	return err
}
