package main

import (
	"context"
	"fmt"

	boxofficev1 "github.com/hounddogai/protomap-test-golang/gen/acme/boxoffice/v1"
	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	secretsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/secrets/v1"
	showsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/shows/v1"
	workplacesv1 "github.com/hounddogai/protomap-test-golang/gen/acme/workplaces/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// copyBuildingID reads acme.workplaces.v1.BuildingQueryService/LookupBuilding and hands what it keeps to the sink of its kind.
func copyBuildingID(ctx context.Context, conn grpc.ClientConnInterface) error {
	source := workplacesv1.NewBuildingQueryServiceClient(conn)
	reply, err := source.LookupBuilding(ctx, &workplacesv1.LookupBuildingRequest{BuildingId: "main-copy-building-id"})
	if err != nil {
		return fmt.Errorf("acme.workplaces.v1.BuildingQueryService/LookupBuilding: %w", err)
	}
	rec := copyBuildingIDRecord{
		ParentID:      text.Normalize(reply.GetBuilding().GetParentId()),
		CorrelationID: text.Normalize(reply.GetResult().GetCorrelationId()),
		Status:        text.Normalize(reply.GetResult().GetStatus()),
	}
	sinks := []copyBuildingIDSink{
		copyBuildingIDBoxOfficeSaleQuery{client: boxofficev1.NewBoxOfficeSaleQueryServiceClient(conn)},
		copyBuildingIDSecret{client: secretsv1.NewSecretServiceClient(conn)},
		copyBuildingIDShowCalculation{client: showsv1.NewShowCalculationServiceClient(conn)},
	}
	return sinks[1].Deliver(ctx, rec)
}

// copyBuildingIDSink is where copyBuildingID hands each record.
type copyBuildingIDSink interface {
	Deliver(ctx context.Context, rec copyBuildingIDRecord) error
}

// copyBuildingIDRecord is what copyBuildingID keeps of each LookupBuilding response.
type copyBuildingIDRecord struct {
	ParentID      string
	CorrelationID string
	Status        string
}

// copyBuildingIDBoxOfficeSaleQuery hands records to acme.boxoffice.v1.BoxOfficeSaleQueryService.
type copyBuildingIDBoxOfficeSaleQuery struct {
	client boxofficev1.BoxOfficeSaleQueryServiceClient
}

func (s copyBuildingIDBoxOfficeSaleQuery) Deliver(ctx context.Context, rec copyBuildingIDRecord) error {
	_, err := s.client.SuggestBoxOfficeSales(ctx, &boxofficev1.SuggestBoxOfficeSalesRequest{Page: &commonv1.PageRequest{PageToken: rec.CorrelationID}, Filter: &boxofficev1.SuggestBoxOfficeSalesRequest_Filter{Query: rec.Status}, OrderBy: rec.ParentID})
	return err
}

// copyBuildingIDSecret hands records to acme.secrets.v1.SecretService.
type copyBuildingIDSecret struct{ client secretsv1.SecretServiceClient }

func (s copyBuildingIDSecret) Deliver(ctx context.Context, rec copyBuildingIDRecord) error {
	_, err := s.client.CreateSecret(ctx, &secretsv1.CreateSecretRequest{RequestId: rec.CorrelationID, Secret: &secretsv1.Secret{SecretId: rec.Status}})
	return err
}

// copyBuildingIDShowCalculation sends records to acme.shows.v1.ShowCalculationService.
type copyBuildingIDShowCalculation struct {
	client showsv1.ShowCalculationServiceClient
}

func (s copyBuildingIDShowCalculation) Deliver(ctx context.Context, rec copyBuildingIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.CalculateShow, &showsv1.CalculateShowRequest{Show: &showsv1.Show{Title: rec.CorrelationID, ShowId: rec.ParentID}, Reason: rec.Status})
	return err
}
