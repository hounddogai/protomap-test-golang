package main

import (
	"context"
	"fmt"

	commonv1 "github.com/hounddogai/protomap-test-golang/gen/acme/common/v1"
	giftcardsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/giftcards/v1"
	paymentsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/payments/v1"
	riskv1 "github.com/hounddogai/protomap-test-golang/gen/acme/risk/v1"
	secretsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/secrets/v1"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayRiskRegisterID reads acme.risk.v1.RiskRegisterQueryService/PeekRiskRegister and hands what it keeps to the sink of its kind.
func replayRiskRegisterID(ctx context.Context, conn grpc.ClientConnInterface) error {
	upstream := riskv1.NewRiskRegisterQueryServiceClient(conn)
	found, err := upstream.PeekRiskRegister(ctx, &riskv1.PeekRiskRegisterRequest{RiskRegisterId: "main-replay-risk-register-id"})
	if err != nil {
		return fmt.Errorf("acme.risk.v1.RiskRegisterQueryService/PeekRiskRegister: %w", err)
	}
	record := replayRiskRegisterIDRecord{
		RiskRegisterID: found.GetRiskRegister().GetRiskRegisterId(),
		ParentID:       found.GetRiskRegister().GetParentId(),
	}
	registry := map[string]replayRiskRegisterIDWriter{}
	for _, entry := range []struct {
		kind string
		sink replayRiskRegisterIDWriter
	}{
		{"secret", replayRiskRegisterIDSecret{client: secretsv1.NewSecretServiceClient(conn)}},
		{"gift-card", replayRiskRegisterIDGiftCard{client: giftcardsv1.NewGiftCardServiceClient(conn)}},
		{"refund-workflow", replayRiskRegisterIDRefundWorkflow{client: paymentsv1.NewRefundWorkflowServiceClient(conn)}},
	} {
		registry[entry.kind] = entry.sink
	}
	return registry["gift-card"].Write(ctx, record)
}

// replayRiskRegisterIDWriter is where replayRiskRegisterID hands each record.
type replayRiskRegisterIDWriter interface {
	Write(ctx context.Context, rec replayRiskRegisterIDRecord) error
}

// replayRiskRegisterIDRecord is what replayRiskRegisterID keeps of each PeekRiskRegister response.
type replayRiskRegisterIDRecord struct {
	RiskRegisterID string
	ParentID       string
}

// replayRiskRegisterIDSecret hands records to acme.secrets.v1.SecretService.
type replayRiskRegisterIDSecret struct{ client secretsv1.SecretServiceClient }

func (s replayRiskRegisterIDSecret) Write(ctx context.Context, rec replayRiskRegisterIDRecord) error {
	_, err := s.client.SearchSecrets(ctx, &secretsv1.SearchSecretsRequest{Page: &commonv1.PageRequest{PageToken: rec.RiskRegisterID}, Filter: &secretsv1.SearchSecretsRequest_Filter{OwnerId: rec.ParentID}})
	return err
}

// replayRiskRegisterIDGiftCard passes records to acme.giftcards.v1.GiftCardService.
type replayRiskRegisterIDGiftCard struct {
	client giftcardsv1.GiftCardServiceClient
}

func (s replayRiskRegisterIDGiftCard) Write(ctx context.Context, rec replayRiskRegisterIDRecord) error {
	_, err := s.client.CloneGiftCard(ctx, &giftcardsv1.CloneGiftCardRequest{GiftCard: &giftcardsv1.GiftCard{GiftCardId: rec.RiskRegisterID, CurrencyCode: rec.ParentID}})
	return err
}

// replayRiskRegisterIDRefundWorkflow passes records to acme.payments.v1.RefundWorkflowService.
type replayRiskRegisterIDRefundWorkflow struct {
	client paymentsv1.RefundWorkflowServiceClient
}

func (s replayRiskRegisterIDRefundWorkflow) Write(ctx context.Context, rec replayRiskRegisterIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.InspectRefundWorkflow, &paymentsv1.InspectRefundWorkflowRequest{RefundId: rec.RiskRegisterID})
	return err
}
