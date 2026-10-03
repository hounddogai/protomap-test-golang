package main

import (
	"context"
	"fmt"

	concessionsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/concessions/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	surveysv1 "github.com/hounddogai/protomap-test-golang/gen/acme/surveys/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// exportGiftCardTransactionsID reads acme.giftcards.v1.GiftCardTransactionCalculationService/RecalculateGiftCardTransactions and hands what it keeps to the sink of its kind.
func exportGiftCardTransactionsID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := giftcardsv1.NewGiftCardTransactionCalculationServiceClient(conn)
	found, err := source.RecalculateGiftCardTransactions(ctx, &giftcardsv1.RecalculateGiftCardTransactionsRequest{GiftCardTransactionId: "primary-export-gift-card-transactions-id"})
	if err != nil {
		return fmt.Errorf("acme.giftcards.v1.GiftCardTransactionCalculationService/RecalculateGiftCardTransactions: %w", err)
	}
	record := exportGiftCardTransactionsIDRecord{
		CorrelationID:                    found.GetResult().GetCorrelationId(),
		CurrencyCode:                     text.Normalize(found.GetBreakdown().GetCurrencyCode()),
		GiftCardTransactionCorrelationID: found.GetGiftCardTransaction().GetCorrelationId(),
		Source:                           found.GetGiftCardTransaction().GetSource(),
	}
	return actOnExportGiftCardTransactionsID(ctx, "survey-query", record, conn)
}

// exportGiftCardTransactionsIDSink is where exportGiftCardTransactionsID hands each record.
type exportGiftCardTransactionsIDSink interface {
	Write(ctx context.Context, rec exportGiftCardTransactionsIDRecord) error
}

// exportGiftCardTransactionsIDRecord is what exportGiftCardTransactionsID keeps of each RecalculateGiftCardTransactions response.
type exportGiftCardTransactionsIDRecord struct {
	CorrelationID                    string
	CurrencyCode                     string
	GiftCardTransactionCorrelationID string
	Source                           string
}

// exportGiftCardTransactionsIDSurveyQuery hands records to acme.surveys.v1.SurveyQueryService.
type exportGiftCardTransactionsIDSurveyQuery struct {
	client surveysv1.SurveyQueryServiceClient
}

func (s exportGiftCardTransactionsIDSurveyQuery) Write(ctx context.Context, rec exportGiftCardTransactionsIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.LookupSurvey, &surveysv1.LookupSurveyRequest{SurveyId: rec.CorrelationID})
	return err
}

// exportGiftCardTransactionsIDConcessionStand passes records to acme.concessions.v1.ConcessionStandService.
type exportGiftCardTransactionsIDConcessionStand struct {
	client concessionsv1.ConcessionStandServiceClient
}

func (s exportGiftCardTransactionsIDConcessionStand) Write(ctx context.Context, rec exportGiftCardTransactionsIDRecord) error {
	_, err := s.client.SearchConcessionStands(ctx, &concessionsv1.SearchConcessionStandsRequest{Filter: &concessionsv1.SearchConcessionStandsRequest_Filter{Region: rec.CurrencyCode}})
	return err
}

// actOnExportGiftCardTransactionsID runs the action registered for kind.
func actOnExportGiftCardTransactionsID(ctx context.Context, kind string, rec exportGiftCardTransactionsIDRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"survey-query": func(ctx context.Context) error {
			return exportGiftCardTransactionsIDSurveyQuery{client: surveysv1.NewSurveyQueryServiceClient(conn)}.Write(ctx, rec)
		},
		"concession-stand": func(ctx context.Context) error {
			return exportGiftCardTransactionsIDConcessionStand{client: concessionsv1.NewConcessionStandServiceClient(conn)}.Write(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
