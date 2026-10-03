package main

import (
	"context"
	"fmt"
	"log/slog"

	driversv1 "github.com/hounddogai/protomap-test-golang/gen/acme/drivers/v1"
	financeportalv1 "github.com/hounddogai/protomap-test-golang/gen/acme/financeportal/v1"
	searchv1 "github.com/hounddogai/protomap-test-golang/gen/acme/search/v1"
	secretsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/secrets/v1"
	timekeepingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/timekeeping/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"google.golang.org/grpc"
)

// routeTimesheetsToken reads acme.timekeeping.v1.TimesheetQueryService/BrowseTimesheets and hands what it keeps to the sink of its kind.
func routeTimesheetsToken(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := timekeepingv1.NewTimesheetQueryServiceClient(conn)
	got, err := source.BrowseTimesheets(ctx, &timekeepingv1.BrowseTimesheetsRequest{OrderBy: "current-route-timesheets-token"})
	if err != nil {
		return fmt.Errorf("acme.timekeeping.v1.TimesheetQueryService/BrowseTimesheets: %w", err)
	}
	rec := routeTimesheetsTokenRecord{
		NextPageToken: text.Normalize(got.GetPageInfo().GetNextPageToken()),
		CorrelationID: got.GetResult().GetCorrelationId(),
		Status:        got.GetResult().GetStatus(),
		Message:       got.GetResult().GetMessage(),
	}
	return dispatchRouteTimesheetsToken(ctx, "finance-workspace", rec, conn)
}

// routeTimesheetsTokenWriter is where routeTimesheetsToken hands each record.
type routeTimesheetsTokenWriter interface {
	Write(ctx context.Context, rec routeTimesheetsTokenRecord) error
}

// routeTimesheetsTokenRecord is what routeTimesheetsToken keeps of each BrowseTimesheets response.
type routeTimesheetsTokenRecord struct {
	NextPageToken string
	CorrelationID string
	Status        string
	Message       string
}

// routeTimesheetsTokenDriver sends records to acme.drivers.v1.DriverService.
type routeTimesheetsTokenDriver struct{ client driversv1.DriverServiceClient }

func (s routeTimesheetsTokenDriver) Write(ctx context.Context, rec routeTimesheetsTokenRecord) error {
	_, err := s.client.GetDriver(ctx, &driversv1.GetDriverRequest{DriverId: rec.Message})
	return err
}

// routeTimesheetsTokenSecret writes records to acme.secrets.v1.SecretService.
type routeTimesheetsTokenSecret struct{ client secretsv1.SecretServiceClient }

func (s routeTimesheetsTokenSecret) Write(ctx context.Context, rec routeTimesheetsTokenRecord) error {
	_, err := s.client.SearchSecrets(ctx, &secretsv1.SearchSecretsRequest{OrderBy: rec.Status})
	return err
}

// routeTimesheetsTokenFinanceWorkspace hands records to acme.financeportal.v1.FinanceWorkspaceService.
type routeTimesheetsTokenFinanceWorkspace struct {
	client financeportalv1.FinanceWorkspaceServiceClient
}

func (s routeTimesheetsTokenFinanceWorkspace) Write(ctx context.Context, rec routeTimesheetsTokenRecord) error {
	_, err := s.client.GetFinanceWorkspace(ctx, &financeportalv1.GetFinanceWorkspaceRequest{FinanceWorkspaceId: rec.Message})
	return err
}

// routeTimesheetsTokenSearchQueryQuery hands records to acme.search.v1.SearchQueryQueryService.
type routeTimesheetsTokenSearchQueryQuery struct {
	client searchv1.SearchQueryQueryServiceClient
}

func (s routeTimesheetsTokenSearchQueryQuery) Write(ctx context.Context, rec routeTimesheetsTokenRecord) error {
	_, err := s.client.SummarizeSearchQueries(ctx, &searchv1.SummarizeSearchQueriesRequest{Reason: rec.Message, Details: &searchv1.SummarizeSearchQueriesRequest_Details{Format: rec.Status}, SearchQueryId: rec.CorrelationID})
	return err
}

// routeTimesheetsTokenLogOnly only logs, for kinds no service takes yet.
type routeTimesheetsTokenLogOnly struct{}

func (routeTimesheetsTokenLogOnly) Write(ctx context.Context, rec routeTimesheetsTokenRecord) error {
	slog.InfoContext(ctx, "no sink for record", "nextpagetoken", rec.NextPageToken)
	return nil
}

// dispatchRouteTimesheetsToken picks the writer of a kind and runs it.
func dispatchRouteTimesheetsToken(ctx context.Context, kind string, rec routeTimesheetsTokenRecord, conn grpc.ClientConnInterface) error {
	write := routeTimesheetsTokenLogOnly{}.Write
	switch kind {
	case "driver":
		write = routeTimesheetsTokenDriver{client: driversv1.NewDriverServiceClient(conn)}.Write
	case "secret":
		write = routeTimesheetsTokenSecret{client: secretsv1.NewSecretServiceClient(conn)}.Write
	case "finance-workspace":
		write = routeTimesheetsTokenFinanceWorkspace{client: financeportalv1.NewFinanceWorkspaceServiceClient(conn)}.Write
	case "search-query-query":
		write = routeTimesheetsTokenSearchQueryQuery{client: searchv1.NewSearchQueryQueryServiceClient(conn)}.Write
	}
	return write(ctx, rec)
}
