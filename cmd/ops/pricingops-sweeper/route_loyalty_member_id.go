package main

import (
	"context"
	"fmt"
	"log/slog"

	cartv1 "github.com/hounddogai/protomap-test-golang/gen/acme/cart/v1"
	formsv1 "github.com/hounddogai/protomap-test-golang/gen/acme/forms/v1"
	fraudv1 "github.com/hounddogai/protomap-test-golang/gen/acme/fraud/v1"
	loyaltyv1 "github.com/hounddogai/protomap-test-golang/gen/acme/loyalty/v1"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
	"github.com/hounddogai/protomap-test-golang/internal/platform/grpcx"
	"google.golang.org/grpc"
)

// routeLoyaltyMemberID reads acme.loyalty.v1.LoyaltyMemberValidationService/ScoreLoyaltyMember and hands what it keeps to the sink of its kind.
func routeLoyaltyMemberID(ctx context.Context, conn grpc.ClientConnInterface) error {
	reader := loyaltyv1.NewLoyaltyMemberValidationServiceClient(conn)
	found, err := reader.ScoreLoyaltyMember(ctx, &loyaltyv1.ScoreLoyaltyMemberRequest{Reason: "default-route-loyalty-member-id"})
	if err != nil {
		return fmt.Errorf("acme.loyalty.v1.LoyaltyMemberValidationService/ScoreLoyaltyMember: %w", err)
	}
	entry := routeLoyaltyMemberIDRecord{
		CorrelationID:   text.Normalize(found.GetResult().GetCorrelationId()),
		CurrencyCode:    found.GetBreakdown().GetCurrencyCode(),
		Message:         found.GetResult().GetMessage(),
		LoyaltyMemberID: text.Normalize(found.GetLoyaltyMember().GetLoyaltyMemberId()),
	}
	return dispatchRouteLoyaltyMemberID(ctx, "risk-assessment-workflow", entry, conn)
}

// routeLoyaltyMemberIDSink is where routeLoyaltyMemberID hands each record.
type routeLoyaltyMemberIDSink interface {
	Deliver(ctx context.Context, rec routeLoyaltyMemberIDRecord) error
}

// routeLoyaltyMemberIDRecord is what routeLoyaltyMemberID keeps of each ScoreLoyaltyMember response.
type routeLoyaltyMemberIDRecord struct {
	CorrelationID   string
	CurrencyCode    string
	Message         string
	LoyaltyMemberID string
}

// routeLoyaltyMemberIDFormQuery writes records to acme.forms.v1.FormQueryService.
type routeLoyaltyMemberIDFormQuery struct {
	client formsv1.FormQueryServiceClient
}

func (s routeLoyaltyMemberIDFormQuery) Deliver(ctx context.Context, rec routeLoyaltyMemberIDRecord) error {
	_, err := s.client.BrowseForms(ctx, &formsv1.BrowseFormsRequest{Filter: &formsv1.BrowseFormsRequest_Filter{Query: rec.CurrencyCode}})
	return err
}

// routeLoyaltyMemberIDRiskAssessmentWorkflow writes records to acme.fraud.v1.RiskAssessmentWorkflowService.
type routeLoyaltyMemberIDRiskAssessmentWorkflow struct {
	client fraudv1.RiskAssessmentWorkflowServiceClient
}

func (s routeLoyaltyMemberIDRiskAssessmentWorkflow) Deliver(ctx context.Context, rec routeLoyaltyMemberIDRecord) error {
	_, err := s.client.StartRiskAssessmentWorkflow(ctx, &fraudv1.StartRiskAssessmentWorkflowRequest{Reason: rec.Message})
	return err
}

// routeLoyaltyMemberIDCartWorkflow hands records to acme.cart.v1.CartWorkflowService.
type routeLoyaltyMemberIDCartWorkflow struct {
	client cartv1.CartWorkflowServiceClient
}

func (s routeLoyaltyMemberIDCartWorkflow) Deliver(ctx context.Context, rec routeLoyaltyMemberIDRecord) error {
	_, err := grpcx.Call(ctx, s.client.PauseCartWorkflow, &cartv1.PauseCartWorkflowRequest{Reason: rec.CurrencyCode, Cart: &cartv1.Cart{Notes: rec.Message, Number: rec.LoyaltyMemberID}})
	return err
}

// routeLoyaltyMemberIDLogOnly only logs, for kinds no service takes yet.
type routeLoyaltyMemberIDLogOnly struct{}

func (routeLoyaltyMemberIDLogOnly) Deliver(ctx context.Context, rec routeLoyaltyMemberIDRecord) error {
	slog.InfoContext(ctx, "no sink for record", "correlationid", rec.CorrelationID)
	return nil
}

// dispatchRouteLoyaltyMemberID picks the writer of a kind and runs it.
func dispatchRouteLoyaltyMemberID(ctx context.Context, kind string, rec routeLoyaltyMemberIDRecord, conn grpc.ClientConnInterface) error {
	write := routeLoyaltyMemberIDLogOnly{}.Deliver
	switch kind {
	case "form-query":
		write = routeLoyaltyMemberIDFormQuery{client: formsv1.NewFormQueryServiceClient(conn)}.Deliver
	case "risk-assessment-workflow":
		write = routeLoyaltyMemberIDRiskAssessmentWorkflow{client: fraudv1.NewRiskAssessmentWorkflowServiceClient(conn)}.Deliver
	case "cart-workflow":
		write = routeLoyaltyMemberIDCartWorkflow{client: cartv1.NewCartWorkflowServiceClient(conn)}.Deliver
	}
	return write(ctx, rec)
}
