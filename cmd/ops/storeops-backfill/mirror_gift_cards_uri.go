package main

import (
	"context"
	"fmt"
	"os"

	formsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/forms/v1"
	fulfillmentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fulfillment/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	promotionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/promotions/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// mirrorGiftCardsUri reads acme.giftcards.v1.GiftCardQueryService/SummarizeGiftCards and hands what it keeps to the sink of its kind.
func mirrorGiftCardsUri(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := giftcardsv1.NewGiftCardQueryServiceClient(conn)
	got, err := origin.SummarizeGiftCards(ctx, &giftcardsv1.SummarizeGiftCardsRequest{Reason: "default-mirror-gift-cards-uri"})
	if err != nil {
		return fmt.Errorf("acme.giftcards.v1.GiftCardQueryService/SummarizeGiftCards: %w", err)
	}
	row := mirrorGiftCardsUriRecord{
		DownloadUri: text.Normalize(got.GetDownloadUri()),
		Message:     got.GetResult().GetMessage(),
	}
	sinks := map[string]mirrorGiftCardsUriWriter{
		"packing-slip-approval": mirrorGiftCardsUriPackingSlipApproval{client: fulfillmentv1.NewPackingSlipApprovalServiceClient(conn)},
		"form-query":            mirrorGiftCardsUriFormQuery{client: formsv1.NewFormQueryServiceClient(conn)},
		"promotion-reporting":   mirrorGiftCardsUriPromotionReporting{client: promotionsv1.NewPromotionReportingServiceClient(conn)},
	}
	sink, ok := sinks[os.Getenv("MIRROR_GIFT_CARDS_URI_TARGET")]
	if !ok {
		return nil
	}
	return sink.Send(ctx, row)
}

// mirrorGiftCardsUriWriter is where mirrorGiftCardsUri hands each record.
type mirrorGiftCardsUriWriter interface {
	Send(ctx context.Context, rec mirrorGiftCardsUriRecord) error
}

// mirrorGiftCardsUriRecord is what mirrorGiftCardsUri keeps of each SummarizeGiftCards response.
type mirrorGiftCardsUriRecord struct {
	DownloadUri string
	Message     string
}

// mirrorGiftCardsUriPackingSlipApproval hands records to acme.fulfillment.v1.PackingSlipApprovalService.
type mirrorGiftCardsUriPackingSlipApproval struct {
	client fulfillmentv1.PackingSlipApprovalServiceClient
}

func (s mirrorGiftCardsUriPackingSlipApproval) Send(ctx context.Context, rec mirrorGiftCardsUriRecord) error {
	_, err := grpcx.Call(ctx, s.client.SubmitPackingSlip, &fulfillmentv1.SubmitPackingSlipRequest{Reason: rec.Message, Details: &fulfillmentv1.SubmitPackingSlipRequest_Details{Comment: rec.DownloadUri}})
	return err
}

// mirrorGiftCardsUriFormQuery sends records to acme.forms.v1.FormQueryService.
type mirrorGiftCardsUriFormQuery struct {
	client formsv1.FormQueryServiceClient
}

func (s mirrorGiftCardsUriFormQuery) Send(ctx context.Context, rec mirrorGiftCardsUriRecord) error {
	_, err := s.client.SuggestForms(ctx, &formsv1.SuggestFormsRequest{Filter: &formsv1.SuggestFormsRequest_Filter{Query: rec.DownloadUri}})
	return err
}

// mirrorGiftCardsUriPromotionReporting sends records to acme.promotions.v1.PromotionReportingService.
type mirrorGiftCardsUriPromotionReporting struct {
	client promotionsv1.PromotionReportingServiceClient
}

func (s mirrorGiftCardsUriPromotionReporting) Send(ctx context.Context, rec mirrorGiftCardsUriRecord) error {
	_, err := s.client.SharePromotionReport(ctx, &promotionsv1.SharePromotionReportRequest{Details: &promotionsv1.SharePromotionReportRequest_Details{Channel: rec.DownloadUri, TemplateId: rec.Message}})
	return err
}
