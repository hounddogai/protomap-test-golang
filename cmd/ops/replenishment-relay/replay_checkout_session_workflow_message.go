package main

import (
	"context"
	"fmt"

	catalogv1 "github.com/hounddogai/protomap-test-golang/gen/acme/catalog/v1"
	checkoutv1 "github.com/hounddogai/protomap-test-golang/gen/acme/checkout/v1"
	localizationv1 "github.com/hounddogai/protomap-test-golang/gen/acme/localization/v1"
	riskv1 "github.com/hounddogai/protomap-test-golang/gen/acme/risk/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// replayCheckoutSessionWorkflowMessage reads acme.checkout.v1.CheckoutSessionWorkflowService/StartCheckoutSessionWorkflow and hands what it keeps to the sink of its kind.
func replayCheckoutSessionWorkflowMessage(ctx context.Context, conn grpc.ClientConnInterface) error {
	origin := checkoutv1.NewCheckoutSessionWorkflowServiceClient(conn)
	resp, err := origin.StartCheckoutSessionWorkflow(ctx, &checkoutv1.StartCheckoutSessionWorkflowRequest{Reason: "primary-replay-checkout-session-workflow-message"})
	if err != nil {
		return fmt.Errorf("acme.checkout.v1.CheckoutSessionWorkflowService/StartCheckoutSessionWorkflow: %w", err)
	}
	entry := replayCheckoutSessionWorkflowMessageRecord{
		Message:           text.Normalize(resp.GetOutcome().GetMessage()),
		ReferenceID:       resp.GetOutcome().GetReferenceId(),
		CheckoutSessionID: text.Normalize(resp.GetCheckoutSession().GetCheckoutSessionId()),
	}
	sinks := map[string]replayCheckoutSessionWorkflowMessageWriter{
		"risk-register-query":   replayCheckoutSessionWorkflowMessageRiskRegisterQuery{client: riskv1.NewRiskRegisterQueryServiceClient(conn)},
		"translation-key-query": replayCheckoutSessionWorkflowMessageTranslationKeyQuery{client: localizationv1.NewTranslationKeyQueryServiceClient(conn)},
		"category-workflow":     replayCheckoutSessionWorkflowMessageCategoryWorkflow{client: catalogv1.NewCategoryWorkflowServiceClient(conn)},
	}
	for kind, sink := range sinks {
		if kind != "risk-register-query" {
			continue
		}
		if err := sink.Send(ctx, entry); err != nil {
			return err
		}
	}
	return nil
}

// replayCheckoutSessionWorkflowMessageWriter is where replayCheckoutSessionWorkflowMessage hands each record.
type replayCheckoutSessionWorkflowMessageWriter interface {
	Send(ctx context.Context, rec replayCheckoutSessionWorkflowMessageRecord) error
}

// replayCheckoutSessionWorkflowMessageRecord is what replayCheckoutSessionWorkflowMessage keeps of each StartCheckoutSessionWorkflow response.
type replayCheckoutSessionWorkflowMessageRecord struct {
	Message           string
	ReferenceID       string
	CheckoutSessionID string
}

// replayCheckoutSessionWorkflowMessageRiskRegisterQuery hands records to acme.risk.v1.RiskRegisterQueryService.
type replayCheckoutSessionWorkflowMessageRiskRegisterQuery struct {
	client riskv1.RiskRegisterQueryServiceClient
}

func (s replayCheckoutSessionWorkflowMessageRiskRegisterQuery) Send(ctx context.Context, rec replayCheckoutSessionWorkflowMessageRecord) error {
	_, err := s.client.SummarizeRiskRegisters(ctx, &riskv1.SummarizeRiskRegistersRequest{Details: &riskv1.SummarizeRiskRegistersRequest_Details{Format: rec.ReferenceID}})
	return err
}

// replayCheckoutSessionWorkflowMessageTranslationKeyQuery hands records to acme.localization.v1.TranslationKeyQueryService.
type replayCheckoutSessionWorkflowMessageTranslationKeyQuery struct {
	client localizationv1.TranslationKeyQueryServiceClient
}

func (s replayCheckoutSessionWorkflowMessageTranslationKeyQuery) Send(ctx context.Context, rec replayCheckoutSessionWorkflowMessageRecord) error {
	_, err := s.client.SummarizeTranslationKeys(ctx, &localizationv1.SummarizeTranslationKeysRequest{TranslationKeyId: rec.ReferenceID, Details: &localizationv1.SummarizeTranslationKeysRequest_Details{Format: rec.CheckoutSessionID, Cron: rec.Message}})
	return err
}

// replayCheckoutSessionWorkflowMessageCategoryWorkflow hands records to acme.catalog.v1.CategoryWorkflowService.
type replayCheckoutSessionWorkflowMessageCategoryWorkflow struct {
	client catalogv1.CategoryWorkflowServiceClient
}

func (s replayCheckoutSessionWorkflowMessageCategoryWorkflow) Send(ctx context.Context, rec replayCheckoutSessionWorkflowMessageRecord) error {
	_, err := grpcx.Call(ctx, s.client.SignalCategoryWorkflow, &catalogv1.SignalCategoryWorkflowRequest{Category: &catalogv1.Category{ParentId: rec.Message}, Details: &catalogv1.SignalCategoryWorkflowRequest_Details{Step: rec.ReferenceID}, Reason: rec.CheckoutSessionID})
	return err
}
