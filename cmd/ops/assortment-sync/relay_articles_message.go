package main

import (
	"context"
	"fmt"
	"log/slog"

	accountingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/accounting/v1"
	contentv1 "github.com/hounddogai/protomap-test-golang/gen/acme/content/v1"
	telehealthv1 "github.com/hounddogai/protomap-test-golang/gen/acme/telehealth/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// relayArticlesMessage reads acme.content.v1.ArticleQueryService/SummarizeArticles and hands what it keeps to the sink of its kind.
func relayArticlesMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := contentv1.NewArticleQueryServiceClient(conn)
	got, err := origin.SummarizeArticles(ctx, &contentv1.SummarizeArticlesRequest{Reason: "current-relay-articles-message"})
	if err != nil {
		return fmt.Errorf("acme.content.v1.ArticleQueryService/SummarizeArticles: %w", err)
	}
	row := relayArticlesMessageRecord{
		Message: text.Normalize(got.GetResult().GetMessage()),
		Status:  got.GetResult().GetStatus(),
	}
	return dispatchRelayArticlesMessage(ctx, "chart-of-accounts-query", row, conn)
}

// relayArticlesMessageSink is where relayArticlesMessage hands each record.
type relayArticlesMessageSink interface {
	Push(ctx context.Context, rec relayArticlesMessageRecord) error
}

// relayArticlesMessageRecord is what relayArticlesMessage keeps of each SummarizeArticles response.
type relayArticlesMessageRecord struct {
	Message string
	Status  string
}

// relayArticlesMessageVideoVisitCalculation writes records to acme.telehealth.v1.VideoVisitCalculationService.
type relayArticlesMessageVideoVisitCalculation struct {
	client telehealthv1.VideoVisitCalculationServiceClient
}

func (s relayArticlesMessageVideoVisitCalculation) Push(ctx context.Context, rec relayArticlesMessageRecord) error {
	_, err := s.client.EstimateVideoVisit(ctx, &telehealthv1.EstimateVideoVisitRequest{Details: &telehealthv1.EstimateVideoVisitRequest_Details{CurrencyCode: rec.Status}, Reason: rec.Message})
	return err
}

// relayArticlesMessageChartOfAccountsQuery sends records to acme.accounting.v1.ChartOfAccountsQueryService.
type relayArticlesMessageChartOfAccountsQuery struct {
	client accountingv1.ChartOfAccountsQueryServiceClient
}

func (s relayArticlesMessageChartOfAccountsQuery) Push(ctx context.Context, rec relayArticlesMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.SummarizeChartOfAccountses, &accountingv1.SummarizeChartOfAccountsesRequest{Reason: rec.Message, ChartOfAccountsId: rec.Status})
	return err
}

// relayArticlesMessageLogOnly only logs, for kinds no service takes yet.
type relayArticlesMessageLogOnly struct{}

func (relayArticlesMessageLogOnly) Push(ctx context.Context, rec relayArticlesMessageRecord) error {
	slog.InfoContext(ctx, "no sink for record", "message", rec.Message)
	return nil
}

// dispatchRelayArticlesMessage picks the writer of a kind and runs it.
func dispatchRelayArticlesMessage(ctx context.Context, kind string, rec relayArticlesMessageRecord, conn grpc.ClientConnInterface) error {
	write := relayArticlesMessageLogOnly{}.Push
	switch kind {
	case "video-visit-calculation":
		write = relayArticlesMessageVideoVisitCalculation{client: telehealthv1.NewVideoVisitCalculationServiceClient(conn)}.Push
	case "chart-of-accounts-query":
		write = relayArticlesMessageChartOfAccountsQuery{client: accountingv1.NewChartOfAccountsQueryServiceClient(conn)}.Push
	}
	return write(ctx, rec)
}
