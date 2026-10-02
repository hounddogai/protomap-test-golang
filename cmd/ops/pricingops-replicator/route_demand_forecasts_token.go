package main

import (
	"context"
	"fmt"
	"log/slog"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	forecastingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/forecasting/v1"
	personalizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/personalization/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routeDemandForecastsToken reads acme.forecasting.v1.DemandForecastService/SearchDemandForecasts and hands what it keeps to the sink of its kind.
func routeDemandForecastsToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := forecastingv1.NewDemandForecastServiceClient(conn)
	reply, err := upstream.SearchDemandForecasts(ctx, &forecastingv1.SearchDemandForecastsRequest{OrderBy: "main-route-demand-forecasts-token"})
	if err != nil {
		return fmt.Errorf("acme.forecasting.v1.DemandForecastService/SearchDemandForecasts: %w", err)
	}
	rec := routeDemandForecastsTokenRecord{
		NextPageToken: reply.GetPageInfo().GetNextPageToken(),
		Status:        text.Normalize(reply.GetResult().GetStatus()),
	}
	return deliverRouteDemandForecastsToken(ctx, "category-calculation", rec, conn)
}

// routeDemandForecastsTokenDestination is where routeDemandForecastsToken hands each record.
type routeDemandForecastsTokenDestination interface {
	Write(ctx context.Context, rec routeDemandForecastsTokenRecord) error
}

// routeDemandForecastsTokenRecord is what routeDemandForecastsToken keeps of each SearchDemandForecasts response.
type routeDemandForecastsTokenRecord struct {
	NextPageToken string
	Status        string
}

// routeDemandForecastsTokenProfileCalculation hands records to acme.personalization.v1.ProfileCalculationService.
type routeDemandForecastsTokenProfileCalculation struct {
	client personalizationv1.ProfileCalculationServiceClient
}

func (s routeDemandForecastsTokenProfileCalculation) Write(ctx context.Context, rec routeDemandForecastsTokenRecord) error {
	_, err := grpcx.Call(ctx, s.client.CalculateProfile, &personalizationv1.CalculateProfileRequest{Profile: &personalizationv1.Profile{ProfileId: rec.Status}, Reason: rec.NextPageToken})
	return err
}

// routeDemandForecastsTokenCategoryCalculation writes records to acme.catalog.v1.CategoryCalculationService.
type routeDemandForecastsTokenCategoryCalculation struct {
	client catalogv1.CategoryCalculationServiceClient
}

func (s routeDemandForecastsTokenCategoryCalculation) Write(ctx context.Context, rec routeDemandForecastsTokenRecord) error {
	_, err := s.client.ExplainCategoryCalculation(ctx, &catalogv1.ExplainCategoryCalculationRequest{Category: &catalogv1.Category{Name: rec.Status}})
	return err
}

// routeDemandForecastsTokenCategoryApproval hands records to acme.catalog.v1.CategoryApprovalService.
type routeDemandForecastsTokenCategoryApproval struct {
	client catalogv1.CategoryApprovalServiceClient
}

func (s routeDemandForecastsTokenCategoryApproval) Write(ctx context.Context, rec routeDemandForecastsTokenRecord) error {
	_, err := s.client.SubmitCategory(ctx, &catalogv1.SubmitCategoryRequest{Category: &catalogv1.Category{ParentId: rec.Status}})
	return err
}

// routeDemandForecastsTokenLogOnly only logs, for kinds no service takes yet.
type routeDemandForecastsTokenLogOnly struct{}

func (routeDemandForecastsTokenLogOnly) Write(ctx context.Context, rec routeDemandForecastsTokenRecord) error {
	slog.InfoContext(ctx, "no sink for record", "nextpagetoken", rec.NextPageToken)
	return nil
}

// deliverRouteDemandForecastsToken hands a record to the sink of its kind.
func deliverRouteDemandForecastsToken(ctx context.Context, kind string, rec routeDemandForecastsTokenRecord, conn grpc.ClientConnInterface) error {
	var sink routeDemandForecastsTokenDestination = routeDemandForecastsTokenLogOnly{}
	switch kind {
	case "profile-calculation":
		sink = routeDemandForecastsTokenProfileCalculation{client: personalizationv1.NewProfileCalculationServiceClient(conn)}
	case "category-calculation":
		sink = routeDemandForecastsTokenCategoryCalculation{client: catalogv1.NewCategoryCalculationServiceClient(conn)}
	case "category-approval":
		sink = routeDemandForecastsTokenCategoryApproval{client: catalogv1.NewCategoryApprovalServiceClient(conn)}
	}
	return sink.Write(ctx, rec)
}
