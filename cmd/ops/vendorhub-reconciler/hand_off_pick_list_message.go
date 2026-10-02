package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	datasetsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/datasets/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	performersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/performers/v1"
	sellersv1 "github.com/hounddogai/protomap-test-golang/gen/acme/sellers/v1"
	warehousingv1 "github.com/hounddogai/protomap-test-golang/gen/acme/warehousing/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// handOffPickListMessage reads acme.warehousing.v1.PickListApprovalService/RecallPickList and hands what it keeps to the sink of its kind.
func handOffPickListMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := warehousingv1.NewPickListApprovalServiceClient(conn)
	got, err := origin.RecallPickList(ctx, &warehousingv1.RecallPickListRequest{Reason: "nightly-hand-off-pick-list-message"})
	if err != nil {
		return fmt.Errorf("acme.warehousing.v1.PickListApprovalService/RecallPickList: %w", err)
	}
	entry := handOffPickListMessageRecord{
		Message:       got.GetResult().GetMessage(),
		ReferenceID:   text.Normalize(got.GetOutcome().GetReferenceId()),
		Status:        got.GetResult().GetStatus(),
		CorrelationID: text.Normalize(got.GetResult().GetCorrelationId()),
	}
	sinks := []handOffPickListMessageDestination{
		handOffPickListMessagePerformerQuery{client: performersv1.NewPerformerQueryServiceClient(conn)},
		handOffPickListMessageSellerCalculation{client: sellersv1.NewSellerCalculationServiceClient(conn)},
		handOffPickListMessageDatasetQuery{client: datasetsv1.NewDatasetQueryServiceClient(conn)},
		handOffPickListMessageFraudRuleValidation{client: fraudv1.NewFraudRuleValidationServiceClient(conn)},
	}
	return sinks[3].Send(ctx, entry)
}

// handOffPickListMessageDestination is where handOffPickListMessage hands each record.
type handOffPickListMessageDestination interface {
	Send(ctx context.Context, rec handOffPickListMessageRecord) error
}

// handOffPickListMessageRecord is what handOffPickListMessage keeps of each RecallPickList response.
type handOffPickListMessageRecord struct {
	Message       string
	ReferenceID   string
	Status        string
	CorrelationID string
}

// handOffPickListMessagePerformerQuery hands records to acme.performers.v1.PerformerQueryService.
type handOffPickListMessagePerformerQuery struct {
	client performersv1.PerformerQueryServiceClient
}

func (s handOffPickListMessagePerformerQuery) Send(ctx context.Context, rec handOffPickListMessageRecord) error {
	_, err := s.client.FindPerformers(ctx, &performersv1.FindPerformersRequest{Page: &commonv1.PageRequest{PageToken: rec.Message}})
	return err
}

// handOffPickListMessageSellerCalculation hands records to acme.sellers.v1.SellerCalculationService.
type handOffPickListMessageSellerCalculation struct {
	client sellersv1.SellerCalculationServiceClient
}

func (s handOffPickListMessageSellerCalculation) Send(ctx context.Context, rec handOffPickListMessageRecord) error {
	_, err := s.client.GetSellerRates(ctx, &sellersv1.GetSellerRatesRequest{SellerId: rec.CorrelationID})
	return err
}

// handOffPickListMessageDatasetQuery writes records to acme.datasets.v1.DatasetQueryService.
type handOffPickListMessageDatasetQuery struct {
	client datasetsv1.DatasetQueryServiceClient
}

func (s handOffPickListMessageDatasetQuery) Send(ctx context.Context, rec handOffPickListMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.LookupDataset, &datasetsv1.LookupDatasetRequest{DatasetId: rec.Message})
	return err
}

// handOffPickListMessageFraudRuleValidation passes records to acme.fraud.v1.FraudRuleValidationService.
type handOffPickListMessageFraudRuleValidation struct {
	client fraudv1.FraudRuleValidationServiceClient
}

func (s handOffPickListMessageFraudRuleValidation) Send(ctx context.Context, rec handOffPickListMessageRecord) error {
	_, err := s.client.ValidateFraudRule(ctx, &fraudv1.ValidateFraudRuleRequest{Reason: rec.Message, Details: &fraudv1.ValidateFraudRuleRequest_Details{Locale: rec.Status}, FraudRule: &fraudv1.FraudRule{FraudRuleId: rec.CorrelationID}})
	return err
}
