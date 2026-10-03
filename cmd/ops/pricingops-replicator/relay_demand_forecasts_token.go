package main

import (
	"context"
	"fmt"

	financeportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/financeportal/v1"
	forecastingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/forecasting/v1"
	telematicsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/telematics/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// relayDemandForecastsToken reads acme.forecasting.v1.DemandForecastQueryService/FindDemandForecasts and hands what it keeps to the sink of its kind.
func relayDemandForecastsToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := forecastingv1.NewDemandForecastQueryServiceClient(conn)
	reply, err := upstream.FindDemandForecasts(ctx, &forecastingv1.FindDemandForecastsRequest{OrderBy: "default-relay-demand-forecasts-token"})
	if err != nil {
		return fmt.Errorf("acme.forecasting.v1.DemandForecastQueryService/FindDemandForecasts: %w", err)
	}
	row := relayDemandForecastsTokenRecord{
		NextPageToken: text.Normalize(reply.GetPageInfo().GetNextPageToken()),
		Status:        reply.GetResult().GetStatus(),
	}
	return actOnRelayDemandForecastsToken(ctx, "telemetry-reading-calculation", row, conn)
}

// relayDemandForecastsTokenSink is where relayDemandForecastsToken hands each record.
type relayDemandForecastsTokenSink interface {
	Deliver(ctx context.Context, rec relayDemandForecastsTokenRecord) error
}

// relayDemandForecastsTokenRecord is what relayDemandForecastsToken keeps of each FindDemandForecasts response.
type relayDemandForecastsTokenRecord struct {
	NextPageToken string
	Status        string
}

// relayDemandForecastsTokenTelemetryReadingCalculation hands records to acme.telematics.v1.TelemetryReadingCalculationService.
type relayDemandForecastsTokenTelemetryReadingCalculation struct {
	client telematicsv1.TelemetryReadingCalculationServiceClient
}

func (s relayDemandForecastsTokenTelemetryReadingCalculation) Deliver(ctx context.Context, rec relayDemandForecastsTokenRecord) error {
	_, err := s.client.RecalculateTelemetryReadings(ctx, &telematicsv1.RecalculateTelemetryReadingsRequest{TelemetryReading: &telematicsv1.TelemetryReading{TelemetryReadingId: rec.Status, Source: rec.NextPageToken}})
	return err
}

// relayDemandForecastsTokenFinanceWorkspace passes records to acme.financeportal.v1.FinanceWorkspaceService.
type relayDemandForecastsTokenFinanceWorkspace struct {
	client financeportalv1.FinanceWorkspaceServiceClient
}

func (s relayDemandForecastsTokenFinanceWorkspace) Deliver(ctx context.Context, rec relayDemandForecastsTokenRecord) error {
	_, err := s.client.CreateFinanceWorkspace(ctx, &financeportalv1.CreateFinanceWorkspaceRequest{RequestId: rec.NextPageToken})
	return err
}

// actOnRelayDemandForecastsToken runs the action registered for kind.
func actOnRelayDemandForecastsToken(ctx context.Context, kind string, rec relayDemandForecastsTokenRecord, conn grpc.ClientConnInterface) error {
	actions := map[string]func(context.Context) error{
		"telemetry-reading-calculation": func(ctx context.Context) error {
			return relayDemandForecastsTokenTelemetryReadingCalculation{client: telematicsv1.NewTelemetryReadingCalculationServiceClient(conn)}.Deliver(ctx, rec)
		},
		"finance-workspace": func(ctx context.Context) error {
			return relayDemandForecastsTokenFinanceWorkspace{client: financeportalv1.NewFinanceWorkspaceServiceClient(conn)}.Deliver(ctx, rec)
		},
	}
	action, ok := actions[kind]
	if !ok {
		return fmt.Errorf("no action for %q", kind)
	}
	return action(ctx)
}
